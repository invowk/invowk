# Spec Delta: tui-server-lifecycle

## Purpose

Defines the race-free lifecycle, listener publication, goroutine tracking, and request-channel teardown guarantees for the interactive TUI HTTP server so concurrent start, stop, serve-error, and request-handling paths never panic or race.

## ADDED Requirements

### Requirement: TUI server synchronizes listener publication and goroutine tracking

The TUI server SHALL register all HTTP serve goroutines with its base WaitGroup before signaling readiness and SHALL synchronize listener and port state across concurrent `Start`, `Stop`, and inspection calls.

#### Scenario: Concurrent Stop during Start never races WaitGroup or listeners

- **WHEN** a caller invokes `Stop` concurrently with `Start` as listeners are bound and serve goroutines are spawned
- **THEN** `WaitForShutdown` SHALL NOT execute concurrently with `AddGoroutine` under the Go race detector
- **THEN** listeners opened before cancellation SHALL be closed cleanly without data races

#### Scenario: Repeated Stop calls serialize shutdown completion

- **WHEN** two callers invoke `Stop` concurrently on a started TUI server
- **THEN** every `Stop` caller SHALL observe shutdown completion only after HTTP handlers and serve goroutines have drained

### Requirement: TUI server closes request channel only after HTTP handlers drain

The TUI server SHALL close its internal TUI request channel only after `http.Server` shutdown or close and all serve goroutines have finished, preventing any active `/tui` handler from sending on a closed channel.

#### Scenario: In-flight TUI request during concurrent double Stop

- **WHEN** an authenticated `POST /tui` handler is waiting to deliver a request and two concurrent `Stop` calls run
- **THEN** the handler SHALL exit cleanly via the shutdown signal without sending on a closed channel or triggering a Go race warning

#### Scenario: Serve error on one listener closes server safely

- **WHEN** one listener's `Serve` goroutine exits with a non-closed error while handlers or sibling listeners are active
- **THEN** the server SHALL signal shutdown, fail the base state once, close the HTTP server, and close the request channel only after all serve goroutines exit
