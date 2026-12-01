# Tasks: Harden Formal Mutation Ledger, Correspondence, and Go AST Extraction

## 1. Go AST Extractor (`tools/formalast`) & Suffix Scoping

- [x] 1.1 Implement stdlib-only Go declaration and line-range extractor in `tools/formalast/` (emitting JSON for declarations, receivers, test functions, and body byte/line spans) with Go unit tests; verify with `go test -count=1 ./tools/formalast/...`
- [x] 1.2 Wire `scripts/formal.py` and `scripts/formal_mutation.py` to batch-call `go run ./tools/formalast`, replacing `FUNC_DECL_RE`, `GO_DECL_RE`, `TEST_FUNC_RE`, and column-0 brace scanning; add `tools/formalast/**` to `formal/manifest.toml` `[ci] paths` and verify with `python3 scripts/test_formal.py && python3 scripts/test_formal_mutation.py`
- [x] 1.3 Restrict `FORMAL_RAPID_FILES` in `Makefile` (`formal-rapid-deep`) to `*_formal_test.go` and `*_rapid_test.go`, excluding `*_prop_test.go`; verify with `make -n formal-rapid-deep`

## 2. Correspondence Closure & Golden Regeneration

- [x] 2.1 Resolve all 18 `[correspondence] unresolved_elements` in `.als`/`.tla` tables and `formal/manifest.toml`, empty `unresolved_elements`, and regenerate modified Alloy golden vectors via `make formal-golden`
- [x] 2.2 Bind or re-point all 11 `[triage] binding_gaps` (including re-pointing `HostCallbackToken: Auth` to `Server.admitConn` and resolving `validateDestinationPath`/`unpackRejectsEscape`) and add deterministic sequential `Server.admitConn` coverage in `internal/sshserver/token_formal_test.go`; verify with `python3 scripts/formal.py correspondence && make formal-reach`

## 3. Ledger Consolidation & Drift Cleanup

- [x] 3.1 Triage the 625 `binding-gap` survivors (reclassifying unmodelled I/O error-propagation/wrapping branches to `abstraction` with matching row notes and closing missing verdict/return assertions in bound tests)
- [x] 3.2 Run consolidated `make mutation-formal` and `make mutation-formal-baseline-update` in an isolated clean commit/worktree, emptying `[triage] binding_gaps` and `[triage] orphaned_survivors` and collapsing `formal-bindings.toml` to 1 canonical digest; verify with `python3 scripts/formal_mutation.py triage --check`
- [x] 3.3 Clean up stale `finding = "F5"` on `LockIntegrity.findingF5FreshCacheSync`, update `tasks/next/formal-binding-gaps.md` and `formal/README.md` (exact survivor count, `[ci.budget]`, `VirtualPathHarness`, and `[reach]` CI measurements); verify with `make formal && make formal-traces`

## 4. Completion Gates

- [x] 4.1 Run full completion checklist (`.agents/rules/checklist.md`): `make tidy`, `make license-check`, `make lint`, `make test`, `make check-goplint-consumer-routed`, `make check-baseline`, `make check-file-length`, and `make test-scripts`
