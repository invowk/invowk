# Spec Delta

## MODIFIED Requirements

### Requirement: Mutation tool upgrades preserve report contracts
Invowk SHALL preserve machine-readable mutation reports (`report.json`, summary, agentic, GitLab, HTML, and wrapper reports) and stable mutant identifiers across routine mutation-testing tool upgrades, including passing explicit `json_output: true` configuration when upgrading to `go-mutesting` `v2.10.5+` and supporting `MutantIDAt` occurrence indexing from `v2.10.46`.

#### Scenario: Report files remain available
- **WHEN** mutation wrapper tests or mutation profiles run after upgrading `go-mutesting` to `v2.10.46`
- **THEN** the wrapper MUST configure `json_output: true` so `report.json` continues to be written alongside expected summary, agentic, GitLab, HTML, log, target-resolution, excluded-package, and not-covered-package report paths

#### Scenario: Automation avoids terminal-label scraping
- **WHEN** mutation terminal labels change across tool versions
- **THEN** automation MUST continue using machine-readable report fields or stable mutant IDs instead of parsing human terminal labels
- **THEN** human-facing documentation MUST identify the current terminal labels and preserve historical label notes as version-scoped evidence

### Requirement: Formal-bindings baseline and triage ledger
Accepted formal-bindings survivors SHALL be stored in a baseline separate from the root baseline. Each SHALL be classified in a checked triage ledger as `equivalent`, `abstraction`, `binding-gap`, `model-gap`, or `defect`, identified by model and element, and anchored to the code it mutates by the `removed` and `added` lines of its diff (plus, for a mutant that only inserts lines, the `context` line it inserts after). The triage check SHALL run in `make test-scripts` and in `mutation-formal-baseline-update`.

#### Scenario: Ledger matches baseline
- **WHEN** the triage check runs
- **THEN** it SHALL fail unless the set of mutant IDs in `tools/mutation/baselines/formal-bindings-baseline.json` equals the set of survivor IDs in `tools/mutation/triage/formal-bindings.toml`

#### Scenario: Gaps and defects carry a follow-up
- **WHEN** a ledger entry is classified `binding-gap` or `model-gap`
- **THEN** the check SHALL fail unless the entry names a follow-up change or task
- **WHEN** a ledger entry is classified `defect`
- **THEN** the check SHALL fail unless its follow-up names a finding id declared by a `finding` command in `formal/manifest.toml`

#### Scenario: Abstractions are declared in the named row
- **WHEN** a ledger entry is classified `abstraction`
- **THEN** the check SHALL fail unless, after whitespace is collapsed, its reason is a substring of the abstraction cell of the correspondence row identified by the entry's `model` and `element`

#### Scenario: Baseline update enforces the ledger
- **WHEN** maintainers run `mutation-formal-baseline-update`
- **THEN** the wrapper SHALL run the triage check after writing the baseline, and SHALL exit non-zero while any baseline ID lacks a valid ledger entry

#### Scenario: IDs are executor-independent
- **WHEN** the same mutation is produced under the formal-bindings executor and under the built-in executor
- **THEN** both SHALL report the same stable mutant ID

#### Scenario: Anchor text matches the id
- **WHEN** the triage check reads a ledger entry that records `removed` and `added`
- **THEN** it SHALL fail, naming the id and symbol, unless the stable-id hash (`MutantIDAt` with `occurrence == 0`, or `\x00<occurrence>` for repeated identical-text occurrences) of the entry's file, the baseline's mutator for that id, and those lines equals the entry's id

#### Scenario: Survivor whose mutated code is gone
- **WHEN** the entry's symbol no longer names a function in its file, or the entry's anchor lines (its `removed` lines, or its `context` line when it removes none), matched verbatim with their indentation, no longer appear in order in the current file starting at a line inside that function's body, with every later code line inside that body too (a later comment line may follow the function)
- **THEN** the triage check SHALL fail and name the entry's id, its symbol, and which of the two conditions failed

#### Scenario: Edits elsewhere in a bound file
- **WHEN** a bound file is edited so that lines move, or code outside an entry's `removed` lines changes, while every entry's anchor lines still appear in its symbol's body
- **THEN** the staleness check SHALL pass

#### Scenario: Unanchored entry
- **WHEN** a ledger entry lacks `removed` or `added`, or has an empty `removed` and no `context`
- **THEN** the triage check SHALL fail and name the id and symbol, unless the id is listed in `[triage] stale_survivors` or `[triage] orphaned_survivors`

#### Scenario: Orphaned survivors are not anchored
- **WHEN** a ledger entry's id is listed in `[triage] orphaned_survivors`
- **THEN** the triage check SHALL NOT require or check its anchor, because the plan no longer targets its function

#### Scenario: Staleness check is static
- **WHEN** the triage check runs, with or without `--base`
- **THEN** it SHALL read only the current tree's Go sources, the ledger, the baseline, and `formal/manifest.toml` to decide staleness: it SHALL NOT run a mutation, `go list`, or the Go toolchain, and SHALL NOT read git history: a depth-1 checkout SHALL give the same staleness verdict
