\* SPDX-License-Identifier: MPL-2.0
------------------------------ MODULE Serverbase ------------------------------
(*
  Lifecycle of internal/core/serverbase.Base under concurrent callers.

  Each exported transition is split into the atomic steps the Go code
  performs: lock-free compare-and-swap or Store on `state`, critical sections
  under `stateMu`, and the `cancel()` call made after unlocking. Every caller
  runs one transition, chosen nondeterministically, so TLC explores every
  interleaving of two concurrent transitions.

  See the correspondence table below.
*)
\* Correspondence (checked by `scripts/formal.py correspondence`):
\*
\* | model element | Go symbol | file | binding | abstraction |
\* |---|---|---|---|---|
\* | Starting steps | Base.TransitionToStarting | internal/core/serverbase/base.go | TestServerbase_SequentialMatchesModel, TestTransitionToStarting_NotCreatedChangesNothing, TestTransitionToStarting_CancelledOnCreatedFails, TestTransitionToStarting_CancelledRacesStop | parent-context cancellation is a nondeterministic boolean; the state check precedes every effect of the context check; deferred mutex unlock on panic is outside the model |
\* | Running steps | Base.TransitionToRunning | internal/core/serverbase/base.go | TestServerbase_SequentialMatchesModel | - |
\* | Failed steps | Base.TransitionToFailed | internal/core/serverbase/base.go | TestServerbase_SequentialMatchesModel | error values abstracted; idempotent error preservation, error recording, async notification, context cancellation, and error return value are outside the model |
\* | Stopping steps | Base.TransitionToStopping | internal/core/serverbase/base.go | TestServerbase_SequentialMatchesModel | CAS retry loop modelled as a back edge; CAS retry scheduling, nil-cancel guard, cancel invocation, and boolean return value are outside the model |
\* | Stopped steps | Base.TransitionToStopped | internal/core/serverbase/base.go | TestServerbase_SequentialMatchesModel | mutex unlock ordering and boolean return value are outside the model |
\* | SendError steps | Base.SendError | internal/core/serverbase/base.go | TestServerbase_ConcurrentSafetyInvariants | channel capacity abstracted |
\* | errCloseCount | Base.closeErrChannelLocked | internal/core/serverbase/base.go | TestServerbase_ConcurrentSafetyInvariants | sync.Once deduplication and close(errCh) primitive are abstracted to errCloseCount |
\* | States (State) | State | internal/core/serverbase/state.go | - | - |
EXTENDS Naturals, FiniteSets

CONSTANTS Procs, Mutant, FixStartOrdering, FixTerminalCAS, FixStartGuard

States == {"Created", "Starting", "Running", "Stopping", "Stopped", "Failed"}
Terminal == {"Stopped", "Failed"}
Ops == {"Start", "Run", "Fail", "Stop", "Stopped", "Send"}

VARIABLES
    state,          \* Base.state (atomic.Int32)
    mu,             \* holder of Base.stateMu, or "none"
    ctxCreated,     \* TransitionToStarting stored ctx/cancel
    ctxCancelled,   \* the stored cancel func has been called
    errClosed,      \* Base.errClosed
    errCloseCount,  \* times close(errCh) ran
    sentAfterClose, \* an error was sent on a closed channel
    startedCloses,  \* times close(startedCh) ran
    startedByWinner,\* every close(startedCh) followed a winning Starting->Running CAS
    stopWon,        \* TransitionToStopping calls that returned true
    firstTerminal,  \* first terminal state reached, or "none"
    cancelledChangedOther, \* history: a cancelled Start changed a state other than Created
    op, pc, seen, cancelRead, cancelledStart

