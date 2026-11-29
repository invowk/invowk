// SPDX-License-Identifier: MPL-2.0

package agentcmd

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/invowk/invowk/internal/config"
	"github.com/invowk/invowk/pkg/invowkfile"
	"github.com/invowk/invowk/pkg/invowkmod"
)

const (
	// GuideTopicOverview selects the compact orientation primer.
	GuideTopicOverview GuideTopic = ""
	// GuideTopicRuntimes selects runtime selection, virtual-lua, and container guidance.
	GuideTopicRuntimes GuideTopic = "runtimes"
	// GuideTopicModules selects module authoring, dependencies, and discovery guidance.
	GuideTopicModules GuideTopic = "modules"
	// GuideTopicConfig selects configuration precedence and operator-only fields guidance.
	GuideTopicConfig GuideTopic = "config"
	// GuideTopicSecurity selects trust boundaries and audit guidance.
	GuideTopicSecurity GuideTopic = "security"
	// GuideTopicCLI selects CLI flags, exit codes, completion, and terminal protocol guidance.
	GuideTopicCLI GuideTopic = "cli"

	// SchemaTargetAll selects the compact schema index.
	SchemaTargetAll SchemaTarget = ""
	// SchemaTargetInvowkfile selects the embedded invowkfile.cue schema.
	SchemaTargetInvowkfile SchemaTarget = "invowkfile"
	// SchemaTargetInvowkmod selects the embedded invowkmod.cue schema.
	SchemaTargetInvowkmod SchemaTarget = "invowkmod"
	// SchemaTargetConfig selects the embedded config.cue schema.
	SchemaTargetConfig SchemaTarget = "config"

	guideMaxOverviewBytes = 10240
)

var (
	// ErrInvalidGuideTopic marks an unrecognized guide topic name.
	ErrInvalidGuideTopic = errors.New("invalid guide topic")
	// ErrInvalidSchemaTarget marks an unrecognized schema target name.
	ErrInvalidSchemaTarget = errors.New("invalid schema target")
)

type (
	// GuideTopic identifies an orientation or deep-dive topic for coding agents.
	GuideTopic string

	// SchemaTarget identifies one embedded CUE schema or the schema index.
	SchemaTarget string

	// InvalidGuideTopicError is returned when a GuideTopic is not recognized.
	InvalidGuideTopicError struct {
		Value GuideTopic
	}

	// InvalidSchemaTargetError is returned when a SchemaTarget is not recognized.
	InvalidSchemaTargetError struct {
		Value SchemaTarget
	}

	// GuideCommandSummary describes one visible CLI command for dynamic rendering.
	GuideCommandSummary struct {
		Name        string                `json:"name"`
		Use         string                `json:"use"`
		Short       string                `json:"short"`
		Subcommands []GuideCommandSummary `json:"subcommands,omitempty"`
	}

	// GuideDrilldown links one agent need to its follow-up CLI command.
	GuideDrilldown struct {
		Command string `json:"command"`
		Purpose string `json:"purpose"`
	}

	// GuideDocument is the JSON representation of `invowk agent guide`.
	GuideDocument struct {
		Topic      string                `json:"topic"`
		Version    string                `json:"version,omitempty"`
		Summary    string                `json:"summary"`
		Invariants []string              `json:"invariants,omitempty"`
		Workflow   []string              `json:"workflow,omitempty"`
		Commands   []GuideCommandSummary `json:"commands,omitempty"`
		ExitCodes  map[string]string     `json:"exit_codes,omitempty"`
		Drilldowns []GuideDrilldown      `json:"drilldowns,omitempty"`
		Content    string                `json:"content"`
	}

	// SchemaMetadata describes one embedded CUE schema without duplicating its body.
	SchemaMetadata struct {
		Name        string `json:"name"`
		Filename    string `json:"filename"`
		Description string `json:"description"`
		Bytes       int    `json:"bytes"`
		Command     string `json:"command"`
	}

	// SchemaIndex is the JSON representation of `invowk agent schema` without arguments.
	SchemaIndex struct {
		Schemas []SchemaMetadata `json:"schemas"`
	}

	// SchemaDocument is the JSON representation of one embedded CUE schema.
	SchemaDocument struct {
		Name        string `json:"name"`
		Filename    string `json:"filename"`
		Description string `json:"description"`
		Bytes       int    `json:"bytes"`
		Schema      string `json:"schema"`
	}

	// AuditPromptDocument is the JSON representation of `invowk agent audit prompt`.
	AuditPromptDocument struct {
		Target         string         `json:"target"`
		SystemPrompt   string         `json:"system_prompt"`
		ResponseSchema map[string]any `json:"response_schema"`
	}
)

