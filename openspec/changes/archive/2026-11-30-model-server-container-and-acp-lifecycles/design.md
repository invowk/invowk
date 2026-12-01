# Design: Model TUI Server, Persistent Container, ACP Client, and Extended SSH Lifecycles in TLA+

## Context

Invowk's TLA+ suite currently covers `Serverbase` (`internal/core/serverbase/base.go`), `LockIntegrity`, `AtomicWrite`, `HostCallbackToken`, `Watch`, and `ConcurrentModuleEdits` (`formal/README.md:166-178`). Four protocol gaps remain:

1. **`tuiserver.Server` + `tui.interactiveModel` (`internal/tuiserver/server.go:60-83,143-185,254-286,341-377`, `internal/tui/interactive_model.go:17-45`):**
   - `Serverbase.tla` did not model how `tuiserver` orders `TransitionToRunning()` (`L255`) relative to `AddGoroutine()` (`L267`), how `Stop()` coordinates `WaitForShutdown()` (`L180`) and `closeRequestChannel()` (`L170,L282-L286`) with `handleTUI` (`L357`), or how `interactiveModel` transitions (`stateExecuting <-> stateTUI -> stateCompleted`) drain `RequestChannel()`.
   - This change lands after `fix-tuiserver-and-virtual-binary-policy` (Wave 0) so the base TLA+ model mirrors the fixed implementation and encodes the Wave 0 data races as `mutantPreFix*` regression mutants.
2. **`ContainerRuntime` persistent container lifecycle (`internal/runtime/container_persistent.go:20-100`, `internal/containerplan/persistent.go:18-71`):**
   - `ensurePersistentContainer` (`container_persistent.go:87-100`) executes under `withPersistentContainerLock`, inspecting `target.name`, resolving `persistentContainerSpecHash`, handling `ErrContainerNameConflict`, and differentiating managed (`dev.invowk.managed=true`) vs external containers.
3. **`acpclient.RunPrompt` (`internal/acpclient/client.go:24-100`):**
   - `RunPrompt` spawns an external stdio JSON-RPC agent (`startAgent`), sets `defer process.close()` (`L61-L65`), initializes `callbackClient` (`Policies.Normalize()`), and sequences `Initialize` (`L70`) -> `NewSession` (`L88`) -> `Prompt` (`L96`) while untrusted agent callbacks invoke FS/terminal/permission handlers.
4. **Trace validation & `sshserver` gaps:**
   - `ConcurrentModuleEdits.tla` (`587` lines) has `0` trace suites in `formal/manifest.toml` and `internal/agentcmd` module writes are un-tabled.
   - `internal/sshserver/server_lifecycle.go:33-80` documents `serveGate`, `readyListener` (`charm.land/ssh#61` workaround), `publish`, `teardown`, and `beforeAdmit` seams that extend `HostCallbackToken.tla`.

## Goals / Non-Goals

**Goals:**
- Close the 4 remaining concurrency/protocol verification gaps in TLA+ with full `TraceBase.tla` trace validation, rejecting mutants, witnesses, `NoCircularWait` lock-order invariants, and `make formal-reach` compliance.
- Add trace validation for `ConcurrentModuleEdits.tla` and bring `internal/agentcmd` writes into correspondence.
- Keep `Check models` and `Trace validation` steps inside `.github/workflows/formal-verification.yml` budgets (recalibrating step and job `timeout-minutes` via `scripts/test_formal.py` rules).

**Non-Goals:**
- Replicating OS-level `net/http` internals inside `TUIServerLifecycle.tla` — abstract `http.Server.Shutdown` / `Serve` / `handleTUI` handler readiness cleanly at the `tuiserver` boundary.
- Running real Docker/Podman daemons in `TestPersistentContainer_TraceHarness` — drive `ContainerRuntime` against an in-process fake `container.Engine` seam (respecting `protocol-model-verification` cross-platform requirement).

## Decisions

### D1. Model decomposition and state-space discipline
- Keep each new TLA+ spec focused on `<= 2` concurrent processes (`Procs = {p1, p2}`) and bounded constants so TLC `-workers 1` remains fast (`< 60s` per model) and within `formal/manifest.toml` budgets (and `< 1s` locally via `make formal-tla-fast`).
- Keep `HostCallbackToken.tla` extensions clean by partitioning variables (`check_variable_groups` in `scripts/formal.py:802-825`) and verifying `dead_actions` stay explicitly justified or reachable.
- All 4 new/extended trace suites (`ConcurrentModuleEditsTrace`, `TUIServerLifecycleTrace`, `PersistentContainerTrace`, `ACPClientLifecycleTrace`) instantiate `TraceBase.tla`, keep `Proj` flat, and emit targeted invalid mutations rejected by `NotFullyConsumed`.

