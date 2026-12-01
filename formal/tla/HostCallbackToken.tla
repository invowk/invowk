\* SPDX-License-Identifier: MPL-2.0
--------------------------- MODULE HostCallbackToken ---------------------------
(*
  Lifetime of SSH host-callback bearer tokens (internal/sshserver) across
  container executions sharing one server.

  Each execution generates a token, runs, and ends on success, error, or
  cancellation; the container runtime revokes the token on every path
  (a deferred cleanup-on-error plus the caller's deferred prep.cleanup()).
  A process inside the container may authenticate with the token and open a
  session, which lasts until the process ends it or the server stops. Tokens
  also expire by TTL, which blocks new logins but closes nothing. Revocation
  also closes the connections the token authenticated (the fix for finding
  F7); login and revocation are atomic with respect to each other.

  Stopping the server closes its listener and every open connection, so no
  session outlives Stop (the fix for finding F11, StopClosesSessions = TRUE;
  the pre-fix Stop, whose ssh.Server.Shutdown closed no connection, is the
  mutant with StopClosesSessions = FALSE). Production stops the server after
  executions end, when revocation has already closed their connections, so
  F11 mattered only for executions still running at Stop.
*)
\* Correspondence (checked by `scripts/formal.py correspondence`):
\*
\* | model element | Go symbol | file | binding | abstraction |
\* |---|---|---|---|---|
\* | Start (Generate) | Server.GenerateToken | internal/sshserver/server_auth.go | TestHostCallbackToken_LifecycleMatchesModel | token values abstracted to one per execution; commandID validation, crypto/rand error wrapping, token field validation, debug logging, and nil error return are outside the model |
\* | Auth | Server.admitConn | internal/sshserver/server_conns.go | TestHostCallbackToken_AdmitConnSequential, TestRevocationRacesAuthenticationSafely, TestServerStopDuringHandshake | TTL expiry is a nondeterministic action; ValidateToken has no production caller so Auth maps directly to admitConn; login and revocation are single atomic actions; the handshake window in which teardown closes a connection before its login completes (admitConn refuses a closed connection), concurrent mutex-unlock timing, and token-cloning/tracking fields are abstracted away |
\* | Start/Auth/End/EndSession/Expire/Stop | Server.GetConnectionInfo | internal/sshserver/server_auth.go | TestHostCallbackToken_TraceHarness | two executions; real SSH clients over loopback on a fake clock |
\* | End (Revoke) | Server.RevokeToken | internal/sshserver/server_auth.go | TestRevokeTokenClosesAuthenticatedConnection | sessions abstracted to the connection that carries them |
\* | End (End paths) | ContainerRuntime.prepareContainerExecution | internal/runtime/container_exec.go | TestHostCallbackToken_PrepareContainerExecutionRevokesOnAllPaths | success, error, and cancel all run the deferred revoke; image resolution, volume planning, interpreter command construction, temp cleanup, and validation errors are outside the model |
\* | Stop | Server.Stop | internal/sshserver/server_lifecycle.go | TestHostCallbackToken_StopClosesAuthenticatedConnection | closes the listener and every accepted connection; stop-hook instrumentation, mutex unlock, and shutdown wait ordering are outside the model |
\* | Stop | Server.closeAcceptedConns | internal/sshserver/server_conns.go | TestHostCallbackToken_StopClosesAuthenticatedConnection, TestServerStopDuringHandshake, TestHostCallbackToken_LifecycleHandshakeBinding | the closing of every accepted connection inside teardown; acceptClosed flag persistence is modeled alongside acceptConn; the listener close, the library Close and the bounded wait for connection handling (Server.teardown, Server.waitConns) are bound by the lifecycle rows below |
\* | Publish | Server.publish | internal/sshserver/server_lifecycle.go | TestServerStopBeforeStartPublishes, TestServerStartWaitsForServeLoop, TestServerStopDuringHandshake, TestHostCallbackToken_LifecycleHandshakeBinding | acquires srvMu, checks tornDown, and publishes listener/srv/gate before releasing srvMu; defer unlock timing, gate field storage, and error return on stop race are outside the model |
\* | FailStart | Server.failStart | internal/sshserver/server_lifecycle.go | TestServerStartupFailureTearsDown, TestServerStartWithUsedPort, TestHostCallbackToken_LifecycleHandshakeBinding | acquires stopMu, transitions server to failed, and runs teardown; cause error wrapping, logging, recorded-error check, and teardown error handling are outside the model |
\* | TeardownGate | Server.teardown | internal/sshserver/server_lifecycle.go | TestHostCallbackToken_StopClosesAuthenticatedConnection, TestServerStopWhileServeLoopDelayed, TestServerStopTimesOutBeforeServeLoop, TestServerStopBeforeServeReadsResources, TestServerStartupFailureTearsDown, TestServerConcurrentStopsDuringStart, TestServerStopDuringHandshake, TestHostCallbackToken_LifecycleHandshakeBinding | acquires stopMu, sets tornDown under srvMu, awaits serveGateOpen, and calls closeAcceptedConns without holding connMu across Conn.Close; field clearing, logging, and closed-conn error filtering are outside the model |
\* | ServeGateOpen | serveGate.open | internal/sshserver/server_lifecycle.go | TestServeGate, TestServerStartWaitsForServeLoop, TestHostCallbackToken_LifecycleHandshakeBinding | signals that ssh.Server.Serve has entered its loop so teardown never races ahead of Serve |
\* | TeardownGate (wait) | serveGate.wait | internal/sshserver/server_lifecycle.go | TestServeGate, TestServerStopWhileServeLoopDelayed, TestServerStopTimesOutBeforeServeLoop, TestHostCallbackToken_LifecycleHandshakeBinding | waits for ServeGateOpen or context expiry before closing the SSH server |
\* | AcceptConn | Server.acceptConn | internal/sshserver/server_conns.go | TestServerStopTimesOutOnHeldLogin, TestServerStopDuringHandshake, TestHostCallbackToken_LifecycleHandshakeBinding | acquires connMu and rejects connections once acceptClosed is true; defer unlock timing is outside the model |
\* | ForgetConn | Server.forgetConn | internal/sshserver/server_conns.go | TestServerRevocationRacesStop, TestHostCallbackToken_LifecycleHandshakeBinding | acquires tokenMu then releases before connMu on connection close so closeAcceptedConns and RevokeToken never invert lock order; closed flag update and token-map compaction are outside the model |
EXTENDS Naturals, FiniteSets

CONSTANTS Execs, Mutant, RevokeClosesSessions, StopClosesSessions

Locks == {"stopMu", "srvMu", "connMu", "tokenMu"}
Mutants == {"none", "no_revoke_on_success", "listener_left_open", "keep_sessions_on_error",
            "publish_ignores_torndown", "skip_serve_gate", "admit_closed_conn", "reverse_lock_order"}
ASSUME Mutant \in Mutants

VARIABLES
    exec,              \* per execution: "idle" | "running" | "ended"
    token,             \* per execution: "none" | "valid" | "revoked" | "expired"
    session,           \* per execution: a session authenticated with its token is open
    server,            \* "created" | "starting" | "running" | "stopping" | "stopped" | "failed"
    tornDown,          \* protected by srvMu: Stop/failStart has marked server torn down
    serveGateOpen,     \* serveGate has opened in serve(gate)
    acceptClosed,      \* protected by connMu: closeAcceptedConns has closed acceptance
    hs,                \* pre-auth handshake connection: "none" | "accepted" | "closed"
    stopPC,            \* teardown progress: "idle" | "teardown_srv" | "wait_gate" | "close_conns"
    publishPC,         \* publish progress: "idle" | "srv_mu"
    stopHolds,         \* locks currently held by Stop / failStart
    otherHolds,        \* locks currently held by Publish / Accept / Admit / Revoke
    stopWait,          \* lock awaited by Stop ("none" or in Locks)
    otherWait,         \* lock awaited by Publish/other ("none" or in Locks)
    authAfterEnd,      \* some login succeeded after its execution ended
    authEver,          \* some login succeeded
    closedBeforeGate,  \* history: teardown closed SSH server before serveGateOpen
    publishedAfterStop \* history: publish entered running after tornDown

tokenVars == <<exec, token, session>>
srvVars == <<server, tornDown, serveGateOpen, acceptClosed, hs>>
lockVars == <<stopPC, publishPC, stopHolds, otherHolds, stopWait, otherWait>>
histVars == <<authAfterEnd, authEver, closedBeforeGate, publishedAfterStop>>
vars == <<tokenVars, srvVars, lockVars, histVars>>

Init ==
    /\ exec = [e \in Execs |-> "idle"]
    /\ token = [e \in Execs |-> "none"]
    /\ session = [e \in Execs |-> FALSE]
    /\ server = "created"
    /\ tornDown = FALSE
    /\ serveGateOpen = FALSE
    /\ acceptClosed = FALSE
    /\ hs = "none"
    /\ stopPC = "idle"
    /\ publishPC = "idle"
    /\ stopHolds = {}
    /\ otherHolds = {}
    /\ stopWait = "none"
    /\ otherWait = "none"
    /\ authAfterEnd = FALSE
    /\ authEver = FALSE
    /\ closedBeforeGate = FALSE
    /\ publishedAfterStop = FALSE

\* --- Server lifecycle: Start, publish, serveGate, failStart, teardown ---
StartBind ==
    /\ server = "created"
    /\ ~tornDown
    /\ server' = "starting"
    /\ UNCHANGED <<tokenVars, tornDown, serveGateOpen, acceptClosed, hs, lockVars, histVars>>

PublishAcquire ==
    /\ server = "starting"
    /\ publishPC = "idle"
    /\ otherHolds = {}
    /\ "srvMu" \notin stopHolds
    /\ publishPC' = "srv_mu"
    /\ otherHolds' = {"srvMu"}
    /\ otherWait' = "none"
    /\ UNCHANGED <<tokenVars, srvVars, stopPC, stopHolds, stopWait, histVars>>

PublishCommit ==
    /\ server = "starting"
    /\ publishPC = "srv_mu"
    /\ IF Mutant = "reverse_lock_order" /\ "stopMu" \in stopHolds
       THEN /\ otherWait' = "stopMu"
            /\ UNCHANGED <<tokenVars, srvVars, stopPC, publishPC, stopHolds, otherHolds, stopWait, histVars>>
       ELSE IF tornDown /\ Mutant /= "publish_ignores_torndown"
            THEN /\ server' = "failed"
                 /\ publishPC' = "idle"
                 /\ otherHolds' = {}
                 /\ otherWait' = "none"
                 /\ UNCHANGED <<tokenVars, tornDown, serveGateOpen, acceptClosed, hs, stopPC, stopHolds, stopWait, histVars>>
            ELSE /\ publishedAfterStop' = (publishedAfterStop \/ tornDown)
                 /\ server' = "running"
                 /\ publishPC' = "idle"
                 /\ otherHolds' = {}
                 /\ otherWait' = "none"
                 /\ UNCHANGED <<tokenVars, tornDown, serveGateOpen, acceptClosed, hs, stopPC, stopHolds, stopWait, authAfterEnd, authEver, closedBeforeGate>>

Publish == PublishAcquire \/ PublishCommit

ServeGateOpen ==
    /\ server = "running"
    /\ ~serveGateOpen
    /\ serveGateOpen' = TRUE
    /\ UNCHANGED <<tokenVars, server, tornDown, acceptClosed, hs, lockVars, histVars>>

FailStart ==
    /\ server = "starting"
    /\ publishPC = "idle"
    /\ stopPC = "idle"
    /\ "stopMu" \notin stopHolds
    /\ "srvMu" \notin otherHolds
    /\ server' = "failed"
    /\ tornDown' = TRUE
    /\ UNCHANGED <<tokenVars, serveGateOpen, acceptClosed, hs, lockVars, histVars>>

StopCreated ==
    /\ server = "created"
    /\ stopPC = "idle"
    /\ "stopMu" \notin stopHolds
    /\ server' = "stopped"
    /\ UNCHANGED <<tokenVars, tornDown, serveGateOpen, acceptClosed, hs, lockVars, histVars>>

StopBegin ==
    /\ server \in {"starting", "running"}
    /\ stopPC = "idle"
    /\ "stopMu" \notin stopHolds
    /\ stopPC' = "teardown_srv"
    /\ stopHolds' = {"stopMu"}
    /\ stopWait' = "none"
    /\ UNCHANGED <<tokenVars, srvVars, publishPC, otherHolds, otherWait, histVars>>

TeardownSrv ==
    /\ stopPC = "teardown_srv"
    /\ IF "srvMu" \in otherHolds
       THEN /\ stopWait' = "srvMu"
            /\ UNCHANGED <<tokenVars, srvVars, stopPC, publishPC, stopHolds, otherHolds, otherWait, histVars>>
       ELSE /\ tornDown' = TRUE
            /\ server' = IF server = "running" THEN "stopping" ELSE server
            /\ stopPC' = "wait_gate"
            /\ stopWait' = "none"
            /\ UNCHANGED <<tokenVars, serveGateOpen, acceptClosed, hs, publishPC, stopHolds, otherHolds, otherWait, histVars>>

TeardownGate ==
    /\ stopPC = "wait_gate"
    /\ IF server = "stopping"
       THEN /\ (serveGateOpen \/ Mutant = "skip_serve_gate")
            /\ closedBeforeGate' = (closedBeforeGate \/ ~serveGateOpen)
            /\ stopPC' = "close_conns"
            /\ UNCHANGED <<tokenVars, srvVars, publishPC, stopHolds, otherHolds, stopWait, otherWait, authAfterEnd, authEver, publishedAfterStop>>
       ELSE /\ stopPC' = "close_conns"
            /\ UNCHANGED <<tokenVars, srvVars, publishPC, stopHolds, otherHolds, stopWait, otherWait, histVars>>

CloseConns ==
    /\ stopPC = "close_conns"
    /\ "connMu" \notin otherHolds
    /\ "tokenMu" \notin otherHolds
    /\ acceptClosed' = TRUE
    /\ hs' = IF hs = "accepted" THEN "closed" ELSE hs
    /\ session' = (IF StopClosesSessions /\ Mutant /= "listener_left_open" THEN [e \in Execs |-> FALSE] ELSE session)
    /\ server' = CASE server = "stopping" -> "stopped"
                   [] server = "starting" -> "stopped"
                   [] OTHER -> server
    /\ stopPC' = "idle"
    /\ stopHolds' = {}
    /\ stopWait' = "none"
    /\ UNCHANGED <<exec, token, tornDown, serveGateOpen, publishPC, otherHolds, otherWait, histVars>>

Stop == StopCreated \/ StopBegin \/ TeardownSrv \/ TeardownGate \/ CloseConns

\* --- Token and handshake connection lifecycle ---
AcceptConn ==
    /\ server = "running"
    /\ hs = "none"
    /\ "connMu" \notin stopHolds
    /\ (~acceptClosed \/ Mutant = "listener_left_open")
    /\ hs' = "accepted"
    /\ UNCHANGED <<tokenVars, server, tornDown, serveGateOpen, acceptClosed, lockVars, histVars>>

ForgetConn == TRUE

Start(e) ==
    /\ server = "running"
    /\ exec[e] = "idle"
    /\ exec' = [exec EXCEPT ![e] = "running"]
    /\ token' = [token EXCEPT ![e] = "valid"]
    /\ UNCHANGED <<session, srvVars, lockVars, histVars>>

End(e) ==
    /\ exec[e] = "running"
    /\ "tokenMu" \notin stopHolds
    /\ \E path \in {"success", "error", "cancel"} :
         /\ exec' = [exec EXCEPT ![e] = "ended"]
         /\ token' = [token EXCEPT ![e] =
                IF path = "success" /\ Mutant = "no_revoke_on_success" THEN token[e]
                ELSE IF token[e] = "valid" THEN "revoked" ELSE token[e]]
         /\ session' = [session EXCEPT ![e] = session[e] /\ ~(RevokeClosesSessions
                /\ ~(path = "error" /\ Mutant = "keep_sessions_on_error"))]
    /\ UNCHANGED <<srvVars, lockVars, histVars>>