// Error implements the error interface for InvalidGuideTopicError.
func (e *InvalidGuideTopicError) Error() string {
	return fmt.Sprintf("unknown guide topic %q (must be \"runtimes\", \"modules\", \"config\", \"security\", or \"cli\")", e.Value)
}

// Unwrap returns ErrInvalidGuideTopic for errors.Is() compatibility.
func (e *InvalidGuideTopicError) Unwrap() error { return ErrInvalidGuideTopic }

// String returns the string representation of GuideTopic.
func (t GuideTopic) String() string { return string(t) }

// Validate checks that GuideTopic is empty (overview) or a supported topic.
func (t GuideTopic) Validate() error {
	switch t {
	case GuideTopicOverview, GuideTopicRuntimes, GuideTopicModules, GuideTopicConfig, GuideTopicSecurity, GuideTopicCLI:
		return nil
	default:
		return &InvalidGuideTopicError{Value: t}
	}
}

// Error implements the error interface for InvalidSchemaTargetError.
func (e *InvalidSchemaTargetError) Error() string {
	return fmt.Sprintf("unknown schema target %q (must be \"invowkfile\", \"invowkmod\", or \"config\")", e.Value)
}

// Unwrap returns ErrInvalidSchemaTarget for errors.Is() compatibility.
func (e *InvalidSchemaTargetError) Unwrap() error { return ErrInvalidSchemaTarget }

// String returns the string representation of SchemaTarget.
func (s SchemaTarget) String() string { return string(s) }

// Validate checks that SchemaTarget is empty (index) or a supported schema name.
func (s SchemaTarget) Validate() error {
	switch s {
	case SchemaTargetAll, SchemaTargetInvowkfile, SchemaTargetInvowkmod, SchemaTargetConfig:
		return nil
	default:
		return &InvalidSchemaTargetError{Value: s}
	}
}

// ParseGuideTopic normalizes and validates a raw guide topic argument.
func ParseGuideTopic(raw string) (GuideTopic, error) {
	topic := GuideTopic(strings.ToLower(strings.TrimSpace(raw)))
	if err := topic.Validate(); err != nil {
		return "", err
	}
	return topic, nil
}

// ParseSchemaTarget normalizes and validates a raw schema target argument.
func ParseSchemaTarget(raw string) (SchemaTarget, error) {
	target := SchemaTarget(strings.ToLower(strings.TrimSpace(raw)))
	if err := target.Validate(); err != nil {
		return "", err
	}
	return target, nil
}

// RenderGuide renders the coding-agent orientation guide or focused topic as text or JSON.
func RenderGuide(format string, topic GuideTopic, commands []GuideCommandSummary, version string) (string, error) {
	normalizedTopic, err := ParseGuideTopic(string(topic))
	if err != nil {
		return "", err
	}
	doc := buildGuideDocument(normalizedTopic, commands, version)

	switch strings.ToLower(strings.TrimSpace(format)) {
	case "", promptFormatText:
		return doc.Content, nil
	case promptFormatJSON:
		return marshalIndentedJSON(doc, "encoding guide JSON")
	default:
		return "", fmt.Errorf("unknown guide format %q (must be \"text\" or \"json\")", format)
	}
}

