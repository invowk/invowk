# Design: Expand Go-Native Verification (`synctest`, `rapid.StateMachine`, `testing.F`, and `goleak`)

## Context

Invowk targets `go 1.27.4` (`go.mod:3`) and already depends on `pgregory.net/rapid v1.3.0` (`go.mod:38`), yet current Go-native verification leaves substantial coverage on the table:
- **Zero `testing/synctest` tests**: Time-dependent concurrent logic currently relies on custom fake schedulers (`internal/watch/watcher_formal_test.go:24-60`), wall-clock timeouts, or untested polling loops (`internal/modulelock/`, `internal/runtime/native_unix.go:21-60`, `internal/acpclient/client.go:31-65`, `internal/tui/interactive_model.go:18-27`).
- **Zero `rapid.StateMachineActions` suites**: All 6 existing `rapid` test files draw action slices manually (`internal/core/serverbase/base_formal_test.go:141-171`), and pure precedence algebras (`DefaultEnvBuilder`, `ResolveRuntime`, `config.SelectSource`, `llmconfig.Resolve`, `semver`, `audit/correlator`+`triage`) lack property suites.
- **No-op triage validation stubs**: `internal/audit/triage.go:77,83,89` implements `TriageDisposition.Validate()`, `TriageRule.Validate()`, and `TriageRationale.Validate()` as stub `return nil`.
- **Only 1 `testing.F` fuzz target**: `FuzzUrootCommandOperands` in `internal/uroot/registry_operands_parity_test.go:355-370` is the sole fuzz test in the repository; parsers and boundary decoders in `tui/interactive_ansi_buffer.go`, `moduleops/packaging.go`, `uroot/registry_derived.go`, `runtime/container_mounts.go`, `runtime/virtual_sh_cd.go`, `runtime/dotenv.go`, `commandadapters/interactive_protocol.go`, `invowkmod`, `invowkfile`, `agentcmd`, and `audit` have zero fuzz targets.
- **Zero `goleak` checks**: Concurrent real-I/O packages (`tuiserver`, `sshserver`, `watch`, `acpclient`, `tui`) rely on ad-hoc per-test cleanup checks rather than `go.uber.org/goleak` `TestMain` verification.

## Goals / Non-Goals

**Goals:**
- Deploy `testing/synctest`, `rapid.StateMachineActions`, `rapid` properties, native `testing.F` fuzz targets, and `goleak.VerifyTestMain` to every subsystem where empirical ROI is high.
- Keep `make test` and PR CI (`ci.yml`) fast and duplication-free: every `*_synctest_test.go`, `*_prop_test.go` (default 100 rapid checks), `*_fuzz_test.go` seed run, and `goleak` check runs automatically inside existing test legs, while deep rapid (`10,000` checks) and timed fuzzing run in disjoint targets (`make test-prop-deep`, `make test-fuzz`) and a weekly/dispatch workflow.

**Non-Goals:**
- Refactoring real OS I/O layers into artificial mocks *solely* to fit `synctest` (real OS I/O stays covered by real tests + `goleak` + TLA+ traces).
- Adopting `FizzBee`, `gosim`, `Antithesis`, `go-check-sumtype` (redundant with `goplint`), or blocking `NilAway` CI gates.
- Adopting `Porcupine` upfront (deferred on-demand if multi-writer linearizability beyond `ConcurrentModuleEdits.tla` becomes necessary).

## Decisions

### D1. File-naming contract and strict separation from formal bindings
- `*_synctest_test.go`: virtual-clock concurrency tests using `testing/synctest.Test` and `synctest.Wait`. All channels, fake clocks/backends, and timers are created *inside* the `synctest.Test` closure (never sharing `t.TempDir()` OS watchers or outside-bubble channels).
- `*_prop_test.go`: standalone Go-native `pgregory.net/rapid` property and `rapid.StateMachineActions` tests (not bound to `formal/` models, ignored by `formal.py correspondence` and `make formal-rapid-deep` via `harden-formal-ledger-and-ast`).
- `*_fuzz_test.go`: native `testing.F` targets with curated seed corpora (including adversarial inputs in `testdata/fuzz/<FuzzTarget>/`).

