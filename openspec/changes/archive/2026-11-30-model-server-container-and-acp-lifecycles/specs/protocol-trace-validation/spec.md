# Spec Delta: protocol-trace-validation

## MODIFIED Requirements

### Requirement: Trace-validated models
Invowk SHALL trace-validate these TLA+ models against real code: `Serverbase`, `AtomicWrite`, `Watch`, `HostCallbackToken`, `LockIntegrity`, `ConcurrentModuleEdits`, `TUIServerLifecycle`, `PersistentContainer`, and `ACPClientLifecycle`. A model added later SHALL declare whether it is trace-validated or bound by characterisation tests.

#### Scenario: Suites run under make formal-traces
- **WHEN** `make formal-traces` runs
- **THEN** it SHALL record and check all nine trace-validated suites
- **THEN** it SHALL fail when any suite has no accepted traces, has no targeted mutations, accepts a mutation, rejects a recorded trace, or records fields that differ from its `Proj`

#### Scenario: Ordinary test runs
- **WHEN** `make test` runs without `INVOWK_FORMAL_TRACE_DIR`
- **THEN** all trace harnesses SHALL skip, while regression and characterisation tests SHALL run

## ADDED Requirements

### Requirement: Concurrent module edits trace suite and agentcmd binding
`ConcurrentModuleEdits` SHALL have a `formal/tla/ConcurrentModuleEditsTrace.tla` spec and `TestConcurrentModuleEdits_TraceHarness` checking real `EditLocks`, `Resolver`, `vendorDependenciesWithResolver`, and `internal/agentcmd` module-writing paths.

#### Scenario: Concurrent module edits trace suite rejects stale reads and lock-order violations
- **WHEN** `make formal-traces` runs `ConcurrentModuleEdits`
- **THEN** real concurrent `add`/`sync`/`update`/`vendor` and `agentcmd` write traces SHALL be accepted while targeted un-locked or wrong-order lock mutations SHALL be rejected

### Requirement: Lifecycle trace suites for TUI server, persistent container, and ACP client
`TUIServerLifecycle`, `PersistentContainer`, and `ACPClientLifecycle` SHALL each ship with a `*Trace.tla` spec instantiating `TraceBase`, a flat `Proj`, a `Test*_TraceHarness` using fake transport/engine/process seams, and targeted invalid mutations.

#### Scenario: New lifecycle trace suites enforce projection and mutation checks
- **WHEN** `make formal-traces` and `make formal-reach` run with the new lifecycle suites enabled
- **THEN** every `Test*_TraceHarness` SHALL emit distinct accepted and rejected traces whose flat fields match `Proj`, and all workflow budgets SHALL remain calibrated within CI limits
