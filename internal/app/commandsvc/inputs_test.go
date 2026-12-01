// SPDX-License-Identifier: MPL-2.0

package commandsvc

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/invowk/invowk/internal/app/deps"
	appexec "github.com/invowk/invowk/internal/app/execute"
	"github.com/invowk/invowk/internal/config"
	runtimepkg "github.com/invowk/invowk/internal/runtime"
	"github.com/invowk/invowk/pkg/invowkfile"
	"github.com/invowk/invowk/pkg/types"
)

type (
	recordingDependencyHostProbe struct {
		tools []invowkfile.BinaryName
	}

	recordingCapabilityChecker struct {
		capabilities []invowkfile.CapabilityName
	}
)

func TestValidateInputs(t *testing.T) {
	t.Parallel()

	service := &Service{}
	cmdInfo := commandsvcTestCommandInfo(t, "build")

	tests := []struct {
		name string
		run  func(t *testing.T)
	}{
		{name: "invalid flag value", run: func(t *testing.T) {
			t.Helper()

			err := service.validateInputs(
				Request{Name: "build"},
				cmdInfo,
				resolvedDefinitions{
					flagDefs: []invowkfile.Flag{{Name: "count", Type: invowkfile.FlagTypeInt}},
					flagValues: map[invowkfile.FlagName]string{
						"count": "oops",
					},
				},
			)
			if err == nil {
				t.Fatal("expected flag validation error")
			}
		}},
		{name: "invalid arguments", run: func(t *testing.T) {
			t.Helper()

			err := service.validateInputs(
				Request{Name: "build"},
				cmdInfo,
				resolvedDefinitions{
					argDefs: []invowkfile.Argument{{Name: "target", Required: true}},
				},
			)
			if _, ok := errors.AsType[*deps.ArgumentValidationError](err); !ok {
				t.Fatalf("errors.As(*ArgumentValidationError) = false for %T", err)
			}
		}},
		{name: "unsupported platform", run: func(t *testing.T) {
			t.Helper()

			cmdInfo := commandsvcTestCommandInfo(t, "build")
			cmdInfo.Command.Implementations[0].Platforms = []invowkfile.PlatformConfig{{Name: unsupportedPlatform()}}
			err := service.validateInputs(Request{Name: "build"}, cmdInfo, resolvedDefinitions{})
			if !errors.Is(err, ErrUnsupportedPlatform) {
				t.Fatalf("errors.Is(ErrUnsupportedPlatform) = false for %v", err)
			}
			var platformErr *UnsupportedPlatformError
			if !errors.As(err, &platformErr) {
				t.Fatalf("errors.As(*UnsupportedPlatformError) = false for %v", err)
			}
			if platformErr.CommandName != "build" {
				t.Fatalf("CommandName = %q, want build", platformErr.CommandName)
			}
		}},
		{name: "uses request platform instead of host platform", run: func(t *testing.T) {
			t.Helper()

			targetPlatform := unsupportedPlatform()
			cmdInfo := commandsvcTestCommandInfo(t, "build")
			cmdInfo.Command.Implementations[0].Platforms = []invowkfile.PlatformConfig{{Name: targetPlatform}}
			err := service.validateInputs(
				Request{Name: "build", Platform: targetPlatform},
				cmdInfo,
				resolvedDefinitions{},
			)
			if err != nil {
				t.Fatalf("validateInputs() error = %v, want nil", err)
			}
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			tt.run(t)
		})
	}
}

func TestResolveRuntime(t *testing.T) {
	t.Parallel()

	service := &Service{}
	cmdInfo := commandsvcTestCommandInfo(t, "build")

	selection, err := service.resolveRuntime(Request{Name: "build"}, cmdInfo, config.DefaultConfig())
	if err != nil {
		t.Fatalf("resolveRuntime(default) = %v", err)
	}
	if selection.Mode() != invowkfile.RuntimeVirtualSh {
		t.Fatalf("selection.Mode() = %s, want virtual-sh", selection.Mode())
	}

	_, err = service.resolveRuntime(
		Request{Name: "build", Runtime: invowkfile.RuntimeContainer},
		cmdInfo,
		config.DefaultConfig(),
	)
	if _, ok := errors.AsType[*RuntimeNotAllowedError](err); !ok {
		t.Fatalf("errors.As(*RuntimeNotAllowedError) = false for %T", err)
	}
	if !errors.Is(err, ErrRuntimeNotAllowed) {
		t.Fatalf("errors.Is(ErrRuntimeNotAllowed) = false for %v", err)
	}

	badCfg := config.DefaultConfig()
	badCfg.DefaultRuntime = config.RuntimeMode("bogus")
	_, err = service.resolveRuntime(Request{Name: "build"}, cmdInfo, badCfg)
	if !errors.Is(err, ErrRuntimeResolution) {
		t.Fatalf("errors.Is(ErrRuntimeResolution) = false for %v", err)
	}
}

