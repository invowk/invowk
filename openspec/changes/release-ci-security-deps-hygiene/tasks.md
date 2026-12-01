# Tasks

## 1. Apply Scoped Go Dependency Updates

- [x] 1.1 Explicitly upgrade `charm.land/wish/v2@v2.0.6`, `github.com/charmbracelet/x/vt@v0.1.1`, `github.com/openai/openai-go/v3@v3.109.0`, and `github.com/pierrec/lz4/v4@v4.1.34`, run `make tidy`, and verify `go mod tidy -diff` is clean.
- [x] 1.2 Verify affected Go surfaces: run `go test -race ./internal/sshserver/... ./internal/uroot/... ./internal/auditllm/...` (confirming offline poison-env Chat Completions behavior) and `go test -race -count=5 ./internal/tui/...` (confirming `x/vt` `v0.1.1` race-safety with `interactive_screen.go`).
- [x] 1.3 Narrowest check: `make vulncheck && go test -race ./internal/sshserver/... ./internal/uroot/... ./internal/auditllm/...` passes with 0 reachable vulnerabilities.

## 2. Upgrade GoReleaser (`~> v2.20`), Migrate Cask Hook, and Sync Release/CI Pins

- [x] 2.1 Update `.goreleaser.yaml` `homebrew_casks.hooks.post.install` to declarative `install_steps` (`on_macos do` / `run "/usr/bin/xattr", ... "{{ .StagedPath }}/invowk"` / `end`) and update all 5 `goreleaser/goreleaser-action` pins to `"~> v2.20"` across `.github/workflows/{ci,release,release-signing}.yml` plus `.agents/rules/version-pinning.md`.
- [x] 2.2 Synchronize `cosign` (`v3.1.6`), `sigstore/cosign-installer` (`@v4.1.4`), `UPX_VERSION` (`5.3.1`), and `govulncheck` (`v1.10.0`) across `.github/workflows/{ci,release,release-signing}.yml` and `.agents/rules/version-pinning.md`.
- [x] 2.3 Validate `.goreleaser.yaml` and snapshot packaging using GoReleaser `v2.20.x`: run `goreleaser check` (zero deprecation/schema errors) and a snapshot dry-run (`goreleaser release --clean --snapshot --skip=sign` with `ci.yml` env shape) verifying archives, `checksums.txt`, Homebrew Cask expansion (including `install_steps` and `zap :not_required`), and WinGet manifest expansion.
- [x] 2.4 Narrowest check: `goreleaser check` passes and `python3 scripts/check-ci-release-parity.py` plus PyYAML parsing of modified `.github/workflows/*.yml` pass.

## 3. Upgrade Bencher (`0.6.19`) and Add README Status Badge

- [x] 3.1 Update `bencherdev/bencher@v0.6.19` and `version: 0.6.19` across `.github/workflows/{benchmarks,benchmarks-upload,release}.yml` and `.agents/rules/version-pinning.md` while keeping BMF v0 (`--adapter json`, `scripts/bench-bmf.mjs`) unchanged.
- [x] 3.2 Add the `main`-branch Bencher status badge (`[![Bencher](https://api.bencher.dev/v0/projects/invowk/badge?branch=main)](https://bencher.dev/perf/invowk)`) to `README.md`.
- [x] 3.3 Narrowest check: `node scripts/test_bench_bmf.mjs` and `bash scripts/test_bencher_registry_login.sh` pass, and modified benchmark/release workflows parse cleanly with PyYAML.

## 4. Upgrade Context7 MCP, Website Lockfile, and OpenSpec CLI (`2.2.0`)

