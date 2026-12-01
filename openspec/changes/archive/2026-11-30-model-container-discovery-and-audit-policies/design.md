# Design: Model Container Mount Containment, TUI Exposure Matrix, and Discovery Precedence in Alloy 6

## Context

Three relational policy surfaces in Invowk share the exact structural profile of the existing Alloy models (`ScopeConstruction.als`, `ModulePathContainment.als`, `VirtualPathHarness.als`), yet currently lack Alloy verification:

1. **Container mount containment (`internal/runtime/container_mounts.go:20-90`, `internal/discovery/trust_tier.go:10-56`):**
   - `MountTrustTier` defines three containment ceilings (`contained`, `local-cwd`, `include`), pairing with `WorkspaceMount`, `ResolvedContainerVolume` (`named`, `relative`, `absolute`), and `WorkDir` validation (`ErrContainerMountPolicy`, `ErrContainerModuleAbsoluteVolume`, `ErrContainerWorkDirNotMounted`).
   - Today only `Invowkfile.GetEffectiveWorkDir` is bound in `ModulePathContainment.als`; the 3-tier ceiling rules, relative-volume resolution, symlink escapes, and workdir-inside-mount invariants are unmodelled.
2. **TUI server network exposure (`internal/containerplan/tuiexposure.go:16-160`, `internal/tuiserver/bindplan.go`):**
   - `TUINetworkFacts` (`Container`, `Sandbox`, `FlatpakNetwork`, `QueryError`, `Engine`, `RemoteEndpoint`, `DockerDesktop`, `Rootless`, `PastaAvailable`, `PersistentTarget`, `BridgeGateway`, `GatewayLocal`, `PodmanBackend`) maps onto 13 discrete matrix rows (`TUIRowHostRuntime`..`TUIRowUnknown`) and three plan kinds (`TUIPlanNarrow`, `TUIPlanWide`, `TUIPlanRefused`).
   - Small, finite, security-critical domain ideal for exhaustive Alloy enumeration (`< 5s` golden generation and `< 0.5s` Go replay).
3. **6-level discovery precedence & physical deduplication (`internal/discovery/discovery_files.go:33-120`, `discovery_module_dedupe.go:22-60`, `discovery.go:20-70`, `discovery_commands.go`):**
   - `DiscoverAll` scans 6 ordered precedence levels (`internal/discovery/discovery_files.go:96-112`), deduplicating top-level physical directories via `os.SameFile` (`discovery_module_dedupe.go:13-32`), merging `IsGlobalModule`, `CommandNamespace`, and vendored children (`mergeDuplicateModule`), then running `CheckModuleCollisions` and `DiscoveredCommandSet.Analyze`.
   - `ScopeConstruction.als` assumes these uniqueness and identity invariants without proving them over `discovery`.

## Goals / Non-Goals

**Goals:**
- Model all three policies independently in `formal/alloy/` with non-tautological independent policy predicates, antecedents, rejecting mutants, witnesses, calibrations, and format-2 golden vectors.
- Reuse `internal/testutil/fstree` (`Cache`, `Probe`, `Require`) for `ContainerMountContainment` materialisation, keeping golden replay well under `30s` on Linux/macOS and compressed `.json.gz` under `600 KB`.
- Keep shrink-only `[triage]` and `[correspondence] unresolved_elements` lists at zero (enabled by `harden-formal-ledger-and-ast` in Wave 0).

**Non-Goals:**
- Modeling `internal/audit/` (`Correlator` + `R1`–`R12`) in Alloy — better served by `rapid` properties in `expand-go-native-verification` without adding golden-enumeration runtime to `make formal`.
- Re-modeling OS junction internals inside `ContainerMountContainment` golden enumeration if intractable — follow the established `ModulePathContainment` pattern of fixing junctions off in the golden (keeping `noJunk` + distinct-tree memoisation) and covering junctions via witnesses, `rapid`, and platform-gated tests.

