\* SPDX-License-Identifier: MPL-2.0
----------------------- MODULE PersistentContainerTrace -----------------------
(*
  Trace validation for PersistentContainer. Traces are recorded from the real
  ContainerRuntime driven against an in-process fake container.Engine seam.
  Every model step that changes the flat projection Proj must produce the next
  record.
*)
EXTENDS PersistentContainer, PersistentContainerTraces

CONSTANTS TraceSet, TraceIndex

VARIABLE i

INSTANCE TraceBase

P1 == CHOOSE p \in Procs : TRUE
P2 == CHOOSE p \in Procs \ {P1} : TRUE
LockStr == IF lock = P1 THEN "p1" ELSE IF lock = P2 THEN "p2" ELSE "none"

Proj == [cState |-> cState, cKind |-> cKind, cHash |-> cHash, lock |-> LockStr,
         p1_src |-> nameSource[P1], p1_create |-> createIfMissing[P1], p1_want |-> wantHash[P1],
         p1_pc |-> pc[P1], p1_outcome |-> outcome[P1],
         p2_src |-> nameSource[P2], p2_create |-> createIfMissing[P2], p2_want |-> wantHash[P2],
         p2_pc |-> pc[P2], p2_outcome |-> outcome[P2]]

TraceInit == Init /\ TraceStart(Proj)

TraceNext == Next /\ TraceAdvanceOnChange(Proj, Proj')

TraceSpec == TraceInit /\ [][TraceNext]_<<vars, i>>
=============================================================================
