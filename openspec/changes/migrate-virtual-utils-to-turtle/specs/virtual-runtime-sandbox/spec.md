# Spec Delta: virtual-runtime-sandbox

## ADDED Requirements

### Requirement: Built-in virtual utilities enforce path policy on every filesystem operation
Every filesystem operation performed by a built-in virtual utility SHALL pass through a policy-enforcing virtual filesystem adapter backed by the shared path validator and execute on the returned resolved path. Operations targeting an entry's referent SHALL use full resolution, whereas operations acting on the final component itself SHALL use no-follow resolution. Symbolic link creation SHALL preserve the target string verbatim while validating the link name.

#### Scenario: Follow operations check resolved targets
- **WHEN** a restricted virtual script runs `cat`, `cp`, `gzip`, `mkdir`, `touch`, or `tar -x` targeting a path inside an allowed root that traverses or terminates at a symbolic link or Windows junction pointing outside every allowed root
- **THEN** Invowk SHALL refuse the offending filesystem operation with `virtual path denied`
- **THEN** no file or directory outside the allowed roots SHALL be read, created, or modified

#### Scenario: No-follow operations validate without following the final component
- **WHEN** a restricted virtual script runs `rm`, `mv` (on source), or `ln` (on link name) against a symbolic link inside an allowed root whose target lies outside every allowed root
- **THEN** the operation SHALL validate the link path via no-follow resolution and act on the link itself without modifying the external target

#### Scenario: cp -P creates links under restricted access without granting external traversal
- **WHEN** a restricted virtual script runs `cp -P -r src dst` where `src` contains a symbolic link inside an allowed root
- **THEN** `cp -P` SHALL succeed in creating the symbolic link under `dst` after validating the destination link path via no-follow resolution
- **THEN** any subsequent read or write through that link to a target outside every allowed root SHALL be refused with `virtual path denied`

#### Scenario: tar -x validates each extracted entry and supports standard input or pipes
- **WHEN** a restricted virtual script runs `tar -x` from a named archive file, standard input (`-f -` or omitted `-f`), or a named pipe inside an allowed root
- **THEN** extraction SHALL succeed for entries resolving inside allowed roots and SHALL refuse any entry whose resolved destination escapes the allowed roots with `virtual path denied`, without modifying anything outside the allowed roots
- **THEN** archive entries containing `..` components or traversing intermediate symbolic links in the extraction tree SHALL be refused

#### Scenario: gzip derived output path outside allowed roots is denied
- **WHEN** a restricted virtual script runs `gzip` without `-c` or `-t` and the derived output file path resolves outside every allowed root
- **THEN** Invowk SHALL refuse the write at file creation time with `virtual path denied`, leaving files outside allowed roots untouched

### Requirement: Built-in virtual utilities emit standard diagnostics and reject unsupported flags
Built-in virtual utilities SHALL emit standard POSIX/GNU diagnostics on standard error without a `[uroot]` prefix and SHALL perform standard option parsing. Option parsing SHALL recognize `--` as the end-of-options delimiter and SHALL fail with exit status `2` when given an unsupported flag.

#### Scenario: Double dash terminates utility options
- **WHEN** a virtual script runs `rm -- -x` or `cat -- -x`, where `-x` is a file in the working directory
- **THEN** `--` SHALL terminate option parsing, `rm` SHALL remove `-x`, and `cat` SHALL print `-x` without reading standard input

#### Scenario: Unsupported utility flags fail with usage error
- **WHEN** a virtual script invokes a built-in virtual utility with an unsupported flag followed by operands
- **THEN** the utility SHALL fail with a standard usage error and exit status `2`, and no operand SHALL be read or modified

#### Scenario: Standard error diagnostics omit the u-root prefix
- **WHEN** a built-in virtual utility fails on missing operands, invalid arguments, or filesystem errors
- **THEN** standard error SHALL emit standard `<cmd>: ...` diagnostics without the `[uroot]` prefix

### Requirement: cp -r refuses copying a directory into itself
Under both `restricted` and `full` access, recursive `cp` (`-r`/`-R`) SHALL refuse copying a directory into itself or below itself (rather than running unbounded), while leaving non-self copies and merging of distinct trees unchanged.

#### Scenario: Directory copied into itself
- **WHEN** a restricted or full-access virtual script runs `cp -r d d` or `cp -r d d/sub`, where `d` is a directory inside an allowed root
- **THEN** the command SHALL fail without unbounded recursion, and nothing inside `d/sub` SHALL be copied recursively into itself

