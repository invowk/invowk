\* SPDX-License-Identifier: MPL-2.0
------------------------- MODULE ACPClientLifecycle -------------------------
(*
  Lifecycle of internal/acpclient.RunPrompt, agentProcess.close, sendCancel,
  and callbackClient fail-closed policy enforcement (internal/acpclient/client.go,
  internal/acpclient/policy.go).

  Base constants mirror the fixed code (`Mutant = "none"`):
    - Policies.Normalize() installs RestrictivePolicy for nil Permission/Filesystem
    - terminalPolicy() returns RestrictivePolicy when Terminal == nil
    - CreateElicitation / CompleteElicitation always fail with MethodNotFound
    - defer process.close() closes stdin, waits or cancels after shutdownTimeout,
      and reaps the process on every return path
    - Prompt error under caller ctx.Err() /= nil sends CancelNotification before close
*)
\* Correspondence (checked by `scripts/formal.py correspondence`):
\*
\* | model element | Go symbol | file | binding | abstraction |
\* |---|---|---|---|---|
\* | RunPrompt | RunPrompt | internal/acpclient/client.go | TestACPClientLifecycle_RunPromptBinding, TestRunPromptWithFakeAgent, TestRunPromptCancellationForwardsCancel, TestRunPromptDeclinesElicitation | stdio pipe, input validation errors, and JSON-RPC framing abstracted to phase transitions |
\* | StartAgent | startAgent | internal/acpclient/client.go | TestACPClientLifecycle_RunPromptBinding, TestRunPromptWithFakeAgent | OS exec command setup, workdir/WaitDelay, stderr MultiWriter, and start failure cleanup abstracted to processRunning and wait channel |
\* | SendCancel | sendCancel | internal/acpclient/client.go | TestACPClientLifecycle_RunPromptBinding, TestRunPromptCancellationForwardsCancel | nil context fallback, cancelNotifyTimeout, cancelDrainTimeout, and error wrapping abstracted to cancelSent |
\* | CloseProcess | agentProcess.close | internal/acpclient/client.go | TestACPClientLifecycle_ProcessCloseBinding, TestAgentProcess_Synctest_CloseReturnsBeforeTimeout, TestAgentProcess_Synctest_CloseShutdownTimeoutCancelsProcess, TestAgentProcess_Synctest_CloseWrapsWaitErrorOnTimeout | wait error wrapping abstracted to processExited and shutdownTimeoutFired |
\* | CallbackPerm | callbackClient.RequestPermission | internal/acpclient/client.go | TestACPClientLifecycle_PolicyFailClosedBinding, TestCallbackClientDelegatesPermissionRequester | parameter/outcome validation, context forwarding, DTO conversion, and error wrapping abstracted to callbackOutcome |
\* | CallbackFS (read) | callbackClient.ReadTextFile | internal/acpclient/client.go | TestACPClientLifecycle_PolicyFailClosedBinding, TestCallbackClientDelegatesFilesystemPolicy | path/line/limit parsing, context forwarding, SessionID metadata, and error wrapping abstracted to fs callback outcome |
\* | CallbackFS (write) | callbackClient.WriteTextFile | internal/acpclient/client.go | TestACPClientLifecycle_PolicyFailClosedBinding, TestCallbackClientDelegatesFilesystemPolicy | path/content parsing, context forwarding, SessionID metadata, and error wrapping abstracted to fs callback outcome |
\* | CallbackTerm (create) | callbackClient.CreateTerminal | internal/acpclient/client.go | TestACPClientLifecycle_PolicyFailClosedBinding, TestCallbackClientReportsUnsupportedTerminalWithoutPolicy | terminalPolicy() fallback to RestrictivePolicy modeled directly; context forwarding, request fields, and error wrapping are outside the model |
\* | CallbackTerm (output) | callbackClient.TerminalOutput | internal/acpclient/client.go | TestACPClientLifecycle_PolicyFailClosedBinding | terminalPolicy() fallback to RestrictivePolicy modeled directly; context forwarding, request fields, and error wrapping are outside the model |
\* | CallbackTerm (release) | callbackClient.ReleaseTerminal | internal/acpclient/client.go | TestACPClientLifecycle_PolicyFailClosedBinding | terminalPolicy() fallback to RestrictivePolicy modeled directly; context forwarding, request fields, and error wrapping are outside the model |
\* | CallbackTerm (wait) | callbackClient.WaitForTerminalExit | internal/acpclient/client.go | TestACPClientLifecycle_PolicyFailClosedBinding | terminalPolicy() fallback to RestrictivePolicy modeled directly; context forwarding, request fields, and error wrapping are outside the model |
\* | CallbackTerm (kill) | callbackClient.KillTerminal | internal/acpclient/client.go | TestACPClientLifecycle_PolicyFailClosedBinding | terminalPolicy() fallback to RestrictivePolicy modeled directly; context forwarding, request fields, and error wrapping are outside the model |
\* | CallbackElicit (create) | callbackClient.CreateElicitation | internal/acpclient/client.go | TestACPClientLifecycle_PolicyFailClosedBinding, TestRunPromptDeclinesElicitation | method-not-found error abstracted to admittedUnauthorized guard |
\* | CallbackElicit (complete) | callbackClient.CompleteElicitation | internal/acpclient/client.go | TestACPClientLifecycle_PolicyFailClosedBinding | method-not-found notification handler abstracted to admittedUnauthorized guard |
\* | NormalizePolicies | Policies.Normalize | internal/acpclient/policy.go | TestACPClientLifecycle_PolicyFailClosedBinding | nil field normalization to RestrictivePolicy modeled at Init |
\* | RestrictiveDeny | RestrictivePolicy | internal/acpclient/policy.go | TestACPClientLifecycle_PolicyFailClosedBinding | ErrPolicyDenied / ErrUnsupportedOperation / CancelledPermissionOutcome abstracted |
\* | Spec | callbackClient.terminalPolicy | internal/acpclient/client.go | TestACPClientLifecycle_PolicyFailClosedBinding, TestACPClientLifecycle_TraceHarness | trace harness drives RunPrompt over stdio pipe / fake agent seam; nil receiver/policy guard returns RestrictivePolicy |
EXTENDS Naturals, FiniteSets

