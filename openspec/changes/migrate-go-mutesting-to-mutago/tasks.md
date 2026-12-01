# Tasks

## 1. Swap Tool Dependency and Capture Parity Baseline

- [ ] 1.1 Record `make mutation-dry-run` and `make mutation-formal-dry-run` candidate counts under `go-mutesting v2.10.46` as the parity reference.
- [ ] 1.2 Add `tool github.com/quality-gates/mutago/v2/cmd/mutago` at `v2.10.45` (`go get -tool github.com/quality-gates/mutago/v2/cmd/mutago@v2.10.45`), remove `go-mutesting` (`go get -tool github.com/jonbaldie/go-mutesting/v2/cmd/go-mutesting@none`), run `make tidy`, and verify `go version -m "$(go tool -n mutago)"` and `go tool mutago --version`.
- [ ] 1.3 Narrowest check: `go tool mutago --version` succeeds and `go mod tidy -diff` is clean.

## 2. Migrate Wrapper Scripts, Formal Mutation Tooling, and Tests

- [ ] 2.1 Update `scripts/mutation.sh` (`MUTATION_TOOL="mutago"`, `MUTATION_MODULE="github.com/quality-gates/mutago/v2"`, version `"v2.10.45"`, binary verification, `mutago-{summary,agentic,gitlab}.json`, `mutago-report.html`, `mutago.log`, preserving `json_output: true` config for `report.json`).
- [ ] 2.2 Update `scripts/formal_mutation.py` and `scripts/mutation-formal-exec.sh` to consume `mutago-summary.json`, `mutago-agentic.json`, and `mutago.log` while keeping `report.json`, `MutantIDAt`, and `tools/mutation/baselines/*.json` untouched.
- [ ] 2.3 Update `scripts/test_mutation.sh` and `scripts/test_formal_mutation.py` fixtures/assertions for `mutago` binary, module path, and `mutago-*` report filenames, plus a regression check for `json_output: true` (`report.json`).
- [ ] 2.4 Narrowest check: `bash scripts/test_mutation.sh && python3 scripts/test_formal_mutation.py && python3 scripts/formal_mutation.py triage --check` passes.

## 3. Synchronize Dependabot Gate, Rules, Runbooks, and Skills

- [ ] 3.1 Swap `github.com/jonbaldie/go-mutesting/v2` -> `github.com/quality-gates/mutago/v2` in `.github/dependabot.yml` and `scripts/dependabot-gate.py` (`DENY_GOMOD`), and verify `python3 scripts/test_dependabot_gate.py` passes.
- [ ] 3.2 Update live documentation and rules (`.agents/rules/version-pinning.md`, `.agents/rules/commands.md`, `.agents/rules/ci-workflows.md`, `.agents/runbooks/mutation-testing.md`, `.agents/skills/ci-update/SKILL.md`, `.agents/skills/dep-audit/SKILL.md`), keeping historical files (`tools/mutation/triage/current-full-scan.md`, `.agents/memorials/tooling-and-ci-history.md`) untouched.
- [ ] 3.3 Narrowest check: `python3 scripts/test_dependabot_gate.py && make check-agent-docs` passes.

## 4. Verify 1:1 Parity and Completion Gates

- [ ] 4.1 Run `make mutation-dry-run` and `make mutation-formal-dry-run` with `mutago v2.10.45` and confirm exact candidate-count parity against step 1.1 with zero baseline modifications.
- [ ] 4.2 Run all mandatory completion gates from `.agents/rules/checklist.md`: `make lint`, `make test`, `make check-baseline`, `make check-file-length`, `make sonar-local`, `make test-scripts`, `make check-agent-docs`, and `make vulncheck`.