Expire(e) ==
    /\ token[e] = "valid"
    /\ token' = [token EXCEPT ![e] = "expired"]
    /\ UNCHANGED <<exec, session, srvVars, lockVars, histVars>>

\* admitConn: refuses closed handshake connections under tokenMu.
Auth(e) ==
    /\ token[e] = "valid"
    /\ "tokenMu" \notin stopHolds
    /\ (hs = "accepted" \/ (hs = "closed" /\ Mutant = "admit_closed_conn") \/ Mutant = "listener_left_open")
    /\ session' = [session EXCEPT ![e] = TRUE]
    /\ hs' = IF hs = "accepted" THEN "none" ELSE hs
    /\ authEver' = TRUE
    /\ authAfterEnd' = (authAfterEnd \/ exec[e] = "ended")
    /\ UNCHANGED <<exec, token, server, tornDown, serveGateOpen, acceptClosed, lockVars, closedBeforeGate, publishedAfterStop>>

EndSession(e) ==
    /\ session[e]
    /\ session' = [session EXCEPT ![e] = FALSE]
    /\ UNCHANGED <<exec, token, srvVars, lockVars, histVars>>

Idle == UNCHANGED vars \* explicit stuttering

Next ==
    \/ StartBind \/ Publish \/ ServeGateOpen \/ FailStart \/ Stop
    \/ AcceptConn
    \/ Idle
    \/ \E e \in Execs : Start(e) \/ End(e) \/ Expire(e) \/ Auth(e) \/ EndSession(e)

