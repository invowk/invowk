\* SPDX-License-Identifier: MPL-2.0
---------------------- MODULE ConcurrentModuleEditsTrace ----------------------
(*
  Trace validation for ConcurrentModuleEdits. Traces are recorded from real
  modulesync.Resolver and agentcmd write operations under EditLocks. Every
  settled state change of Proj must match the next recorded state.
*)
EXTENDS ConcurrentModuleEdits, ConcurrentModuleEditsTraces

CONSTANTS TraceSet, TraceIndex

VARIABLE i

INSTANCE TraceBase

HoldName(l) == l[1]
HoldSet(hs) == {HoldName(l) : l \in hs}

Proj == [
    scen |-> scen,
    modA |-> mod[PA],
    lockA |-> LockKeys(PA),
    p1_res |-> result[P1],
    p1_holds |-> HoldSet(holds[P1]),
    p2_res |-> result[P2],
    p2_holds |-> HoldSet(holds[P2]),
    torn |-> (torn /= {}),
    stale |-> (staleVendor /= {})
]

Settled ==
    /\ Proj' /= TraceRecord[i]
    /\ ~\E p \in Procs :
           /\ pc'[p] /= pc[p]
           /\ pc'[p] <= Len(Program(p))
           /\ Program(p)[pc'[p]].op \in {"ReadMod", "WriteMod", "Restore"}
           /\ Plan(p).kind \in {"add", "remove"}

TraceInit == Init /\ TraceStart(Proj)

TraceNext == Next /\ TraceAdvanceAt(Settled, Proj')

TraceSpec == TraceInit /\ [][TraceNext]_<<vars, i>>
=============================================================================
