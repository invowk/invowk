# Design: Migrate Built-in Virtual Utilities from u-root to `charmbracelet/turtle`

## Context

See [proposal.md](./proposal.md) for motivation and breaking-change summary.

Today, Invowk's virtual runtimes (`virtual-sh` and `virtual-lua`) share a 28-utility registry in `internal/uroot/`:
- `internal/uroot/registry.go:130-166` (`BuildDefaultRegistry`) registers 12 upstream `github.com/u-root/u-root` wrappers and 16 custom Go implementations (~17,096 lines total across production and test files).
- `internal/uroot/registry.go:91-125` (`Registry.Run`) splits combined short flags with `unixflag.ArgsToGoArgs` for custom tools and calls `validateUrootCommandPathArgs` (`internal/uroot/registry.go:119-125`).
- Because `u-root` utilities call `os.*` directly, `internal/uroot/registry_operands.go:58-71, 142-184` (`urootOperandRules`, `urootCommandOperands`) re-parses command flags, resolves operands, validates `gzip` derived outputs and `rm` `.`/`..` operands, rebuilds `argv`, and verifies round-trip parsing before running the upstream command.
- `internal/uroot/registry_derived.go:126-196, 328-394` (`checkUrootDerivedPaths`, `cpDerivedPaths`, `tarDerivedPaths`) pre-walks `cp -r` trees and double-reads `tar -x` archives to predict derived writes.
- Individual wrappers carry extra workarounds: `internal/uroot/cp.go:45-83` (self-copy guard), `internal/uroot/rm.go:43-89` (`.`/`..` guard), `internal/uroot/tar.go:50-67` (custom `tar -c` implementation bypassing `u-root` v0.16.0 bugs), and `internal/uroot/ln.go:45-100` (directory-overwrite guard and literal symlink target preservation).
- `internal/uroot/handler.go:28-52, 80-104` (`HandlerContext`, `ResolvePath`, `ResolveNoFollowPath`) bridges `mvdan/sh` context (`interp.HandlerCtx`) and Invowk's `virtualPathValidator` (`internal/runtime/virtual_policy.go:309-323` and `internal/runtime/virtual_path_nofollow.go:100-120`).
- Both `ShRuntime` (`internal/runtime/sh.go:494-563`, `execHandler` / `tryUrootBuiltin`) and `LuaRuntime` (`internal/runtime/lua.go:532-550, 658-689`, `luaCommandBridge.runCommand` / `runVirtualUtility`) dispatch built-ins through this same registry, toggled by `virtual.utilities.enabled` (`internal/config/config_schema.cue:135-142`).
- `mvdan/sh` itself already enforces per-operation path validation via `openHandler`, `readDirHandler`, and `statHandler` (`internal/runtime/virtual_policy.go:751-792`).
- `formal/alloy/VirtualPathHarness.als:58-91` binds its formal correspondence rows strictly to `internal/runtime/virtual_policy.go`, `internal/runtime/virtual_path_nofollow.go`, `internal/runtime/virtual_workdir.go`, and `pkg/invowkfile/`—zero correspondence rows point to `internal/uroot/`. Only prose comments at `formal/alloy/VirtualPathHarness.als:51-56, 82` reference `registry_derived.go` as a pre-check-only caveat.
- Outside `internal/uroot/`, only `tests/cli/testdata/virtual_uroot_error_handling.txtar:1-57` and `website/docs/runtime-modes/virtual.mdx:103-107` reference the `[uroot]` diagnostic prefix.

## Goals / Non-Goals

**Goals:**
- Validate feasibility, binary size, and edge-case compatibility empirically via **Spike B** before altering production code.
- Replace all 28 built-in utilities with `charm.land/turtle/coreutils/programs/*` routed through a policy-enforcing `fsx.FS` implementation (`invowkPolicyFS`) backed by `virtualPathValidator`.
- Remove `github.com/u-root/u-root` (and its transitive production dependencies `u-root/uio`, `pierrec/lz4/v4`), `registry_operands.go`, `registry_derived.go`, and custom command implementations.
- Keep `virtual-sh` and `virtual-lua` behavior unified over the same registry and `invowkPolicyFS`.
- Keep `coreutils.Runtime.Exec` disabled (`nil`, fail-closed) in this phase.

