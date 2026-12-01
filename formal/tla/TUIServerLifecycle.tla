\* SPDX-License-Identifier: MPL-2.0
------------------------- MODULE TUIServerLifecycle -------------------------
(*
  Coupled lifecycle of internal/tuiserver.Server (Start, Stop, bindAll,
  serveListeners, serveListener, failStart, teardown, handleTUI,
  closeRequestChannel) and internal/tui.interactiveModel (stateExecuting,
  stateTUI, stateCompleted, doneMsg, handleTUIComponentRequest,
  handleTUIComponentDone).

  Base constants mirror the fixed code (`Mutant = "none"`), including the
  Wave 0 server synchronization fixes (srvMu around AddGoroutine/TransitionToRunning,
  stopMu around Stop/failStart, requestChMu.RLock around requestCh send,
  closeRequestChannel strictly after WaitForShutdown / serve drain) and the
  interactiveModel completion-stall fix (cancelComponentResponse on doneMsg
  and stateCompleted/quitting). Pre-fix behaviors are preserved as explicit
  `mutantPreFix*` regression mutants.
*)
\* Correspondence (checked by `scripts/formal.py correspondence`):
\*
\* | model element | Go symbol | file | binding | abstraction |
\* |---|---|---|---|---|
\* | StartBind | Server.Start | internal/tuiserver/server.go | TestTUIServerLifecycle_ConcurrentStartStopBinding, TestServerConcurrentStartStop, TestServerUnbindableSecondAddressFails | bindAll retry loop, TCP ephemeral port selection, error propagation, and failStart cause forwarding abstracted to single bind step |
\* | StartPublish | Server.serveListeners | internal/tuiserver/server.go | TestTUIServerLifecycle_ConcurrentStartStopBinding, TestServerConcurrentStartStop, TestServerStopDuringStartDoesNotBlock | multiple listeners abstracted to single listener flag and serve goroutine; port assignment, goroutine/WaitGroup scheduling, listener cleanup, and failStart error forwarding are outside the model |
\* | ServeLoop | Server.serveListener | internal/tuiserver/server.go | TestTUIServerLifecycle_ServeErrorBinding, TestServerServeErrorDrainsHandlersBeforeClosingRequestChannel, TestServerConcurrentStartStop | net/http Serve loop abstracted to active/error/exit steps; error wrapping, activeServe decrement condition, HTTP server Shutdown fallback, and context cancellation are outside the model |
\* | FailStart | Server.failStart | internal/tuiserver/server.go | TestTUIServerLifecycle_ConcurrentStartStopBinding, TestServerUnbindableSecondAddressFails | cause error wrapping, teardown error handling, errors.Join return, and recorded-error selection are outside the model |
\* | StopTeardown | Server.Stop | internal/tuiserver/server.go | TestTUIServerLifecycle_ConcurrentStartStopBinding, TestServerConcurrentDoubleStopDuringInFlightTUIRequest | two concurrent Stop callers modeled; ListenAddrs/Port/URL helpers, transition guard, teardown/WaitForShutdown/closeRequestChannel ordering, defer unlock timing, and error propagation are outside the model |
\* | Teardown | Server.teardown | internal/tuiserver/server.go | TestTUIServerLifecycle_ConcurrentStartStopBinding, TestServerStopDuringStartDoesNotBlock | http.Server.Shutdown timeout fallback to Close abstracted to handler drain; tornDown state update, HTTP server close, and listener cleanup are outside the model |
\* | CloseRequestCh | Server.closeRequestChannel | internal/tuiserver/server.go | TestTUIServerLifecycle_ServeErrorBinding, TestServerConcurrentDoubleStopDuringInFlightTUIRequest | sync.Once deduplication abstracted to reqChClosed boolean; requestChClosed flag and mutex unlock are outside the model |
\* | HandleTUIBegin | Server.handleTUI | internal/tuiserver/server.go | TestTUIServerLifecycle_SingleRenderAndShutdownBinding, TestServerConcurrentDoubleStopDuringInFlightTUIRequest, TestServerMethodNotAllowed, TestServerUnknownComponent, TestServerInvalidJSON | token middleware, body read / JSON unmarshalling, request field forwarding, HTTP response encoding, and context/shutdown select error paths are outside the model |
\* | ModelUpdate | interactiveModel.Update | internal/tui/interactive_model.go | TestTUIServerLifecycle_InteractiveCompletionBinding, TestInteractiveModel_CompletionAbortsActiveOverlay, TestInteractiveModel_Update_WindowSizeMsg_InitializesViewport, TestInteractiveModel_Update_WindowSizeMsg_ResizesExistingViewport, TestInteractiveModel_Update_KeyMsg_QuitKeys, TestInteractiveModel_ChildQuitBecomesCompletion | PTY output buffering, ansiBuf flushing, paste forwarding, viewport rebuild, completion view rendering, alt-screen recovery, and Bubble Tea model/cmd return plumbing are outside the model |
\* | ModelRequest | interactiveModel.handleTUIComponentRequest | internal/tui/interactive_model.go | TestTUIServerLifecycle_InteractiveCompletionBinding, TestInteractiveModel_CompletedRejectsLateRequest, TestInteractiveModel_HandleTUIComponentRequest_InvalidOptions, TestInteractiveModel_HandleTUIComponentRequest_ValidDispatch, TestInteractiveModel_HandleStyledTextRequest | modal sizing, styled-text synchronous fast-path, and error reply on invalid component options are outside the model |
\* | ModelDone | interactiveModel.handleTUIComponentDone | internal/tui/interactive_model.go | TestTUIServerLifecycle_InteractiveCompletionBinding, TestInteractiveModel_ComponentCompletion, TestInteractiveModel_ChildQuitBecomesCompletion | result/error/cancelled payload fields, alt-screen clearing, and error-to-result conversion abstracted to respReady |
\* | CancelResp | cancelComponentResponse | internal/tui/interactive_model.go | TestTUIServerLifecycle_InteractiveCompletionBinding, TestInteractiveModel_CompletionAbortsActiveOverlay, TestInteractiveModel_CompletedRejectsLateRequest | buffered vs goroutine send and select non-blocking send abstracted to respReady |
\* | Spec | Server.RequestChannel | internal/tuiserver/server.go | TestTUIServerLifecycle_SingleRenderAndShutdownBinding, TestTUIServerLifecycle_TraceHarness | trace harness drives real tuiserver.Server over loopback HTTP + real interactiveModel |
EXTENDS Naturals, FiniteSets

