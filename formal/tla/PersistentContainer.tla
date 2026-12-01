\* SPDX-License-Identifier: MPL-2.0
------------------------- MODULE PersistentContainer -------------------------
(*
  Concurrent lifecycle of persistent container targeting in Invowk
  (internal/runtime/container_persistent.go, internal/containerplan/persistent.go).

  Two concurrent Invowk invocations target the same container name across:
    1. Pre-lock image-preparation skip check (`shouldSkipPersistentImagePreparation`)
    2. Optional image preparation (`ensureProvisionedImage` -> `imagePrepared`)
    3. `withPersistentContainerLock` (`CoordinateLifecycle` lock)
    4. Locked `InspectContainer` -> `Create` -> `ErrContainerNameConflict`
       re-inspect -> `reusePersistentContainer` -> `Start`
    5. Out-of-band external container appearance / disappearance

  Base constants mirror the real code (`Mutant = "none"`).
*)
\* Correspondence (checked by `scripts/formal.py correspondence`):
\*
\* | model element | Go symbol | file | binding | abstraction |
\* |---|---|---|---|---|
\* | ResolvePlan | ResolvePersistentTarget | internal/containerplan/persistent.go | TestResolvePersistentTarget, TestPersistentContainer_PlanBinding | command namespace, invowkfile path, nil request guards, and config fields abstracted to nameSource and createIfMissing; derived vs config names share the non-CLI reuse rules |
\* | DeriveName | DerivePersistentName | internal/containerplan/persistent.go | TestDerivePersistentName, TestPersistentContainer_PlanBinding | SHA-256 slug truncation, length clamping, empty-slug fallback, and container-name validation fallback abstracted; deterministic non-empty name assumed |
\* | PrepInspect | ContainerRuntime.shouldSkipPersistentImagePreparation | internal/runtime/container_persistent.go | TestPersistentContainer_LifecycleBinding, TestContainerRuntimeExecuteCreatesManagedPersistentContainerWhenMissing, TestContainerRuntimeExecuteSkipsProvisionedImageIdentityForExistingExternalCLIContainer, TestContainerRuntimeExecuteSkipsForceRebuildForExistingPersistentTarget, TestContainerRuntimeExecuteDoesNotCreateMissingCLIContainerByDefault, TestContainerRuntimeExecuteRejectsMissingTargetBeforeImagePreparation | context forwarding, engine InspectContainer error propagation, and non-managed CLI label expression abstracted; non-NotFound errors are outside the model |
\* | EnsureContainer | ContainerRuntime.ensurePersistentContainer | internal/runtime/container_persistent.go | TestPersistentContainer_LifecycleBinding, TestContainerRuntimeExecuteConcurrentMissingPersistentContainerCreatesOnce, TestContainerRuntimeExecuteReinspectsAfterNameConflict, TestContainerRuntimeExecuteCreatesManagedPersistentContainerWhenMissing, TestContainerRuntimeExecuteLabelsFallbackImageForManagedPersistentContainer | CreateOptions volume/port/env cloning, request validation guard, context forwarding, return container ID, and create/inspect/start error wrapping are outside the model |
\* | ReuseContainer | ContainerRuntime.reusePersistentContainer | internal/runtime/container_persistent.go | TestPersistentContainer_LifecycleBinding, TestContainerRuntimeExecuteUsesCLIContainerNameAsExistingTarget, TestContainerRuntimeExecuteRejectsUnmanagedConfigTarget, TestContainerRuntimeExecuteRejectsManagedPersistentDrift, TestContainerRuntimeExecuteRejectsStoppedExternalCLIContainer, TestContainerRuntimeExecuteRestartsStoppedManagedPersistentContainer | nil ContainerInfo / empty ContainerID guard, context forwarding, return container ID, and Start error wrapping are outside the model |
\* | AcquireLock | ContainerRuntime.withPersistentContainerLock | internal/runtime/container_persistent.go | TestPersistentContainer_LifecycleBinding, TestContainerRuntimeExecuteConcurrentMissingPersistentContainerCreatesOnce | LifecycleCoordinator mutex abstracted to single-owner lock variable; nil coordinator direct-call fallback is outside the model |
\* | IsManaged | isManagedPersistentContainer | internal/runtime/container_persistent.go | TestPersistentContainer_LifecycleBinding, TestContainerRuntimeExecuteRejectsUnmanagedConfigTarget | dev.invowk.managed and dev.invowk.persistent string labels abstracted to cKind; partial label conjunction outside the model |
\* | CheckSpecHash | ensureManagedPersistentSpecMatches | internal/runtime/container_persistent.go | TestPersistentContainer_SpecHashBinding | SHA-256 hex digest label abstracted to {"h1", "h2"} |
\* | SpecHash | persistentContainerSpecHash | internal/runtime/container_persistent.go | TestPersistentContainer_SpecHashBinding | image/volumes/selinux/ports/extraHosts hashing abstracted to wantHash |
\* | ExecContainer | ContainerRuntime.Execute | internal/runtime/container_exec.go | TestPersistentContainer_TraceHarness | trace harness drives ContainerRuntime against an in-process fake container.Engine seam |
EXTENDS Naturals, FiniteSets

