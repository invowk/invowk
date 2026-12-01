# Proposal: Harden Formal Mutation Ledger, Correspondence, and Go AST Extraction

## Why

Invowk's formal verification infrastructure has strong fail-closed guarantees, but accumulated technical debt currently weakens trust and slows maintenance:

1. **643 deferred mutation survivors in `tools/mutation/triage/formal-bindings.toml`**: 625 are still labelled `binding-gap` (`0` `abstraction` entries despite many being unmodelled I/O error-propagation paths), spread across 12 fragmented baseline digests. Meanwhile, `formal/manifest.toml` retains 11 `[triage] binding_gaps`, 20 `[triage] orphaned_survivors`, 18 `[correspondence] unresolved_elements`, and 2 flaky `Server.admitConn` mutants.
2. **Fragile regex-based Go parsing in Python (`scripts/formal.py`, `scripts/formal_mutation.py`)**: Symbol, receiver, test-function, and closing-brace line-range extraction relies on `FUNC_DECL_RE`, `GO_DECL_RE`, `TEST_FUNC_RE`, and column-0 `}` heuristics rather than Go's `go/ast` parser.
3. **Rapid file-suffix coupling**: `Makefile`'s `formal-rapid-deep` (`git grep -l pgregory.net/rapid -- '*_test.go'`) currently sweeps *every* test file importing `rapid`, which would pull standalone Go-native property tests (`*_prop_test.go`) into the 2-minute formal deep step.
4. **Documentation and manifest drift**: `tasks/next/formal-binding-gaps.md` cites `647` survivors instead of `643`; `formal/README.md` states only `[reach]` uses `budget_source = "local"` while `VirtualPathHarness` also uses `"local"`; `[ci.budget]` and `[reach]` need fresh CI calibration; and fixed `LockIntegrity.findingF5FreshCacheSync` still carries `finding = "F5"`.

## What Changes

- **Stdlib `go/ast` Go declaration extractor (`tools/formalast/`)**: Replace regex and column-0 brace heuristics in `scripts/formal.py` and `scripts/formal_mutation.py` with a small Go stdlib-only (`go/parser`, `go/ast`) JSON extractor invoked via `go run ./tools/formalast`, tested by Go unit tests and `scripts/test_formal*.py`.
- **Separate formal vs standalone rapid suffixes**: Restrict `make formal-rapid-deep` to `*_formal_test.go` and `*_rapid_test.go` (formal-model bindings), keeping standalone Go property suites (`*_prop_test.go`) decoupled from `formal.py correspondence` and `formal-rapid-deep`.
- **Ledger triage, shrink-list closure, and baseline consolidation**:
  - Reclassify unmodelled I/O/error-wrapping survivors to `abstraction` (with matching correspondence table notes), strengthen bindings to close the 11 `[triage] binding_gaps`, empty `[triage] orphaned_survivors` (20) and `[correspondence] unresolved_elements` (18), and stabilize `Server.admitConn` with a deterministic sequential admit test.
  - Consolidate the 12 fragmented baseline digests into a single canonical baseline digest (`make mutation-formal-baseline-update`).
  - Reconcile doc/manifest drift (`formal/README.md`, `tasks/next/formal-binding-gaps.md`, `LockIntegrity.findingF5FreshCacheSync`, and CI budgets).

## Capabilities

### Modified Capabilities

- `formal-verification-toolchain`: Updates `Layout, targets, and scripts` and `Unresolved model elements are listed and shrink`; adds `AST-based Go declaration extraction` and `Formal and standalone rapid file suffix separation`.
- `mutation-testing`: Adds `Formal-bindings ledger consolidation and abstraction triage` to govern closing the 643-survivor backlog, consolidating digests, and eliminating shrink-only lists.

## Impact

- Tools & Scripts: `tools/formalast/` (new stdlib-only Go helper), `scripts/formal.py`, `scripts/formal_mutation.py`, `scripts/test_formal.py`, `scripts/test_formal_mutation.py`, `scripts/script-tests.sh`.
- Formal Artifacts & Ledger: `formal/manifest.toml`, `formal/README.md`, `formal/alloy/*.als`, `formal/tla/*.tla`, `tools/mutation/triage/formal-bindings.toml`, `tools/mutation/baselines/formal-bindings-baseline.json`, `tasks/next/formal-binding-gaps.md`, and affected binding tests (`internal/sshserver/`, `internal/app/deps/`, `internal/app/moduleops/`, `internal/app/modulesync/`, `pkg/invowkmod/`, `internal/runtime/`).
- Build & CI: `Makefile` (`formal-rapid-deep` scoping), `.github/workflows/formal-verification.yml` (`[ci] paths` covering `tools/formalast/**`).