CONSTANTS Mutant

Mutants == {
    "none",
    "skip_close_on_error",
    "skip_cancel_on_timeout",
    "skip_send_cancel",
    "allow_permission_by_default",
    "allow_fs_by_default",
    "allow_terminal_by_default",
    "allow_elicitation",
    "advertise_terminal_when_nil",
    "always_close_session"
}
ASSUME Mutant \in Mutants

Phases == {"begin", "started", "initialized", "session_open", "prompting",
           "cancelling", "closing_session", "closing_process", "done"}
PolicyModes == {"restrictive", "custom"}
Outcomes == {"running", "ok", "err_start", "err_init", "err_session",
             "err_prompt", "err_cancel", "err_close", "err_process"}

VARIABLES
    phase,                  \* RunPrompt lifecycle phase
    outcome,                \* RunPrompt result
    permPolicy,             \* normalized Permission policy mode
    fsPolicy,               \* normalized Filesystem policy mode
    termPolicy,             \* Terminal policy mode
    advertisedTerminal,     \* ClientCapabilities.Terminal sent in Initialize
    agentSupportsClose,     \* AgentCapabilities.SessionCapabilities.Close != nil
    ctxCancelled,           \* caller context cancelled
    cancelSent,             \* sendCancel invoked on Prompt error with ctxCancelled
    closeSessionSent,       \* CloseSession invoked
    processRunning,         \* agent subprocess alive
    stdinClosed,            \* agentProcess.stdin closed
    processCtxCancelled,    \* agentProcess.cancel() called
    shutdownTimeoutFired,   \* agentProcess.close hit shutdownTimeout
    callbackCount,          \* bounded untrusted agent callbacks (0..2)
    admittedUnauthorized,   \* history: restrictive callback or elicitation admitted
    promptCancelSkipped     \* history: Prompt cancelled without sendCancel