CONSTANTS Procs, Mutant

ASSUME Cardinality(Procs) = 2
Mutants == {"none", "skip_lock", "skip_spec_hash", "overwrite_external",
            "create_without_flag", "start_external", "skip_conflict_reinspect"}
ASSUME Mutant \in Mutants

NameSources == {"cli", "config"}
ContainerStates == {"absent", "stopped", "running"}
ContainerKinds == {"none", "managed", "external"}
SpecHashes == {"none", "h1", "h2"}
WantHashes == {"h1", "h2"}
PCs == {"prep_inspect", "prep_image", "lock_acq", "lock_inspect",
        "lock_create", "lock_conflict_inspect", "lock_start", "lock_rel",
        "exec", "done"}
Outcomes == {"running", "ok", "err_missing", "err_disappeared",
             "err_unmanaged", "err_stopped_ext", "err_drift", "err_conflict"}

VARIABLES
    cState, cKind, cHash,       \* engine container state
    lock,                       \* holder of withPersistentContainerLock, or "none"
    extOps,                     \* bounded out-of-band external container events (0..1)
    nameSource, createIfMissing, wantHash, \* per-process resolved plan
    pc, outcome, imagePrepared, \* per-process execution state
    inspState, inspKind, inspHash, \* last inspected snapshot per process
    pendingStartIDKind,         \* kind of container created/selected before Start
    externalMutated,            \* history: Invowk modified/started/overwrote an external container
    reusedWrongSpec,            \* history: Invowk reused a managed container with mismatched spec hash
    createdWithoutFlag,         \* history: Invowk created without createIfMissing
    createdWithoutImagePrep,    \* history: Invowk created without imagePrepared
    missedConflictReuse,        \* history: Invowk failed ErrContainerNameConflict when compatible managed existed
    raceMutexViolated           \* history: two processes entered locked lifecycle simultaneously

containerVars == <<cState, cKind, cHash>>
planVars == <<nameSource, createIfMissing, wantHash>>
procVars == <<pc, outcome, imagePrepared, inspState, inspKind, inspHash, pendingStartIDKind>>
histVars == <<externalMutated, reusedWrongSpec, createdWithoutFlag,
              createdWithoutImagePrep, missedConflictReuse, raceMutexViolated>>
vars == <<containerVars, planVars, procVars, histVars, lock, extOps>>

LockRegion == {"lock_inspect", "lock_create", "lock_conflict_inspect", "lock_start", "lock_rel"}

ResolvePlan(src, create) == [src |-> src, create |-> create]
DeriveName(src) == src = "config"
IsManaged(k) == k = "managed"
SpecHash(w) == w
CheckSpecHash(h, w) == h = SpecHash(w)

\* Initial container configurations kept bounded to keep TLC state space tight.
InitContainers ==
    { [state |-> "absent",  kind |-> "none",     hash |-> "none"],
      [state |-> "stopped", kind |-> "managed",  hash |-> "h1"],
      [state |-> "running", kind |-> "managed",  hash |-> "h1"],
      [state |-> "stopped", kind |-> "external", hash |-> "none"],
      [state |-> "running", kind |-> "external", hash |-> "none"] }