- [x] 4.1 Update `@upstash/context7-mcp` from `4.0.3` to `4.9.2` in `.mcp.json` and `.agents/rules/version-pinning.md`, and refresh `website/package-lock.json` (`npm --prefix website install --package-lock-only` or equivalent to pick up `react`/`react-dom` `19.3.1` without bumping `typescript` `~6.0.3`).
- [x] 4.2 Update `scripts/check-skill-packages.py` and `scripts/test_check_skill_packages.py` to exclude the `openspec` router skill alongside `openspec-*` and `speckit.*`, add `[.agents/skills/openspec/]` to `AGENTS.md`, and update `.agents/rules/version-pinning.md` (`paths:` glob and `2.2.0`).
- [x] 4.3 Upgrade `@fission-ai/openspec` to `2.2.0`, run `openspec update --dry-run` then `openspec update`, verify `.agents/skills/openspec/SKILL.md` compatibility with `scripts/check-agent-docs.sh` (updating `check-agent-docs.sh` exemption for OpenSpec-generated files if needed), and run `make check-agent-docs`.
- [x] 4.4 Narrowest check: `make check-agent-docs && python3 scripts/test_check_skill_packages.py && npm --prefix website ci && npm --prefix website run typecheck && npm --prefix website run build` passes.

## 5. Deferrals Record & Mandatory Completion Gates

- [x] 5.1 Record explicit deferrals (`typescript 7.0.2` blocked by `baseUrl`, `go-git/v6` beta, `creack/pty/v2` stale tag, Bencher BMF v1 migration) and remote-CI verification items in implementation notes.
- [x] 5.2 Run all mandatory completion gates from `.agents/rules/checklist.md`: `make lint`, `make test`, `make check-baseline`, `make check-file-length`, `make sonar-local`, `make test-scripts`, `make check-agent-docs`, `make check-windows-build`, and `make vulncheck`.

## Implementation Notes

- **Adaptive test/comment adjustment for `x/vt v0.1.1`**: Upstream `github.com/charmbracelet/x/vt@v0.1.1` added `modifiedKeySeq` for modified cursor/editing/function keys, so `Alt+Left` (after `interactiveDroppedMods` strips `Ctrl` from `Alt+Ctrl+Left` while keeping `Ctrl+Left` -> `ESC [ D` and `Shift+Up` -> `ESC [ A` per `openspec/specs/interactive-mode-terminal/spec.md`) now emits `\x1b[1;3D` rather than `v0.1.0`'s `\x1b\x1b[D`. Updated `TestInteractiveKeyEncoding/alt+ctrl+left` in `internal/tui/tui_interactive_keys_test.go` and the `interactiveDroppedMods` comment in `internal/tui/interactive_keys.go`.
- **Website lockfile (`website/package-lock.json`)**: `react` and `react-dom` were already resolved at `19.3.1` in `website/package-lock.json` (`typescript` at `6.0.3`); `npm --prefix website install --package-lock-only` produced no diff and `npm --prefix website ci && npm --prefix website run typecheck && npm --prefix website run build` passed.
- **Explicit deferrals**:
  - `typescript 7.0.2` (stays pinned at `~6.0.3` in `website/package.json`): blocked by `baseUrl` in `website/tsconfig.json` and `@docusaurus/tsconfig 3.10.2`.
  - `go-git/v6` (stays on `v5.19.3`): still at `beta.1`.
  - `creack/pty/v2` (stays on `v1.1.24`): `v2.0.1` is older (2023 tag) than `v1.1.24`.
  - Bencher BMF v1 migration: retained classic BMF v0 (`--adapter json`, `scripts/bench-bmf.mjs`) for the existing `invowk` project to preserve historical series continuity.
- **Remote-CI items (not executable locally without tag push / GitHub secrets)**:
  - `release.yml` tag-push release publishing (`cosign` OIDC keyless signing, Homebrew tap push with `HOMEBREW_TAP_TOKEN`, WinGet PR creation with `WINGET_TOKEN`, Bencher release tracking with `BENCHER_API_TOKEN`).
  - `release-signing.yml` signed GoReleaser snapshot (`id-token: write`) and `benchmarks.yml` / `benchmarks-upload.yml` Bencher runs.
  - `scripts/test_install.ps1` (Windows PowerShell / `pwsh` only; runs on `windows-latest` in CI).
