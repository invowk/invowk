# protocol-trace-validation Specification

## Purpose
Specifies how Invowk checks that real Go code behaves as its TLA+ protocol models describe, by recording projected state traces from test harnesses and validating them with TLC. It covers the trace-validated models (`Serverbase`, `AtomicWrite`, `Watch`, `HostCallbackToken`, `LockIntegrity`), the harness and manifest conventions, the token and lock-integrity harnesses, targeted mutations that the validation must reject, and how the fixed findings F11 and F12 are characterised. Trace validation shows only that the recorded, bounded executions conform to the model; it is not a proof that the code is correct.

## Requirements

### Requirement: Trace-validated models
Invowk SHALL trace-validate these TLA+ models against real code: `Serverbase`, `AtomicWrite`, `Watch`, `HostCallbackToken`, `LockIntegrity`, `ConcurrentModuleEdits`, `TUIServerLifecycle`, `PersistentContainer`, and `ACPClientLifecycle`. A model added later SHALL declare whether it is trace-validated or bound by characterisation tests.

#### Scenario: Suites run under make formal-traces
- **WHEN** `make formal-traces` runs
- **THEN** it SHALL record and check all nine trace-validated suites
- **THEN** it SHALL fail when any suite has no accepted traces, has no targeted mutations, accepts a mutation, rejects a recorded trace, or records fields that differ from its `Proj`

#### Scenario: Ordinary test runs
- **WHEN** `make test` runs without `INVOWK_FORMAL_TRACE_DIR`
- **THEN** all trace harnesses SHALL skip, while regression and characterisation tests SHALL run

### Requirement: Trace manifest entry and harness conventions
Each trace-validated model SHALL have a `[[trace]]` entry in `formal/manifest.toml` that names the model and its harness package, and its harness SHALL follow the naming, recording and skip conventions below.

#### Scenario: Harness conventions
- **WHEN** a trace-validated model's harness is defined
- **THEN** it SHALL be named `Test<Model>_TraceHarness`
- **THEN** it SHALL record through `tlatrace.Recorder` and write through `tlatrace.WriteSuite`
- **THEN** it SHALL skip unless `INVOWK_FORMAL_TRACE_DIR` is set

### Requirement: Trace spec structure
Each trace-validated model's trace spec SHALL be `formal/tla/<Model>Trace.tla`, SHALL `INSTANCE TraceBase`, and SHALL define only `Proj`, its step constraint, `TraceInit`, `TraceNext`, and `TraceSpec`, as the formal-infrastructure-generation capability requires.

#### Scenario: Trace spec definitions
- **WHEN** a trace spec `formal/tla/<Model>Trace.tla` is written
- **THEN** it SHALL `INSTANCE TraceBase` and SHALL define only `Proj`, its step constraint, `TraceInit`, `TraceNext`, and `TraceSpec`

### Requirement: No skipped observable state in token and lock traces
`HostCallbackTokenTrace.tla` and `LockIntegrityTrace.tla` SHALL consume records with `TraceAdvanceOnChange(Proj, Proj')`:
- a model step that changes the projection SHALL match the next record;
- a step that leaves the projection unchanged SHALL keep the trace position.

#### Scenario: Two changes merged into one record
- **WHEN** a record differs from its predecessor in a way no single model step produces, for example:
  - two tokens expiring together;
  - a lock rewrite and a discovery result landing in one record
- **THEN** validation SHALL reject the trace

### Requirement: Flat projections observed after every operation
The `HostCallbackToken` and `LockIntegrity` harnesses SHALL observe the projection after every operation. Duplicate records are dropped by the recorder that the formal-infrastructure-generation capability defines. Each projection SHALL be flat: every observed variable is a top-level field, so the suite writer's key-set check covers every field.

#### Scenario: Observation after each operation
- **WHEN** either harness performs an operation
- **THEN** it SHALL observe the projection afterwards, and a record identical to its predecessor is dropped by the recorder
- **THEN** every observed variable SHALL be a top-level field of the projection, covered by the suite writer's key-set check

### Requirement: Host-callback token trace
`TestHostCallbackToken_TraceHarness` in `internal/sshserver` SHALL drive a started `Server` that uses a fake clock and a `ShutdownTimeout` of at most 100 ms. Each of its operations SHALL stand for the model action given in the "Token operations map to model actions" scenario.

#### Scenario: Token operations map to model actions
- **WHEN** the harness performs an operation
- **THEN** the operation SHALL stand for the model action in this table:

| Operation | Model action |
|---|---|
| `GetConnectionInfo` | `Start` |
| login with a real `golang.org/x/crypto/ssh` client over loopback | `Auth` |
| `RevokeToken` | `End` |
| closing the client | `EndSession` |
| setting the fake clock past one token's `ExpiresAt` and before every other token's | `Expire` |
| `Stop` | `Stop` |

