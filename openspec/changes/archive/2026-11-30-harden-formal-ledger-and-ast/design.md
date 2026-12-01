# Design: Harden Formal Mutation Ledger, Correspondence, and Go AST Extraction

## Context

Our formal-infrastructure audit identified four sources of structural friction in the current toolchain:

1. **Regex-based Go parsing in Python (`scripts/formal.py` and `scripts/formal_mutation.py`)**:
   - `scripts/formal.py:1158-1182` relies on `GO_DECL_RE`, `FUNC_DECL_RE`, and `TEST_FUNC_RE`, while `scripts/formal_mutation.py` locates function end lines using column-0 closing braces (`}`). Any build-tagged helper, multi-line signature, or non-standard indentation risks mis-parsing line ranges or missing receiver-qualified methods.
2. **Rapid file discovery coupling (`Makefile:206-232`)**:
   - `FORMAL_RAPID_FILES = $(shell git grep -l pgregory.net/rapid -- '*_test.go')` matches every `_test.go` importing `pgregory.net/rapid`. Adding standalone Go property tests (`expand-go-native-verification`) would cause `formal-rapid-deep` in `.github/workflows/formal-verification.yml:160-163` to run non-formal property suites inside its 2-minute budget.
3. **Open triage debt (`formal/manifest.toml`, `tools/mutation/triage/formal-bindings.toml`, `tasks/next/formal-binding-gaps.md`)**:
   - `formal/manifest.toml:147-226` lists `18` `[correspondence] unresolved_elements`, `11` `[triage] binding_gaps`, `20` `[triage] orphaned_survivors`, and `0` `stale_survivors`.
   - `tools/mutation/triage/formal-bindings.toml` contains `643` survivors (`625` `binding-gap`, `18` `equivalent`, `0` `abstraction`) across `12` fragmented baseline digests (`20` unanchored orphans).
   - `tasks/next/formal-binding-gaps.md:348-361` documents `2` flaky `Server.admitConn` mutants (`86bfda6c2abc7c8d726b6ec84f181a04`, `4f56f81e6eb939b7fb00014854d51bea`) caused by scheduling non-determinism in `TestRevocationRacesAuthenticationSafely`.
4. **Documentation & manifest metadata drift**:
   - `tasks/next/formal-binding-gaps.md:40` reports `647` survivors instead of `643`.
   - `formal/README.md:402-405` states only `[reach]` has `budget_source = "local"`, whereas `VirtualPathHarness` in `formal/manifest.toml` also uses `budget_source = "local"`.
   - `formal/manifest.toml:762-768` (`LockIntegrity.findingF5FreshCacheSync`) retains `finding = "F5"` even though F5 was fixed in `#142` (`formal/README.md:259`).
   - `formal/manifest.toml:99-136` (`[reach]` `budget_seconds = 36`) already soft-overran in CI (`37.1s`).

## Goals / Non-Goals

**Goals:**
- Replace fragile Go regex/brace heuristics in `scripts/formal*.py` with a single, fast, deterministic `go/ast` CLI under `tools/formalast/`.
- Decouple formal deep property tests (`*_formal_test.go`, `*_rapid_test.go`) from standalone Go-native property tests (`*_prop_test.go`).
- Bring `[correspondence] unresolved_elements`, `[triage] binding_gaps`, `[triage] orphaned_survivors`, and `[triage] stale_survivors` to zero, classify unmodelled I/O error-wrapping mutants properly as `abstraction`, stabilize `admitConn`, and unify `formal-bindings.toml` to 1 digest.

**Non-Goals:**
- Changing the `go-mutesting` version (`v2.8.3`) or creating a Windows formal-bindings mutation runner (Linux-only Windows-branch mutants remain explicitly documented as platform-gated `binding-gap` or platform-abstraction until Windows mutation support is scheduled separately).
- Adding new formal models (handled by Wave 2 changes after this cleanup lands).

## Decisions