#### Scenario: Destination that names a source with another letter case
- **WHEN** a virtual script on a case-insensitive volume runs `cp -r b B`, where `b` is a directory and `B` names the same directory
- **THEN** the command SHALL refuse copying `b` into itself

#### Scenario: Copy onto the same entries
- **WHEN** a restricted virtual script runs `cp -r d .` in the directory that holds `d`
- **THEN** `d` SHALL keep its entries and their content

#### Scenario: Same-named trees are merged
- **WHEN** a restricted virtual script runs `cp -r a/s b/s d`, where `a/s` and `b/s` are directories without links and `d` is a directory
- **THEN** the command SHALL succeed, and `d/s` SHALL hold the entries of both

## MODIFIED Requirements

### Requirement: Virtual runtimes define a Go-native safety harness
Invowk SHALL define every `virtual-*` runtime as a Go-native safety harness, not as a kernel-level jail. Invowk SHALL enforce path validation and execution gating for VM-controlled operations and SHALL document that launched host binaries run as normal host processes.

#### Scenario: Host binary boundary is explicit
- **WHEN** a `virtual-sh` or `virtual-lua` runtime launches an explicitly allowed host binary
- **THEN** Invowk SHALL NOT claim that the launched process is filesystem-sandboxed by the virtual runtime
- **THEN** Invowk SHALL document that `container` is required for process-level isolation

#### Scenario: Go-native operations remain inside the harness
- **WHEN** a virtual script uses VM-controlled file I/O, shell redirection, Lua file I/O, or a built-in virtual utility
- **THEN** Invowk SHALL route the operation through the virtual runtime safety harness before touching the host filesystem

### Requirement: Path sanitization for virtual runtimes
All `virtual-*` runtimes SHALL enforce shared path sanitization for VM-controlled filesystem operations. In restricted mode, access SHALL be allowed only for implicit safe roots, standard allowed anchors, or selected-platform `virtual.filesystem.paths` mappings. In full mode, VM-controlled filesystem operations SHALL be allowed to access normalized host filesystem paths after resolver checks.

#### Scenario: Relative workdir access is allowed
- **WHEN** a `virtual-sh` or `virtual-lua` script reads `./manifest.json` inside the effective work directory, and that work directory is an allowed root ("The work directory is an allowed root unless a module declares it outside the module")
- **THEN** Invowk SHALL allow the operation after resolving and validating the final host path

#### Scenario: Module file access is allowed
- **WHEN** a virtual script loaded from an invowkmod reads a file inside the source module directory
- **THEN** Invowk SHALL allow the operation after resolving and validating the final host path

#### Scenario: Unauthorized absolute path is blocked
- **WHEN** a `virtual-sh` script attempts to read `/etc/passwd` in restricted mode without a matching anchor or selected-platform `virtual.filesystem.paths` mapping
- **THEN** Invowk SHALL fail the operation with a permission-denied diagnostic from the shared path validator

#### Scenario: Traversal out of an allowed root is blocked
- **WHEN** a virtual script uses `../`, symlinks, Windows drive syntax, UNC paths, or mixed separators to escape an allowed root
- **THEN** Invowk SHALL reject the resolved path before performing the filesystem operation

#### Scenario: Shell redirection is path checked
- **WHEN** a `virtual-sh` script redirects output to `/tmp/../etc/hosts`
- **THEN** Invowk SHALL validate the resolved target path and block the write if it escapes the allowed roots

#### Scenario: Lua file I/O is path checked
- **WHEN** a `virtual-lua` script calls `io.open` for a host path
- **THEN** Invowk SHALL validate the resolved path with the same path validator used by `virtual-sh`

#### Scenario: u-root built-ins are path checked
- **WHEN** a virtual script invokes a built-in virtual utility such as `cp`, `rm`, `cat`, or `tee`
- **THEN** Invowk SHALL ensure every filesystem call performed by the utility goes through the path-validated filesystem adapter

### Requirement: Host binary execution is denied by default
All `virtual-*` runtimes SHALL deny host binary execution unless the selected runtime configuration explicitly allows it through `allowed_binaries`, and SHALL reject non-executable files and path-qualified basename bypasses.

#### Scenario: Empty allowed binaries denies host binary
- **WHEN** a virtual runtime omits `allowed_binaries` or sets `allowed_binaries: []`
- **THEN** Invowk SHALL deny attempts to execute host binaries such as `git`, `curl`, `python`, or `node`

#### Scenario: Named allowed binary may execute
- **WHEN** a virtual runtime declares `allowed_binaries: ["git"]`
- **THEN** Invowk SHALL allow bare `git` to be resolved according to `binary_lookup_mode`
- **THEN** Invowk SHALL continue to deny non-listed host binaries

