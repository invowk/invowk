\* SPDX-License-Identifier: MPL-2.0
------------------------ MODULE ConcurrentModuleEdits ------------------------
(*
  Two honest invowk processes running module commands concurrently, in one
  project or in two projects that share one module cache. Every operation is
  decomposed into the reads, fetch windows, and writes the code performs, in
  the code's order. `Scenario` selects each process's program (design D1);
  TLC configurations cannot assign function values, so the programs live in
  this module and the scenario is an ordinary string constant.

  Named assumptions:
    A1  Every fspath.AtomicWriteFile call (LockFile.SaveIfChanged, which
        LockFile.Save wraps; AddRequirement; RemoveRequirementIfPresent,
        which RemoveRequirement wraps) is one atomic replace; AtomicWrite
        owns crash durability and is not re-checked here.
        LockFile.SaveIfChanged skips the write when the valid lock on
        disk already has equal content; the model tracks lock entries, not
        bytes or timestamps, so that skip is the same step as a replace with
        identical content.
    A2  A fetch (ListVersions, clone/fetch, checkout) has no shared effect,
        except that an abstract (non-source) fetch fills the cache with the
        honest content of the resolved version, idempotently. Scenarios that
        race on the shared Git checkout model it with Checkout/CopyToCache.
    A3  Every actor is an honest invowk process; attackers are LockIntegrity's.
    A4  A read that observes a truncated, partially written, or transiently
        removed file is recorded in `torn` and aborts the reader (a parse error
        or a wrong snapshot); ReadersSeeWholeFiles already fails at that read.
    A5  Content hashing is abstracted to content equality.

  The base constants mirror the code: AdvisoryLock = "project_and_source",
  AtomicRestore = TRUE, Mutant = "none". Findings:
    F8   (fixed) every module edit holds the project lock from its first
         read to its last write, so sync/update no longer overwrite a
         concurrent add or remove and an add's rollback no longer erases
         another process's add; the pre-fix code is kept as the four
         mutantPreFixF8* commands (AdvisoryLock = "none")
    F9   (fixed) a fetch holds the source lock of its Git checkout from the
         checkout to the verified cache copy, so two projects sharing the
         cache no longer record one version's commit with the other
         version's content; the pre-fix code is kept as
         mutantPreFixF9SharedWorktreeRecordsWrongContent
    F10  (fixed) the rollback restores each file by atomic replace; the
         pre-fix in-place os.WriteFile, which let a concurrent reader see a
         partial file, is kept as mutantPreFixF10NonAtomicRollback
  The vendor case (a vendor returning ok from a lock replaced before it
  returned) is fixed by the same project lock; the pre-fix code is kept as
  mutantPreFixVendorFromStaleLock.
*)
\* Correspondence (checked by `scripts/formal.py correspondence`):
\*
\* | model element | Go symbol | file | binding | abstraction |
\* |---|---|---|---|---|
\* | AddProg (add_add_same) | Resolver.AddModuleDependency | internal/app/modulesync/use_cases.go | TestConcurrentEdits_F8DuplicateAddKeepsOtherAdd | project lock (291) before the snapshots (297, 301); rollback on edit error (314); released when the method returns (295); validation, snapshot, edit failure, DeclarationEditResult construction, and error propagation are outside the model |
\* | AddProg (sync_add) | Resolver.AddModuleDependency | internal/app/modulesync/use_cases.go | TestConcurrentEdits_F8SyncKeepsConcurrentAdd | the concurrent add |
\* | AddProg (wrapper) | AddModuleDependency | internal/app/modulesync/use_cases.go | TestAddModuleDependencyRejectsDeclarationInvalidVersionBeforeCache, TestModuleEditUseCasesRequireLocker | package-level wrapper: validates, builds the resolver with the edit locks and the real GitFetcher, delegates; shares its leaf with the Resolver method, so go-mutesting's --match needs its own row; requirement/lock validation, resolver construction, and context forwarding are outside the model |
\* | RemoveProg | Resolver.RemoveModuleDependency | internal/app/modulesync/use_cases.go | TestConcurrentEdits_F8UpdateKeepsConcurrentRemove | takes the project lock, snapshots invowkmod.cue and lock, calls RemoveRequirementIfPresent, and rolls back via rollBackDeclarationEdit returning DeclarationEditResult on error; error-driven rollback on removal failure, snapshot/remove errors, DeclarationEditResult construction, and context forwarding are outside the model |
\* | RemoveProg (wrapper) | RemoveModuleDependency | internal/app/modulesync/use_cases.go | TestRemoveModuleDependencyCreatesOnlyProjectLock, TestModuleEditUseCasesRequireLocker | package-level wrapper: validates, builds the resolver with the edit locks and the real GitFetcher, delegates; shares its leaf with the Resolver method, so go-mutesting's --match needs its own row; locker/resolver construction errors are outside the model |
\* | Restore | fileSnapshot.restore | internal/app/modulesync/use_cases.go | TestConcurrentEdits_F10RestoreReplacesFile | atomic replace (fspath.AtomicWriteFile or link rename); the interleaving is model-only: a rename has no intermediate state; snapshot validation, os.Remove non-exist handling, write failure, temp/rename error wrapping, and permission preservation are outside the model |
\* | SyncProg | Resolver.SyncModule | internal/app/modulesync/use_cases.go | TestConcurrentEdits_F8SyncKeepsConcurrentAdd | project lock (669), then LoadRequirements (675) and Sync under it; empty-requirements shortcut, LoadRequirements/Sync errors, and context forwarding are outside the model |
\* | SyncProg (wrapper) | SyncModule | internal/app/modulesync/use_cases.go | TestSyncModuleWithoutRequirementsReportsNoWrite, TestModuleEditUseCasesRequireLocker | package-level wrapper: builds the resolver with the edit locks and the real GitFetcher, delegates to Resolver.SyncModule; shares its leaf with the Resolver method, so go-mutesting's --match needs its own row; lock validation and resolver construction errors are outside the model |
\* | UpdateProg | Resolver.UpdateModule | internal/app/modulesync/use_cases.go | TestConcurrentEdits_F8UpdateKeepsConcurrentAdd, TestConcurrentEdits_F8UpdateKeepsConcurrentRemove | project lock, then Update under it; snapshot/update error propagation and context forwarding are outside the model |
\* | UpdateProg (wrapper) | UpdateModule | internal/app/modulesync/use_cases.go | TestUpdateModuleWithoutLockWritesEmptyLock, TestModuleEditUseCasesRequireLocker | package-level wrapper: builds the resolver with the edit locks and the real GitFetcher, delegates to Resolver.UpdateModule; shares its leaf with the Resolver method, so go-mutesting's --match needs its own row; lock validation and resolver construction errors are outside the model |
\* | Acquire project | Resolver.LockProject | internal/app/modulesync/edit_locks.go | TestConcurrentEdits_F8SyncKeepsConcurrentAdd, TestConcurrentEdits_F8UpdateKeepsConcurrentRemove, TestConcurrentEdits_VendorFromStaleLock | the project mutex: an OS advisory lock on <cache>/locks/project-<hash of the physical directory>.lock; a busy lock waits (OnWait), up to 5 minutes; locker-nil and order-claim refusals, defer unclaim, PhysicalDir/lock-path/Lock error wrapping, and LockWait metadata are outside the model |
\* | Acquire source | Resolver.lockSource | internal/app/modulesync/edit_locks.go | TestConcurrentEdits_F9SourceLockRecordsMatchingContent | the source mutex: an OS advisory lock on <cache>/locks/source-<hash of sourceLockKey, the cleaned lower-case sourceCheckoutKey>.lock, taken after the project lock when one is held (editLocks.claim refuses a project lock under it); a busy lock waits (OnWait), up to 5 minutes; empty-key guard, order-claim refusal, defer unclaim, noop release, and LockWait metadata are outside the model |
\* | Release | editLocks.release | internal/app/modulesync/edit_locks.go | TestConcurrentEdits_F8SyncKeepsConcurrentAdd, TestConcurrentEdits_F9SourceLockRecordsMatchingContent | the adapter's unlock: flock(LOCK_UN) or UnlockFileEx, then close |
\* | ReadProg | - | - | - | read-only consumers (discovery, command runs, validate, audit) take no mutex and rely on atomic replaces |
\* | AddProg (fetch_v1_v2) | Resolver.Add | internal/app/modulesync/resolver.go | TestConcurrentEdits_F9SourceLockRecordsMatchingContent | lock read (195), resolve (201), re-read and save (208-217); requirement validation, resolution error, lock load, RequireV2 checks, and error wrapping are outside the model |
\* | WriteLock remove | Resolver.Remove | internal/app/modulesync/resolver.go | TestConcurrentEdits_F8UpdateKeepsConcurrentRemove | read (179) and save (206) with no fetch between; lockWritten reporting flag is outside the model |
\* | WriteLock rebuild | Resolver.Sync | internal/app/modulesync/resolver.go | TestConcurrentEdits_F8SyncKeepsConcurrentAdd | a new lock built only from the pre-fetch requires (313-320) |
\* | WriteLock update (update_add) | Resolver.Update | internal/app/modulesync/resolver.go | TestConcurrentEdits_F8UpdateKeepsConcurrentAdd | the pre-fetch lock with updated entries (225, 273); lock load, entry Alias/Path fields, update error wrapping, slice recording, and updated/lockWritten return flags are outside the model |
\* | WriteLock update (update_remove) | Resolver.Update | internal/app/modulesync/resolver.go | TestConcurrentEdits_F8UpdateKeepsConcurrentRemove | - |
\* | Checkout, CopyToCache | Resolver.resolveOne | internal/app/modulesync/resolver_deps.go | TestConcurrentEdits_F9SourceLockRecordsMatchingContent | source lock (131) before the Fetch (138), then copy from the shared worktree and verify (169-186) under it; released when resolveOne returns (135); context forwarding, ListVersions/no-versions/version-resolve errors, source-lock/fetch errors, cache-reuse/hash checks, and select errors are outside the model |
\* | CopyToCache | Resolver.cacheModule | internal/app/modulesync/cache.go | TestConcurrentEdits_F9SourceLockRecordsMatchingContent | stat, copy, hash; the fresh-copy branch trusts the worktree |
\* | Checkout | GitFetcher.checkout | internal/app/modulesync/git.go | TestConcurrentEdits_F9SourceLockRecordsMatchingContent | one worktree per URL, not per version (94-117, 467); worktree, checkout, commit validation, and git tag error wrapping are outside the model |
\* | WriteMod add | AddRequirement | pkg/invowkmod/invowkmod_edit.go | TestAddRequirement, TestAddRequirementMutationBoundaries, TestAddRequirementOneLineBlock, TestAddRequirementDuplicateOneLineEntry, TestAddRequirementRefusesEditThatBreaksCUE | narrow read (29) to write (73) window with no seam; file I/O validation and CUE edit error wrapping are outside the model |
\* | WriteMod remove | RemoveRequirementIfPresent | pkg/invowkmod/invowkmod_edit.go | TestRemoveRequirementIfPresent, TestRemoveRequirement, TestRemoveRequirementMutationBoundaries, TestRemoveRequirementOneLineEntries, TestRemoveRequirementMutationEOFAndBlankLineBounds, TestRemoveRequirementMutationMissingBlockNoopWithEntryLikeComment, TestRemoveRequirementMutationRemovesFirstDuplicateMatch, TestRemoveRequirementSkipsUnreadablePath | narrow read (127) to write (164) window with no seam; file read, CUE validation, and write error propagation are outside the model |
\* | WriteLock | LockFile.SaveIfChanged | pkg/invowkmod/lockfile.go | TestConcurrentEdits_VendorFromStaleLock | atomic replace (A1); skipped when valid on-disk lock content matches at SaveIfChanged's own re-read (InspectLockFile), not at sync's earlier lock read; written flag is reporting only |
\* | VendorProg | vendorDependenciesWithResolver | internal/app/moduleops/vendor_dependencies.go | TestConcurrentEdits_VendorFromStaleLock | project lock (106), then LoadRequirements (112), the lock-file resolve, and VendorModules (125) under it; released when the function returns; Prune option forwarding, error returns, and strategy metadata are outside the model |
\* | VendorRemove, VendorCopy | VendorModules | internal/app/moduleops/vendor.go | TestVendorHashMismatchLeavesCopiedContent, TestConcurrentEdits_VendorFromStaleLock | the RemoveAll (107) to copy (115) window has no seam |
\* | AgentProg | writeChangedModuleFiles | internal/agentcmd/module.go | TestChangeModuleWritesAtomicallyUnderProjectLock, TestChangeModuleFailsWhenFilesChangedDuringGeneration, TestChangeModuleUpdatesOnlyCueFiles, TestChangeModuleKeepsFileModes, TestModuleFilesPreserveRegularSymlinks, TestModuleFilesFailClosedOnBrokenOrNonRegularSymlinks, TestAgentCmd_AgentEditSerializationBinding | holds project lock across pre-generated cue snapshot re-read check and atomic replace; LLM call, diff rendering, lock error wrapping, and unlock timing/error propagation are outside the model |
\* | AgentProg (bundle) | writeModuleBundle | internal/agentcmd/module.go | TestAgentCmd_AgentEditSerializationBinding | creates module directory and files atomically under project lock; dry-run diff, filesystem I/O error wrapping, rollback cleanup, and unlock timing/error propagation are outside the model |
\* | AgentProg (remove) | removeValidatedModuleDir | internal/agentcmd/module.go | TestRemoveModuleRequiresForceAndRejectsSymlink, TestAgentCmd_AgentEditSerializationBinding | removes validated module directory under project lock; dry-run refusal, lstat/symlink/dir error checks, remove error wrapping, and unlock timing/error propagation are outside the model |
\* | AgentProg (writeInvowkfileSafe) | writeInvowkfileSafe | internal/agentcmd/create.go | TestCreateCommand_AllowsDependsOnCmdsLetAndModuleScriptFile, TestAgentCmd_AgentEditSerializationBinding | holds project lock across expected-content verification and atomic file replacement; lock error propagation and unlock timing/error joining are outside the model |
\* | AgentProg (applyInvowkfileRemovalSafe) | applyInvowkfileRemovalSafe | internal/agentcmd/create.go | TestRemoveCommandDeletesFinalInvowkfile, TestRemoveCommand_EmptyFileRemovesAndHonorsEditLock, TestAgentCmd_AgentEditSerializationBinding | holds project lock across expected-content verification and safe file removal/replacement; symlink/remove error wrapping and NotExist guard are outside the model |
\* | Acquire (agentcmd) | lockTargetProjectIfConfigured | internal/agentcmd/create.go | TestRemoveCommand_EmptyFileRemovesAndHonorsEditLock, TestAgentCmd_AgentEditSerializationBinding | acquires project lock when EditLocks is configured; target directory resolution, mkdir, resolver setup, and lock error wrapping are outside the model |
EXTENDS Naturals, Sequences, FiniteSets

