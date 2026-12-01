# Tasks

## 1. Upgrade `golangci-lint` to `v2.15.0`

- [x] 1.1 Bump `github.com/golangci/golangci-lint/v2` tool pin from `v2.13.1` to `v2.15.0` via `go get -tool github.com/golangci/golangci-lint/v2/cmd/golangci-lint@v2.15.0` and verify `go version -m "$(go tool -n golangci-lint)"` reports `v2.15.0`.
- [x] 1.2 Update `GOLANGCI_LINT_VERSION="v2.15.0"` in `scripts/golangci-lint.sh`, update the 6 version assertions in `scripts/test_golangci_lint.sh`, and update `.agents/rules/version-pinning.md`; confirm `bash scripts/test_golangci_lint.sh` passes.
- [x] 1.3 Refresh `.golangci.toml` formatter rationale comment (keeping `gofumpt` v0.12.0 as sole formatter), run `scripts/golangci-lint.sh config-verify` and `scripts/golangci-lint.sh fmt`, and fix any real findings reported by `make lint` and `scripts/golangci-lint.sh run-darwin`.
- [x] 1.4 Narrowest check: `make lint && bash scripts/test_golangci_lint.sh` passes with zero errors or formatting diffs.

## 2. Upgrade `go-mutesting` to `v2.10.46` (Preserving Contracts)

- [x] 2.1 Capture pre-upgrade baseline metrics by running `make mutation-dry-run` and `make mutation-formal-dry-run` (recording candidate counts without modifying `tools/mutation/baselines/*.json`).
- [x] 2.2 Bump `github.com/jonbaldie/go-mutesting/v2` tool pin from `v2.8.3` to `v2.10.46` via `go get -tool github.com/jonbaldie/go-mutesting/v2/cmd/go-mutesting@v2.10.46`, update `GO_MUTESTING_VERSION="v2.10.46"` in `scripts/mutation.sh` and `.agents/rules/version-pinning.md`, and verify `go version -m "$(go tool -n go-mutesting)"` and `go tool go-mutesting --version`.
- [x] 2.3 Add explicit `json_output: true` configuration passed via `--config` for non-dry-run profiles in `scripts/mutation.sh` so `report.json` continues to be emitted under `v2.10.5+`, and add wrapper tests in `scripts/test_mutation.sh` verifying `--config` and `report.json` collection.
- [x] 2.4 Update `mutant_id` in `scripts/formal_mutation.py` to support optional `occurrence` (`MutantIDAt`), update the `v2.8.3` version comment in `scripts/formal_mutation.py` and `scripts/test_formal_mutation.py`, and add unit tests in `scripts/test_formal_mutation.py` for `occurrence=0` and `occurrence>0`.
- [x] 2.5 Run `make mutation-dry-run`, `make mutation-formal-dry-run`, `python3 scripts/formal_mutation.py triage --check`, and `bash scripts/test_mutation.sh` to verify `report.json` + `MutantIDAt` parity and record any newly recovered Go `1.27` mutants without blindly regenerating baselines.
- [x] 2.6 Narrowest check: `bash scripts/test_mutation.sh && python3 scripts/test_formal_mutation.py && python3 scripts/formal_mutation.py triage --check` passes cleanly.

## 3. Upgrade Opt-in `everystate` Pin to `0.4.6`

- [x] 3.1 Fetch `mattzcarey/everystate` `v0.4.6` release archives for all 5 platforms (`linux_amd64`, `linux_arm64`, `darwin_amd64`, `darwin_arm64`, `windows_amd64`), verify each tarball contains a single regular `everystate` / `everystate.exe` binary, and compute both `archive_sha256` and `binary_sha256`.
- [x] 3.2 Update `[tools.everystate]` in `formal/manifest.toml`, `formal/README.md`, `.agents/rules/version-pinning.md`, and `scripts/test_formal.py` (`EverystateTests` version strings where applicable) to `0.4.6`.
- [x] 3.3 Run `python3 scripts/formal.py fetch --tool everystate`, `python3 scripts/test_formal.py`, and `make formal-tla FORMAL_TLA_ENGINE=both` (when Java is available) to verify checksum verification, extraction, and TLC parity without `-store sqlite:`.
- [x] 3.4 Narrowest check: `python3 scripts/test_formal.py && python3 scripts/formal.py fetch --tool everystate` passes.

## 4. Final Verification & Completion Gates

- [x] 4.1 Review changed scripts/docs for reuse and clarity, run `make tidy`, and verify `git ls-files` has no tracked root-level mutation reports.
- [x] 4.2 Run all mandatory completion gates from `.agents/rules/checklist.md`: `make lint`, `make test`, `make check-baseline`, `make check-file-length`, `make sonar-local`, `make test-scripts`, `make check-agent-docs`, and `python3 scripts/formal.py correspondence`.