#### Scenario: Path-qualified call does not bypass bare allowlist name
- **WHEN** a virtual runtime declares `allowed_binaries: ["git"]` (without `"*"` or that exact path) and a script invokes `./git` or `/tmp/evil/git` outside the mode's allowed lookup directories
- **THEN** Invowk SHALL deny the invocation as a disallowed host binary

#### Scenario: Non-executable path is rejected on Unix
- **WHEN** a virtual script invokes a path-qualified non-executable file (`0o644`) on Unix whose basename matches `allowed_binaries`
- **THEN** Invowk SHALL deny execution rather than treating the non-executable file as a valid binary

#### Scenario: Wildcard explicitly allows all host binaries
- **WHEN** a virtual runtime declares `allowed_binaries: ["*"]`
- **THEN** Invowk SHALL allow all host binaries to resolve according to `binary_lookup_mode`
- **THEN** dry-run and documentation SHALL identify that this opts out of host-binary gating

#### Scenario: u-root built-ins do not require allowlisting
- **WHEN** a virtual script invokes a built-in virtual utility
- **THEN** Invowk SHALL allow the utility even when `allowed_binaries` is empty
- **THEN** the utility SHALL remain subject to path validation

#### Scenario: Absolute executable path is exact
- **WHEN** `allowed_binaries` contains an absolute executable path
- **THEN** Invowk SHALL allow only an executable whose physically resolved path matches that resolved allowlisted path
- **THEN** `binary_lookup_mode` SHALL NOT search alternate directories for that entry

### Requirement: Virtual paths are resolved physically before the allowed-root check
The shared path validator SHALL resolve a requested path physically before it decides: it SHALL follow every symbolic link and every Windows junction on the path, find the deepest ancestor that exists after following them, and join the missing components to that ancestor. For an operation that follows its last component, the resolved path SHALL hold no link and no `..`. Allowed roots SHALL be resolved by the same procedure. For an operation that does not follow its last component ("Operations on the last component do not follow it"), the same procedure SHALL resolve the parent directory, and the final name SHALL be joined to it as written, without being read. No part of the decision SHALL use an unresolved path, except that final name.

#### Scenario: Deep new path below a link that leaves the root
- **WHEN** an allowed root contains a symbolic link to a directory outside every allowed root, and a restricted virtual script creates a path with two or more missing components below that link
- **THEN** Invowk SHALL refuse the operation, and nothing SHALL be created outside the allowed roots

#### Scenario: Dangling link to a file outside the root
- **WHEN** an allowed root contains a symbolic link whose target does not exist and lies in an existing directory outside every allowed root, and a restricted virtual script writes to that link
- **THEN** Invowk SHALL refuse the operation, and the target SHALL NOT be created

#### Scenario: Windows junction that leaves the root
- **WHEN** an allowed root on Windows contains a junction to a directory outside every allowed root, and a restricted virtual script reads an existing file below it, creates a new file directly below it, or creates a new file two missing levels below it
- **THEN** Invowk SHALL refuse each operation, and nothing SHALL be created outside the allowed roots

#### Scenario: Shape of a resolved path
- **WHEN** the validator resolves a path for an operation that follows its last component
- **THEN** the existing part of the result SHALL hold no link, and the missing components joined to it SHALL be plain names, with no `.` and no `..`

#### Scenario: Shape of a no-follow path
- **WHEN** the validator resolves a path for an operation that does not follow its last component
- **THEN** the result SHALL be the parent directory resolved as in "Shape of a resolved path", joined with the request's final name, and the final name SHALL NOT be inspected or replaced, whether or not it is a link

#### Scenario: Every consumer uses the same resolution
- **WHEN** a path through an escaping link or junction is used in a `virtual-sh` redirection, by a built-in virtual utility, by a Lua `io` function, or by Lua `require`
- **THEN** each SHALL be refused by the same resolution and allowed-root check

### Requirement: cp from virtual-lua gets the same checks
`virtual-lua`'s `invowk.cmd` and `invowk.capture` SHALL run built-in virtual utilities (including `cp`, `tar`, `rm`, `mv`, and `ln`) through the same policy-enforced filesystem registry as `virtual-sh`, so every follow and no-follow path check above SHALL apply identically under the same access mode.

#### Scenario: cp from virtual-lua
- **WHEN** a restricted virtual-lua script runs `invowk.capture("cp", "f", "d")`, where `d/f` is a symbolic link whose target lies outside every allowed root
- **THEN** the call SHALL fail with `virtual path denied`, and the link's target SHALL NOT change