#### Scenario: Real traces accepted
- **WHEN** the harness enumerates its bounded operation sequences
- **THEN** `HostCallbackTokenTrace.tla` SHALL accept every recorded trace
- **THEN** the harness SHALL assert directly that every login the model allows with an admissible token succeeds

### Requirement: Host-callback token projection
The projection of `TestHostCallbackToken_TraceHarness` SHALL have, for each of two executions `eN`, the fields `eN_exec`, `eN_usable`, and `eN_session`, plus a `server` field, with the meanings in the scenario below.

#### Scenario: Token projection fields
- **WHEN** the harness records a projection
- **THEN** it SHALL contain these fields:
- for each of two executions `eN`:
  - `eN_exec`: the harness's execution phase;
  - `eN_usable`: whether the server would admit the execution's token now;
  - `eN_session`: whether an authenticated connection of that execution is still open;
- `server`: the server state.

### Requirement: Host-callback token observation
`TestHostCallbackToken_TraceHarness` SHALL observe token admissibility, connection liveness and shutdown as the scenario below details.

#### Scenario: Token harness observation rules
- **WHEN** the harness observes the server
- **THEN** it SHALL:
- read token admissibility under `tokenMu`, without side effects;
- read connection liveness from the client side of the transport, and cross-check it against the server's connection map;
- require `Stop` to return `nil`, wait for every client to see its connection closed after `Stop`, and record `server = "stopped"` once `State()` is Stopped.

#### Scenario: Targeted token mutations rejected
- **WHEN** the harness emits its mutations
- **THEN** validation SHALL reject at least:
  - a connection that stays open after its execution's token is revoked (F7);
  - a login that succeeds after revocation;
  - expiry closing a connection;
  - revoking one execution closing another execution's connection;
  - a token that becomes admissible again after revocation;
  - two tokens expiring in one record;
  - a connection that stays open after `Stop` (the pre-fix behaviour of F11)

#### Scenario: Finding F11, Stop keeps authenticated connections open
- **WHEN** `make formal` checks the pre-fix configuration of finding F11, in which `Stop` keeps authenticated connections open
- **THEN** `mutantPreFixF11StopKeepsSessions` (`StopClosesSessions = FALSE`, `mutant_of = "noSessionAfterStopFixed"`, no `finding` key) SHALL produce a counterexample of `NoSessionAfterStop`
- **THEN** `formal/README.md` SHALL record F11 as fixed, naming that mutant as the one that keeps the pre-fix behaviour

#### Scenario: Fixed finding F11, Stop closes every connection
- **WHEN** a real client stays connected through `Stop`
- **THEN** `HostCallbackToken.tla` SHALL mirror the code with `StopClosesSessions = TRUE` in its base constants
- **THEN** `noSessionAfterStopFixed` SHALL pass, and `mutantListenerLeftOpen` SHALL still produce a counterexample of `NoSessionAfterStop`
- **THEN** the Go regression test `TestHostCallbackToken_StopClosesAuthenticatedConnection` SHALL show in the real code that `Stop` returns `nil` and the client's connection is closed

### Requirement: Lock-integrity trace
`TestLockIntegrity_TraceHarness` SHALL live in the external test package of `internal/app/modulesync`. It SHALL use the resolver's fake-fetcher seam, which `export_test.go` exports to tests. Each of its operations SHALL stand for the model action given in the "Lock operations map to model actions" scenario.

#### Scenario: Lock operations map to model actions
- **WHEN** the harness performs an operation
- **THEN** the operation SHALL stand for the model action in this table:

| Operation | Model action |
|---|---|
| `Resolver.Sync` | `Sync` |
| `Resolver.LoadDeclaredFromLock` followed by `moduleops.VendorModules` on its result (the update-false path of `resolveVendorDependencies`) | `Vendor` |
| `invowkmod.VerifyLockedVendoredModuleHash` on C's vendored copy, loaded with `invowkmod.Load`, against C's lock entry | `Discover` |
| `invowkmod.IsDeclaredLockedCommandSource` over C's lock, read from disk with `invowkmod.LoadLockFile`, and a sibling's vendored copy | `CallViaSibling` |
| re-pointing the fetcher at the `c2` commit and tree | `MoveTag` |
| replacing the cache or the vendored copy with the `Evil` tree | `TamperCache`, `TamperVendor` |
| removing the cache entry | `WipeCache` |

### Requirement: Lock-integrity projection
The projection of `TestLockIntegrity_TraceHarness` SHALL be flat and computed from the filesystem and from call results, field by field as the scenario below lists.

#### Scenario: Lock projection sources
- **WHEN** the harness records a projection
- **THEN** it SHALL compute:
- `lockVer`, `lockCommit`, and `lockHash` from the lock file on disk;
- `cache`, `vendored`, and `pVendored` from `invowkmod.ComputeModuleHash` of each directory;
- `loaded` and `called` from the discovery-check and admission results;
- `remoteCommit` and `syncs` from the fetcher and the harness.

