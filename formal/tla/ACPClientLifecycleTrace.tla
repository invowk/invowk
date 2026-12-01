\* SPDX-License-Identifier: MPL-2.0
----------------------- MODULE ACPClientLifecycleTrace -----------------------
(*
  Trace validation for ACPClientLifecycle. Traces are recorded from the real
  acpclient.RunPrompt driving a fake ACP agent over an in-process stdio pipe
  seam. Every model step that changes the flat projection Proj must produce the
  next record.
*)
EXTENDS ACPClientLifecycle, ACPClientLifecycleTraces

CONSTANTS TraceSet, TraceIndex

VARIABLE i

INSTANCE TraceBase

Proj == [
    phase |-> phase,
    outcome |-> outcome,
    termPolicy |-> termPolicy,
    advertisedTerminal |-> advertisedTerminal,
    agentSupportsClose |-> agentSupportsClose,
    cancelSent |-> cancelSent,
    closeSessionSent |-> closeSessionSent,
    processRunning |-> processRunning,
    stdinClosed |-> stdinClosed,
    admittedUnauthorized |-> admittedUnauthorized
]

TraceInit == Init /\ TraceStart(Proj)

TraceNext == Next /\ TraceAdvanceOnChange(Proj, Proj')

TraceSpec == TraceInit /\ [][TraceNext]_<<vars, i>>
=============================================================================
