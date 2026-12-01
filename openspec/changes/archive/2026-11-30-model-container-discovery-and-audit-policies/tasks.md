# Tasks: Model Container Mount Containment, TUI Exposure Matrix, and Discovery Precedence in Alloy 6

## 1. `TUIExposureMatrix` Alloy Model & Golden Binding

- [x] 1.1 Author `formal/alloy/TUIExposureMatrix.als` with correspondence table, antecedents, rejecting mutants, witnesses, and golden command in `formal/manifest.toml`; add `internal/containerplan/**` to `[ci] paths` and `.agents/rules/formal-bindings.md`
- [x] 1.2 Generate format-2 golden vectors (`make formal-golden`) and write `internal/containerplan/tui_exposure_golden_test.go` validating every fact combination against `containerplan` and `tuiserver` bind plans; seed calibration and verify with `make formal-alloy && go test -count=1 ./internal/containerplan/`

## 2. `ContainerMountContainment` Alloy Model & Materialised Bindings

- [x] 2.1 Author `formal/alloy/ContainerMountContainment.als` (3-tier mount ceilings, workspace mounts, relative/absolute/named volumes, symlink containment, container workdir) with manifest commands, antecedents, mutants, and witnesses
- [x] 2.2 Generate format-2 golden vectors (`make formal-golden`) and write `internal/runtime/container_mounts_golden_test.go` + `container_mounts_rapid_test.go` reusing `internal/testutil/fstree` (`Cache`, `Probe`, `Require`); seed calibration and verify with `go test -race -count=1 -run ContainerMount ./internal/runtime/`

## 3. `DiscoveryPrecedence` Alloy Model & Bindings

- [x] 3.1 Author `formal/alloy/DiscoveryPrecedence.als` (6-level precedence, `os.SameFile` deduplication, `mergeDuplicateModule`, `CheckModuleCollisions`, `DiscoveredCommandSet.Analyze`) with manifest commands, antecedents, mutants, witnesses, and calibration
- [x] 3.2 Generate format-2 golden vectors (`make formal-golden`) and write `internal/discovery/discovery_precedence_golden_test.go` + `discovery_precedence_rapid_test.go`; verify with `go test -race -count=1 -run DiscoveryPrecedence ./internal/discovery/`

## 4. Scoped Formal Mutation Triage & Gate Verification

- [x] 4.1 Run `make formal`, `make formal-reach`, `make formal-rapid-deep`, and scoped `make mutation-formal` on newly bound functions, triaging any unmodelled I/O-error survivors cleanly with zero additions to `[triage] binding_gaps` or `[correspondence] unresolved_elements`; update `formal/README.md` and verify `python3 scripts/formal_mutation.py triage --check`

## 5. Completion Gates

- [x] 5.1 Run repository completion checklist (`.agents/rules/checklist.md`): `make formal`, `make formal-reach`, `make tidy`, `make license-check`, `make lint`, `make test`, `make check-goplint-consumer-routed`, `make check-baseline`, `make check-file-length`, `make check-windows-build`, and `make test-scripts`

## Maintainer Decisions (2026-11-30)

- `parseVolumeMountSpec` syntax edge cases remain in C4 fuzzing (`internal/runtime/container_mounts_fuzz_test.go`); `ContainerMountContainment.als` models the classified `(SourceKind, HostPath, Target, Options)` semantics.
- `DiscoveryPrecedence.als` aligns with `ScopeConstruction`'s `globalChildren`/`RootSrc` boundary.
- All three new models start with `budget_source = "local"` (`ceil(3 * local_s)`) in `formal/manifest.toml`.
