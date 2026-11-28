# C3 Component Diagram - Container Package

This diagram zooms into the **Container Engine Abstraction** container from the [C2 Container diagram](./c4-container.md) to show the internal components of the `internal/container` package and the adjacent runtime, planning, and provisioning ports that consume them. It reveals how Invowk provides a unified interface over Docker and Podman CLIs, applies SELinux volume labels for both engines, handles Podman-specific rootless concerns, and transparently adapts to sandboxed environments (Flatpak, Snap).

## Diagram

![C3 Component Diagram - Container](../diagrams/rendered/c4/component-container.svg)

## Interface

| Component | Technology | Responsibility |
|-----------|------------|----------------|
| **Engine** | Go interface | 13-method lifecycle and execution contract for container operations: `Name`, `Available`, `Version`, `Build`, `Run`, `InspectContainer`, `Create`, `Start`, `Exec`, `Stop`, `Remove`, `ImageExists`, `RemoveImage`. All factory functions return this type. |
| **CommandPreparer** | Go interface | Interactive adapter contract for PTY attachment: `BinaryPath`, `BuildRunArgs`, `PrepareRunCommand`. Kept separate from `Engine`. |
| **LifecycleCoordinator** | Go interface | Coordinates lifecycle operations that need the same engine-level serialization policy as container runs. |

## Implementations

| Component | Technology | Responsibility |
|-----------|------------|----------------|
| **BaseCLIEngine** | Go struct | Shared base for CLI-based engines. Holds `binaryPath`, `execCommand`, `volumeFormatter`, `runArgsTransformer`. Provides argument builders (`BuildArgs`, `RunArgs`, `ExecArgs`, `CreateArgs`, `StartArgs`, `RemoveArgs`, `RemoveImageArgs`, `ImageExistsArgs`), command execution helpers (`RunCommand`, `RunCommandCombined`, `RunCommandStatus`, `RunCommandWithOutput`, `CreateCommand`), container operations (`Build`, `Run`, `InspectContainer`, `Create`, `Start`, `Exec`, `Remove`, `RemoveImage`), and adapter methods (`Close`, `CustomizeCmd`, `BaseCLI`, `CoordinateLifecycle`, `BuildRunArgs`, `PrepareRunCommand`). Constructed via `NewBaseCLIEngine(binaryPath, ...BaseCLIEngineOption)`. |
| **DockerEngine** | Go struct | Embeds `*BaseCLIEngine`. Implements `Engine`. Locates the `docker` binary via `exec.LookPath`. Injects SELinux volume labels (`:z`) via `VolumeFormatFunc` when the daemon reports SELinux in `docker info` security options (asked once per engine, because the daemon may run on another host or VM). Delegates argument building and execution to the embedded base. Created via `NewDockerEngine()`. |
| **PodmanEngine** | Go struct | Embeds `*BaseCLIEngine`. Implements `Engine`. Searches for `podman` or `podman-remote` (fallback for immutable distros). Injects SELinux volume labels (`:z`/`:Z`) via `VolumeFormatFunc` and rootless user namespace (`--userns=keep-id`) via `RunArgsTransformer`. Created via `NewPodmanEngine()`. |
| **SandboxAwareEngine** | Go struct (decorator) | Wraps any `Engine`. Detects Flatpak/Snap sandboxes via `platform.DetectSandbox()` and prefixes commands with `flatpak-spawn --host` or `snap run --shell` so container CLI invocations target the host, not the sandbox. Returns the unwrapped engine when no sandbox is detected (zero overhead). |

## Functional Options

| Type | Signature | Purpose |
|------|-----------|---------|
| **BaseCLIEngineOption** | `func(*BaseCLIEngine)` | Functional option type for `NewBaseCLIEngine`. Enables constructor customization without parameter explosion. |
| **ExecCommandFunc** | `func(ctx, name, arg...) *exec.Cmd` | Injection point for `exec.CommandContext`. Allows tests to mock command execution without a real container engine. |
| **VolumeFormatFunc** | `func(volume VolumeMountSpec) string` | Transforms volume mount specs before passing to `-v`. Docker and Podman use this to append SELinux labels (`:z`). Identity function by default. |
| **RunArgsTransformer** | `func(args []string) []string` | Post-processes the `run` argument slice. Podman uses this to inject `--userns=keep-id` before the image name for rootless compatibility. Identity function by default. |
| **SELinuxCheckFunc** | `func() bool` | Determines whether SELinux labeling should be applied. Injected into both engines' volume formatters. Podman checks `/sys/fs/selinux` locally; Docker asks its daemon. |

