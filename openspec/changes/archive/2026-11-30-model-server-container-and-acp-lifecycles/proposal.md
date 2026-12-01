# Proposal: Model TUI Server, Persistent Container, ACP Client, and Extended SSH Lifecycles in TLA+

## Why

Invowk's existing 6 TLA+ models (`Serverbase`, `LockIntegrity`, `AtomicWrite`, `HostCallbackToken`, `Watch`, `ConcurrentModuleEdits`) caught major concurrency and integrity bugs (`F1`–`F12`), yet four critical concurrency protocols remain unmodelled or lack trace validation:

1. **`tuiserver.Server` + `tui.interactiveModel` overlay (`internal/tuiserver/server.go`, `internal/tui/interactive_model.go`)**: `Serverbase.tla` verified `serverbase.Base` in isolation, missing the concrete wrapper's `requestCh`/`shutdownCh`/WaitGroup/HTTP-handler coordination—which directly allowed the two data races fixed in `fix-tuiserver-and-virtual-binary-policy`. Furthermore, `interactiveModel` (`stateExecuting`/`stateTUI`/`stateCompleted`) interacts with `tuiserver` over `RequestChannel()` and `ResponseCh`, risking stalled HTTP callers if a `TUIComponentMsg` arrives alongside completion.
2. **Persistent container lifecycle (`internal/runtime/container_persistent.go`, `internal/containerplan/persistent.go`)**: Concurrent invocations share `withPersistentContainerLock` across `inspect`, `create`, `ErrContainerNameConflict`, `persistentContainerSpecHash`, `start`, `exec`, and external container disappearance across managed vs external CLI containers.
3. **ACP client subprocess & callback lifecycle (`internal/acpclient/client.go`, `internal/acpclient/policy.go`)**: `RunPrompt` orchestrates an untrusted external agent subprocess over bidirectional stdio JSON-RPC (`Initialize -> NewSession -> Prompt -> Cancel/CloseSession -> agentProcess.close`) with `RestrictivePolicy` FS/terminal/permission callbacks and shutdown timeouts.
4. **Missing trace suite for `ConcurrentModuleEdits` + `agentcmd` gap + `sshserver` startup/handshake**: `ConcurrentModuleEdits.tla` (587 lines) is the sole TLA+ model with no `[[trace]]` suite, does not bind `internal/agentcmd` writes under `EditLocks`, and `HostCallbackToken.tla` abstracts away `sshserver`'s `publish`/`failStart`/`teardown`/`serveGate`/`acceptConn` handshake window and 4-lock ordering (`stopMu`, `srvMu`, `connMu`, `tokenMu`).

## What Changes

- **Add `formal/tla/TUIServerLifecycle.tla` + `TUIServerLifecycleTrace.tla`**: Model `tuiserver.Server` coupled with `interactiveModel` overlays, proving `NoSendOnClosedRequestCh`, `NoWaitGroupAddWaitRace`, `NoLeakedListeners`, `NoStalledHTTPHandlerAfterCompleted`, and `SingleActiveRender`, with pre-fix regression mutants for the Wave 0 `tuiserver` races.
- **Add `formal/tla/PersistentContainer.tla` + `PersistentContainerTrace.tla`**: Model concurrent container invocations across `inspect`/`create`/`conflict`/`specHash`/`start`/disappearance for managed vs external targets, plus rejecting mutants and `TestPersistentContainer_TraceHarness`.
- **Add `formal/tla/ACPClientLifecycle.tla` + `ACPClientLifecycleTrace.tla`**: Model `RunPrompt` protocol phases, context cancellation, `agentProcess.close` drain timeouts, and fail-closed `RestrictivePolicy` callback enforcement.
- **Add `formal/tla/ConcurrentModuleEditsTrace.tla` and bind `internal/agentcmd`**: Add trace validation (`TestConcurrentModuleEdits_TraceHarness` over `procgate`/local repo fixtures) and bind `internal/agentcmd` module-editing operations under `EditLocks`.
- **Extend `HostCallbackToken.tla` (or add `SSHServerLifecycle` properties)**: Cover `publish`/`failStart`/`teardown`/`serveGate`/`acceptConn` handshake window and lock-order invariants (`NoCircularWait`) in `internal/sshserver/server_lifecycle.go`.
- **Update CI budgets cleanly**: Recalibrate `.github/workflows/formal-verification.yml` `Check models` and `Trace validation` step timeouts and job `timeout-minutes` (`> sum of steps + 3 min`), verifying that `make formal-tla-fast` (`add-everystate-tla-engine`) accelerates local development across the expanded TLA+ suite.

## Capabilities

### Modified Capabilities

- `protocol-model-verification`: Adds TLA+ model requirements for `TUIServerLifecycle`, `PersistentContainer`, `ACPClientLifecycle`, and `sshserver` startup/handshake lock ordering.
- `protocol-trace-validation`: Updates `Trace-validated models` to include `ConcurrentModuleEdits` and the three new lifecycle models, and adds trace-suite and `agentcmd` binding requirements.

## Impact

- Models & Traces: `formal/tla/{TUIServerLifecycle,PersistentContainer,ACPClientLifecycle}{,Trace}.tla`, `formal/tla/ConcurrentModuleEditsTrace.tla`, `formal/tla/HostCallbackToken.tla`, `formal/manifest.toml`, `formal/README.md`.
- Go Bindings & Harnesses: `internal/tuiserver/`, `internal/tui/`, `internal/runtime/`, `internal/acpclient/`, `internal/app/modulesync/`, `internal/agentcmd/`, `internal/sshserver/`.
- Governance & CI: `.agents/rules/formal-bindings.md` (add `internal/tuiserver/**`, `internal/tui/**`, `internal/acpclient/**`, `internal/agentcmd/**` to `[ci] paths` and rule frontmatter), `.github/workflows/formal-verification.yml` timeout recalculation.