CONSTANTS
    Procs,          \* two model values
    Projects,       \* one project, or two sharing the cache (fetch_v1_v2)
    Scenario,       \* selects each process's program (design D1)
    AdvisoryLock,   \* "none" | "project" | "project_and_source"
    AtomicRestore,  \* TRUE: the rollback replaces each file atomically
    Mutant

Scenarios == {"sync_add", "update_add", "update_remove", "add_add_same", "rollback_read",
              "fetch_v1_v2", "vendor_sync", "vendor_vendor", "sync_update_same_source",
              "agent_edit", "trace"}
Mutants == {"none", "lock_after_snapshot", "release_between_files", "reverse_order",
            "vendor_outside_lock", "restore_remove_then_write", "agent_skip_verify"}

ASSUME Cardinality(Procs) = 2 /\ Cardinality(Projects) \in {1, 2}
ASSUME Scenario \in Scenarios /\ Mutant \in Mutants
ASSUME AdvisoryLock \in {"none", "project", "project_and_source"} /\ AtomicRestore \in BOOLEAN

P1 == CHOOSE p \in Procs : TRUE
P2 == CHOOSE p \in Procs \ {P1} : TRUE
PA == CHOOSE j \in Projects : TRUE
PB == IF Cardinality(Projects) = 2 THEN CHOOSE j \in Projects \ {PA} : TRUE ELSE PA