## Request/Response Types

| Type | Fields | Purpose |
|------|--------|---------|
| **BuildOptions** | `ContextDir`, `Dockerfile`, `Tag`, `BuildArgs`, `NoCache`, `Stdout`, `Stderr` | Input for `Engine.Build()`. Dockerfile paths are resolved relative to ContextDir with path traversal protection. |
| **RunOptions** | `Image`, `Command`, `WorkDir`, `Env`, `Volumes`, `Ports`, `Remove`, `Name`, `Stdin`, `Stdout`, `Stderr`, `Interactive`, `TTY`, `ExtraHosts` | Input for `Engine.Run()` and `CommandPreparer.BuildRunArgs()`. `Volumes` is `[]container.VolumeMountSpec` (DDD string alias in `host:container[:options]` format); `Ports` is `[]container.PortMappingSpec` (DDD string alias in `host:container[/protocol]` format). Invowkfile specs are converted before reaching this package; volumes pass through `VolumeFormatFunc`, while validated port specs are appended directly as `-p` values. |
| **CreateOptions** | `Image`, `Command`, `WorkDir`, `Env`, `Labels`, `Volumes`, `Ports`, `Name`, `ExtraHosts` | Input for persistent container creation via `Engine.Create()`. |
| **CreateResult** | `ContainerID` | Output from `Engine.Create()`. |
| **RunResult** | `ContainerID`, `ExitCode`, `Error` | Output from `Engine.Run()`. Non-zero exit codes from the container process are captured in `ExitCode`; only infrastructure failures populate `Error`. |
| **ContainerInfo** | `ContainerID`, `Name`, `Running`, `Status`, `Labels` | Inspect metadata returned by `Engine.InspectContainer()`. |

## Error Types

| Type | Purpose |
|------|---------|
| **EngineNotAvailableError** | Returned when a container engine cannot be found or contacted. Wraps `ErrNoEngineAvailable` sentinel for `errors.Is` compatibility. Includes engine name and reason string for actionable diagnostics. |
| **ErrNoEngineAvailable** | Sentinel error. Callers use `errors.Is(err, ErrNoEngineAvailable)` to detect "no engine" conditions regardless of which engine was tried. |

## Factory Functions

| Function | Signature | Behavior |
|----------|-----------|----------|
| **NewEngine** | `NewEngine(preferredType EngineType) (Engine, error)` | Creates the preferred engine (Docker or Podman). If unavailable, falls back to the alternative. Wraps the result with `SandboxAwareEngine`. Returns `EngineNotAvailableError` if neither engine is available. |
| **AutoDetectEngine** | `AutoDetectEngine() (Engine, error)` | Tries Podman first (rootless-friendly default), then Docker. Wraps with `SandboxAwareEngine`. Returns `EngineNotAvailableError` if neither is found. |

## External Dependencies

| Dependency | Package | Usage |
|------------|---------|-------|
| **platform.DetectSandbox()** | `pkg/platform` | Returns `SandboxType` (None, Flatpak, Snap) used by `SandboxAwareEngine` to decide whether to prefix commands with host spawn. |
| **os/exec** | stdlib | Underlying CLI execution. `exec.LookPath` finds engine binaries; `exec.CommandContext` runs them. Injected via `ExecCommandFunc` for testing. |

## Execution Boundary

