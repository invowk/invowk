# Design: Fix TUI Server Lifecycle Races and Virtual Binary Policy Bypass

## Context

This change addresses two high-severity defects discovered and reproduced empirically via isolated `go test -race -overlay` probes against unmodified `main`:

1. **`internal/tuiserver/server.go` concurrency hazards:**
   - `Server` embeds `*serverbase.Base` and stores `listeners []net.Listener` and `port types.ListenPort` (`internal/tuiserver/server.go:60-83`).
   - `Start()` writes `s.listeners = listeners` (`server.go:152`) and `s.port = port` (`server.go:158`) without a lock and delegates to `serveListeners(listeners)` (`server.go:159`).
   - `serveListeners()` transitions the base to `Running` (`server.go:255`) *before* launching listener goroutines and calling `s.base.AddGoroutine()` (`server.go:267`). Concurrently, `Stop()` calls `s.base.TransitionToStopping()` (`server.go:167`), `s.httpServer.Shutdown(...)` (`server.go:177`), and `s.base.WaitForShutdown()` (`server.go:180`). Under `-race`, `Stop()` calling `wg.Wait()` races `serveListeners()` calling `wg.Add(1)` when `Stop()` observes `Running` before the loop increments the WaitGroup.
   - `Stop()` also calls `s.closeRequestChannel()` immediately on the `!TransitionToStopping()` branch (`server.go:167-172`, `server.go:282-286`), and each serve goroutine calls `s.closeRequestChannel()` on serve error (`server.go:270-275`). Meanwhile `handleTUI()` (`server.go:356-365`) executes `select { case s.requestCh <- tuiReq: ... case <-s.shutdownCh: ... }`. Closing `s.requestCh` while a handler goroutine is in `select` causes a `runtime.closechan()` vs `runtime.chansend()` data race and risks `panic: send on closed channel`.
   - `internal/sshserver/server_lifecycle.go` already solves the analogous multi-lock shutdown problem with `stopMu` + `srvMu` and ordered `waitConns()`.

2. **`internal/runtime/virtual_policy.go` path-qualified host-binary bypass:**
   - Both `virtual-sh` (`internal/runtime/sh.go:513`) and `virtual-lua` (`internal/runtime/lua.go:635`) call `policy.resolve(args[0])`.
   - `virtualHostBinaryPolicy.lookup(name)` (`internal/runtime/virtual_policy.go:868-888`) branches immediately when `filepath.IsAbs(name) || strings.ContainsAny(name, "/\\")`: it only calls `os.Stat(name)` and `!info.IsDir()`, skipping both `lookupDirs()` (`L890-L907`) and `isExecutable(info)` (`L931-L936`).
   - `virtualHostBinaryPolicy.allows(name, resolved)` (`internal/runtime/virtual_policy.go:938-952`) then admits `allowed == filepath.Base(resolved)` (`L947`), so `allowed_binaries: ["git"]` admits `./git`, `/tmp/evil/git`, and even a non-executable `0o644` file named `git` in `BinaryLookupModeStrict`.
   - `sameCleanPath` (`internal/runtime/virtual_policy.go:954-956`) uses `filepath.Clean` without `filepath.EvalSymlinks`, allowing symlinks to masquerade as an allowlisted absolute path.

## Goals / Non-Goals

**Goals:**
- Make `tuiserver.Server` completely race-free under `go test -race` across concurrent `Start`, `Stop`, `ListenAddrs`, `Port`, serve errors, and in-flight `/tui` requests.
- Align `virtualHostBinaryPolicy` in `internal/runtime/virtual_policy.go` with `virtual-runtime-sandbox` requirements so path-qualified invocations cannot subvert `BinaryLookupModeStrict`, executable checks, or bare allowlist entries.

**Non-Goals:**
- Authoring a full TLA+ model and trace suite for `tuiserver` (owned by `model-server-container-and-acp-lifecycles`, which builds on top of these fixes).
- Changing `serverbase.Base` itself (its contract in `internal/core/serverbase/base.go:253-263` already documents that `AddGoroutine` must run before starting goroutines).

## Decisions

### D1. Two-lock lifecycle and shutdown-drained `requestCh` in `internal/tuiserver/server.go`
- Add `stopMu sync.Mutex` and `srvMu sync.Mutex` (plus `stopped bool` / `stopping` coordination) on `Server`:
  - `Start()` holds `srvMu` around listener publication (`s.listeners`, `s.port`), checking `s.base.State()` / aborting if `Stop()` already won, calling `s.base.AddGoroutine()` *before* `s.base.TransitionToRunning()` and spawning the serve goroutines, so any `Stop()` that observes `Running` or enters `WaitForShutdown()` strictly happens-after every `wg.Add(1)`.
  - `Stop()` acquires `stopMu` so concurrent `Stop()` callers serialize and wait for the single shutdown (`httpServer.Shutdown` + `s.base.WaitForShutdown()`) to complete before returning — no caller returns early while handlers or listeners are still tearing down.
  - `closeRequestChannel()` is called *only* after `s.base.WaitForShutdown()` (and after `httpServer.Shutdown` / `Close` has completed), guaranteeing zero active `handleTUI` goroutines remain inside `select { case s.requestCh <- tuiReq: ... }`. Individual serve-error goroutines signal `shutdownCh`, transition `base` to `Failed`, and call `s.httpServer.Close()`, leaving `closeRequestChannel()` to `Stop()` or a single post-wait cleanup path (`defer` after all serve goroutines exit, or `Stop()`).
  - `ListenAddrs()` and `Port()` read under `srvMu`.