// RenderSchema renders either the compact schema index or one verbatim embedded CUE schema.
func RenderSchema(format string, target SchemaTarget) (string, error) {
	normalizedTarget, err := ParseSchemaTarget(string(target))
	if err != nil {
		return "", err
	}

	switch strings.ToLower(strings.TrimSpace(format)) {
	case "", promptFormatText:
		if normalizedTarget == SchemaTargetAll {
			return renderSchemaIndexText(), nil
		}
		doc := schemaDocumentForTarget(normalizedTarget)
		if strings.HasSuffix(doc.Schema, "\n") {
			return doc.Schema, nil
		}
		return doc.Schema + "\n", nil
	case promptFormatJSON:
		if normalizedTarget == SchemaTargetAll {
			return marshalIndentedJSON(SchemaIndex{Schemas: allSchemaMetadata()}, "encoding schema index JSON")
		}
		return marshalIndentedJSON(schemaDocumentForTarget(normalizedTarget), "encoding schema JSON")
	default:
		return "", fmt.Errorf("unknown schema format %q (must be \"text\" or \"json\")", format)
	}
}

// RenderAuditPrompt renders the embedded security-audit LLM prompt and schema.
func RenderAuditPrompt(format, systemPrompt string, responseSchema map[string]any) (string, error) {
	switch strings.ToLower(strings.TrimSpace(format)) {
	case "", promptFormatText:
		trimmed := strings.TrimRight(systemPrompt, "\n")
		return trimmed + "\n", nil
	case promptFormatJSON:
		doc := AuditPromptDocument{
			Target:         "audit",
			SystemPrompt:   systemPrompt,
			ResponseSchema: responseSchema,
		}
		return marshalIndentedJSON(doc, "encoding audit prompt JSON")
	default:
		return "", fmt.Errorf("unknown audit prompt format %q (must be \"text\" or \"json\")", format)
	}
}

func marshalIndentedJSON(value any, errContext string) (string, error) {
	data, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return "", fmt.Errorf("%s: %w", errContext, err)
	}
	return string(data) + "\n", nil
}

func buildGuideDocument(topic GuideTopic, commands []GuideCommandSummary, version string) GuideDocument {
	switch topic {
	case GuideTopicRuntimes:
		return GuideDocument{
			Topic:   topic.String(),
			Version: version,
			Summary: "Execution runtimes (virtual-sh, virtual-lua, native, container), Lua bridge APIs, and container containment/SELinux rules.",
			Content: renderRuntimesTopic(),
		}
	case GuideTopicModules:
		return GuideDocument{
			Topic:   topic.String(),
			Version: version,
			Summary: "Module layout, explicit-only requires, lock v2.0, invowk_version constraints, and cross-source command scope.",
			Content: renderModulesTopic(),
		}
	case GuideTopicConfig:
		return GuideDocument{
			Topic:   topic.String(),
			Version: version,
			Summary: "Configuration resolution precedence and operator-only settings in config.cue.",
			Content: renderConfigTopic(),
		}
	case GuideTopicSecurity:
		return GuideDocument{
			Topic:   topic.String(),
			Version: version,
			Summary: "Virtual non-sandbox boundaries, container workspace mounts, privilege checks, and invowk audit.",
			Content: renderSecurityTopic(),
		}
	case GuideTopicCLI:
		return GuideDocument{
			Topic:    topic.String(),
			Version:  version,
			Summary:  "CLI command tree, global/leaf flags, passthrough routing, completion wrappers, exit codes, and terminal protocols.",
			Commands: commands,
			Content:  renderCLITopic(commands),
		}
	case GuideTopicOverview:
		return buildOverviewGuide(commands, version)
	default:
		return buildOverviewGuide(commands, version)
	}
}

