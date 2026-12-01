# Spec Delta: go-native-verification

## Purpose

Establishes comprehensive Go-native verification across Invowk—covering deterministic virtual-clock concurrency tests (`testing/synctest`), standalone `rapid` property and `StateMachine` suites, native `testing.F` fuzzing, and `goleak` goroutine leak checking—with disjoint Make targets and scheduled CI that avoid duplicating or slowing regular test runs.

## ADDED Requirements

### Requirement: Deterministic virtual-clock concurrency testing with synctest
Invowk SHALL use Go's standard `testing/synctest` in `*_synctest_test.go` for concurrent components whose timers, channels, and synchronization operate in memory, and SHALL NOT route real OS I/O or external mutex contention into `synctest` bubbles.

#### Scenario: Watch debounce and timer re-arming run under real AfterFunc
- **WHEN** `TestWatch_Synctest*` executes `Watcher.Run` with a long debounce duration inside `synctest.Test` over an in-memory backend created in the bubble
- **THEN** virtual time SHALL advance deterministically to exercise skip-if-busy timer re-arming and clean shutdown in milliseconds under `-race`

#### Scenario: Concurrent timer and backoff subsystems are covered
- **WHEN** `make test` runs across `internal/modulelock`, `internal/tuiclient`, `internal/tui`, `internal/runtime`, `internal/acpclient`, and `internal/sshserver`
- **THEN** deterministic `synctest` tests SHALL exercise polling backoff, shutdown/cancel timers, signal escalation windows, and token-expiry ticks without wall-clock sleeps

### Requirement: Standalone rapid property and StateMachine suites
Invowk SHALL test pure precedence algebras, state machines, and stream invariants using `pgregory.net/rapid` (including `rapid.StateMachineActions`) in `*_prop_test.go` files kept separate from formal-model binding suffixes.

#### Scenario: Triage disposition, rule, and rationale validation is enforced
- **WHEN** `TriageDisposition.Validate`, `TriageRule.Validate`, or `TriageRationale.Validate` is called on invalid or empty values
- **THEN** each method SHALL return an explicit typed error rather than a no-op `nil`, and `internal/audit` property suites SHALL verify escalation and R1–R12 non-suppression invariants

#### Scenario: Pure algebras and stream invariants run under rapid
- **WHEN** `*_prop_test.go` suites execute across `commandsvc`, `runtime`, `execute`, `config`, `llmconfig`, `invowkmod`, `audit`, and `tui`
- **THEN** they SHALL verify 10-level env precedence, runtime resolution, config precedence, semver total-order axioms, and `ansiStreamBuffer` chunk-splitting equivalence

### Requirement: Native Go fuzzing for parsers and adversarial boundaries
Invowk SHALL maintain native `testing.F` fuzz targets with curated seed corpora in `*_fuzz_test.go` files across all high-risk parsing, path-derivation, archive extraction, and wire-protocol boundaries.

#### Scenario: Fuzz seed corpora run during normal unit tests
- **WHEN** `make test` or `make test-short` runs
- **THEN** every `Fuzz*` target's seed corpus SHALL execute as a fast regression check across `tui`, `moduleops`, `uroot`, `runtime`, `commandadapters`, `invowkmod`, `invowkfile`, `agentcmd`, and `audit`

#### Scenario: Targeted fuzzing skips ordinary unit tests
- **WHEN** `make test-fuzz` invokes `scripts/run-fuzz.sh`
- **THEN** each matched fuzz target SHALL run with `-run=^$` so ordinary unit tests are not duplicated during fuzzing

### Requirement: Goroutine leak detection for concurrent real-I/O packages
Invowk SHALL integrate pinned `go.uber.org/goleak` via `TestMain` (`goleak.VerifyTestMain`) in concurrent packages that perform real OS, network, or subprocess I/O outside `synctest` bubbles.

#### Scenario: Leaked goroutine fails package tests
- **WHEN** any test in `internal/tuiserver`, `internal/sshserver`, `internal/watch`, `internal/acpclient`, or `internal/tui` exits leaving an unexpected background goroutine alive
- **THEN** `goleak.VerifyTestMain` SHALL fail that package run and identify the leaked goroutine stack

### Requirement: Disjoint deep property and fuzz automation without PR duplication
Invowk SHALL provide `make test-prop-deep` (scoped strictly to `*_prop_test.go`) and `make test-fuzz` plus a scheduled/dispatch CI workflow, keeping pull-request `ci.yml` and `formal-rapid-deep` free of duplicate runs.

#### Scenario: Deep property target is disjoint from formal-rapid-deep
- **WHEN** `make test-prop-deep` and `make formal-rapid-deep` are planned or executed
- **THEN** `make test-prop-deep` SHALL select only `*_prop_test.go` files while `make formal-rapid-deep` selects only `*_formal_test.go` and `*_rapid_test.go` files, with zero test overlap

#### Scenario: Weekly CI runs deep properties and fuzzing off the PR critical path
- **WHEN** `.github/workflows/go-native-verification.yml` runs on weekly schedule or `workflow_dispatch`
- **THEN** it SHALL run `make test-prop-deep` and bounded `make test-fuzz`, uploading any crasher under `testdata/fuzz/` on failure