**Non-Goals:**
- Replacing `mvdan.cc/sh/v3` (`charmbracelet/turtle` is built on top of `mvdan/sh`, not a shell interpreter).
- Importing `charm.land/turtle/shcoreutils` (its `shcoreutils.New()` wires `coreutils.SystemRuntime(dir)` with `fsx.SystemFS("")`, bypassing virtual filesystem policy and excluding `virtual-lua`).
- Adding new utilities beyond the baseline 28 or enabling nested execution via `Runtime.Exec` (deferred to `expand-virtual-utils-catalog`).

## Decisions

### 1. Direct `turtle/coreutils` + `turtle/fsx` integration (excluding `shcoreutils`)

```
virtual-sh (mvdan/sh) --------+
                              +--> vutils.Registry.Run(ctx, name, args)
virtual-lua (invowk.cmd) -----+         |
                                        +--> invowkPolicyFS (implements fsx.FS)
                                        |      |-- follow:   virtualPathValidator.validate
                                        |      +-- nofollow: virtualPathValidator.validateNoFollow
                                        |
                                        +--> coreutils.Runtime{
                                               FS:         policyFS,
                                               WorkingDir: dir,
                                               Environ:    restrictedEnvFn,
                                               Stdin/Out/Err: streams,
                                               Exec:       nil, // fail-closed in C1
                                             }
                                        |
                                        +--> charm.land/turtle/coreutils/programs/<cmd>
```

Instead of wrapping `shcoreutils`, Invowk instantiates `coreutils.Runtime` directly per invocation so every utility executes against `invowkPolicyFS` and the runtime's isolated `Stdin`/`Stdout`/`Stderr`/`Environ`/`WorkingDir`/`Umask`/`Clock`.

### 2. Method-by-method `invowkPolicyFS` (`fsx.FS`) enforcement contract

Every method validates path arguments relative to `workDir` and passes the validator-returned resolved OS path to `os.*` / `fsx.SystemFS`:

| `fsx` Interface / Method | Validator Call | Semantics & Notes |
|---|---|---|
| `fs.FS.Open(name)` | `validate(workDir, name)` | Follows links; opens resolved path read-only |
| `fsx.WriteFS.OpenFile(name, flag, perm)` | `validate(workDir, name)` | Follows links; opens/creates resolved path |
| `fs.StatFS.Stat(name)` | `validate(workDir, name)` | Follows links; stats resolved path without opening (safe on FIFOs) |
| `fsx.MkdirFS.Mkdir(name, perm)` | `validate(workDir, name)` | Follows parent links; creates resolved directory |
| `fsx.ChmodFS.Chmod(name, mode)` | `validate(workDir, name)` | Follows links; mutates permissions on resolved path |
| `fsx.ChtimesFS.Chtimes(name, atime, mtime)` | `validate(workDir, name)` | Follows links; mutates timestamps on resolved path |
| `fsx.ChownFS.Chown(name, uid, gid)` | `validate(workDir, name)` | Follows links; optional capability for parity |
| `fs.ReadLinkFS.Lstat(name)` | `validateNoFollow(workDir, name)` | Inspects link itself without following last component |
| `fs.ReadLinkFS.ReadLink(name)` | `validateNoFollow(workDir, name)` | Reads link target without following last component |
| `fsx.RemoveFS.Remove(name)` | `validateNoFollow(workDir, name)` | Removes link/entry itself without removing target |
| `fsx.RenameFS.Rename(oldName, newName)` | `validateNoFollow(old)` + `validateNoFollow(new)` | Moves link itself; does not follow destination link component |
| `fsx.SymlinkFS.Symlink(oldName, newName)` | `validateNoFollow(workDir, newName)` | Preserves `oldName` target verbatim (matching `internal/uroot/ln.go:84-94`) |
| `fsx.LinkFS.Link(oldName, newName)` | `validate(oldName)` + `validateNoFollow(newName)` | Both hard-link source and link name must resolve inside allowed roots |
| `fsx.SyncFS` | *Not implemented* | Intentionally omitted (host-wide sync is out of scope; `fsx` treats absence as no-op) |

