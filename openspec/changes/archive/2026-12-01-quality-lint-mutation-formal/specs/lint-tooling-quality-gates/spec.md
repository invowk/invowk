# Spec Delta

## MODIFIED Requirements

### Requirement: Golangci-lint version is normalized
Invowk SHALL resolve golangci-lint through one exact repository-governed version contract (`v2.15.0`) used by local Make targets, pre-commit hooks, and GitHub Actions.

#### Scenario: Latest release is checked before changing the pin
- **WHEN** maintainers implement or update the golangci-lint pin
- **THEN** they MUST check the current upstream golangci-lint release
- **THEN** the selected version MUST be an exact version
- **THEN** the implementation notes or updated version-pinning documentation MUST record the selected version and where it is enforced

#### Scenario: Local lint does not use an unverified ambient binary
- **WHEN** `make lint` or any lint subtarget runs locally
- **THEN** it MUST invoke the repository-normalized golangci-lint binary or fail before linting with an actionable version mismatch message
- **THEN** it MUST NOT silently use an arbitrary `golangci-lint` binary from `PATH`

#### Scenario: CI and pre-commit use the same golangci-lint version
- **WHEN** GitHub Actions or pre-commit runs golangci-lint
- **THEN** the resolved golangci-lint version MUST match the repository-normalized version
- **THEN** a version mismatch MUST fail before lint results are trusted

#### Scenario: Version documentation remains synchronized
- **WHEN** the golangci-lint version changes
- **THEN** `AGENTS.md`, `.agents/rules/version-pinning.md`, workflow configuration, pre-commit configuration, Make targets, wrapper script tests, and any wrapper or tool-pin files that mention golangci-lint MUST describe the same version source and current version

### Requirement: Golangci-lint formatter policy is enforced
Invowk SHALL enforce every configured golangci-lint v2 formatter policy instead of leaving formatter sections as documentation-only configuration, keeping `gofumpt` as the sole authoritative Go formatter for the root module under Go 1.27 unless config verification proves bundled `gofmt`/`goimports` parity.

#### Scenario: Formatter check runs for root module
- **WHEN** the repository formatter check runs
- **THEN** it MUST run golangci-lint formatting in diff or check mode for the root module using `.golangci.toml`
- **THEN** it MUST fail when formatting changes would be produced

#### Scenario: Formatter check runs for tools/goplint module
- **WHEN** the repository formatter check runs
- **THEN** it MUST run golangci-lint formatting in diff or check mode for `tools/goplint` using `tools/goplint/.golangci.toml`
- **THEN** it MUST fail when formatting changes would be produced

#### Scenario: Formatter automation is part of the regular quality gate
- **WHEN** `make lint`, CI linting, or pre-commit quality gates run
- **THEN** formatter checks MUST run as part of the same quality gate or through an explicitly documented companion target/hook required for completion
- **THEN** generated-file exclusions MUST match the formatter config rather than separate ad hoc skip logic
