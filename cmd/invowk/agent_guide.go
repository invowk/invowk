// SPDX-License-Identifier: MPL-2.0

package cmd

import (
	"fmt"

	"github.com/spf13/cobra"

	"github.com/invowk/invowk/internal/agentcmd"
	"github.com/invowk/invowk/internal/audit"
)

func newAgentGuideCommand() *cobra.Command {
	var format string

	cmd := &cobra.Command{
		Use:   "guide [topic]",
		Short: "Print a coding-agent orientation guide for Invowk",
		Long: `Print a concise coding-agent orientation guide with Invowk's mental model,
hard invariants, verification workflow, command map, and drill-down paths.

Optional [topic] selects a focused section:
  runtimes   virtual-sh, virtual-lua (bridge + arg/...), native, and container
  modules    *.invowkmod layout, invowk_version, explicit requires, and lock v2.0
  config     config.cue precedence and operator-only settings
  security   non-sandbox boundaries, container mounts, and invowk audit
  cli        command tree, flags, passthrough, completion, and exit codes`,
		Args: cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			rawTopic := ""
			if len(args) > 0 {
				rawTopic = args[0]
			}
			topic, err := agentcmd.ParseGuideTopic(rawTopic)
			if err != nil {
				return &ExitError{Code: ExitCodeUsage, Err: err}
			}
			commands := collectGuideCommands(cmd.Root())
			rendered, err := agentcmd.RenderGuide(format, topic, commands, Version)
			if err != nil {
				return &ExitError{Code: ExitCodeUsage, Err: err}
			}
			fmt.Fprint(cmd.OutOrStdout(), rendered)
			return nil
		},
	}

	cmd.Flags().StringVar(&format, "format", "text", "output format: text, json")
	return cmd
}

func newAgentSchemaCommand() *cobra.Command {
	var format string

	cmd := &cobra.Command{
		Use:   "schema [invowkfile|invowkmod|config]",
		Short: "Print embedded CUE schemas or the schema index",
		Long: `Inspect the embedded CUE schemas directly without generation-prompt wrappers.

With no argument, prints a compact index of available schemas (invowkfile,
invowkmod, config). Pass one schema name to print its raw CUE schema.`,
		Args: cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			rawTarget := ""
			if len(args) > 0 {
				rawTarget = args[0]
			}
			target, err := agentcmd.ParseSchemaTarget(rawTarget)
			if err != nil {
				return &ExitError{Code: ExitCodeUsage, Err: err}
			}
			rendered, err := agentcmd.RenderSchema(format, target)
			if err != nil {
				return &ExitError{Code: ExitCodeUsage, Err: err}
			}
			fmt.Fprint(cmd.OutOrStdout(), rendered)
			return nil
		},
	}

	cmd.Flags().StringVar(&format, "format", "text", "output format: text, json")
	return cmd
}

func newAgentAuditCommand() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "audit",
		Short: "Inspect security-audit LLM prompts and response schemas",
		Long: `Inspect the security-audit LLM system prompt and JSON findings schema used by
'invowk audit --llm'.`,
	}

	cmd.AddCommand(newAgentAuditPromptCommand())
	return cmd
}

func newAgentAuditPromptCommand() *cobra.Command {
	var format string

	cmd := &cobra.Command{
		Use:   "prompt",
		Short: "Print the system prompt used by invowk audit --llm",
		Long: `Print the embedded security-audit system prompt and (with --format json)
the structured findings JSON schema used by 'invowk audit --llm'.`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			rendered, err := agentcmd.RenderAuditPrompt(format, audit.LLMSystemPrompt(), audit.LLMFindingsResponseSchema())
			if err != nil {
				return &ExitError{Code: ExitCodeUsage, Err: err}
			}
			fmt.Fprint(cmd.OutOrStdout(), rendered)
			return nil
		},
	}

	cmd.Flags().StringVar(&format, "format", "text", "output format: text, json")
	return cmd
}

func collectGuideCommands(root *cobra.Command) []agentcmd.GuideCommandSummary {
	if root == nil {
		return nil
	}
	children := root.Commands()
	summaries := make([]agentcmd.GuideCommandSummary, 0, len(children))
	for _, child := range children {
		if child.Hidden || child.Name() == "help" {
			continue
		}
		summary := agentcmd.GuideCommandSummary{
			Name:  child.Name(),
			Use:   child.Use,
			Short: child.Short,
		}
		if subcommands := collectGuideCommands(child); len(subcommands) > 0 {
			summary.Subcommands = subcommands
		}
		summaries = append(summaries, summary)
	}
	return summaries
}
