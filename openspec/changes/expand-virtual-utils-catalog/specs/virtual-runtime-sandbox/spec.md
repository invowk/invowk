# Spec Delta: virtual-runtime-sandbox

## ADDED Requirements

### Requirement: Curated virtual utility catalog excludes host-bypassing tools
Built-in virtual utilities SHALL be registered through an explicit, audited allowlist rather than exposing every upstream utility unconditionally. Utilities that bypass the virtual filesystem policy or host-binary policy SHALL be excluded unless replaced by a harness-backed implementation. Every allowlisted utility SHALL be exposed identically across `virtual-sh` and `virtual-lua` when `virtual.utilities.enabled: true` and disabled when `false`.

#### Scenario: Curated utilities enforce virtual filesystem policy in both virtual runtimes
- **WHEN** a restricted `virtual-sh` or `virtual-lua` script invokes an allowlisted utility such as `sed`, `diff`, `patch`, `sha256sum`, `zip`, `unzip`, `date`, `stat`, `du`, `chmod`, `rmdir`, or `readlink`
- **THEN** all filesystem reads and writes SHALL pass through the virtual filesystem policy adapter
- **THEN** any attempt to read or write outside allowed roots SHALL be denied with `virtual path denied`

#### Scenario: Host-bypassing utilities remain excluded
- **WHEN** a virtual script invokes `which git` with `virtual.utilities.enabled: true` and `allowed_binaries: []`
- **THEN** Invowk SHALL NOT dispatch `which` as a built-in virtual utility
- **THEN** the invocation SHALL fall through to host-binary policy evaluation and be denied unless `which` is explicitly allowed

#### Scenario: Disabling utilities disables the expanded catalog across both interpreters
- **WHEN** configuration sets `virtual.utilities.enabled: false`
- **THEN** neither `virtual-sh` nor `virtual-lua` (`invowk.cmd` / `invowk.capture`) SHALL resolve any utility from the curated catalog

### Requirement: Nested execution from virtual utilities enforces the host-binary and utility policies
Built-in virtual utilities that launch child commands SHALL route every nested invocation through a shared execution bridge. When `virtual.utilities.enabled: true`, the bridge SHALL resolve nested command names first against the virtual utility registry (including shell-builtin-shadowed utilities), inheriting the caller's filesystem policy, working directory, and controlled environment, and otherwise through the virtual host-binary policy.

#### Scenario: Nested invocation of a built-in utility stays inside the filesystem policy
- **WHEN** a restricted virtual script runs `find . -exec cat {} \;` or `xargs cat` with `allowed_binaries: []`
- **THEN** the nested `cat` invocation SHALL execute through the built-in utility registry without requiring host-binary allowlisting
- **THEN** any operand resolving outside allowed roots SHALL fail with `virtual path denied`

#### Scenario: Nested invocation of shell-builtin-shadowed utilities succeeds without allowlisting
- **WHEN** a restricted virtual script runs `xargs echo` or `find . -exec test -f {} \;` with `allowed_binaries: []`
- **THEN** the nested `echo` or `test` invocation SHALL resolve through the nested utility table and succeed without requiring host-binary allowlisting

#### Scenario: Nested invocation of a host binary enforces allowed_binaries and lookup mode
- **WHEN** a virtual script runs `xargs git status`, `env git status`, or `timeout 5 git status`
- **THEN** the nested `git` invocation SHALL be denied when `git` is absent from `allowed_binaries`
- **THEN** when `git` is in `allowed_binaries`, resolution SHALL obey `binary_lookup_mode`, block path-qualified bypasses such as `./git`, and record the resolved binary path in `INVOWK_STATE_BIN_PATH` (or `invowk.state.bin_path` in `virtual-lua`)

#### Scenario: Nested execution works identically from virtual-lua
- **WHEN** a `virtual-lua` script runs `invowk.capture("xargs", ...)` or `invowk.capture("find", ".", "-exec", ...)`
- **THEN** nested execution SHALL enforce the same utility registry, filesystem policy, and host-binary policy as `virtual-sh`