Keys == {"a", "b", "x", "r"}          \* one Git source per key
Versions == {"v1", "v2"}
Commits == {"c1", "c2"}
Contents == {"C1", "C2"}
Commit == [v \in Versions |-> IF v = "v1" THEN "c1" ELSE "c2"]
CommitContent == [c \in Commits |-> IF c = "c1" THEN "C1" ELSE "C2"]
Entry(v) == [ver |-> v, commit |-> Commit[v], hash |-> CommitContent[Commit[v]]]
Entries == [ver : Versions, commit : Commits, hash : Contents]
EmptyLock == [k \in {} |-> Entry("v1")]
IsLock(f) == DOMAIN f \subseteq Keys /\ \A k \in DOMAIN f : f[k] \in Entries
Merge(new, old) == [k \in DOMAIN new \cup DOMAIN old |-> IF k \in DOMAIN new THEN new[k] ELSE old[k]]
Visibility == {"whole", "absent", "partial", "gap"}
Torn(vis) == vis \in {"partial", "gap"}
Results == {"running", "ok", "rolled_back", "err"}
ProjL(j) == <<"proj", j>>
SrcL(k) == <<"src", k>>
LockNames == {ProjL(j) : j \in Projects} \cup {SrcL(k) : k \in Keys}

(* --- State (design D2) --- *)
VARIABLES
    scen,               \* active scenario (selected in Init when Scenario = "trace")
    mod, modVis,        \* per project: requires keys, and invowkmod.cue visibility
    lock, lockVis,      \* per project: lock entries, and lock file visibility
    worktree,           \* per source: version checked out in the shared worktree
    cache,              \* per source and version: cached content, or "absent"
    vendor,             \* per project and key: invowk_modules/ content, or "absent"
    pc, result, holds,  \* per process: program counter, outcome, mutexes held
    snapLock, snapMod,  \* per process: rollback snapshots
    readLock, readMod,  \* per process: local copies read from the files
    res,                \* per process: resolved entries
    editErr,            \* per process: the invowkmod.cue edit failed (rollback)
    rphase,             \* per process: 1 between a restore's two steps
    torn,               \* processes that read a partial or transiently absent file
    staleVendor         \* vendors whose verified copy the lock no longer named