### Requirement: Lock-integrity labels and constants
In `TestLockIntegrity_TraceHarness`, real hashes and commits SHALL map to the model's labels (`Good`, `Evil`, `Other`, `c1`, `c2`, `none`, `absent`). An unmapped hash SHALL fail the harness. The suite SHALL override `LegacyLock = "TRUE"`.

#### Scenario: Unmapped hash
- **WHEN** the harness observes a hash or commit that maps to none of the model's labels
- **THEN** the harness SHALL fail

#### Scenario: Real traces accepted
- **WHEN** the harness enumerates its initial states and bounded operation sequences
- **THEN** the harness SHALL respect the model's bounds: at most two syncs, one discovery, and one sibling call made only while C has no vendored copy
- **THEN** `LockIntegrityTrace.tla` SHALL accept every recorded trace

#### Scenario: Targeted lock mutations rejected
- **WHEN** the harness emits its mutations
- **THEN** validation SHALL reject at least:
  - a sync after a moved tag that rewrites the lock to `c2` and `Evil` (F5);
  - a hashless lock whose `Evil` vendored copy is loaded (F4);
  - a sibling copy of `Other` admitted under C's `Good` hash (F6);
  - a tampered vendored copy that is loaded;
  - a failed sync that rewrites the lock;
  - a v1.0 lock that vendors

#### Scenario: Model mirrors observed code paths
- **WHEN** the real code differs from `LockIntegrity.tla` on a path the model covers
- **THEN** the model SHALL be changed to mirror the code, every existing command SHALL keep its declared verdict, and the header SHALL record the difference
- **THEN** this SHALL cover a commit mismatch that keeps the cache, and a failed v2 hash check that leaves the copied content in `invowk_modules/`

### Requirement: Finding F12, hashless caller entries are rejected (fixed)
Command-scope admission requires a caller content hash and refuses v1.0 lock files and hashless lock entries. `LockIntegrity.tla` SHALL set `AdmitRequiresCallerHash` to `TRUE` in its base constants to mirror the fixed code.

#### Scenario: Model check
- **WHEN** `make formal` runs
- **THEN** `f12AdmitRequiresCallerHash` (`AdmitRequiresCallerHash = TRUE`, `LegacyLock = TRUE`) SHALL pass
- **THEN** `mutantPreFixF12HashlessSiblingAdmission` (`AdmitRequiresCallerHash = FALSE`, `LegacyLock = TRUE`) and `mutantHashlessUsesSiblingLock` SHALL each produce a counterexample of `SiblingCallTrusted`

#### Scenario: Regression test in the real code
- **WHEN** `make test` runs
- **THEN** `TestLockIntegrity_HashlessCallerEntryIsRejected` SHALL assert that `IsDeclaredLockedCommandSource` returns false for a sibling copy under a hashless caller entry
- **THEN** `formal/README.md` SHALL record F12 as fixed

### Requirement: Targeted mutation provenance
Each targeted mutation SHALL be a small edit of an accepted real trace. It SHALL carry a comment that names the property or finding it violates.

The harness SHALL:
- de-duplicate identical accepted traces, and identical mutations, before writing;
- report the number of unique traces;
- fail when a mutation equals an accepted trace.

#### Scenario: Mutation that the code actually produces
- **WHEN** a declared mutation is identical to a recorded real trace
- **THEN** the harness SHALL fail before any trace is written

### Requirement: Open findings are not mutations
A behaviour that the base constants accept because of an open finding SHALL NOT be declared as a mutation. Once a finding is fixed and the base constants no longer accept its behaviour, that behaviour MAY be declared as a targeted mutation, as a connection open after `Stop` is after the fix of F11 and a hashless-entry sibling admission is after the fix of F12.

#### Scenario: Behaviour accepted because of an open finding
- **WHEN** a behaviour is accepted by the base constants because of an open finding
- **THEN** it SHALL NOT be declared as a mutation

#### Scenario: Behaviour of a fixed finding
- **WHEN** the base constants reject a behaviour because its finding was fixed, such as a connection open after `Stop` (F11) or a hashless-entry sibling admission (F12)
- **THEN** a targeted mutation of an accepted trace MAY declare that behaviour, and validation SHALL reject it

### Requirement: Suite constant overrides
A `[[trace]]` entry SHALL allow only the keys `name`, `package`, and `constants`, where `constants` is an inline table. The runner SHALL merge constants in this order:
1. the model's base constants;
2. the suite's overrides;
3. `TraceSet` and `TraceIndex`.

The runner SHALL fail closed on an unknown `[[trace]]` key, and on an override of a constant that the model's base constants do not define.

#### Scenario: Unknown override or key
- **WHEN** a `[[trace]]` entry overrides a constant absent from `[model.constants]`, or has a key other than `name`, `package`, or `constants`
- **THEN** `scripts/formal.py traces` SHALL exit non-zero, and `scripts/test_formal.py` SHALL cover both paths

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
