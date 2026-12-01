# Proposal

## Why

Invowk currently runs Go `1.27.4` with `go-mutesting v2.8.3`, `golangci-lint v2.13.1`, and `everystate 0.4.4`. Upstream `go-mutesting v2.10.35` fixed silent loss of type-dependent mutants under Go `1.27.2+` (`golang.org/x/tools v0.52.0`, export data v5), while `golangci-lint v2.15.0` and `everystate 0.4.6` bring Go `1.27`-era analyzer fixes and TLA+ memory/SANY improvements. Upgrading these quality, mutation, and formal-verification pins **first**—while keeping the existing `go-mutesting` CLI/report contract intact before migrating to `quality-gates/mutago`—ensures subsequent code upgrades are checked by the updated linters and isolates Go `1.27` mutant recovery from tool-lineage renaming.

## What Changes

- Upgrade `github.com/golangci/golangci-lint/v2` tool pin from `v2.13.1` to `v2.15.0` across `go.mod`, `scripts/golangci-lint.sh`, `scripts/test_golangci_lint.sh`, and `.agents/rules/version-pinning.md`; refresh `.golangci.toml` formatter notes (keeping `gofumpt` as the sole formatter) and resolve any newly surfaced lint findings without broad suppressions.
- Upgrade `github.com/jonbaldie/go-mutesting/v2` tool pin from `v2.8.3` to `v2.10.46` across `go.mod`, `scripts/mutation.sh`, and `.agents/rules/version-pinning.md`:
  - Enable `json_output: true` via `--config` so `go-mutesting v2.10.5+` continues emitting `report.json` required by `scripts/mutation.sh` and `scripts/formal_mutation.py`.
  - Extend `mutant_id` in `scripts/formal_mutation.py` to match upstream `MutantIDAt` occurrence indexing (`occurrence > 0` suffix `\x00<occurrence>`) while preserving `MutantID` (`occurrence == 0`) baseline compatibility.
  - Preserve existing accepted-survivor baselines without blind regeneration; triage any mutants newly recovered by Go `1.27.2+` export data support (`v2.10.35`) and `switch`/`select`/`&&`/`||` coverage (`v2.10.33`) explicitly.
- Upgrade optional `[tools.everystate]` pin in `formal/manifest.toml` from `0.4.4` to `0.4.6` across all five supported platforms (`linux_amd64`, `linux_arm64`, `darwin_amd64`, `darwin_arm64`, `windows_amd64`), updating `scripts/test_formal.py`, `formal/README.md`, and `.agents/rules/version-pinning.md` while keeping prebuilt `-workers 1` in-memory execution (without unsupported `-store sqlite:`).

## Capabilities

### New Capabilities
- None.

### Modified Capabilities
- `lint-tooling-quality-gates`: Update the normalized `golangci-lint` contract for the `v2.15.0` upgrade and single-formatter (`gofumpt`) enforcement under Go `1.27`.
- `mutation-testing`: Preserve the `report.json` contract (`json_output: true` config for `v2.10.5+`), support `MutantIDAt` occurrence-indexed stable IDs (`v2.10.46`), and enforce non-regeneration of baselines during routine tool refreshes.
- `formal-verification-toolchain`: Update the optional `[tools.everystate]` contract for `0.4.6` and explicitly keep prebuilt binaries on in-memory execution without `-store sqlite:`.

## Impact

- Affected files: `go.mod`, `go.sum`, `.golangci.toml`, `scripts/golangci-lint.sh`, `scripts/test_golangci_lint.sh`, `scripts/mutation.sh`, `scripts/test_mutation.sh`, `scripts/formal_mutation.py`, `scripts/test_formal_mutation.py`, `formal/manifest.toml`, `formal/README.md`, `scripts/test_formal.py`, `.agents/rules/version-pinning.md`, and any Go source files flagged by `golangci-lint v2.15.0`.
- Explicit non-goal: Migrating from `github.com/jonbaldie/go-mutesting/v2` to `github.com/quality-gates/mutago/v2` is intentionally deferred to the immediately following change (`migrate-go-mutesting-to-mutago`) so engine recovery and module/artifact renaming are never conflated.