\* Variable groups for the UNCHANGED frames. Together with mu, stopWon, and
\* pc they partition the variables; scripts/formal.py checks that statically.
\* A group must never be listed as UNCHANGED by an action that assigns one of
\* its members: the frame would become a guard and silently disable the step.
lifeVars == <<state, firstTerminal, cancelledChangedOther>>
ctxVars == <<ctxCreated, ctxCancelled>>
errVars == <<errClosed, errCloseCount, sentAfterClose>>
startedVars == <<startedCloses, startedByWinner>>
callerVars == <<op, seen, cancelRead, cancelledStart>>

vars == <<lifeVars, ctxVars, errVars, startedVars, callerVars, mu, stopWon, pc>>

\* Record the first terminal state ever reached, so absorption can be checked.
Mark(s) == IF firstTerminal = "none" /\ s \in Terminal THEN s ELSE firstTerminal

Init ==
    /\ state = "Created"
    /\ mu = "none"
    /\ ctxCreated = FALSE /\ ctxCancelled = FALSE
    /\ errClosed = FALSE /\ errCloseCount = 0 /\ sentAfterClose = FALSE
    /\ startedCloses = 0 /\ startedByWinner = TRUE
    /\ stopWon = 0
    /\ firstTerminal = "none"
    /\ cancelledChangedOther = FALSE
    /\ op \in [Procs -> Ops]
    /\ pc = [p \in Procs |-> "begin"]
    /\ seen = [p \in Procs |-> "none"]
    /\ cancelRead = [p \in Procs |-> FALSE]
    /\ cancelledStart = [p \in Procs |-> FALSE]

Goto(p, l) == pc' = [pc EXCEPT ![p] = l]
Lock(p) == mu = "none" /\ mu' = p
Unlock(p) == mu = p /\ mu' = "none"
CloseErrLocked == \* closeErrChannelLocked: sync.Once + errClosed
    IF Mutant = "close_twice" \/ ~errClosed
    THEN /\ errClosed' = TRUE /\ errCloseCount' = errCloseCount + 1
    ELSE UNCHANGED <<errClosed, errCloseCount>>

(* --- TransitionToStarting --- *)
StartBegin(p) == op[p] = "Start" /\ pc[p] = "begin" /\
    \/ /\ ~FixStartGuard         \* pre-fix: ctx already cancelled -> TransitionToFailed in any state
       /\ Goto(p, "fail_lock")
       /\ op' = [op EXCEPT ![p] = "Fail"]
       /\ cancelledStart' = [cancelledStart EXCEPT ![p] = TRUE]
       /\ UNCHANGED <<lifeVars, mu, ctxVars, errVars, startedVars, stopWon, seen, cancelRead>>
    \/ /\ FixStartGuard          \* fix: ctx already cancelled -> lock, then one CAS from Created
       /\ Lock(p)
       /\ Goto(p, "start_cancel_cas")
       /\ UNCHANGED <<lifeVars, ctxVars, errVars, startedVars, stopWon, callerVars>>
    \/ /\ ~FixStartOrdering
       /\ IF state = "Created"
          THEN state' = "Starting" /\ Goto(p, "start_store")
          ELSE UNCHANGED state /\ Goto(p, "done")
       /\ UNCHANGED <<firstTerminal, cancelledChangedOther, mu, ctxVars, errVars, startedVars, stopWon, callerVars>>
    \/ /\ FixStartOrdering        \* fix: CAS and ctx store in one critical section
       /\ Lock(p)
       /\ IF state = "Created"
          THEN state' = "Starting" /\ ctxCreated' = TRUE /\ Goto(p, "start_unlock")
          ELSE UNCHANGED <<state, ctxCreated>> /\ Goto(p, "start_unlock")
       /\ UNCHANGED <<firstTerminal, cancelledChangedOther, ctxCancelled, errVars, startedVars, stopWon, callerVars>>

