// SPDX-License-Identifier: MPL-2.0

package container

import (
	"context"
	"fmt"
	"log/slog"
	"os/exec"
	"strings"
	"time"

	"github.com/invowk/invowk/pkg/platform"
)

// SandboxAwareEngine wraps a container Engine to handle execution from within
// application sandboxes (Flatpak, Snap).
//
// When running inside a sandbox, container engines like Docker/Podman run on the
// host system, not inside the sandbox. This causes path mismatches when mounting
// volumes - the sandbox has its own filesystem namespace, so paths like /tmp
// inside the sandbox don't correspond to /tmp on the host.
//
// This wrapper solves the problem by executing container commands via the
// sandbox's host spawn mechanism (e.g., flatpak-spawn --host). This runs the
// entire command on the host where paths resolve correctly.
//
// When not in a sandbox, this wrapper passes through to the underlying engine
// without modification.
type (
	// SandboxAwareEngine wraps a container Engine with sandbox host-spawn behavior.
	SandboxAwareEngine struct {
		wrapped     Engine
		sandboxType platform.SandboxType
		hostRunner  sandboxHostRunner
	}

	sandboxHostRunner func(ctx context.Context, name string, args ...string) ([]byte, error)
)

// NewSandboxAwareEngine wraps an Engine with sandbox awareness.
// If not running in a sandbox, the engine is returned unwrapped.
func NewSandboxAwareEngine(engine Engine) Engine {
	sandboxType := platform.DetectSandbox()
	if sandboxType == platform.SandboxNone {
		return engine
	}
	return &SandboxAwareEngine{
		wrapped:     engine,
		sandboxType: sandboxType,
		hostRunner:  defaultSandboxHostRunner,
	}
}

// newSandboxAwareEngineForTesting creates a SandboxAwareEngine with a specific
// sandbox type for testing purposes.
func newSandboxAwareEngineForTesting(engine Engine, sandboxType platform.SandboxType) *SandboxAwareEngine {
	return &SandboxAwareEngine{
		wrapped:     engine,
		sandboxType: sandboxType,
		hostRunner:  defaultSandboxHostRunner,
	}
}

// Name returns the wrapped engine name.
func (e *SandboxAwareEngine) Name() string {
	return e.wrapped.Name()
}

// Available checks if the wrapped engine is available.
// In a sandbox environment, we check if the engine is available via the host spawn.
func (e *SandboxAwareEngine) Available() bool {
	if e.sandboxType == platform.SandboxNone {
		return e.wrapped.Available()
	}
	return probeEngineAvailability(func(ctx context.Context) error {
		_, err := e.runHostSpawn(ctx, e.versionArgs()...)
		return err
	})
}

// Version returns the wrapped engine version.
//
//plint:render
func (e *SandboxAwareEngine) Version(ctx context.Context) (string, error) {
	if e.sandboxType != platform.SandboxNone {
		out, err := e.runHostSpawn(ctx, e.versionArgs()...)
		if err != nil {
			return "", err
		}
		return strings.TrimSpace(string(out)), nil
	}
	return e.wrapped.Version(ctx)
}

// RunQuery runs a read-only engine query on the host engine, through the
// sandbox spawn wrapper when invowk runs in Flatpak or Snap.
//
//goplint:ignore -- raw CLI argv and stdout bytes at the os/exec boundary.
func (e *SandboxAwareEngine) RunQuery(ctx context.Context, args ...string) ([]byte, error) {
	if e.sandboxType != platform.SandboxNone {
		return e.runHostSpawn(ctx, args...)
	}
	if runner, ok := e.wrapped.(EngineQueryRunner); ok {
		return runner.RunQuery(ctx, args...)
	}
	if base, ok := e.getBaseCLIEngine(); ok {
		return base.RunQuery(ctx, args...)
	}
	return nil, fmt.Errorf("%w: wrapped engine %T cannot run queries", ErrNetworkFactsUnavailable, e.wrapped)
}

// BinaryPath returns the path to the container engine binary.
func (e *SandboxAwareEngine) BinaryPath() string {
	return e.wrappedBinaryPath()
}