Init ==
    /\ \E c \in InitContainers :
         /\ cState = c.state /\ cKind = c.kind /\ cHash = c.hash
    /\ lock = "none"
    /\ extOps = 0
    /\ nameSource \in [Procs -> NameSources]
    /\ createIfMissing \in [Procs -> BOOLEAN]
    /\ wantHash \in [Procs -> WantHashes]
    /\ pc = [p \in Procs |-> "prep_inspect"]
    /\ outcome = [p \in Procs |-> "running"]
    /\ imagePrepared = [p \in Procs |-> FALSE]
    /\ inspState = [p \in Procs |-> "absent"]
    /\ inspKind = [p \in Procs |-> "none"]
    /\ inspHash = [p \in Procs |-> "none"]
    /\ pendingStartIDKind = [p \in Procs |-> "none"]
    /\ externalMutated = FALSE
    /\ reusedWrongSpec = FALSE
    /\ createdWithoutFlag = FALSE
    /\ createdWithoutImagePrep = FALSE
    /\ missedConflictReuse = FALSE
    /\ raceMutexViolated = FALSE

Running(p) == outcome[p] = "running" /\ pc[p] /= "done"

Fail(p, err, releaseLock) ==
    /\ outcome' = [outcome EXCEPT ![p] = err]
    /\ pc' = [pc EXCEPT ![p] = "done"]
    /\ lock' = IF releaseLock /\ lock = p THEN "none" ELSE lock

\* Step 1: shouldSkipPersistentImagePreparation (pre-lock InspectContainer).
PrepInspect(p) ==
    /\ Running(p) /\ pc[p] = "prep_inspect"
    /\ LET plan == ResolvePlan(nameSource[p], createIfMissing[p]) IN
       /\ DeriveName(plan.src) \in BOOLEAN
       /\ IF cState = "absent" /\ ~plan.create
          THEN /\ Fail(p, "err_missing", FALSE)
               /\ UNCHANGED <<containerVars, planVars, imagePrepared, inspState, inspKind, inspHash, pendingStartIDKind, histVars, extOps>>
          ELSE /\ pc' = [pc EXCEPT ![p] = IF cState = "absent" THEN "prep_image" ELSE "lock_acq"]
               /\ UNCHANGED <<containerVars, planVars, outcome, imagePrepared, inspState, inspKind, inspHash, pendingStartIDKind, histVars, lock, extOps>>

\* Step 2: ensureProvisionedImage (when container was absent and createIfMissing is true).
PrepImage(p) ==
    /\ Running(p) /\ pc[p] = "prep_image"
    /\ imagePrepared' = [imagePrepared EXCEPT ![p] = TRUE]
    /\ pc' = [pc EXCEPT ![p] = "lock_acq"]
    /\ UNCHANGED <<containerVars, planVars, outcome, inspState, inspKind, inspHash, pendingStartIDKind, histVars, lock, extOps>>

\* Step 3: Acquire withPersistentContainerLock.
AcquireLock(p) ==
    /\ Running(p) /\ pc[p] = "lock_acq"
    /\ IF Mutant = "skip_lock"
       THEN /\ pc' = [pc EXCEPT ![p] = "lock_inspect"]
            /\ raceMutexViolated' = (raceMutexViolated \/ \E q \in Procs \ {p} : pc[q] \in LockRegion)
            /\ UNCHANGED <<containerVars, planVars, outcome, imagePrepared, inspState, inspKind, inspHash, pendingStartIDKind,
                           externalMutated, reusedWrongSpec, createdWithoutFlag, createdWithoutImagePrep, missedConflictReuse, lock, extOps>>
       ELSE /\ lock = "none"
            /\ lock' = p
            /\ pc' = [pc EXCEPT ![p] = "lock_inspect"]
            /\ raceMutexViolated' = (raceMutexViolated \/ \E q \in Procs \ {p} : pc[q] \in LockRegion)
            /\ UNCHANGED <<containerVars, planVars, outcome, imagePrepared, inspState, inspKind, inspHash, pendingStartIDKind,
                           externalMutated, reusedWrongSpec, createdWithoutFlag, createdWithoutImagePrep, missedConflictReuse, extOps>>

