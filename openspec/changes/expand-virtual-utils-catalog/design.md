# Design: Expand Curated Virtual Utility Catalog and Wire Nested Execution

## Context

See [proposal.md](./proposal.md) for motivation and prerequisite relationship to `migrate-virtual-utils-to-turtle` (C1).

Relevant current runtime dispatch and policy boundaries:
- `internal/runtime/sh.go:494-512` (`ShRuntime.execHandler`): tries built-in virtual utilities first, then falls back to `virtualHostBinaryPolicy.resolveFromDir` before delegating to `mvdan/sh`'s host `next` handler (returning `errVirtualHostBinaryDeniedExitStatus = 126` on denial at `internal/runtime/sh.go:23, 504-507`).
- `internal/runtime/sh.go:383, 446`: `StripProgramResumeToken(env)` removes `OSC7577_TOKEN` at the virtual runtime boundary so restricted scripts cannot register arbitrary host binaries for terminal restart.
- `internal/runtime/lua.go:532-550` (`luaCommandBridge.runCommand`): checks the shared virtual utility registry when `utilitiesEnabled` is true (`internal/runtime/lua.go:536-548`), otherwise delegates to `runAllowedHostBinary` (`internal/runtime/lua.go:549, 640-655`), updating `invowk.state.bin_path` (`internal/runtime/lua.go:517`).
- `internal/runtime/virtual_binary_policy.go:94-109` (`resolveFromDir`): validates `allowed_binaries`, applies `binary_lookup_mode` (`"host"` vs `"strict"`), blocks path-qualified bypasses, and records `EnvVarStateBinPath` (`INVOWK_STATE_BIN_PATH`).
- `internal/config/config_schema.cue:135-142`: `virtual.utilities.enabled` controls whether virtual utility resolution is active across virtual runtimes.

After C1 completes, `charm.land/turtle/coreutils/programs/*` provides 98 programs total: 28 already migrated in C1 plus 70 additional utilities, and `coreutils.Runtime.Exec` (`ExecFunc`) provides the hook used by `xargs`, `env`, `timeout`, `time`, and `find -exec`/`-execdir` to spawn child commands.

## Goals / Non-Goals

**Goals:**
- Audit and classify all 70 non-baseline Turtle utilities explicitly so no host-bypassing tool is exposed by accident.
- Wire `coreutils.Runtime.Exec` through a shared `virtualUtilityExecBridge` across `ShRuntime` and `LuaRuntime`.
- Expose shell-builtin-shadowed utilities (`echo`, `false`, `printf`, `pwd`, `test`, `true`) in the nested-only table (matching `turtle/shcoreutils` semantics) so `xargs`/`find -exec`/`env`/`timeout`/`time` can invoke them without requiring host-binary allowlisting.

**Non-Goals:**
- Blindly registering all 98 upstream packages without auditing `os.*` / `syscall` usage.
- Allowing `which` without a harness-aware reimplementation that checks the virtual registry and `virtualHostBinaryPolicy`.
- Exposing `env` or `xargs` as a bypass around `StripProgramResumeToken` or `INVOWK_STATE_BIN_PATH`.

## Decisions

### 1. Explicit classification of all 70 non-baseline Turtle utilities

Every `charm.land/turtle/coreutils/programs/*` package not included in C1's 28 baseline commands falls into one of four explicit buckets (`28 + 6 + 53 + 5 + 6 = 98` total upstream programs):

| Bucket | Count | Programs | Handling |
|---|---|---|---|
| **Nested-only (shell builtins)** | 6 | `echo`, `false`, `printf`, `pwd`, `test`, `true` | Registered in `nestedBuilders` only (used by `Runtime.Exec` and optionally `virtual-lua`; `mvdan/sh` keeps top-level builtin behavior in `virtual-sh`) |
| **Tier 1: Curated Allowlist (Text/Processing)** | 20 | `cmp`, `comm`, `csplit`, `diff`, `expand`, `expr`, `fold`, `join`, `nl`, `od`, `paste`, `patch`, `pr`, `sed`, `shuf`, `split`, `strings`, `tac`, `unexpand`, `yes` | Pure stdio / `fsx.FS`; register in allowlist |
| **Tier 1: Curated Allowlist (FS/Inspection)** | 10 | `chmod`, `dd`, `du`, `install`, `link`, `readlink`, `rmdir`, `stat`, `truncate`, `unlink` | `fsx.FS`-routed; register in allowlist |
| **Tier 1: Curated Allowlist (Hash/Encoding/Archive)** | 17 | `base32`, `cksum`, `compress`, `gunzip`, `gzcat`, `md5sum`, `sha1sum`, `sha224sum`, `sha256sum`, `sha384sum`, `sha512sum`, `uncompress`, `unzip`, `uudecode`, `uuencode`, `zcat`, `zip` | Pure stdio / `fsx.FS`; register in allowlist |
| **Tier 1: Curated Allowlist (Time/Env/Nesting)** | 6 | `date`, `env`, `printenv`, `time`, `timeout`, `xargs` | Uses `Runtime.Clock` / `Runtime.Environ` / `Runtime.Exec`; register with `virtualUtilityExecBridge` (`xargs -p` guarded; see Decision 3) |
| **Tier 2: Host-Metadata (Review Gate in Group 1)** | 5 | `id`, `logname`, `nproc`, `uname`, `whoami` | Read host identity/CPU metadata (`os.Getgroups`, `os.Hostname`, `runtime.NumCPU`, `USER`/`LOGNAME`). Decide per utility in Group 1 before registering |
| **Tier 3: Explicitly Excluded** | 6 | `chgrp`, `chown`, `nice`, `nohup`, `sync`, `which` | `which` calls `os.Stat` directly on host `PATH` bypassing `fsx.FS` and `allowed_binaries`; `chown`/`chgrp` mutate host ownership; `sync` flushes host OS buffers; `nice`/`nohup` manipulate host process signals/priorities |

