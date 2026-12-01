# Spec Delta: formal-verification-toolchain

## ADDED Requirements

### Requirement: Optional pinned everystate TLA+ engine
`formal/manifest.toml` SHALL optionally declare `[tools.everystate]` pinned to an exact stable release version with per-platform archive SHA-256 checksums, and `scripts/formal.py` SHALL verify the extracted binary checksum before every `everystate` run and fetch it lazily only when requested.

#### Scenario: Lazy fetch avoids unused downloads
- **WHEN** `scripts/formal.py fetch` or `make formal` runs with the default `tlc` engine
- **THEN** `scripts/formal.py` SHALL NOT download `everystate` unless `--tool everystate` or `--tla-engine everystate|both` is requested

#### Scenario: Checksum mismatch fails closed
- **WHEN** a cached or downloaded `everystate` archive or binary fails SHA-256 verification
- **THEN** `scripts/formal.py` SHALL delete the artifact and exit non-zero before checking any specification

### Requirement: Parameterized TLA+ engine selection without target duplication
`scripts/formal.py` SHALL support `--tla-engine tlc|everystate|both` (default `tlc`) wired through `FORMAL_TLA_ENGINE` on existing `make formal-tla`, `make formal-traces`, and `make formal` targets, plus a `make formal-tla-fast` convenience target for local Java-free TLA+ iteration.

#### Scenario: Local fast target runs models and traces without Java
- **WHEN** a developer runs `make formal-tla-fast` locally
- **THEN** `scripts/formal.py` SHALL check all TLA+ models and trace suites using `everystate` with `-workers 1`, enforcing verdict, violated-property, and `distinct_states` parity without invoking Java

#### Scenario: Default engine remains TLC
- **WHEN** `make formal`, `make formal-tla`, or `make formal-traces` runs without `FORMAL_TLA_ENGINE` override
- **THEN** `scripts/formal.py` SHALL invoke `tlc2.TLC` from the pinned `tla2tools.jar`

### Requirement: Fail-closed CI authority guard for non-TLC engines
In CI (`GITHUB_ACTIONS=true`), `scripts/formal.py` SHALL reject `--tla-engine everystate` alone because `everystate` omits action-coverage reporting required by `dead_actions`. Locally, `everystate` mode SHALL print a clear warning that action coverage is unchecked and TLC remains authoritative.

#### Scenario: Sole everystate engine rejected in CI
- **WHEN** `GITHUB_ACTIONS=true` and `scripts/formal.py` is invoked with `--tla-engine everystate`
- **THEN** `scripts/formal.py` SHALL fail closed with an actionable error before running model checks

#### Scenario: Local run warns about unchecked dead actions
- **WHEN** `scripts/formal.py` runs locally with `--tla-engine everystate`
- **THEN** it SHALL warn that `everystate` does not emit TLC action-coverage counts and that `dead_actions` remains gated by TLC

### Requirement: Dual-engine parity verification and promotion criteria
`scripts/formal.py --tla-engine both` SHALL execute TLC and `everystate` on every TLA+ command and trace, failing on any mismatch in verdict, violated property, or `distinct_states`. `formal/README.md` SHALL document the objective criteria required before `everystate` or `everystate conform` may become authoritative.

#### Scenario: Dual-engine divergence fails closed
- **WHEN** `--tla-engine both` detects differing verdicts, violated properties, or `distinct_states` between TLC and `everystate`
- **THEN** `scripts/formal.py` SHALL fail and report the exact model, command, and both engines' outputs

#### Scenario: Promotion criteria recorded
- **WHEN** a maintainer reviews `formal/README.md`
- **THEN** it SHALL list native action-coverage output, bounded memory controls, action-restricted `-hidden` support for `conform`, and at least four consecutive green weekly parity runs as prerequisites for CI promotion
