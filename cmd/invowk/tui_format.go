// SPDX-License-Identifier: MPL-2.0

package cmd

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/colorprofile"
	"github.com/spf13/cobra"

	"github.com/invowk/invowk/internal/tui"
)

// newTUIFormatCommand creates the `invowk tui format` command.
func newTUIFormatCommand() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "format [text...]",
		Short: "Format text with markdown, code, or emoji",
		Long: `Format and render text with various styling options.

Content can be provided as arguments or piped via stdin.

Format types:
  markdown - Render markdown formatting
  code     - Syntax highlight code
  emoji    - Convert emoji shortcodes (e.g., :smile:)
  template - Apply Go template formatting

Examples:
  # Format markdown
  echo "# Hello World" | invowk tui format --type markdown

  # Syntax highlight code
  cat main.go | invowk tui format --type code --language go

  # Convert emoji
  echo "Hello :wave: World :smile:" | invowk tui format --type emoji

  # Format inline
  invowk tui format --type markdown "**bold** and *italic*"`,
		RunE: runTuiFormat,
	}

	cmd.Flags().String("type", "markdown", "format type (markdown, code, emoji, template)")
	cmd.Flags().String("language", "", "language for code highlighting")
	cmd.Flags().String("theme", "", "theme for code highlighting (glamour theme)")

	return cmd
}

func runTuiFormat(cmd *cobra.Command, args []string) error {
	formatType, _ := cmd.Flags().GetString("type")
	formatLanguage, _ := cmd.Flags().GetString("language")
	formatTheme, _ := cmd.Flags().GetString("theme")

	var content string

	// Get content from args or stdin
	if len(args) > 0 {
		content = strings.Join(args, " ")
	} else {
		var err error
		content, err = readInputAll(cmd.InOrStdin(), "no content provided; provide as arguments or pipe via stdin")
		if err != nil {
			return err
		}
	}

	var formatTypeEnum tui.FormatType
	switch formatType {
	case "markdown":
		formatTypeEnum = tui.FormatMarkdown
	case "code":
		formatTypeEnum = tui.FormatCode
	case "emoji":
		formatTypeEnum = tui.FormatEmoji
	case "template":
		formatTypeEnum = tui.FormatTemplate
	default:
		return fmt.Errorf("unknown format type: %s (use markdown, code, emoji, or template)", formatType)
	}

	neverColor := colorModeFromCmd(cmd) == colorModeNever
	if neverColor && (formatTheme == "" || formatTheme == glamourThemeAuto.String()) {
		formatTheme = glamourThemeNotty.String()
	}

	result, err := tui.Format(tui.FormatOptions{
		Content:      content,
		Type:         formatTypeEnum,
		Language:     formatLanguage,
		GlamourTheme: formatTheme,
	})
	if err != nil {
		return err
	}

	// Opt-in styling: preserve raw stdout in pipelines unless --ivk-color=never.
	out := cmd.OutOrStdout()
	if neverColor {
		out = &colorprofile.Writer{Forward: out, Profile: colorprofile.NoTTY}
	}
	_, _ = fmt.Fprint(out, result) // Terminal output; error non-critical
	if result != "" && result[len(result)-1] != '\n' {
		_, _ = fmt.Fprintln(out)
	}
	return nil
}