## REMOVED Requirements

### Requirement: Built-in operands are found as the built-in parses them
**Reason**: Replaced by per-operation path validation inside the `fsx.FS` policy adapter (`Built-in virtual utilities enforce path policy on every filesystem operation`), eliminating the need for pre-execution flag re-parsing and operand reconstruction.
**Migration**: Built-in utilities now parse flags natively and enforce `virtualPathValidator` on every filesystem call at execution time.

### Requirement: A double dash ends a built-in's options
**Reason**: Merged into `Built-in virtual utilities enforce path policy on every filesystem operation`; `u-root`'s `unixflag.ArgsToGoArgs` workaround is removed.
**Migration**: Native POSIX `--` end-of-options handling in the replacement utilities preserves `rm -- -x` and `cat -- -x` behavior directly.

### Requirement: gzip's output path is validated
**Reason**: Subsumed by `Built-in virtual utilities enforce path policy on every filesystem operation`, which enforces `virtualPathValidator` when `gzip` opens its derived output file via `OpenFile`.
**Migration**: `gzip` derived output paths outside allowed roots continue to fail with `virtual path denied` at file open time; standard POSIX/GNU `-S` suffix rules apply.

### Requirement: Built-in option tables follow u-root
**Reason**: `github.com/u-root/u-root` and its option-table parity scaffolding are removed.
**Migration**: Remove u-root option parity tests and replace with behavioral tests over the curated utility registry.

### Requirement: cp checks the destinations it derives before it runs
**Reason**: Pre-flight derived-path simulation was a workaround for `u-root` calling `os.*` directly; replaced by per-operation enforcement in `Built-in virtual utilities enforce path policy on every filesystem operation`.
**Migration**: Destination writes and directory creations through outside-root links/junctions are still denied with `virtual path denied` before touching external targets; valid in-root entries processed earlier in the same command are not rolled back.

### Requirement: cp checks the source links it follows before it runs
**Reason**: Pre-flight source-link enumeration was part of `u-root` derived-path prediction; replaced by per-operation enforcement when `cp` opens/stats source links through the policy filesystem.
**Migration**: Source links pointing outside allowed roots continue to fail with `virtual path denied` when dereferenced without `-P`, and are not followed with `-P`.

### Requirement: Derived paths are checked in resolved form and derived again by u-root
**Reason**: `u-root` operand rewriting and double-derivation are removed; utilities operate directly through the policy filesystem adapter on validated resolved paths.
**Migration**: No user action needed; every filesystem call executes on the validator-returned resolved path directly.

### Requirement: cp refuses a later source that does not exist when it starts
**Reason**: Prediction-stability guard existed solely so `u-root` `cp` would not read a source created mid-command outside pre-check assumptions; per-operation enforcement validates every read/write dynamically regardless of order.
**Migration**: Missing sources report standard `cp` "no such file or directory" errors, while any attempt to read or write outside allowed roots fails with `virtual path denied`.

### Requirement: cp -r does not write into a source tree of the same command
**Reason**: Multi-source cross-operand tree prediction was coupled to `u-root` pre-simulation; self-copy recursion refusal is replaced by `cp -r refuses copying a directory into itself`.
**Migration**: Copying a directory into itself or below itself remains refused; distinct trees are copied and merged normally with per-operation policy enforcement.

### Requirement: cp -P never creates a link under restricted access
**Reason**: `cp -P` was banned under `restricted` access only because pre-flight prediction could not safely handle a destination symlink created mid-command; per-operation enforcement validates link creation via `validateNoFollow` and any subsequent traversal via `validate`.
**Migration**: `cp -P` (and `cp -P -r`) now works inside allowed roots under `restricted` access, matching `ln -s` containment semantics.

### Requirement: tar -x checks every entry destination before it runs
**Reason**: Two-pass pre-scan was a workaround for `u-root` extracting directly via `os.*`; replaced by per-operation enforcement in `Built-in virtual utilities enforce path policy on every filesystem operation`.
**Migration**: Entries attempting to extract outside allowed roots or through escaping links/junctions continue to fail with `virtual path denied` and never touch external targets; earlier valid in-root entries in the same archive are not rolled back.

### Requirement: tar -x reads its archive ahead only from a regular file
**Reason**: Single-pass extraction through the policy filesystem removes the two-read constraint and `u-root`'s `ArgsToGoArgs` lone-`-` limitation.
**Migration**: `tar -x` now supports regular files, named pipes, and standard input (`-f -` or omitted `-f`) under both `restricted` and `full` access.
