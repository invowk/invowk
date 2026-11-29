// SPDX-License-Identifier: MPL-2.0

package cmd

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"

	"github.com/invowk/invowk/internal/agentcmd"
	"github.com/invowk/invowk/internal/audit"
)

func runAgentCLI(t *testing.T, args ...string) (stdout, stderr string, code int, execErr error) {
	t.Helper()

	app, err := NewApp(Dependencies{})
	if err != nil {
		t.Fatalf("NewApp() failed: %v", err)
	}
	root := NewRootCommand(app)
	var outBuf, errBuf bytes.Buffer
	root.SetOut(&outBuf)
	root.SetErr(&errBuf)
	root.SetArgs(args)

	execErr = root.Execute()
	code = int(exitCodeForError(execErr))
	return outBuf.String(), errBuf.String(), code, execErr
}

func TestAgentGuide_SyncWithCobraCommandTree(t *testing.T) {
	t.Parallel()

	app, err := NewApp(Dependencies{})
	if err != nil {
		t.Fatalf("NewApp() failed: %v", err)
	}
	root := NewRootCommand(app)
	expectedCommands := map[string]bool{}
	for _, child := range root.Commands() {
		if child.Hidden || child.Name() == "help" {
			continue
		}
		expectedCommands[child.Name()] = true
	}

	stdout, _, code, execErr := runAgentCLI(t, "agent", "guide", "--format", "json")
	if execErr != nil || code != 0 {
		t.Fatalf("invowk agent guide --format json failed (code=%d): %v", code, execErr)
	}

	var doc agentcmd.GuideDocument
	if err := json.Unmarshal([]byte(stdout), &doc); err != nil {
		t.Fatalf("unmarshal guide JSON: %v", err)
	}

	seen := map[string]bool{}
	for _, c := range doc.Commands {
		seen[c.Name] = true
	}
	for want := range expectedCommands {
		if !seen[want] {
			t.Errorf("agent guide dynamic command tree missing top-level visible command %q", want)
		}
	}
	for got := range seen {
		if !expectedCommands[got] {
			t.Errorf("agent guide listed hidden/unknown command %q", got)
		}
	}
}

func TestAgentGuide_SchemaAndAuditPromptCLIAndExitCodes(t *testing.T) {
	t.Parallel()

	t.Run("bare group commands succeed with exit 0", func(t *testing.T) {
		t.Parallel()

		for _, args := range [][]string{
			{"agent"},
			{"agent", "cmd"},
			{"agent", "mod"},
			{"agent", "audit"},
		} {
			_, _, code, err := runAgentCLI(t, args...)
			if err != nil || code != 0 {
				t.Fatalf("invowk %s failed (code=%d): %v", strings.Join(args, " "), code, err)
			}
		}
	})

	t.Run("agent schema and audit prompt match sources", func(t *testing.T) {
		t.Parallel()

		out, _, code, err := runAgentCLI(t, "agent", "schema", "invowkfile")
		if err != nil || code != 0 {
			t.Fatalf("agent schema invowkfile failed (code=%d): %v", code, err)
		}
		if !strings.Contains(out, "#Invowkfile") {
			t.Fatalf("schema output missing #Invowkfile:\n%s", out)
		}

		auditOut, _, code, err := runAgentCLI(t, "agent", "audit", "prompt", "--format", "json")
		if err != nil || code != 0 {
			t.Fatalf("agent audit prompt --format json failed (code=%d): %v", code, err)
		}
		var doc agentcmd.AuditPromptDocument
		if err := json.Unmarshal([]byte(auditOut), &doc); err != nil {
			t.Fatalf("unmarshal audit prompt JSON: %v", err)
		}
		if doc.SystemPrompt != audit.LLMSystemPrompt() {
			t.Fatal("agent audit prompt JSON drifted from audit.LLMSystemPrompt()")
		}
	})

	t.Run("invalid arguments or formats return usage exit code", func(t *testing.T) {
		t.Parallel()

		for _, args := range [][]string{
			{"agent", "guide", "bogus"},
			{"agent", "guide", "--format", "yaml"},
			{"agent", "schema", "bogus"},
			{"agent", "schema", "--format", "yaml"},
			{"agent", "audit", "prompt", "--format", "yaml"},
			{"agent", "unknown-subcmd"},
		} {
			_, _, code, err := runAgentCLI(t, args...)
			if err == nil || code != int(ExitCodeUsage) {
				t.Fatalf("invowk %s code=%d err=%v, want exit code %d", strings.Join(args, " "), code, err, ExitCodeUsage)
			}
		}
	})
}