\* Shared decision logic for reusePersistentContainer based on inspected snapshot.
DecideReuse(p, s, k, h) ==
    /\ CASE IsManaged(k) ->
            IF ~CheckSpecHash(h, wantHash[p]) /\ Mutant /= "skip_spec_hash"
            THEN /\ Fail(p, "err_drift", TRUE)
                 /\ UNCHANGED <<reusedWrongSpec, externalMutated, pendingStartIDKind>>
            ELSE /\ reusedWrongSpec' = (reusedWrongSpec \/ ~CheckSpecHash(h, wantHash[p]))
                 /\ pendingStartIDKind' = [pendingStartIDKind EXCEPT ![p] = "managed"]
                 /\ IF s = "stopped"
                    THEN /\ pc' = [pc EXCEPT ![p] = "lock_start"]
                         /\ UNCHANGED <<outcome, lock>>
                    ELSE /\ pc' = [pc EXCEPT ![p] = "lock_rel"]
                         /\ UNCHANGED <<outcome, lock>>
                 /\ UNCHANGED <<externalMutated>>
         [] k = "external" ->
            IF nameSource[p] /= "cli" /\ Mutant /= "overwrite_external"
            THEN /\ Fail(p, "err_unmanaged", TRUE)
                 /\ UNCHANGED <<reusedWrongSpec, externalMutated, pendingStartIDKind>>
            ELSE IF Mutant = "overwrite_external" /\ nameSource[p] /= "cli"
            THEN /\ externalMutated' = TRUE
                 /\ pendingStartIDKind' = [pendingStartIDKind EXCEPT ![p] = "external"]
                 /\ pc' = [pc EXCEPT ![p] = "lock_rel"]
                 /\ UNCHANGED <<outcome, lock, reusedWrongSpec>>
            ELSE IF s = "stopped"
            THEN IF Mutant = "start_external"
                 THEN /\ pendingStartIDKind' = [pendingStartIDKind EXCEPT ![p] = "external"]
                      /\ pc' = [pc EXCEPT ![p] = "lock_start"]
                      /\ UNCHANGED <<outcome, lock, reusedWrongSpec, externalMutated>>
                 ELSE /\ Fail(p, "err_stopped_ext", TRUE)
                      /\ UNCHANGED <<reusedWrongSpec, externalMutated, pendingStartIDKind>>
            ELSE /\ pendingStartIDKind' = [pendingStartIDKind EXCEPT ![p] = "external"]
                 /\ pc' = [pc EXCEPT ![p] = "lock_rel"]
                 /\ UNCHANGED <<outcome, lock, reusedWrongSpec, externalMutated>>
         [] OTHER ->
            /\ Fail(p, "err_missing", TRUE)
            /\ UNCHANGED <<reusedWrongSpec, externalMutated, pendingStartIDKind>>
    /\ UNCHANGED <<containerVars, createdWithoutFlag, createdWithoutImagePrep, missedConflictReuse, raceMutexViolated>>

\* Step 4: Locked InspectContainer inside ensurePersistentContainer.
EnsureContainer(p) ==
    /\ Running(p) /\ pc[p] = "lock_inspect"
    /\ inspState' = [inspState EXCEPT ![p] = cState]
    /\ inspKind' = [inspKind EXCEPT ![p] = cKind]
    /\ inspHash' = [inspHash EXCEPT ![p] = cHash]
    /\ IF cState /= "absent"
       THEN /\ DecideReuse(p, cState, cKind, cHash)
            /\ UNCHANGED <<planVars, imagePrepared, extOps>>
       ELSE IF ~createIfMissing[p] /\ Mutant /= "create_without_flag"
       THEN /\ Fail(p, "err_missing", TRUE)
            /\ UNCHANGED <<containerVars, planVars, imagePrepared, pendingStartIDKind, histVars, extOps>>
       ELSE IF ~imagePrepared[p] /\ Mutant /= "create_without_flag"
       THEN /\ Fail(p, "err_disappeared", TRUE)
            /\ UNCHANGED <<containerVars, planVars, imagePrepared, pendingStartIDKind, histVars, extOps>>
       ELSE /\ pc' = [pc EXCEPT ![p] = "lock_create"]
            /\ UNCHANGED <<containerVars, planVars, outcome, imagePrepared, pendingStartIDKind, histVars, lock, extOps>>