func buildOverviewGuide(commands []GuideCommandSummary, version string) GuideDocument {
	invariants := []string{
		"Virtual runtimes (virtual-sh and virtual-lua) are NOT a security sandbox: env_inherit_mode defaults to \"all\", and host binaries in allowed_binaries run as native host processes.",
		"Container runtime runs Linux containers only (debian:stable-slim default; NEVER Alpine or Windows images). workspace_mount defaults to enabled: true, readonly: false; *.invowkmod modules cannot declare absolute host bind-mounts in volumes.",
		"Module dependencies (requires) are explicit-only (no transitive resolution); root invowkmod.cue declares every dependency in the tree and invowkmod.lock.cue v2.0 pins SHA-256 hashes.",
		"Command dependency visibility (depends_on.cmds) is static: same invowkfile/module, global modules (~/.invowk/cmds/), or direct requires using \"@source command\".",
		"Commands with subcommands cannot define args; passthrough: true is leaf-only and mutually exclusive with flags, args, and subcommands.",
		"invowk cmd fails closed on invalid ./invowkfile.cue or ./*.invowkmod unless --ivk-no-cwd (or INVOWK_NO_CWD=1) is set.",
	}
	workflow := []string{
		"1. Inspect or scaffold: `invowk init` or edit `invowkfile.cue` / `<id>.invowkmod/` directly.",
		"2. Fetch exact CUE constraints on demand: `invowk agent schema invowkfile` (or `invowkmod`, `config`).",
		"3. Validate syntax, tree constraints, and module layout: `invowk validate [path]`.",
		"4. Verify runtime selection, mounts, deps, and environment without running side effects: `invowk cmd --ivk-dry-run <name>`.",
		"5. Audit supply-chain and security risks: `invowk audit --format json [path]`.",
		"6. Execute: `invowk cmd <name>` (or `invowk cmd @source <name>` when multiple sources define `<name>`).",
	}
	exitCodes := map[string]string{
		"0":          "Success",
		"1":          "Invowk runtime, validation, config, CWD load, or audit-finding failure (or timeout / tui spin failure)",
		"2":          "CLI usage/flag/arity rejection or audit scan error",
		"N":          "Forwarded non-zero exit code from a user command (quiet framing; pass --ivk-verbose for status line)",
		"128+signal": "Trapped Unix signal termination (SIGHUP=129, SIGINT=130, SIGTERM=143)",
	}
	drilldowns := []GuideDrilldown{
		{Command: "invowk agent guide runtimes", Purpose: "Details for virtual-sh, virtual-lua (bridge + arg/...), native, and container workspace_mount/SELinux"},
		{Command: "invowk agent guide modules", Purpose: "Module layout, invowk_version, script.file, explicit requires, lock v2.0, and @source deps"},
		{Command: "invowk agent guide config", Purpose: "Config precedence (--ivk-config > INVOWK_CONFIG > user config) and operator-only settings"},
		{Command: "invowk agent guide security", Purpose: "Trust boundaries, elevated/unprivileged checks, OSC7577_TOKEN isolation, and invowk audit"},
		{Command: "invowk agent guide cli", Purpose: "Full command tree, --ivk-* flags, passthrough, completion --alias/--prefix, and exit codes"},
		{Command: "invowk agent schema [invowkfile|invowkmod|config]", Purpose: "Schema index or verbatim embedded CUE schema (no JSON wrapper overhead)"},
		{Command: "invowk agent audit prompt [--format json]", Purpose: "Embedded security-audit LLM prompt and findings JSON schema"},
		{Command: "invowk agent cmd|mod prompt [create|change|remove]", Purpose: "Headless API-generator prompts (strict JSON output; not for direct file-editing agents)"},
	}

	var b strings.Builder
	b.WriteString("# Invowk Coding Agent Guide")
	if version != "" {
		fmt.Fprintf(&b, " (invowk %s)", version)
	}
	b.WriteString("\n\nInvowk is a CUE-configured command runner supporting four runtimes: ")
	b.WriteString("virtual-sh (mvdan/sh + u-root), virtual-lua (embedded golua), native (host shell/interpreter), and container (Docker/Podman).\n")
	b.WriteString("Commands live in `invowkfile.cue` under `cmds: [...]`. Reusable modules live in `<module-id>.invowkmod/` with `invowkmod.cue` + `invowkfile.cue`.\n\n")

	b.WriteString("## Hard Invariants\n\n")
	for _, inv := range invariants {
		b.WriteString("- ")
		b.WriteString(inv)
		b.WriteByte('\n')
	}

	b.WriteString("\n## Authoring & Verification Loop\n\n")
	for _, step := range workflow {
		b.WriteString(step)
		b.WriteByte('\n')
	}

	b.WriteString("\n## Top-Level Commands\n\n")
	for _, cmd := range commands {
		fmt.Fprintf(&b, "- `invowk %s`: %s\n", cmd.Use, cmd.Short)
		if cmd.Name == "agent" && len(cmd.Subcommands) > 0 {
			names := make([]string, 0, len(cmd.Subcommands))
			for _, sub := range cmd.Subcommands {
				names = append(names, sub.Name)
			}
			fmt.Fprintf(&b, "  - Subcommands: %s\n", strings.Join(names, ", "))
		}
	}

	b.WriteString("\n## Exit Codes\n\n")
	b.WriteString("- `0`: success; `N`: forwarded user-command exit status (quiet stderr; add `--ivk-verbose` for status line)\n")
	b.WriteString("- `1`: validation, config, CWD load, execution, or `audit` findings\n")
	b.WriteString("- `2`: CLI usage/flag/arity error or `audit` scan error\n")
	b.WriteString("- `129`/`130`/`143` (`128+signal`): trapped Unix `SIGHUP`/`SIGINT`/`SIGTERM`\n")

	b.WriteString("\n## Drill-Down Commands\n\n")
	for _, d := range drilldowns {
		fmt.Fprintf(&b, "- `%s`: %s\n", d.Command, d.Purpose)
	}

	return GuideDocument{
		Topic:      "overview",
		Version:    version,
		Summary:    "Compact orientation primer for coding agents using Invowk.",
		Invariants: invariants,
		Workflow:   workflow,
		Commands:   commands,
		ExitCodes:  exitCodes,
		Drilldowns: drilldowns,
		Content:    b.String(),
	}
}

