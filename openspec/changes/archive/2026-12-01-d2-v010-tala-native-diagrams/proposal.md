# Proposal

## Why

Invowk currently pins D2 at `v0.7.1`, before upstream opened and bundled the TALA layout engine (`v0.9.0`) and introduced annotations, sequence diagrams v2, native SVG Markdown rendering (removing `foreignObject`), faster layout, and ~18-24% smaller SVG output (`v0.9.0`–`v0.10.1`). Because `v0.7.1` lacked public TALA and `d2 validate` only parses syntax, `.github/workflows/validate-diagrams.yml` cannot detect compile-time layout errors or keep TALA renders verifiable in CI.

## What Changes

- Upgrade D2 pin from `v0.7.1` to `v0.10.1` across `.github/workflows/validate-diagrams.yml`, `.agents/rules/version-pinning.md`, and `.agents/skills/d2-diagrams/` (`SKILL.md` and references `agent-workflow.md`, `layout-engines.md`, `sequence-diagrams.md`), removing obsolete TALA license/plugin and `--tala` installer caveats.
- Add a non-flaky TALA compilation smoke step (`d2 --layout=tala` to a temporary directory) in `.github/workflows/validate-diagrams.yml` alongside existing `d2 fmt --check`, `d2 validate`, readability, and render-manifest checks.
- Verify all `.d2` sources (including `docs/diagrams/experiments/`) pass `d2 fmt --check`, `d2 validate`, and `scripts/check-diagram-readability.sh` under `v0.10.1` (checking for unquoted `annotation` keywords and single-line block formatting).
- Add high-signal D2 `v0.10.1` annotations on key architectural invariants (non-sandbox warning on `virtual`/`lua` in `docs/diagrams/c4/component-runtime.d2`, and virtual-vs-container isolation / host-callback boundary in `docs/diagrams/c4/container.d2`).
- Re-render all 23 production SVG assets via `make render-diagrams` (`TALA`, `--tala-seeds=100` where supported) so committed SVGs reflect `v0.10.1`, Sequence Diagrams v2, native SVG Markdown labels, and updated SHA-256 stamps.

## Capabilities

### New Capabilities
- `diagram-toolchain-maintenance`: Defines the pinned D2 diagram toolchain contract, synchronized CI/rule references, TALA compilation verification, readability/render-freshness checks, and annotation hygiene.

### Modified Capabilities
- None.

## Impact

- Affected files: `.github/workflows/validate-diagrams.yml`, `.agents/rules/version-pinning.md`, `.agents/skills/d2-diagrams/SKILL.md`, `.agents/skills/d2-diagrams/references/{agent-workflow,layout-engines,sequence-diagrams}.md`, `scripts/render-diagrams.sh` (only if `--tala-seeds` detection or validation needs adjustment), `docs/diagrams/c4/component-runtime.d2`, `docs/diagrams/c4/container.d2`, and all 23 rendered SVGs under `docs/diagrams/rendered/`.
