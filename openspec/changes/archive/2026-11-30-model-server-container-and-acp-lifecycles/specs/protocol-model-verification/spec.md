# Spec Delta: protocol-model-verification

## ADDED Requirements

### Requirement: TUI server and interactive overlay lifecycle model
Invowk SHALL maintain a TLA+ model coupling `tuiserver.Server` (`Start`, `Stop`, `bindAll`, `serveListeners`, `handleTUI`) with `interactiveModel` overlays, proving channel-close safety, WaitGroup ordering, listener cleanup, and no stalled handlers after completion.

#### Scenario: No send on closed request channel and no WaitGroup race
- **WHEN** TLC checks concurrent `Start`, `Stop`, `Serve` errors, and `/tui` handlers with pre-fix regression mutants
- **THEN** the fixed configuration SHALL satisfy `NoSendOnClosedRequestCh`, `NoWaitGroupAddWaitRace`, and `NoLeakedListeners`, and pre-fix mutants SHALL produce counterexamples

#### Scenario: Completed interactive model never stalls pending TUI handlers
- **WHEN** an interactive command finishes (`stateCompleted`) while an HTTP `/tui` request is in flight or arriving
- **THEN** the server and overlay protocol SHALL resolve or abort the request without blocking `Stop` or the caller indefinitely

### Requirement: Persistent container lifecycle model
Invowk SHALL maintain a TLA+ model of concurrent persistent container targeting across lock acquisition, `InspectContainer`, creation conflict retry, spec-hash verification, `StartContainer`, and external disappearance.

#### Scenario: Name conflict retries into compatible reuse or fails closed
- **WHEN** two concurrent invocations race to create the same managed persistent container and the loser receives `ErrContainerNameConflict`
- **THEN** the loser SHALL re-inspect and reuse the container only when managed labels and `persistentContainerSpecHash` match, or fail closed

#### Scenario: External CLI container is never overwritten or removed
- **WHEN** a command targets an unmanaged external container via CLI override
- **THEN** the model SHALL verify that Invowk does not silently replace or recreate the external container

### Requirement: ACP client subprocess and callback lifecycle model
Invowk SHALL maintain a TLA+ model of `acpclient.RunPrompt` covering `Initialize`, `NewSession`, `Prompt`, context cancellation, `agentProcess.close` shutdown timeout, and fail-closed `RestrictivePolicy` callbacks.

#### Scenario: Cancellation during any RPC phase terminates cleanly
- **WHEN** the caller context cancels during `Initialize`, `NewSession`, or `Prompt` while agent callbacks are arriving
- **THEN** `RunPrompt` SHALL drain or kill the subprocess within the shutdown bound and never admit a disabled capability callback

### Requirement: SSH server startup and handshake lock-order extension
`HostCallbackToken.tla` SHALL model `sshserver`'s `publish`, `failStart`, `teardown`, `serveGate`, `acceptConn`, and `admitConn` handshake window along with `NoCircularWait` over `stopMu`, `srvMu`, `connMu`, and `tokenMu`.

#### Scenario: Handshake connection during teardown is closed or rejected
- **WHEN** `acceptConn` receives a connection before `admitConn` completes and a concurrent `Stop` runs `teardown`
- **THEN** the server SHALL close every accepted connection without leaving an orphaned session or acquiring locks out of order