\* Step 5: Create container (or handle ErrContainerNameConflict if cState /= "absent").
CreateContainer(p) ==
    /\ Running(p) /\ pc[p] = "lock_create"
    /\ IF cState = "absent"
       THEN /\ cState' = "stopped"
            /\ cKind' = "managed"
            /\ cHash' = wantHash[p]
            /\ pendingStartIDKind' = [pendingStartIDKind EXCEPT ![p] = "managed"]
            /\ createdWithoutFlag' = (createdWithoutFlag \/ ~createIfMissing[p])
            /\ createdWithoutImagePrep' = (createdWithoutImagePrep \/ ~imagePrepared[p])
            /\ pc' = [pc EXCEPT ![p] = "lock_start"]
            /\ UNCHANGED <<planVars, outcome, imagePrepared, inspState, inspKind, inspHash,
                           externalMutated, reusedWrongSpec, missedConflictReuse, raceMutexViolated, lock, extOps>>
       ELSE \* ErrContainerNameConflict!
            IF Mutant = "skip_conflict_reinspect"
            THEN /\ missedConflictReuse' = (missedConflictReuse \/ (IsManaged(cKind) /\ CheckSpecHash(cHash, wantHash[p])))
                 /\ Fail(p, "err_conflict", TRUE)
                 /\ UNCHANGED <<containerVars, planVars, imagePrepared, inspState, inspKind, inspHash,
                                pendingStartIDKind, externalMutated, reusedWrongSpec, createdWithoutFlag,
                                createdWithoutImagePrep, raceMutexViolated, extOps>>
            ELSE /\ pc' = [pc EXCEPT ![p] = "lock_conflict_inspect"]
                 /\ UNCHANGED <<containerVars, planVars, outcome, imagePrepared, inspState, inspKind, inspHash,
                                pendingStartIDKind, histVars, lock, extOps>>

\* Step 6: Conflict re-inspect -> reusePersistentContainer.
ReuseContainer(p) ==
    /\ Running(p) /\ pc[p] = "lock_conflict_inspect"
    /\ inspState' = [inspState EXCEPT ![p] = cState]
    /\ inspKind' = [inspKind EXCEPT ![p] = cKind]
    /\ inspHash' = [inspHash EXCEPT ![p] = cHash]
    /\ IF cState /= "absent"
       THEN /\ DecideReuse(p, cState, cKind, cHash)
            /\ UNCHANGED <<planVars, imagePrepared, extOps>>
       ELSE /\ Fail(p, "err_conflict", TRUE)
            /\ UNCHANGED <<containerVars, planVars, imagePrepared, pendingStartIDKind, histVars, extOps>>

\* Step 7: Start container (only allowed for managed containers).
StartContainer(p) ==
    /\ Running(p) /\ pc[p] = "lock_start"
    /\ IF cState = "absent"
       THEN /\ Fail(p, "err_disappeared", TRUE)
            /\ UNCHANGED <<containerVars, planVars, imagePrepared, inspState, inspKind, inspHash, pendingStartIDKind, histVars, extOps>>
       ELSE /\ cState' = "running"
            /\ externalMutated' = (externalMutated \/ cKind = "external" \/ pendingStartIDKind[p] = "external")
            /\ pc' = [pc EXCEPT ![p] = "lock_rel"]
            /\ UNCHANGED <<cKind, cHash, planVars, outcome, imagePrepared, inspState, inspKind, inspHash,
                           pendingStartIDKind, reusedWrongSpec, createdWithoutFlag, createdWithoutImagePrep,
                           missedConflictReuse, raceMutexViolated, lock, extOps>>