CONSTANTS StopCallers, HTTPCallers, Mutant

ASSUME Cardinality(StopCallers) = 2 /\ Cardinality(HTTPCallers) = 2
Mutants == {
    "none",
    "pre_fix_wg_before_running",
    "pre_fix_close_before_drain",
    "pre_fix_send_without_rlock",
    "pre_fix_leak_listener",
    "pre_fix_done_drops_respch",
    "pre_fix_completed_stalls_tui",
    "skip_render_mutex"
}
ASSUME Mutant \in Mutants

ServerStates == {"Created", "Starting", "Running", "Stopping", "Stopped", "Failed"}
ModelStates == {"executing", "tui", "completed"}
StartPCs == {"idle", "bound", "fail_start", "done"}
StopPCs == {"idle", "signaled", "waiting_wg", "done"}
ServePCs == {"idle", "serving", "err_draining", "done"}
HTTPPCs == {"idle", "sending", "waiting_resp", "done"}

VARIABLES
    srvState,           \* tuiserver.Server base state
    tornDown,           \* Server.tornDown (under srvMu)
    stopLock,           \* Server.stopMu holder ("none" | StopCallers)
    listenersOpen,      \* whether bound listeners are currently open
    wgCount,            \* base WaitGroup counter (0..1)
    wgWaiting,          \* whether WaitForShutdown is currently waiting
    shutdownSignaled,   \* Server.shutdownCh closed
    reqChClosed,        \* Server.requestChClosed
    reqMuReaders,       \* active Server.requestChMu.RLock holders (0..2)
    renderLock,         \* Server.mu holder ("none" | HTTPCallers)
    activeRenders,      \* number of concurrent TUI renders holding renderLock or active
    modelState,         \* interactiveModel.state
    pendingResp,        \* interactiveModel.componentDoneCh != nil
    completedReached,   \* history: interactiveModel reached stateCompleted
    respReady,          \* response sent on active component responseCh
    startPC,            \* Start() program counter
    stopPC,             \* per-Stop-caller PC
    servePC,            \* serveListener goroutine PC
    httpPC,             \* per-HTTP-handler PC
    sendOnClosedCh,     \* history: handleTUI sent on closed requestCh
    wgRace              \* history: WaitGroup Add ran concurrently with WaitForShutdown

srvVars == <<srvState, tornDown, stopLock, listenersOpen, wgCount, wgWaiting,
             shutdownSignaled, reqChClosed, reqMuReaders, renderLock, activeRenders>>
