# Design

## Context

See `proposal.md` for motivation and scope. Currently:
- `golangci-lint` is pinned at `v2.13.1` in `go.mod:147` (and `tool` directive at `go.mod:314`), enforced by `scripts/golangci-lint.sh:12,59-64`, asserted six times as `"v2.13.1"` in `scripts/test_golangci_lint.sh:121,133,148,161,183,220`, and documented in `.agents/rules/version-pinning.md:43`. `.golangci.toml:752-758` keeps `gofumpt` (`v0.11.0`) as the sole Go formatter because `golangci-lint v2.13.1`'s bundled `gofmt`/`goimports` lagged Go `1.27`.
- `go-mutesting` is pinned at `v2.8.3` in `go.mod:174` (and `tool` directive at `go.mod:318`), enforced via `go version -m` in `scripts/mutation.sh:10-12,573-588`, and documented in `.agents/rules/version-pinning.md:42`. Both `scripts/mutation.sh:665,680` and `scripts/formal_mutation.py:1632-1652` depend on `report.json`, while `scripts/formal_mutation.py:867-871` implements `mutant_id()` matching `go-mutesting v2.8.3`'s `internal/baseline` `MutantID`.
- `everystate` is pinned at `0.4.4` in `formal/manifest.toml:35-62` across all five `SUPPORTED_EVERYSTATE_PLATFORMS` (`scripts/formal.py:66`), documented in `formal/README.md:54` and `.agents/rules/version-pinning.md:73`, and exercised by `scripts/test_formal.py:1038-1188,1303-1314`.

## Goals / Non-Goals

**Goals:**
- Upgrade `golangci-lint` to `v2.15.0`, `go-mutesting` to `v2.10.46`, and `everystate` to `0.4.6` with every synchronized pin, wrapper, and test updated atomically.
- Fix Go `1.27.2+` type-dependent mutant loss (`go-mutesting v2.10.35`) without changing the `go-mutesting` CLI/report surface before the subsequent `mutago` migration.
- Preserve `report.json` output (`v2.10.5+` opt-in change) and `MutantIDAt` anchor compatibility (`v2.10.46`) while keeping accepted-survivor baselines intact unless explicitly triaged.

**Non-Goals:**
- Migrating `github.com/jonbaldie/go-mutesting/v2` to `github.com/quality-gates/mutago/v2` (handled by `migrate-go-mutesting-to-mutago`).
- Re-enabling `gofmt`/`goimports` in `.golangci.toml` or adding noisy linters (`exhaustruct`, complexity caps).
- Enabling `everystate -store sqlite:` (prebuilt archives omit Cargo `sqlite` feature) or promoting `everystate` to an authoritative CI engine.

## Decisions

### 1. Keep `gofumpt` as sole Go formatter under `golangci-lint v2.15.0`
- **Choice**: Bump `golangci-lint` (`go.mod:147`, `scripts/golangci-lint.sh:12`, `scripts/test_golangci_lint.sh`, `.agents/rules/version-pinning.md:43`) and keep `[formatters] enable = ["gofumpt"]` in `.golangci.toml:759-763`, updating the rationale comment at `.golangci.toml:752-758` to reference `v2.15.0` / `gofumpt v0.12.0`.
- **Rationale**: `gofumpt v0.12.0` is a strict superset of `gofmt` with import grouping (`module-path = "github.com/invowk/invowk"` at `.golangci.toml:769`). Adding `gofmt`/`goimports` adds zero extra enforcement while risking formatter disagreement on Go `1.27` syntax.
- **Alternative considered**: Enabling new `exhaustive v0.15` options (`explicit-exhaustive`, `mapliteral`, `ignore-constants`) or extra linters; kept optional/deferred unless `scripts/golangci-lint.sh linters` shows zero-noise value during implementation.

### 2. Preserve `report.json` via explicit `json_output: true` configuration
- **Choice**: Pass an explicit `--config` file setting `json_output: true` when `scripts/mutation.sh` invokes `go-mutesting` for non-dry-run profiles (`scripts/mutation.sh:601-658,944-988`).
- **Rationale**: Upstream `go-mutesting v2.10.5` stopped writing `report.json` by default unless `json_output: true` is configured (`--logger-summary-json` and `--logger-agentic-json` in `scripts/mutation.sh:614-615,966-967` do not emit `report.json`). Passing a dedicated minimal config preserves `scripts/mutation.sh:665,680` and `scripts/formal_mutation.py:1632-1652` with zero downstream breakage.
- **Alternative considered**: Rewriting `scripts/formal_mutation.py` to stop reading `report.json` and read only `go-mutesting-agentic.json` — rejected because `load_mutants` (`scripts/formal_mutation.py:1632-1652`) reads `killed`, `skipped`, and `errored` classes from `report.json`, which `agentic` omits.