### 2. `virtualUtilityExecBridge` architecture (`coreutils.Runtime.Exec`)

```
Nested caller (xargs / env / timeout / time / find -exec)
   |
   +--> coreutils.Runtime.Exec(ctx, ExecOpts{Name, Args, Dir, Env, Stdin, Stdout, Stderr})
           |
           +--> 1. Resolve working dir (opts.Dir or caller workDir)
           |
           +--> 2. Strip OSC7577_TOKEN and protect INVOWK_STATE_BIN_PATH in child env
           |
           +--> 3. If virtual.utilities.enabled && name in (registry U nestedBuilders):
           |         Run built-in via same invowkPolicyFS + resolved workDir
           |         (returns exit code 0 / ExitError.Code)
           |
           +--> 4. Else resolve via virtualHostBinaryPolicy.resolveFromDir(dir, opts.Name):
                     |-- Denied -> return 126 + errVirtualHostBinaryDenied
                     |-- Not found -> return 127 + err
                     +-- Allowed -> update INVOWK_STATE_BIN_PATH / invowk.state.bin_path
                                    and exec via ShRuntime next handler or runAllowedHostBinary
```

Key invariants:
- `virtualUtilityExecBridge` uses the exact same `virtualHostBinaryPolicy` instance (`internal/runtime/virtual_binary_policy.go:42-50`) so `allowed_binaries`, `binary_lookup_mode: "strict"`, absolute executable rules, and `INVOWK_STATE_BIN_PATH` / `invowk.state.bin_path` behave identically for direct and nested invocations.
- When `virtual.utilities.enabled: false`, step 3 is skipped so nested commands like `xargs cat` do not bypass `allowed_binaries` via the utility registry.
- When `env` modifies environment variables (`env FOO=bar cmd`), `virtualUtilityExecBridge` re-applies `StripProgramResumeToken` (`internal/runtime/sh.go:383, 446`) and preserves reserved `INVOWK_STATE_BIN_PATH` precedence before launching a host binary.
- When `opts.Dir` is supplied (for example, `find -execdir`), `invowkPolicyFS` resolves any relative paths inside the nested built-in against that effective `Dir`, and `resolveFromDir(dir, opts.Name)` validates any host binary resolved from that directory.

### 3. Guarding `xargs -p` direct TTY access

Upstream `charm.land/turtle/coreutils/programs/xargs` opens `/dev/tty` via `os.Open(ttyPath())` when `-p` (`--interactive`) is passed. In non-interactive or restricted capture contexts, Invowk's adapter wrapper MUST either reject `-p`/`--interactive` cleanly with an explicit error or permit it only when attached to an interactive terminal session, preventing silent host-device access outside `invowkPolicyFS`.

## Risks / Trade-offs

- **[Risk] Host binary shadowing when expanding from 28 to ~80+ built-in utilities** -> Mitigation: Only commands on the audited allowlist are registered; `virtual.utilities.enabled: false` disables the catalog completely; document the full built-in list clearly in `website/docs/runtime-modes/virtual.mdx` so users know which names shadow host binaries.
- **[Risk] New upstream Turtle utilities introducing direct `os.*` calls in future upgrades** -> Mitigation: Group 1 adds an automated source/dependency audit test checking registered `coreutils/programs/*` packages against unexpected `os.*` / `os/exec` / `syscall` usage on version bumps.
- **[Risk] Binary size growth from importing ~50-60 extra packages** -> Mitigation: Baseline measurement from C1 Spike B (~80 packages) guides whether Tier 1 stays unified or drops rare/heavy tools (`csplit`, `pr`, `od`, etc.).
- **[Risk] Environment/token spoofing via `env` + `Exec`** -> Mitigation: `virtualUtilityExecBridge` strips `OSC7577_TOKEN` and protects reserved `INVOWK_*` state keys immediately before every host-process launch.

## Maintainer decisions

- **2026-12-03**: Defer catalog expansion and nested `Runtime.Exec` wiring to this follow-up change (`expand-virtual-utils-catalog`) after `migrate-virtual-utils-to-turtle` stabilizes on the 28-utility baseline.
- **2026-12-03**: Never blindly register all 98 upstream utilities; maintain an explicit audited allowlist excluding host-bypassing tools such as `which`.
- **2026-12-03**: Route all nested executions (`xargs`, `env`, `timeout`, `time`, `find -exec`/`-execdir`) through a shared bridge honoring both the utility registry and `virtualHostBinaryPolicy`.

## Open questions

- **Tier 2 host-metadata utilities (`id`, `logname`, `nproc`, `uname`, `whoami`)**: Decide in Group 1 whether read-only host metadata queries (`uname`, `nproc`, `whoami`) belong in the curated allowlist or remain excluded to avoid implicit host-environment leakage.
- **`xargs -p` policy**: Decide whether to forbid `-p`/`--interactive` unconditionally in the `xargs` adapter or allow it only under interactive (`-i`) terminal sessions.
- **Binary-size budget from Spike B**: Confirm whether the ~80-package binary delta measured during C1 Spike B justifies keeping all 53 Tier 1 utilities or trimming low-frequency tools (`csplit`, `pr`, `compress`).
- **Harness-native `which`**: Decide in a future change whether to implement a custom Invowk `which` built-in backed by the utility registry + `virtualHostBinaryPolicy` instead of leaving `which` excluded.
