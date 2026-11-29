# Surface Verification Checklists

## Contents

- [S1: README](#s1-readmemd)
- [S2: Website Docs](#s2-website-docs-next-version-only)
- [S3: Snippet Data and CUE Schema Drift](#s3-snippet-data-and-cue-schema-drift)
- [S4: i18n Parity](#s4-i18n-parity)
- [S5: Architecture Diagrams](#s5-architecture-diagrams)
- [S6: Container Image Policy](#s6-container-image-policy)
- [S7: Config Defaults vs Docs](#s7-config-defaults-vs-docs)
- [S8: Homepage and Terminal Demo](#s8-homepage-and-terminal-demo)
- [S9: Security Audit Docs](#s9-security-audit-docs)
- [S10: LLM-Assisted Agent Authoring Docs](#s10-llm-assisted-agent-authoring-docs)
- [S11: Agent Workflow Docs](#s11-agent-workflow-docs)
- [S12: LLM-Facing CLI Outputs and Prompts](#s12-llm-facing-cli-outputs-and-prompts)

Each surface has a numbered checklist of verification items. Subagents report PASS, FAIL, SKIP,
or BLOCKED for every item. Findings are generated from FAIL items only; SKIP requires a registered
intentional simplification, and any BLOCKED item makes the audit incomplete.

Severity is pre-assigned per item to eliminate subjective classification. The severity levels
(ERROR, WARNING, INFO) follow the definitions in `structured-output-format.md`.

Finding Type is also pre-assigned per item. Use the listed type exactly; do not invent or
reinterpret categories during review.

Closed-world comparison rule: compare documented claims, examples, field lists, command syntax,
defaults, generated assets, and required coverage against the listed source of truth. Do not flag
omitted background context, alternative wording, or tone unless the check explicitly requires
complete coverage of that thing. Every FAIL must satisfy the Finding Admission Gate in
`structured-output-format.md`.

---

## §S1: README.md

**File scope**: `README.md`, using stable heading locators from `readme-sync-map.md`

**Source of truth mapping**: See `readme-sync-map.md` for the stable heading locators and source files (no line-number anchors).

| ID | Check | Source of Truth | Severity | Finding Type |
|---|---|---|---|---|
| S1-C01 | Features list accurately describes current capabilities | `pkg/`, `internal/`, `cmd/` code | WARNING | source-drift |
| S1-C02 | Installation section has correct URLs, platform table, Cosign verify command, and install paths | `scripts/install.sh`, `scripts/install.ps1`, `.goreleaser.yaml` | ERROR | cli-contract-drift |
| S1-C03 | Quick Start matches `invowk init` generated invowkfile content and CLI output format | `cmd/invowk/init.go`, run `invowk init --help` | ERROR | cli-contract-drift |
| S1-C04 | Invowkfile Format field names, types, and constraints match schema | `pkg/invowkfile/invowkfile_schema.cue` | ERROR | schema-drift |
| S1-C05 | Module Metadata field names and `requires` structure match schema | `pkg/invowkmod/invowkmod_schema.cue` | ERROR | schema-drift |
| S1-C06 | Dependencies dependency fields (`tools`, `cmds`, `filepaths`, `env_vars`, `capabilities`, `custom_checks`) and syntax match `#DependsOn` | `pkg/invowkfile/invowkfile_schema.cue` | ERROR | schema-drift |
| S1-C07 | Command Flags flag types, syntax, and validation options match `#Flag` | `pkg/invowkfile/invowkfile_schema.cue` | ERROR | schema-drift |
| S1-C08 | Command Arguments argument types, positional syntax, and validation match `#Argument` | `pkg/invowkfile/invowkfile_schema.cue` | ERROR | schema-drift |
| S1-C09 | Platform Compatibility uses "macos" (not "darwin"), struct format matches `#PlatformConfig` | `pkg/invowkfile/invowkfile_schema.cue` | ERROR | schema-drift |
| S1-C10 | Script Sources `script.content` / `script.file` syntax and path resolution match `#Implementation` | `pkg/invowkfile/invowkfile_schema.cue` | ERROR | schema-drift |
| S1-C11 | Interpreter Support config format matches `#InterpreterSpec` | `pkg/invowkfile/invowkfile_schema.cue` | ERROR | schema-drift |
| S1-C12 | Modules module structure, RDNS naming, and file layout match conventions | `pkg/invowkmod/`, module directory conventions | WARNING | source-drift |
| S1-C13 | Module Dependencies `requires` syntax uses `git_url` (not `git`), lock file format correct, no `v` prefix in versions | `pkg/invowkmod/invowkmod_schema.cue` `#ModuleRequirement` | ERROR | schema-drift |
| S1-C14 | Runtime Modes runtime descriptions, capabilities, and selection logic match code | `internal/runtime/` | WARNING | source-drift |
| S1-C15 | Configuration config fields, default values, and file location match source of truth | `internal/config/config_schema.cue`, CUE-derived `DefaultConfig()` | ERROR | source-drift |
| S1-C16 | Shell Completion supported shells and generation commands match code | `cmd/invowk/completion.go` | WARNING | cli-contract-drift |
| S1-C17 | Command Examples are accurate and produce described output | Actual CLI behavior | WARNING | cli-contract-drift |
| S1-C18 | Interactive TUI Components component list, flags, and behavior descriptions match code | `cmd/invowk/tui_*.go` | WARNING | source-drift |
| S1-C19 | Project Structure directory descriptions match actual layout | Actual directory layout (`ls`) | WARNING | source-drift |
| S1-C20 | Dependencies/Go dependency list and versions match | `go.mod` | WARNING | source-drift |
| S1-C21 | Performance and PGO description accuracy | `Makefile`, `default.pgo`, `internal/benchmark/` | INFO | source-drift |
| S1-C22 | Local SonarCloud command accuracy | `scripts/sonar-local.sh` | INFO | cli-contract-drift |
| S1-C23 | LLM-Assisted Agent Authoring matches `cmd/invowk/agent.go`, `internal/agentcmd/`, and provider/config behavior for command and module create/change/remove/prompt | `cmd/invowk/agent.go`, `internal/agentcmd/`, LLM flags/config | WARNING | source-drift |
| S1-C24 | Security Auditing matches audit CLI, scanners, report formats, and LLM opt-in behavior | `cmd/invowk/audit.go`, `internal/audit/`, `internal/auditllm/` | WARNING | source-drift |

---

## §S2: Website Docs (next version only)

**File scope**: exact S2-owned paths in `doc-ownership.json`. Never infer semantic coverage from
the broad `website/docs/` directory and never review `website/versioned_docs/`.

**Source of truth mapping**: Use each ownership entry's resolvable sources. Use
`consolidated-sync-map.md` as change-oriented supplemental guidance.

| ID | Check | Source of Truth | Severity | Finding Type |
|---|---|---|---|---|
| S2-C01 | Invowkfile schema reference page matches current schema field names, types, and constraints | `pkg/invowkfile/invowkfile_schema.cue` → `website/docs/reference/invowkfile-schema.mdx` | ERROR | schema-drift |
| S2-C02 | Invowkmod schema reference matches current module schema | `pkg/invowkmod/invowkmod_schema.cue` → `website/docs/modules/` pages | ERROR | schema-drift |
| S2-C03 | Module operation pages (validation, create, packaging, vendoring) match Go implementation | `internal/app/moduleops/`, `internal/app/modulesync/`, `pkg/invowkmod/` → `website/docs/modules/` pages | WARNING | source-drift |
| S2-C04 | Config schema reference default values and field names match schema-derived defaults | `internal/config/config_schema.cue` → `website/docs/reference/config-schema.mdx` | ERROR | source-drift |
| S2-C05 | Configuration options page default values match schema-derived defaults | `internal/config/config_schema.cue` → `website/docs/configuration/options.mdx` | ERROR | source-drift |
| S2-C06 | Container runtime page matches current container implementation | `internal/runtime/container*.go`, `internal/container/`, `internal/containerplan/`, `internal/provision/` → `website/docs/runtime-modes/container.mdx` | WARNING | source-drift |
| S2-C07 | Quickstart page matches `invowk init` output and getting-started snippets | `cmd/invowk/init.go` → `website/docs/getting-started/quickstart.mdx` | ERROR | cli-contract-drift |
| S2-C08 | CLI reference page matches current command structure, flags, and subcommands | `cmd/invowk/*.go` → `website/docs/reference/cli.mdx` | ERROR | cli-contract-drift |
| S2-C09 | Module CLI pages match module command implementation | `cmd/invowk/module*.go` → `website/docs/modules/` + `website/docs/reference/cli.mdx` | WARNING | cli-contract-drift |
| S2-C10 | Validate command documentation matches implementation | `cmd/invowk/validate.go` → `website/docs/reference/cli.mdx` | WARNING | cli-contract-drift |
| S2-C11 | Dependencies pages match dependency validation implementation | `internal/app/deps/`, `pkg/invowkfile/invowkfile_schema.cue` → `website/docs/dependencies/` pages | WARNING | cli-contract-drift |
| S2-C12 | TUI pages match TUI command implementation and flags | `cmd/invowk/tui_*.go` → `website/docs/tui/` pages | WARNING | cli-contract-drift |
| S2-C13 | No broken internal links (verified by `npm run build` in Step 1) | Build output | ERROR | navigation-drift |
| S2-C14 | `website/sidebars.ts` includes every intentional current doc page in a deterministic category | `website/docs/`, `website/sidebars.ts` | ERROR | navigation-drift |
| S2-C15 | Installation page and snippets match install scripts, release asset naming, platform support, and custom path examples | `scripts/install.sh`, `scripts/install.ps1`, `.goreleaser.yaml` → `website/docs/getting-started/installation.mdx`, `website/src/components/Snippet/data/getting-started.ts` | ERROR | snippet-drift |
| S2-C16 | Core-concepts pages accurately describe command structure, namespaces, implementations, and invowkfile structure | `pkg/invowkfile/`, `internal/discovery/` → `website/docs/core-concepts/` | ERROR | source-drift |
| S2-C17 | Environment pages accurately describe env files, variables, inheritance, and precedence | `pkg/invowkfile/invowkfile_schema.cue`, `pkg/invowkfile/env.go`, `internal/runtime/env*.go`, `internal/runtime/dotenv.go` → `website/docs/environment/` | ERROR | source-drift |
| S2-C18 | Flags and positional-argument pages match schema types, validation, naming, and CLI binding behavior | `pkg/invowkfile/invowkfile_schema.cue`, `pkg/invowkfile/flag.go`, `pkg/invowkfile/argument.go`, `cmd/invowk/cmd*.go` → `website/docs/flags-and-arguments/` | ERROR | schema-drift |
| S2-C19 | Your First Invowkfile teaches a valid file whose commands, runtimes, platforms, and dependencies match current contracts | `pkg/invowkfile/`, `cmd/invowk/init.go` → `website/docs/getting-started/your-first-invowkfile.mdx` | ERROR | source-drift |
| S2-C20 | Configuration overview matches config discovery, file locations, precedence, and schema behavior | `cmd/invowk/config.go`, `internal/config/` → `website/docs/configuration/overview.mdx` | WARNING | source-drift |
| S2-C21 | Runtime overview and selection behavior match runtime registration and execution orchestration | `internal/runtime/runtime.go`, `internal/runtime/registry_factory.go`, `internal/app/execute/`, `pkg/invowkfile/runtime.go` → `website/docs/runtime-modes/overview.mdx` | ERROR | source-drift |
| S2-C22 | Native runtime page matches host-shell, interpreter, workdir, environment, and platform behavior | `internal/runtime/native*.go`, `internal/runtime/script_resolver.go`, `pkg/invowkfile/invowkfile_schema.cue` → `website/docs/runtime-modes/native.mdx` | ERROR | source-drift |
| S2-C23 | Virtual-sh page matches embedded-shell, host-binary policy, utilities, interactivity, and non-sandbox security contract | `internal/runtime/sh.go`, `internal/runtime/virtual_*.go`, `internal/uroot/`, `pkg/invowkfile/runtime.go` → `website/docs/runtime-modes/virtual.mdx` | ERROR | source-drift |
| S2-C24 | Virtual-lua page matches golua execution, shared virtual policy, libraries, I/O, interactivity, and non-sandbox security contract | `internal/runtime/lua*.go`, `internal/runtime/virtual_policy.go`, `pkg/invowkfile/runtime.go` → `website/docs/runtime-modes/virtual-lua.mdx` | ERROR | source-drift |
| S2-C25 | Interpreter page matches interpreter schema, detection, arguments, dependency checks, and runtime-specific behavior | `pkg/invowkfile/interpreter_spec.go`, `pkg/invowkfile/dependency.go`, `internal/runtime/script_resolver.go`, runtime implementations → `website/docs/advanced/interpreters.mdx` | ERROR | source-drift |
| S2-C26 | Interactive-mode page matches runtime capability checks, adapters, TUI session behavior, and CLI flags | `internal/runtime/runtime.go`, `internal/app/commandadapters/interactive*.go`, `internal/tui/`, `cmd/invowk/cmd*.go` → `website/docs/advanced/interactive-mode.mdx` | WARNING | source-drift |
| S2-C27 | Platform-specific page matches platform schema names, selection behavior, and supported OS handling | `pkg/invowkfile/invowkfile_schema.cue`, `pkg/invowkfile/runtime.go`, `pkg/platform/`, runtime selection → `website/docs/advanced/platform-specific.mdx` | ERROR | schema-drift |
| S2-C28 | Working-directory page matches schema fields and native, virtual, and container resolution behavior | `pkg/invowkfile/workdir.go`, `internal/runtime/runtime.go`, runtime implementations → `website/docs/advanced/workdir.mdx` | ERROR | source-drift |
| S2-C29 | Benchmark history accurately describes benchmark sources, workflows, comparison data, and publication pipeline | `internal/benchmark/`, `.github/workflows/benchmarks*.yml`, `.github/workflows/pgo-benchstat.yml`, `scripts/bench-bmf.mjs`, `build/bencher/` → `website/docs/performance/benchmark-history.mdx` | WARNING | source-drift |

---

## §S3: Snippet Data and CUE Schema Drift

**File scope** (all live snippet data files; current expected inventory):
- `website/src/components/Snippet/data/core-concepts.ts`
- `website/src/components/Snippet/data/dependencies.ts`
- `website/src/components/Snippet/data/advanced.ts`
- `website/src/components/Snippet/data/modules.ts`
- `website/src/components/Snippet/data/runtime-modes.ts`
- `website/src/components/Snippet/data/config.ts`
- `website/src/components/Snippet/data/getting-started.ts`
- `website/src/components/Snippet/data/flags-args.ts`
- `website/src/components/Snippet/data/environment.ts`
- `website/src/components/Snippet/data/tui.ts`
- `website/src/components/Snippet/data/cli.ts`
- `website/src/components/Snippet/data/security.ts`

**Source of truth**: `pkg/invowkfile/invowkfile_schema.cue`, `pkg/invowkmod/invowkmod_schema.cue`,
`internal/config/config_schema.cue`. See `cue-drift-patterns.md` for the 6 patterns.

**Important exception**: Partial/fragment snippets that show individual CUE fields (e.g., just
`runtimes:` config) are intentionally incomplete. Only flag snippets that show a full `cmds` entry
with an implementation block but lack required fields.

### Pattern 1: Missing `platforms` field (per-file checks)

| ID | Check | Severity | Finding Type |
|---|---|---|---|
| S3-C01 | `core-concepts.ts` — All CUE snippets with `implementations:` blocks have `platforms:` (unless partial fragment) | ERROR | snippet-drift |
| S3-C02 | `dependencies.ts` — Same check | ERROR | snippet-drift |
| S3-C03 | `advanced.ts` — Same check | ERROR | snippet-drift |
| S3-C04 | `modules.ts` — Same check | ERROR | snippet-drift |
| S3-C05 | `runtime-modes.ts` — Same check | ERROR | snippet-drift |
| S3-C06 | `config.ts` — Same check | ERROR | snippet-drift |
| S3-C07 | `getting-started.ts` — Same check | ERROR | snippet-drift |
| S3-C08 | `flags-args.ts` — Same check | ERROR | snippet-drift |
| S3-C09 | `environment.ts` — Same check | ERROR | snippet-drift |
| S3-C10 | `tui.ts` — Same check | ERROR | snippet-drift |
| S3-C11 | `cli.ts` — Same check | ERROR | snippet-drift |
| S3-C12 | `security.ts` — Same check | ERROR | snippet-drift |

### Patterns 2–6: Cross-file checks (apply to all listed snippet files)

| ID | Check | Severity | Finding Type |
|---|---|---|---|
| S3-C13 | Pattern 2: `cmds` uses list syntax `[{...}]`, not map syntax `{...}` | ERROR | snippet-drift |
| S3-C14 | Pattern 3: `runtimes` and `platforms` are struct lists `[{name: "..."}]`, not string arrays `["..."]` | ERROR | snippet-drift |
| S3-C15 | Pattern 4: Module requires use `git_url:`, not `git:` | ERROR | snippet-drift |
| S3-C16 | Pattern 5: Version constraints have no `v` prefix (`"1.0.0"` not `"v1.0.0"`) | ERROR | snippet-drift |
| S3-C17 | Pattern 6: Config `includes` paths end with `.invowkmod` | ERROR | snippet-drift |

### General snippet quality

| ID | Check | Severity | Finding Type |
|---|---|---|---|
| S3-C18 | CUE field names in snippets match current schema field names (cross-reference against `.cue` files) | ERROR | schema-drift |
| S3-C19 | Snippet IDs referenced in MDX pages exist in the corresponding data file | ERROR | snippet-drift |

---

## §S4: i18n Parity

**File scope**: `website/i18n/pt-BR/` (mirrors `website/docs/`)

| ID | Check | Source of Truth | Severity | Finding Type |
|---|---|---|---|---|
| S4-C01 | `npm run docs:parity` passes (file parity, Snippet ID parity, Diagram ID parity) | Step 1 programmatic results | ERROR | i18n-structural-drift |
| S4-C02 | All `<Snippet id="...">` references in pt-BR MDX files match English counterparts | English `website/docs/` files | ERROR | i18n-structural-drift |
| S4-C03 | All `<Diagram id="...">` references in pt-BR MDX files match English counterparts | English `website/docs/` files | ERROR | i18n-structural-drift |
| S4-C04 | No missing pt-BR mirrors for English pages added in the last 30 days | `git log --since="30 days ago" --diff-filter=A -- website/docs/` | WARNING | i18n-structural-drift |
| S4-C05 | English pages whose latest commit is strictly more than 60 days newer than the pt-BR mirror have stale-prose risk — inspect the first 3 deterministic lag candidates | `review_docs.py i18n-candidates` using per-file English and pt-BR `git log --follow` epochs | WARNING | i18n-prose-staleness |
| S4-C06 | Exceptions in `website/docs-parity-exceptions.json` have valid justifications and refer to existing files | Exception file contents | INFO | i18n-structural-drift |

---

## §S5: Architecture Diagrams

**File scope**:
- D2 source files: live inventory from `docs/diagrams/` (`*.d2`, excluding experiments)
- Architecture prose: live inventory from `docs/architecture/` (`*.md`)
- Website architecture pages: `website/docs/architecture/`

**Source of truth mapping**: See `consolidated-sync-map.md` (diagram section).

| ID | Check | Source of Truth | Severity | Finding Type |
|---|---|---|---|---|
| S5-C01 | D2 syntax validates for every live D2 source file from Step 1 inventory | Step 1 programmatic results | ERROR | diagram-drift |
| S5-C02 | Diagram readability checks pass (`check-diagram-readability.sh` results) | Step 1 programmatic results | WARNING | diagram-drift |
| S5-C03 | Discovery-related diagrams (`flowchart-discovery.md`, `sequence-execution.md`) match current `internal/discovery/` package structure | `internal/discovery/` package names, exported types | WARNING | diagram-drift |
| S5-C04 | Runtime-related diagrams (`flowchart-runtime-selection.md`, `sequence-execution.md`) match current `internal/runtime/` structure | `internal/runtime/` package names, runtime types | WARNING | diagram-drift |
| S5-C05 | Command flow diagrams (`sequence-execution.md`) match current `cmd/invowk/` command structure | `cmd/invowk/` command files | WARNING | diagram-drift |
| S5-C06 | Discovery cache diagram (`flowcharts/discovery-cache.d2`) matches `cmd/invowk/app.go` cache implementation | `cmd/invowk/app.go` | WARNING | diagram-drift |
| S5-C07 | C4 container diagram (`c4-container.md`) includes all current packages and components | Actual package structure | WARNING | diagram-drift |
| S5-C08 | C4 context diagram (`c4-context.md`) reflects current external integrations | External integration points in code | WARNING | diagram-drift |
| S5-C09 | Server diagrams match current SSH/TUI server implementations | `internal/sshserver/`, `internal/tuiserver/` | WARNING | diagram-drift |
| S5-C10 | Architecture prose docs in `docs/architecture/` reference correct package names and component relationships | Actual package structure | INFO | source-drift |
| S5-C11 | Website architecture pages in `website/docs/architecture/` are consistent with `docs/architecture/` prose | `docs/architecture/` source files | INFO | source-drift |
| S5-C12 | Container component architecture page matches container engine, planning, provisioning, and runtime package relationships | `internal/container/`, `internal/containerplan/`, `internal/provision/`, `internal/runtime/container*.go`, `docs/architecture/c4-component-container.md` | WARNING | diagram-drift |
| S5-C13 | Runtime component architecture page matches runtime interfaces, implementations, adapters, and execution orchestration | `internal/runtime/`, `internal/app/commandadapters/`, `internal/app/execute/`, `docs/architecture/c4-component-runtime.md` | WARNING | diagram-drift |

---

## §S6: Container Image Policy

**File scope** (cross-cutting — checks all documentation surfaces):
- `README.md`
- `website/docs/` (all MDX files)
- `website/src/components/Snippet/data/*.ts` (all snippet data)
- `website/i18n/` (all i18n files)
- `docs/architecture/` (architecture prose)

| ID | Check | Source of Truth | Severity | Finding Type |
|---|---|---|---|---|
| S6-C01 | No `ubuntu:*` image references in any documentation file | Step 1 grep results + manual scan | ERROR | policy-violation |
| S6-C02 | No `alpine:*` image references in any documentation file | Step 1 grep results + manual scan | ERROR | policy-violation |
| S6-C03 | No `mcr.microsoft.com/windows/*` image references in any documentation file | Step 1 grep results + manual scan | ERROR | policy-violation |
| S6-C04 | All generic container examples use `debian:stable-slim` | Manual scan of CUE snippets with container runtime | ERROR | policy-violation |
| S6-C05 | Language-specific images (e.g., `golang:1.27`, `python:3-slim`, `node:22-slim`) appear only in language-specific runtime demos, not in general container examples | Manual scan | WARNING | policy-violation |
| S6-C06 | CUE snippets with `container` runtime have `image:` field referencing `debian:stable-slim` (unless language-specific demo) | Snippet data files with container runtime config | ERROR | policy-violation |

---

## §S7: Config Defaults vs Docs

**File scope**:
- Source of truth: `internal/config/config_schema.cue`
- Runtime default entrypoint: `internal/config/types.go` (`DefaultConfig()` function, CUE-derived)
- Doc targets:
  - `website/docs/reference/config-schema.mdx`
  - `website/docs/configuration/options.mdx`
  - `website/i18n/pt-BR/docusaurus-plugin-content-docs/current/reference/config-schema.mdx`
  - `website/i18n/pt-BR/docusaurus-plugin-content-docs/current/configuration/options.mdx`

| ID | Check | Source of Truth | Severity | Finding Type |
|---|---|---|---|---|
| S7-C01 | All fields in the CUE-derived default config are documented in `config-schema.mdx` with matching default values | `internal/config/config_schema.cue` → `config-schema.mdx` | ERROR | source-drift |
| S7-C02 | All fields in the CUE-derived default config are documented in `options.mdx` with matching default values | `internal/config/config_schema.cue` → `options.mdx` | ERROR | source-drift |
| S7-C03 | Config field names in docs match CUE schema field names (JSON tags in Go struct match CUE field names) | `internal/config/config_schema.cue` | ERROR | schema-drift |
| S7-C04 | pt-BR mirror of `config-schema.mdx` has matching default values and field names | English `config-schema.mdx` | ERROR | i18n-prose-staleness |
| S7-C05 | pt-BR mirror of `options.mdx` has matching default values and field names | English `options.mdx` | ERROR | i18n-prose-staleness |
| S7-C06 | Dual-prefix config snippets in `config.ts`: every `config/X` snippet has a corresponding `reference/config/X` with equivalent content | `website/src/components/Snippet/data/config.ts` | WARNING | snippet-drift |
| S7-C07 | Config snippet content matches current CUE-derived default values | `internal/config/config_schema.cue` | ERROR | snippet-drift |

---

## §S8: Homepage and Terminal Demo

**File scope**: `website/src/pages/index.tsx`

**Reference**: `intentional-simplifications.md` registry entries for homepage and terminal demo.

| ID | Check | Source of Truth | Severity | Finding Type |
|---|---|---|---|---|
| S8-C01 | Terminal demo CUE syntax is valid (even if simplified, it should not show broken syntax) | CUE language syntax rules | ERROR | cli-contract-drift |
| S8-C02 | Terminal demo CLI commands shown are real invowk commands (not renamed/removed ones) | `cmd/invowk/*.go` | ERROR | cli-contract-drift |
| S8-C03 | Terminal demo does not show features that have been removed or significantly changed | Current codebase behavior | WARNING | source-drift |
| S8-C04 | Homepage feature claims match current capabilities (no removed features, no future features) | `pkg/`, `internal/`, `cmd/` code | WARNING | source-drift |
| S8-C05 | Intentional simplifications match registry entries in `intentional-simplifications.md` (no new unregistered simplifications) | `intentional-simplifications.md` | INFO | source-drift |

---

## §S9: Security Audit Docs

**File scope**:
- `website/docs/security/audit.mdx`
- `website/src/components/Snippet/data/security.ts`
- `website/docs/reference/cli.mdx` audit entries
- `README.md` Security Auditing section

**Source of truth**:
- `cmd/invowk/audit.go`
- `cmd/invowk/llm_flags.go`
- `internal/audit/`
- `internal/auditllm/`
- `internal/app/llmconfig/`

| ID | Check | Source of Truth | Severity | Finding Type |
|---|---|---|---|---|
| S9-C01 | Audit command syntax, path argument, and flags match Cobra command definitions | `cmd/invowk/audit.go`, `cmd/invowk/llm_flags.go` | ERROR | security-contract-drift |
| S9-C02 | Audit exit codes in docs match `auditExitClean`, `auditExitFindings`, and `auditExitError` | `cmd/invowk/audit.go` | ERROR | security-contract-drift |
| S9-C03 | JSON output fields, summary fields, and suppressed-finding fields match CLI DTOs | `cmd/invowk/audit.go` | ERROR | security-contract-drift |
| S9-C04 | Severity levels and filtering docs match `internal/audit/severity.go` | `internal/audit/severity.go` | ERROR | security-contract-drift |
| S9-C05 | Category names and checker descriptions match current built-in checkers | `internal/audit/types.go`, `internal/audit/checks_*.go`, `internal/audit/checker.go` | WARNING | security-contract-drift |
| S9-C06 | Finding-code and compound-threat descriptions match current correlator rules | `internal/audit/finding_codes.go`, `internal/audit/correlator.go` | WARNING | security-contract-drift |
| S9-C07 | LLM audit docs state explicit opt-in behavior and provider/config rules accurately | `cmd/invowk/audit.go`, `cmd/invowk/llm_flags.go`, `internal/app/llmconfig/` | ERROR | security-contract-drift |
| S9-C08 | Security audit snippets and reference CLI snippets match current commands and flags | `website/src/components/Snippet/data/security.ts`, `cmd/invowk/audit.go` | ERROR | snippet-drift |
| S9-C09 | README security audit section matches website audit docs and source of truth | `README.md`, `website/docs/security/audit.mdx`, audit code | WARNING | source-drift |
| S9-C10 | Audit CI examples avoid unsafe shell patterns and accurately handle exit code 1 findings | `cmd/invowk/audit.go`, documented CI snippets | WARNING | security-contract-drift |

---

## §S10: LLM-Assisted Agent Authoring Docs

**File scope**:
- `website/docs/advanced/llm-assisted-authoring.mdx`
- `website/src/components/Snippet/data/cli.ts`
- `website/docs/reference/cli.mdx` agent command entries
- `README.md` LLM-Assisted Agent Authoring section

**Source of truth**:
- `cmd/invowk/agent.go`
- `cmd/invowk/agent_guide.go`
- `cmd/invowk/llm_flags.go`
- `internal/agentcmd/`
- `internal/audit/llm_prompt.go`
- `internal/app/llmconfig/`
- `internal/llm/`

| ID | Check | Source of Truth | Severity | Finding Type |
|---|---|---|---|---|
| S10-C01 | `invowk agent guide`, `invowk agent schema`, `invowk agent audit prompt`, `invowk agent cmd prompt`, and `invowk agent mod prompt` syntax, arguments, flags, and output-format values match implementation | `cmd/invowk/agent.go`, `cmd/invowk/agent_guide.go`, `internal/agentcmd/prompt.go`, `internal/agentcmd/guide.go` | ERROR | cli-contract-drift |
| S10-C02 | `invowk agent cmd create/change/remove` and `invowk agent mod create/change/remove` syntax, flags, force gates, and mutually exclusive mode rules match implementation | `cmd/invowk/agent.go` | ERROR | cli-contract-drift |
| S10-C03 | Shared LLM flags and defaults match `bindLLMFlags` and resolver defaults | `cmd/invowk/llm_flags.go`, `internal/app/llmconfig/`, `internal/auditllm/` | ERROR | cli-contract-drift |
| S10-C04 | Docs correctly distinguish configured-default behavior for LLM-backed `agent cmd`/`agent mod` create/change from audit opt-in behavior | `cmd/invowk/agent.go`, `cmd/invowk/audit.go`, `internal/app/llmconfig/` | ERROR | source-drift |
| S10-C05 | Validation behavior for generated commands and module file bundles matches `internal/agentcmd` implementation | `internal/agentcmd/create.go`, `internal/agentcmd/module.go`, `internal/agentcmd/patch.go` | WARNING | source-drift |
| S10-C06 | Snippets referenced by LLM authoring docs exist and match current CLI behavior | `website/src/components/Snippet/data/cli.ts`, `cmd/invowk/agent.go` | ERROR | snippet-drift |
| S10-C07 | README LLM authoring section matches website docs and source of truth | `README.md`, `website/docs/advanced/llm-assisted-authoring.mdx`, agent code | WARNING | source-drift |
| S10-C08 | Privacy/caution wording accurately states what content is sent to the configured provider | `internal/agentcmd/create.go`, `cmd/invowk/agent.go` | WARNING | source-drift |

---

## §S11: Agent Workflow Docs

**File scope**:
- `.agents/skills/review-docs/SKILL.md`
- `.agents/skills/review-docs/references/*.md`
- `.agents/commands/review-docs.md`
- `.agents/skills/docs/SKILL.md`
- `AGENTS.md`

**Source of truth**: Live repository documentation surfaces and this checklist.

| ID | Check | Source of Truth | Severity | Finding Type |
|---|---|---|---|---|
| S11-C01 | Ownership validator proves every live website page has exactly one non-mechanical semantic owner with resolvable sources of truth | `website/docs/`, `doc-ownership.json`, `scripts/review_docs.py` | ERROR | coverage-gap |
| S11-C02 | Live snippet data inventory is fully assigned to checklist surfaces | `website/src/components/Snippet/data/`, `surface-checklists.md` | ERROR | coverage-gap |
| S11-C03 | Slash-command wrapper references the current number of surfaces and subagents | `.agents/commands/review-docs.md`, `SKILL.md` | ERROR | agent-docs-drift |
| S11-C04 | Related docs skill references current snippet file count and sync-map guidance | `.agents/skills/docs/SKILL.md`, live snippet data files | WARNING | agent-docs-drift |
| S11-C05 | Structured output format lists every active surface and required finding fields | `structured-output-format.md`, `surface-checklists.md` | ERROR | agent-docs-drift |
| S11-C06 | Verification command reference includes all current mechanical gates | `verification-commands.md`, `website/package.json`, `scripts/` | WARNING | agent-docs-drift |
| S11-C07 | `AGENTS.md` indexes still match `.agents/skills/`, `.agents/commands/`, and `.agents/rules/` | `make check-agent-docs` | ERROR | agent-docs-drift |
| S11-C08 | Review-docs skill body, ownership contract, and generated totals agree with the checklist inventory | `SKILL.md`, `doc-ownership.json`, `surface-checklists.md`, `scripts/review_docs.py` | ERROR | agent-docs-drift |
| S11-C09 | Generated-version asset checks are represented in the workflow without reviewing frozen versioned docs manually | `scripts/validate-version-assets.mjs`, `verification-commands.md`, `SKILL.md` | INFO | generated-asset-drift |

Derive current per-surface and grand totals with:

```bash
.agents/skills/review-docs/scripts/review_docs.py validate
```

---

## §S12: LLM-Facing CLI Outputs and Prompts

**File scope**:
- `internal/agentcmd/guide.go`
- `internal/agentcmd/prompt.go`
- `internal/audit/prompts/llm_system.md`
- `internal/audit/llm_prompt.go`
- `cmd/invowk/agent.go`
- `cmd/invowk/agent_guide.go`
- `cmd/invowk/root.go`
- `cmd/invowk/audit.go`

**Source of truth**:
- `pkg/invowkfile/`, `pkg/invowkmod/`
- `internal/config/`, `internal/runtime/`, `internal/container/`, `internal/discovery/`, `internal/app/deps/`, `internal/audit/`
- `cmd/invowk/`
- `AGENTS.md` (Hard invariants) and live CLI outputs (`go run . agent ...`)

| ID | Check | Source of Truth | Severity | Finding Type |
|---|---|---|---|---|
| S12-C01 | `invowk agent guide` (overview and topics `runtimes`, `modules`, `config`, `security`, `cli`, in `text` and `json`) reflects current Cobra commands, `--ivk-*` flags, `passthrough` routing, terminal protocols, and exit codes | `cmd/invowk/root.go`, `cmd/invowk/cmd.go`, `cmd/invowk/cmd_discovery.go`, `cmd/invowk/agent*.go`, `cmd/invowk/exit_error.go` | ERROR | cli-contract-drift |
| S12-C02 | Every field name, enum value, default, and constraint cited in `invowk agent guide` matches embedded CUE schemas and schema-derived config defaults, with no removed keys or nonexistent enums | `pkg/invowkfile/invowkfile_schema.cue`, `pkg/invowkmod/invowkmod_schema.cue`, `internal/config/config_schema.cue`, `internal/config/types.go` | ERROR | schema-drift |
| S12-C03 | Runtime guidance across `invowk agent guide`, `invowk agent cmd prompt`, `invowk agent mod prompt`, and `invowk agent audit prompt` matches actual `virtual-sh`, `virtual-lua` (`invowk.*` bridge, global `arg` / `...`, no `invowk.args`, disabled APIs), `native`, and `container` behavior | `internal/runtime/`, `internal/container/`, `pkg/invowkfile/runtime.go` | ERROR | source-drift |
| S12-C04 | All LLM-facing outputs preserve hard invariants: virtual runtimes are never sandboxes (`env_inherit_mode: "all"`, native `allowed_binaries`), containers are Linux-only with `debian:stable-slim` (never Alpine/Ubuntu/Windows), explicit-only module requires (lock v2.0), and static `depends_on.cmds` scope | `AGENTS.md`, `internal/app/deps/deps.go`, `internal/discovery/` | ERROR | policy-violation |
| S12-C05 | `invowk agent schema` (index and targets `invowkfile`, `invowkmod`, `config`, in `text` and `json`) emits exact verbatim embedded CUE schemas and byte counts without generation-prompt wrappers | `pkg/invowkfile/invowkfile_schema.cue`, `pkg/invowkmod/invowkmod_schema.cue`, `internal/config/config_schema.cue` | ERROR | schema-drift |
| S12-C06 | `invowk agent cmd prompt [op]` and `invowk agent mod prompt [op]` (`text` and `json`) specify accurate JSON contracts (`command_cue`, `invowkmod_cue`/`invowkfile_cue`, `summary`), deduplicated schemas, deterministic removal, and validation/repair behavior | `internal/agentcmd/create.go`, `internal/agentcmd/module.go`, `internal/agentcmd/patch.go` | ERROR | cli-contract-drift |
| S12-C07 | `invowk agent audit prompt` (`text` and `json`) and `invowk audit --llm` prompt assembly reflect current categories, severities, structured JSON schema, `<untrusted_script>` framing, metadata sanitization, and threat model | `internal/audit/finding.go`, `internal/audit/checks_*.go`, `internal/audit/llm_prompt.go`, `internal/audit/prompts/llm_system.md` | ERROR | security-contract-drift |
| S12-C08 | Context budget and prompt hygiene: `invowk agent guide` overview stays compact (`<= 10 KiB`) without headless JSON directives, multi-op prompt catalogs do not duplicate full schemas, and CLI help points agents to canonical entry points | `internal/agentcmd/guide.go`, `internal/agentcmd/prompt.go`, `cmd/invowk/root.go`, `cmd/invowk/agent.go`, `cmd/invowk/audit.go` | WARNING | source-drift |