(* --- Scenario programs (design D1) --- *)
Op(kind, key, ver, src) == [kind |-> kind, key |-> key, ver |-> ver, src |-> src]
Plan(p) ==
    CASE scen = "sync_add" ->
            IF p = P1 THEN Op("sync", "-", "v1", FALSE) ELSE Op("add", "b", "v1", FALSE)
      [] scen = "update_add" ->
            IF p = P1 THEN Op("update", "-", "v2", FALSE) ELSE Op("add", "b", "v1", FALSE)
      [] scen = "update_remove" ->
            IF p = P1 THEN Op("update", "-", "v2", FALSE) ELSE Op("remove", "a", "-", FALSE)
      [] scen = "add_add_same" -> Op("add", "x", "v1", FALSE)
      [] scen = "rollback_read" ->
            IF p = P1 THEN Op("add", "x", "v1", FALSE) ELSE Op("read", "-", "-", FALSE)
      [] scen = "fetch_v1_v2" ->
            IF p = P1 THEN Op("add", "r", "v1", TRUE) ELSE Op("add", "r", "v2", TRUE)
      [] scen = "vendor_sync" ->
            IF p = P1 THEN Op("vendor", "a", "-", FALSE) ELSE Op("update", "-", "v2", FALSE)
      [] scen = "vendor_vendor" -> Op("vendor", "a", "-", FALSE)
      [] scen = "sync_update_same_source" ->
            IF p = P1 THEN Op("sync", "a", "v1", TRUE) ELSE Op("update", "a", "v2", TRUE)
      [] scen = "agent_edit" ->
            IF p = P1 THEN Op("add", "x", "v1", FALSE) ELSE Op("agent_edit", "x", "-", FALSE)
ProjOf(p) == IF scen = "fetch_v1_v2" /\ p = P2 THEN PB ELSE PA
\* The outcome each program is written to reach: rollback_read's adder finds x
\* already required, so its edit fails and it rolls back by design.
Intended(p) == IF scen = "rollback_read" /\ p = P1 THEN "rolled_back" ELSE "ok"

S(op, arg, key, ver) == [op |-> op, arg |-> arg, key |-> key, ver |-> ver, lk |-> <<>>]
St(op) == S(op, "-", "-", "-")
Acq(l) == [St("Acquire") EXCEPT !.lk = l]
Rel(l) == [St("Release") EXCEPT !.lk = l]
Opt(c, s) == IF c THEN <<s>> ELSE <<>>

\* Project mutex (fix): held from before the first read of either file until
\* after the last write or rollback, by every module command. The read-only
\* reader (ReadProg) holds no mutex in any configuration.
UseProj(kind) == AdvisoryLock /= "none" /\ ~(Mutant = "vendor_outside_lock" /\ kind = "vendor")
UseSrc == AdvisoryLock = "project_and_source"
TwoWrites(kind) == kind \in {"add", "remove"}
Early(kind, j) == Opt(UseProj(kind) /\ Mutant /= "lock_after_snapshot", Acq(ProjL(j)))
Late(kind, j) == Opt(UseProj(kind) /\ Mutant = "lock_after_snapshot", Acq(ProjL(j)))
Between(kind, j) == Opt(UseProj(kind) /\ Mutant = "release_between_files" /\ TwoWrites(kind), Rel(ProjL(j)))
Final(kind, j) == Opt(UseProj(kind) /\ ~(Mutant = "release_between_files" /\ TwoWrites(kind)), Rel(ProjL(j)))
\* reverse_order: P2 takes the source mutex before the project mutex.
Reversed(p) == UseSrc /\ Mutant = "reverse_order" /\ p = P2

\* resolveOne (resolver_deps.go:114-130): list versions, fetch, check out; the
\* source-fetching form splits checkout (git.go:410-413) from the cache copy
\* (resolver_deps.go:170, cache.go:62-89), under the source mutex when fixed.
FetchSteps(p, o, keyMode) ==
    IF o.src
    THEN Opt(UseSrc /\ ~Reversed(p), Acq(SrcL(o.key)))   \* reversed: taken first (Program)
         \o <<S("Checkout", "-", o.key, o.ver), S("CopyToCache", "-", o.key, o.ver)>>
         \o Opt(UseSrc, Rel(SrcL(o.key)))
    ELSE <<S("Fetch", keyMode, o.key, o.ver)>>

\* One named operator per program kind; Program(p) dispatches on the kind.
AddProg(p) ==                               \* Resolver.AddModuleDependency (use_cases.go:287)
    LET o == Plan(p)
        j == ProjOf(p)
        k == o.kind
    IN Early(k, j) \o <<St("Snapshot")>> \o Late(k, j)          \* use_cases.go:297,301
       \o <<St("ReadLock")>>                                    \* resolver.go:195
       \o FetchSteps(p, o, "key")                               \* resolver.go:201
       \o <<S("WriteLock", "add", o.key, "-")>>                 \* resolver.go:208-217
       \o Between(k, j)
       \o <<St("ReadMod"), S("WriteMod", "add", o.key, "-"),   \* invowkmod_edit.go:46,101
            S("Restore", "mod", "-", "-"), S("Restore", "lock", "-", "-")>> \* use_cases.go:314
       \o Final(k, j)

