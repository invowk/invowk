# Tasks: Model TUI Server, Persistent Container, ACP Client, and Extended SSH Lifecycles in TLA+

## 1. `TUIServerLifecycle` TLA+ Model & Trace Suite

- [x] 1.1 Author `formal/tla/TUIServerLifecycle.tla` (coupling `tuiserver.Server` and `interactiveModel`, including `mutantPreFix*` regression mutants for the Wave 0 races), correspondence table, and manifest commands; add `internal/tuiserver/**` and `internal/tui/**` to `[ci] paths` and `.agents/rules/formal-bindings.md`
- [x] 1.2 Author `formal/tla/TUIServerLifecycleTrace.tla` + `TestTUIServerLifecycle_TraceHarness` and `rapid`/stress binding tests; verify with `make formal-tla && make formal-traces && make formal-reach`

## 2. `PersistentContainer` & `ACPClientLifecycle` TLA+ Models & Trace Suites

- [x] 2.1 Author `formal/tla/PersistentContainer.tla` + `PersistentContainerTrace.tla` and `TestPersistentContainer_TraceHarness` (via in-process fake `container.Engine` seam), plus correspondence bindings in `internal/runtime/` and `internal/containerplan/`; verify with `make formal-tla && make formal-traces`
- [x] 2.2 Author `formal/tla/ACPClientLifecycle.tla` + `ACPClientLifecycleTrace.tla` and `TestACPClientLifecycle_TraceHarness` (via stdio pipe / fake agent seam), adding `internal/acpclient/**` to `[ci] paths` and `.agents/rules/formal-bindings.md`; verify with `make formal-tla && make formal-traces`

## 3. `ConcurrentModuleEditsTrace` + `agentcmd` + `HostCallbackToken` Handshake Extension

- [x] 3.1 Author `formal/tla/ConcurrentModuleEditsTrace.tla` + `TestConcurrentModuleEdits_TraceHarness` and bind `internal/agentcmd` writing operations under `EditLocks` (adding `internal/agentcmd/**` to `[ci] paths` and `.agents/rules/formal-bindings.md`); verify with `make formal-traces`
- [x] 3.2 Extend `HostCallbackToken.tla` (or extract `SSHServerLifecycle.tla` if state space warrants) to model `publish`/`failStart`/`teardown`/`serveGate`/`acceptConn` handshake and `NoCircularWait` lock ordering, binding `internal/sshserver/server_lifecycle.go` and updating targeted trace mutations; verify with `make formal-tla && make formal-traces`

## 4. CI Budget Calibration, Scoped Mutation Triage, and Docs Sync

- [ ] 4.1 Record `distinct_states` and measured `budget_seconds` in `formal/manifest.toml`, update `.github/workflows/formal-verification.yml` step/job `timeout-minutes` if needed, run `make formal-reach` and scoped `make mutation-formal` with zero additions to shrink-only lists, and update `formal/README.md`; verify with `python3 scripts/test_formal.py && python3 scripts/formal_mutation.py triage --check`

## 5. Completion Gates

- [ ] 5.1 Run repository completion checklist (`.agents/rules/checklist.md`): `make formal`, `make formal-traces`, `make formal-reach`, `make tidy`, `make license-check`, `make lint`, `make test`, `make check-goplint-consumer-routed`, `make check-baseline`, `make check-file-length`, `make check-windows-build`, and `make test-scripts`
