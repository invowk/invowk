# Spec Delta: formal-verification-toolchain

## MODIFIED Requirements

### Requirement: Layout, targets, and scripts
The layout SHALL be:
- models under `formal/alloy/` and `formal/tla/`;
- the manifest at `formal/manifest.toml`;
- tools under `bin/formal/`;
- reports under `artifacts/formal/`.

No Go package SHALL be placed under `formal/`. Invowk SHALL expose `make formal`, `make formal-alloy`, `make formal-tla`, `make formal-traces`, `make formal-golden`, and `make formal-rapid-deep`. `make formal-rapid-deep` SHALL scope its package and test discovery strictly to formal-binding test files (`*_formal_test.go` and `*_rapid_test.go`).

#### Scenario: Ordinary builds need no formal tooling
- **WHEN** a contributor runs `make build`, `make test`, or `make lint` without Java or formal jars
- **THEN** those targets SHALL succeed, rapid tests SHALL run as ordinary Go tests, and trace harnesses SHALL skip

#### Scenario: Deep rapid mode is scoped
- **WHEN** `make formal-rapid-deep` runs
- **THEN** it SHALL set `RAPID_CHECKS` to at least 100 times rapid's default, and run only the packages and tests declared in `*_formal_test.go` and `*_rapid_test.go` files that import `pgregory.net/rapid`

#### Scenario: Reports are not tracked
- **WHEN** the runner or rapid writes reports, traces, or failure files
- **THEN** they SHALL go under `artifacts/formal/` or `testdata/rapid/`, both ignored by `.gitignore`

## ADDED Requirements

### Requirement: Empty unresolved model elements after ledger closure
Once the initial naming drift in `formal/manifest.toml` is resolved, `[correspondence] unresolved_elements` SHALL remain empty and `scripts/formal.py correspondence` plus `triage --check` SHALL fail on any entry present in that list.

#### Scenario: Empty unresolved elements list passes
- **WHEN** every correspondence row's leading identifier resolves in its model source or manifest commands and `[correspondence] unresolved_elements` is empty
- **THEN** `scripts/formal.py correspondence` SHALL pass

#### Scenario: Re-introduced unresolved element fails closed
- **WHEN** `[correspondence] unresolved_elements` contains any entry or a correspondence row's leading identifier fails to resolve
- **THEN** `scripts/formal.py correspondence` SHALL fail and name the offending model and element

### Requirement: AST-based Go declaration extraction
`scripts/formal.py` and `scripts/formal_mutation.py` SHALL obtain Go symbol declarations, receiver methods, test names, and function line ranges from a stdlib-only Go `go/ast` extractor under `tools/formalast/`, rather than Python regex or column-zero brace scanning.

#### Scenario: Receiver and line range extraction uses Go AST
- **WHEN** correspondence checking, reach gating, or mutation planning inspects a Go file containing nested blocks, closures, or build-tagged declarations
- **THEN** `tools/formalast` SHALL report exact AST line ranges, receiver types, and test names without misclassifying unformatted or nested braces

#### Scenario: AST extractor is covered by script and Go tests
- **WHEN** `make test` and `make test-scripts` run
- **THEN** Go unit tests for `tools/formalast` and `scripts/test_formal.py` / `scripts/test_formal_mutation.py` SHALL verify extraction accuracy and fail-closed error handling

### Requirement: Formal and standalone rapid file suffix separation
Invowk SHALL distinguish formal-model-bound property files (`*_rapid_test.go`, `*_formal_test.go`) from standalone Go-native property files (`*_prop_test.go`). Only formal-binding suffixes SHALL be gated by correspondence completeness and `make formal-rapid-deep`.

#### Scenario: Standalone property test file is ignored by correspondence completeness
- **WHEN** a package adds a `*_prop_test.go` file that imports `pgregory.net/rapid` without being tabled in `formal/`
- **THEN** `scripts/formal.py correspondence` and `make formal-rapid-deep` SHALL ignore that file and pass without requiring a correspondence row