RemoveProg(p) ==                            \* Resolver.RemoveModuleDependency (use_cases.go:342)
    LET o == Plan(p)
        j == ProjOf(p)
        k == o.kind
    IN Early(k, j) \o <<St("Snapshot")>> \o Late(k, j)          \* use_cases.go:349,353
       \o <<St("ReadLock"), S("WriteLock", "remove", o.key, "-")>> \* resolver.go:235,262
       \o Between(k, j)
       \o <<St("ReadMod"), S("WriteMod", "remove", o.key, "-")>> \* invowkmod_edit.go:126,163
       \o Final(k, j)

SyncProg(p) ==                              \* SyncModule -> Resolver.Sync
    LET o == Plan(p)
        j == ProjOf(p)
        k == o.kind
    IN Early(k, j) \o <<St("ReadMod")>> \o Late(k, j)           \* use_cases.go:675
       \o <<St("ReadLock")>>                                    \* resolver.go:352
       \o FetchSteps(p, o, "req")                               \* resolver.go:358
       \o <<S("WriteLock", "rebuild", "-", "-")>>               \* resolver.go:369-376
       \o Final(k, j)

UpdateProg(p) ==                            \* UpdateModule -> Resolver.Update
    LET o == Plan(p)
        j == ProjOf(p)
        k == o.kind
    IN Early(k, j) \o <<St("ReadLock")>> \o Late(k, j)          \* resolver.go:281
       \o FetchSteps(p, o, "lock")                              \* resolver.go:318
       \o <<S("WriteLock", "update", "-", "-")>>                \* resolver.go:329
       \o Final(k, j)

\* A read-only consumer (discovery, a command run, validate, audit): plain
\* reads of both files, never a mutex.
ReadProg == <<St("ReadMod"), St("ReadLock")>>

VendorProg(p) ==                            \* vendorDependenciesWithResolver
    LET o == Plan(p)
        j == ProjOf(p)
        k == o.kind
    IN Early(k, j) \o <<St("ReadMod")>> \o Late(k, j)           \* vendor_dependencies.go:114
       \o <<St("ReadLock")>>                                    \* vendor_dependencies.go:145,150
       \o <<S("VendorRemove", "-", o.key, "-"), S("VendorCopy", "-", o.key, "-")>> \* vendor.go:107,115
       \o Final(k, j)

AgentProg(p) ==                             \* writeChangedModuleFiles / writeInvowkfileSafe (agentcmd)
    LET o == Plan(p)
        j == ProjOf(p)
        k == o.kind
    IN <<St("Snapshot")>>
       \o Opt(UseProj(k), Acq(ProjL(j)))
       \o <<St("ReadMod"), S("WriteMod", "agent", o.key, "-")>>
       \o Final(k, j)

Program(p) ==
    LET o == Plan(p)
        k == o.kind
        body ==
          CASE k = "add" -> AddProg(p)
            [] k = "remove" -> RemoveProg(p)
            [] k = "sync" -> SyncProg(p)
            [] k = "update" -> UpdateProg(p)
            [] k = "read" -> ReadProg
            [] k = "vendor" -> VendorProg(p)
            [] k = "agent_edit" -> AgentProg(p)
    IN Opt(Reversed(p) /\ o.src, Acq(SrcL(o.key))) \o body \o <<St("Return")>>

fileVars == <<mod, modVis, lock, lockVis>>
srcVars == <<worktree, cache, vendor>>
histVars == <<torn, staleVendor>>
localVars == <<snapLock, snapMod, readLock, readMod, res, editErr, rphase>>
vars == <<scen, fileVars, srcVars, pc, result, holds, localVars, histVars>>

InitModFor(s) == CASE s = "rollback_read" -> {"a", "x"}
                   [] s = "fetch_v1_v2" -> {}
                   [] OTHER -> {"a"}
InitLockFor(s) == IF s = "fetch_v1_v2" THEN EmptyLock ELSE [k \in {"a"} |-> Entry("v1")]

Init ==
    /\ scen \in (IF Scenario = "trace" THEN Scenarios \ {"trace"} ELSE {Scenario})
    /\ mod = [j \in Projects |-> InitModFor(scen)]
    /\ lock = [j \in Projects |-> InitLockFor(scen)]
    /\ modVis = [j \in Projects |-> "whole"]
    /\ lockVis = [j \in Projects |-> "whole"]
    /\ worktree = [k \in Keys |-> "none"]
    /\ cache = [k \in Keys |-> [v \in Versions |->
                  IF k = "a" /\ v = "v1" /\ scen /= "fetch_v1_v2" THEN "C1" ELSE "absent"]]
    /\ vendor = [j \in Projects |-> [k \in Keys |-> "absent"]]
    /\ pc = [p \in Procs |-> 1]
    /\ result = [p \in Procs |-> "running"]
    /\ holds = [p \in Procs |-> {}]
    /\ snapLock = [p \in Procs |-> [present |-> FALSE, val |-> EmptyLock]]
    /\ snapMod = [p \in Procs |-> [present |-> FALSE, val |-> {}]]
    /\ readLock = [p \in Procs |-> EmptyLock]
    /\ readMod = [p \in Procs |-> {}]
    /\ res = [p \in Procs |-> EmptyLock]
    /\ editErr = [p \in Procs |-> FALSE]
    /\ rphase = [p \in Procs |-> 0]
    /\ torn = {}
    /\ staleVendor = {}

(* --- Helpers --- *)
Running(p) == result[p] = "running"
Step(p) == Program(p)[pc[p]]
At(p, op) == Running(p) /\ pc[p] <= Len(Program(p)) /\ Step(p).op = op
LockValue(j) == IF lockVis[j] = "whole" THEN lock[j] ELSE EmptyLock
LockKeys(j) == DOMAIN LockValue(j)

