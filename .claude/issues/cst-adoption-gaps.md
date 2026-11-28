# Gaps blocking broader CST adoption of invowk

**Status: RESOLVED for G1–G7 (2026-11-28) — G8 remains deferred**
**Source: evaluation of CST (`github.com/cominotti/cst`) against `invowk` `v0.18.0` (`a4e3b2b8`) and `main` (`311cc028`, PRs #239–#245)**

## Context

CST is workstation setup tooling for a Fedora Silverblue host: interactive commands (`cst btrfs plan|apply|status ...`), commands that re-exec themselves with `sudo`, programs that `systemd` runs as root at boot and on timers, user-session services, and a project-local dev/CI task suite in `cst.invowkmod/` (`workdir: ".."`).

`v0.17.0`–`v0.18.0` closed several foundational blockers for CST (`C1` #162, `S1` #161, `S4` #172, `S3` #173, `S5a` #175, `-i`/TUI fixes #207/#215/#216/#227, SELinux Docker `:z` labeling #141, and module locking/containment/CUE `v0.18.0` #142/#188/#217/#223/#228/#231). Following that baseline, PRs **#239–#245** on `main` (`311cc028`) closed all remaining actionable adoption gaps (**G1–G7**), leaving only **G8** deferred.

## Summary

| ID | Area | Priority for CST | Track | Status | PR / Commit (`main`) |
|---|---|---|---|---|---|
| **G1** | Clean non-TTY / `NO_COLOR` output & quiet error framing | High | `C2` | Shipped | **#239** (`a6c2dcd0`) |
| **G2** | Termination signal forwarding & cleanup (`SIGTERM` / `SIGHUP`) | High | `S2` | Shipped | **#241** (`b3fd8c80`) |
| **G3** | Declarative privilege capabilities (`elevated` / `unprivileged`) | Medium | `C3` | Shipped | **#240** (`330afe34`) |
| **G4** | Raw argument passthrough (`passthrough: true`) | High | `C3` | Shipped | **#243** (`fe50a07c`) |
| **G5** | Minimum `invowk_version` constraint & fail-closed invalid `invowkfile.cue` | Medium | `C3` | Shipped | **#242** (`b277e58e`) |
| **G6** | Container runtime for project-local modules (`workdir: ".."`, mounts, SELinux) | High | New | Shipped | **#245** (`311cc028`) |
| **G7** | Standalone CLI alias completion (`completion --alias --prefix`) | Low–Medium | `C4` | Shipped | **#244** (`ff6e97d9`) |
| **G8** | System-wide config `/etc/invowk/config.cue` & root ownership checks | Deferred | Future | Deferred | — |

---

## G1 — Clean non-TTY / `NO_COLOR` output & quiet error framing (`C2`)

**Why it matters for CST:**
- CI job logs, `systemd` journal units, shell wrappers, and redirected pipelines (`cst doctor`, `cst perf`) must emit clean, parseable plain text when `stdout`/`stderr` are not a TTY or `NO_COLOR=1` / `TERM=dumb` is set.
- `cst doctor` and `cst perf` intentionally use exit status `1` for normal non-healthy verdicts (`WARN`/`ERROR` or `ATTENTION`/`BOTTLENECK`). An extra `ERROR / Exit status 1.` banner injected by invowk misleads users and breaks clean wrapper output.

**Delivered in PR #239 (`a6c2dcd0`):**
- Wrapped Invowk's own CLI `stdout`/`stderr` renderers with `colorprofile` detection and added persistent `--ivk-color=auto|always|never` (`exit 2` on invalid value), with precedence `--ivk-color` > `NO_COLOR` / `CLICOLOR_FORCE` / `TERM=dumb` > TTY detection.
- Wired `ui.color_scheme` (`auto`, `dark`, `light`) orthogonally for Glamour rendering when color is enabled, selecting Glamour's `"notty"` style when color/TTY is off.
- Kept child-process `ExecutionContext.IO` streams unwrapped so user commands observe real TTY/pipe file descriptors, and kept `invowk tui style` / `invowk tui format` explicitly opt-in to ANSI styling unless `--ivk-color=never` is passed.
- Forwarded command/built-in exit codes returning `*ExitError` with `Err == nil` (including `invowk audit` findings and declined `invowk tui confirm`) now suppress `fang`'s `ERROR / Exit status N.` frame on stderr unconditionally across both TTY and non-TTY streams.

**Adjustments vs initial suggestions:**
- No `--ivk-quiet` flag was added because quiet exit forwarding is now the default behavior whenever a wrapped command returns an exit code without an Invowk error message; `--ivk-verbose` emits a single plain status line on stderr when desired.

---

## G2 — Termination signal forwarding & cleanup (`SIGTERM` / `SIGHUP`) (`S2`)

**Why it matters for CST:**
- Long-running dev/CI tasks (`invowk cmd test e2e tier1`, `invowk cmd test quint`, `invowk cmd test mutation`, `invowk cmd ci fast-gates`) or commands invoked under `systemd`, `timeout`, or a closing terminal receive `SIGTERM` or `SIGHUP` and must not leave orphaned child processes, temporary scripts, or containers behind.

**Delivered in PR #241 (`b3fd8c80`):**
- Added platform-split signal trapping: `SIGINT` (`os.Interrupt`), `SIGTERM`, and `SIGHUP` on Unix; `os.Interrupt` on Windows.
- Isolated non-TTY native child commands on Unix in their own process group (`Setpgid: true`), forwarding termination signals to `-pgid` within a bounded grace period before `SIGKILL`. Direct controlling-TTY runs stay in the foreground terminal process group so interactive tools do not block on `SIGTTIN`/`SIGTTOU`.
- Added bounded `context.WithoutCancel` daemon `stop`/`rm` cleanup for cancelled ephemeral container runs alongside runtime temporary script cleanup before exit.
- Mapped trapped Unix signal termination to POSIX `128 + signal` exit codes (`129` `SIGHUP`, `130` `SIGINT`, `143` `SIGTERM`), while preserving per-command built-in contracts (such as `invowk tui spin` exiting `1`).

---

## G3 — Declarative privilege capabilities (`elevated` / `unprivileged`) (`C3`)

**Why it matters for CST:**
- CST strictly separates unprivileged commands (`doctor`, `perf`, `toolchains`, `plan`) from root operations (`install`, `apply`) and needs declarative checks visible in `--help`, `--ivk-dry-run`, and `invowk audit`.

**Delivered in PR #240 (`330afe34`):**
- Added `"elevated"` (`os.Geteuid() == 0` on Unix; elevated token on Windows) and `"unprivileged"` (negation of `"elevated"`) to `#CapabilityName`, evaluated in `internal/app/deps` and via `id -u` probes inside container `runtime.depends_on`.
- Rendered declared privilege capabilities uniformly in `invowk cmd <name> --help` and `invowk cmd --ivk-dry-run <name>`.
- Added `invowk audit` checks flagging commands declaring `"elevated"` whose `invowkfile.cue`, `invowkmod.cue`, `script.file`, or `env.files` are writable by non-owners (accounting for user-private-group vs shared-group/world-writable modes).

**Adjustments vs initial suggestions:**
- Invowk intentionally does **not** synthesize `INVOWK_INVOKING_USER` from `SUDO_USER`, and built-in `elevate: "sudo"` remains out of scope by security design.

---

## G4 — Raw argument passthrough (`passthrough: true`) (`C3`)

**Why it matters for CST:**
- Wrapping CST CLIs (`cst perf`, `cst sync`, `cst btrfs ...`) previously forced duplicating every downstream flag in `cst.invowkmod/invowkfile.cue` and translating `INVOWK_FLAG_*` back into CLI arguments.

**Delivered in PR #243 (`fe50a07c`):**
- Added opt-in `passthrough?: bool` on `#Command`, enforced mutually exclusive with `flags`, `args`, and child subcommands in both CUE schema validation and `ValidateCommandTree`.
- Forwarded every token after the command path verbatim (`$@`, `ARGn`/`ARGC`, `invowk.args` in Lua) — including `--help`, `-h`, unknown flags, and `--` — across direct invocation, `@source`, and `--ivk-from` while honoring pre-command `--ivk-*` global flags (including PowerShell `-File` script invocation on Windows so downstream tokens are not reparsed).
- Kept passthrough commands inspectable via `invowk help cmd <name>` without executing scripts and visually marked in `invowk cmd` listings.

---

## G5 — Minimum `invowk_version` constraint & fail-closed invalid `invowkfile.cue` (`C3`)

**Why it matters for CST:**
- CST pins `invowk` in CI while local workstations or toolboxes may run an older binary; adoption of newer schema fields or syntax errors in `cst.invowkmod/` must fail with an explicit version or parse error instead of falling back to "command not found".

**Delivered in PR #242 (`b277e58e`):**
- Added optional `invowk_version` SemVer constraints to `#Invowkmod` (`invowkmod.cue`) and `#Invowkfile` (`invowkfile.cue`).
- Evaluated `invowk_version` in a schema-less CUE pre-pass prior to strict `close({...})` schema decoding against normalized release metadata (`ldflags` or `debug.ReadBuildInfo().Main.Version`), failing with `exit 1` and an upgrade message even when newer schema fields are present; true `(devel)` builds warn and continue.
- Appended a newer-version hint when strict decoding rejects unknown fields with `field not allowed`.
- Changed `invowk cmd` resolution and execution to fail closed (`exit 1`) whenever cwd `invowkfile.cue` or a sibling `*.invowkmod` fails parse, schema, or `invowk_version` validation while `--ivk-no-cwd`/`INVOWK_NO_CWD` is off (broken cwd sources remain skipped when the switch is on).

---

## G6 — Container runtime for project-local modules (`workdir: ".."`, mounts, SELinux)

**Why it matters for CST:**
- CST lives in `<repo>/cst.invowkmod/` with `workdir: ".."` so it carries module identity (`invowkmod.cue`), config `includes` compatibility (`.invowkmod$` suffix), and `invowk validate`/`invowk audit` scope while acting on the repository root. Running CI tasks cleanly inside containers required configurable `/workspace` mounting, relative volume resolution, non-host `-w` mapping, decoupled temp scripts, and SELinux relabel control.

**Delivered in PR #245 (`311cc028`):**
- Added `workspace_mount?: { enabled?: bool, root?: "invowkfile" | "workdir", readonly?: bool, selinux_label?: "auto" | "shared" | "private" | "none" }` to `#RuntimeConfigContainerBase` (defaulting to `enabled: true`, `root: "invowkfile"` for backward compatibility).
- Endorsed `<repo>/<m>.invowkmod` + `workdir: ".."` under a hardened **3-tier physical containment model** (`filepath.EvalSymlinks`):
  - **Layer 1 (`invowk_modules/` vendored/remote and `~/.invowk/cmds/` global):** strict declaring-module root ceiling only.
  - **Layer 2 (`<cwd>/invowkfile.cue` and `<cwd>/<m>.invowkmod`, including invocations from module subdirectories):** unified `<cwd>` ceiling (admits `workspace_mount.root: "workdir"` and `./...`/`../...` volumes resolving inside `<cwd>` or module root, while rejecting escapes above `<cwd>` except explicit CLI `--ivk-workdir`).
  - **Layer 3 (`includes` in `config.cue` outside `cwd`):** disallows self-granted parent escape unless the operator sets an explicit absolute `workspace_root` on `#IncludeEntry` in `config.cue`.
- Fixed `getContainerWorkDir` so it maps `-w` strictly onto mounted container paths and never forwards an unmounted host path verbatim; resolved relative `volumes` against `invowkDir` (distinguishing Docker/Podman named volumes and Windows drive paths); and decoupled `script.file` / inline interpreter temp scripts from `invowkDir` via `:ro` `/.invowk/` mounts (with in-container `/bin/sh -c` delivery for persistent containers), so `readonly: true` and `root: "workdir"` never write into the checkout.
- Split SELinux controls by trust boundary: per-mount `workspace_mount.selinux_label` (`auto`/`shared`/`private`/`none`) controls `:z`/`:Z`/no-relabel on `/workspace` while keeping decoupled `/.invowk/` `:ro` mounts labeled when active, and operator-only `container.selinux_labeling: *"enabled" | "disabled"` in `config.cue` emits `--security-opt label=disable` cleanly.
- Added resolved mount visibility to `--ivk-dry-run`, `invowk audit` checks (module parent/absolute/SELinux opt-out findings plus sensitive host mounts in standalone `invowkfile.cue`), and updated the formal Alloy models (`ModulePathContainment.als`, `VirtualPathHarness.als`).

**Adjustments & breaking hardening vs initial suggestions:**
- **Absolute host bind-mounts blocked in all `*.invowkmod` modules:** modules can declare named volumes (`cache:/cache`) and tier-contained relative volumes, while absolute host bind-mounts in `volumes` are rejected at container execution time for all modules (preserving absolute bind-mounts on standalone `<cwd>/invowkfile.cue` with `invowk audit` warnings).
- `--security-opt label=disable` is never exposed in `invowkfile.cue` or `invowkmod.cue`; manifests can opt out of `:z` relabeling on `/workspace` (`selinux_label: "none"`), while disabling SELinux confinement remains strictly an operator choice in `config.cue`.
- Parent mounts for included modules use an explicit absolute `#IncludeEntry.workspace_root` path rather than an unbounded `allow_parent_workdir` boolean.

---

## G7 — Standalone CLI alias completion (`completion --alias --prefix`) (`C4`)

**Why it matters for CST:**
- When CST exposes an optional CLI wrapper (`exec invowk -c <cfg> --ivk-no-cwd cmd cst "$@"`), shell tab-completion must register for `cst` rather than `invowk cmd cst`.

**Delivered in PR #244 (`ff6e97d9`):**
- Added optional `--alias <name>` and `--prefix <tokens>` flags to `invowk completion` across `bash`, `zsh`, `fish`, and `powershell`.
- Generated namespace-safe completion helper identifiers that do not collide with `invowk`, prepending shell-escaped `--prefix` tokens (such as `-c /etc/cst/config.cue --ivk-no-cwd cmd cst`) to `invowk __complete` / `invowk __completeNoDesc`.
- Enforced strict input validation (`exit 2`) rejecting unsafe `--alias` characters, `--prefix` without `--alias`, or NUL/newline/unclosed-quote payloads.

---

## G8 (Deferred) — System-wide config `/etc/invowk/config.cue` & root ownership checks

- Still deferred; revisit only if `invowk` is adopted for multi-user root tooling.
- Any root ownership/permission check on config or module files (`euid == 0`) must **warn by default** (CI containers routinely run as `root` over non-root UID bind mounts) with an opt-in strict mode analogous to OpenSSH `StrictModes`.

---

## Scope boundary: why CST production paths stay out of invowk

With **G1–G7** now shipped on `main` (`311cc028`), CST keeps its production paths (`systemd` `ExecStart=` targets, root-owned copies in `/usr/local/sbin`, initramfs/degraded-boot helpers, GameMode hooks, Polkit rules, and user-session daemons) as plain standard-library Python / shell executables so core system recovery and root automation never depend on an extra external runner. `invowk` serves as CST's dev/CI orchestration layer (including containerized CI tasks via `cst.invowkmod/` + `workspace_mount`) and can now directly back an optional user-facing `cst` CLI wrapper using G1, G4, and G7.