// BuildRunArgs builds the argument slice for a 'run' command.
// When in a sandbox, this prepends the spawn command and args.
func (e *SandboxAwareEngine) BuildRunArgs(opts RunOptions) []string {
	baseArgs := e.wrappedRunArgs(opts)
	return e.wrapArgs(baseArgs)
}

// PrepareRunCommand creates a configured command for a container run.
func (e *SandboxAwareEngine) PrepareRunCommand(ctx context.Context, opts RunOptions) (*exec.Cmd, func(), error) {
	if err := opts.Validate(); err != nil {
		return nil, nil, err
	}
	if e.sandboxType == platform.SandboxNone {
		if preparer, ok := e.wrapped.(CommandPreparer); ok {
			return preparer.PrepareRunCommand(ctx, opts)
		}
	}

	cleanup := e.runSerializationCleanup()
	baseArgs := e.wrappedRunArgs(opts)
	fullArgs := e.buildSpawnArgs(e.wrappedBinaryPath(), baseArgs)
	cmd := exec.CommandContext(ctx, fullArgs[0], fullArgs[1:]...)
	cmd.WaitDelay = cmdWaitDelay
	e.CustomizeCmd(cmd)
	return cmd, cleanup, nil
}

// Build builds an image from a Dockerfile.
// In sandbox mode, the build command is executed via the host spawn mechanism.
func (e *SandboxAwareEngine) Build(ctx context.Context, opts BuildOptions) error {
	if err := opts.Validate(); err != nil {
		return err
	}
	if e.sandboxType == platform.SandboxNone {
		return e.wrapped.Build(ctx, opts)
	}

	// Get the build args from the underlying engine
	// We need to access BaseCLIEngine's BuildArgs method
	baseEngine, ok := e.getBaseCLIEngine()
	if !ok {
		slog.Warn("sandbox engine: wrapped engine does not implement BaseCLIProvider, falling back to default build behavior")
		return e.wrapped.Build(ctx, opts)
	}

	buildArgs := baseEngine.BuildArgs(opts)
	fullArgs := e.buildSpawnArgs(e.wrappedBinaryPath(), buildArgs)

	cmd := exec.CommandContext(ctx, fullArgs[0], fullArgs[1:]...)
	cmd.WaitDelay = cmdWaitDelay
	e.CustomizeCmd(cmd)
	cmd.Stdout = opts.Stdout
	cmd.Stderr = opts.Stderr

	if err := cmd.Run(); err != nil {
		return buildContainerError(e.wrapped.Name(), opts, err)
	}

	return nil
}

// Run runs a command in a container.
// In sandbox mode, the run command is executed via the host spawn mechanism.
func (e *SandboxAwareEngine) Run(ctx context.Context, opts RunOptions) (*RunResult, error) {
	if err := opts.Validate(); err != nil {
		return nil, err
	}
	if e.sandboxType == platform.SandboxNone {
		return e.wrapped.Run(ctx, opts)
	}

	return e.withRunSerialization(func() (*RunResult, error) {
		return e.runSandboxed(ctx, opts)
	})
}

// InspectContainer inspects a container by name.
func (e *SandboxAwareEngine) InspectContainer(ctx context.Context, name ContainerName) (*ContainerInfo, error) {
	if e.sandboxType == platform.SandboxNone {
		return e.wrapped.InspectContainer(ctx, name)
	}

	baseEngine, ok := e.getBaseCLIEngine()
	if !ok {
		return e.wrapped.InspectContainer(ctx, name)
	}

	inspectArgs := baseEngine.InspectContainerArgs(name)
	fullArgs := e.buildSpawnArgs(e.wrappedBinaryPath(), inspectArgs)
	cmd := exec.CommandContext(ctx, fullArgs[0], fullArgs[1:]...)
	cmd.WaitDelay = cmdWaitDelay
	e.CustomizeCmd(cmd)
	out, err := cmd.CombinedOutput()
	if err != nil {
		if isContainerInspectNotFoundOutput(out) {
			return nil, &ContainerNotFoundError{Name: name}
		}
		return nil, err
	}
	return parseContainerInspect(out, name)
}