### D2. `testing/synctest` target matrix and boundary discipline
Cover strictly in-memory/channel/timer seams (never real TCP/fsnotify/flock/exec inside the bubble):
1. `internal/watch`: real `time.AfterFunc` debounce + skip-if-busy + `Close()`/`Run()` races (`newWithBackend` with in-bubble fake backend).
2. `internal/modulelock`: polling loop (`100ms`), `5m` timeout, `onBusy` once-only firing, context cancel cleanup via in-memory lock probe seam.
3. `internal/tuiclient`: `/health` preflight polling and `reachTimeout` / retry with in-memory `http.RoundTripper` (no real TCP socket inside the bubble).
4. `internal/tui`: `interactiveRebuildDelay` (`16ms`) batching and `interactiveEscapeFlushDelay` (`25ms`, `internal/tui/interactive_model.go:21-26`) coalescing in `interactiveModel`.
5. `internal/runtime` (`native_unix.go`): `gracePeriod` `SIGTERM -> SIGKILL` escalation and `pgidPollInterval` (`10ms`) / `pgidKillWait` (`1s`) loop using an injected process/signal fake seam.
6. `internal/acpclient`: `agentProcess.close` shutdown timeout and cancel-drain window over `io.Pipe` / fake process wait channel.
7. `internal/sshserver`: `cleanupExpiredTokens` ticker lifecycle on fake clock.

### D3. `rapid` + `StateMachine` + `internal/audit/triage.go` fixes
- Implement real validation in `TriageDisposition.Validate()`, `TriageRule.Validate()`, and `TriageRationale.Validate()` (`internal/audit/triage.go:77-89`) matching Invowk's typed-error pattern (`Invalid*Error` wrapping sentinel errors).
- Cover 8 standalone property surfaces in `*_prop_test.go`:
  1. `WatchSession` state machine (`rapid.StateMachineActions`, `internal/app/commandsvc`).
  2. `DefaultEnvBuilder.Build` 10-level precedence + `INVOWK_*`/`OSC7577_TOKEN` stripping (`internal/runtime`).
  3. `virtualHostBinaryPolicy` strict/host/wildcard/absolute matrix (`internal/runtime`).
  4. `ResolveRuntime` precedence + `projectVariadicArgEnvVars` (`internal/app/execute`).
  5. `config.SelectSource` fail-closed precedence (`internal/config`) + `llmconfig.Resolve` (`internal/app/llmconfig`).
  6. `Version.Compare` total-order axioms & `Constraint.Matches` (`pkg/invowkmod`).
  7. `Correlator` escalation monotonicity + `R1`–`R12` never-suppress-critical invariants (`internal/audit`).
  8. `ansiStreamBuffer` chunk-splitting equivalence and `(state, utf8Remaining)` invariant (`internal/tui/interactive_ansi_buffer.go:84-86`).

### D4. 11 native `testing.F` fuzz targets & `scripts/run-fuzz.sh`
- Keep `FuzzUrootCommandOperands` (`internal/uroot/registry_operands_parity_test.go:355`) and add 11 fuzz targets (`tui` ANSI buffer, `moduleops` ZIP `Unpack`/`normalizeZIPPath`, `uroot` `tarDerivedPaths`/`cpDerivedPaths`/`checkGzipOutputPaths`, `runtime` `parseVolumeMountSpec`, `runtime` `virtual_sh_cd`, `runtime` `dotenv`, `commandadapters` `componentRequestFromProtocol`, `invowkmod` `parseLockFile` + `semver`, `invowkfile` `Parse`, `agentcmd` `PatchInvowkfile`, `audit` LLM JSON response parser).
- Implement `scripts/run-fuzz.sh` (covered by `scripts/test_run_fuzz.sh` registered in `scripts/script-tests.sh`): iterates packages declaring `func Fuzz*`, runs each target with `go test -run=^$ -fuzz=^<Target>$ -fuzztime=<FUZZ_TIME> <pkg>` so unit tests never re-run during fuzzing. Expose via `make test-fuzz` (`FUZZ_TIME ?= 15s`, `FUZZ_TARGET ?= Fuzz`, `FUZZ_PKG ?= ./...`).

