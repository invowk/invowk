# Design

## Context

See `proposal.md` for motivation and scope. Current pinned versions and file locations:
- **Go dependencies (`go.mod`)**:
  - `charm.land/wish/v2 v2.0.5` (`go.mod:11`) — used in `internal/sshserver/server.go:20` and `internal/sshserver/server_lifecycle.go:14-15`. Note `internal/sshserver/server_lifecycle.go:44-53` works around `charm.land/ssh v0.4.3` (`go.mod:10`), which remains unchanged.
  - `github.com/charmbracelet/x/vt v0.1.0` (`go.mod:20`) — used in `internal/tui/interactive_keys.go:7` and `internal/tui/interactive_screen.go:12`, where `interactive_screen.go:188-194` relies on closing `InputPipe()` rather than `Emulator.Close()` due to an upstream race with `pump()`.
  - `github.com/openai/openai-go/v3 v3.53.0` (`go.mod:28`) — used only for Chat Completions and `Models.List` in `internal/auditllm/client.go:15-17,223-300`.
  - `github.com/pierrec/lz4/v4 v4.1.26` (`go.mod:223`) — retracted indirect dependency via `internal/uroot` -> `github.com/u-root/u-root/pkg/core/gzip` -> `github.com/u-root/uio/uio`.
- **GoReleaser**: `goreleaser/goreleaser-action@v7` with `version: "~> v2.16"` at `.github/workflows/ci.yml:801-803,855-857`, `.github/workflows/release-signing.yml:92-94`, `.github/workflows/release.yml:624-626,656-658`, and `.agents/rules/version-pinning.md:96`. `.goreleaser.yaml:152-157` currently uses deprecated `hooks.post.install` raw Ruby (`#{staged_path}/invowk`), which `goreleaser check` flags in `v2.19+` (PR #6873) while `v2.20.0` adds `zap :not_required` (PR #7253, requiring Homebrew `>= 7.0.11`) and fixes `GHSA-9422-8p9m-393x`.
- **Release & CI binary pins**:
  - `cosign v3.1.4` and `sigstore/cosign-installer@v4.1.3` at `.github/workflows/release-signing.yml:87-89`, `.github/workflows/release.yml:498-500`, and `.agents/rules/version-pinning.md:62,85`.
  - `UPX_VERSION="5.2.0"` at `.github/workflows/ci.yml:847`, `.github/workflows/release-signing.yml:79`, `.github/workflows/release.yml:489`, and `.agents/rules/version-pinning.md:63`.
  - `govulncheck@v1.7.0` at `.github/workflows/ci.yml:762` and `.agents/rules/version-pinning.md:61`.
- **Bencher**: `bencherdev/bencher@v0.6.17` (`version: 0.6.17`) at `.github/workflows/benchmarks.yml:66-68`, `.github/workflows/benchmarks-upload.yml:132-134`, `.github/workflows/release.yml:515-517`, and `.agents/rules/version-pinning.md:86`. `scripts/bench-bmf.mjs:104-158,392-510` emits classic BMF v0 (`--adapter json`), and `scripts/bencher-threshold-args.sh:63-66` queries `GET /v0/projects/$BENCHER_PROJECT/reports`. `README.md:1-15` currently has no Bencher status badge.
- **MCP, Website & OpenSpec**:
  - `@upstash/context7-mcp@4.0.3` at `.mcp.json:5` and `.agents/rules/version-pinning.md:79`.
  - `website/package.json:28-29` specifies `react`/`react-dom ^19.3.1` while `website/node_modules` / `website/package-lock.json` currently resolves `19.2.8`; `typescript ~6.0.3` (`website/package.json:35`) stays pinned because `website/tsconfig.json:5` and `website/node_modules/@docusaurus/tsconfig/tsconfig.json:14` still set `baseUrl`, which TypeScript `7.0.2` rejects.
  - OpenSpec `2.0.0` (`.agents/rules/version-pinning.md:18,99-100`): upgrading to `2.2.0` generates `.agents/skills/openspec/SKILL.md`. `scripts/check-skill-packages.py:15,125` only excludes `EXCLUDED_PREFIXES = ("openspec-", "speckit.")` (and `scripts/test_check_skill_packages.py:75-78` mirrors this), `scripts/check-agent-docs.sh:157-171,190-199` requires exact directory indexing in `AGENTS.md` and forbids `.claude/` paths outside `speckit.*`, and `scripts/check-agent-docs.sh:219` fails if `check-skill-packages.py` rejects `.agents/skills/openspec/`.

## Goals / Non-Goals

**Goals:**
- Apply remaining security, stability, release-packaging, CI, MCP, OpenSpec, and website-lockfile updates atomically after Changes 1–3.
- Eliminate the deprecated Homebrew Cask Ruby hook in `.goreleaser.yaml:152-157` via `hooks.post.install_steps` and validate `goreleaser check` + snapshot dry-run.
- Upgrade Bencher to `0.6.19` cleanly without migrating the existing `invowk` project off BMF v0, and add the `main`-branch Bencher status badge to `README.md`.
- Prepare `scripts/check-skill-packages.py`, `AGENTS.md`, and `.agents/rules/version-pinning.md` so OpenSpec `2.2.0`'s `/openspec` router skill passes `make check-agent-docs`.

**Non-Goals:**
- Migrating `invowk`'s Bencher project or `scripts/bench-bmf.mjs` from classic BMF v0 to BMF v1 (separate future change so historical series continuity is reviewed independently).
- Migrating `openai-go/v3` to Responses API (`internal/auditllm/client.go:223-273`, forbidden by `openai-compatible-llm-client` spec).
- Upgrading `typescript` to `7.0.2` (blocked by `baseUrl`), `go-git/v6` (`beta.1`), or `creack/pty/v2` (stale 2023 tag).

## Decisions

### 1. Explicit, race-verified Go dependency updates
- **Choice**: Run explicit `go get` upgrades for `charm.land/wish/v2@v2.0.6`, `github.com/charmbracelet/x/vt@v0.1.1`, `github.com/openai/openai-go/v3@v3.109.0`, and `github.com/pierrec/lz4/v4@v4.1.34`, followed by `make tidy` and `make vulncheck`.
- **Rationale**: Each update is scoped: `wish/v2` fixes `GHSA-wvjj-wqvp-hxmj`, `lz4/v4` leaves the retracted `v4.1.26` version behind, `x/vt` picks up VT scrollback/key fixes (verified via `go test -race -count=5 ./internal/tui/...` for `interactive_screen.go:188-194`), and `openai-go/v3` stays on Chat Completions (verified via `internal/auditllm/...` offline tests with poisoned `OPENAI_API_KEY`).

### 2. Migrate `.goreleaser.yaml` Homebrew Cask hook to `install_steps` under `~> v2.20`
- **Choice**: Update all 5 `goreleaser-action` pins to `"~> v2.20"`, update `.agents/rules/version-pinning.md:96`, and replace `.goreleaser.yaml:152-157` with:
  ```yaml
  hooks:
    post:
      install_steps: |
        on_macos do
          run "/usr/bin/xattr", args: ["-dr", "com.apple.quarantine", "{{ .StagedPath }}/invowk"]
        end
  ```
- **Rationale**: Confirmed in GoReleaser PR #6873 (`v2.19.0+`): raw Ruby `postflight` is deprecated by Homebrew and flagged by `goreleaser check`; declarative `install_steps` with `.StagedPath` passes Homebrew tap checks cleanly. Note `.goreleaser.yaml:125-158` has no `zap` directive, so `v2.20.0` (PR #7253) emits `zap :not_required` (supported in Homebrew `>= 7.0.11`).
- **Alternative considered**: Keeping `hooks.post.install` — rejected because `goreleaser check` reports deprecation warnings/errors under `v2.20`.

### 3. Synchronize Cosign (`v3.1.6` / `@v4.1.4`), UPX (`5.3.1`), and `govulncheck` (`v1.10.0`)
- **Choice**: Update `cosign-release: v3.1.6` + `sigstore/cosign-installer@v4.1.4` (`release-signing.yml:87-89`, `release.yml:498-500`), `UPX_VERSION="5.3.1"` (`ci.yml:847`, `release-signing.yml:79`, `release.yml:489`), `govulncheck@v1.10.0` (`ci.yml:762`), and `.agents/rules/version-pinning.md:61-63,85`.
- **Rationale**: `sigstore/cosign-installer` still lacks a floating `@v4` tag (`v4.1.4` is the latest release), so the exact-pin exception documented in `version-pinning.md:85` continues. Note `scripts/check-ci-release-parity.py` validates `jobs.test` parity only and does not check these pins, so manual inventory verification + PyYAML syntax validation are required.

### 4. Upgrade Bencher to `0.6.19` with BMF v0 preserved + `main`-branch README badge
- **Choice**: Update `bencherdev/bencher@v0.6.19` (`version: 0.6.19`) across `.github/workflows/benchmarks.yml:66-68`, `.github/workflows/benchmarks-upload.yml:132-134`, `.github/workflows/release.yml:515-517`, and `.agents/rules/version-pinning.md:86`. Keep `scripts/bench-bmf.mjs` (`--adapter json`, classic BMF v0) and `scripts/bencher-threshold-args.sh:64` (`/v0/projects/$BENCHER_PROJECT/reports`). Add `[![Bencher](https://api.bencher.dev/v0/projects/invowk/badge?branch=main)](https://bencher.dev/perf/invowk)` near the top of `README.md`.
- **Rationale**: Verified in `v0.6.19` release notes: existing Bencher projects stay on BMF v0, `bencher run` and `/v0/projects/.../reports` remain intact, and `v0.6.19` adds Report warnings when benchmarks/measures/thresholds are skipped. Scoping the README badge to `?branch=main` (rather than hardcoding `testbed=bencher-intel-v1-go-1-27`) avoids stale README edits on Go minor bumps.

### 5. Prepare skill guards before `openspec update` (`2.0.0` -> `2.2.0`)
- **Choice**: Update `scripts/check-skill-packages.py:15,125` (excluding exact `"openspec"` directory alongside `EXCLUDED_PREFIXES`) and `scripts/test_check_skill_packages.py:75-78`, add `[`.agents/skills/openspec/`]` under user-only skills in `AGENTS.md`, and update `.agents/rules/version-pinning.md:18,99-100` (`".agents/skills/openspec/**"` in `paths:` and `2.2.0` version). Run `npm install -g @fission-ai/openspec@2.2.0` and `openspec update`, then audit generated `.agents/skills/openspec/SKILL.md` for any `.claude/` strings flagged by `scripts/check-agent-docs.sh:190-199`.
- **Rationale**: Prevents `make check-agent-docs` from failing on OpenSpec `2.2.0`'s new router skill directory (`openspec/` has no trailing `-`, so `startswith("openspec-")` missed it).

## Risks / Trade-offs

- [Risk: GoReleaser `v2.20` preflight checks (`v2.18+`) or snapshot dry run react to dummy `HOMEBREW_TAP_TOKEN`/`WINGET_TOKEN` in `ci.yml:862-863`] -> Mitigation: Run `goreleaser check` and `goreleaser release --clean --snapshot --skip=sign` locally with matching env vars from `ci.yml:858-863` before merging, inspecting generated `dist/` Cask and WinGet manifests.
- [Risk: `x/vt v0.1.1` breaks `interactive_screen.go:188-194` pipe-close or `interactive_keys.go` assumptions] -> Mitigation: Run `go test -race -count=5 ./internal/tui/...`.
- [Risk: Generated `.agents/skills/openspec/SKILL.md` mentions `.claude/skills` or `.claude/commands`, failing `scripts/check-agent-docs.sh:190-199`] -> Mitigation: Check `make check-agent-docs` immediately after `openspec update`; if `check-agent-docs.sh` rejects an OpenSpec-managed file, exempt `openspec/SKILL.md` alongside `speckit.*/SKILL.md` (`check-agent-docs.sh:49,63`) rather than hand-editing generated OpenSpec skills (forbidden by `.agents/rules/version-pinning.md:100`).
- [Risk: Remote CI workflows (`release.yml`, `release-signing.yml`, `benchmarks.yml`) cannot run tag-push / secret paths locally] -> Mitigation: Validate all workflow YAML with PyYAML, run `scripts/check-ci-release-parity.py`, `goreleaser check`, `goreleaser release --snapshot --skip=sign`, `node scripts/test_bench_bmf.mjs`, and document remote CI verification items clearly.

## Maintainer decisions

- `2026-12-01`: Add the Bencher status badge to `README.md` alongside upgrading Bencher to `0.6.19` (retaining BMF v0 for existing project).
- `2026-12-01`: Defer `typescript 7.0.2`, `go-git/v6`, `creack/pty/v2`, and Bencher BMF v1 migration with explicit documented blockers.

## Open questions

- None (local `goreleaser check` + snapshot verification and post-`openspec update` `check-agent-docs` output are verified during apply).
