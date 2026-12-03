# Proposal: Migrate Built-in Virtual Utilities from u-root to `charmbracelet/turtle`

> **Status: Gated on Spike B (Go/No-Go).** Architecture and breaking spec deltas are captured here, while code implementation (Groups 2-5) MUST NOT begin until Task Group 1 (Spike B) passes empirical validation of `invowkPolicyFS`, binary-size impact, and upstream `charm.land/turtle` stability.

## Why

`internal/uroot/` currently spans ~17,096 lines of Go (4,516 production + 12,580 test) to maintain 28 built-in utilities for `virtual-sh` and `virtual-lua`: 12 wrappers around `github.com/u-root/u-root` and 16 custom implementations. Because `u-root` performs direct `os.*` calls without an injectable filesystem interface, Invowk carries ~1,000 lines of fragile pre-execution flag re-parsing, operand round-tripping, and derived-path simulation (`internal/uroot/registry_operands.go` and `internal/uroot/registry_derived.go`), alongside artificial restrictions (`cp -P` banned under `restricted` access, `tar -x` restricted to regular files read twice, and a custom `tar -c` rewrite).

`charm.land/turtle/coreutils` and `charm.land/turtle/fsx` (Apache-2.0, zero external dependencies, cross-platform CI on Linux, macOS, and Windows) implement all 28 baseline utilities over an injectable `fsx.FS` filesystem interface and an isolated per-invocation `coreutils.Runtime`. Routing every utility filesystem call through an Invowk `fsx.FS` policy adapter (`invowkPolicyFS`) eliminates pre-execution operand simulation, aligns virtual utility enforcement with `mvdan/sh` and `virtual-lua`, and removes `github.com/u-root/u-root` (plus transitive `u-root/uio` and `pierrec/lz4/v4` dependencies) from the production build. `charmbracelet/turtle` is complementary to `mvdan.cc/sh/v3`—`virtual-sh` continues to use `mvdan/sh` for shell parsing and execution, and Invowk imports `turtle/coreutils` + `turtle/fsx` directly rather than `turtle/shcoreutils` (which hardcodes `fsx.SystemFS("")`).

## What Changes

- **Spike B (Go/No-Go Gate)**: Before modifying production code, run a disposable spike to verify `invowkPolicyFS` against trailing-separator/no-follow edge cases (`rm -f link/` on Windows), measure binary size and build-time delta, test compatibility against existing `virtual_path_*` and `virtual_uroot_*` suites, and evaluate upstream `charm.land/turtle` stabilization beyond early `v0.2.x` churn.
- Replace the 12 `u-root` wrappers and 16 custom utility implementations in `internal/uroot/` (proposed rename to `internal/vutils/`) with the 28 matching `charm.land/turtle/coreutils/programs/*` packages backed by `invowkPolicyFS` (`fsx.FS`) implementing `virtualPathValidator` enforcement on every filesystem operation.
- Remove `github.com/u-root/u-root` from `go.mod`, delete `registry_operands.go`, `registry_derived.go`, and `u-root` flag-table parity scaffolding, and share the new registry identically across `virtual-sh` (`ShRuntime`) and `virtual-lua` (`LuaRuntime` via `invowk.cmd`/`invowk.capture`).
- Keep `coreutils.Runtime.Exec` set to `nil` (fail-closed) in this change; nested command execution (`find -exec`/`-execdir`, `xargs`, `env`, `timeout`, `time`) and expanding the catalog beyond the 28 baseline utilities are scoped to the follow-up change `expand-virtual-utils-catalog`.
- **BREAKING**: Remove the Invowk-specific `[uroot]` diagnostic prefix from virtual utility error output; built-in utilities now emit standard POSIX/GNU diagnostics (`<cmd>: ...`) and standard exit codes (`1` for operational errors, `2` for usage errors).
- **BREAKING**: Replace silent ignoring of unknown GNU flags with standard POSIX/GNU option validation; passing unsupported flags now fails with a usage error and exit status `2`.
- **BREAKING**: Replace pre-execution derived-path prediction and atomic refusal for `cp -r` and `tar -x` under `restricted` access with per-operation `invowkPolicyFS` enforcement. Nothing outside allowed roots is ever read or written, `cp -P` symlink creation and `tar -x` from stdin/pipes now work under `restricted`, and valid in-root entries processed before a denied entry in `cp -r` or `tar -x` are no longer rolled back pre-flight.

## Migration notes

- **Diagnostic prefix removed**: Any script, automation, or test matching `[uroot] <cmd>:` on `stderr` must be updated to match `<cmd>:` or inspect the command exit code instead.
- **Strict flag parsing**: Scripts passing unsupported GNU flags to virtual utilities (for example, flags previously ignored silently by custom `internal/uroot/` tools) will now fail with exit status `2`; remove unsupported flags or replace them with supported POSIX/GNU flags.
- **`cp -P` and `tar -x` under `restricted` access**: `cp -P` (including recursive `-P -r`) and `tar -x` reading from standard input or named pipes are now permitted under `restricted` access. Traversing outside allowed roots remains blocked with `virtual path denied` and never modifies files outside allowed roots, though valid in-root entries written earlier in the same `cp -r` or `tar -x` invocation remain on disk if a later entry is denied.

## Capabilities

### New Capabilities

(none)

### Modified Capabilities

- `virtual-runtime-sandbox`: Replace u-root operand/derived-path pre-simulation requirements with per-operation `invowkPolicyFS` (`fsx.FS`) path enforcement, standard POSIX/GNU diagnostics (dropping `[uroot]`), and strict option validation across the 28 baseline virtual utilities in `virtual-sh` and `virtual-lua`.

## Impact

- Dependencies: `go.mod`, `go.sum` (add pinned `charm.land/turtle/coreutils` and `charm.land/turtle/fsx`; remove `github.com/u-root/u-root`, `github.com/u-root/uio`, and `github.com/pierrec/lz4/v4` from production dependencies).
- Code: `internal/uroot/` (refactor/rename to `internal/vutils/`), `internal/runtime/sh.go`, `internal/runtime/lua.go`, `internal/runtime/virtual_policy.go`, `internal/runtime/virtual_path_nofollow.go`.
- Formal verification: `formal/alloy/VirtualPathHarness.als` (comment updates only; model predicates and correspondence bindings remain intact).
- Tests, docs, and agent guidance: `tests/cli/testdata/virtual_uroot*.txtar`, `website/docs/runtime-modes/virtual.mdx`, `.agents/rules/windows.md`, `.agents/skills/uroot/`, `AGENTS.md`.
