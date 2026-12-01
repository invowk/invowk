# Design

## Context

See `proposal.md` for motivation. Current diagram toolchain behavior:
- `.github/workflows/validate-diagrams.yml:51` pins D2 `v0.7.1` via `d2lang.com/install.sh` and scans **all** `docs/diagrams/**/*.d2` files (including `docs/diagrams/experiments/`, `:60`) with `d2 fmt --check` and `d2 validate`, followed by `scripts/check-diagram-readability.sh` (`:89`) and `scripts/check-diagram-renders.sh` (`:94`). It does not run `--layout=tala` compilation (`:8-9`).
- `scripts/render-diagrams.sh:66-88` probes `d2 --layout=tala` and checks `d2 layout tala` for `--tala-seeds` (`--tala-seeds=100`), pruning `docs/diagrams/rendered` and `docs/diagrams/experiments` (`:166-168`) and stamping `<!-- invowk-diagram-source: <path> sha256:<hash> layout:<layout> seed:<seed> -->` (`:123`).
- `scripts/check-diagram-renders.sh:37-70` verifies all 23 production `.d2` files match their stamped SHA-256 in `docs/diagrams/rendered/**/*.svg` and rejects orphaned SVGs.
- `scripts/check-diagram-readability.sh:49-83` parses `docs/diagrams/flowcharts/*.d2` textually and requires `Start:` with `{` on the same line and `shape: oval` on its own line inside the block.
- All 23 production `.d2` files declare `vars.d2-config.layout-engine: tala` (`docs/diagrams/c4/context.d2:8-12`, `docs/diagrams/c4/container.d2:12-16`, `docs/diagrams/c4/component-runtime.d2:12-16`, `docs/diagrams/flowcharts/runtime-decision.d2:12-16`, `docs/diagrams/sequences/execution-main.d2:8-12`).
- `docs/diagrams/c4/component-runtime.d2:138-163` defines `virtual` (`ShRuntime`) and `lua` (`LuaRuntime`) inside `runtime_pkg`, and `docs/diagrams/c4/container.d2:268-413` defines `runtimes` (`runtime_virtual`, `runtime_lua`, `runtime_container`) and `container_infra` (`ssh_server`, `tui_server`).
- `.agents/skills/d2-diagrams/SKILL.md:40-44` and `references/layout-engines.md:100` (plus `agent-workflow.md` and `sequence-diagrams.md`) still document `v0.7.1` quirks and pre-open-source TALA availability.

## Goals / Non-Goals

**Goals:**
- Upgrade D2 to `v0.10.1` across CI, rules, skills, and all 23 committed SVGs.
- Close the `d2 validate` parse-only gap in CI using a deterministic, non-flaky `--layout=tala` temporary compilation step.
- Add concise, high-signal D2 annotations to highlight Invowk's non-sandbox virtual runtime invariant and container isolation/callback boundary.

**Non-Goals:**
- Replacing `--tala-seeds=100` flag handling in `scripts/render-diagrams.sh` if `d2 layout tala` already supports it natively (keep `scripts/render-diagrams.sh` as the single owner of deterministic seed probing).
- Enforcing byte-for-byte SVG equality between CI Ubuntu renders and developer-committed SVGs (font/environment differences cause unnecessary churn).
- Modifying `docs/diagrams/experiments/` SVGs unless `d2 fmt --check` or `d2 validate` under `v0.10.1` requires formatting adjustments in those `.d2` files.

## Decisions

### 1. Add a temporary-output `--layout=tala` CI smoke render step
- **Choice**: Keep `scripts/check-diagram-renders.sh` as the freshness/hash gate and add a step in `.github/workflows/validate-diagrams.yml` that renders each of the 23 production `.d2` files with `d2 --layout=tala` to a temporary directory (`mktemp -d`), failing if any compilation fails.
- **Rationale**: Now that D2 `v0.9.0+` bundles open-source TALA, CI can catch compile-time errors (invalid shapes, style typos, unresolved `${var}`, layout crashes) without introducing flaky byte-level SVG diffs across OSes.
- **Alternative considered**: Re-rendering and comparing committed SVGs in CI via `git diff` — rejected due to cross-OS rendering noise (Ubuntu vs Fedora/macOS).