| Consumer or Policy | Contract | Relationship |
|--------------------|----------|--------------|
| **runtime.ContainerRuntime** | Private `runtime.containerEngine` port | Stores the narrowed engine contract it needs for image build, one-shot runs, and persistent inspect/create/start/exec operations. The Docker, Podman, and sandbox-aware engine implementations satisfy this port. |
| **provision.Provisioner** | Image-provisioning port stored by `ContainerRuntime` | `LayerProvisioner` is the production implementation created by the runtime constructors. It prepares cached image layers before execution. |
| **provision.LayerProvisioner** | Private `provision.imageBuilder` port | Uses the engine's `Build` and `ImageExists` operations without depending on the full `container.Engine` contract. When the engine also implements `EngineQueryRunner` (as `BaseCLIEngine` and `SandboxAwareEngine` do, like for the network facts query `QueryEngineNetworkFacts`), it calls `QueryImageArchitecture`, a read-only `image inspect --format '{{.Architecture}}'` of the base image, and installs the invowk binary only when it is a Linux ELF executable for that architecture. |
| **runtime.persistentContainerPlan** | `containerplan.ResolvePersistentTarget` | Delegates the pure ephemeral-versus-persistent target decision to `internal/containerplan`, then `ContainerRuntime` applies the returned `PersistentPlan` through engine lifecycle operations. |

## Key Patterns

### Composition via Embedding

`DockerEngine` and `PodmanEngine` both embed `*BaseCLIEngine`. The base provides all argument building (`BuildArgs`, `RunArgs`, `ExecArgs`) and command execution (`RunCommand`, `CreateCommand`, etc.), while concrete engines only implement the `Engine` interface methods and engine-specific construction. This avoids code duplication without requiring inheritance.

### Decorator Pattern

`SandboxAwareEngine` wraps any `Engine` to handle Flatpak/Snap sandboxes. It intercepts every method to optionally prefix CLI invocations with `flatpak-spawn --host` or `snap run --shell`. When no sandbox is detected, `NewSandboxAwareEngine` returns the unwrapped engine directly, adding zero overhead in the common case.

### Functional Options

`BaseCLIEngineOption` follows the [Dave Cheney functional options pattern](https://dave.cheney.net/2014/10/17/functional-options-for-friendly-apis). The constructor sets sensible defaults (real `exec.CommandContext`, identity volume formatter, identity args transformer), and options override them. This powers two key use cases:
- **Testing**: Inject a mock `ExecCommandFunc` to verify argument construction without running containers.
- **Engine-specific behavior**: both constructors prepend `WithVolumeFormatter` (SELinux labels); Podman's also prepends `WithRunArgsTransformer` (rootless userns). Both go before any user-supplied options.

### Auto-Detection with Fallback

Both `NewEngine` and `AutoDetectEngine` follow a try-preferred-then-fallback strategy. `AutoDetectEngine` defaults to Podman first because it is more commonly available in rootless setups (Fedora, immutable distros). Both factory functions always wrap the result with `SandboxAwareEngine` to ensure sandbox compatibility.

## Design Rationale

### Why embedding over traditional interfaces?

Docker and Podman share identical argument formats for most operations (`build`, `run`, `rm`, `rmi`). Embedding `*BaseCLIEngine` lets concrete engines reuse argument building and command execution without boilerplate delegation methods. Engine-specific behavior (SELinux labels, Podman rootless userns) is injected via functional options rather than method overrides, keeping the base engine generic.

### Why a decorator for sandbox handling?

Sandbox awareness is a cross-cutting concern orthogonal to engine type. A decorator keeps the `DockerEngine` and `PodmanEngine` implementations clean -- they never need to know about Flatpak or Snap. The decorator also short-circuits when no sandbox is detected, avoiding any runtime cost for the majority of users.

### Why functional options instead of config structs?

Options like `ExecCommandFunc` exist primarily for test injection. A config struct would expose these internals in the public API and require callers to understand fields they never set. Functional options keep the constructor clean (`NewPodmanEngine()` with no arguments for production use) while allowing fine-grained control when needed.

### Why Podman-first in AutoDetectEngine?

Podman is the default container engine on Fedora and other Red Hat-based distributions. It runs rootless by default, requires no daemon, and works on immutable distros (Silverblue/Kinoite) via `podman-remote`. Trying Podman first reduces friction for users on these common Linux configurations.

## Related Diagrams

- [C4 Context (C1)](./c4-context.md) - System boundaries and external actors
- [C4 Container (C2)](./c4-container.md) - Internal containers of the Invowk system
- [C4 Component: Runtime (C3)](./c4-component-runtime.md) - Runtime package internals
- [Command Execution Sequence](./sequence-execution.md) - Temporal flow of command execution
- [Discovery Precedence Flowchart](./flowchart-discovery.md) - How commands are discovered