\* Step 8: Release lock after ensurePersistentContainer returns ContainerID.
ReleaseLock(p) ==
    /\ Running(p) /\ pc[p] = "lock_rel"
    /\ lock' = IF lock = p THEN "none" ELSE lock
    /\ pc' = [pc EXCEPT ![p] = "exec"]
    /\ UNCHANGED <<containerVars, planVars, outcome, imagePrepared, inspState, inspKind, inspHash, pendingStartIDKind, histVars, extOps>>

\* Step 9: Execute command in container (outside lock).
ExecContainer(p) ==
    /\ Running(p) /\ pc[p] = "exec"
    /\ IF cState = "running"
       THEN /\ outcome' = [outcome EXCEPT ![p] = "ok"]
            /\ pc' = [pc EXCEPT ![p] = "done"]
            /\ UNCHANGED <<containerVars, planVars, imagePrepared, inspState, inspKind, inspHash, pendingStartIDKind, histVars, lock, extOps>>
       ELSE /\ Fail(p, "err_disappeared", FALSE)
            /\ UNCHANGED <<containerVars, planVars, imagePrepared, inspState, inspKind, inspHash, pendingStartIDKind, histVars, extOps>>

\* External environment actions (bounded by extOps < 1 while ~Quiescent to keep state space finite).
Quiescent == \A p \in Procs : pc[p] = "done"

\* Out-of-band container appears (external or concurrent managed) before lock or between inspect and create.
ExternalAppear ==
    /\ ~Quiescent
    /\ extOps < 1
    /\ cState = "absent"
    /\ \E s \in {"stopped", "running"}, k \in {"managed", "external"} :
         /\ cState' = s
         /\ cKind' = k
         /\ cHash' = IF k = "managed" THEN "h1" ELSE "none"
    /\ extOps' = extOps + 1
    /\ UNCHANGED <<planVars, procVars, histVars, lock>>

\* External container disappearance (e.g. operator removes container mid-flight).
ExternalDisappear ==
    /\ ~Quiescent
    /\ extOps < 1
    /\ cState /= "absent"
    /\ cState' = "absent"
    /\ cKind' = "none"
    /\ cHash' = "none"
    /\ extOps' = extOps + 1
    /\ UNCHANGED <<planVars, procVars, histVars, lock>>

Terminated == Quiescent /\ UNCHANGED vars

Next ==
    \/ \E p \in Procs :
         \/ PrepInspect(p) \/ PrepImage(p) \/ AcquireLock(p)
         \/ EnsureContainer(p) \/ CreateContainer(p) \/ ReuseContainer(p)
         \/ StartContainer(p) \/ ReleaseLock(p) \/ ExecContainer(p)
    \/ ExternalAppear
    \/ ExternalDisappear
    \/ Terminated

Spec == Init /\ [][Next]_vars

(* --- Safety properties --- *)
TypeOK ==
    /\ cState \in ContainerStates /\ cKind \in ContainerKinds /\ cHash \in SpecHashes
    /\ lock \in Procs \cup {"none"}
    /\ extOps \in 0..1
    /\ nameSource \in [Procs -> NameSources]
    /\ createIfMissing \in [Procs -> BOOLEAN]
    /\ wantHash \in [Procs -> WantHashes]
    /\ pc \in [Procs -> PCs] /\ outcome \in [Procs -> Outcomes]
    /\ imagePrepared \in [Procs -> BOOLEAN]

ExternalNeverMutated == ~externalMutated
ManagedSpecMatchesOrFails == ~reusedWrongSpec
NoCreateWithoutFlagOrImage == ~createdWithoutFlag /\ ~createdWithoutImagePrep
MutualExclusionInLifecycle == ~raceMutexViolated
ConflictReinspects == ~missedConflictReuse

(* --- Witnesses: each must be violated --- *)
WitnessNoConflictReuse == ~\E p \in Procs : pc[p] = "lock_conflict_inspect"
WitnessNoExternalCLI == ~\E p \in Procs : nameSource[p] = "cli" /\ outcome[p] = "ok" /\ pendingStartIDKind[p] = "external"
WitnessNoExternalRejected == ~\E p \in Procs : outcome[p] \in {"err_unmanaged", "err_stopped_ext"}
WitnessNoDisappeared == ~\E p \in Procs : outcome[p] = "err_disappeared"
=============================================================================
