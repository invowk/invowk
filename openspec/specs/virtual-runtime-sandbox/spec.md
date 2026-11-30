# virtual-runtime-sandbox Specification

## Purpose
Despite the directory name, this spec defines the Go-native safety harness shared by the virtual runtimes (virtual-sh and virtual-lua), which is explicitly not a sandbox. It covers the shared utility-command config namespace, path sanitization, host binaries denied unless listed in allowed_binaries, binary lookup modes, and environment control. Allowed host binaries run as native host processes, and the harness gates path access without being a kernel jail; execution isolation is the container runtime's responsibility.

## Requirements

### Requirement: Virtual runtimes define a Go-native safety harness
Invowk SHALL define every `virtual-*` runtime as a Go-native safety harness, not as a kernel-level jail. Invowk SHALL enforce path validation and execution gating for VM-controlled operations and SHALL document that launched host binaries run as normal host processes.

#### Scenario: Host binary boundary is explicit
- **WHEN** a `virtual-sh` or `virtual-lua` runtime launches an explicitly allowed host binary
- **THEN** Invowk SHALL NOT claim that the launched process is filesystem-sandboxed by the virtual runtime
- **THEN** Invowk SHALL document that `container` is required for process-level isolation

#### Scenario: Go-native operations remain inside the harness
- **WHEN** a virtual script uses VM-controlled file I/O, shell redirection, Lua file I/O, or a u-root built-in
- **THEN** Invowk SHALL route the operation through the virtual runtime safety harness before touching the host filesystem

### Requirement: Virtual config namespace controls shared utility commands
Invowk SHALL expose shared virtual-family configuration under `virtual`. The `virtual` config namespace SHALL NOT make `virtual` a valid runtime selector.

#### Scenario: Family-level utility config defaults to enabled
- **WHEN** generated config or effective config includes the virtual-family settings
- **THEN** Invowk SHALL use `virtual.utilities.enabled: true` by default

#### Scenario: Virtual config namespace is distinct from runtime selection
- **WHEN** config declares `virtual.utilities.enabled`
- **THEN** runtime selection SHALL continue to use the explicit `virtual-sh` or `virtual-lua` runtime names

#### Scenario: Disabling utilities affects both virtual interpreters
- **WHEN** config sets `virtual.utilities.enabled: false`
- **THEN** `virtual-sh` SHALL NOT resolve Invowk-provided external-style utility commands from the shared virtual utility set
- **THEN** `virtual-lua` SHALL NOT expose those utility commands through `invowk.cmd` or `invowk.capture`
- **THEN** host binary execution SHALL remain governed by `allowed_binaries` and `binary_lookup_mode`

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
- **WHEN** a virtual script invokes a u-root built-in such as `cp`, `rm`, `cat`, or `tee`
- **THEN** Invowk SHALL ensure the built-in uses path-validated filesystem operations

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
- **WHEN** a virtual script invokes a u-root built-in
- **THEN** Invowk SHALL allow the built-in even when `allowed_binaries` is empty
- **THEN** the built-in SHALL remain subject to path validation

#### Scenario: Absolute executable path is exact
- **WHEN** `allowed_binaries` contains an absolute executable path
- **THEN** Invowk SHALL allow only an executable whose physically resolved path matches that resolved allowlisted path
- **THEN** `binary_lookup_mode` SHALL NOT search alternate directories for that entry

### Requirement: Binary lookup mode controls allowed binary resolution
Invowk SHALL support `binary_lookup_mode` for virtual runtimes with allowed values `"host"` and `"strict"`. The default SHALL be `"host"`.

#### Scenario: Host lookup mode uses full effective PATH
- **WHEN** a virtual runtime allows `git` and omits `binary_lookup_mode`
- **THEN** Invowk SHALL use `"host"` lookup mode
- **THEN** Invowk SHALL resolve `git` from the effective host `PATH` visible to the runtime

#### Scenario: Strict lookup mode uses hardcoded system paths
- **WHEN** a virtual runtime declares `binary_lookup_mode: "strict"`
- **THEN** Invowk SHALL resolve bare allowed binary names only from hardcoded platform system paths
- **THEN** Invowk SHALL NOT use user-writable PATH entries such as home-bin directories or Windows AppData shims

#### Scenario: Strict lookup mode blocks path-qualified binaries outside system paths
- **WHEN** a virtual runtime declares `binary_lookup_mode: "strict"` and `allowed_binaries: ["git"]` (or `["*"]`) and a script invokes `./git` or `/tmp/evil/git`
- **THEN** Invowk SHALL deny the invocation unless the physically resolved executable lies directly inside a hardcoded strict platform directory or is explicitly listed by absolute path

#### Scenario: Invalid lookup mode is rejected by schema or validation
- **WHEN** a virtual runtime declares `binary_lookup_mode: "custom"`
- **THEN** Invowk SHALL reject the configuration before execution

#### Scenario: Resolved host binary path is exposed
- **WHEN** a virtual runtime resolves and launches an allowed host binary
- **THEN** `virtual-sh` SHALL expose the resolved executable path as `INVOWK_STATE_BIN_PATH`
- **THEN** `virtual-lua` SHALL expose the resolved executable path as `invowk.state.bin_path`

### Requirement: Virtual runtime environment is controlled
Virtual runtimes SHALL pass host binaries the same effective environment constructed for the virtual runtime after Invowk environment inheritance, filtering, and internal variable injection. User-provided environment values SHALL NOT override Invowk-reserved `INVOWK_` state variables.

#### Scenario: Inherited environment obeys existing env policy
- **WHEN** a virtual runtime uses `env_inherit_mode: "allow"`
- **THEN** host binaries launched from that runtime SHALL only receive the allowed host variables plus Invowk-injected variables and configured command environment

#### Scenario: Reserved state variables cannot be spoofed
- **WHEN** user configuration attempts to set `INVOWK_STATE_BIN_PATH`
- **THEN** Invowk SHALL keep its own generated state value authoritative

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
- **WHEN** a path through an escaping link or junction is used in a `virtual-sh` redirection, by a u-root built-in, by a Lua `io` function, or by Lua `require`
- **THEN** each SHALL be refused by the same resolution and allowed-root check

