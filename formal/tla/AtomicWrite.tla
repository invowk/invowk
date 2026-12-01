\* SPDX-License-Identifier: MPL-2.0
------------------------------ MODULE AtomicWrite ------------------------------
(*
  pkg/fspath.AtomicWriteFile (used by LockFile.SaveIfChanged, which
  LockFile.Save wraps) over an abstract filesystem that separates what
  processes see from what survives power loss.

  Named axioms:
    A1  Writes change the visible inode data, not its durable data.
    A2  fsync(file) makes the file's current data durable.
    A3  rename is atomic in the visible namespace.
    A4  A directory entry change becomes durable only after fsync(dir).
    A5  Power loss replaces the visible state with a durable state; unsynced
        data may be lost (empty) or may have reached the disk.
    A6  (filesystem assumption, not POSIX) rename is atomic across a crash:
        the durable entry names either the old or the new inode, never neither.

  SyncFile and SyncDir parameterise the two fsync calls. The code makes both
  since finding F3 was fixed; the configurations without them are kept as
  regression mutants.
*)
\* Correspondence (checked by `scripts/formal.py correspondence`):
\*
\* | model element | Go symbol | file | binding | abstraction |
\* |---|---|---|---|---|
\* | Step (steps) | atomicWriteFile | pkg/fspath/atomic.go | TestAtomicWriteFile_FailureAtEveryStep | chmod folded into create; one writer; deferred rename flag tracking and temp cleanup condition are outside the model |
\* | Fail (cleanup) | atomicWriteOps | pkg/fspath/atomic.go | TestAtomicWriteFile_FailureAtEveryStep | temp files left by a process crash are an expected abstraction |
\* | Next | LockFile.SaveIfChanged | pkg/invowkmod/lockfile.go | TestLockFileSaveSkipsEquivalentNonCanonicalFile, TestLockFileSaveSkipsEquivalentEmptyLock, TestLockFileSaveWritesChangedContent, TestLockFileSaveWritesVersionChange, TestLockFileSaveCreatesMissingFile, TestLockFileSaveReplacesUnparseableFile, TestLockFileSaveReplacesUnknownVersionFile, TestLockFileSaveReplacesOversizedFile, TestLockFileSaveDelegatesSkipToSaveIfChanged, TestLockFileSaveIfChangedFailedSaveIsNotAWrite, TestLockFileSaveIfChangedMkdirErrorIsNotAWrite, TestLockFileSaveIfChangedAtomicWriteErrorIsNotAWrite | one writer; concurrent multi-process writers are modelled by ConcurrentModuleEdits; skipping the write when on-disk lock content matches equals an atomic replace with identical content; written flag is reporting only; mkdir creation guard and error wrapping are outside the model |
EXTENDS Naturals

CONSTANTS SyncFile, SyncDir, Mutant

VARIABLES
    pc,             \* writer step
    tmpVisible,     \* the temp file's directory entry is visible
    tmpData,        \* visible data of the temp inode: "empty" | "old" | "partial" | "new"
    fileSynced,     \* A2 applied to the temp inode after the write finished
    targetInode,    \* visible entry for the target: "old" | "tmp"
    dirSynced,      \* A4 applied after rename
    crashContent,   \* target content after power loss, or "none"
    returnedOk,     \* AtomicWriteFile returned nil before any crash
    returnedErr     \* AtomicWriteFile returned an error

vars == <<pc, tmpVisible, tmpData, fileSynced, targetInode, dirSynced, crashContent, returnedOk, returnedErr>>

\* The in-place mutant writes straight into the target, without a temp file.
Init ==
    /\ pc = "create"
    /\ tmpVisible = FALSE /\ fileSynced = FALSE
    \* In place, the "temp" inode is the target itself, starting with the old data.
    /\ tmpData = (IF Mutant = "in_place" THEN "old" ELSE "empty")
    /\ targetInode = (IF Mutant = "in_place" THEN "tmp" ELSE "old")
    /\ dirSynced = FALSE
    /\ crashContent = "none" /\ returnedOk = FALSE /\ returnedErr = FALSE