// Create creates a stopped container.
func (e *SandboxAwareEngine) Create(ctx context.Context, opts CreateOptions) (*CreateResult, error) {
	if err := opts.Validate(); err != nil {
		return nil, err
	}
	if e.sandboxType == platform.SandboxNone {
		return e.wrapped.Create(ctx, opts)
	}

	baseEngine, ok := e.getBaseCLIEngine()
	if !ok {
		return e.wrapped.Create(ctx, opts)
	}

	createArgs := baseEngine.CreateArgs(opts)
	fullArgs := e.buildSpawnArgs(e.wrappedBinaryPath(), createArgs)
	cmd := exec.CommandContext(ctx, fullArgs[0], fullArgs[1:]...)
	cmd.WaitDelay = cmdWaitDelay
	e.CustomizeCmd(cmd)
	out, err := cmd.CombinedOutput()
	if err != nil {
		if isContainerNameConflictOutput(out) {
			return nil, &ContainerNameConflictError{Name: opts.Name}
		}
		return nil, err
	}
	id := ContainerID(strings.TrimSpace(string(out)))
	if err := id.Validate(); err != nil {
		return nil, fmt.Errorf("created container ID: %w", err)
	}
	return &CreateResult{ContainerID: id}, nil
}

// Start starts a stopped container.
func (e *SandboxAwareEngine) Start(ctx context.Context, containerID ContainerID) error {
	if e.sandboxType == platform.SandboxNone {
		return e.wrapped.Start(ctx, containerID)
	}

	baseEngine, ok := e.getBaseCLIEngine()
	if !ok {
		return e.wrapped.Start(ctx, containerID)
	}
	startArgs := baseEngine.StartArgs(containerID)
	fullArgs := e.buildSpawnArgs(e.wrappedBinaryPath(), startArgs)
	cmd := exec.CommandContext(ctx, fullArgs[0], fullArgs[1:]...)
	cmd.WaitDelay = cmdWaitDelay
	e.CustomizeCmd(cmd)
	return cmd.Run()
}

// Exec runs a command in a running container.
//
//goplint:trusted-boundary -- Exec validates the RunOptions fields it actually consumes; RunOptions.Validate requires Image for run-only paths.
//goplint:ignore -- container exec API mirrors Docker/Podman argv boundary.
func (e *SandboxAwareEngine) Exec(ctx context.Context, containerID ContainerID, command []string, opts RunOptions) (*RunResult, error) {
	if err := validateExecInputs(containerID, command, opts); err != nil {
		return nil, err
	}
	if e.sandboxType == platform.SandboxNone {
		return e.wrapped.Exec(ctx, containerID, command, opts)
	}

	baseEngine, ok := e.getBaseCLIEngine()
	if !ok {
		return e.wrapped.Exec(ctx, containerID, command, opts)
	}

	execArgs := baseEngine.ExecArgs(containerID, command, opts)
	fullArgs := e.buildSpawnArgs(e.wrappedBinaryPath(), execArgs)
	cmd := exec.CommandContext(ctx, fullArgs[0], fullArgs[1:]...)
	cmd.WaitDelay = cmdWaitDelay
	e.CustomizeCmd(cmd)
	cmd.Stdin = opts.Stdin
	cmd.Stdout = opts.Stdout
	cmd.Stderr = opts.Stderr
	result, err := runResultFromExecError(cmd.Run(), "sandbox exec")
	if err != nil {
		return nil, err
	}
	result.ContainerID = containerID
	return result, nil
}

