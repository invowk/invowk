# Proposal: Fix TUI Server Lifecycle Races and Virtual Binary Policy Bypass

## Why

Two isolated PoCs executed with `go1.27.4` on unmodified `main` exposed concrete concurrency and security gaps in unmodelled subsystems:

1. **TUI Server data races (`internal/tuiserver/server.go`)**: Under `go test -race`, racing `Start()`/`Stop()` and concurrent `Stop()` calls during an in-flight `POST /tui` request triggers two Go data races:
   - `Stop()` closes `s.requestCh` immediately via `closeRequestChannel()` when `!s.base.TransitionToStopping()` (`server.go:167-172`, `server.go:282-286`) while an HTTP handler inside `handleTUI` may still be executing `case s.requestCh <- tuiReq:` (`server.go:357`) — a `runtime.closechan()` vs `runtime.chansend()` race and latent `send on closed channel` panic.
   - `serveListeners()` transitions `s.base` to `Running` (`server.go:255`) before registering goroutines via `s.base.AddGoroutine()` (`server.go:267`), so a concurrent `Stop()` can pass `TransitionToStopping()` and call `s.base.WaitForShutdown()` (`wg.Wait()`, `server.go:180`) concurrently with `wg.Add(1)` (`sync.WaitGroup` data race). In addition, `s.listeners` and `s.port` are published (`server.go:152,158`) and read (`server.go:169,189,199`) without synchronization.
2. **Virtual host binary policy bypass (`internal/runtime/virtual_policy.go`)**: When `allowed_binaries: ["git"]` and `binary_lookup_mode: "strict"` are configured, `virtualHostBinaryPolicy.resolve("git")` enforces strict directory lookup and executable bits, whereas path-qualified invocations such as `./git` or `/tmp/evil/git` bypass both `lookupDirs()` and `isExecutable()` (`virtual_policy.go:868-878`) and are admitted by `allows()` via `allowed == filepath.Base(resolved)` (`virtual_policy.go:947`), even for non-executable `0o644` files.

## What Changes

- **TUI server lifecycle hardening (`internal/tuiserver/server.go`)**:
  - Serialize `Stop()` with a dedicated `stopMu` and protect listener/state publication (`s.listeners`, `s.port`, `s.httpServer`) with a lifecycle mutex (`srvMu`), mirroring the proven pattern in `internal/sshserver/server_lifecycle.go`.
  - Register HTTP serve goroutines (`s.base.AddGoroutine()`) before `s.base.TransitionToRunning()` (or while holding `srvMu` / stopping guard) so `WaitForShutdown()` can never race `AddGoroutine()`.
  - Close `s.requestCh` strictly after `s.httpServer.Shutdown` / `Close` and `s.base.WaitForShutdown()` have drained every active `handleTUI` goroutine — never on a losing `Stop()` path or directly inside an individual listener's `Serve` error goroutine while sibling listeners or handlers remain active.
- **Virtual binary policy hardening (`internal/runtime/virtual_policy.go`)**:
  - Enforce `isExecutable(info)` on Unix for path-qualified binary lookups (`lookup(name)`).
  - Restrict bare `allowed_binaries` names (e.g., `"git"`) so they match only binaries resolved from configured lookup directories (`lookupDirs()`), or (in `strict` mode) path-qualified paths whose physically resolved directory (`filepath.EvalSymlinks`) is one of the strict platform directories.
  - Resolve symlinks (`filepath.EvalSymlinks`) when matching explicit absolute entries in `allowed_binaries` so a symlink cannot spoof an allowlisted path.
- **BREAKING / Security alignment**: Scripts running under `virtual-sh` or `virtual-lua` with `allowed_binaries: ["git"]` (without `"*"` or an explicit absolute path) can no longer execute arbitrary `./git` or `/tmp/.../git` paths by matching only the basename.

### Migration notes

If a command intentionally invokes a non-system binary by relative or custom path in `virtual-sh` or `virtual-lua`, declare that explicit absolute path in `allowed_binaries` or opt in with `allowed_binaries: ["*"]` (under `binary_lookup_mode: "host"`).

## Capabilities

### New Capabilities

- `tui-server-lifecycle`: Specifies race-free lifecycle, listener publication, WaitGroup registration ordering, and request-channel shutdown draining for `internal/tuiserver`.

### Modified Capabilities

- `virtual-runtime-sandbox`: Tightens `Host binary execution is denied by default` and `Binary lookup mode controls allowed binary resolution` so path-qualified invocations cannot bypass `binary_lookup_mode` or executable-bit checks via basename matching.

## Impact

- Code: `internal/tuiserver/server.go`, `internal/runtime/virtual_policy.go` (and callers `internal/runtime/sh.go`, `internal/runtime/lua.go`, `internal/runtime/lua_interactive.go` inspected for parity).
- Tests: deterministic `-race` unit tests in `internal/tuiserver/` and unit/testscript coverage in `internal/runtime/`.
- Docs: clarify path-qualified binary behavior in virtual runtime security docs (`website/`) if needed.