modelVars == <<modelState, pendingResp, completedReached, respReady>>
pcVars == <<startPC, stopPC, servePC, httpPC>>
histVars == <<sendOnClosedCh, wgRace>>
vars == <<srvVars, modelVars, pcVars, histVars>>

Init ==
    /\ srvState = "Created"
    /\ tornDown = FALSE
    /\ stopLock = "none"
    /\ listenersOpen = FALSE
    /\ wgCount = 0
    /\ wgWaiting = FALSE
    /\ shutdownSignaled = FALSE
    /\ reqChClosed = FALSE
    /\ reqMuReaders = 0
    /\ renderLock = "none"
    /\ activeRenders = 0
    /\ modelState = "executing"
    /\ pendingResp = FALSE
    /\ completedReached = FALSE
    /\ respReady = FALSE
    /\ startPC = "idle"
    /\ stopPC = [c \in StopCallers |-> "idle"]
    /\ servePC = "idle"
    /\ httpPC = [h \in HTTPCallers |-> "idle"]
    /\ sendOnClosedCh = FALSE
    /\ wgRace = FALSE

CancelResp == respReady' = TRUE

\* --- Server.Start ---
StartBind ==
    /\ startPC = "idle" /\ srvState = "Created"
    /\ \/ \* Caller ctx cancelled before TransitionToStarting: Created -> Failed directly.
          /\ srvState' = "Failed"
          /\ startPC' = "done"
          /\ UNCHANGED <<tornDown, stopLock, listenersOpen, wgCount, wgWaiting, shutdownSignaled, reqChClosed,
                         reqMuReaders, renderLock, activeRenders, modelVars, stopPC, servePC, httpPC, histVars>>
       \/ /\ srvState' = "Starting"
          /\ \E ok \in BOOLEAN :
               IF ok
               THEN /\ listenersOpen' = TRUE
                    /\ startPC' = "bound"
               ELSE /\ listenersOpen' = FALSE
                    /\ startPC' = "fail_start"
          /\ UNCHANGED <<tornDown, stopLock, wgCount, wgWaiting, shutdownSignaled, reqChClosed,
                         reqMuReaders, renderLock, activeRenders, modelVars, stopPC, servePC, httpPC, histVars>>

StartPublish ==
    /\ startPC = "bound"
    /\ IF Mutant = "pre_fix_wg_before_running"
       THEN \* Pre-fix Wave 0 defect: TransitionToRunning before AddGoroutine / without tornDown guard.
            /\ IF srvState = "Starting" THEN srvState' = "Running" ELSE UNCHANGED srvState
            /\ wgRace' = (wgRace \/ wgWaiting)
            /\ wgCount' = wgCount + 1
            /\ servePC' = "serving"
            /\ startPC' = "done"
            /\ UNCHANGED <<tornDown, stopLock, listenersOpen, wgWaiting, shutdownSignaled, reqChClosed,
                           reqMuReaders, renderLock, activeRenders, modelVars, stopPC, httpPC, sendOnClosedCh>>
       ELSE IF (tornDown \/ srvState /= "Starting") /\ Mutant /= "pre_fix_leak_listener"
            THEN /\ listenersOpen' = FALSE
                 /\ startPC' = "fail_start"
                 /\ UNCHANGED <<srvState, tornDown, stopLock, wgCount, wgWaiting, shutdownSignaled, reqChClosed,
                                reqMuReaders, renderLock, activeRenders, modelVars, stopPC, servePC, httpPC, histVars>>
            ELSE IF (tornDown \/ srvState /= "Starting") /\ Mutant = "pre_fix_leak_listener"
            THEN \* Pre-fix defect: fails to close bound listeners when tornDown raced before publish.
                 /\ startPC' = "fail_start"
                 /\ UNCHANGED <<srvState, tornDown, stopLock, listenersOpen, wgCount, wgWaiting, shutdownSignaled, reqChClosed,
                                reqMuReaders, renderLock, activeRenders, modelVars, stopPC, servePC, httpPC, histVars>>
            ELSE /\ wgRace' = (wgRace \/ wgWaiting)
                 /\ wgCount' = wgCount + 1
                 /\ srvState' = "Running"
                 /\ servePC' = "serving"
                 /\ startPC' = "done"
                 /\ UNCHANGED <<tornDown, stopLock, listenersOpen, wgWaiting, shutdownSignaled, reqChClosed,
                                reqMuReaders, renderLock, activeRenders, modelVars, stopPC, httpPC, sendOnClosedCh>>

