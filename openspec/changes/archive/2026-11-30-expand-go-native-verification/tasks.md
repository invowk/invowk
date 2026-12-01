# Tasks: Expand Go-Native Verification (`synctest`, `rapid.StateMachine`, `testing.F`, and `goleak`)

## 1. `testing/synctest` Virtual-Clock Concurrency Suites

- [x] 1.1 Add `*_synctest_test.go` covering real `time.AfterFunc` debounce + skip-if-busy + shutdown in `internal/watch/`, polling/timeout/cancel in `internal/modulelock/`, and `/health` backoff in `internal/tuiclient/` (using in-memory fakes created inside the bubble); verify with `go test -race -count=1 -run Synctest ./internal/watch/ ./internal/modulelock/ ./internal/tuiclient/`
- [x] 1.2 Add `*_synctest_test.go` covering `interactiveRebuildDelay`/`interactiveEscapeFlushDelay` coalescing in `internal/tui/`, `SIGTERM->SIGKILL` escalation in `internal/runtime/` (`native_unix.go`), cancel/close timeouts in `internal/acpclient/`, and token-expiry ticker in `internal/sshserver/`; verify with `go test -race -count=1 -run Synctest ./internal/tui/ ./internal/runtime/ ./internal/acpclient/ ./internal/sshserver/`

## 2. Standalone `rapid` Property & `StateMachine` Suites + Audit Validate Fix

- [x] 2.1 Implement real typed validation in `TriageDisposition.Validate`, `TriageRule.Validate`, and `TriageRationale.Validate` (`internal/audit/triage.go`), update any existing zero-value test fixtures if needed, and add `internal/audit/triage_correlator_prop_test.go` verifying escalation monotonicity and R1–R12 non-suppression; verify with `go test -race -count=1 ./internal/audit/...`
- [x] 2.2 Add `*_prop_test.go` suites (using `rapid.StateMachineActions` for stateful models) in `internal/app/commandsvc/` (`WatchSession`), `internal/runtime/` (`DefaultEnvBuilder`, `virtualHostBinaryPolicy`), `internal/app/execute/` (`ResolveRuntime`), `internal/config/`, `internal/app/llmconfig/`, `pkg/invowkmod/` (`semver`), and `internal/tui/` (`ansiStreamBuffer`); verify with `go test -race -count=1 -run Prop ./internal/app/commandsvc/ ./internal/runtime/ ./internal/app/execute/ ./internal/config/ ./internal/app/llmconfig/ ./pkg/invowkmod/ ./internal/tui/`

## 3. Native Go Fuzzing (`*_fuzz_test.go`) & `scripts/run-fuzz.sh`

- [x] 3.1 Add `*_fuzz_test.go` targets with curated seed corpora across `internal/tui` (`ansiStreamBuffer`), `internal/app/moduleops` (`Unpack`/`normalizeZIPPath`), `internal/uroot` (`tarDerivedPaths`, `cpDerivedPaths`, `checkGzipOutputPaths`), `internal/runtime` (`parseVolumeMountSpec`, `virtual_sh_cd`, `dotenv`), `internal/app/commandadapters` (`componentRequestFromProtocol`), `pkg/invowkmod` (`parseLockFile`, `semver`), `pkg/invowkfile` (`Parse`), `internal/agentcmd` (`PatchInvowkfile`), and `internal/audit` (LLM JSON parsing); verify seed runs with `go test -count=1 -run '^Fuzz' ./...`
- [x] 3.2 Implement `scripts/run-fuzz.sh` (running `-run=^$` per fuzz target) and its unit test `scripts/test_run_fuzz.sh` registered in `scripts/script-tests.sh`; verify with `make test-scripts`

## 4. Goroutine Leak Detection (`go.uber.org/goleak`)

- [x] 4.1 Pin `go.uber.org/goleak` in `go.mod` (`go get`) and add `goleak.VerifyTestMain` in `TestMain` across `internal/tuiserver/`, `internal/sshserver/`, `internal/watch/`, `internal/acpclient/`, and `internal/tui/`; fix any surfaced goroutine leaks and verify with `go test -race -count=1 ./internal/tuiserver/ ./internal/sshserver/ ./internal/watch/ ./internal/acpclient/ ./internal/tui/`

## 5. Make Targets, Weekly Workflow, and Docs Sync

- [x] 5.1 Add `make test-prop-deep` (disjoint `*_prop_test.go` discovery) and `make test-fuzz` (`scripts/run-fuzz.sh`) to `Makefile`, create `.github/workflows/go-native-verification.yml` (weekly + dispatch, crasher upload), and update `.agents/rules/commands.md`, `.agents/skills/go-testing/SKILL.md`, and `.agents/skills/testing/SKILL.md`; verify with `make test-prop-deep PROP_RAPID_CHECKS=1000 && make test-fuzz FUZZ_TIME=2s FUZZ_PKG=./internal/tui/`

## 6. Completion Gates

- [x] 6.1 Run full completion checklist (`.agents/rules/checklist.md`): `make tidy`, `make license-check`, `make lint`, `make test`, `make check-goplint-consumer-routed`, `make check-baseline`, `make check-file-length`, `make check-windows-build`, `make check-agent-docs`, and `make test-scripts`