// PrepareExecCommand creates a configured command for a container exec.
//
//goplint:trusted-boundary -- PrepareExecCommand is the interactive exec adapter; RunOptions image validation is run-only.
//goplint:ignore -- container exec API mirrors Docker/Podman argv boundary.
func (e *SandboxAwareEngine) PrepareExecCommand(ctx context.Context, containerID ContainerID, command []string, opts RunOptions) *exec.Cmd {
	if e.sandboxType == platform.SandboxNone {
		if preparer, ok := e.wrapped.(interface {
			PrepareExecCommand(context.Context, ContainerID, []string, RunOptions) *exec.Cmd
		}); ok {
			return preparer.PrepareExecCommand(ctx, containerID, command, opts)
		}
	}

	baseEngine, ok := e.getBaseCLIEngine()
	if !ok {
		return exec.CommandContext(ctx, e.wrappedBinaryPath(), e.wrappedRunArgs(opts)...)
	}
	execArgs := baseEngine.ExecArgs(containerID, command, opts)
	fullArgs := e.buildSpawnArgs(e.wrappedBinaryPath(), execArgs)
	cmd := exec.CommandContext(ctx, fullArgs[0], fullArgs[1:]...)
	cmd.WaitDelay = cmdWaitDelay
	e.CustomizeCmd(cmd)
	return cmd
}

// Stop stops a running container.
func (e *SandboxAwareEngine) Stop(ctx context.Context, containerID ContainerID, timeout time.Duration) error {
	if err := containerID.Validate(); err != nil {
		return err
	}
	if e.sandboxType == platform.SandboxNone {
		return e.wrapped.Stop(ctx, containerID, timeout)
	}

	baseEngine, ok := e.getBaseCLIEngine()
	if !ok {
		return e.wrapped.Stop(ctx, containerID, timeout)
	}

	stopArgs := baseEngine.StopArgs(containerID, timeout)
	fullArgs := e.buildSpawnArgs(e.wrappedBinaryPath(), stopArgs)

	cmd := exec.CommandContext(ctx, fullArgs[0], fullArgs[1:]...)
	cmd.WaitDelay = cmdWaitDelay
	e.CustomizeCmd(cmd)
	return cmd.Run()
}

// Remove removes a container.
func (e *SandboxAwareEngine) Remove(ctx context.Context, containerID ContainerID, force bool) error {
	if e.sandboxType == platform.SandboxNone {
		return e.wrapped.Remove(ctx, containerID, force)
	}

	baseEngine, ok := e.getBaseCLIEngine()
	if !ok {
		return e.wrapped.Remove(ctx, containerID, force)
	}

	removeArgs := baseEngine.RemoveArgs(containerID, force)
	fullArgs := e.buildSpawnArgs(e.wrappedBinaryPath(), removeArgs)

	cmd := exec.CommandContext(ctx, fullArgs[0], fullArgs[1:]...)
	cmd.WaitDelay = cmdWaitDelay
	e.CustomizeCmd(cmd)
	return cmd.Run()
}

// ImageExists checks if an image exists.
// In sandbox mode, delegates to BaseCLIEngine.ImageExistsArgs to select the
// correct subcommand ("inspect" for Docker, "exists" for Podman) without
// relying on a fragile engine-name string comparison.
func (e *SandboxAwareEngine) ImageExists(ctx context.Context, image ImageTag) (bool, error) {
	if e.sandboxType == platform.SandboxNone {
		return e.wrapped.ImageExists(ctx, image)
	}

	baseEngine, ok := e.getBaseCLIEngine()
	if !ok {
		return e.wrapped.ImageExists(ctx, image)
	}

	checkArgs := baseEngine.ImageExistsArgs(image)
	fullArgs := e.buildSpawnArgs(e.wrappedBinaryPath(), checkArgs)
	cmd := exec.CommandContext(ctx, fullArgs[0], fullArgs[1:]...)
	cmd.WaitDelay = cmdWaitDelay
	e.CustomizeCmd(cmd)
	err := cmd.Run()
	return err == nil, nil
}

// RemoveImage removes an image.
func (e *SandboxAwareEngine) RemoveImage(ctx context.Context, image ImageTag, force bool) error {
	if e.sandboxType == platform.SandboxNone {
		return e.wrapped.RemoveImage(ctx, image, force)
	}

	baseEngine, ok := e.getBaseCLIEngine()
	if !ok {
		return e.wrapped.RemoveImage(ctx, image, force)
	}

	removeArgs := baseEngine.RemoveImageArgs(image, force)
	fullArgs := e.buildSpawnArgs(e.wrappedBinaryPath(), removeArgs)

	cmd := exec.CommandContext(ctx, fullArgs[0], fullArgs[1:]...)
	cmd.WaitDelay = cmdWaitDelay
	e.CustomizeCmd(cmd)
	return cmd.Run()
}

