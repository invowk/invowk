# Proposal: Model Container Mount Containment, TUI Exposure Matrix, and Discovery Precedence in Alloy 6

## Why

While Invowk models module file containment (`ModulePathContainment.als`) and virtual filesystem containment (`VirtualPathHarness.als`), three equally critical relational policies remain unmodelled in `formal/alloy/`:

1. **Container 3-tier mount containment (`internal/runtime/container_mounts.go`, `internal/discovery/trust_tier.go`)**: Governs host bind-mounts and container `workdir` mapping across `MountTrustTierContained`, `MountTrustTierLocalCwd`, and `MountTrustTierInclude`, relative vs absolute vs named volumes, and symlink/junction traversal into container guests—the exact isolation boundary of Invowk's sandboxed `container` runtime.
2. **TUI network exposure decision matrix (`internal/containerplan/tuiexposure.go`, `internal/tuiserver/bindplan.go`)**: A 13-row security decision matrix (`TUIRowHostRuntime`..`TUIRowUnknown`) mapping sandbox, engine, remote endpoint, pasta, persistent container, and `container.tui_server_bind` opt-in facts to `narrow` (`127.0.0.1` + at most one verified host route), `wide` (`0.0.0.0` opt-in), or `refused`.
3. **Six-level discovery precedence and physical deduplication (`internal/discovery/`)**: `ScopeConstruction.als` assumes collision uniqueness (`CheckModuleCollisions`) and source identity (`moduleIdentityFor`) without checking them. Meanwhile, `DiscoverAll` merges duplicate physical directories (`os.SameFile`) across 6 source tiers via `mergeDuplicateModule` (`IsGlobalModule`, `CommandNamespace`, vendored children, and `TrustTier`).

*(Note: Audit Correlator + R1–R12 policy verification is intentionally assigned to standalone Go-native `rapid` properties in `expand-go-native-verification` rather than a fourth Alloy model, avoiding unnecessary golden re-enumeration bloat in CI while keeping bounded Alloy models focused on relational/filesystem security boundaries.)*

## What Changes

- **Add `formal/alloy/ContainerMountContainment.als`**: Relational model of 3-tier container mount containment (`contained`, `local-cwd`, `include`), workspace mounts, relative/absolute/named volumes, symlink escapes, and container `workdir` mapping, bound via `fstree`-materialized format-2 golden vectors (`<= 600 KB`, `<= 30s` replay budget) and a `rapid` property test.
- **Add `formal/alloy/TUIExposureMatrix.als`**: Exhaustive finite relational model of all 13 `TUIPlanRow` rules over `TUINetworkFacts`, proving Flatpak-without-network never yields a bindable plan, `narrow` always binds `127.0.0.1` first and never `0.0.0.0`, `wide` is reachable only via explicit opt-in on `optInRows`, and every valid fact tuple yields a unique plan, bound via exhaustive format-2 golden vectors.
- **Add `formal/alloy/DiscoveryPrecedence.als`**: Relational model of 6-level `DiscoverAll` precedence, physical identity (`os.SameFile`) deduplication, `mergeDuplicateModule`, `CheckModuleCollisions`, and `DiscoveredCommandSet.Analyze` ambiguity, proving physical deduplication preserves `srcUnique`/`modUnlessExplicit` and never widens `TrustTier` from a lower-precedence source, bound via format-2 golden vectors and `rapid`.
- **Zero-debt onboarding**: Each new model ships complete with correspondence tables, antecedents, rejecting mutants, witnesses, calibrations, `[ci] paths`, `.agents/rules/formal-bindings.md` updates, passing `make formal-reach`, and **zero** additions to shrink-only `[triage]` or `[correspondence] unresolved_elements` lists (including scoped `make mutation-formal` triage before merge).

## Capabilities

### Modified Capabilities

- `relational-model-verification`: Adds specifications for `ContainerMountContainment`, `TUIExposureMatrix`, `DiscoveryPrecedence`, and zero-debt onboarding for new Alloy models.

## Impact

- Models & Manifest: `formal/alloy/ContainerMountContainment.als`, `formal/alloy/TUIExposureMatrix.als`, `formal/alloy/DiscoveryPrecedence.als`, `formal/manifest.toml`, `formal/README.md`, `.agents/rules/formal-bindings.md`.
- Golden & Binding Tests: `internal/runtime/*_{golden,rapid,formal}_test.go`, `internal/containerplan/*_{golden,formal}_test.go`, `internal/discovery/*_{golden,rapid,formal}_test.go`, `internal/testutil/` (shared `fstree` reuse).
- CI Budgets: recalibrate `formal/manifest.toml` soft budgets and verify `.github/workflows/formal-verification.yml` step/job timeouts stay within bounds.