### Requirement: Unresolvable virtual paths are refused under restricted access
Wherever a containment decision is made, a path that cannot be resolved SHALL be refused: in the validator under `restricted` access, for the allowed roots, and in Lua `require` under either access mode. An error other than "this component does not exist" SHALL never be treated as a missing component, and SHALL never fall back to the unresolved path. For an operation that does not follow its last component, only the parent directory is resolved: a parent that cannot be resolved SHALL be refused, and the final name SHALL NOT be read, so a final name that is a link in a cycle or a link or reparse point whose target cannot be read SHALL NOT cause a refusal.

#### Scenario: Link cycle
- **WHEN** a restricted virtual script uses a path that crosses a link cycle, in a component that the operation follows
- **THEN** Invowk SHALL refuse the operation with an error that names the path

#### Scenario: Removing a link in a cycle
- **WHEN** a restricted virtual script runs `rm cyclelink`, where `cyclelink` is a symbolic link inside an allowed root that is part of a link cycle
- **THEN** the link SHALL be removed, and no other entry SHALL change

#### Scenario: Link that cannot be read
- **WHEN** a path component that the operation follows is reported by the operating system as a link or reparse point, its target cannot be read, and filesystem access is `restricted`
- **THEN** Invowk SHALL refuse the operation

#### Scenario: Link target that climbs out of a missing directory
- **WHEN** an allowed root contains a link `in` to a directory outside every allowed root and a link `d` whose target is `nope/../in/new`, where `nope` does not exist, and a restricted virtual script writes to `d`
- **THEN** Invowk SHALL refuse the operation: the `..` after the missing `nope` SHALL NOT be applied to the path's text, and nothing SHALL be created outside the allowed roots

#### Scenario: Missing volume
- **WHEN** a restricted virtual script on Windows uses a path on a drive or UNC share that does not exist
- **THEN** the path has no existing ancestor, and Invowk SHALL refuse the operation with an error that says so

#### Scenario: Root that cannot be resolved
- **WHEN** an implicit root or anchor cannot be resolved
- **THEN** it SHALL NOT be an allowed root, and requests below it SHALL be refused by the same resolution error

#### Scenario: Declared path that cannot be resolved
- **WHEN** a selected-platform `virtual.filesystem.paths` entry cannot be resolved, and filesystem access is `restricted`
- **THEN** the command SHALL fail before the script runs, with an error that names the entry

