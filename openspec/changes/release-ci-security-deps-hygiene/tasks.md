# Tasks

## 1. Apply Scoped Go Dependency Updates

- [ ] 1.1 Explicitly upgrade `charm.land/wish/v2@v2.0.6`, `github.com/charmbracelet/x/vt@v0.1.1`, `github.com/openai/openai-go/v3@v3.109.0`, and `github.com/pierrec/lz4/v4@v4.1.34`, run `make tidy`, and verify `go mod tidy -diff` is clean.
- [ ] 1.2 Verify affected Go surfaces: run `go test -race ./internal/sshserver/... ./internal/uroot/... ./internal/auditllm/...` (confirming offline poison-env Chat Completions behavior) and `go test -race -count=5 ./internal/tui/...` (confirming `x/vt` `v0.1.1` race-safety with `interactive_screen.go`).
- [ ] 1.3 Narrowest check: `make vulncheck && go test -race ./internal/sshserver/... ./internal/uroot/... ./internal/auditllm/...` passes with 0 reachable vulnerabilities.

## 2. Upgrade GoReleaser (`~> v2.20`), Migrate Cask Hook, and Sync Release/CI Pins

- [ ] 2.1 Update `.goreleaser.yaml` `homebrew_casks.hooks.post.install` to declarative `install_steps` (`on_macos do` / `run "/usr/bin/xattr", ... "{{ .StagedPath }}/invowk"` / `end`) and update all 5 `goreleaser/goreleaser-action` pins to `"~> v2.20"` across `.github/workflows/{ci,release,release-signing}.yml` plus `.agents/rules/version-pinning.md`.
- [ ] 2.2 Synchronize `cosign` (`v3.1.6`), `sigstore/cosign-installer` (`@v4.1.4`), `UPX_VERSION` (`5.3.1`), and `govulncheck` (`v1.10.0`) across `.github/workflows/{ci,release,release-signing}.yml` and `.agents/rules/version-pinning.md`.
- [ ] 2.3 Validate `.goreleaser.yaml` and snapshot packaging using GoReleaser `v2.20.x`: run `goreleaser check` (zero deprecation/schema errors) and a snapshot dry-run (`goreleaser release --clean --snapshot --skip=sign` with `ci.yml` env shape) verifying archives, `checksums.txt`, Homebrew Cask expansion (including `install_steps` and `zap :not_required`), and WinGet manifest expansion.
- [ ] 2.4 Narrowest check: `goreleaser check` passes and `python3 scripts/check-ci-release-parity.py` plus PyYAML parsing of modified `.github/workflows/*.yml` pass.

## 3. Upgrade Bencher (`0.6.19`) and Add README Status Badge

- [ ] 3.1 Update `bencherdev/bencher@v0.6.19` and `version: 0.6.19` across `.github/workflows/{benchmarks,benchmarks-upload,release}.yml` and `.agents/rules/version-pinning.md` while keeping BMF v0 (`--adapter json`, `scripts/bench-bmf.mjs`) unchanged.
- [ ] 3.2 Add the `main`-branch Bencher status badge (`[![Bencher](https://api.bencher.dev/v0/projects/invowk/badge?branch=main)](https://bencher.dev/perf/invowk)`) to `README.md`.
- [ ] 3.3 Narrowest check: `node scripts/test_bench_bmf.mjs` and `bash scripts/test_bencher_registry_login.sh` pass, and modified benchmark/release workflows parse cleanly with PyYAML.

## 4. Upgrade Context7 MCP, Website Lockfile, and OpenSpec CLI (`2.2.0`)

- [ ] 4.1 Update `@upstash/context7-mcp` from `4.0.3` to `4.9.2` in `.mcp.json` and `.agents/rules/version-pinning.md`, and refresh `website/package-lock.json` (`npm --prefix website install --package-lock-only` or equivalent to pick up `react`/`react-dom` `19.3.1` without bumping `typescript` `~6.0.3`).
- [ ] 4.2 Update `scripts/check-skill-packages.py` and `scripts/test_check_skill_packages.py` to exclude the `openspec` router skill alongside `openspec-*` and `speckit.*`, add `[.agents/skills/openspec/]` to `AGENTS.md`, and update `.agents/rules/version-pinning.md` (`paths:` glob and `2.2.0`).
- [ ] 4.3 Upgrade `@fission-ai/openspec` to `2.2.0`, run `openspec update --dry-run` then `openspec update`, verify `.agents/skills/openspec/SKILL.md` compatibility with `scripts/check-agent-docs.sh` (updating `check-agent-docs.sh` exemption for OpenSpec-generated files if needed), and run `make check-agent-docs`.
- [ ] 4.4 Narrowest check: `make check-agent-docs && python3 scripts/test_check_skill_packages.py && npm --prefix website ci && npm --prefix website run typecheck && npm --prefix website run build` passes.

## 5. Deferrals Record & Mandatory Completion Gates

- [ ] 5.1 Record explicit deferrals (`typescript 7.0.2` blocked by `baseUrl`, `go-git/v6` beta, `creack/pty/v2` stale tag, Bencher BMF v1 migration) and remote-CI verification items in implementation notes.
- [ ] 5.2 Run all mandatory completion gates from `.agents/rules/checklist.md`: `make lint`, `make test`, `make check-baseline`, `make check-file-length`, `make sonar-local`, `make test-scripts`, `make check-agent-docs`, `make check-windows-build`, and `make vulncheck`.