func renderRuntimesTopic() string {
	return strings.Join([]string{
		"# Invowk Runtimes Reference",
		"",
		"Every command implementation specifies:",
		"- `script`: struct `{ content: \"...\" }` (inline) or `{ file: \"scripts/...\" }` (valid ONLY inside `*.invowkmod` modules), plus optional `interpreter`.",
		"- `runtimes`: non-empty list (`virtual-sh`, `virtual-lua`, `native`, `container`). The first entry is the default for matching platforms.",
		"- `platforms`: non-empty list (`linux`, `macos`, `windows`), optionally carrying `virtual.filesystem`.",
		"",
		"## virtual-sh (mvdan/sh + u-root)",
		"- Portable POSIX-like shell with built-in u-root utilities; does not require a host shell.",
		"- **Not a security sandbox**: `env_inherit_mode` defaults to `\"all\"`, and host binaries are denied unless listed in `allowed_binaries` (`[\"*\"]` allows all), which run as native host processes.",
		"- Supports `binary_lookup_mode` (`\"host\"` | `\"strict\"`); built-in u-root utilities are toggled via `virtual.utilities.enabled` in `config.cue`.",
		"",
		"## virtual-lua (embedded golua)",
		"- Cross-platform embedded Lua runtime with zero external Lua install required.",
		"- **Not a security sandbox**: `env_inherit_mode` defaults to `\"all\"`, and `allowed_binaries` execute as native host processes. Supports `binary_lookup_mode` (`\"host\"` | `\"strict\"`), `cpu_limit`, and `memory_limit`.",
		"- Bridge table `invowk` exposes ONLY: `invowk.path`, `invowk.env`, `invowk.state`, `invowk.cmd`, and `invowk.capture`.",
		"- **Arguments**: positional args and `passthrough: true` tokens arrive via Lua global `arg` (`arg[1..n]`, `arg.n`) and chunk varargs `...`. There is NO `invowk.args`.",
		"- Disabled unsafe APIs: `os.execute`, `io.popen`, `package.loadlib`, `debug`, `dofile`, `loadfile`, `rawset`, and dynamic `golib`. File I/O and module-local `require` are path-validated.",
		"",
		"## native",
		"- Executes on the host shell (or `script.interpreter`).",
		"- PowerShell (`powershell`/`pwsh`) scripts with positional arguments run via a temporary `.ps1` file with `-NoProfile -ExecutionPolicy Bypass -File` so flags/metacharacters bind to `$args`.",
		"- Non-TTY Unix runs execute in an isolated process group (`Setpgid`) with bounded `SIGTERM` -> `SIGKILL` teardown.",
		"",
		"## container (Docker / Podman)",
		"- **Linux containers only**: use `platforms: [{ name: \"linux\" }]` and `debian:stable-slim` by default (language slim images like `python:3-slim` or `node:22-slim` only when demonstrating a language runtime; **NEVER use Alpine or Windows images**).",
		"- `workspace_mount` configures `/workspace` (`enabled` default `true`, `root: \"invowkfile\" | \"workdir\"`, `readonly` default `false`, `selinux_label: \"auto\" | \"shared\" | \"private\" | \"none\"`).",
		"- **3-tier mount containment**:",
		"  - Global/vendored/remote/provisioned modules: bounded to module root.",
		"  - Project-local `./invowkfile.cue` and `./*.invowkmod`: `workspace_mount.root: \"workdir\"` and relative `volumes` bounded to `<cwd>`.",
		"  - `config.cue` `includes`: bounded to module root unless operator sets `includes[].workspace_root`.",
		"- `*.invowkmod` modules are blocked at runtime from declaring absolute host paths in `volumes`; standalone `invowkfile.cue` may still declare them.",
		"- Supports `persistent`, `enable_host_ssh`, `containerfile`, and runtime-internal `depends_on`.",
		"",
	}, "\n")
}