FailStart ==
    /\ startPC = "fail_start"
    /\ stopLock = "none"
    /\ wgCount = 0
    /\ srvState' = IF srvState \in {"Stopped", "Failed"} THEN srvState ELSE "Failed"
    /\ tornDown' = TRUE
    /\ listenersOpen' = IF Mutant = "pre_fix_leak_listener" THEN listenersOpen ELSE FALSE
    /\ reqChClosed' = TRUE
    /\ startPC' = "done"
    /\ UNCHANGED <<stopLock, wgCount, wgWaiting, shutdownSignaled, reqMuReaders, renderLock, activeRenders,
                   modelVars, stopPC, servePC, httpPC, histVars>>

\* --- Server.serveListener ---
ServeLoop ==
    /\ servePC = "serving"
    /\ \/ /\ tornDown
          /\ servePC' = "done"
          /\ wgCount' = wgCount - 1
          /\ UNCHANGED <<srvState, tornDown, stopLock, listenersOpen, wgWaiting, shutdownSignaled, reqChClosed,
                         reqMuReaders, renderLock, activeRenders, modelVars, startPC, stopPC, httpPC, histVars>>
       \/ /\ ~tornDown /\ srvState = "Running"
          /\ shutdownSignaled' = TRUE
          /\ srvState' = "Failed"
          /\ servePC' = "err_draining"
          /\ UNCHANGED <<tornDown, stopLock, listenersOpen, wgCount, wgWaiting, reqChClosed,
                         reqMuReaders, renderLock, activeRenders, modelVars, startPC, stopPC, httpPC, histVars>>

ServeExit ==
    /\ servePC = "err_draining"
    /\ IF Mutant = "pre_fix_close_before_drain"
       THEN \* Pre-fix Wave 0 defect: closes requestCh while HTTP handler may still be sending.
            /\ reqChClosed' = TRUE
            /\ wgCount' = wgCount - 1
            /\ servePC' = "done"
            /\ UNCHANGED <<srvState, tornDown, stopLock, listenersOpen, wgWaiting, shutdownSignaled,
                           reqMuReaders, renderLock, activeRenders, modelVars, startPC, stopPC, httpPC, histVars>>
       ELSE /\ reqMuReaders = 0
            /\ IF Mutant /= "pre_fix_send_without_rlock"
               THEN \A h \in HTTPCallers : httpPC[h] \in {"idle", "done"}
               ELSE TRUE
            /\ reqChClosed' = TRUE
            /\ wgCount' = wgCount - 1
            /\ servePC' = "done"
            /\ UNCHANGED <<srvState, tornDown, stopLock, listenersOpen, wgWaiting, shutdownSignaled,
                           reqMuReaders, renderLock, activeRenders, modelVars, startPC, stopPC, httpPC, histVars>>

\* --- Server.Stop / Server.teardown ---
StopSignal(c) ==
    /\ stopPC[c] = "idle"
    /\ shutdownSignaled' = TRUE
    /\ stopPC' = [stopPC EXCEPT ![c] = "signaled"]
    /\ UNCHANGED <<srvState, tornDown, stopLock, listenersOpen, wgCount, wgWaiting, reqChClosed,
                   reqMuReaders, renderLock, activeRenders, modelVars, startPC, servePC, httpPC, histVars>>

Teardown(c) ==
    /\ stopPC[c] = "signaled"
    /\ stopLock = "none"
    /\ stopLock' = c
    /\ srvState' = CASE srvState = "Created" -> "Stopped"
                     [] srvState \in {"Starting", "Running"} -> "Stopping"
                     [] OTHER -> srvState
    /\ tornDown' = TRUE
    /\ listenersOpen' = IF Mutant = "pre_fix_leak_listener" /\ startPC = "bound" THEN listenersOpen ELSE FALSE
    /\ stopPC' = [stopPC EXCEPT ![c] = "waiting_wg"]
    /\ UNCHANGED <<wgCount, wgWaiting, shutdownSignaled, reqChClosed, reqMuReaders, renderLock, activeRenders,
                   modelVars, startPC, servePC, httpPC, histVars>>

StopTeardown(c) == Teardown(c)

WaitForWG(c) ==
    /\ stopPC[c] = "waiting_wg"
    /\ stopLock = c
    /\ ~wgWaiting
    /\ wgWaiting' = TRUE
    /\ UNCHANGED <<srvState, tornDown, stopLock, listenersOpen, wgCount, shutdownSignaled, reqChClosed,
                   reqMuReaders, renderLock, activeRenders, modelVars, startPC, stopPC, servePC, httpPC, histVars>>