cfgVars == <<permPolicy, fsPolicy, termPolicy, advertisedTerminal, agentSupportsClose>>
procVars == <<processRunning, stdinClosed, processCtxCancelled, shutdownTimeoutFired>>
histVars == <<cancelSent, closeSessionSent, callbackCount, admittedUnauthorized, promptCancelSkipped>>
vars == <<phase, outcome, ctxCancelled, cfgVars, procVars, histVars>>

NormalizePolicies(p) == IF p = "restrictive" THEN "restrictive" ELSE "custom"
RestrictiveDeny(mode) == mode = "restrictive"

Init ==
    /\ phase = "begin"
    /\ outcome = "running"
    /\ permPolicy \in PolicyModes
    /\ fsPolicy \in PolicyModes
    /\ termPolicy \in PolicyModes
    /\ advertisedTerminal = FALSE
    /\ agentSupportsClose \in BOOLEAN
    /\ ctxCancelled \in BOOLEAN
    /\ cancelSent = FALSE
    /\ closeSessionSent = FALSE
    /\ processRunning = FALSE
    /\ stdinClosed = FALSE
    /\ processCtxCancelled = FALSE
    /\ shutdownTimeoutFired = FALSE
    /\ callbackCount = 0
    /\ admittedUnauthorized = FALSE
    /\ promptCancelSkipped = FALSE

\* Pre-check caller context, then StartAgent.
StartAgent ==
    /\ phase = "begin"
    /\ IF ctxCancelled
       THEN /\ outcome' = "err_cancel"
            /\ phase' = "done"
            /\ UNCHANGED <<ctxCancelled, cfgVars, procVars, histVars>>
       ELSE \/ /\ processRunning' = TRUE
               /\ phase' = "started"
               /\ UNCHANGED <<outcome, ctxCancelled, cfgVars, stdinClosed, processCtxCancelled, shutdownTimeoutFired, histVars>>
            \/ /\ outcome' = "err_start"
               /\ phase' = "done"
               /\ UNCHANGED <<ctxCancelled, cfgVars, procVars, histVars>>

\* Caller context can cancel asynchronously while agent is running.
CallerCancel ==
    /\ phase \in {"started", "initialized", "session_open", "prompting"}
    /\ ~ctxCancelled
    /\ ctxCancelled' = TRUE
    /\ UNCHANGED <<phase, outcome, cfgVars, procVars, histVars>>

\* RunPrompt: conn.Initialize
DoInitialize ==
    /\ phase = "started"
    /\ advertisedTerminal' = (NormalizePolicies(termPolicy) = "custom" \/ Mutant = "advertise_terminal_when_nil")
    /\ \/ /\ ~ctxCancelled
          /\ phase' = "initialized"
          /\ UNCHANGED <<outcome, ctxCancelled, permPolicy, fsPolicy, termPolicy, agentSupportsClose, procVars, histVars>>
       \/ /\ outcome' = "err_init"
          /\ phase' = IF Mutant = "skip_close_on_error" THEN "done" ELSE "closing_process"
          /\ UNCHANGED <<ctxCancelled, permPolicy, fsPolicy, termPolicy, agentSupportsClose, procVars, histVars>>

\* RunPrompt: conn.NewSession
DoNewSession ==
    /\ phase = "initialized"
    /\ \/ /\ ~ctxCancelled
          /\ phase' = "session_open"
          /\ UNCHANGED <<outcome, ctxCancelled, cfgVars, procVars, histVars>>
       \/ /\ outcome' = "err_session"
          /\ phase' = IF Mutant = "skip_close_on_error" THEN "done" ELSE "closing_process"
          /\ UNCHANGED <<ctxCancelled, cfgVars, procVars, histVars>>

