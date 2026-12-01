# Spec Delta: mutation-testing

## ADDED Requirements

### Requirement: Formal-bindings ledger consolidation and abstraction triage
Invowk SHALL clear the `[triage] binding_gaps` and `[triage] orphaned_survivors` backlog, classify unmodelled error-propagation survivors explicitly as `abstraction` matching correspondence notes, stabilize flaky concurrent survivors, and consolidate `tools/mutation/triage/formal-bindings.toml` to a single canonical baseline digest.

#### Scenario: Shrink-only triage lists are emptied
- **WHEN** `scripts/formal_mutation.py triage --check` runs after ledger closure
- **THEN** `[triage] binding_gaps`, `[triage] orphaned_survivors`, and `[triage] stale_survivors` SHALL all be empty and the check SHALL pass

#### Scenario: Abstraction survivors match correspondence rows
- **WHEN** a surviving mutant in `formal-bindings.toml` is classified as `abstraction`
- **THEN** its reason SHALL match the abstraction cell of a bound correspondence row naming that function, and unmodelled I/O error-wrapping paths SHALL carry explicit abstraction notes

#### Scenario: Baseline digest is consolidated and drift is cleared
- **WHEN** a full scoped/consolidated `make mutation-formal-baseline-update` completes
- **THEN** `formal-bindings.toml` SHALL carry one canonical digest matching `tools/mutation/baselines/formal-bindings-baseline.json`, and `formal/README.md` plus `tasks/next/formal-binding-gaps.md` SHALL reflect the exact reconciled counts and CI budgets