### D1. Stdlib-only `tools/formalast` invoked via `go run`
- Create `tools/formalast/` using only Go's standard library (`go/ast`, `go/parser`, `go/token`, `encoding/json`) so it adds zero entries to `go.mod` and respects `version-pinning.md`.
- Output one deterministic JSON payload per invocation (batching file paths in a single process call so `scripts/formal.py` / `scripts/formal_mutation.py` incurs only one `go run` call instead of one per file, leveraging Go's build cache).
- `formal.py` and `formal_mutation.py` share one Python wrapper calling `go run ./tools/formalast`; add `tools/formalast/**` to `[ci] paths` in `formal/manifest.toml:40-73` and keep Go + Python unit tests in `tools/formalast/` and `scripts/test_formal*.py`.

### D2. Suffix separation (`*_rapid_test.go` vs `*_prop_test.go`)
- `Makefile:212` narrows `FORMAL_RAPID_FILES` to `git grep -l pgregory.net/rapid -- '*_formal_test.go' '*_rapid_test.go'`.
- `scripts/formal.py:1184` (`BINDING_TEST_SUFFIXES`) remains `("_formal_test.go", "_golden_test.go", "_rapid_test.go", "_trace_test.go")` so `*_prop_test.go` is cleanly excluded from formal correspondence completeness and `formal-rapid-deep`.

### D3. Systematic closure of shrink-only lists and survivor ledger
- **11 `binding_gaps`:** Bind each row to real reaching tests or fix mis-pointed rows as planned in `tasks/next/formal-binding-gaps.md:64-78`:
  - Re-point `HostCallbackToken: Auth` to `Server.admitConn` (retiring dead `Server.ValidateToken` + its 8 `orphaned_survivors`).
  - Re-point `ModulePathContainment: unpackRejectsEscape` or bind `normalizeZIPPath` + `validateDestinationPath` through an `Unpack` path replay (retiring its 12 `orphaned_survivors`).
  - Bind `ConcurrentModuleEdits` (`VendorModules`, `AddRequirement`), `DependencyClosure` (`ModuleRef.Key`, `Resolver.resolveAll`), `HostCallbackToken` (`prepareContainerExecution`), `LockIdentity` (`parseLockFile`), and `ScopeConstruction` (`CheckModuleCollisions`, `moduleIdentityFor`).
- **18 `unresolved_elements`:** Rename model identifiers or table element cells to match exact case-sensitive identifiers in the `.als`/`.tla` sources, regenerate affected Alloy goldens (`make formal-golden`), and re-key any impacted ledger entries.
- **625 `binding-gap` triage:**
  - Add a deterministic sequential `Server.admitConn` binding test in `internal/sshserver/token_formal_test.go` to kill/stabilize the 2 flaky mutants (`86bfda6c2abc7c8d726b6ec84f181a04`, `4f56f81e6eb939b7fb00014854d51bea`).
  - Audit and reclassify I/O error-propagation / error-wrapping survivors (e.g., `copyDir`, `CopyDir`, `atomicWriteFile`, `LoadEnvFile`, `RemoveRequirementIfPresent`, `LockFile.SaveIfChanged`) as `abstraction` with matching row notes (`I/O errors and error-string formatting are not modelled`), while strengthening low-hanging missing assertions (e.g., `commandScopeDecision`, `CommandScope.CanCallTarget`, `Base.TransitionToStopped`).
  - Run one final full `make mutation-formal` + `make mutation-formal-baseline-update` to collapse all 12 digests into 1 canonical digest.
- **Budget & metadata sync:** Convert `LockIntegrity.findingF5FreshCacheSync` to a normal regression mutant (`mutant_of = "f5FixedSync"`, removing `finding = "F5"`), update `tasks/next/formal-binding-gaps.md` counts/status, and update `formal/README.md` + `formal/manifest.toml` `[ci.budget]`, `VirtualPathHarness`, and `[reach]` CI measurements.

## Risks / Trade-offs

- **Risk**: `go run ./tools/formalast` inside `make test-scripts` (`scripts/check-script-tests-worktree-safety.sh`) runs inside a throwaway checkout without warm Go cache if `GOCACHE` isn't shared.
  -> **Mitigation**: Keep `tools/formalast` tiny (1–2 stdlib files, ~150 lines) so cold compile takes `< 0.5s`, and inherit `GOCACHE` in test helpers.
- **Risk**: Updating `.als` correspondence headers changes the model source SHA-256, making golden files stale.
  -> **Mitigation**: Regenerate golden vectors (`make formal-golden`) immediately after editing `.als` headers and verify `make formal` + `python3 scripts/test_formal.py` before the consolidated mutation run.

## Maintainer decisions

- **2026-11-30**: Execute `harden-formal-ledger-and-ast` in Wave 0 so all subsequent formal models (`model-container-discovery-and-audit-policies`, `model-server-container-and-acp-lifecycles`) onboard onto clean `go/ast` tooling, empty shrink-only lists, and a 1-digest baseline.
- **2026-11-30**: Approved triage & architecture choices:
  1. Classify Windows-only branches on the Linux formal-bindings mutation lane (`virtualPathWalker.follow`, `standardVirtualAnchorsForOS`, `virtualPathResolver.resolveNoFollow`, Windows `os.Root` panic branch in `checkModuleFilePhysicalContainment`, and `pathWithin` cross-volume error) as `abstraction` with explicit cross-platform abstraction notes on their correspondence rows.
  2. Keep `ScopeConstruction` `globalChildren` (`IsGlobalModule`) and `RootSrc` (`SourceID`) as `type-symbol` until Wave 2 (`DiscoveryPrecedence.als`).
  3. Empty all `[correspondence] unresolved_elements` (and fail closed in `scripts/formal.py correspondence` and `triage --check`), bind/re-point all 11 `[triage] binding_gaps` (`HostCallbackToken: Auth` -> `Server.admitConn`, `HostCallbackToken: End` -> `ContainerRuntime.prepareContainerExecution`, `ModulePathContainment: unpackInside` -> `normalizeZIPPath` + `validateDestinationPath`), empty `[triage] orphaned_survivors`, remove stale `finding = "F5"` from `LockIntegrity.findingF5FreshCacheSync`, and consolidate `formal-bindings.toml` to 1 canonical digest (`27035e350d60400df7938d6be581fca57d090f181db15709520ac78eee40a4d6`).

## Resolved questions

- **Windows-only survivors on Linux mutation lane**: Classified under `abstraction` with explicit cross-platform OS volume layout / path-separator notes on their correspondence rows.
- **Re-pointing `ScopeConstruction` type-symbol rows**: Kept `globalChildren`/`RootSrc` as `type-symbol` for Wave 2 (`DiscoveryPrecedence.als`).