Advance(p) == pc' = [pc EXCEPT ![p] = @ + 1] /\ UNCHANGED <<result, holds>>
\* An error return: the process exits, which releases its advisory locks.
Abort(p) == /\ result' = [result EXCEPT ![p] = "err"]
            /\ holds' = [holds EXCEPT ![p] = {}]
            /\ UNCHANGED pc
\* A read that sees a torn file (assumption A4).
TornRead(p) == torn' = torn \cup {p} /\ Abort(p) /\ UNCHANGED <<fileVars, srcVars, localVars, staleVendor>>

SetLock(j, vis, val) == /\ lock' = [lock EXCEPT ![j] = val]
                        /\ lockVis' = [lockVis EXCEPT ![j] = vis]
                        /\ UNCHANGED <<mod, modVis>>
SetMod(j, vis, val) == /\ mod' = [mod EXCEPT ![j] = val]
                       /\ modVis' = [modVis EXCEPT ![j] = vis]
                       /\ UNCHANGED <<lock, lockVis>>

(* --- Generic step actions, dispatched on the program counter --- *)
Snapshot(p) ==
    /\ At(p, "Snapshot")
    /\ LET j == ProjOf(p) IN
       /\ IF Torn(lockVis[j]) \/ Torn(modVis[j]) THEN TornRead(p)
          ELSE /\ snapLock' = [snapLock EXCEPT ![p] = [present |-> lockVis[j] = "whole", val |-> lock[j]]]
               /\ snapMod' = [snapMod EXCEPT ![p] = [present |-> modVis[j] = "whole", val |-> mod[j]]]
               /\ Advance(p)
               /\ UNCHANGED <<fileVars, srcVars, readLock, readMod, res, editErr, rphase, histVars>>

ReadMod(p) ==
    /\ At(p, "ReadMod")
    /\ LET j == ProjOf(p) IN
       /\ IF Torn(modVis[j]) THEN TornRead(p)
          ELSE /\ readMod' = [readMod EXCEPT ![p] = mod[j]]
               /\ Advance(p)
               /\ UNCHANGED <<fileVars, srcVars, snapLock, snapMod, readLock, res, editErr, rphase, histVars>>

\* A missing lock reads as empty (LoadLockFile, loadLockedModules).
ReadLock(p) ==
    /\ At(p, "ReadLock")
    /\ LET j == ProjOf(p) IN
       /\ IF Torn(lockVis[j]) THEN TornRead(p)
          ELSE /\ readLock' = [readLock EXCEPT ![p] = LockValue(j)]
               /\ Advance(p)
               /\ UNCHANGED <<fileVars, srcVars, snapLock, snapMod, readMod, res, editErr, rphase, histVars>>

\* Abstract fetch (A2). The honest content always matches a locked entry, so
\* resolveOne's commit and hash checks never fire here.
Fetch(p) ==
    /\ At(p, "Fetch")
    /\ LET s == Step(p)
           ks == CASE s.arg = "req" -> readMod[p]
                   [] s.arg = "lock" -> DOMAIN readLock[p]
                   [] OTHER -> {s.key}
       IN
       /\ res' = [res EXCEPT ![p] = [k \in ks |-> Entry(s.ver)]]
       /\ cache' = [k \in Keys |-> [v \in Versions |->
                      IF k \in ks /\ v = s.ver /\ cache[k][v] = "absent" THEN Entry(v).hash ELSE cache[k][v]]]
       /\ Advance(p)
       /\ UNCHANGED <<fileVars, worktree, vendor, snapLock, snapMod, readLock, readMod, editErr, rphase, histVars>>

\* GitFetcher.checkout: Force-checkout of the tag in the one worktree per URL.
Checkout(p) ==
    /\ At(p, "Checkout")
    /\ LET s == Step(p) IN
       /\ worktree' = [worktree EXCEPT ![s.key] = s.ver]
       /\ Advance(p)
       /\ UNCHANGED <<fileVars, cache, vendor, snapLock, snapMod, readLock, readMod, res, editErr, rphase, histVars>>

\* cacheModule: an existing copy is verified against the locked hash; a fresh
\* copy is taken from whatever the shared worktree holds now.
CopyToCache(p) ==
    /\ At(p, "CopyToCache")
    /\ LET s == Step(p)
           k == s.key
           v == s.ver
           expected == IF k \in DOMAIN readLock[p] /\ readLock[p][k].ver = v THEN readLock[p][k].hash ELSE "none"
           fresh == cache[k][v] = "absent"
           content == IF fresh THEN CommitContent[Commit[worktree[k]]] ELSE cache[k][v]
           entry == [ver |-> v, commit |-> Commit[v], hash |-> content]
       IN
       /\ IF expected /= "none" /\ content /= expected
          THEN Abort(p) /\ UNCHANGED <<fileVars, srcVars, localVars, histVars>>
          ELSE /\ cache' = [cache EXCEPT ![k][v] = content]
               /\ res' = [res EXCEPT ![p] = Merge([key \in {k} |-> entry], res[p])]
               /\ Advance(p)
               /\ UNCHANGED <<fileVars, worktree, vendor, snapLock, snapMod, readLock, readMod, editErr, rphase, histVars>>

\* LockFile.SaveIfChanged, which LockFile.Save wraps (A1). Add re-reads the
\* lock before saving; remove, sync, and update write from their earlier reads.
WriteLock(p) ==
    /\ At(p, "WriteLock")
    /\ LET j == ProjOf(p)
           s == Step(p)
           rl == readLock[p]
       IN
       /\ CASE s.arg = "add" ->
                 IF Torn(lockVis[j]) THEN TornRead(p)
                 ELSE /\ SetLock(j, "whole", Merge(res[p], LockValue(j)))
                      /\ Advance(p) /\ UNCHANGED <<srcVars, localVars, histVars>>
            [] s.arg = "remove" ->
                 IF s.key \notin DOMAIN rl   \* resolveIdentifier finds no match
                 THEN Abort(p) /\ UNCHANGED <<fileVars, srcVars, localVars, histVars>>
                 ELSE /\ SetLock(j, "whole", [k \in DOMAIN rl \ {s.key} |-> rl[k]])
                      /\ Advance(p) /\ UNCHANGED <<srcVars, localVars, histVars>>
            [] s.arg = "rebuild" ->
                 /\ SetLock(j, "whole", [k \in readMod[p] |-> res[p][k]])
                 /\ Advance(p) /\ UNCHANGED <<srcVars, localVars, histVars>>
            [] s.arg = "update" ->
                 /\ SetLock(j, "whole", [k \in DOMAIN rl |-> res[p][k]])
                 /\ Advance(p) /\ UNCHANGED <<srcVars, localVars, histVars>>