Spec == Init /\ [][Next]_vars

TypeOK ==
    /\ server \in {"created", "starting", "running", "stopping", "stopped", "failed"}
    /\ hs \in {"none", "accepted", "closed"}
    /\ stopPC \in {"idle", "teardown_srv", "wait_gate", "close_conns"}
    /\ publishPC \in {"idle", "srv_mu"}
    /\ stopHolds \subseteq Locks /\ otherHolds \subseteq Locks

\* No login succeeds once the execution that owns the token has ended.
NoAuthAfterExecution == ~authAfterEnd
\* No session is open once the server stopped: none survives Stop, and no login
\* succeeds afterwards even with tokens left in the map.
NoSessionAfterStop == server = "stopped" => \A e \in Execs : ~session[e]
\* F7: a session never outlives the execution whose token opened it.
NoSessionAfterExecution == \A e \in Execs : session[e] => exec[e] /= "ended"
\* Lock ordering over {stopMu, srvMu, connMu, tokenMu}: never circularly waits.
NoCircularWait ==
    ~\E l1, l2 \in Locks :
        l1 \in stopHolds /\ stopWait = l2 /\ l2 \in otherHolds /\ otherWait = l1
\* Teardown and publish never race into a running server after teardown, and
\* teardown never closes the SSH library before serveGate has opened.
ServeLifecycleSafe ==
    /\ ~publishedAfterStop
    /\ ~closedBeforeGate

WitnessNoAuth == ~authEver
WitnessNoOverlap == ~(\A e \in Execs : exec[e] = "running")
WitnessNoHandshakeClose == hs /= "closed"
WitnessNoFailStart == server /= "failed"
=============================================================================
