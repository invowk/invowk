# Proposal

## Why

Upstream development of `github.com/jonbaldie/go-mutesting/v2` explicitly moved to `github.com/quality-gates/mutago/v2` (`mutago v2.10.45` is in 1:1 engine lockstep with `go-mutesting v2.10.46`). Migrating immediately after `quality-lint-mutation-formal` isolates the Go `1.27` mutant-recovery upgrade from the **BREAKING** internal tool/report-artifact rename (`go-mutesting-*` -> `mutago-*`), making 1:1 mutant count and baseline-ID parity mechanically provable.

## What Changes

- **BREAKING**: Replace Go tool dependency `github.com/jonbaldie/go-mutesting/v2/cmd/go-mutesting` (`v2.10.46`) with `github.com/quality-gates/mutago/v2/cmd/mutago` (`v2.10.45`) in `go.mod` and `scripts/mutation.sh`.
- **BREAKING**: Rename generated mutation report filenames and log contract from `go-mutesting-{summary,agentic,gitlab}.json`, `go-mutesting-report.html`, and `go-mutesting.log` to `mutago-{summary,agentic,gitlab}.json`, `mutago-report.html`, and `mutago.log` across `scripts/mutation.sh`, `scripts/formal_mutation.py`, `scripts/test_mutation.sh`, `scripts/test_formal_mutation.py`, `.agents/rules/ci-workflows.md`, and `.agents/runbooks/mutation-testing.md` (while preserving `report.json` via `json_output: true`, `tools/mutation/baselines/*.json`, exit code `4`, and `MutantIDAt` hashes).
- Update Dependabot sync-pair exclusions in `.github/dependabot.yml` and `scripts/dependabot-gate.py` (`DENY_GOMOD`) from `github.com/jonbaldie/go-mutesting/v2` to `github.com/quality-gates/mutago/v2`.
- Synchronize `AGENTS.md`, `.agents/rules/version-pinning.md`, `.agents/rules/commands.md`, `.agents/skills/ci-update/SKILL.md`, `.agents/skills/dep-audit/SKILL.md`, and `scripts/mutation-formal-exec.sh` comments/contracts.

## Migration notes

- **Developer & CI tooling**: Any local scripts, CI artifact parsers, or developer commands referencing `go tool go-mutesting` or `artifacts/mutation/**/{go-mutesting-summary.json,go-mutesting-agentic.json,go-mutesting-gitlab.json,go-mutesting-report.html,go-mutesting.log}` must switch to `go tool mutago` and the corresponding `mutago-*` filenames.
- **Baselines & triage ledgers**: Existing `tools/mutation/baselines/root-baseline.json`, `tools/mutation/baselines/formal-bindings-baseline.json`, and `tools/mutation/triage/formal-bindings.toml` require **no** hash migration because `mutago v2.10.45` preserves the exact `MutantID`/`MutantIDAt` MD5 algorithm.

## Capabilities

### New Capabilities
- None.

### Modified Capabilities
- `mutation-testing`: Switch the canonical pinned mutation tool from `go-mutesting` to `github.com/quality-gates/mutago/v2/cmd/mutago` (`v2.10.45`) and update the machine-readable report filename contract to `mutago-*` while preserving `report.json`, exit code `4`, `--git-diff-lines`, and `MutantIDAt` baseline stability.

## Impact

- Affected files: `go.mod`, `go.sum`, `scripts/mutation.sh`, `scripts/formal_mutation.py`, `scripts/mutation-formal-exec.sh`, `scripts/test_mutation.sh`, `scripts/test_formal_mutation.py`, `.github/dependabot.yml`, `scripts/dependabot-gate.py`, `.agents/rules/version-pinning.md`, `.agents/rules/commands.md`, `.agents/rules/ci-workflows.md`, `.agents/runbooks/mutation-testing.md`, `.agents/skills/ci-update/SKILL.md`, `.agents/skills/dep-audit/SKILL.md`.
- Historical archives (`tools/mutation/triage/current-full-scan.md`, `.agents/memorials/tooling-and-ci-history.md`) remain unchanged as version-scoped historical evidence.