\* AddRequirement / RemoveRequirementIfPresent (which RemoveRequirement wraps)
\* write from the ReadMod copy. A duplicate add fails (ErrModuleAlreadyExists)
\* and falls through to the Restore steps that follow; a successful edit skips
\* them.
AfterRestores(p) ==
    CHOOSE i \in pc[p] + 1 .. Len(Program(p)) :
        Program(p)[i].op /= "Restore" /\ \A m \in pc[p] + 1 .. i - 1 : Program(p)[m].op = "Restore"
WriteMod(p) ==
    /\ At(p, "WriteMod")
    /\ LET j == ProjOf(p)
           s == Step(p)
       IN
       /\ IF s.arg = "agent"
          THEN IF readMod[p] /= snapMod[p].val /\ Mutant /= "agent_skip_verify"
               THEN Abort(p) /\ UNCHANGED <<fileVars, srcVars, localVars, histVars>>
               ELSE /\ SetMod(j, "whole", snapMod[p].val)
                    /\ Advance(p)
                    /\ UNCHANGED <<srcVars, localVars, histVars>>
          ELSE IF s.arg = "add" /\ s.key \in readMod[p]
               THEN /\ editErr' = [editErr EXCEPT ![p] = TRUE]
                    /\ Advance(p)
                    /\ UNCHANGED <<fileVars, srcVars, snapLock, snapMod, readLock, readMod, res, rphase, histVars>>
               ELSE /\ SetMod(j, "whole", IF s.arg = "add" THEN readMod[p] \cup {s.key} ELSE readMod[p] \ {s.key})
                    /\ pc' = [pc EXCEPT ![p] = AfterRestores(p)]
                    /\ UNCHANGED <<result, holds, srcVars, localVars, histVars>>

\* fileSnapshot.restore, declaration first and then the lock (use_cases.go:391,
\* 510-533). A snapshot of a missing file is restored with os.Remove; an existing
\* one with os.WriteFile, which truncates and then writes.
RestoreSnap(p) == IF Step(p).arg = "mod" THEN snapMod[p] ELSE snapLock[p]
\* Only a whole file holds the snapshot's content; the other states are empty.
RestoreSet(p, vis) ==
    IF Step(p).arg = "mod"
    THEN SetMod(ProjOf(p), vis, IF vis = "whole" THEN snapMod[p].val ELSE {})
    ELSE SetLock(ProjOf(p), vis, IF vis = "whole" THEN snapLock[p].val ELSE EmptyLock)
RemoveThenWrite == AtomicRestore /\ Mutant = "restore_remove_then_write"

RestoreRemove(p) ==
    /\ At(p, "Restore")
    /\ rphase[p] = 0
    /\ ~RestoreSnap(p).present \/ RemoveThenWrite
    /\ IF ~RestoreSnap(p).present
       THEN RestoreSet(p, "absent") /\ Advance(p) /\ UNCHANGED rphase
       ELSE RestoreSet(p, "gap") /\ rphase' = [rphase EXCEPT ![p] = 1]
            /\ UNCHANGED <<pc, result, holds>>
    /\ UNCHANGED <<srcVars, snapLock, snapMod, readLock, readMod, res, editErr, histVars>>

RestoreTruncate(p) ==
    /\ At(p, "Restore")
    /\ rphase[p] = 0 /\ RestoreSnap(p).present /\ ~AtomicRestore
    /\ RestoreSet(p, "partial")
    /\ rphase' = [rphase EXCEPT ![p] = 1]
    /\ UNCHANGED <<pc, result, holds, srcVars, snapLock, snapMod, readLock, readMod, res, editErr, histVars>>

RestoreWrite(p) ==
    /\ At(p, "Restore")
    /\ RestoreSnap(p).present
    /\ rphase[p] = 1 \/ (AtomicRestore /\ ~RemoveThenWrite)
    /\ RestoreSet(p, "whole")
    /\ rphase' = [rphase EXCEPT ![p] = 0]
    /\ Advance(p)
    /\ UNCHANGED <<srcVars, snapLock, snapMod, readLock, readMod, res, editErr, histVars>>

\* VendorModules: LoadDeclaredFromLock fails for a requirement missing from the
\* lock; each module's copy is removed, then copied from the cache and verified
\* against the hash read from the lock.
VendorRemove(p) ==
    /\ At(p, "VendorRemove")
    /\ LET j == ProjOf(p)
           k == Step(p).key
       IN
       /\ IF ~(readMod[p] \subseteq DOMAIN readLock[p])
          THEN Abort(p) /\ UNCHANGED vendor
          ELSE vendor' = [vendor EXCEPT ![j][k] = "absent"] /\ Advance(p)
       /\ UNCHANGED <<fileVars, worktree, cache, localVars, histVars>>

VendorCopy(p) ==
    /\ At(p, "VendorCopy")
    /\ LET j == ProjOf(p)
           k == Step(p).key
           e == readLock[p][k]
           src == cache[k][e.ver]
       IN
       /\ IF src = "absent"
          THEN Abort(p) /\ UNCHANGED <<vendor, staleVendor>>
          ELSE /\ vendor' = [vendor EXCEPT ![j][k] = src]
               /\ IF src /= e.hash THEN Abort(p) /\ UNCHANGED staleVendor
                  ELSE /\ Advance(p)
                       \* The copy verified against the hash this process read; it
                       \* must also be what the lock names now.
                       /\ staleVendor' = IF k \notin LockKeys(j) \/ src /= CommitContent[lock[j][k].commit]
                                         THEN staleVendor \cup {p} ELSE staleVendor
       /\ UNCHANGED <<fileVars, worktree, cache, localVars, torn>>

