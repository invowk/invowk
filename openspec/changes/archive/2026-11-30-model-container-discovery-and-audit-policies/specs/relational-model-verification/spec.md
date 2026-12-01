# Spec Delta: relational-model-verification

## ADDED Requirements

### Requirement: Container three-tier mount containment model
Invowk SHALL maintain an Alloy model of container workspace, volume, and workdir mount containment across `contained`, `local-cwd`, and `include` trust tiers, bound via `fstree`-materialized format-2 golden vectors and a `rapid` property test.

#### Scenario: Contained module denies absolute host volumes and escapes
- **WHEN** a command originates from a `contained` module and declares an absolute host volume mount or a relative path escaping the module root via traversal or symlink
- **THEN** the model and its Go golden/rapid bindings SHALL refuse the mount before container invocation

#### Scenario: Include and local-cwd ceilings bound mounts strictly
- **WHEN** a command executes under `local-cwd` or `include` trust tiers with configured workspace mounts, custom volumes, and workdir targets
- **THEN** accepted host mounts SHALL remain enclosed within the resolved tier ceiling and container workdir SHALL resolve to an available mounted path

### Requirement: TUI network exposure decision matrix model
Invowk SHALL maintain an Alloy model of the 13-row TUI server exposure matrix over engine and sandbox facts, bound by exhaustive format-2 golden vectors against `internal/containerplan` and `internal/tuiserver`.

#### Scenario: Unsatisfiable sandbox network never binds even with opt-in
- **WHEN** Invowk runs inside Flatpak without host networking, regardless of `container.tui_server_bind` setting
- **THEN** the model and golden replay SHALL select `TUIPlanRefused` with zero bound addresses

#### Scenario: Narrow and wide invariants hold across all 13 rows
- **WHEN** Alloy checks every valid `TUINetworkFacts` tuple against the 13 matrix rules
- **THEN** every `TUIPlanNarrow` SHALL bind `127.0.0.1` first without `0.0.0.0`, every `TUIPlanWide` SHALL require explicit opt-in on an allowed row, and every invalid fact combination SHALL be rejected

### Requirement: Discovery six-level precedence and deduplication model
Invowk SHALL maintain an Alloy model of 6-level source precedence, physical directory deduplication, `mergeDuplicateModule`, collision checks, and command ambiguity analysis, bound by format-2 golden vectors and a `rapid` property test.

#### Scenario: Physical deduplication preserves highest-precedence trust tier
- **WHEN** the same physical module directory is reached at multiple discovery tiers (for example `./m.invowkmod` and `~/.invowk/cmds/m.invowkmod`)
- **THEN** `mergeDuplicateModule` SHALL load it once at the highest-precedence tier without downgrading or escalating `TrustTier` from a lower-precedence duplicate

#### Scenario: Discovery outputs satisfy command-scope collision facts
- **WHEN** discovery completes deduplication and `CheckModuleCollisions` within scope bounds
- **THEN** every admitted source SHALL carry a unique `SourceID` consistent with `ScopeConstruction`'s discovery facts

### Requirement: Zero-debt onboarding for new relational models
Every newly added Alloy model SHALL satisfy all vacuity, mutant, correspondence, `formal-reach`, golden-size, and replay-budget gates without adding any entry to `[triage]` or `[correspondence] unresolved_elements`.

#### Scenario: New model passes reach and scoped mutation triage cleanly
- **WHEN** a new Alloy model and its bindings are validated before merge
- **THEN** `make formal`, `make formal-reach`, `scripts/formal_mutation.py triage --check`, and scoped `make mutation-formal` triage for its bound functions SHALL pass with zero new deferred lists
