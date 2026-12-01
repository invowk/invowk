# Proposal

## Why

Several runtime/security Go dependencies, release/CI tooling pins, and developer CLI/MCP pins have newer stable releases: `charm.land/wish/v2 v2.0.6` fixes `GHSA-wvjj-wqvp-hxmj`, `github.com/pierrec/lz4/v4` (`v4.1.26`, pulled indirectly by `internal/uroot`) is currently retracted, GoReleaser `~> v2.20` fixes `GHSA-9422-8p9m-393x` and deprecates the raw Ruby `homebrew_casks.hooks.post.install` stanza Invowk currently uses in `.goreleaser.yaml`, Bencher `0.6.19` adds PR report warnings while preserving BMF v0 on existing projects and supporting a project status badge, and OpenSpec `2.2.0` adds the `/openspec` router skill (which would fail `scripts/check-skill-packages.py` without an explicit guard update).

## What Changes

- Upgrade Go dependencies explicitly in `go.mod`:
  - `charm.land/wish/v2` `v2.0.5` -> `v2.0.6` (security `GHSA-wvjj-wqvp-hxmj` and SSH shutdown fixes; `charm.land/ssh v0.4.3` stays unchanged).
  - `github.com/charmbracelet/x/vt` `v0.1.0` -> `v0.1.1` (verified with `go test -race -count=5 ./internal/tui/...`).
  - `github.com/openai/openai-go/v3` `v3.53.0` -> `v3.109.0` (preserving Chat Completions and offline poison-env tests in `internal/auditllm/`).
  - `github.com/pierrec/lz4/v4` `v4.1.26` (retracted) -> `v4.1.34`.
- Upgrade GoReleaser track from `~> v2.16` to `~> v2.20` across all 5 workflow invocations and `.agents/rules/version-pinning.md`, and migrate `.goreleaser.yaml`'s deprecated raw Ruby `homebrew_casks.hooks.post.install` hook to declarative `hooks.post.install_steps`.
- Synchronize release and CI binary/action pins: `cosign` `v3.1.4` -> `v3.1.6`, `sigstore/cosign-installer@v4.1.3` -> `@v4.1.4`, `UPX` `5.2.0` -> `5.3.1`, and `govulncheck` `v1.7.0` -> `v1.10.0`.
- Upgrade Bencher CLI/action from `0.6.17` to `0.6.19` across all 3 benchmark/release workflows (retaining BMF v0 `--adapter json` for the existing `invowk` project) and add the Bencher status badge (`branch=main`) to `README.md`.
- Upgrade `@upstash/context7-mcp` (`4.0.3` -> `4.9.2` in `.mcp.json`), refresh `website/package-lock.json` for `react`/`react-dom` `19.3.1`, and prepare and apply `@fission-ai/openspec` `2.0.0` -> `2.2.0` (updating `scripts/check-skill-packages.py`, `scripts/test_check_skill_packages.py`, `AGENTS.md`, and `.agents/rules/version-pinning.md` before `openspec update` so the new `openspec` router skill passes `make check-agent-docs`).
- Explicitly defer `typescript 7.0.2` (blocked by `baseUrl` in `website/tsconfig.json` and `@docusaurus/tsconfig 3.10.2`), `go-git/v6` (`beta.1`), `creack/pty/v2` (`v2.0.1` is older than `v1.1.24`), and Bencher BMF v1 migration.

## Capabilities

### New Capabilities
- None.

### Modified Capabilities
- `release-tooling-maintenance`: Synchronize GoReleaser `~> v2.20`, declarative `homebrew_casks.hooks.post.install_steps`, `cosign v3.1.6` / `cosign-installer@v4.1.4`, `UPX 5.3.1`, and document the Homebrew `>= 7.0.11` `zap :not_required` requirement.
- `benchmark-history-visualizations`: Upgrade Bencher to `0.6.19` while retaining classic BMF v0 JSON for the existing `invowk` project and add the `main`-branch Bencher status badge to `README.md`.
- `dependency-tooling-maintenance`: Add OpenSpec router skill exclusion/index parity (`scripts/check-skill-packages.py`, `AGENTS.md`, `.agents/rules/version-pinning.md`), update `govulncheck`/`context7-mcp`/website lockfile pins, and record explicit deferrals.

## Impact

- Affected files: `go.mod`, `go.sum`, `.goreleaser.yaml`, `.github/workflows/{ci,release,release-signing,benchmarks,benchmarks-upload}.yml`, `.mcp.json`, `README.md`, `website/package-lock.json`, `scripts/check-skill-packages.py`, `scripts/test_check_skill_packages.py`, `AGENTS.md`, `.agents/rules/version-pinning.md`, `.agents/skills/openspec*/**`, `.agents/skills/.openspec-target`.