### 3. Support `MutantIDAt` occurrence indexing in `scripts/formal_mutation.py`
- **Choice**: Extend `mutant_id(file, mutator, removed, added, occurrence=0)` in `scripts/formal_mutation.py:867-871` so `occurrence == 0` retains the exact existing MD5 (`<file>\0<mutator>\0<removed>\0<added>`) while `occurrence > 0` appends `\0<occurrence>`, matching upstream `MutantIDAt`.
- **Rationale**: `MutantID` (`occurrence == 0`) stays byte-for-byte identical for existing baselines, while identical-text mutants in the same file/mutator no longer collide under `v2.10.46`.
- **Alternative considered**: Ignoring `occurrence > 0` — rejected because `triage --check` (`scripts/formal_mutation.py:923`) would fail anchor verification on any later-occurrence survivor.

### 4. Retain `go version -m` authoritative version verification; treat `--version` as diagnostic
- **Choice**: Keep `go version -m` module-version extraction in `scripts/mutation.sh:573-588` as the authoritative pin check, optionally surfacing `--version` (`v2.10.0+`) only as diagnostic output.
- **Rationale**: Consistent with `scripts/golangci-lint.sh:59-64` and `.agents/rules/version-pinning.md:40`.

### 5. Do not regenerate baselines blindly after Go `1.27` mutant recovery
- **Choice**: Run `make mutation-dry-run` and `make mutation-formal-dry-run` before/after the `v2.10.46` bump to measure mutant recovery from `v2.10.35` (export data v5) and `v2.10.33` (`switch`/`select`/`&&`/`||` coverage). Keep `tools/mutation/baselines/*.json` untouched during the tool upgrade; handle any newly discovered escaped mutants via killing tests or explicit survivor triage.
- **Rationale**: Mandated by `openspec/specs/mutation-testing/spec.md` ("Baselines are not recomputed by tool refresh").

### 6. Upgrade `everystate` to `0.4.6` without `-store sqlite:`
- **Choice**: Update `formal/manifest.toml:35-62` with `0.4.6` URLs and verified `archive_sha256` + `binary_sha256` for all 5 platforms, update `formal/README.md:54`, `.agents/rules/version-pinning.md:73`, and `scripts/test_formal.py:1038-1188` assertions/fixtures where appropriate, and keep `run_everystate` (`scripts/formal.py:918-928`) unchanged.
- **Rationale**: Upstream PR #71 confirms prebuilt `everystate` binaries omit the Cargo `sqlite` feature; PR #76 fixes archive executable permissions (`0755`) without changing the single-binary tar layout required by `safe_extract_tar_gz_binary` (`scripts/formal.py:547-576`).

## Risks / Trade-offs

- [Risk: `golangci-lint v2.15.0` flags existing Go code (`errcheck 1.30`, `revive 1.17.1`, `modernize` `x/tools 0.52`, `gofumpt v0.12`)] -> Mitigation: Fix real code issues directly in small scoped edits (never blanket `//nolint` or baseline expansion); run `make lint` and `scripts/golangci-lint.sh run-darwin`.
- [Risk: `go-mutesting v2.10.46` uncovers escaped mutants previously hidden by Go `1.27` export data loss] -> Mitigation: Capture before/after dry-run counts and advisory full reports; if `mutation-formal` surfaces new survivors outside `formal-bindings-baseline.json`, add killing tests or document a separate triage follow-up rather than regenerating baselines silently.
- [Risk: `everystate 0.4.6` archive layout or SHA-256 differs per platform] -> Mitigation: Download all 5 release tarballs, verify `tar -tzf` contains only `everystate`/`everystate.exe`, compute both `archive_sha256` and `binary_sha256`, and verify `scripts/formal.py fetch --tool everystate` + `--tla-engine both`.

## Maintainer decisions

- `2026-12-01`: Isolate quality/mutation/formal pin updates (`v2.15.0`, `v2.10.46`, `0.4.6`) into Change 1 before running `migrate-go-mutesting-to-mutago` (Change 2) and code upgrades (Changes 3 and 5).
- `2026-12-01`: Reject adding `everystate -store sqlite:` because upstream prebuilt binaries omit `sqlite` support.

## Open questions

- None (exact `everystate 0.4.6` checksums and any new `golangci-lint v2.15.0` findings are verified mechanically during apply).