func renderModulesTopic() string {
	return strings.Join([]string{
		"# Invowk Modules & Discovery Reference",
		"",
		"## Module Structure",
		"- Directory named `<module-id>.invowkmod` (RDNS IDs like `io.example.tools` preferred).",
		"- `invowkmod.cue`: module metadata (`module`, `version`, optional `description`, optional `invowk_version`, explicit `requires`).",
		"- `invowkfile.cue`: optional for library-only modules; when present, `cmds: [...]` MUST contain at least one `#Command`.",
		"- `script: { file: \"scripts/...\" }` is valid inside modules (and rejected in standalone `invowkfile.cue`).",
		"",
		"## Dependencies & Lock File",
		"- **Explicit-only dependencies**: root `invowkmod.cue` must declare every module in the dependency tree; transitive dependencies are never auto-resolved.",
		"- `invowk module tidy` adds missing transitive declarations; `invowk module sync` resolves and updates `invowkmod.lock.cue` (v2.0 with SHA-256 content hashes).",
		"- `invowk module vendor` materializes dependencies into `invowk_modules/` (isolated per-module vendoring).",
		"",
		"## Version Constraints & Discovery",
		"- Optional `invowk_version` SemVer constraint (e.g. `>=0.19.0`, `^0.19.0`) in `invowkfile.cue` and `invowkmod.cue` is evaluated before strict schema decoding so older binaries fail with a clear upgrade message.",
		"- Discovery precedence: current-directory `invowkfile.cue` > current-directory `*.invowkmod` > `config.cue` `includes` > global `~/.invowk/cmds/` (unless `--ivk-no-cwd` / `INVOWK_NO_CWD=1` is set).",
		"- Invoking `invowk cmd` from inside a `*.invowkmod` subdirectory or when `./invowkfile.cue` / `./*.invowkmod` fails parsing/schema/`invowk_version` fails closed with exit `1`.",
		"- **Static command scope**: `depends_on.cmds` can only target commands in the same source, global modules, or direct `requires` (using `\"@source command\"` for cross-source references).",
		"- Run `invowk agent schema invowkmod` for the exact `invowkmod.cue` CUE schema.",
		"",
	}, "\n")
}