### D5. `goleak` via `TestMain` (no `VerifyNone` in `t.Parallel()` tests)
- Pin `go.uber.org/goleak` in `go.mod` via `go get` and add `TestMain(m *testing.M) { goleak.VerifyTestMain(m) }` in `internal/tuiserver`, `internal/sshserver`, `internal/watch`, `internal/acpclient`, and `internal/tui` (filtering documented third-party/stdlib persistent goroutines only if explicitly justified with comments). Using `VerifyTestMain` preserves full `t.Parallel()` safety.

### D6. Disjoint automation & weekly workflow
- `Makefile` adds:
  - `test-prop-deep` (`PROP_RAPID_CHECKS ?= 10000`) discovering only `*_prop_test.go` importing `pgregory.net/rapid` — zero overlap with `make formal-rapid-deep` (`*_formal_test.go`, `*_rapid_test.go`), even when a single package (such as `internal/runtime/`) hosts both formal rapid files and standalone `*_prop_test.go` files, because the `-run` alternation is built exclusively from the discovered file suffix set.
  - `test-fuzz` calling `scripts/run-fuzz.sh`, which iterates package-by-package (`go test -fuzz=` only accepts one package per invocation) and target-by-target with `-run=^$` so unit tests never re-run during fuzzing.
- Add `.github/workflows/go-native-verification.yml` triggered on `schedule` (`cron: "17 4 * * 2"`) and `workflow_dispatch`, running `make test-prop-deep` and `make test-fuzz FUZZ_TIME=20s` with `permissions: contents: read`, unique `concurrency`, explicit step/job `timeout-minutes`, and artifact upload for `**/testdata/fuzz/` on failure.

## Risks / Trade-offs

- **Risk**: `goleak.VerifyTestMain` flags pre-existing background goroutines in third-party dependencies (e.g., `fsnotify`, `charm.land/ssh`, `openai-go` HTTP idle connections) or a real leak in an unrelated test.
  -> **Mitigation**: Run `go test -race -count=1` package-by-package when enabling `VerifyTestMain`; fix any real Invowk leaks surfaced and document any unavoidable stdlib/transport `goleak.IgnoreTopFunction` with exact reason.
- **Risk**: `synctest.Test` panics on deadlock if any helper spawns a goroutine touching an external channel or unclosed timer.
  -> **Mitigation**: Restrict `*_synctest_test.go` strictly to self-contained in-bubble seams and document bubble rules in `.agents/skills/go-testing/SKILL.md`.

## Maintainer decisions

- **2026-11-30**:
  - Adopt Go-native verification (`testing/synctest`, `rapid.StateMachineActions`, `*_prop_test.go`, `*_fuzz_test.go`, `go.uber.org/goleak`) with strict suffix separation and a weekly/dispatch workflow so PR CI (`ci.yml`, `formal-verification.yml`) stays fast and zero-duplication.
  - Weekly `.github/workflows/go-native-verification.yml` runs `make test-prop-deep` and `make test-fuzz FUZZ_TIME=20s` (15m job timeout, pinned action versions/SHAs, strict `permissions`).
  - `goleak.VerifyTestMain` runs on Linux/macOS/Windows across all 5 packages (`tuiserver`, `sshserver`, `watch`, `acpclient`, `tui`), using explicit `goleak.IgnoreTopFunction` only if a documented stdlib/third-party goroutine requires it.
  - Suffix separation: all new standalone `rapid` suites MUST be named `*_prop_test.go` (never `*_rapid_test.go` or `*_formal_test.go`, which are formal-bindings gated by `scripts/formal.py` and `make formal-rapid-deep`).
  - `acpclient` boundary: preserve `runFakeAgentProcess` subprocess `TestMain` mode when integrating `goleak.VerifyTestMain`, and keep new `synctest` tests in `internal/acpclient` purely in-memory inside the `synctest.Test` bubble (avoiding subprocess timing races).

## Open questions

- **Weekly CI fuzzing budget**: Confirm `FUZZ_TIME=20s` per fuzz target (`~12 * 20s = 4m`) fits comfortably inside a 15-minute `go-native-verification.yml` job timeout.
- **OS matrix for `goleak`**: Confirm `VerifyTestMain` passes cleanly on Windows (`windows-latest`) and macOS (`macos-15`) where `fsnotify` / `conpty` / `kqueue` may spawn platform-specific watchers if any test leaves them unclosed.