Rationale over pre-simulation: pre-simulation in `registry_operands.go` and `registry_derived.go` duplicated upstream flag parsing and created TOCTOU/divergence risk. Per-operation enforcement closes the pre-check-only gap noted in `formal/alloy/VirtualPathHarness.als:51-56`, matches `mvdan/sh` (`internal/runtime/virtual_policy.go:751-792`) and `virtual-lua` (`internal/runtime/lua_io.go`), unblocks `cp -P` and `tar -x` from stdin/pipes under `restricted` access, and automatically protects future utilities. Trade-off: mid-command denials in `cp -r` or `tar -x` leave earlier valid in-root writes on disk while guaranteeing zero access outside allowed roots.

### 3. Baseline 28-utility registry mapping

All 28 commands in `internal/uroot/registry.go:130-166` map 1:1 to `charm.land/turtle/coreutils/programs/*`:

- Previously `u-root` wrappers (12): `base64`, `cat`, `cp`, `find`, `gzip`, `ls`, `mkdir`, `mv`, `rm`, `shasum`, `tar`, `touch`.
- Previously custom implementations (16): `basename`, `cut`, `dirname`, `grep`, `head`, `ln`, `mktemp`, `realpath`, `seq`, `sleep`, `sort`, `tail`, `tee`, `tr`, `uniq`, `wc`.

### 4. Exit codes, diagnostics, and `Runtime.Exec` fail-closed posture

- Turtle utilities write standard POSIX/GNU errors directly to `coreutils.Runtime.Stderr` (no `[uroot]` prefix) and return `*coreutils.ExitError{Code: code}` (typically `1` for runtime errors, `2` for usage errors).
- `ShRuntime` maps `*coreutils.ExitError` to `interp.ExitStatus(exitErr.Code)` (preserving context cancellation errors unchanged).
- `LuaRuntime`'s `runVirtualUtility` (`internal/runtime/lua.go:658-689`) maps `*coreutils.ExitError` to its numeric `Code` (fixing the current hardcoded `return 1, err` at `internal/runtime/lua.go:686` so usage errors report `2` consistently across `virtual-sh` and `virtual-lua`).
- `coreutils.Runtime.Exec` stays `nil` in this change so `find -exec` / `-execdir` fails closed until `expand-virtual-utils-catalog` wires the `virtualUtilityExecBridge`.

### 5. Spike B (Go/No-Go Gate) Verification Plan

Before executing Groups 2-5, a disposable prototype (off the main tree or in a throwaway branch) MUST test five empirical criteria:

1. **Trailing-separator & Windows `rm -f` edge case**: Turtle's `coreutils.Runtime.FsPath()` calls `path.Clean()`, which strips trailing `/` before calling `fsx.FS.Lstat`/`Remove`. Because `internal/runtime/virtual_path_nofollow.go:15-38, 60-64` relies on raw trailing separators (`live/`, `live/.`) to emit `virtualPathNotDirectoryError` (`ENOTDIR`) before Windows `rm -f` maps `ERROR_PATH_NOT_FOUND` to `fs.ErrNotExist`, Spike B must run `virtual_path_nofollow_test.go` scenarios against Turtle `rm`, `mv`, and `ln` on Linux and Windows (via `make check-windows-build` / CI).
2. **Binary size & build time delta**: Measure stripped/unstripped `invowk` binary sizes for (a) current `u-root` baseline, (b) 28 Turtle programs, and (c) ~80 curated Turtle programs (informing `expand-virtual-utils-catalog`).
3. **Suite compatibility matrix**: Run all `tests/cli/testdata/virtual_*.txtar` and `internal/runtime/virtual_path_*_test.go` cases against `invowkPolicyFS`, classifying every diff as (a) intentional `[uroot]` / strict-flag / `cp -P` / `tar -x` contract update vs (b) bug/gap requiring an adapter shim or upstream PR.
4. **`ExitError` & `tar`/`ln`/`cp` parity**: Verify `tar -c` relative member paths, `ln -sf` on directories (`dir`, `dir/`, `dir/.`), and `cp -r` self-copy errors match specs.
5. **Upstream churn & module hygiene**: Confirm `go mod graph` has zero `github.com/u-root/u-root` production references and evaluate whether Turtle's release/PR churn has stabilized enough for production adoption.

