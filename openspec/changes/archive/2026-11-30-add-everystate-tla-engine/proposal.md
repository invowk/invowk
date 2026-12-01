# Proposal: Add Pinned `everystate` Opt-In Fast TLA+ Engine and Dual-Engine Parity Mode

## Why

TLC `1.7.4` spawns a cold JVM per command and per trace in `scripts/formal.py` (`check_tlc_models` and `check_trace_suites`). In local measurements across all 6 Invowk TLA+ models (98 commands) with 24 workers:

- **TLC `1.7.4`**: `26.08s` wall / `563.61s` CPU sum (`ConcurrentModuleEdits`: `444.49s` CPU); `ServerbaseTrace` + `AtomicWriteTrace` (`22` traces): `2.68s`.
- **`mattzcarey/everystate` `v0.4.4`** (Rust, zero Java): `0.30s` wall / `2.24s` CPU sum (**`86.40x` wall / `252.07x` CPU speedup**), with **98/98 matching verdicts**, **98/98 matching violated properties**, and **30/30 matching `distinct_states`**; `ServerbaseTrace` + `AtomicWriteTrace`: `0.05s` (`22/22` matched).

However, empirical testing and adversarial review also revealed **three hard blockers** against replacing TLC in the required CI check today:
1. `everystate` accepts `-coverage 1` as a silent no-op and emits **zero action-coverage lines** (`0/98` commands vs `70/98` in TLC), which would silently disable Invowk's `dead_actions` gate.
2. `everystate conform -hidden N` currently allows any unlogged spec step (`issue #17`), accepting invalid traces that skip observable states (`Created -> Running` passed under `-hidden 4`), whereas `TraceBase.tla` forbids skipping observable states.
3. `everystate` (`created 2026-11-12`) has open issues for unbounded memory/OOM (`#16`) and elevated liveness memory (`#20`: 9 GB vs 1.6 GB in TLC).

Therefore, Invowk should adopt `everystate` **now** as a pinned, checksum-verified, opt-in local fast-iteration and dual-engine parity engine — parameterized cleanly on existing `formal-tla` / `formal-traces` targets plus one convenience `make formal-tla-fast` target — while keeping TLC `1.7.4` authoritative in CI until explicit promotion criteria are met.

## What Changes

- **Manifest & Version Pinning (`formal/manifest.toml`, `.agents/rules/version-pinning.md`)**:
  - Add `[tools.everystate]` pinning `version = "0.4.4"` with per-OS/arch release archive URLs and SHA-256 digests (`linux/amd64`, `linux/arm64`, `darwin/amd64`, `darwin/arm64`, `windows/amd64`), verified before every execution.
  - Fetch `everystate` **lazily** (only via `scripts/formal.py fetch --tool everystate` or when `--tla-engine everystate|both` runs) so default CI and Alloy/TLC-only runs never download unused binaries.
- **Parameterized Engine Selection (`scripts/formal.py`, `Makefile`)**:
  - Add `--tla-engine {tlc,everystate,both}` (default `tlc`) to `scripts/formal.py` (`tla`, `traces`, `all`) and `FORMAL_TLA_ENGINE ?= tlc` in `Makefile` (`formal-tla`, `formal-traces`, `formal`) — zero duplicated Make targets for models/traces.
  - Add one convenience target `make formal-tla-fast` that runs TLA+ model checks and trace suites locally via `FORMAL_TLA_ENGINE=everystate` in `< 1s` without requiring Java.
- **Fail-Closed Authority & Parity Guards**:
  - When `GITHUB_ACTIONS=true`, `scripts/formal.py` MUST fail closed if `--tla-engine everystate` is requested alone (preventing unguarded `dead_actions` in CI).
  - Locally, `--tla-engine everystate` prints an explicit notice that `dead_actions` action coverage is skipped and TLC remains authoritative.
  - `--tla-engine both` runs TLC and `everystate` side-by-side and fails on any verdict, violated-property, or `distinct_states` divergence.
- **Documented Promotion Path (`formal/README.md`)**: Record concrete upstream and parity criteria required before `everystate` (or `everystate conform`) can become authoritative in a future change.

## Capabilities

### Modified Capabilities

- `formal-verification-toolchain`: Adds optional pinned `everystate` tool definition, parameterized `--tla-engine` selection, CI authority guard, and dual-engine parity verification.
- `formal-ci-gate`: Adds explicit requirement preserving TLC `1.7.4` as the authoritative engine for the required `Models, golden vectors, and correspondence` CI check.

## Impact

- Runner & Tests: `scripts/formal.py`, `scripts/test_formal.py`.
- Manifest & Docs: `formal/manifest.toml`, `formal/README.md`, `Makefile`, `.agents/rules/version-pinning.md`, `.agents/rules/commands.md`, `.agents/skills/formal-verification/SKILL.md`, `.agents/skills/ci-update/SKILL.md`.
- CI: Zero slowdown or extra downloads in `.github/workflows/formal-verification.yml` (stays on TLC `1.7.4` by default).
