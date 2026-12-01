# Tasks

## 1. Upgrade D2 Pin and Verify `v0.10.1` Compatibility

- [ ] 1.1 Update D2 install pin from `v0.7.1` to `v0.10.1` in `.github/workflows/validate-diagrams.yml` and `.agents/rules/version-pinning.md`.
- [ ] 1.2 Install D2 `v0.10.1` locally and verify `d2 --version`, `d2 layout tala` (`--tala-seeds` flag availability in `scripts/render-diagrams.sh`), `d2 fmt --check` across all `docs/diagrams/**/*.d2` (including `experiments/`), `d2 validate`, and `scripts/check-diagram-readability.sh`.
- [ ] 1.3 Add a temporary-output `--layout=tala` compilation smoke step across the 23 production `.d2` files in `.github/workflows/validate-diagrams.yml` and verify workflow YAML parses cleanly with PyYAML.
- [ ] 1.4 Narrowest check: `d2 --version` shows `v0.10.1` and `python3 -c 'import yaml; yaml.safe_load(open(".github/workflows/validate-diagrams.yml"))'` plus `./scripts/check-diagram-readability.sh` pass.

## 2. Add Highlight Annotations and Re-render Production SVGs

- [ ] 2.1 Add concise D2 `v0.10.1` highlight annotations in `docs/diagrams/c4/component-runtime.d2` (non-sandbox invariant on `virtual`/`lua`) and `docs/diagrams/c4/container.d2` (Linux-only container & host-callback boundary), keeping layout clean and readable.
- [ ] 2.2 Run `make render-diagrams` (with bundled TALA) to format `.d2` sources and regenerate all 23 production SVGs under `docs/diagrams/rendered/` with `v0.10.1`, Sequence Diagrams v2, and native SVG Markdown labels; verify `make check-diagram-renders` and `make check-diagram-readability` pass and inspect representative SVG diffs.
- [ ] 2.3 Narrowest check: `make check-diagram-renders && make check-diagram-readability` passes with zero stale or orphaned SVGs.

## 3. Update D2 Skill Docs and Run Completion Gates

- [ ] 3.1 Update `.agents/skills/d2-diagrams/SKILL.md` and `references/{agent-workflow,layout-engines,sequence-diagrams}.md` for D2 `v0.10.1` (bundled open-source TALA, `--layout=tala` CI compile gate, removal of obsolete `--tala` / proprietary-plugin notes, and `annotations` guidance).
- [ ] 3.2 Run completion gates from `.agents/rules/checklist.md` relevant to this non-Go diagram/CI/docs change: `make check-agent-docs`, `make check-diagram-renders`, `make check-diagram-readability`, `make test-scripts`, `make lint`, and `make test`.