\* RunPrompt: conn.Prompt
DoPrompt ==
    /\ phase \in {"session_open", "prompting"}
    /\ \/ /\ phase = "session_open" /\ ~ctxCancelled
          /\ phase' = "prompting"
          /\ UNCHANGED <<outcome, ctxCancelled, cfgVars, procVars, histVars>>
       \/ /\ phase = "prompting" /\ ~ctxCancelled
          /\ IF agentSupportsClose \/ Mutant = "always_close_session"
             THEN phase' = "closing_session"
             ELSE phase' = "closing_process"
          /\ UNCHANGED <<outcome, ctxCancelled, cfgVars, procVars, histVars>>
       \/ /\ ctxCancelled
          /\ IF Mutant = "skip_send_cancel"
             THEN /\ promptCancelSkipped' = TRUE
                  /\ outcome' = "err_cancel"
                  /\ phase' = IF Mutant = "skip_close_on_error" THEN "done" ELSE "closing_process"
                  /\ UNCHANGED <<ctxCancelled, cfgVars, procVars, cancelSent, closeSessionSent, callbackCount, admittedUnauthorized>>
             ELSE /\ phase' = "cancelling"
                  /\ UNCHANGED <<outcome, ctxCancelled, cfgVars, procVars, histVars>>
       \/ /\ phase = "prompting" /\ ~ctxCancelled
          /\ outcome' = "err_prompt"
          /\ phase' = IF Mutant = "skip_close_on_error" THEN "done" ELSE "closing_process"
          /\ UNCHANGED <<ctxCancelled, cfgVars, procVars, histVars>>

\* sendCancel when Prompt failed with caller ctxCancelled.
SendCancel ==
    /\ phase = "cancelling"
    /\ cancelSent' = TRUE
    /\ outcome' = "err_cancel"
    /\ phase' = "closing_process"
    /\ UNCHANGED <<ctxCancelled, cfgVars, procVars, closeSessionSent, callbackCount, admittedUnauthorized, promptCancelSkipped>>

\* CloseSession (only when agentSupportsClose).
DoCloseSession ==
    /\ phase = "closing_session"
    /\ closeSessionSent' = TRUE
    /\ \/ /\ phase' = "closing_process"
          /\ UNCHANGED <<outcome, ctxCancelled, cfgVars, procVars, cancelSent, callbackCount, admittedUnauthorized, promptCancelSkipped>>
       \/ /\ outcome' = "err_close"
          /\ phase' = IF Mutant = "skip_close_on_error" THEN "done" ELSE "closing_process"
          /\ UNCHANGED <<ctxCancelled, cfgVars, procVars, cancelSent, callbackCount, admittedUnauthorized, promptCancelSkipped>>

\* Untrusted agent callbacks during active session/prompt.
CallbackPerm ==
    /\ phase \in {"initialized", "session_open", "prompting"}
    /\ callbackCount < 2
    /\ callbackCount' = callbackCount + 1
    /\ IF RestrictiveDeny(permPolicy) /\ Mutant = "allow_permission_by_default"
       THEN admittedUnauthorized' = TRUE
       ELSE UNCHANGED admittedUnauthorized
    /\ UNCHANGED <<phase, outcome, ctxCancelled, cfgVars, procVars, cancelSent, closeSessionSent, promptCancelSkipped>>

CallbackFS ==
    /\ phase \in {"initialized", "session_open", "prompting"}
    /\ callbackCount < 2
    /\ callbackCount' = callbackCount + 1
    /\ IF RestrictiveDeny(fsPolicy) /\ Mutant = "allow_fs_by_default"
       THEN admittedUnauthorized' = TRUE
       ELSE UNCHANGED admittedUnauthorized
    /\ UNCHANGED <<phase, outcome, ctxCancelled, cfgVars, procVars, cancelSent, closeSessionSent, promptCancelSkipped>>

CallbackTerm ==
    /\ phase \in {"initialized", "session_open", "prompting"}
    /\ callbackCount < 2
    /\ callbackCount' = callbackCount + 1
    /\ IF RestrictiveDeny(termPolicy) /\ Mutant = "allow_terminal_by_default"
       THEN admittedUnauthorized' = TRUE
       ELSE UNCHANGED admittedUnauthorized
    /\ UNCHANGED <<phase, outcome, ctxCancelled, cfgVars, procVars, cancelSent, closeSessionSent, promptCancelSkipped>>