## Risks / Trade-offs

- **[Risk] Upstream `charm.land/turtle` early `v0.x` churn and breaking API changes** -> Mitigation: Gate merge on Spike B assessment; pin exact semantic versions in `go.mod`; isolate all Turtle imports behind `internal/vutils/` (single adapter package).
- **[Risk] `FsPath()` stripping trailing separators breaks `ENOTDIR` semantics on `rm -f link/` or `mv link/ x`** -> Mitigation: Test explicitly in Spike B; if Turtle strips trailing separators before calling `fsx.FS`, either retain a minimal raw-operand pre-check for `rm`/`mv`/`ln` no-follow trailing separators or contribute an upstream fix before Group 3.
- **[Risk] Partial in-root writes on mid-command `cp -r` or `tar -x` denial** -> Mitigation: `invowkPolicyFS` guarantees zero reads/writes outside allowed roots; document partial in-root behavior clearly in Migration Notes.
- **[Risk] Binary bloat from importing many `coreutils/programs/*` packages** -> Mitigation: Quantify exact delta in Spike B (baseline 28 vs curated ~80) before finalizing import scope.
- **[Risk] Test/doc drift around `[uroot]` prefix and `internal/uroot/` references** -> Mitigation: Group 4 updates `virtual_uroot*.txtar`, `website/docs/runtime-modes/virtual.mdx`, `.agents/rules/windows.md`, `.agents/skills/uroot/`, `AGENTS.md`, and `formal/alloy/VirtualPathHarness.als` comments, verified by `make test-cli`, `make check-agent-docs`, and `python3 scripts/formal.py correspondence`.

## Maintainer decisions

- **2026-12-03**: Keep `mvdan.cc/sh/v3` as the `virtual-sh` shell interpreter; `charmbracelet/turtle` is complementary (`coreutils` + `fsx`) and does not replace `mvdan/sh`.
- **2026-12-03**: Integrate `charm.land/turtle/coreutils` and `charm.land/turtle/fsx` directly via `invowkPolicyFS`, not `charm.land/turtle/shcoreutils`.
- **2026-12-03**: Drop the `[uroot]` diagnostic prefix in favor of standard POSIX/GNU `<cmd>: ...` diagnostics and standard exit codes.
- **2026-12-03**: Replace pre-flight derived-path simulation (`registry_operands.go`, `registry_derived.go`) with per-operation `invowkPolicyFS` enforcement, prioritizing uniformity and elimination of parser-divergence bugs over atomic in-root rollback.
- **2026-12-03**: Register both `migrate-virtual-utils-to-turtle` (C1) and `expand-virtual-utils-catalog` (C2) now, while gating C1 implementation on passing **Spike B** first.
- **2026-12-03**: Keep `coreutils.Runtime.Exec = nil` (fail-closed) in C1; wire nested execution in C2.

## Open questions

- **Trailing-separator handling in Turtle `FsPath()`**: Does Turtle `rm`/`mv`/`ln` preserve trailing `/` / `/.` enough to satisfy `virtual_path_nofollow_test.go` on Windows and Unix, or does Invowk need a thin pre-check shim (or upstream PR)? *(To be answered in Spike B, Group 1.)*
- **Package naming**: Rename `internal/uroot` to `internal/vutils` (or `internal/virtualutils`), and update `.agents/rules/windows.md`, `.agents/skills/uroot/`, and `AGENTS.md` accordingly?
- **Upstream maturity & binary-size threshold**: What exact Turtle version/stability signal and binary-size ceiling will trigger the Go/No-Go sign-off after Spike B?
- **Edge-case parity for `ln` and `tar -c`**: Confirm in Spike B whether Turtle `ln -sf` on `dir`/`dir/`/`dir/.` and `tar -c` relative member paths satisfy all existing scenarios in `openspec/specs/virtual-runtime-sandbox/spec.md` without adapter shims.