### D2. Governance sync across `[ci] paths`, `.agents/rules/formal-bindings.md`, and CI timeouts
- Add `internal/tuiserver/**`, `internal/tui/**`, `internal/acpclient/**`, and `internal/agentcmd/**` to both `.agents/rules/formal-bindings.md` (`paths:` frontmatter) and `formal/manifest.toml` `[ci] paths`.
- Re-measure `Check models` and `Trace validation` wall times after adding the 3 models and 4 trace suites, updating `formal/manifest.toml` `budget_seconds` (`budget_source = "local"` -> `"ci"` after 3 dispatch runs) and ensuring `.github/workflows/formal-verification.yml` `timeout-minutes` > sum of step timeouts + 3 min (`scripts/test_formal.py` invariant).

### D3. Zero-debt onboarding via `harden-formal-ledger-and-ast`
- Every correspondence table row added by this change MUST resolve cleanly via `tools/formalast`, reach its Go function under `make formal-reach`, and pass scoped `make mutation-formal` triage with zero entries added to `[triage] binding_gaps` or `[correspondence] unresolved_elements`.

## Risks / Trade-offs

- **Risk**: Adding 4 new trace suites increases `Trace validation` CI runtime (currently `164s` max vs `12 min` hard limit) by spawning more per-trace TLC JVMs.
  -> **Mitigation**: Keep trace counts minimal and representative (deduplicated via `tlatrace.WriteSuite`, `10–25` traces per suite), re-measure CI wall times, and adjust `Trace validation` `timeout-minutes` + job timeout accordingly; locally `make formal-tla-fast` validates them in milliseconds.
- **Risk**: `ConcurrentModuleEdits.tla` (`587` lines) already takes `444s` CPU in TLC across 31 commands; adding heavy constants in `ConcurrentModuleEditsTrace.tla` could slow trace checks.
  -> **Mitigation**: Restrict `ConcurrentModuleEditsTrace.tla` `Scenario` / constants to the exact small trace set needed per recorded run (like `LockIntegrityTrace` overrides `LegacyLock`) so each trace check explores only deterministic matching prefixes.

## Maintainer decisions

- **2026-11-30**: Sequence Wave 2 protocol modeling after `fix-tuiserver-and-virtual-binary-policy` (so `TUIServerLifecycle.tla` encodes fixed behavior + regression mutants) and `harden-formal-ledger-and-ast` (for clean `go/ast` correspondence and ledger), adding `ConcurrentModuleEditsTrace.tla` to bring all TLA+ models to 100% trace-validation coverage.
- **2026-11-30 (resolved open questions & implementation choices)**:
  - `TestPersistentContainer_TraceHarness` uses an in-process fake `container.Engine` seam (`persistentTraceEngine` in `internal/runtime/persistent_container_trace_test.go`) so trace validation runs cross-platform without real Docker/Podman daemons.
  - `sshserver` handshake (`publish`/`failStart`/`teardown`/`serveGate`/`acceptConn`) and `NoCircularWait` lock ordering (`{stopMu, srvMu, connMu, tokenMu}`) remain inside `HostCallbackToken.tla` (`1,429` distinct states `< 10,000` threshold) rather than splitting into `SSHServerLifecycle.tla`.
  - Fixed a real `interactiveModel` completion-stall race (Option A: `cancelComponentResponse` in `internal/tui/interactive_model.go` on `handleTUIComponentDone`, `quitKey`, and subsequent `handleTUIComponentRequest`), recorded as Finding F21 and enforced by `mutantPreFixDoneDropsRespCh` / `mutantPreFixCompletedStallsTUI`.
  - Recorded `distinct_states` and provisional `budget_source = "local"` (`ceil(3 * local_s)`) in `formal/manifest.toml` and recalibrated `.github/workflows/formal-verification.yml` step/job `timeout-minutes` (`Check models`: 32m, `Trace validation`: 18m, `Replay`: 3m, `Binding reach`: 3m, `Deep property tests`: 2m, job: 62m).