CloseRequestCh(c) ==
    /\ stopPC[c] = "waiting_wg"
    /\ stopLock = c
    /\ IF Mutant = "pre_fix_close_before_drain"
       THEN /\ reqChClosed' = TRUE
            /\ stopLock' = "none"
            /\ srvState' = IF srvState = "Stopping" THEN "Stopped" ELSE srvState
            /\ stopPC' = [stopPC EXCEPT ![c] = "done"]
            /\ UNCHANGED <<tornDown, listenersOpen, wgCount, wgWaiting, shutdownSignaled, reqMuReaders,
                           renderLock, activeRenders, modelVars, startPC, servePC, httpPC, histVars>>
       ELSE /\ wgCount = 0
            /\ reqMuReaders = 0
            /\ IF Mutant /= "pre_fix_send_without_rlock"
               THEN \A h \in HTTPCallers : httpPC[h] \in {"idle", "done"}
               ELSE TRUE
            /\ wgWaiting' = FALSE
            /\ srvState' = IF srvState = "Stopping" THEN "Stopped" ELSE srvState
            /\ reqChClosed' = TRUE
            /\ stopLock' = "none"
            /\ stopPC' = [stopPC EXCEPT ![c] = "done"]
            /\ UNCHANGED <<tornDown, listenersOpen, wgCount, shutdownSignaled, reqMuReaders,
                           renderLock, activeRenders, modelVars, startPC, servePC, httpPC, histVars>>

\* --- Server.handleTUI + interactiveModel.handleTUIComponentRequest ---
HandleTUIBegin(h) ==
    /\ httpPC[h] = "idle"
    /\ srvState = "Running"
    /\ ~shutdownSignaled
    /\ (Mutant = "skip_render_mutex" \/ renderLock = "none")
    /\ renderLock' = h
    /\ activeRenders' = activeRenders + 1
    /\ IF Mutant = "pre_fix_send_without_rlock"
       THEN /\ httpPC' = [httpPC EXCEPT ![h] = "sending"]
            /\ UNCHANGED reqMuReaders
       ELSE /\ ~reqChClosed
            /\ reqMuReaders' = reqMuReaders + 1
            /\ httpPC' = [httpPC EXCEPT ![h] = "sending"]
    /\ UNCHANGED <<srvState, tornDown, stopLock, listenersOpen, wgCount, wgWaiting, shutdownSignaled,
                   reqChClosed, modelVars, startPC, stopPC, servePC, histVars>>

ModelRequest ==
    CASE modelState = "executing" ->
           /\ modelState' = "tui"
           /\ pendingResp' = TRUE
           /\ respReady' = FALSE
           /\ UNCHANGED <<completedReached>>
      [] modelState = "completed" ->
           IF Mutant = "pre_fix_completed_stalls_tui"
           THEN /\ modelState' = "tui"
                /\ pendingResp' = TRUE
                /\ respReady' = FALSE
                /\ UNCHANGED <<completedReached>>
           ELSE /\ CancelResp
                /\ UNCHANGED <<modelState, pendingResp, completedReached>>
      [] OTHER ->
           UNCHANGED <<modelVars>>

HandleTUISend(h) ==
    /\ httpPC[h] = "sending"
    /\ \/ /\ reqChClosed
          /\ sendOnClosedCh' = TRUE
          /\ reqMuReaders' = IF reqMuReaders > 0 THEN reqMuReaders - 1 ELSE 0
          /\ renderLock' = IF renderLock = h THEN "none" ELSE renderLock
          /\ activeRenders' = activeRenders - 1
          /\ httpPC' = [httpPC EXCEPT ![h] = "done"]
          /\ UNCHANGED <<srvState, tornDown, stopLock, listenersOpen, wgCount, wgWaiting, shutdownSignaled,
                         reqChClosed, modelVars, startPC, stopPC, servePC, wgRace>>
       \/ /\ ~reqChClosed /\ shutdownSignaled
          /\ reqMuReaders' = IF reqMuReaders > 0 THEN reqMuReaders - 1 ELSE 0
          /\ renderLock' = IF renderLock = h THEN "none" ELSE renderLock
          /\ activeRenders' = activeRenders - 1
          /\ httpPC' = [httpPC EXCEPT ![h] = "done"]
          /\ UNCHANGED <<srvState, tornDown, stopLock, listenersOpen, wgCount, wgWaiting, shutdownSignaled,
                         reqChClosed, modelVars, startPC, stopPC, servePC, histVars>>
       \/ /\ ~reqChClosed /\ ~shutdownSignaled
          /\ reqMuReaders' = IF reqMuReaders > 0 THEN reqMuReaders - 1 ELSE 0
          /\ httpPC' = [httpPC EXCEPT ![h] = "waiting_resp"]
          /\ ModelRequest
          /\ UNCHANGED <<srvState, tornDown, stopLock, listenersOpen, wgCount, wgWaiting, shutdownSignaled,
                         reqChClosed, renderLock, activeRenders, startPC, stopPC, servePC, histVars>>