func renderConfigTopic() string {
	return strings.Join([]string{
		"# Invowk Configuration Reference",
		"",
		"## Resolution Precedence",
		"Config source priority: `--ivk-config` / `-c` > `INVOWK_CONFIG` > user config file > built-in defaults.",
		"The current working directory is never searched for `config.cue`.",
		"",
		"Inspect paths and active config:",
		"- `invowk config path` (resolves the active per-OS `config.cue` path via `internal/basedir`; see `invowk config --help` for OS conventions)",
		"- `invowk config show` / `invowk config dump` / `invowk config set <key> <value>`",
		"",
		"## Key Settings & Operator-Only Controls",
		"- `container_engine`: `\"podman\" | \"docker\"` (default `\"podman\"`, falls back to Docker when needed)",
		"- `container.selinux_labeling`: `\"enabled\" | \"disabled\"` (operator-only; disables automatic SELinux relabeling and adds `--security-opt label=disable`)",
		"- `includes`: list of `{ path: \"...\", alias?: \"...\", workspace_root?: \"/abs/path\" }`; `workspace_root` is an operator-only ceiling for container `workspace_mount.root: \"workdir\"` and relative `volumes`.",
		"- `default_runtime`: `\"native\" | \"virtual-sh\" | \"virtual-lua\" | \"container\"`",
		"- `virtual.utilities.enabled`: boolean controlling u-root built-in utilities across virtual runtimes (default `true`)",
		"- `ui.color_scheme` (`\"auto\" | \"dark\" | \"light\"`), `ui.verbose`, `ui.interactive`",
		"- Run `invowk agent schema config` for the full `config.cue` CUE schema.",
		"",
	}, "\n")
}

func renderSecurityTopic() string {
	return strings.Join([]string{
		"# Invowk Security & Audit Reference",
		"",
		"## Trust Boundaries",
		"- **Virtual runtimes are NOT sandboxes**: neither `virtual-sh` nor `virtual-lua` isolates host processes or filesystems. `env_inherit_mode` defaults to `\"all\"`, and `allowed_binaries` run natively on the host. Use `container` when isolation is required.",
		"- **Container caveats**: `workspace_mount` defaults to `enabled: true, readonly: false` (mounting the host workspace read-write into `/workspace`). Use `readonly: true` or `enabled: false` when scripts do not need host writes.",
		"- **Capabilities (`depends_on.capabilities`)**: includes `local-area-network`, `internet`, `containers`, `tty`, `elevated`, and `unprivileged`. Invowk checks privilege status without synthesizing `INVOWK_INVOKING_USER` or elevating privileges.",
		"- **`OSC7577_TOKEN` hygiene**: stripped unconditionally across `container`, `virtual-sh`, `virtual-lua`, `-i` PTY sessions, SSH callbacks, `--ivk-watch` child commands, and host custom checks.",
		"",
		"## Security Auditing (`invowk audit`)",
		"Run `invowk audit --format json [path]` to run deterministic checkers covering:",
		"- Module metadata trust, lockfile v2.0 SHA-256 integrity, and module symlinks",
		"- Script obfuscation/exfiltration/traversal, `virtual-lua` API & `virtual.filesystem` exposure, and `OSC7577_TOKEN`/env leakage",
		"- Elevated-command file permissions (`privilege`, UPG-aware world/group-writable manifests, scripts, dotenvs)",
		"- Container mount risks (`container-mount`: module absolute bind-mounts, traversal, sensitive host paths, `selinux_label: \"none\"`)",
		"- Cross-surface compound risk correlation",
		"",
		"Optional LLM-assisted audit (`invowk audit --llm` / `--llm-provider`): inspect its prompt with `invowk agent audit prompt`.",
		"",
	}, "\n")
}