### 2. Keep `--tala-seeds=100` detection in `scripts/render-diagrams.sh`
- **Choice**: Retain `scripts/render-diagrams.sh:74-88` probing (`d2 layout tala 2>&1 | grep -q -- '--tala-seeds'`) rather than injecting `vars.d2-config.data.tala-seeds: 100` into all 23 `.d2` headers.
- **Rationale**: Verify during apply that D2 `v0.10.1`'s bundled TALA exposes `--tala-seeds`; keeping the seed in `scripts/render-diagrams.sh` avoids touching all 23 `.d2` headers unnecessarily and stays compatible with `.agents/skills/d2-diagrams/SKILL.md:101-105`. (If `v0.10.1` uses a changed flag or `d2-config` key, adjust `scripts/render-diagrams.sh` and `SKILL.md` together.)

### 3. Targeted D2 `v0.10.1` annotations on C4 architecture diagrams
- **Choice**: Add focused annotations (`box`/`highlight` + concise note) in:
  1. `docs/diagrams/c4/component-runtime.d2` on `runtime_pkg.virtual` / `runtime_pkg.lua` (`:138-163`) emphasizing that virtual runtimes are **not a sandbox** (explicitly allowed binaries run as native host processes).
  2. `docs/diagrams/c4/container.d2` on `invowk_cli.runtimes.runtime_container` / `invowk_cli.container_infra.ssh_server` (`:310-376`) emphasizing Linux-only containers and host-callback boundary.
- **Rationale**: Directly reflects the hard invariants in `AGENTS.md` without cluttering the 16 flowcharts or 3 sequence diagrams, which still gain Sequence Diagrams v2 and native SVG Markdown labels automatically when re-rendered.

### 4. Compatibility audit for D2 `v0.10.1` breaking changes & scripts
- **Choice**: Before re-rendering, test all `.d2` files (including `docs/diagrams/experiments/`) with `d2 fmt --check` and `d2 validate` on `v0.10.1`, confirm no shape uses unquoted reserved keyword `annotation` (PR #3085), confirm `d2 fmt v0.10.1` keeps `Start: { shape: oval }` multi-line formatting required by `scripts/check-diagram-readability.sh:49-83`, and verify `make check-agent-docs` after updating `.agents/skills/d2-diagrams/`.

## Risks / Trade-offs

- [Risk: `d2 fmt v0.10.1` reformats `.d2` files or `docs/diagrams/experiments/*.d2`, changing SHA-256 hashes or `Start:` block layout] -> Mitigation: Run `d2 fmt --check` and `scripts/check-diagram-readability.sh` immediately after installing `v0.10.1`; if `Start:` formatting changes, update `check-diagram-readability.sh` or `.d2` formatting deliberately before re-rendering all 23 production SVGs.
- [Risk: New `d2 validate` warnings/errors in `v0.10.1` on existing `.d2` sources or `experiments/`] -> Mitigation: Fix any `v0.10.1` source warnings (such as reserved keywords) before committing SVGs.
- [Risk: `d2 layout tala` in `v0.10.1` changes `--tala-seeds` CLI syntax] -> Mitigation: Check `d2 layout tala --help` output in Task 1 and align `scripts/render-diagrams.sh` if needed.

## Maintainer decisions

- `2026-12-01`: Include targeted D2 `v0.10.1` highlight annotations on C4 diagrams alongside the D2 `v0.10.1` + bundled TALA CI/render upgrade.

## Open questions

- None (exact `d2 layout tala` seed flag behavior and `d2 fmt` output on `v0.10.1` are verified in Task 1 before re-rendering).
