# Proposal: Expand Curated Virtual Utility Catalog and Wire Nested Execution

> **Prerequisite:** Depends on [`migrate-virtual-utils-to-turtle`](../migrate-virtual-utils-to-turtle/proposal.md) being completed and archived first so all built-in virtual utilities run over `invowkPolicyFS` (`charm.land/turtle/coreutils` + `charm.land/turtle/fsx`).

## Why

Once `migrate-virtual-utils-to-turtle` moves the 28 baseline utilities onto `charm.land/turtle/coreutils` and `invowkPolicyFS`, 70 additional POSIX/GNU utilities in `charm.land/turtle/coreutils/programs/*` become available across `virtual-sh` and `virtual-lua` with minimal maintenance overhead—including everyday scripting staples such as `sed`, `diff`, `patch`, `xargs`, `date`, `stat`, `du`, `chmod`, `rmdir`, `readlink`, `expr`, `md5sum`, `sha256sum`, `zip`, and `unzip`.

However, registering all upstream packages blindly is unsafe for Invowk's virtual runtime safety harness:
- Auditing `charm.land/turtle/coreutils/programs/*` shows specific tools that bypass `fsx.FS` or host-binary policy (for example, `which` calls `os.Stat` directly on host `PATH` without consulting `allowed_binaries`, and `xargs -p` opens `/dev/tty` directly via `os.Open`).
- Utilities that launch child commands (`xargs`, `env`, `timeout`, `time`, and `find -exec`/`-execdir`) depend on `coreutils.Runtime.Exec`, which remains `nil` (fail-closed) after `migrate-virtual-utils-to-turtle` and must be bridged through both the virtual utility registry and `virtualHostBinaryPolicy`.

## What Changes

- Register a curated, audited allowlist of additional `charm.land/turtle/coreutils/programs/*` utilities alongside the 28 C1 baseline commands, shared identically by `virtual-sh` and `virtual-lua` (`invowk.cmd`/`invowk.capture`).
- Explicitly exclude utilities that bypass `fsx.FS` or `virtualHostBinaryPolicy` (`which`, `chown`, `chgrp`, `sync`, `nohup`, `nice`) and guard or restrict host-metadata tools (`id`, `uname`, `logname`, `nproc`, `whoami`) and `xargs -p` TTY prompting.
- Implement `virtualUtilityExecBridge` for `coreutils.Runtime.Exec` so nested executions from `xargs`, `env`, `timeout`, `time`, and `find -exec`/`-execdir`:
  1. Resolve first against the virtual utility registry (including shell-builtin-shadowed utilities `echo`, `printf`, `pwd`, `test`, `true`, `false`) when `virtual.utilities.enabled: true`, inheriting `invowkPolicyFS`, `WorkingDir`, and restricted environment rules.
  2. Otherwise resolve through `virtualHostBinaryPolicy` (`allowed_binaries`, `binary_lookup_mode`, and `INVOWK_STATE_BIN_PATH` / `invowk.state.bin_path` tracking), preserving `OSC7577_TOKEN` stripping and environment isolation.
- Non-breaking additive change: newly registered built-in utilities shadow host binaries of the same name only when `virtual.utilities.enabled: true` (matching existing behavior for the 28 baseline utilities); setting `virtual.utilities.enabled: false` disables the entire utility catalog and nested utility resolution.

## Capabilities

### New Capabilities

(none)

### Modified Capabilities

- `virtual-runtime-sandbox`: Add requirements for curated allowlist governance (excluding host-bypassing utilities) and nested child-command execution enforcement through the shared utility and `allowed_binaries` policies.

## Impact

- Code: virtual utility registry package (post-C1 `internal/uroot/` / `internal/vutils/`), `internal/runtime/sh.go`, `internal/runtime/lua.go`, `internal/runtime/virtual_binary_policy.go`.
- Tests & Checks: unit tests for nested `Runtime.Exec` policy enforcement, `virtual-lua` parity, `which` exclusion, and `xargs -p` guard; CLI testscript coverage (and `native_*.txtar` mirrors where applicable); binary-size budget verification.
- Docs: `website/docs/runtime-modes/virtual.mdx` and `README.md` (updated supported utility catalog and nested execution semantics).
