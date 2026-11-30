# Tasks: Fix TUI Server Lifecycle Races and Virtual Binary Policy Bypass

## 1. Harden `internal/tuiserver/server.go` Lifecycle

- [x] 1.1 Introduce `srvMu` and `stopMu` synchronization in `internal/tuiserver/server.go` (`Start`, `Stop`, `serveListeners`, `ListenAddrs`, `Port`) and ensure `s.base.AddGoroutine()` executes before `s.base.TransitionToRunning()` so `WaitForShutdown()` cannot race `AddGoroutine()`
- [x] 1.2 Guarantee `closeRequestChannel()` runs only after `http.Server.Shutdown` / `Close` and `s.base.WaitForShutdown()` have drained all `handleTUI` goroutines, and serialize concurrent `Stop()` calls via `stopMu`
- [x] 1.3 Add deterministic `-race` regression tests in `internal/tuiserver/` covering double-`Stop` during in-flight `POST /tui`, concurrent `Start`/`Stop`, and listener serve error cleanup; verify with `go test -race -count=20 ./internal/tuiserver/`

## 2. Harden `virtualHostBinaryPolicy` in `internal/runtime/virtual_policy.go`

- [x] 2.1 Resolve the open question on `BinaryLookupModeHost` path-qualified calls vs `PATH` directories and audit existing `internal/runtime/` and `tests/cli/testdata/` callers of `virtualHostBinaryPolicy` before editing `internal/runtime/virtual_policy.go`
- [x] 2.2 Enforce `isExecutable(info)` for path-qualified lookups in `lookup()` (`internal/runtime/virtual_policy.go`) and enforce physical symlink canonicalization (`filepath.EvalSymlinks`) plus directory/explicit-path containment in `allows()` across `BinaryLookupModeStrict` and `BinaryLookupModeHost`
- [x] 2.3 Add unit tests in `internal/runtime/` and CLI testscript coverage in `tests/cli/` for `./git`, `/tmp/.../git`, symlinked allowlisted absolute paths, and `0o644` non-executable files under `strict` and `host`; verify with `go test -race -count=1 ./internal/runtime/ ./tests/cli/...`

## 3. Completion Gates

- [x] 3.1 Run repository completion checklist (`.agents/rules/checklist.md`): `make tidy`, `make license-check`, `make lint`, `make test`, `make check-goplint-consumer-routed`, `make check-baseline`, `make check-file-length`, `make check-windows-build`, and `make test-scripts`
