# Proposal: Expand Go-Native Verification (`synctest`, `rapid.StateMachine`, `testing.F`, and `goleak`)

## Why

Invowk currently uses **zero** `testing/synctest` tests (available natively in `go 1.27.4`), **zero** `rapid.StateMachineActions` suites, **zero** goroutine leak checks (`goleak`), and only **1** native Go fuzz test (`FuzzUrootCommandOperands` in `internal/uroot/registry_operands_parity_test.go:355`). Meanwhile, dozens of concurrency timers, multi-level precedence algebras, state machines, and adversarial byte/archive/CUE parsers rely solely on hand-crafted example unit tests.

Empirical PoCs executed on `2026-11-30` proved massive return with zero JVM weight:
- **PoC 2 (`testing/synctest`)**: Tested `Watcher.Run` with `Debounce: time.Hour` and the **real** `time.AfterFunc` scheduler under `-race` in `0.00s` (total package `1.016s`), exercising skip-if-busy re-arming without fake timers.
- **PoC 3a (`rapid.StateMachineActions`)**: Replaced manual action-slice loops on `serverbase.Base` in `18.33ms` across 100 runs with stateful per-step invariant `Check` and cleaner shrinking.
- **PoC 3c (`rapid` on `ansiStreamBuffer`)**: Verified chunk-splitting equivalence and the 16-state VT/UTF-8 invariant (`internal/tui/interactive_ansi_buffer.go:84-86`) across `1,000` runs in `1.90ms`.

At the same time, introducing Go-native property, fuzz, and leak tests must **not** slow down `make test` / PR CI, duplicate `make formal-rapid-deep`, or re-run unit tests during fuzzing.

## What Changes

- **Deterministic virtual-clock tests (`*_synctest_test.go`)**: Adopt `testing/synctest` across memory/channel/timer-bound concurrent paths (`internal/watch`, `internal/modulelock`, `internal/tuiclient`, `internal/tui` interactive timers, `internal/runtime/native_unix.go` cancellation escalation, `internal/acpclient` shutdown/cancel timeouts, `internal/sshserver` token-expiry ticker), explicitly keeping real OS I/O (`fsnotify`, TCP, `flock`, real subprocesses) outside `synctest` bubbles.
- **Standalone property & `StateMachine` suites (`*_prop_test.go`)**: Add `pgregory.net/rapid` suites (using `rapid.StateMachineActions` where stateful) covering `WatchSession`, `DefaultEnvBuilder` 10-level precedence + secret stripping, `ResolveRuntime`, `config.SelectSource` + `llmconfig.Resolve`, `semver` total-order axioms, `internal/audit` Correlator escalation + R1–R12 non-suppression invariants (fixing the no-op `Validate()` stubs in `internal/audit/triage.go:77-89`), `ansiStreamBuffer`, and `virtualHostBinaryPolicy`.
- **Native Go fuzzing (`*_fuzz_test.go`)**: Add 11 fuzz targets with curated seed corpora across all high-risk parsers and security boundaries (`ansiStreamBuffer`, `packaging.Unpack`/`normalizeZIPPath`, `tarDerivedPaths`/`cpDerivedPaths`/`checkGzipOutputPaths`, `parseVolumeMountSpec`, `virtual_sh_cd`, `dotenv`, `componentRequestFromProtocol`, `parseLockFile`, `semver`, `invowkfile.Parse`, `PatchInvowkfile`, and audit LLM JSON parsing).
- **Goroutine leak detection (`go.uber.org/goleak`)**: Add pinned `go.uber.org/goleak` to `go.mod` and wire `goleak.VerifyTestMain(m)` in `TestMain` across real-I/O concurrent packages (`tuiserver`, `sshserver`, `watch`, `acpclient`, `tui`).
- **Zero-duplication Make & CI integration**:
  - `make test` and `make test-short` run `*_synctest_test.go`, `*_prop_test.go` (default 100 rapid checks), `*_fuzz_test.go` seed corpora, and `goleak` once with zero extra PR CI steps.
  - Add `make test-prop-deep` (`PROP_RAPID_CHECKS ?= 10000`) scoped strictly to `*_prop_test.go` (100% disjoint from `make formal-rapid-deep`).
  - Add `make test-fuzz` backed by `scripts/run-fuzz.sh` (passing `-run=^$` so unit tests are never re-run during fuzzing), tested under `scripts/script-tests.sh`.
  - Add a scheduled/dispatch `.github/workflows/go-native-verification.yml` workflow for deep property runs and fuzzing without slowing pull requests.

## Capabilities

### New Capabilities

- `go-native-verification`: Defines repository conventions, target coverage surfaces, zero-duplication Make targets (`test-prop-deep`, `test-fuzz`), `goleak` lifecycle enforcement, and weekly CI execution for Go-native verification suites.

## Impact

- Dependencies: `go.mod` / `go.sum` (pinned `go.uber.org/goleak`; `pgregory.net/rapid v1.3.0` and `testing/synctest` already present).
- Code: `internal/audit/triage.go` (replace no-op `Validate()` methods on `TriageDisposition`, `TriageRule`, `TriageRationale`).
- Tests: new `*_synctest_test.go`, `*_prop_test.go`, `*_fuzz_test.go`, and `TestMain` (`goleak`) files across `internal/` and `pkg/`.
- Automation & Docs: `Makefile`, `scripts/run-fuzz.sh`, `scripts/test_run_fuzz.sh`, `scripts/script-tests.sh`, `.github/workflows/go-native-verification.yml`, `.agents/rules/commands.md`, `.agents/skills/go-testing/SKILL.md`, `.agents/skills/testing/SKILL.md`.