\* The cancelled branch's single CompareAndSwap(Created, Failed), still under
\* stateMu. The lock step before it lets a lock-free Stop move Created ->
\* Stopped in between; the CAS then loses and nothing changes. The Failed
\* bookkeeping (lastErr, sendErrorLocked, closeErrChannelLocked) follows in the
\* same critical section; no server context exists yet, so nothing is cancelled.
\* The history records a change from any state but Created, so the property
\* checks this step too; the cancel_cas_any_state mutant CASes from every
\* non-terminal state.
StartCancelCAS(p) == pc[p] = "start_cancel_cas" /\
    IF state = "Created" \/ (Mutant = "cancel_cas_any_state" /\ state \notin Terminal)
    THEN /\ state' = "Failed" /\ firstTerminal' = Mark("Failed") /\ CloseErrLocked
         /\ cancelledChangedOther' = (cancelledChangedOther \/ state /= "Created")
         /\ Goto(p, "start_unlock")
         /\ UNCHANGED <<mu, ctxVars, sentAfterClose, startedVars, stopWon, callerVars>>
    ELSE /\ Goto(p, "start_unlock")
         /\ UNCHANGED <<lifeVars, mu, ctxVars, errVars, startedVars, stopWon, callerVars>>

StartStore(p) == pc[p] = "start_store" /\ Lock(p) /\ ctxCreated' = TRUE /\ Goto(p, "start_unlock")
    /\ UNCHANGED <<lifeVars, ctxCancelled, errVars, startedVars, stopWon, callerVars>>
StartUnlock(p) == pc[p] = "start_unlock" /\ Unlock(p) /\ Goto(p, "done")
    /\ UNCHANGED <<lifeVars, ctxVars, errVars, startedVars, stopWon, callerVars>>

(* --- TransitionToRunning --- *)
RunCAS(p) == op[p] = "Run" /\ pc[p] = "begin" /\
    IF state = "Starting"
    THEN state' = "Running" /\ Goto(p, "run_close")
         /\ UNCHANGED <<firstTerminal, cancelledChangedOther, mu, ctxVars, errVars, startedVars, stopWon, callerVars>>
    ELSE IF Mutant = "close_started_unconditionally"
         THEN Goto(p, "run_close_loser")
              /\ UNCHANGED <<lifeVars, mu, ctxVars, errVars, startedVars, stopWon, callerVars>>
         ELSE Goto(p, "done")
              /\ UNCHANGED <<lifeVars, mu, ctxVars, errVars, startedVars, stopWon, callerVars>>
RunClose(p) == pc[p] = "run_close" /\ startedCloses' = startedCloses + 1 /\ Goto(p, "done")
    /\ UNCHANGED <<lifeVars, mu, ctxVars, errVars, startedByWinner, stopWon, callerVars>>
RunCloseLoser(p) == pc[p] = "run_close_loser" /\ startedCloses' = startedCloses + 1
    /\ startedByWinner' = FALSE /\ Goto(p, "done")
    /\ UNCHANGED <<lifeVars, mu, ctxVars, errVars, stopWon, callerVars>>

(* --- TransitionToFailed / TransitionToStopped: lock, read, store, close --- *)
TermBegin(p) == op[p] \in {"Fail", "Stopped"} /\ pc[p] \in {"begin", "fail_lock"} /\ Lock(p)
    /\ Goto(p, "term_read")
    /\ UNCHANGED <<lifeVars, ctxVars, errVars, startedVars, stopWon, callerVars>>
TermRead(p) == pc[p] = "term_read" /\ seen' = [seen EXCEPT ![p] = state]
    /\ cancelRead' = [cancelRead EXCEPT ![p] = ctxCreated]
    /\ Goto(p, IF state \in Terminal /\ Mutant /= "no_terminal_check" THEN "term_unlock" ELSE "term_store")
    /\ UNCHANGED <<lifeVars, mu, ctxVars, errVars, startedVars, stopWon, op, cancelledStart>>
