\* SPDX-License-Identifier: MPL-2.0
----------------------- MODULE TUIServerLifecycleTrace -----------------------
(*
  Trace validation for TUIServerLifecycle. Traces are recorded from real
  tuiserver.Server instances over loopback HTTP coupled with real
  tui.interactiveModel state transitions. Every step that changes the flat
  projection Proj must match the next recorded state.
*)
EXTENDS TUIServerLifecycle, TUIServerLifecycleTraces

CONSTANTS TraceSet, TraceIndex

VARIABLE i

INSTANCE TraceBase

H1 == CHOOSE h \in HTTPCallers : TRUE
H2 == CHOOSE h \in HTTPCallers \ {H1} : TRUE

Proj == [
    srvState |-> srvState,
    tornDown |-> tornDown,
    listenersOpen |-> listenersOpen,
    shutdownSignaled |-> shutdownSignaled,
    reqChClosed |-> reqChClosed,
    modelState |-> modelState,
    pendingResp |-> pendingResp,
    http1 |-> httpPC[H1],
    http2 |-> httpPC[H2]
]

PendingMicroStep ==
    \/ startPC' = "bound"
    \/ \E c \in StopCallers :
           \/ (stopPC[c] /= "signaled" /\ stopPC'[c] = "signaled")
           \/ (stopPC[c] /= "waiting_wg" /\ stopPC'[c] = "waiting_wg" /\ ~reqChClosed')
    \/ (servePC /= "err_draining" /\ servePC' = "err_draining")

TraceInit == Init /\ TraceStart(Proj)

TraceNext ==
    /\ Next
    /\ TraceAdvanceAt(Proj' /= Proj /\ ~PendingMicroStep, Proj')

TraceSpec == TraceInit /\ [][TraceNext]_<<vars, i>>
=============================================================================