Acquire(p) ==
    /\ At(p, "Acquire")
    /\ LET l == Step(p).lk IN
       /\ \A q \in Procs : l \notin holds[q]
       /\ holds' = [holds EXCEPT ![p] = @ \cup {l}]
       /\ pc' = [pc EXCEPT ![p] = @ + 1]
       /\ UNCHANGED <<result, fileVars, srcVars, localVars, histVars>>

Release(p) ==
    /\ At(p, "Release")
    /\ holds' = [holds EXCEPT ![p] = @ \ {Step(p).lk}]
    /\ pc' = [pc EXCEPT ![p] = @ + 1]
    /\ UNCHANGED <<result, fileVars, srcVars, localVars, histVars>>

Return(p) ==
    /\ At(p, "Return")
    /\ result' = [result EXCEPT ![p] = IF editErr[p] THEN "rolled_back" ELSE "ok"]
    /\ pc' = [pc EXCEPT ![p] = @ + 1]
    /\ UNCHANGED <<holds, fileVars, srcVars, localVars, histVars>>

Quiescent == \A p \in Procs : ~Running(p)
\* Explicit terminal stuttering only, so TLC's deadlock check stays meaningful.
Terminated == Quiescent /\ UNCHANGED vars

Next ==
    /\ UNCHANGED scen
    /\ (\/ \E p \in Procs :
              \/ Snapshot(p) \/ ReadMod(p) \/ ReadLock(p) \/ Fetch(p) \/ Checkout(p)
              \/ CopyToCache(p) \/ WriteLock(p) \/ WriteMod(p)
              \/ RestoreTruncate(p) \/ RestoreWrite(p) \/ RestoreRemove(p)
              \/ VendorRemove(p) \/ VendorCopy(p) \/ Acquire(p) \/ Release(p) \/ Return(p)
        \/ Terminated)

Spec == Init /\ [][Next]_vars

(* --- Properties (design D3) --- *)
TypeOK ==
    /\ \A j \in Projects : mod[j] \subseteq Keys /\ IsLock(lock[j])
    /\ modVis \in [Projects -> Visibility] /\ lockVis \in [Projects -> Visibility]
    /\ worktree \in [Keys -> {"none"} \cup Versions]
    /\ cache \in [Keys -> [Versions -> {"absent"} \cup Contents]]
    /\ vendor \in [Projects -> [Keys -> {"absent"} \cup Contents]]
    /\ pc \in [Procs -> Nat] /\ result \in [Procs -> Results]
    /\ holds \in [Procs -> SUBSET LockNames]
    /\ \A p \in Procs : IsLock(snapLock[p].val) /\ snapMod[p].val \subseteq Keys
                        /\ IsLock(readLock[p]) /\ readMod[p] \subseteq Keys /\ IsLock(res[p])
    /\ editErr \in [Procs -> BOOLEAN] /\ rphase \in [Procs -> {0, 1}]
    /\ torn \subseteq Procs /\ staleVendor \subseteq Procs

Opposite(p, q) == ProjOf(p) = ProjOf(q) /\ Plan(p).key = Plan(q).key
                  /\ {Plan(p).kind, Plan(q).kind} = {"add", "remove"}

\* The effect of every successful add or remove survives in both files.
NoLostUpdate ==
    Quiescent =>
        \A p \in Procs :
            (result[p] = "ok" /\ Plan(p).kind \in {"add", "remove"} /\ ~\E q \in Procs \ {p} : Opposite(p, q))
            => LET j == ProjOf(p)
                   k == Plan(p).key
               IN IF Plan(p).kind = "add" THEN k \in mod[j] /\ k \in LockKeys(j)
                  ELSE k \notin mod[j] /\ k \notin LockKeys(j)

Mutating == {"add", "remove", "sync", "update"}
LockMatchesRequires ==
    Quiescent =>
        \A j \in Projects :
            (\A p \in Procs : (ProjOf(p) = j /\ Plan(p).kind \in Mutating) => result[p] = "ok")
            => LockKeys(j) = mod[j]

ReadersSeeWholeFiles == torn = {}

LockHashMatchesCommit ==
    \A j \in Projects : \A k \in LockKeys(j) : lock[j][k].hash = CommitContent[lock[j][k].commit]

\* "Final" is the lock when the vendor finishes its verified copy, the last
\* step it performs on the files: a later sequential update that leaves
\* invowk_modules/ behind is ordinary and fixed by re-vendoring.
VendorMatchesFinalLock == staleVendor = {}

WaitsFor(p) == IF At(p, "Acquire") THEN {Step(p).lk} ELSE {}
NoCircularWait ==
    ~\E p, q \in Procs : p /= q /\ \E l1 \in WaitsFor(p), l2 \in WaitsFor(q) : l1 \in holds[q] /\ l2 \in holds[p]

(* --- Witnesses (design D4): each ~W must be violated --- *)
\* One process finishes while the other is inside its fetch window.
WitnessNoFetchOverlap == ~\E p, q \in Procs : p /= q /\ At(p, "Fetch") /\ result[q] = "ok"
WitnessNoRollback == \A p \in Procs : result[p] /= "rolled_back"
WitnessNoPartialFile == \A j \in Projects : lockVis[j] /= "partial" /\ modVis[j] /= "partial"
WitnessNoVendorOverlap ==
    ~\A p \in Procs : At(p, "VendorCopy") /\ vendor[ProjOf(p)][Step(p).key] = "absent"
\* Every process ends with its intended outcome: the fix neither blocks nor
\* fails every behaviour. rollback_read's adder is designed to roll back.
WitnessNotAllOk == ~(Quiescent /\ \A p \in Procs : result[p] = Intended(p))
=============================================================================
