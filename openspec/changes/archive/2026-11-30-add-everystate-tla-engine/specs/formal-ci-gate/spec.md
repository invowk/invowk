# Spec Delta: formal-ci-gate

## ADDED Requirements

### Requirement: Authoritative TLC engine in required formal CI
The required `Models, golden vectors, and correspondence` CI check SHALL continue executing TLC (`tla2tools.jar`) as the authoritative TLA+ model checker and trace validator until a future approved change verifies all `everystate` promotion criteria.

#### Scenario: Required PR check uses TLC
- **WHEN** `.github/workflows/formal-verification.yml` runs `Check models` and `Trace validation` on pull requests or weekly schedules
- **THEN** both steps SHALL use `FORMAL_TLA_ENGINE=tlc` with `-coverage 1` and `-workers 1` enforced