HandleTUIWait(h) ==
    /\ httpPC[h] = "waiting_resp"
    /\ (respReady \/ shutdownSignaled)
    /\ respReady' = FALSE
    /\ renderLock' = IF renderLock = h THEN "none" ELSE renderLock
    /\ activeRenders' = activeRenders - 1
    /\ httpPC' = [httpPC EXCEPT ![h] = "done"]
    /\ UNCHANGED <<srvState, tornDown, stopLock, listenersOpen, wgCount, wgWaiting, shutdownSignaled,
                   reqChClosed, reqMuReaders, modelState, pendingResp, completedReached,
                   startPC, stopPC, servePC, histVars>>

\* --- interactiveModel.Update / handleTUIComponentDone / doneMsg ---
ModelDone ==
    /\ modelState = "tui"
    /\ pendingResp
    /\ modelState' = "executing"
    /\ pendingResp' = FALSE
    /\ respReady' = TRUE
    /\ UNCHANGED <<srvVars, completedReached, pcVars, histVars>>

ModelUpdate ==
    /\ modelState \in {"executing", "tui"}
    /\ modelState' = "completed"
    /\ completedReached' = TRUE
    /\ IF pendingResp
       THEN /\ pendingResp' = FALSE
            /\ IF Mutant = "pre_fix_done_drops_respch" THEN UNCHANGED respReady ELSE CancelResp
       ELSE UNCHANGED <<pendingResp, respReady>>
    /\ UNCHANGED <<srvVars, pcVars, histVars>>

Quiescent ==
    /\ startPC \in {"idle", "done"}
    /\ \A c \in StopCallers : stopPC[c] = "done"
    /\ servePC \in {"idle", "done"}
    /\ \A h \in HTTPCallers : httpPC[h] \in {"idle", "done"}

Terminated == Quiescent /\ UNCHANGED vars

Next ==
    \/ StartBind \/ StartPublish \/ FailStart
    \/ ServeLoop \/ ServeExit
    \/ \E c \in StopCallers : StopSignal(c) \/ StopTeardown(c) \/ WaitForWG(c) \/ CloseRequestCh(c)
    \/ \E h \in HTTPCallers : HandleTUIBegin(h) \/ HandleTUISend(h) \/ HandleTUIWait(h)
    \/ ModelDone \/ ModelUpdate
    \/ Terminated

Spec == Init /\ [][Next]_vars

(* --- Safety properties --- *)
TypeOK ==
    /\ srvState \in ServerStates
    /\ modelState \in ModelStates
    /\ stopLock \in {"none"} \cup StopCallers
    /\ renderLock \in {"none"} \cup HTTPCallers
    /\ wgCount \in 0..1
    /\ activeRenders \in 0..2
    /\ reqMuReaders \in 0..2
    /\ startPC \in StartPCs
    /\ stopPC \in [StopCallers -> StopPCs]
    /\ servePC \in ServePCs
    /\ httpPC \in [HTTPCallers -> HTTPPCs]

NoSendOnClosedRequestCh == ~sendOnClosedCh
NoWaitGroupAddWaitRace == ~wgRace
NoLeakedListeners == (Quiescent /\ srvState \in {"Stopped", "Failed"}) => ~listenersOpen
NoStalledHTTPHandlerAfterCompleted ==
    completedReached =>
        (modelState = "completed" /\ ~pendingResp /\
         (\A h \in HTTPCallers : httpPC[h] = "waiting_resp" => (respReady \/ shutdownSignaled)))
SingleActiveRender == activeRenders <= 1

(* --- Witnesses: each must be violated --- *)
WitnessNoRunningTUI == ~(srvState = "Running" /\ modelState = "tui")
WitnessNoCompleted == modelState /= "completed"
WitnessNoServeError == ~(servePC = "err_draining")
WitnessNoDoubleStop == ~(\A c \in StopCallers : stopPC[c] /= "idle")
=============================================================================