func TestEnsureSSHIfNeeded(t *testing.T) {
	t.Parallel()

	service := &Service{hostAccess: noopHostAccess{}}
	if err := service.ensureSSHIfNeeded(t.Context(), appexec.RuntimeSelection{}); err != nil {
		t.Fatalf("ensureSSHIfNeeded(no host ssh) = %v", err)
	}
}

func TestBuildExecContextAndValidateDeps(t *testing.T) {
	t.Parallel()

	service := &Service{discovery: &stubCommandDiscovery{}}
	cmdInfo := commandsvcTestCommandInfo(t, "build")
	flagName := invowkfile.FlagName("mode")

	execCtx, err := service.buildExecContext(
		t.Context(),
		Request{
			Name:            "build",
			Args:            []string{"target"},
			EnvVars:         map[string]string{"FOO": "bar"},
			FlagValues:      map[invowkfile.FlagName]string{flagName: "safe"},
			ArgDefs:         []invowkfile.Argument{{Name: "target"}},
			FlagDefs:        []invowkfile.Flag{{Name: flagName, Type: invowkfile.FlagTypeString}},
			EnvInheritMode:  invowkfile.EnvInheritNone,
			EnvInheritAllow: []invowkfile.EnvVarName{"PATH"},
			EnvInheritDeny:  []invowkfile.EnvVarName{"SECRET"},
		},
		cmdInfo,
		resolvedDefinitions{
			flagDefs:   []invowkfile.Flag{{Name: flagName, Type: invowkfile.FlagTypeString}},
			argDefs:    []invowkfile.Argument{{Name: "target"}},
			flagValues: map[invowkfile.FlagName]string{flagName: "safe"},
		},
		mustResolveRuntime(t, cmdInfo.Command),
	)
	if err != nil {
		t.Fatalf("buildExecContext() = %v", err)
	}
	if execCtx.Env.RuntimeEnvVars["FOO"] != "bar" {
		t.Fatalf("execCtx.Env.RuntimeEnvVars = %v", execCtx.Env.RuntimeEnvVars)
	}
	if execCtx.Env.ExtraEnv["INVOWK_FLAG_MODE"] != "safe" {
		t.Fatalf("execCtx.Env.ExtraEnv = %v", execCtx.Env.ExtraEnv)
	}

	registry := runtimepkg.NewRegistry()
	registry.Register(runtimepkg.RuntimeTypeVirtualSh, &stubRuntime{name: "virtual-sh"})
	if _, err := service.validateDeps(cmdInfo, execCtx, &testRuntimeSession{registry: registry}, map[string]string{}); err != nil {
		t.Fatalf("validateDeps() = %v", err)
	}
}

func TestValidateDepsUsesInjectedHostProbe(t *testing.T) {
	t.Parallel()

	probe := &recordingDependencyHostProbe{}
	service := &Service{
		discovery: &stubCommandDiscovery{},
		hostProbe: probe,
	}
	cmdInfo := commandsvcTestCommandInfo(t, "build")
	cmdInfo.Command.DependsOn = &invowkfile.DependsOn{
		Tools: []invowkfile.ToolDependency{{Alternatives: []invowkfile.BinaryName{"tool-from-probe"}}},
	}
	execCtx, err := service.buildExecContext(
		t.Context(),
		Request{Name: "build"},
		cmdInfo,
		resolvedDefinitions{},
		mustResolveRuntime(t, cmdInfo.Command),
	)
	if err != nil {
		t.Fatalf("buildExecContext() = %v", err)
	}

	registry := runtimepkg.NewRegistry()
	registry.Register(runtimepkg.RuntimeTypeVirtualSh, &stubRuntime{name: "virtual-sh"})
	if _, err := service.validateDeps(cmdInfo, execCtx, &testRuntimeSession{registry: registry}, map[string]string{}); err != nil {
		t.Fatalf("validateDeps() = %v", err)
	}
	if len(probe.tools) != 1 || probe.tools[0] != "tool-from-probe" {
		t.Fatalf("probe.tools = %v, want [tool-from-probe]", probe.tools)
	}
}