TermStore(p) == pc[p] = "term_store" /\
    LET target == IF op[p] = "Fail" THEN "Failed" ELSE "Stopped" IN
    \* Without the fix, the Go code Stores unconditionally. The fix
    \* compare-and-swaps from the observed state and, if a lock-free CAS changed
    \* it meanwhile, re-reads it (still holding stateMu) and tries again.
    IF FixTerminalCAS /\ state /= seen[p]
    THEN Goto(p, "term_read")
         /\ UNCHANGED <<lifeVars, mu, ctxVars, errVars, startedVars, stopWon, callerVars>>
    ELSE /\ state' = target /\ firstTerminal' = Mark(target) /\ CloseErrLocked
         /\ cancelledChangedOther' = (cancelledChangedOther \/ (cancelledStart[p] /\ seen[p] /= "Created"))
         /\ Goto(p, "term_unlock")
         /\ UNCHANGED <<mu, ctxVars, sentAfterClose, startedVars, stopWon, callerVars>>
TermUnlock(p) == pc[p] = "term_unlock" /\ Unlock(p)
    /\ Goto(p, IF op[p] = "Fail" /\ seen[p] \notin Terminal THEN "term_cancel" ELSE "done")
    /\ UNCHANGED <<lifeVars, ctxVars, errVars, startedVars, stopWon, callerVars>>
TermCancel(p) == pc[p] = "term_cancel"
    /\ ctxCancelled' = (ctxCancelled \/ cancelRead[p]) /\ Goto(p, "done")
    /\ UNCHANGED <<lifeVars, mu, ctxCreated, errVars, startedVars, stopWon, callerVars>>

(* --- TransitionToStopping: lock-free CAS retry loop --- *)
StopRead(p) == op[p] = "Stop" /\ pc[p] = "begin"
    /\ seen' = [seen EXCEPT ![p] = state]
    /\ Goto(p, CASE state = "Created" -> "stop_cas_created"
                 [] state \in {"Starting", "Running"} -> "stop_cas"
                 [] OTHER -> "done")
    /\ UNCHANGED <<lifeVars, mu, ctxVars, errVars, startedVars, stopWon, op, cancelRead, cancelledStart>>
StopCASCreated(p) == pc[p] = "stop_cas_created" /\
    IF state = seen[p]
    THEN state' = "Stopped" /\ firstTerminal' = Mark("Stopped") /\ Goto(p, "stop_close_lock")
         /\ UNCHANGED <<cancelledChangedOther, mu, ctxVars, errVars, startedVars, stopWon, callerVars>>
    ELSE Goto(p, "begin")
         /\ UNCHANGED <<lifeVars, mu, ctxVars, errVars, startedVars, stopWon, callerVars>>
\* With F2 fixed only one caller wins a terminal transition, so sync.Once is
\* defense in depth: the close_twice mutant models a path that closes twice
\* without it (for example CloseErrChannel plus a duplicated deferred close).
StopCloseLock(p) == pc[p] = "stop_close_lock" /\ Lock(p) /\ Goto(p, "stop_close_unlock")
    /\ (IF Mutant = "close_twice"
        THEN errClosed' = TRUE /\ errCloseCount' = errCloseCount + 2
        ELSE CloseErrLocked)
    /\ UNCHANGED <<lifeVars, ctxVars, sentAfterClose, startedVars, stopWon, callerVars>>
StopCloseUnlock(p) == pc[p] = "stop_close_unlock" /\ Unlock(p) /\ Goto(p, "done")
    /\ UNCHANGED <<lifeVars, ctxVars, errVars, startedVars, stopWon, callerVars>>
StopCAS(p) == pc[p] = "stop_cas" /\
    IF state = seen[p]
    THEN state' = "Stopping" /\ stopWon' = stopWon + 1 /\ Goto(p, "stop_read_cancel")
         /\ UNCHANGED <<firstTerminal, cancelledChangedOther, mu, ctxVars, errVars, startedVars, callerVars>>
    ELSE Goto(p, "begin")
         /\ UNCHANGED <<lifeVars, mu, ctxVars, errVars, startedVars, stopWon, callerVars>>