CallbackElicit ==
    /\ phase \in {"initialized", "session_open", "prompting"}
    /\ callbackCount < 2
    /\ callbackCount' = callbackCount + 1
    /\ IF Mutant = "allow_elicitation"
       THEN admittedUnauthorized' = TRUE
       ELSE UNCHANGED admittedUnauthorized
    /\ UNCHANGED <<phase, outcome, ctxCancelled, cfgVars, procVars, cancelSent, closeSessionSent, promptCancelSkipped>>

\* defer agentProcess.close()
CloseProcess ==
    /\ phase = "closing_process"
    /\ stdinClosed' = TRUE
    /\ \/ \* Subprocess exits cleanly before shutdownTimeout.
          /\ processRunning' = FALSE
          /\ processCtxCancelled' = TRUE
          /\ outcome' = IF outcome = "running" THEN "ok" ELSE outcome
          /\ phase' = "done"
          /\ UNCHANGED <<ctxCancelled, cfgVars, shutdownTimeoutFired, histVars>>
       \/ \* Subprocess exits with error before shutdownTimeout.
          /\ processRunning' = FALSE
          /\ processCtxCancelled' = TRUE
          /\ outcome' = IF outcome = "running" THEN "err_process" ELSE outcome
          /\ phase' = "done"
          /\ UNCHANGED <<ctxCancelled, cfgVars, shutdownTimeoutFired, histVars>>
       \/ \* shutdownTimeout fires -> cancel() kills subprocess, then reap.
          /\ shutdownTimeoutFired' = TRUE
          /\ IF Mutant = "skip_cancel_on_timeout"
             THEN /\ outcome' = IF outcome = "running" THEN "err_process" ELSE outcome
                  /\ phase' = "done"
                  /\ UNCHANGED <<processRunning, processCtxCancelled, ctxCancelled, cfgVars, histVars>>
             ELSE /\ processCtxCancelled' = TRUE
                  /\ processRunning' = FALSE
                  /\ outcome' = IF outcome = "running" THEN "err_process" ELSE outcome
                  /\ phase' = "done"
                  /\ UNCHANGED <<ctxCancelled, cfgVars, histVars>>

\* RunPrompt combines steps via a single operator name so correspondence matches cleanly.
RunPrompt == StartAgent \/ DoInitialize \/ DoNewSession \/ DoPrompt \/ DoCloseSession

Terminated == phase = "done" /\ UNCHANGED vars

Next ==
    \/ RunPrompt
    \/ CallerCancel
    \/ SendCancel
    \/ CallbackPerm \/ CallbackFS \/ CallbackTerm \/ CallbackElicit
    \/ CloseProcess
    \/ Terminated

Spec == Init /\ [][Next]_vars

(* --- Safety properties --- *)
TypeOK ==
    /\ phase \in Phases /\ outcome \in Outcomes
    /\ permPolicy \in PolicyModes /\ fsPolicy \in PolicyModes /\ termPolicy \in PolicyModes
    /\ advertisedTerminal \in BOOLEAN /\ agentSupportsClose \in BOOLEAN
    /\ ctxCancelled \in BOOLEAN /\ cancelSent \in BOOLEAN /\ closeSessionSent \in BOOLEAN
    /\ processRunning \in BOOLEAN /\ stdinClosed \in BOOLEAN /\ processCtxCancelled \in BOOLEAN
    /\ shutdownTimeoutFired \in BOOLEAN /\ callbackCount \in 0..2 /\ admittedUnauthorized \in BOOLEAN

RestrictivePolicyFailClosed == ~admittedUnauthorized
CleanProcessShutdown ==
    phase = "done" =>
        (~processRunning /\ (stdinClosed => processCtxCancelled))
CancellationForwardsCancel == ~promptCancelSkipped
TerminalCapabilityMatchesPolicy == advertisedTerminal => (termPolicy = "custom")
CloseSessionOnlyIfSupported == closeSessionSent => agentSupportsClose

(* --- Witnesses: each must be violated --- *)
WitnessNoSuccess == outcome /= "ok"
WitnessNoCancel == ~cancelSent
WitnessNoShutdownTimeout == ~shutdownTimeoutFired
WitnessNoCloseSession == ~closeSessionSent
=============================================================================
