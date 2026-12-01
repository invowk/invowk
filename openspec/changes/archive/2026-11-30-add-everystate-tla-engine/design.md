# Design: Add Pinned `everystate` Opt-In Fast TLA+ Engine and Dual-Engine Parity Mode

## Context

In `scripts/formal.py`, TLC `1.7.4` is executed in `run_tlc` (`scripts/formal.py:727-742`) inside `check_tlc_models` (`L854-L900`, passing `("-coverage", "1")`) and `check_trace` (`L1571-L1580`, passing `("-deadlock",)`). Each command and each trace spawns a fresh JVM with `-workers 1`, causing JVM startup to dominate wall-clock and CPU time.

Empirical PoC 1 measurements (`2026-11-30`) on all 6 Invowk TLA+ models (`98` commands) and `ServerbaseTrace` + `AtomicWriteTrace` (`22` traces) established:
- **Exact parity on verdicts and state counts**: `98/98` verdicts, `98/98` violated properties, `30/30` `distinct_states`, and `22/22` trace verdicts matched between TLC `1.7.4` and `everystate v0.4.4`.
- **Speedup**: `26.08s` wall / `563.61s` CPU (TLC) vs `0.30s` wall / `2.24s` CPU (`everystate v0.4.4`) — **86.40x wall / 252.07x CPU speedup**; trace validation `1.60s`/`1.08s` (TLC) vs `0.03s`/`0.02s` (`everystate`).
- **Critical compatibility gaps**:
  1. `everystate` accepts `-coverage 1` as a compatibility no-op and prints **no** `<Action line ...>` coverage counts (`0/98` commands with coverage output vs `70/98` in TLC), which causes `parse_tlc_output` (`scripts/formal.py:680-693`) to return `zero_state_actions = ()` and silently bypass `dead_actions` enforcement (`evaluate_tlc_command`, `L843-L845`).
  2. `everystate conform -hidden N` currently allows arbitrary unlogged transitions (`issue #17`), causing an invalid trace (`Created -> Running`) to pass under `-hidden 4` while passing with `-hidden 0` only when every observable transition is a single spec step.
  3. `everystate` is `v0.4.4` (created `2026-11-12`) with open memory issues (`#16` OOM cap, `#20` 9 GB vs 1.6 GB liveness RSS).

## Goals / Non-Goals

**Goals:**
- Give local developers and agents `< 1s` Java-free TLA+ model and trace iteration (`make formal-tla-fast` / `FORMAL_TLA_ENGINE=everystate`) using a pinned, SHA-256-verified binary.
- Support `--tla-engine both` for parity auditing without duplicating Make targets or CI workflows.
- Fail closed against accidental replacement of TLC's authoritative `dead_actions` gate in CI.

**Non-Goals:**
- Replacing `tla2tools.jar` `1.7.4` in `.github/workflows/formal-verification.yml`.
- Replacing `*Trace.tla` / `TraceBase.tla` with `everystate conform` until upstream `-hidden` action restrictions (`#17`) land and pass parity checks.

## Decisions

### D1. `[tools.everystate]` manifest schema and lazy per-OS fetch
- Extend `formal/manifest.toml:19-32` with `[tools.everystate]` declaring `version = "0.4.4"`, archive format, and `[tools.everystate.platforms.<goos>_<goarch>]` (`url`, `archive_sha256`, `binary_sha256`) for `linux_amd64`, `linux_arm64`, `darwin_amd64`, `darwin_arm64`, and `windows_amd64`.
- Store extracted binary at `bin/formal/everystate-<version>` (or `.exe` on Windows) and verify its `binary_sha256` before every run.
- `scripts/formal.py fetch` defaults to fetching Alloy + TLA+ (matching CI), accepting `--tool all|alloy|tla|everystate` so CI never downloads `everystate` unless explicitly invoked.

### D2. Single parameterized `--tla-engine` flag across `formal.py` and `Makefile`
- `Makefile:215-227` adds `FORMAL_TLA_ENGINE ?= tlc` passed to `scripts/formal.py` (`tla`, `traces`, `all`) and adds one convenience target `formal-tla-fast` (runs `tla` + `traces` with `--tla-engine everystate`).
- Inside `scripts/formal.py`, `run_everystate` reuses the exact rendered `run.cfg` and `parse_tlc_output` (`everystate` emits TLC 2.19-compatible text framing and exit codes), keeping `-workers 1` for deterministic state counts.
- In `--tla-engine both`, `check_tlc_models` and `check_trace_suites` run TLC and `everystate` over the same `cfg_text` and assert equality of `(verdict, violated, distinct_states)` per command and `trace_verdict` per trace.

### D3. Fail-closed authority guard and sync pairs
- When `os.environ.get("GITHUB_ACTIONS") == "true"` and `--tla-engine everystate` is used alone, `scripts/formal.py` exits non-zero before running any model.
- Synchronize version-pinning documentation across `formal/manifest.toml`, `.agents/rules/version-pinning.md`, `.agents/rules/commands.md`, `.agents/skills/formal-verification/SKILL.md`, `.agents/skills/ci-update/SKILL.md`, and `formal/README.md`.

## Risks / Trade-offs

- **Risk**: Upstream `everystate` release asset URLs or binary behavior changes on future version bumps.
  -> **Mitigation**: Dual SHA-256 verification (archive + extracted binary), pinned version in `[tools.everystate]`, and `--tla-engine both` parity checks in `scripts/test_formal.py` + manual parity runs.
- **Risk**: Developers relying solely on `make formal-tla-fast` miss a `dead_actions` failure locally until PR CI runs TLC.
  -> **Mitigation**: Print a prominent stderr/stdout warning on every `everystate` run noting `dead_actions` was not checked and instructing `make formal-tla` before push.

## Maintainer decisions

- **2026-11-30**: Adopt `everystate v0.4.4` pinned with per-platform `archive_sha256` and `binary_sha256` in `[tools.everystate]`, lazy-fetched (`--tool everystate` or `FORMAL_TLA_ENGINE=everystate|both`), leaving CI `actions/cache` on `tlc` only, failing closed if `GITHUB_ACTIONS=true` with lone `everystate`, and deferring weekly CI parity until upstream resolves `-coverage`, `#16`, `#17`, and `#20`. TLC `1.7.4` remains the sole authoritative CI checker.

## Open questions

- **Optional weekly non-blocking parity job**: Should a future follow-up run `python3 scripts/formal.py --tla-engine both tla` in a scheduled advisory step once `everystate` publishes action-coverage support, to accumulate the 4 weekly parity runs?
- **`everystate` binary cache key**: Confirm `actions/cache` key in `.github/workflows/formal-verification.yml` stays keyed on `formal/manifest.toml` only if CI ever fetches `everystate`, or stays untouched while CI uses `tlc` only.
