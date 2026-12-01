# diagram-toolchain-maintenance Specification

## Purpose

Defines Invowk's pinned D2 diagram toolchain contract: keeping version pins synchronized across CI and agent guidance, verifying full TALA compilation without flaky cross-OS SVG diffs, preserving source readability and render freshness, and using D2 annotations cleanly.

## Requirements

### Requirement: D2 version pin stays synchronized
Invowk SHALL pin D2 to an exact released version (`v0.10.1`) across `.github/workflows/validate-diagrams.yml`, `.agents/rules/version-pinning.md`, and `.agents/skills/d2-diagrams/` documentation.

#### Scenario: Workflow and rules specify the same D2 version
- **WHEN** maintainers update the pinned D2 version
- **THEN** `.github/workflows/validate-diagrams.yml` and `.agents/rules/version-pinning.md` MUST declare the same exact version tag
- **THEN** `.agents/skills/d2-diagrams/` references MUST reflect that version's CLI behavior

### Requirement: CI verifies full TALA diagram compilation
Because bundled open-source TALA is available in D2 `v0.9.0+`, `.github/workflows/validate-diagrams.yml` SHALL compile all production `.d2` diagrams with `--layout=tala` into a temporary output directory in addition to syntax and manifest checks.

#### Scenario: Compile error caught even if syntax parser passes
- **WHEN** a pull request introduces an invalid shape, invalid style key, or layout compilation error in `docs/diagrams/`
- **THEN** the CI `--layout=tala` compilation step MUST fail the workflow

#### Scenario: Committed SVGs avoid cross-platform byte comparison flakes
- **WHEN** CI runs diagram validation on Ubuntu
- **THEN** CI MUST write temporary TALA smoke renders outside the tracked tree rather than failing on cross-OS SVG byte differences against committed SVGs

### Requirement: Diagram readability and render manifests stay intact
All production `.d2` sources SHALL pass `d2 fmt --check`, `d2 validate`, flowchart readability checks, and SHA-256 render-manifest checks, and all D2 sources scanned by CI SHALL remain clean under the pinned `d2 fmt` and `d2 validate`.

#### Scenario: Re-rendered SVGs match updated D2 sources
- **WHEN** D2 sources or annotations are updated and `make render-diagrams` runs
- **THEN** `scripts/check-diagram-readability.sh` and `scripts/check-diagram-renders.sh` MUST pass with zero stale or orphaned SVGs

### Requirement: Highlight annotations clarify architectural invariants
High-signal D2 annotations added to architecture diagrams SHALL clarify critical invariants (such as non-sandbox virtual runtime behavior and container isolation boundaries) without altering component layout or inventing unquoted `annotation` shape names.

#### Scenario: Annotations pass validation and render cleanly
- **WHEN** highlight annotations are added to C4 diagrams and rendered with TALA
- **THEN** `d2 fmt --check`, `d2 validate`, and `--layout=tala` compilation MUST pass cleanly