VisibleContent == IF targetInode = "old" THEN "old" ELSE tmpData
Running == pc \notin {"done", "failed", "crashed"}

Step(from, to) == pc = from /\ pc' = to
Keep(vs) == UNCHANGED vs

Create == Step("create", "write1") /\ tmpVisible' = (Mutant /= "in_place")
    /\ Keep(<<tmpData, fileSynced, targetInode, dirSynced, crashContent, returnedOk, returnedErr>>)
Write1 == Step("write1", "write2") /\ tmpData' = "partial"
    /\ Keep(<<tmpVisible, fileSynced, targetInode, dirSynced, crashContent, returnedOk, returnedErr>>)
Write2 == Step("write2", "sync") /\ tmpData' = "new"
    /\ Keep(<<tmpVisible, fileSynced, targetInode, dirSynced, crashContent, returnedOk, returnedErr>>)
FsyncFile == Step("sync", "rename") /\ fileSynced' = SyncFile
    /\ Keep(<<tmpVisible, tmpData, targetInode, dirSynced, crashContent, returnedOk, returnedErr>>)
Rename == Step("rename", "syncdir") /\ targetInode' = "tmp" /\ tmpVisible' = FALSE
    /\ Keep(<<tmpData, fileSynced, dirSynced, crashContent, returnedOk, returnedErr>>)
FsyncDir == Step("syncdir", "done") /\ dirSynced' = SyncDir /\ returnedOk' = TRUE
    /\ Keep(<<tmpVisible, tmpData, fileSynced, targetInode, crashContent, returnedErr>>)

\* Any step up to rename may fail (CreateTemp itself included); the deferred
\* cleanup removes the temp file if one was created.
Fail == pc \in {"create", "write1", "write2", "sync", "rename"}
    /\ pc' = "failed" /\ returnedErr' = TRUE
    /\ tmpVisible' = (tmpVisible /\ Mutant = "skip_cleanup")
    /\ Keep(<<tmpData, fileSynced, targetInode, dirSynced, crashContent, returnedOk>>)

\* A5 + A6: the surviving entry and data are nondeterministic unless synced.
\* fsync(dir) can fail after the rename: the new content is in place, and the
\* error reports that its durability is unknown.
FailDir == pc = "syncdir" /\ SyncDir /\ pc' = "failed" /\ returnedErr' = TRUE
    /\ Keep(<<tmpVisible, tmpData, fileSynced, targetInode, dirSynced, crashContent, returnedOk>>)

PowerLoss == pc /= "crashed"
    /\ \E durTarget \in (IF dirSynced THEN {targetInode} ELSE {"old", targetInode}),
         durData \in (IF fileSynced THEN {"new"} ELSE {"empty", tmpData}) :
         crashContent' = (IF durTarget = "old" THEN "old" ELSE durData)
    /\ pc' = "crashed"
    /\ Keep(<<tmpVisible, tmpData, fileSynced, targetInode, dirSynced, returnedOk, returnedErr>>)

Finished == pc \in {"done", "failed", "crashed"} /\ UNCHANGED vars

Next == Create \/ Write1 \/ Write2 \/ FsyncFile \/ Rename \/ FsyncDir \/ Fail \/ FailDir \/ PowerLoss \/ Finished
Spec == Init /\ [][Next]_vars

TypeOK == crashContent \in {"none", "old", "new", "empty", "partial"}
\* A3: without power loss, readers see the complete old or the complete new content.
ReadersNeverSeePartial == pc /= "crashed" => VisibleContent \in {"old", "new"}
\* D-Atomic: after power loss the target holds complete old or complete new content.
DurableAtomic == crashContent \in {"none", "old", "new"}
\* D-Commit: once the write returned, power loss keeps the new content.
DurableCommit == (crashContent /= "none" /\ returnedOk) => crashContent = "new"
\* A returned error leaves no temp file behind.
TempRemovedOnError == returnedErr => ~tmpVisible

WitnessNoCrashAfterReturn == ~(crashContent /= "none" /\ returnedOk)
WitnessNoFailure == ~returnedErr
=============================================================================
