# Tasks: Add Pinned `everystate` Opt-In Fast TLA+ Engine and Dual-Engine Parity Mode

## 1. Manifest Pinning & Lazy Binary Fetch

- [x] 1.1 Add `[tools.everystate]` (`version = "0.4.4"`) with per-platform (`linux_amd64`, `linux_arm64`, `darwin_amd64`, `darwin_arm64`, `windows_amd64`) URLs, `archive_sha256`, and `binary_sha256` to `formal/manifest.toml`, updating `scripts/formal.py` manifest validation without relaxing unknown-key rejection
- [x] 1.2 Implement lazy archive download, safe extraction, and pre-run binary SHA-256 verification in `scripts/formal.py` (`fetch --tool all|alloy|tla|everystate`), ensuring default `fetch` skips `everystate`; verify with `python3 scripts/test_formal.py`

## 2. Parameterized Engine Execution, Parity Mode, and CI Guard

- [x] 2.1 Add `--tla-engine tlc|everystate|both` (default `tlc`) to `scripts/formal.py` (`tla`, `traces`, `all`) with fail-closed `GITHUB_ACTIONS=true` guard against lone `everystate`, local `dead_actions` unchecked warning, and side-by-side `(verdict, violated, distinct_states)` parity assertion in `both` mode
- [x] 2.2 Wire `FORMAL_TLA_ENGINE ?= tlc` onto `formal`, `formal-tla`, and `formal-traces` in `Makefile` and add `make formal-tla-fast` (`FORMAL_TLA_ENGINE=everystate` for models + traces) without duplicating per-target variants; verify with `make formal-tla-fast` and `python3 scripts/formal.py --tla-engine both tla`

## 3. Unit Tests & Governance Documentation Sync

- [x] 3.1 Add unit tests in `scripts/test_formal.py` covering `[tools.everystate]` validation, lazy fetch skipping, checksum mismatch fail-closed, `GITHUB_ACTIONS=true` rejection of lone `everystate`, and `both` divergence detection; verify with `python3 scripts/test_formal.py`
- [x] 3.2 Update `formal/README.md` (including objective CI promotion criteria), `.agents/rules/version-pinning.md`, `.agents/rules/commands.md`, `.agents/skills/formal-verification/SKILL.md`, and `.agents/skills/ci-update/SKILL.md`; verify with `make check-agent-docs`

## 4. Completion Gates

- [x] 4.1 Run repository completion checklist (`.agents/rules/checklist.md`): `make formal`, `make formal-traces`, `make tidy`, `make license-check`, `make lint`, `make test-scripts`, and `make check-file-length`