## Decisions

### D1. Model scoping and golden-size discipline
- **`ContainerMountContainment.als`**: Scope `3` with `noJunk` and memoisation per distinct tree (`fstree.Cache` pattern), bounding distinct trees so compressed golden size stays `< 100 KB` and Linux replay stays `< 5s` (Windows `< 20s`). Bind `ResolveContainerMountPlan` (via `resolveContainerMountPlanForDir`), `resolveMountCeilings`, `resolveWorkspaceMountHostRoot`, `resolveContainerVolumes`, and `resolveContainerWorkDirTarget`.
- **`TUIExposureMatrix.als`**: Pure boolean/enum relational facts over `TUINetworkFacts` (11 boolean/enum flags + `BridgeGateway` locality + `all-interfaces` config opt-in -> `2^12` raw combinations, pruned by `validFacts` to a few hundred distinct combinations!). Golden replay directly compares every row, plan kind, and address invariant against `containerplan` + `tuiserver.NewBindPlan`.
- **`DiscoveryPrecedence.als`**: Bounded scope (`3` physical directories, `3` discovery entries across the 6 tier kinds, `2` module IDs, `2` aliases) covering multi-tier physical duplicates, vendored children, `IsGlobalModule` promotion, collision rejection, and `SimpleName` ambiguity.

### D2. Synchronize governance, CI paths, and budgets
- Add `internal/containerplan/**` to `[ci] paths` in `formal/manifest.toml:40-73` and `.agents/rules/formal-bindings.md:3-16` (`internal/discovery/**`, `internal/runtime/**`, `internal/tuiserver/**` are already listed; verify all bound package dirs are covered).
- Start new `[[model]]` soft budgets as `budget_source = "local"` (`ceil(3 * local seconds)`), ensuring total Alloy check + golden replay time stays well inside `.github/workflows/formal-verification.yml`'s 26-minute `Check models` and 2-minute `Replay` hard limits (updating step timeouts if ever needed so job timeout > sum of step timeouts + 3 min).
- Run `make formal-reach` and scoped `make mutation-formal MUTATION_FORMAL_SYMBOL=...` at the end of implementation so any I/O-error or wrapper survivors are classified as `abstraction` or killed before merge.

## Risks / Trade-offs

- **Risk**: `ContainerMountContainment` golden explosion on Windows CI (which uses `-race -short` and slower NTFS directory ops).
  -> **Mitigation**: Memoise tree materialisation via `fstree.Cache` (as `ModulePathContainment` does: 22,848 instances -> 1,680 distinct trees) and benchmark three `windows-latest` CI runs if replay approaches budget.
- **Risk**: Updating `internal/discovery/` correspondence or bindings causes duplicate effort with `ScopeConstruction` rows.
  -> **Mitigation**: Keep `ScopeConstruction` focused on scope consumption (`buildCommandScope`, `CanCallTarget`) and point discovery-specific invariants to `DiscoveryPrecedence.als`, cross-referencing them in `formal/README.md`.

## Maintainer decisions

- **2026-11-30**: Model `ContainerMountContainment`, `TUIExposureMatrix`, and `DiscoveryPrecedence` in Alloy 6 as Wave 2 work after Wave 0 (`harden-formal-ledger-and-ast`), while keeping `audit` policy invariants in Go-native `rapid` properties (`expand-go-native-verification`).

## Open questions

- **Named-volume vs relative-path syntax parsing**: Confirm whether `parseVolumeMountSpec` syntactic edge cases stay solely in `expand-go-native-verification` fuzzing while `ContainerMountContainment.als` models the classified `(SourceKind, HostPath, Target, Options)` semantics.
- **CI `workflow_dispatch` calibration**: Schedule a 3-run `workflow_dispatch` calibration pass after landing Wave 2 models to promote `budget_source = "local"` entries (`VirtualPathHarness`, plus these 3 new models) to `"ci"`.
