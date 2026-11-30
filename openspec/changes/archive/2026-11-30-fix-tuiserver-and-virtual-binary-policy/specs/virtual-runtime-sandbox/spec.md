# Spec Delta: virtual-runtime-sandbox

## MODIFIED Requirements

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