StopReadCancel(p) == pc[p] = "stop_read_cancel" /\ Lock(p)
    /\ cancelRead' = [cancelRead EXCEPT ![p] = ctxCreated] /\ Goto(p, "stop_unlock")
    /\ UNCHANGED <<lifeVars, ctxVars, errVars, startedVars, stopWon, op, seen, cancelledStart>>
StopUnlock(p) == pc[p] = "stop_unlock" /\ Unlock(p) /\ Goto(p, "stop_cancel")
    /\ UNCHANGED <<lifeVars, ctxVars, errVars, startedVars, stopWon, callerVars>>
StopCancel(p) == pc[p] = "stop_cancel"
    /\ ctxCancelled' = (ctxCancelled \/ (cancelRead[p] /\ Mutant /= "stop_skips_cancel")) /\ Goto(p, "done")
    /\ UNCHANGED <<lifeVars, mu, ctxCreated, errVars, startedVars, stopWon, callerVars>>

(* --- SendError: under stateMu, skipped once the channel is closed --- *)
SendError(p) == op[p] = "Send" /\ pc[p] = "begin" /\ Lock(p)
    /\ sentAfterClose' = (sentAfterClose \/ (errClosed /\ Mutant = "send_without_check"))
    /\ Goto(p, "send_unlock")
    /\ UNCHANGED <<lifeVars, ctxVars, errClosed, errCloseCount, startedVars, stopWon, callerVars>>
SendUnlock(p) == pc[p] = "send_unlock" /\ Unlock(p) /\ Goto(p, "done")
    /\ UNCHANGED <<lifeVars, ctxVars, errVars, startedVars, stopWon, callerVars>>

Quiescent == \A p \in Procs : pc[p] = "done"

\* Explicit terminal stuttering, so deadlock checking stays on.
Finished == Quiescent /\ UNCHANGED vars

Next ==
    \/ \E p \in Procs :
        \/ StartBegin(p) \/ StartCancelCAS(p) \/ StartStore(p) \/ StartUnlock(p)
        \/ RunCAS(p) \/ RunClose(p) \/ RunCloseLoser(p)
        \/ TermBegin(p) \/ TermRead(p) \/ TermStore(p) \/ TermUnlock(p) \/ TermCancel(p)
        \/ StopRead(p) \/ StopCASCreated(p) \/ StopCloseLock(p) \/ StopCloseUnlock(p)
        \/ StopCAS(p) \/ StopReadCancel(p) \/ StopUnlock(p) \/ StopCancel(p)
        \/ SendError(p) \/ SendUnlock(p)
    \/ Finished

Spec == Init /\ [][Next]_vars

(* --- Safety properties --- *)
TypeOK == state \in States /\ mu \in Procs \cup {"none"}
ErrClosedAtMostOnce == errCloseCount <= 1
NoSendAfterClose == ~sentAfterClose
StartedClosedByWinner == startedCloses <= 1 /\ startedByWinner
\* F2: once terminal, the state must never change.
TerminalAbsorbing == firstTerminal /= "none" => state = firstTerminal
\* F1: after every caller returned and a stopper won, the server context is cancelled.
StopCancelsContext == (Quiescent /\ stopWon > 0 /\ ctxCreated) => ctxCancelled
\* Decision 120: a Start whose context is already cancelled changes only a
\* Created server; on any other state it returns an error and changes nothing.
CancelledStartChangesOnlyCreated == ~cancelledChangedOther

(* --- Witnesses: each must be violated, proving the situation is reachable --- *)
WitnessNoConcurrentStop == ~(\A p \in Procs : op[p] = "Stop" /\ pc[p] /= "begin")
WitnessNeverRunning == state /= "Running"
WitnessNeverStartedClosed == startedCloses = 0
\* A cancelled Start reaches its CAS on a server that is no longer Created.
WitnessCancelledStartOnlyOnCreated == ~(\E p \in Procs : pc[p] = "start_cancel_cas" /\ state /= "Created")
=============================================================================