### D2. Path-qualified binary verification and symlink canonicalization in `internal/runtime/virtual_policy.go`
- In `lookup(name)` (`L868-L888`): when `name` contains a path separator or is absolute, call `isExecutable(info)` after `!info.IsDir()`, failing with a clear non-executable error on Unix.
- Separate *how* `lookup` found a path (`fromLookupDir bool` vs path-qualified) from `allows`:
  - If resolved via `lookupDirs()`, bare names in `allowed_binaries` and `"*"` match as today.
  - If `name` was path-qualified (`filepath.IsAbs(name) || strings.ContainsAny(name, "/\\")`):
    1. Canonicalize `resolved` via `filepath.EvalSymlinks` (fail-closed if symlink resolution fails).
    2. An explicit absolute entry in `allowed_binaries` matches only when its `EvalSymlinks` path equals `resolvedReal` (or `sameCleanPath` when matching directly without symlinks, both verified physically).
    3. Under `BinaryLookupModeStrict`, a bare entry or `"*"` matches a path-qualified call **only** if `filepath.Dir(resolvedReal)` equals one of `p.lookupDirs()` (also canonicalized with `EvalSymlinks`, e.g. `/usr/bin`, `/bin`, `/usr/local/bin` on Unix).
    4. Under `BinaryLookupModeHost`, check whether path-qualified calls matching a bare entry should require `filepath.Dir(resolvedReal)` in `lookupDirs()` (`PATH`) or be denied unless listed explicitly/wildcard (see Open questions; default recommendation: require `filepath.Dir(resolvedReal)` to be in `lookupDirs()` or explicit absolute path/`"*"` so `"git"` never authorizes an arbitrary `./git` outside `PATH`!).

## Risks / Trade-offs

- **Compatibility risk (`virtualHostBinaryPolicy`)**: Existing user scripts declaring `allowed_binaries: ["git"]` without `"*"` that invoke `./git` or `/custom/bin/git` outside `PATH`/strict dirs will be denied after this fix.
  -> **Mitigation**: Audit all repository tests (`tests/cli/testdata/**`, `internal/runtime/**`) during implementation and document the explicit absolute path or `"*"` configuration.
- **Shutdown ordering risk (`tuiserver`)**: Holding `srvMu` while calling `s.base.TransitionToRunning()` must not wait on any channel that `Stop()` blocks on.
  -> **Mitigation**: Acquire `srvMu` only around non-blocking metadata updates, `AddGoroutine()`, and `TransitionToRunning()`; never hold `srvMu` across `httpServer.Shutdown()`, `WaitForShutdown()`, or `bindAll()` blocking I/O.

## Maintainer decisions

- **2026-11-30**: Prioritize fixing the PoC-reproduced `tuiserver` data races and `virtualHostBinaryPolicy` bypass in Wave 0 before modeling `TUIServerLifecycle.tla`, so the new TLA+ model captures the fixed implementation with pre-fix regression mutants cleanly.
- **2026-11-30 (approved)**: Under `BinaryLookupModeHost` with bare `allowed_binaries` entries (for example `["git"]`), deny path-qualified invocations (`./git`, `/tmp/evil/git`) unless the physically resolved executable directory (`filepath.EvalSymlinks`) is in `PATH` (`lookupDirs()`) OR the executable is explicitly listed by absolute path / `"*"`. Enforce the exact same `newVirtualHostBinaryPolicy` + `resolveFromDir` path across `internal/runtime/sh.go`, `internal/runtime/lua.go`, and `internal/runtime/lua_interactive.go`.

## Open questions

- *(Resolved 2026-11-30)* **Path-qualified calls in `BinaryLookupModeHost` with bare `allowed_binaries`**: Denied unless `filepath.Dir(EvalSymlinks(resolved))` is in `lookupDirs()` (`PATH`) or explicitly allowlisted by absolute path / `"*"`.
- *(Resolved 2026-11-30)* **Interactive launcher `ShRuntime` / `LuaRuntime` parity**: `internal/runtime/sh.go`, `internal/runtime/lua.go`, and `internal/runtime/lua_interactive.go` all construct `virtualHostBinaryPolicy` via `newVirtualHostBinaryPolicy` and resolve via `resolveFromDir`.