func TestValidateDepsReturnsCustomCheckInterpreterDiagnostics(t *testing.T) {
	t.Parallel()

	service := &Service{
		discovery: &stubCommandDiscovery{},
		hostProbe: &recordingDependencyHostProbe{},
	}
	cmdInfo := commandsvcTestCommandInfo(t, "build")
	cmdInfo.Command.DependsOn = &invowkfile.DependsOn{
		CustomChecks: []invowkfile.CustomCheckDependency{{
			Name: "python-check",
			Script: invowkfile.CustomCheckScript{
				Content:     "#!/bin/sh\nprint('ok')\n",
				Interpreter: "python3",
			},
		}},
	}
	execCtx, err := service.buildExecContext(
		t.Context(),
		Request{Name: "build"},
		cmdInfo,
		resolvedDefinitions{},
		mustResolveRuntime(t, cmdInfo.Command),
	)
	if err != nil {
		t.Fatalf("buildExecContext() = %v", err)
	}

	registry := runtimepkg.NewRegistry()
	registry.Register(runtimepkg.RuntimeTypeVirtualSh, &stubRuntime{name: "virtual-sh"})
	diags, err := service.validateDeps(cmdInfo, execCtx, &testRuntimeSession{registry: registry}, map[string]string{})
	if err != nil {
		t.Fatalf("validateDeps() = %v", err)
	}
	if len(diags) != 1 {
		t.Fatalf("len(diags) = %d, want 1", len(diags))
	}
	if diags[0].Code() != DiagnosticCodeScriptInterpreterShebangOverride {
		t.Fatalf("diag code = %q, want %q", diags[0].Code(), DiagnosticCodeScriptInterpreterShebangOverride)
	}
	if !strings.Contains(diags[0].Message().String(), "script.interpreter takes precedence") {
		t.Fatalf("diag message = %q, want precedence warning", diags[0].Message())
	}
}

func TestValidateDepsUsesInjectedCapabilityChecker(t *testing.T) {
	t.Parallel()

	checker := &recordingCapabilityChecker{}
	service := &Service{
		discovery:         &stubCommandDiscovery{},
		capabilityChecker: checker,
	}
	cmdInfo := commandsvcTestCommandInfo(t, "build")
	cmdInfo.Command.DependsOn = &invowkfile.DependsOn{
		Capabilities: []invowkfile.CapabilityDependency{{Alternatives: []invowkfile.CapabilityName{invowkfile.CapabilityContainers}}},
	}
	execCtx, err := service.buildExecContext(
		t.Context(),
		Request{Name: "build"},
		cmdInfo,
		resolvedDefinitions{},
		mustResolveRuntime(t, cmdInfo.Command),
	)
	if err != nil {
		t.Fatalf("buildExecContext() = %v", err)
	}

	registry := runtimepkg.NewRegistry()
	registry.Register(runtimepkg.RuntimeTypeVirtualSh, &stubRuntime{name: "virtual-sh"})
	if _, err := service.validateDeps(cmdInfo, execCtx, &testRuntimeSession{registry: registry}, map[string]string{}); err != nil {
		t.Fatalf("validateDeps() = %v", err)
	}
	if len(checker.capabilities) != 1 || checker.capabilities[0] != invowkfile.CapabilityContainers {
		t.Fatalf("checker.capabilities = %v, want [containers]", checker.capabilities)
	}
}

func TestBuildExecContextPropagatesStripProgramResumeToken(t *testing.T) {
	t.Parallel()

	service := &Service{}
	cmdInfo := commandsvcTestCommandInfo(t, "watch-child")

	execCtx, err := service.buildExecContext(
		t.Context(),
		Request{Name: "watch-child", StripProgramResumeToken: true},
		cmdInfo,
		resolvedDefinitions{},
		mustResolveRuntime(t, cmdInfo.Command),
	)
	if err != nil {
		t.Fatalf("buildExecContext() = %v", err)
	}
	if !execCtx.Env.StripProgramResumeToken {
		t.Fatal("execCtx.Env.StripProgramResumeToken = false, want true")
	}
}

func unsupportedPlatform() invowkfile.PlatformType {
	switch invowkfile.CurrentPlatform() {
	case invowkfile.PlatformLinux:
		return invowkfile.PlatformWindows
	case invowkfile.PlatformMac:
		return invowkfile.PlatformLinux
	case invowkfile.PlatformWindows:
		return invowkfile.PlatformMac
	default:
		return invowkfile.PlatformLinux
	}
}

func mustResolveRuntime(t *testing.T, cmd *invowkfile.Command) appexec.RuntimeSelection {
	t.Helper()

	selection, err := appexec.ResolveRuntime(cmd, cmd.Name, "", config.DefaultConfig(), invowkfile.CurrentPlatform())
	if err != nil {
		t.Fatalf("ResolveRuntime() = %v", err)
	}
	return selection
}

func (p *recordingDependencyHostProbe) CheckTool(tool invowkfile.BinaryName) error {
	p.tools = append(p.tools, tool)
	return nil
}

func (*recordingDependencyHostProbe) CheckFilepath(types.FilesystemPath, types.FilesystemPath, invowkfile.FilepathDependency) error {
	return nil
}

func (*recordingDependencyHostProbe) RunCustomCheck(context.Context, invowkfile.CustomCheck) (deps.CustomCheckResult, error) {
	return deps.CustomCheckResult{}, nil
}

func (c *recordingCapabilityChecker) Check(_ context.Context, _ deps.IOContext, capability invowkfile.CapabilityName) error {
	c.capabilities = append(c.capabilities, capability)
	return nil
}
