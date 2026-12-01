# Design

## Context

See `proposal.md` for motivation. After Change 1 (`quality-lint-mutation-formal`), Invowk runs `github.com/jonbaldie/go-mutesting/v2` `v2.10.46`, which is in 1:1 lockstep with `github.com/quality-gates/mutago/v2` `v2.10.45`:
- Both expose identical CLI flags (`--baseline`, `--update-baseline`, `--coverage`, `--per-test`, `--test-flags`, `--timeout-coefficient`, `--workers`, `--logger-summary-json`, `--logger-agentic-json`, `--logger-gitlab`, `--logger-github`, `--git-diff-lines`, `--git-diff-base`, `--run-mutant-id`, `--output-statuses`, `--match`, `--exec`, `--exec-timeout`, `--config`, `--version`) and exit code `4` (`QUALITY_GATE_EXIT_CODE=4` in `scripts/mutation.sh:16`).
- Both implement identical `MutantID` / `MutantIDAt` MD5 hashing (`internal/baseline/baseline.go:84-112` upstream) and identical `report.json` schemas (`json_output: true` in config).
- The observable difference is the module path (`github.com/quality-gates/mutago/v2/cmd/mutago`), tool name (`mutago`), and logger output filenames (`mutago-summary.json`, `mutago-agentic.json`, `mutago-gitlab.json`, `mutago-report.html`, `mutago-baseline.json` default).
- Currently `scripts/mutation.sh:10-12,569-588,664-689,711-722,774,858,954,1067,1088` and `scripts/formal_mutation.py:788-805,868,1638,2650` expect `go-mutesting-*` artifacts, while `.github/dependabot.yml:55` and `scripts/dependabot-gate.py:323,333` synchronize `github.com/jonbaldie/go-mutesting/v2` under `DENY_GOMOD`.

## Goals / Non-Goals

**Goals:**
- Swap `go-mutesting` (`v2.10.46`) for `github.com/quality-gates/mutago/v2/cmd/mutago` (`v2.10.45`) with zero change to candidate counts, mutant IDs, baselines, or `report.json` semantics.
- Keep Dependabot gate (`scripts/test_dependabot_gate.py`) and agent-docs gate (`make check-agent-docs`) passing in the same change.

**Non-Goals:**
- Changing target manifests (`tools/mutation/*.txt`), triage ledgers (`tools/mutation/triage/formal-bindings.toml`), or regenerating `tools/mutation/baselines/*.json`.
- Rewriting historical evidence files (`tools/mutation/triage/current-full-scan.md`, `.agents/memorials/tooling-and-ci-history.md`).

## Decisions

### 1. Execute strictly after `quality-lint-mutation-formal` for 1:1 parity proof
- **Choice**: Sequence Change 2 immediately after Change 1 (`v2.10.46` -> `mutago v2.10.45`).
- **Rationale**: Because `go-mutesting v2.10.46` and `mutago v2.10.45` share the exact same AST/coverage/ID engine, comparing `make mutation-dry-run` and `make mutation-formal-dry-run` before and after Change 2 must yield identical candidate counts and zero `triage --check` anchor mismatches.

### 2. Clean rename of wrapper outputs (`go-mutesting-*` -> `mutago-*`)
- **Choice**: Switch `scripts/mutation.sh:664-689,722,774,1067,1088`, `scripts/formal_mutation.py:788-805,1638,2650`, `.agents/rules/ci-workflows.md:13`, and `.agents/runbooks/mutation-testing.md:20,38` to `mutago-summary.json`, `mutago-agentic.json`, `mutago-gitlab.json`, `mutago-report.html`, and `mutago.log`.
- **Rationale**: `mutago` natively writes `mutago-*` filenames for `--logger-summary-json`, `--logger-agentic-json`, `--logger-gitlab`, and `--html-output` (`docs/json-outputs.md`), and `artifacts/mutation/` is `.gitignore`d (`.gitignore:47-48`). Maintaining fake `go-mutesting-*` aliases would create permanent naming confusion.
- **Alternative considered**: Symlinking or renaming `mutago-*` back to `go-mutesting-*` — rejected because CI artifacts, Make targets, and LLM runbooks already belong to Invowk and benefit from matching upstream CLI output.

### 3. Synchronize Dependabot `DENY_GOMOD` and workflow/rule docs atomically
- **Choice**: Replace `github.com/jonbaldie/go-mutesting/v2` with `github.com/quality-gates/mutago/v2` simultaneously in `go.mod` (via `go get -tool ...@v2.10.45` and `@none`), `.github/dependabot.yml:55`, `scripts/dependabot-gate.py:323,333`, `.agents/rules/version-pinning.md:42,51`, `.agents/rules/commands.md:3`, `.agents/rules/ci-workflows.md:13`, `.agents/skills/ci-update/SKILL.md:39,48,195`, and `.agents/skills/dep-audit/SKILL.md:151`.
- **Rationale**: `scripts/test_dependabot_gate.py` enforces 1:1 parity between `DENY_GOMOD` and `.github/dependabot.yml` `exclude-patterns`. Note `.github/workflows/mutation-testing.yml:86-96` invokes Make targets and uploads `artifacts/mutation/.../` directory-wide, so it works automatically without hardcoding `go-mutesting-*` filenames.

## Risks / Trade-offs

- [Risk: `mutago v2.10.45` introduces `github.com/fatih/color` / `jessevdk/go-flags` / `gopkg.in/yaml.v3` version drift in `go.mod`] -> Mitigation: Already present in `go.mod` (`lines 119,171,307`), verify `make tidy` produces clean `go.mod`/`go.sum` and `make test` + `make vulncheck` pass.
- [Risk: Missing a hardcoded `go-mutesting` string in wrapper tests or formal scripts] -> Mitigation: Grep live code/scripts (`scripts/`, `Makefile`, `.agents/`, `.github/`) excluding historical memorials/triage logs, and run `make test-scripts` + `make check-agent-docs`.

## Maintainer decisions

- `2026-12-01`: Include migration from `jonbaldie/go-mutesting` to `quality-gates/mutago` as an explicit **BREAKING** change sequenced right after `quality-lint-mutation-formal`.

## Open questions

- None.