// CustomizeCmd applies the wrapped engine's overrides (env vars, extra files)
// to a command created outside the wrapped engine's CreateCommand method.
func (e *SandboxAwareEngine) CustomizeCmd(cmd *exec.Cmd) {
	if c, ok := e.wrapped.(CmdCustomizer); ok {
		c.CustomizeCmd(cmd)
	}
}

// Close forwards to the wrapped engine's Close method if it implements
// EngineCloser. Returns nil if the wrapped engine has no Close method.
func (e *SandboxAwareEngine) Close() error {
	if c, ok := e.wrapped.(EngineCloser); ok {
		return c.Close()
	}
	return nil
}

// SysctlOverrideActive forwards to the wrapped engine's SysctlOverrideChecker
// if it implements the interface. Returns false if the wrapped engine doesn't
// implement SysctlOverrideChecker (e.g., DockerEngine).
func (e *SandboxAwareEngine) SysctlOverrideActive() bool {
	if checker, ok := e.wrapped.(SysctlOverrideChecker); ok {
		return checker.SysctlOverrideActive()
	}
	return false
}

// CoordinateLifecycle runs lifecycle operations under the same adapter-owned
// serialization policy as container run.
func (e *SandboxAwareEngine) CoordinateLifecycle(fn func() error) error {
	overrideActive := false
	if checker, ok := e.wrapped.(SysctlOverrideChecker); ok {
		overrideActive = checker.SysctlOverrideActive()
	}
	if !needsPodmanRunSerialization(EngineType(e.wrapped.Name()), overrideActive) { //goplint:ignore -- Engine.Name() is the container engine adapter boundary
		return fn()
	}
	return WithRunLock(fn)
}

//goplint:ignore -- host-spawn adapter uses os/exec primitive argv and output bytes.
func defaultSandboxHostRunner(ctx context.Context, name string, args ...string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.WaitDelay = cmdWaitDelay
	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf(commandFailedFmt, name, args, err)
	}
	return out, nil
}

//goplint:ignore -- host-spawn adapter uses os/exec primitive argv and output bytes.
func (e *SandboxAwareEngine) runHostSpawn(ctx context.Context, args ...string) ([]byte, error) {
	fullArgs := e.buildSpawnArgs(e.wrappedBinaryPath(), args)
	runner := e.hostRunner
	if runner == nil {
		runner = defaultSandboxHostRunner
	}
	return runner(ctx, fullArgs[0], fullArgs[1:]...)
}

//goplint:ignore -- host-spawn adapter uses os/exec primitive argv and output bytes.
func (e *SandboxAwareEngine) versionArgs() []string {
	switch e.wrapped.Name() {
	case string(EngineTypeDocker):
		return []string{containerCommandVersion, containerArgFormat, "{{.Server.Version}}"}
	case string(EngineTypePodman):
		return []string{containerCommandVersion, containerArgFormat, "{{.Version}}"}
	default:
		return []string{containerCommandVersion}
	}
}

// buildSpawnArgs constructs the full argument list for spawning a command on the host.
// For Flatpak: ["flatpak-spawn", "--host", <binary>, <args...>]
// For Snap: ["snap", "run", "--shell", <binary>, <args...>]
func (e *SandboxAwareEngine) buildSpawnArgs(binary string, args []string) []string {
	spawnCmd, spawnArgs := e.getSpawnInfo()

	// Build: [spawn-cmd, spawn-args..., binary, args...]
	result := make([]string, 0, 1+len(spawnArgs)+1+len(args))
	result = append(result, spawnCmd)
	result = append(result, spawnArgs...)
	result = append(result, binary)
	result = append(result, args...)

	return result
}