func renderCLITopic(commands []GuideCommandSummary) string {
	var b strings.Builder
	b.WriteString("# Invowk CLI Reference for Coding Agents\n\n## Command Tree\n\n")
	for _, cmd := range commands {
		fmt.Fprintf(&b, "- `invowk %s`: %s\n", cmd.Use, cmd.Short)
		for _, sub := range cmd.Subcommands {
			fmt.Fprintf(&b, "  - `invowk %s %s`: %s\n", cmd.Name, sub.Use, sub.Short)
		}
	}
	b.WriteString(`
## Key Flags & Routing
- Root persistent flags: ` + "`--ivk-color=auto|always|never`" + `, ` + "`--ivk-config / -c`" + `, ` + "`--ivk-no-cwd`" + `, ` + "`--ivk-interactive / -i`" + `, ` + "`--ivk-verbose / -v`" + `
- ` + "`cmd`" + ` flags: ` + "`--ivk-runtime / -r`" + `, ` + "`--ivk-from / -f`" + `, ` + "`--ivk-dry-run`" + `, ` + "`--ivk-watch / -W`" + `, ` + "`--ivk-force-rebuild`" + `, ` + "`--ivk-container-name`" + `
- Leaf execution flags (also accepted before command path for ` + "`passthrough: true`" + ` commands): ` + "`--ivk-env-file / -e`" + `, ` + "`--ivk-env-var / -E`" + `, ` + "`--ivk-env-inherit-{mode,allow,deny}`" + `, ` + "`--ivk-workdir / -w`" + `
- Disambiguation: ` + "`invowk cmd @source <command>`" + ` or ` + "`invowk cmd --ivk-from <source> <command>`" + `
- Wrapper completions: ` + "`invowk completion <bash|zsh|fish|powershell> --alias <name> --prefix \"<tokens>\"`" + ` (Bash requires ` + "`bash-completion` v2+" + `)

## Output & Terminal Protocols
- Non-TTY CLI output omits ANSI codes by default (` + "`--ivk-color=auto`" + `); child command stdio stays raw.
- ` + "`tui style`" + ` and ` + "`tui format`" + ` keep styling in pipes unless ` + "`--ivk-color=never`" + ` is passed.
- Interactive (` + "`-i`" + `), ` + "`invowk tui`" + `, and ` + "`--ivk-watch`" + ` emit OSC 7501 status on attached TTYs; ` + "`--ivk-watch`" + ` emits signed OSC 7577 resume records when ` + "`OSC7577_TOKEN`" + ` is set.
`)
	return b.String()
}

func allSchemaMetadata() []SchemaMetadata {
	invSchema := invowkfile.SchemaCUE()
	modSchema := invowkmod.SchemaCUE()
	cfgSchema := config.SchemaCUE()
	return []SchemaMetadata{
		{
			Name:        SchemaTargetInvowkfile.String(),
			Filename:    invowkfileFileName,
			Description: "Command definitions schema (#Invowkfile, #Command, #Implementation, runtimes, depends_on, workspace_mount, watch).",
			Bytes:       len(invSchema),
			Command:     "invowk agent schema invowkfile",
		},
		{
			Name:        SchemaTargetInvowkmod.String(),
			Filename:    invowkmodFileName,
			Description: "Module metadata schema (#Invowkmod, invowk_version, explicit requires).",
			Bytes:       len(modSchema),
			Command:     "invowk agent schema invowkmod",
		},
		{
			Name:        SchemaTargetConfig.String(),
			Filename:    config.ConfigFileName + "." + config.ConfigFileExt,
			Description: "User/operator configuration schema (#Config, container_engine, container.selinux_labeling, includes[].workspace_root, ui).",
			Bytes:       len(cfgSchema),
			Command:     "invowk agent schema config",
		},
	}
}

func schemaDocumentForTarget(target SchemaTarget) SchemaDocument {
	var filename, desc, schema string
	switch target {
	case SchemaTargetAll:
		return SchemaDocument{}
	case SchemaTargetInvowkfile:
		filename = invowkfileFileName
		desc = "Command definitions schema (#Invowkfile)."
		schema = invowkfile.SchemaCUE()
	case SchemaTargetInvowkmod:
		filename = invowkmodFileName
		desc = "Module metadata schema (#Invowkmod)."
		schema = invowkmod.SchemaCUE()
	case SchemaTargetConfig:
		filename = config.ConfigFileName + "." + config.ConfigFileExt
		desc = "User and operator configuration schema (#Config)."
		schema = config.SchemaCUE()
	}
	return SchemaDocument{
		Name:        target.String(),
		Filename:    filename,
		Description: desc,
		Bytes:       len(schema),
		Schema:      schema,
	}
}

func renderSchemaIndexText() string {
	var b strings.Builder
	b.WriteString("# Invowk Embedded CUE Schemas\n\n")
	for _, meta := range allSchemaMetadata() {
		fmt.Fprintf(&b, "- `%s` (%s, %d bytes): %s\n  Fetch: `%s`\n",
			meta.Name, meta.Filename, meta.Bytes, meta.Description, meta.Command)
	}
	return b.String()
}