#### Scenario: Windows separator-led path without drive letter resolves to drive root
- **WHEN** a virtual path or trusted workdir on Windows begins with `/` or `\` with no drive volume (for example `/shared`)
- **THEN** the resolver SHALL resolve it against the current drive root via OS absolute-path rules rather than joining it under the current working directory

#### Scenario: Windows colon-bearing component outside volume prefix is refused
- **WHEN** a restricted virtual script on Windows uses a path whose component outside the volume prefix contains `:`
- **THEN** the resolver SHALL refuse the operation in both follow and no-follow resolution

#### Scenario: Standard-stream device link on a pipe
- **WHEN** a restricted virtual script on Linux opens `/dev/stdout`, `/dev/stderr` or `/dev/stdin` while that stream is a pipe or a socket, and `/dev` is a declared path
- **THEN** Invowk SHALL judge the link by its target like any other link, and SHALL NOT accept the path because the link itself lies in `/dev`

#### Scenario: Descriptor duplication is not a path
- **WHEN** a restricted `virtual-sh` script writes with `>&2` or `>&1`
- **THEN** the write SHALL NOT be subject to the path check

### Requirement: Full access hands unresolvable paths to the operating system
Under `full` filesystem access the path validator SHALL NOT refuse a path because it cannot be resolved: it SHALL pass the path to the operating system in a fallback form. An empty path SHALL still be an error. No containment decision SHALL use the fallback form.

#### Scenario: Fallback form
- **WHEN** a path under `full` access names or crosses a link whose target does not resolve
- **THEN** the validator SHALL return the link's own path: the resolved form of the link's directory, the link's name, and the rest of the request
- **WHEN** a path under `full` access cannot be resolved for any other reason
- **THEN** the validator SHALL return the cleaned absolute path

#### Scenario: Standard-stream device path on a pipe
- **WHEN** a `virtual-sh` script with `virtual.filesystem.access: "full"` runs `echo msg > /dev/stderr` on Linux while stderr is a pipe
- **THEN** the write SHALL succeed and `msg` SHALL arrive on stderr

#### Scenario: Dangling link under full access
- **WHEN** a virtual script with `full` access writes to a symbolic link whose target does not exist
- **THEN** Invowk SHALL pass the link's own path to the operating system, and the link's target SHALL be created

#### Scenario: Declared path that cannot be resolved under full access
- **WHEN** a selected-platform `virtual.filesystem.paths` entry cannot be resolved, and filesystem access is `full`
- **THEN** the command SHALL run, and the entry's `INVOWK_PATH_*` value SHALL be its fallback path

### Requirement: Links inside allowed roots keep working
The path validator SHALL accept a path through a symbolic link or junction when the resolved path is inside an allowed root. The link's target MAY be relative or absolute. A root that is itself reached through a link or junction SHALL stay an allowed root, and requests written through that link SHALL be accepted when they resolve inside it. For an operation that does not follow its last component ("Operations on the last component do not follow it"), this acceptance SHALL apply to the links on the parent directory: a final name that is itself a link SHALL be checked as the no-follow path, so a request whose final name is the link that reaches a root (for example `rm -r /tmp` on macOS) SHALL be judged by where that link lies, not by its target.

#### Scenario: In-root link with a relative or an absolute target
- **WHEN** a restricted virtual script uses a path through a symbolic link whose target is inside the same allowed root, at zero, one, or two or more missing components below the link
- **THEN** Invowk SHALL allow the operation, for a relative and for an absolute link target

#### Scenario: In-root junction on Windows
- **WHEN** a restricted virtual script on Windows uses a path through a junction whose target is inside an allowed root
- **THEN** Invowk SHALL allow the operation

#### Scenario: In-root dangling link
- **WHEN** a restricted virtual script writes to a symbolic link whose missing target lies inside an allowed root
- **THEN** Invowk SHALL allow the operation, and the target SHALL be created inside that root

#### Scenario: Root reached through a link or junction
- **WHEN** an allowed root is given by a path that crosses a symbolic link (for example `/tmp` on macOS) or a Windows junction, and a restricted virtual script creates a path two or more missing components below that root, written through the link
- **THEN** Invowk SHALL allow the operation

#### Scenario: No-follow operation below a root reached through a link
- **WHEN** a restricted virtual script on macOS runs `rm /tmp/f` or `rm -r /tmp/d`, where `f` and `d` exist in the allowed root `/private/tmp`
- **THEN** Invowk SHALL allow the operation, because the parent `/tmp` resolves inside the root, and `f` or `d` SHALL be removed

### Requirement: Checked and reported virtual paths are the resolved path
The path validator SHALL perform a filesystem operation on the path it checked. For an operation that follows its last component, that path SHALL be the resolved path. For an operation that does not follow it, that path SHALL be the no-follow path of "Operations on the last component do not follow it". Path strings that Invowk reports (denial and not-a-directory messages, `invowk.path` results and `INVOWK_PATH_*` values) SHALL be the path the decision used: the resolved path, with links and junctions replaced by their targets, or, in a denial of an operation that does not follow its last component, the no-follow path, whose final name is kept as written. `invowk.path` and `INVOWK_PATH_*` values SHALL always be resolved paths. The only other form is the `full` access fallback path of "Full access hands unresolvable paths to the operating system".

#### Scenario: Operation on a junction acts on its target
- **WHEN** a virtual script on Windows runs an operation that follows its last component, such as `ls` or `cat`, on a path that ends at or crosses a junction whose target is inside an allowed root
- **THEN** the operation SHALL act on the junction's target path, as it does for a symbolic link on every platform

#### Scenario: Removing a junction removes the junction
- **WHEN** a virtual script on Windows runs `rm -rf` on a path that ends at a junction, under `restricted` or `full` access
- **THEN** the built-in SHALL remove the junction entry, and the junction's target directory and its contents SHALL remain

#### Scenario: Nested new path under a linked temporary directory
- **WHEN** a virtual script on macOS resolves `/tmp/new1/new2`, where neither component exists
- **THEN** the resolved path SHALL be `/private/tmp/new1/new2`

#### Scenario: Path with no link keeps its text
- **WHEN** a virtual script resolves an absolute path that crosses no link or junction and whose existing part is already in the platform's canonical form
- **THEN** the resolved path SHALL equal the cleaned input path

### Requirement: Operations on the last component do not follow it
Under both access modes, these operations SHALL act on the last component itself: `rm` operands (also with `-r`), `mv` sources, `ln`'s link name (its `-f` removal and its creation), and the `virtual-sh` `-L` and `-h` tests. They SHALL run on the no-follow path: the parent resolved physically, joined with the final name. Under `restricted` access that path SHALL be inside an allowed root. See "No-follow operands with a trailing separator".

#### Scenario: Removing a live link keeps its target
- **WHEN** a virtual script runs `rm live`, where `live` is a symbolic link to an existing file inside the allowed root
- **THEN** the link SHALL be removed, and its target file SHALL remain with its content

#### Scenario: Removing a dangling link
- **WHEN** a restricted virtual script runs `rm -f stale`, where `stale` is a symbolic link whose target does not exist
- **THEN** the link SHALL be removed

#### Scenario: Recursive removal of a link to a directory
- **WHEN** a virtual script runs `rm -r` or `rm -rf` on a symbolic link to a directory
- **THEN** the link SHALL be removed, and the target directory and its contents SHALL remain

#### Scenario: Replacing a link with ln
- **WHEN** a virtual script runs `ln -sf target.txt stale`, where `stale` is a dangling symbolic link
- **THEN** `stale` SHALL be replaced by a symbolic link to `target.txt`, and nothing SHALL be created at the old target's path

#### Scenario: Moving a link
- **WHEN** a virtual script runs `mv live dir`, where `live` is a symbolic link and `dir` an existing directory inside the allowed root
- **THEN** `dir/live` SHALL be the moved link, and the link's target SHALL stay where it was

#### Scenario: Link file test
- **WHEN** a `virtual-sh` script evaluates `[ -L live ]`, `[ -h live ]` or `test -L live` for an existing symbolic link `live`, under either access mode
- **THEN** the test SHALL be true, and for a regular file it SHALL be false

#### Scenario: Link inside the root with a target outside
- **WHEN** a restricted virtual script runs `rm outlink`, where `outlink` is a symbolic link inside an allowed root whose target is a file outside every allowed root
- **THEN** the link SHALL be removed, and the outside file SHALL remain
- **WHEN** the same script runs `cat outlink`
- **THEN** Invowk SHALL refuse the operation with `virtual path denied`

#### Scenario: Parent reached through an escaping link
- **WHEN** a restricted virtual script runs `rm` on `esc/name`, where `esc` is a symbolic link or junction inside an allowed root to a directory outside every allowed root
- **THEN** Invowk SHALL refuse the operation, and nothing outside the allowed roots SHALL change

#### Scenario: Removing an allowed root reached through a link
- **WHEN** a restricted virtual script on macOS runs `rm -r /tmp`, where `/tmp` is a symbolic link to the allowed root `/private/tmp`
- **THEN** Invowk SHALL refuse the operation with `virtual path denied`, because the link `/tmp` itself lies outside every allowed root, and `/tmp` and `/private/tmp` SHALL remain unchanged

#### Scenario: Built-ins called from virtual-lua
- **WHEN** a `virtual-lua` script calls `invowk.cmd.rm`, `invowk.cmd.mv` or `invowk.cmd.ln` (or the `invowk.capture` forms) on a link
- **THEN** the built-in SHALL act on the link itself, as in `virtual-sh`

#### Scenario: Operations that follow the link are unchanged
- **WHEN** a virtual script opens, reads, writes, copies, lists or changes into a path whose last component is a link, or uses it as the `mv` destination
- **THEN** Invowk SHALL resolve the link and check the resolved path against the allowed roots as before

### Requirement: No-follow operands with a trailing separator
An `rm` operand, an `mv` source or `ln`'s link name that ends in a separator, `.` or `..` SHALL use full resolution. After the allowed-root check, Invowk SHALL refuse it with a "not a directory" error naming the resolved path when that path, read without a trailing separator, exists and is not a directory, on every platform.

#### Scenario: Trailing separator follows the link
- **WHEN** a virtual script names an `rm` operand, an `mv` source or `ln`'s link name with a trailing separator, or with a final `.` or `..`
- **THEN** the operand SHALL be resolved through its last component like any other path

#### Scenario: Trailing separator on a link to a file
- **WHEN** a virtual script runs `rm live/`, `rm -r live/`, `rm -rf live/`, `rm -f live/`, `rm -r live/.`, `mv live/ x` or `ln -sf t live/`, where `live` is a symbolic link to the file `target.txt`, under either access mode
- **THEN** the command SHALL fail with a "not a directory" error that names the resolved path of `target.txt`, and `live`, `target.txt` and `x` SHALL remain as they were

#### Scenario: Trailing separator on a link to a directory
- **WHEN** a virtual script runs `rm -r dirlink/`, where `dirlink` is a symbolic link to a directory inside the allowed roots
- **THEN** the target directory and its contents SHALL be removed, and `dirlink` SHALL remain

#### Scenario: The mv destination and a hard-link target
- **WHEN** a virtual script names the `mv` destination or a hard link's target with a trailing separator
- **THEN** it SHALL keep full resolution with no not-a-directory check

#### Scenario: Link test on a cleaned operand
- **WHEN** a `virtual-sh` script evaluates `[ -L live/ ]`, where `live` is a symbolic link
- **THEN** the stat handler SHALL use the no-follow path of the operand as the shell passes it, after the shell has made it absolute and cleaned it to `live`, so the test SHALL be true (a host shell, which follows `live/`, says false)

### Requirement: ln never replaces a directory
`ln` SHALL refuse with a "cannot overwrite directory" error, before it removes anything, whenever its resolved link name is an existing directory, whatever form names it (`dir`, `dir/`, `dir/.`, `.`, `..`, or a link to a directory with a trailing separator). A link to a directory named without a trailing separator is a link, not a directory, and SHALL be replaced like any other link with `-f`.

#### Scenario: ln on a directory in any form
- **WHEN** a virtual script runs `ln -sf t dir`, `ln -sf t dir/`, `ln -sf t dir/.`, `ln -sf t emptylink/`, `ln -sf t emptylink/.`, or `ln -sf ../t .` inside `dir`, where `dir` is an empty directory and `emptylink` a symbolic link to it, under either access mode
- **THEN** `ln` SHALL fail with a "cannot overwrite directory" error before it removes anything, and `dir` and `emptylink` SHALL remain

#### Scenario: ln replaces a link to a directory
- **WHEN** a virtual script runs `ln -sf target.txt emptylink`, where `emptylink` is a symbolic link to the empty directory `dir`, under either access mode
- **THEN** `emptylink` SHALL become a symbolic link to `target.txt`, and `dir` SHALL remain

### Requirement: Built-in operands are found as the built-in parses them
Under a validating context, the operands of every validated built-in (`base64`, `cat`, `cp`, `find`, `gzip`, `ls`, `mkdir`, `mv`, `rm`, `shasum`, `tar`, `touch`) SHALL be found as its parser finds them, subject to "A double dash ends a built-in's options", and each SHALL be validated, whatever it starts with, except `cat`'s lone `-` and the operands of `tar` with only `-t`, which stay as written. Option values SHALL pass as written, except `tar`'s archive path, which SHALL be validated.

#### Scenario: A dash-prefixed operand after the first operand is validated
- **WHEN** a restricted virtual script runs `cat a <p>`, `touch a <p>`, `rm keep <p>` or `mv a b <p>`, where `<p>` is a relative operand that starts with `-` and names a path outside every allowed root
- **THEN** Invowk SHALL refuse the command with `virtual path denied`, nothing of the outside file SHALL be printed, and nothing inside or outside the allowed roots SHALL change

#### Scenario: A lone dash
- **WHEN** a virtual script runs `cat a -` with data on standard input, or `cp a -`
- **THEN** `cat` SHALL print `a` and then standard input, and `cp` SHALL write the file `-` in the working directory after validating it like any other operand

#### Scenario: A leading lone dash
- **WHEN** a virtual script runs `cat - a` or `rm - a`
- **THEN** the lone `-` SHALL be dropped as the built-in's preprocessing drops it, so `cat` SHALL print only `a` and `rm` SHALL remove only `a`

#### Scenario: Option values are not rewritten
- **WHEN** a virtual script runs `mkdir -m 755 d`, `touch -d 2024-01-02T03:04:05Z f`, `shasum -a 256 f` or `gzip -k -S .z f`
- **THEN** each value SHALL reach the built-in as written, and `d` SHALL be created with mode 755, `f` SHALL get that time, the SHA-256 digest of `f` SHALL be printed, and `f.z` SHALL be written

#### Scenario: find starting path after its options
- **WHEN** a restricted virtual script runs `find -name x <dir>`, where `<dir>` is outside every allowed root
- **THEN** Invowk SHALL refuse the command with `virtual path denied`

#### Scenario: tar extraction directory
- **WHEN** a restricted virtual script runs `tar -x -f a.tar <dir>`, where `a.tar` is inside an allowed root and `<dir>` is outside every allowed root
- **THEN** Invowk SHALL refuse the command with `virtual path denied`, and nothing SHALL be written below `<dir>`

#### Scenario: tar archive path
- **WHEN** a restricted virtual script runs `tar -c -f <archive> src` or `tar -t --file=<archive>`, where `<archive>` is outside every allowed root
- **THEN** Invowk SHALL refuse the command with `virtual path denied`

#### Scenario: Rejected option
- **WHEN** a virtual script runs a validated built-in with an option the built-in does not define, followed by operands
- **THEN** the command SHALL fail with the built-in's own error for that option, and no operand SHALL be read, written or validated

### Requirement: A double dash ends a built-in's options
For the validated built-ins that rewrite their arguments with u-root's `ArgsToGoArgs` (all of them but `find` and `gzip`), a `--` that comes before the first argument that does not start with `-` SHALL end the options, as on a host shell, and SHALL NOT be handed on, although `ArgsToGoArgs` would read it as the operand `-`. The arguments after it SHALL be operands, validated like any other.

#### Scenario: Operands after a double dash
- **WHEN** a virtual script runs `rm -- -x` or `cat -- -x`, where `-x` is a file in the working directory
- **THEN** `rm` SHALL remove the file `-x` and no other entry, and `cat` SHALL print the file `-x` and read nothing from standard input

### Requirement: gzip's output path is validated
Under a validating context, unless `-c` or `-t` is given, the output path that `gzip` derives from each operand and its suffix SHALL be validated like a path the script opens for writing. A `gzip -S` suffix that contains a path separator SHALL be refused before `gzip` runs, under either access mode.

#### Scenario: gzip output path outside the roots
- **WHEN** a restricted virtual script runs `gzip` without `-c` or `-t` on an operand inside an allowed root, and the output path `gzip` derives from it (the operand plus the suffix, or with `-d` the operand without it) lies outside every allowed root, for example `gzip -k .` in a working directory that is an allowed root's own path
- **THEN** Invowk SHALL refuse the command with `virtual path denied` before `gzip` runs, and nothing SHALL be created or changed

#### Scenario: gzip suffix with a path separator
- **WHEN** a virtual script runs `gzip` with a `-S` value that contains a path separator, in any of the forms `-S v`, `-S=v` and `--S=v`, with or without `-d`, under either access mode
- **THEN** the command SHALL fail before `gzip` runs, with an error that names the suffix, and nothing SHALL be created or changed

### Requirement: Built-in option tables follow u-root
Each validated wrapper's declared options SHALL equal the options its u-root command defines, including which of them take a value, and the operand collector SHALL read them from that declaration.

#### Scenario: Declared options follow u-root
- **WHEN** the u-root dependency changes the options of a validated command, or which of them take a value
- **THEN** a unit test SHALL fail until the wrapper's declared options match again

### Requirement: Restricted cd outside the allowed roots names the denial
Under `restricted` access, a `virtual-sh` `cd`, `pushd`, or `popd` (including via `builtin` or `command`) to a directory whose resolved path is outside every allowed root SHALL fail with exit status 1 and SHALL write a line to standard error that contains `virtual path denied` and the path, without a misleading host-style "no such file or directory" line on direct-target `cd` or `pushd`. A `cd` to an empty directory path SHALL get no line beyond the shell's own message. `cd`, `pushd`, `popd`, and the file tests SHALL NOT crash the runtime.

#### Scenario: cd outside the roots
- **WHEN** a restricted `virtual-sh` script runs `cd`, `builtin cd`, or `command cd` to an existing directory outside every allowed root
- **THEN** the command SHALL fail with exit status 1, standard error SHALL contain `cd: virtual path denied` without a second `no such file or directory` line, and the working directory SHALL NOT change

#### Scenario: pushd and popd outside the roots
- **WHEN** a restricted `virtual-sh` script runs `pushd <outside>`, `pushd -n <outside>; popd`, or swaps to an outside stack entry via `pushd`
- **THEN** the command SHALL fail with exit status 1, standard error SHALL contain `virtual path denied` naming the builtin, and the working directory SHALL NOT change

#### Scenario: cd and file tests inside the roots
- **WHEN** a `virtual-sh` script under `restricted` or `full` access runs `cd` into a directory inside the allowed roots, and evaluates `test -f`, `[ -e ]`, `[ -d ]` and `[[ -f ]]` on paths there
- **THEN** each SHALL give the same result as on a host shell, and the runtime SHALL NOT panic

#### Scenario: cd to an empty path
- **WHEN** a restricted `virtual-sh` script runs `cd ""`
- **THEN** the command SHALL fail with the shell's `cd: empty directory path` message only

#### Scenario: cd outside the roots under full access
- **WHEN** a `virtual-sh` script with `virtual.filesystem.access: "full"` runs `cd` to an existing directory outside the allowed roots
- **THEN** the command SHALL succeed

### Requirement: Shell access checks run on the validated path
On every platform and under both access modes, the access check of `virtual-sh` `cd` and of the `-r`, `-w` and `-x` tests SHALL resolve the path in full, following its last component, and under `restricted` access SHALL check it against the allowed roots. Only a path that passes SHALL reach the shell's own access check, as the resolved path; a refused path SHALL make the test false and `cd` fail. `-L` and `-h` SHALL keep the no-follow path.

#### Scenario: cd into a directory link or junction
- **WHEN** a `virtual-sh` script under `restricted` or `full` access runs `cd` into a symbolic link to a directory inside the allowed roots, or on Windows into a junction to a directory inside the allowed roots
- **THEN** the command SHALL succeed, and files of the target directory SHALL then be reachable by relative paths

#### Scenario: Access tests on links inside the roots
- **WHEN** a `virtual-sh` script under either access mode evaluates `[ -r live ]` for a symbolic link to a readable file, or `[ -x dirlink ]` for a symbolic link to a directory, both inside the allowed roots
- **THEN** each test SHALL be true, and `[ -L live ]` and `[ -L dirlink ]` SHALL stay true

#### Scenario: Access tests outside the roots
- **WHEN** a restricted `virtual-sh` script evaluates `[ -r <f> ]`, `[ -w <f> ]` or `[ -x <d> ]`, where `<f>` is a file and `<d>` a directory outside every allowed root
- **THEN** each test SHALL be false, and the shell's own access check SHALL NOT run on that path

### Requirement: cp checks the destinations it derives before it runs
Under `restricted` access, before `cp` runs, every path it will create or write SHALL be resolved in full, following links, and checked against the allowed roots: the destination directory joined with each source's base name and, with `-r`, every destination path below it, from a walk of the source tree that does not follow links. One denial SHALL refuse the whole command with `virtual path denied` before anything is written.

#### Scenario: Destination directory entry that is a link
- **WHEN** a restricted virtual script runs `cp f d` or `cp f g d`, where `d` is a directory inside an allowed root and `d/f` is a symbolic link, live or dangling, whose target lies outside every allowed root
- **THEN** Invowk SHALL refuse the command with `virtual path denied`, and nothing inside or outside the allowed roots SHALL change

#### Scenario: Recursive destination below a link
- **WHEN** a restricted virtual script runs `cp -r src dst` or `cp -P -r src dst`, where a path `cp` would write below `dst` (`dst/src` itself, a file below it or a directory below it) is a symbolic link whose target lies outside every allowed root
- **THEN** Invowk SHALL refuse the command with `virtual path denied`, and nothing inside or outside the allowed roots SHALL change

#### Scenario: Windows junction on a recursive destination
- **WHEN** a restricted virtual script on Windows runs `cp -r src dst`, where `dst/src` or a directory below it is a junction to a directory outside every allowed root
- **THEN** Invowk SHALL refuse the command with `virtual path denied`, and nothing SHALL be created outside the allowed roots

#### Scenario: Links inside the roots keep working
- **WHEN** a restricted virtual script runs `cp f d` or `cp -r src dst`, where the destination paths cross symbolic links or Windows junctions whose targets lie inside the allowed roots
- **THEN** the copy SHALL succeed and write through those links, as on a host shell

#### Scenario: Full access runs cp directly except recursive self-copy
- **WHEN** a virtual script with `virtual.filesystem.access: "full"` runs `cp` on non-self-nesting operands
- **THEN** Invowk SHALL NOT compute or check derived paths, and `cp` SHALL behave as the u-root command does (while recursive copies into the source directory itself are refused to prevent unbounded recursion)

### Requirement: cp checks the source links it follows before it runs
Under `restricted` access, without `-P`, before `cp -r` runs, every entry of the source tree that is a link (a symbolic link or, on Windows, a junction or another reparse point) SHALL be resolved in full and checked against the allowed roots, because `cp` follows it. One denial SHALL refuse the whole command with `virtual path denied` before anything is written. With `-P`, a source link SHALL NOT be followed and its target SHALL NOT be checked.

#### Scenario: Source link to a file outside the roots
- **WHEN** a restricted virtual script runs `cp -r src dst`, where `src` holds a symbolic link to a file outside every allowed root
- **THEN** Invowk SHALL refuse the command with `virtual path denied`, nothing of the file SHALL be copied, and nothing SHALL be created below `dst`

#### Scenario: Source link to a directory outside the roots
- **WHEN** a restricted virtual script runs `cp -r src dst`, where `src` holds a symbolic link to a directory outside every allowed root
- **THEN** Invowk SHALL refuse the command with `virtual path denied`, and nothing SHALL be created below `dst`

#### Scenario: Links copied as links under full access
- **WHEN** a virtual script with `virtual.filesystem.access: "full"` runs `cp -P -r src dst`, where `dst` is an existing directory and `src` holds a symbolic link
- **THEN** the copy SHALL succeed, and `dst/src` SHALL hold a symbolic link with the same target

#### Scenario: Source link inside the roots
- **WHEN** a restricted virtual script runs `cp -r src dst`, where `src` holds a symbolic link to a file inside an allowed root
- **THEN** the copy SHALL succeed, and the destination SHALL hold a copy of the file's content

### Requirement: Derived paths are checked in resolved form and derived again by u-root
Under `restricted` access, each path `cp` or `tar -x` derives SHALL be checked in resolved form and not handed on: the command SHALL receive the resolved operands ("Checked and reported virtual paths are the resolved path") and derive the same paths again, following the precedent of "gzip's output path is validated". The prediction rules below SHALL keep those paths equal to what was checked. Every refusal SHALL carry `virtual path denied` and name the path it refuses.

#### Scenario: Refusal names the resolved derived path
- **WHEN** a restricted virtual script runs `cp f d`, where `d/f` is a symbolic link whose target lies outside every allowed root
- **THEN** the error SHALL contain `virtual path denied` and the resolved path of `d/f`, which is the link's target

### Requirement: cp refuses a later source that does not exist when it starts
Under `restricted` access, with or without `-r`, `cp` SHALL refuse a command with a source operand after the first whose resolved path does not exist when the command starts, before anything is written, because an earlier source of the same command could create it. A missing first or only source operand SHALL keep the u-root command's own error, because no earlier source can create it. Under `full` access such a command SHALL run as the u-root command does.

#### Scenario: Later source that does not exist when cp starts
- **WHEN** a restricted virtual script runs `cp -r a/s d/s/x d` or `cp -P -r a/s d/s/l/f d`, where `d` is a directory inside an allowed root and `d/s` does not exist
- **THEN** the command SHALL fail with `virtual path denied` and an error that names the missing source, and nothing SHALL be created

#### Scenario: Missing first source keeps cp's own error
- **WHEN** a restricted virtual script runs `cp missing d` or `cp missing f d`, where `missing` does not exist, `f` is a file and `d` is a directory inside an allowed root
- **THEN** no `virtual path denied` refusal SHALL occur and the result SHALL be the u-root command's: `cp missing d` SHALL fail with its own "no such file or directory" error naming `missing`, and `cp missing f d` SHALL copy `f` to `d/f` (u-root reports only the last source's error)

### Requirement: cp -r does not write into a source tree of the same command
Under `restricted` access, `cp -r` SHALL refuse, before anything is written, a destination whose resolved path, or an existing ancestor of that path, is the same file as any source operand of the command, whatever its spelling, unless the destination, read without following its last component, is the same file as the source entry it copies. Under `full` access, recursive `cp` SHALL likewise refuse copying a directory into itself or below itself (rather than running unbounded), while leaving non-self copies unchanged.

#### Scenario: Directory copied into itself
- **WHEN** a restricted virtual script runs `cp -r d d` or `cp -r d d/sub`, where `d` is a directory inside an allowed root
- **THEN** the command SHALL fail with `virtual path denied` and an error that names the destination, and nothing SHALL be created

#### Scenario: Earlier source copied into a later source
- **WHEN** a restricted virtual script runs `cp -r a/s d/s d` or `cp -r a/s d/s/x d`, where `a/s` holds an entry `x`, and `d/s` and `d/s/x` exist
- **THEN** the command SHALL fail with `virtual path denied` and an error that names the destination at or inside the later source, and nothing SHALL be created

#### Scenario: Destination that names a source with another letter case
- **WHEN** a restricted virtual script on a case-insensitive volume runs `cp -r b B`, where `b` is a directory and `B` names the same directory
- **THEN** the command SHALL fail with `virtual path denied`, and nothing SHALL be created

#### Scenario: Copy onto the same entries
- **WHEN** a restricted virtual script runs `cp -r d .` in the directory that holds `d`
- **THEN** the command SHALL succeed, and `d` SHALL keep its entries and their content

#### Scenario: Same-named trees are merged
- **WHEN** a restricted virtual script runs `cp -r a/s b/s d`, where `a/s` and `b/s` are directories without links and `d` is a directory
- **THEN** the command SHALL succeed, and `d/s` SHALL hold the entries of both

### Requirement: cp -P never creates a link under restricted access
Under `restricted` access, because the registry resolves `cp` operands and a `-r` copy's top destination directory is itself another destination alongside anything copied inside it, `cp -P` SHALL refuse any copy that would create a symbolic link or other link next to another destination with `virtual path denied` and an error naming the link before anything is written, and therefore never creates a link under `restricted` access. Under `full` access, `cp -P` SHALL run as the u-root command does.

#### Scenario: Several sources, one of which holds a link
- **WHEN** a restricted virtual script runs `cp -P -r a/s b/s d`, where `a/s` holds a symbolic link `l`, `b/s` holds a file, and `d` is a directory inside an allowed root
- **THEN** the command SHALL fail with `virtual path denied` and an error that names the link `d/s/l`, and nothing in `d` SHALL change

#### Scenario: One source tree that holds a link
- **WHEN** a restricted virtual script runs `cp -P -r src dst`, where `dst` is an existing directory and `src` holds a symbolic link, alone or next to a file
- **THEN** the command SHALL fail with `virtual path denied` and an error that names the link below `dst/src`, because the directory `dst/src` is another destination, and nothing in `dst` SHALL change

#### Scenario: Link operand without -r
- **WHEN** a restricted virtual script runs `cp -P lnk d`, where `lnk` is a symbolic link to a file `real` inside an allowed root and `d` is a directory
- **THEN** this rule SHALL NOT refuse the command: `cp` receives the resolved operand, as for every operand, creates no link, and copies `real` to `d/real`, as it does under `full` access

### Requirement: tar -x checks every entry destination before it runs
Under `restricted` access, before `tar -x` runs, the archive SHALL be read once and every path `tar -x` will create, write or change the mode of SHALL be computed as u-root computes it (the extraction directory joined with each entry name, with the same entries skipped), resolved in full, following links, and checked against the allowed roots. One denial SHALL refuse the whole command with `virtual path denied` before anything is extracted.

#### Scenario: File entry onto a link
- **WHEN** a restricted virtual script runs `tar -x -f a.tar ex`, where `ex/t` is a symbolic link, live or dangling, whose target lies outside every allowed root, and the archive holds a file entry `t`
- **THEN** Invowk SHALL refuse the command with `virtual path denied`, and the link's target SHALL NOT be created, written or have its mode changed

#### Scenario: Entries below a directory link
- **WHEN** a restricted virtual script runs `tar -x -f a.tar ex`, where `ex/l` is a symbolic link to a directory outside every allowed root, and the archive holds a directory entry `l`, a file entry `l/f`, or directory and file entries `l/a/b` and `l/a/b/f`
- **THEN** Invowk SHALL refuse the command with `virtual path denied`, and nothing in that directory SHALL be created or have its mode changed

#### Scenario: Windows junction in the extraction directory
- **WHEN** a restricted virtual script on Windows runs `tar -x -f a.tar ex`, where `ex/l` is a junction to a directory outside every allowed root, and the archive holds the entries of "Entries below a directory link"
- **THEN** Invowk SHALL refuse the command with `virtual path denied`, and nothing in that directory SHALL be created or change

#### Scenario: Entries u-root skips stay skipped
- **WHEN** a virtual script runs `tar -x` on an archive whose entry names are absolute or climb out of the extraction directory with `..`
- **THEN** those entries SHALL be skipped as u-root skips them, they SHALL NOT cause a refusal, and the other entries SHALL be extracted

#### Scenario: Links inside the roots keep working
- **WHEN** a restricted virtual script runs `tar -x -f a.tar ex`, where `ex/l` is a symbolic link or Windows junction to a directory inside an allowed root, and the archive holds `l/f`
- **THEN** the extraction SHALL succeed, and `f` SHALL be created in the link's target directory

#### Scenario: tar -x from virtual-lua
- **WHEN** a restricted virtual-lua script runs `invowk.capture("tar", "-x", "-f", "a.tar", "ex")` in the shape of "File entry onto a link"
- **THEN** the call SHALL fail with `virtual path denied`, and nothing outside the allowed roots SHALL change

#### Scenario: Full access is unchanged
- **WHEN** a virtual script with `virtual.filesystem.access: "full"` runs `tar -x`
- **THEN** Invowk SHALL NOT read the archive ahead or check derived paths, and `tar` SHALL behave as the u-root command does

### Requirement: tar -c creates portable relative archives under both access modes
Under both `restricted` and `full` access, `tar -c` SHALL write archives using slash-normalized relative member paths so created archives list via `tar -t` and extract cleanly via `tar -x`, without following internal symbolic links or junctions or failing on resolved absolute operands. Under `restricted` access, the archive destination `-f` and source operands remain checked against the allowed roots.

#### Scenario: tar -c round-trips with tar -t and tar -x
- **WHEN** a virtual script under `restricted` or `full` access runs `tar -c -f a.tar src`, `tar -t -f a.tar`, and `tar -x -f a.tar ex`
- **THEN** each command SHALL succeed and `ex/src` SHALL contain the archived entries with matching contents

### Requirement: rm refuses '.' and '..' final path components under both access modes
Under both `restricted` and `full` access, `rm` SHALL refuse any operand whose final path component after stripping trailing path separators is `.` or `..` (even alongside `-r` or `-f`), leaving all files untouched, while preserving `virtual path denied` for outside-root operands under `restricted` access and `not a directory` when stripping `/.` off a file symlink.

#### Scenario: rm -r on dot or dot-dot operands fails closed
- **WHEN** a virtual script under `restricted` or `full` access runs `rm -r .`, `rm -r ..`, `rm -rf ./`, or `rm -r sub/..`
- **THEN** `rm` SHALL fail before deleting any entry and existing files SHALL remain intact

### Requirement: tar -x reads its archive ahead only from a regular file
Under `restricted` access, `tar -x` SHALL refuse an archive whose resolved path exists and is not a regular file (for example a named pipe or a device), with `virtual path denied` and an error that names the archive, before anything is extracted, because its first reading would not be repeated by the second. The archive SHALL always be a named file, never standard input: u-root's argument preprocessing drops a lone `-`, so `-f -` leaves `tar` without its operand, and `--file=-` names the file `-` in the working directory.

#### Scenario: Archive that is a named pipe
- **WHEN** a restricted virtual script runs `tar -x -f p ex`, where `p` is a named pipe inside an allowed root
- **THEN** the command SHALL fail with `virtual path denied` and an error that names `p`, and nothing SHALL be extracted

#### Scenario: Dash as the archive name
- **WHEN** a virtual script runs `tar -x -f - ex` or `tar -x --file=- ex`, with a file named `-` in the working directory
- **THEN** `tar -x -f - ex` SHALL fail with the u-root command's usage error, `tar -x --file=- ex` SHALL read the file `-`, and neither SHALL read standard input

### Requirement: cp from virtual-lua gets the same checks
virtual-lua's `invowk.cmd` and `invowk.capture` SHALL run `cp` through the same registry as virtual-sh, so every derived-path check above SHALL apply to them under the same access mode.

#### Scenario: cp from virtual-lua
- **WHEN** a restricted virtual-lua script runs `invowk.capture("cp", "f", "d")`, where `d/f` is a symbolic link whose target lies outside every allowed root
- **THEN** the call SHALL fail with `virtual path denied`, and the link's target SHALL NOT change

### Requirement: The work directory is an allowed root unless a module declares it outside the module
Under `restricted` access the effective work directory SHALL be an allowed root, except when Invowk loaded the invowkfile as part of a module, the work directory comes from that invowkfile's root, command or implementation `workdir`, and it resolves physically outside the module directory. That work directory SHALL NOT be an allowed root by being the work directory, and SHALL still be the process's working directory.

#### Scenario: Other roots may still enclose an outside workdir
- **WHEN** a module-declared work directory outside the module lies below a `virtual.filesystem.paths` entry or another implicit root (the script base, a standard anchor, the temporary roots)
- **THEN** that root SHALL still admit reads and writes below it; only the root that the work directory itself would add is removed

#### Scenario: Module workdir outside the module by a relative path
- **WHEN** a module command run with a virtual runtime under `restricted` access declares `workdir: "../shared"`, its script reads `./data.txt` or writes `./out.txt` in that directory, and no other allowed root encloses that directory
- **THEN** Invowk SHALL refuse both operations with `virtual path denied`, the script SHALL start with that directory as its working directory, and no file SHALL be created there

#### Scenario: Module workdir outside the module by an absolute path
- **WHEN** a module implementation under `restricted` access declares an absolute `workdir` outside the module directory, such as the filesystem root
- **THEN** reads and writes below that directory SHALL be refused unless another allowed root encloses them

#### Scenario: Module workdir that reaches outside through a link
- **WHEN** a module declares a `workdir` inside the module directory whose path crosses a symbolic link, or on Windows a junction, to a directory outside the module
- **THEN** Invowk SHALL treat the work directory as outside the module, and SHALL refuse reads and writes below it under `restricted` access unless another allowed root encloses them

#### Scenario: Module workdir inside the module
- **WHEN** a module declares a `workdir` that resolves physically inside the module directory, through links or not
- **THEN** reads and writes below it SHALL be allowed under `restricted` access, as before

#### Scenario: Module default workdir
- **WHEN** a module command declares no `workdir` at any level and no `--ivk-workdir` is given
- **THEN** the work directory SHALL be the module directory, and it SHALL be an allowed root

#### Scenario: CLI override stays a root
- **WHEN** the user runs a module command with `--ivk-workdir` naming a directory outside the module, under `restricted` access
- **THEN** that directory SHALL be an allowed root, and reads and writes below it SHALL be allowed

#### Scenario: Plain invowkfile workdir stays a root
- **WHEN** an invowkfile that Invowk did not load as part of a module declares a `workdir` outside its own directory, such as `../packages/x`, and a virtual script reads there under `restricted` access
- **THEN** that directory SHALL be an allowed root, and the read SHALL be allowed

#### Scenario: Declared path keeps an outside workdir readable
- **WHEN** a module declares an outside `workdir` and its selected platform declares `virtual.filesystem.paths: {WORK: "@work"}`, or another entry that resolves to that directory
- **THEN** that directory SHALL be an allowed root through the declared path, and reads and writes below it SHALL be allowed under `restricted` access

#### Scenario: Full access is unchanged
- **WHEN** a module declares an outside `workdir` and its selected platform uses `virtual.filesystem.access: "full"`
- **THEN** reads and writes below that directory SHALL be allowed, as before

#### Scenario: Interactive mode makes the same decision
- **WHEN** a module command with an outside `workdir` runs a virtual runtime in interactive mode
- **THEN** the interactive subprocess SHALL refuse the same reads and writes as the non-interactive run, and SHALL allow the same ones

#### Scenario: Native and container runtimes are unaffected
- **WHEN** a module command with an outside `workdir` runs with the `native` or `container` runtime
- **THEN** its working directory and file access SHALL be unchanged

### Requirement: Outside the module is decided physically and fails closed
Whether a module-declared work directory lies inside the module SHALL be decided on the physically resolved work directory and module directory: every symbolic link and Windows junction on both is followed, as for any virtual path. When either path cannot be resolved, or the two are on different volumes, the work directory SHALL count as outside the module.

#### Scenario: Unresolvable workdir counts as outside
- **WHEN** a module-declared `workdir` crosses a link cycle, or another error stops its resolution
- **THEN** the work directory SHALL NOT be an allowed root by being the work directory under `restricted` access

#### Scenario: Missing workdir below the module
- **WHEN** a module-declared `workdir` names a directory below the module directory that does not exist yet
- **THEN** it SHALL be resolved through its deepest existing ancestor, and SHALL count as inside the module

#### Scenario: Another volume on Windows
- **WHEN** on Windows a module-declared `workdir` is on another drive or UNC share than the module directory
- **THEN** the work directory SHALL count as outside the module

#### Scenario: macOS temporary-directory aliases
- **WHEN** on macOS the module directory and the work directory are written once through `/var` or `/tmp` and once through `/private/var` or `/private/tmp`
- **THEN** the decision SHALL be the same as for the resolved paths