// getSpawnInfo returns the spawn command and arguments based on the engine's sandbox type.
// This uses the engine's stored sandbox type, not the global detection, allowing tests
// to override the sandbox type.
func (e *SandboxAwareEngine) getSpawnInfo() (cmd string, args []string) {
	switch e.sandboxType {
	case platform.SandboxNone:
		return "", nil
	case platform.SandboxFlatpak:
		return flatpakSpawnCommand, []string{sandboxHostFlag}
	case platform.SandboxSnap:
		return "snap", []string{"run", "--shell"}
	}
	return "", nil
}

//goplint:ignore -- command-preparer adapter returns exec boundary strings.
func (e *SandboxAwareEngine) wrappedBinaryPath() string {
	if preparer, ok := e.wrapped.(CommandPreparer); ok {
		return preparer.BinaryPath()
	}
	if baseEngine, ok := e.getBaseCLIEngine(); ok {
		return baseEngine.BinaryPath()
	}
	return e.wrapped.Name()
}

//goplint:ignore -- command-preparer adapter returns exec boundary argv slices.
func (e *SandboxAwareEngine) wrappedRunArgs(opts RunOptions) []string {
	if preparer, ok := e.wrapped.(CommandPreparer); ok {
		return preparer.BuildRunArgs(opts)
	}
	if baseEngine, ok := e.getBaseCLIEngine(); ok {
		return baseEngine.RunArgs(opts)
	}
	return []string{containerCommandRun, string(opts.Image)}
}

func (e *SandboxAwareEngine) withRunSerialization(fn func() (*RunResult, error)) (*RunResult, error) {
	overrideActive := false
	if checker, ok := e.wrapped.(SysctlOverrideChecker); ok {
		overrideActive = checker.SysctlOverrideActive()
	}
	if !needsPodmanRunSerialization(EngineType(e.wrapped.Name()), overrideActive) { //goplint:ignore -- Engine.Name() is the container engine adapter boundary
		return fn()
	}

	var result *RunResult
	err := WithRunLock(func() error {
		var runErr error
		result, runErr = fn()
		return runErr
	})
	return result, err
}

func (e *SandboxAwareEngine) runSandboxed(ctx context.Context, opts RunOptions) (*RunResult, error) {
	baseArgs := e.wrappedRunArgs(opts)
	fullArgs := e.buildSpawnArgs(e.wrappedBinaryPath(), baseArgs)

	cmd := exec.CommandContext(ctx, fullArgs[0], fullArgs[1:]...)
	cmd.WaitDelay = cmdWaitDelay
	e.CustomizeCmd(cmd)
	cmd.Stdin = opts.Stdin
	cmd.Stdout = opts.Stdout
	cmd.Stderr = opts.Stderr

	return runResultFromExecError(cmd.Run(), "sandbox run")
}

func (e *SandboxAwareEngine) runSerializationCleanup() func() {
	overrideActive := false
	if checker, ok := e.wrapped.(SysctlOverrideChecker); ok {
		overrideActive = checker.SysctlOverrideActive()
	}
	if !needsPodmanRunSerialization(EngineType(e.wrapped.Name()), overrideActive) { //goplint:ignore -- Engine.Name() is the container engine adapter boundary
		return nil
	}
	return acquireRunLockCleanup()
}

// wrapArgs prepends spawn command to existing args if in sandbox.
// This is used for BuildRunArgs which returns args starting from "run".
func (e *SandboxAwareEngine) wrapArgs(args []string) []string {
	if e.sandboxType == platform.SandboxNone {
		return args
	}
	return e.buildSpawnArgs(e.wrappedBinaryPath(), args)
}

// getBaseCLIEngine attempts to extract the BaseCLIEngine from the wrapped engine
// via the BaseCLIProvider interface. This avoids a concrete type switch, making
// it safe to add new engine types without updating this method.
func (e *SandboxAwareEngine) getBaseCLIEngine() (*BaseCLIEngine, bool) {
	if p, ok := e.wrapped.(BaseCLIProvider); ok {
		return p.BaseCLI(), true
	}
	return nil, false
}
