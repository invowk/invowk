import type { Snippet } from '../snippets';

export const cliSnippets = {
  // =============================================================================
  // CLI COMMANDS
  // =============================================================================

  'cli/list-commands': {
    language: 'bash',
    code: `invowk cmd`,
  },

  'cli/run-command': {
    language: 'bash',
    code: `invowk cmd build`,
  },

  'cli/run-subcommands': {
    language: 'bash',
    code: `invowk cmd test unit
invowk cmd test coverage`,
  },

  'cli/runtime-override': {
    language: 'bash',
    code: `# Use the default (native)
invowk cmd test unit

# Explicitly use virtual-sh runtime
invowk cmd test unit --ivk-runtime virtual-sh`,
  },

  'cli/cue-validate': {
    language: 'bash',
    code: `cue vet invowkfile.cue path/to/invowkfile_schema.cue -d '#Invowkfile'`,
  },

  // =============================================================================
  // CLI OUTPUT EXAMPLES
  // =============================================================================

  'cli/output-list-commands': {
    language: 'text',
    code: `Available Commands
  (* = default runtime)

From invowkfile:
  build - Build the project [native*] (linux, macos, windows)
  test unit - Run unit tests [native*, virtual-sh] (linux, macos, windows)
  test coverage - Run tests with coverage [native*] (linux, macos, windows)
  clean - Remove build artifacts [native*] (linux, macos)`,
  },

  'cli/output-deps-not-satisfied': {
    language: 'text',
    code: `✗ Dependencies not satisfied!

Cannot run command 'build' because some dependencies are missing.

Missing Tools:
  • go - not found in PATH

Fix the missing dependencies and try again, or update your invowkfile to remove unnecessary ones.`,
  },

  // =============================================================================
  // CLI REFERENCE - ADDITIONAL
  // =============================================================================

  'cli/cmd-examples': {
    language: 'bash',
    code: `# List all available commands
invowk cmd

# Run a command
invowk cmd build

# Run a nested command
invowk cmd test unit

# Run with a specific runtime
invowk cmd build --ivk-runtime container

# Run with arguments
invowk cmd greet -- "World"

# Run with flags
invowk cmd deploy --env production`,
  },

  'cli/init-examples': {
    language: 'bash',
    code: `# Create a default invowkfile
invowk init

# Create a minimal invowkfile
invowk init --template minimal

# Overwrite existing invowkfile
invowk init --force`,
  },

  'cli/config-examples': {
    language: 'bash',
    code: `# Set container engine
invowk config set container_engine podman

# Set default runtime
invowk config set default_runtime virtual-sh

# Set nested value
invowk config set ui.color_scheme dark`,
  },

  'cli/completion-all': {
    language: 'bash',
    code: `# Bash
eval "$(invowk completion bash)"

# Zsh
eval "$(invowk completion zsh)"

# Fish
invowk completion fish > ~/.config/fish/completions/invowk.fish

# PowerShell
invowk completion powershell | Out-String | Invoke-Expression`,
  },

  // =============================================================================
  // REFERENCE - CLI
  // =============================================================================

  'reference/cli/invowk-syntax': {
    language: 'bash',
    code: `invowk [flags]
invowk [command]`,
  },

  'reference/cli/cmd-syntax': {
    language: 'bash',
    code: `invowk cmd [flags]
invowk cmd [command-name] [flags] [-- args...]`,
  },

  'reference/cli/cmd-examples': {
    language: 'bash',
    code: `# List all available commands
invowk cmd

# Run a command
invowk cmd build

# Run a nested command
invowk cmd test unit

# Run with a specific runtime
invowk cmd build --ivk-runtime container

# Run with arguments
invowk cmd greet -- "World"

# Run with flags
invowk cmd deploy --env production`,
  },

  'reference/cli/cmd-watch-examples': {
    language: 'bash',
    code: `# Watch mode (re-execute on file changes)
invowk cmd dev --ivk-watch
invowk cmd dev -W

# Dry-run mode (print execution plan, don't execute)
invowk cmd build --ivk-dry-run`,
  },

  'reference/cli/init-syntax': {
    language: 'bash',
    code: `invowk init [flags] [filename]`,
  },

  'reference/cli/init-examples': {
    language: 'bash',
    code: `# Create a default invowkfile
invowk init

# Create a minimal invowkfile
invowk init --template minimal

# Overwrite existing invowkfile
invowk init --force`,
  },

  'reference/cli/config-syntax': {
    language: 'bash',
    code: `invowk config [command]`,
  },

  'reference/cli/config-show-syntax': {
    language: 'bash',
    code: `invowk config show`,
  },

  'reference/cli/config-dump-syntax': {
    language: 'bash',
    code: `invowk config dump`,
  },

  'reference/cli/config-path-syntax': {
    language: 'bash',
    code: `invowk config path`,
  },

  'reference/cli/config-init-syntax': {
    language: 'bash',
    code: `invowk config init`,
  },

  'reference/cli/config-set-syntax': {
    language: 'bash',
    code: `invowk config set <key> <value>`,
  },

  'reference/cli/config-set-examples': {
    language: 'bash',
    code: `# Set container engine
invowk config set container_engine podman

# Set default runtime
invowk config set default_runtime virtual-sh

# Set UI options
invowk config set ui.color_scheme dark
invowk config set ui.verbose true
invowk config set ui.interactive false

# Set virtual runtime options
invowk config set virtual.utilities.enabled true`,
  },

  'reference/cli/module-syntax': {
    language: 'bash',
    code: `invowk module [command]`,
  },

  'reference/cli/module-create-syntax': {
    language: 'bash',
    code: `invowk module create <name> [flags]`,
  },

  'reference/cli/module-create-examples': {
    language: 'bash',
    code: `# Create a module with RDNS naming
invowk module create com.example.mytools

# Override module ID and description
invowk module create mytools --module-id com.example.tools --description "Shared tools"

# Create with scripts directory
invowk module create mytools --scripts`,
  },

  'reference/cli/module-list-syntax': {
    language: 'bash',
    code: `invowk module list`,
  },

  'reference/cli/module-archive-syntax': {
    language: 'bash',
    code: `invowk module archive <path> [flags]`,
  },

  'reference/cli/module-import-syntax': {
    language: 'bash',
    code: `invowk module import <source> [flags]`,
  },

  'reference/cli/module-add-syntax': {
    language: 'bash',
    code: `invowk module add <git-url> <version> [flags]`,
  },

  'reference/cli/module-add-examples': {
    language: 'bash',
    code: `invowk module add https://github.com/user/utils.git ^1.0.0
invowk module add git@github.com:user/tools.git ~2.1.0 --alias mytools
invowk module add https://github.com/user/monorepo.git ^1.0.0 --path packages/io.example.cli.invowkmod`,
  },

  'reference/cli/module-remove-syntax': {
    language: 'bash',
    code: `invowk module remove <identifier>`,
  },

  'reference/cli/module-sync-syntax': {
    language: 'bash',
    code: `invowk module sync`,
  },

  'reference/cli/module-update-syntax': {
    language: 'bash',
    code: `invowk module update [identifier]`,
  },

  'reference/cli/module-deps-syntax': {
    language: 'bash',
    code: `invowk module deps`,
  },

  'reference/cli/module-vendor-syntax': {
    language: 'bash',
    code: `invowk module vendor [module-path]`,
  },

  'reference/cli/tui-syntax': {
    language: 'bash',
    code: `invowk tui [command] [flags]`,
  },

  'reference/cli/tui-input-syntax': {
    language: 'bash',
    code: `invowk tui input [flags]`,
  },

  'reference/cli/tui-write-syntax': {
    language: 'bash',
    code: `invowk tui write [flags]`,
  },

  'reference/cli/tui-choose-syntax': {
    language: 'bash',
    code: `invowk tui choose [options...] [flags]`,
  },

  'reference/cli/tui-confirm-syntax': {
    language: 'bash',
    code: `invowk tui confirm [prompt] [flags]`,
  },

  'reference/cli/tui-filter-syntax': {
    language: 'bash',
    code: `invowk tui filter [options...] [flags]`,
  },

  'reference/cli/tui-file-syntax': {
    language: 'bash',
    code: `invowk tui file [path] [flags]`,
  },

  'reference/cli/tui-table-syntax': {
    language: 'bash',
    code: `invowk tui table [flags]`,
  },

  'reference/cli/tui-spin-syntax': {
    language: 'bash',
    code: `invowk tui spin [flags] -- command [args...]`,
  },

  'reference/cli/tui-pager-syntax': {
    language: 'bash',
    code: `invowk tui pager [file] [flags]`,
  },

  'reference/cli/tui-format-syntax': {
    language: 'bash',
    code: `invowk tui format [text...] [flags]`,
  },

  'reference/cli/tui-style-syntax': {
    language: 'bash',
    code: `invowk tui style [text...] [flags]`,
  },

  'reference/cli/validate-syntax': {
    language: 'bash',
    code: `invowk validate [path]`,
  },

  'reference/cli/validate-examples': {
    language: 'bash',
    code: `# Validate the entire workspace (discovery + diagnostics)
invowk validate

# Validate a single invowkfile
invowk validate ./invowkfile.cue

# Validate a module (always includes deep validation)
invowk validate ./mymod.invowkmod

# Validate a directory containing an invowkfile
invowk validate ./my-project/`,
  },

  'agent/authoring-prompt': {
    language: 'bash',
    code: `# Start here if you are an external coding agent unfamiliar with Invowk
invowk agent guide
invowk agent guide runtimes
invowk agent schema invowkfile
invowk agent audit prompt

# Print operation-aware command prompts for headless generators
invowk agent cmd prompt
invowk agent cmd prompt change --format json

# Print operation-aware module prompts
invowk agent mod prompt
invowk agent mod prompt create --format json`,
  },

  'agent/create-command': {
    language: 'bash',
    code: `# With no configured provider, use an OpenAI-compatible local server
invowk agent cmd create docs --llm --llm-url http://localhost:1234/v1 'add a docs build command'

# Configure once, then generate without per-run LLM flags
invowk config set llm.provider codex
invowk agent cmd create lint 'add a lint command that runs golangci-lint'

# Generate and patch invowkfile.cue using the best available provider
invowk agent cmd create test --llm-provider auto 'add a test command'

# Change or remove an existing command
invowk agent cmd change lint --llm-provider claude 'run golangci-lint with --fix support'
invowk agent cmd remove lint --dry-run

# Preview the patch without writing
invowk agent cmd create release --llm-provider codex --dry-run 'add a release command'

# Print only the generated command object
invowk agent cmd create checklist --llm-provider claude --print 'add a release checklist command'

# Create, change, or remove a local module
invowk agent mod create io.example.tools --llm-provider codex 'create portable project tools'
invowk agent mod change io.example.tools --llm-provider codex 'add a formatting command'
invowk agent mod remove io.example.tools --dry-run`,
  },

  'reference/cli/agent-guide-syntax': {
    language: 'bash',
    code: `invowk agent guide [topic] [flags]`,
  },

  'reference/cli/agent-schema-syntax': {
    language: 'bash',
    code: `invowk agent schema [invowkfile|invowkmod|config] [flags]`,
  },

  'reference/cli/agent-audit-prompt-syntax': {
    language: 'bash',
    code: `invowk agent audit prompt [flags]`,
  },

  'reference/cli/agent-prompt-syntax': {
    language: 'bash',
    code: `invowk agent cmd prompt [operation] [flags]`,
  },

  'reference/cli/agent-create-syntax': {
    language: 'bash',
    code: `invowk agent cmd create <name> [description...] [flags]`,
  },

  'reference/cli/agent-change-syntax': {
    language: 'bash',
    code: `invowk agent cmd change <name> [description...] [flags]`,
  },

  'reference/cli/agent-remove-syntax': {
    language: 'bash',
    code: `invowk agent cmd remove <name> [flags]`,
  },

  'reference/cli/agent-mod-prompt-syntax': {
    language: 'bash',
    code: `invowk agent mod prompt [operation] [flags]`,
  },

  'reference/cli/agent-mod-create-syntax': {
    language: 'bash',
    code: `invowk agent mod create <module-id> [description...] [flags]`,
  },

  'reference/cli/agent-mod-change-syntax': {
    language: 'bash',
    code: `invowk agent mod change <module-id-or-path> [description...] [flags]`,
  },

  'reference/cli/agent-mod-remove-syntax': {
    language: 'bash',
    code: `invowk agent mod remove <module-id-or-path> [flags]`,
  },

  'reference/cli/agent-examples': {
    language: 'bash',
    code: `# Coding-agent onboarding and raw schema inspection
invowk agent guide
invowk agent guide --format json
invowk agent guide security
invowk agent schema invowkfile
invowk agent audit prompt --format json

# Print the command-authoring system prompt
invowk agent cmd prompt

# Generate and add a command with provider auto-detection
invowk agent cmd create format --llm-provider auto 'add a format command'

# Preview instead of writing
invowk agent cmd create test --llm-provider codex --dry-run 'add a test command'

# Change an existing command
invowk agent cmd change lint --llm-provider claude 'improve the lint command'

# Verify the written command can resolve to an execution plan
invowk agent cmd create release --llm-provider codex --verify 'add a release command'

# Read the request from a file
invowk agent cmd create docs --llm-provider gemini --from-file command-request.md

# Author a local module
invowk agent mod create io.example.tools --llm-provider codex 'create project tools'
invowk agent mod change io.example.tools --llm-provider codex 'add formatter'
invowk agent mod remove io.example.tools --dry-run`,
  },

  'reference/cli/completion-syntax': {
    language: 'bash',
    code: `invowk completion [bash|zsh|fish|powershell] [--alias <name>] [--prefix <tokens>]`,
  },

  'reference/cli/completion-examples': {
    language: 'bash',
    code: `# Bash (V2; requires bash-completion v2+)
eval "$(invowk completion bash)"

# Zsh
eval "$(invowk completion zsh)"

# Fish
invowk completion fish > ~/.config/fish/completions/invowk.fish

# PowerShell
invowk completion powershell | Out-String | Invoke-Expression`,
  },

  'reference/cli/completion-wrapper': {
    language: 'bash',
    code: `# Example standalone wrapper (/usr/local/bin/cst):
#!/usr/bin/env sh
exec invowk -c /etc/cst/config.cue --ivk-no-cwd --ivk-color=auto cmd cst "$@"

# Generate shell completions bound to 'cst' (non-colliding with 'invowk'):
eval "$(invowk completion bash --alias cst --prefix "-c /etc/cst/config.cue --ivk-no-cwd cmd cst")"
eval "$(invowk completion zsh --alias cst --prefix "-c /etc/cst/config.cue --ivk-no-cwd cmd cst")"
invowk completion fish --alias cst --prefix "-c /etc/cst/config.cue --ivk-no-cwd cmd cst" > ~/.config/fish/completions/cst.fish
invowk completion powershell --alias cst --prefix "-c /etc/cst/config.cue --ivk-no-cwd cmd cst" | Out-String | Invoke-Expression`,
  },

  'reference/cli/help-syntax': {
    language: 'bash',
    code: `invowk help [command]`,
  },

  'reference/cli/help-examples': {
    language: 'bash',
    code: `invowk help
invowk help cmd
invowk help config set`,
  },

  'reference/cli/error-no-invowkfile': {
    language: 'text',
    code: `# No invowkfile found!

We searched for an invowkfile but couldn't find one in the expected locations.

## Search locations (in order of precedence):
1. Current directory (invowkfile and sibling modules)
2. Configured includes (module paths from config)
3. ~/.invowk/cmds/ (modules only)

## Things you can try:
• Create an invowkfile in your current directory:
  $ invowk init

• Or specify a different directory:
  $ cd /path/to/your/project`,
  },

  'reference/cli/error-parse-failed': {
    language: 'text',
    code: `✗ Failed to parse /path/to/invowkfile.cue: invowkfile validation failed:
  #Invowkfile.cmds.0.implementations.0.runtimes.0.name: 3 errors in empty disjunction

# Failed to parse invowkfile!

Your invowkfile contains syntax errors or invalid configuration.

## Common issues:
- Invalid CUE syntax (missing quotes, braces, etc.)
- Unknown field names
- Invalid values for known fields
- Missing required fields (name, script for commands)

## Things you can try:
- Check the error message above for the specific line/column
- Validate your CUE syntax using the cue command-line tool
- Run with verbose mode for more details:
  $ invowk --ivk-verbose cmd`,
  },
} satisfies Record<string, Snippet>;
