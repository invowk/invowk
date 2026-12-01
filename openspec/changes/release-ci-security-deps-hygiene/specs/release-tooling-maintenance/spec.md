# Spec Delta

## MODIFIED Requirements

### Requirement: GoReleaser track is synchronized
The release automation SHALL use one documented GoReleaser v2 version range (`~> v2.20`) across all workflow invocations that validate, dry-run, or publish release artifacts.

#### Scenario: GoReleaser track is updated
- **WHEN** maintainers update the GoReleaser version track
- **THEN** every `goreleaser/goreleaser-action` invocation in CI and release workflows MUST use the same version range (`~> v2.20`)
- **AND** `.agents/rules/version-pinning.md` MUST document that same current track

#### Scenario: Pull request validation matches release publishing
- **WHEN** CI runs GoReleaser config checks or release dry runs
- **THEN** those jobs MUST resolve the same GoReleaser track used by the real release publishing job

### Requirement: Homebrew cask exposes Invowk completions
The Homebrew cask release metadata SHALL generate shell completions from Invowk's installed executable using the existing Cobra completion command and SHALL use declarative `install_steps` (not deprecated raw Ruby `install` hooks) for post-install macOS quarantine removal. Rendered casks under GoReleaser `v2.20+` emit `zap :not_required`, which requires Homebrew `>= 7.0.11`.

#### Scenario: Homebrew cask is generated
- **WHEN** GoReleaser generates the Homebrew cask for a stable release
- **THEN** the cask MUST configure completion generation from the installed `invowk` executable
- **AND** the completion command MUST use Invowk's existing `completion` subcommand rather than committed generated completion files
- **AND** macOS quarantine removal MUST be declared via `hooks.post.install_steps` so `goreleaser check` emits zero deprecation errors

#### Scenario: Supported completion shells are configured
- **WHEN** the Homebrew cask completion configuration is evaluated
- **THEN** it MUST include Invowk-supported shells for bash, zsh, fish, and PowerShell unless GoReleaser or Homebrew validation rejects one of those shells

### Requirement: Release binary tool pins are synchronized
The release automation SHALL keep inline binary tool versions synchronized across CI release checks and real release publishing (`UPX 5.3.1`, `cosign v3.1.6` via `sigstore/cosign-installer@v4.1.4`).

#### Scenario: UPX version is updated
- **WHEN** maintainers update the pinned UPX version used for release artifact compression
- **THEN** every workflow that installs UPX for release checks or release publishing MUST use the same version
- **THEN** `.agents/rules/version-pinning.md` MUST document that same current version

#### Scenario: Cosign version is updated
- **WHEN** maintainers update the pinned Cosign release used for artifact signing
- **THEN** every workflow that installs Cosign for release checks or release publishing MUST use the same `cosign-release` value
- **THEN** the selected `sigstore/cosign-installer` action version MUST support that Cosign release
- **THEN** `.agents/rules/version-pinning.md` MUST document the current Cosign version
