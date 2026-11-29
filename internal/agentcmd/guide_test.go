// SPDX-License-Identifier: MPL-2.0

package agentcmd

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/invowk/invowk/internal/config"
	"github.com/invowk/invowk/pkg/invowkfile"
	"github.com/invowk/invowk/pkg/invowkmod"
)

func TestParseGuideTopic_ValidAndInvalid(t *testing.T) {
	t.Parallel()

	for _, raw := range []string{"", " ", "runtimes", "MODULES", "config", "security", "cli"} {
		topic, err := ParseGuideTopic(raw)
		if err != nil {
			t.Fatalf("ParseGuideTopic(%q) error = %v", raw, err)
		}
		if topic != GuideTopic(strings.ToLower(strings.TrimSpace(raw))) {
			t.Fatalf("ParseGuideTopic(%q) = %q", raw, topic)
		}
	}

	_, err := ParseGuideTopic("unknown-topic")
	if !errors.Is(err, ErrInvalidGuideTopic) {
		t.Fatalf("ParseGuideTopic(invalid) error = %v, want ErrInvalidGuideTopic", err)
	}
}

func TestParseSchemaTarget_ValidAndInvalid(t *testing.T) {
	t.Parallel()

	for _, raw := range []string{"", "invowkfile", "INVOWKMOD", "config"} {
		target, err := ParseSchemaTarget(raw)
		if err != nil {
			t.Fatalf("ParseSchemaTarget(%q) error = %v", raw, err)
		}
		if target != SchemaTarget(strings.ToLower(strings.TrimSpace(raw))) {
			t.Fatalf("ParseSchemaTarget(%q) = %q", raw, target)
		}
	}

	_, err := ParseSchemaTarget("unknown-schema")
	if !errors.Is(err, ErrInvalidSchemaTarget) {
		t.Fatalf("ParseSchemaTarget(invalid) error = %v, want ErrInvalidSchemaTarget", err)
	}
}

func TestRenderGuide_OverviewSizeInvariantsAndTopics(t *testing.T) {
	t.Parallel()

	commands := []GuideCommandSummary{
		{Name: "cmd", Use: "cmd", Short: "Execute custom commands"},
		{Name: "validate", Use: "validate", Short: "Validate definitions"},
		{
			Name:  "agent",
			Use:   "agent",
			Short: "Agent orientation",
			Subcommands: []GuideCommandSummary{
				{Name: "guide", Use: "guide [topic]", Short: "Print orientation guide"},
			},
		},
	}

	overview, err := RenderGuide("text", GuideTopicOverview, commands, "0.19.0")
	if err != nil {
		t.Fatalf("RenderGuide(overview, text) error = %v", err)
	}
	if len(overview) > guideMaxOverviewBytes {
		t.Fatalf("overview len = %d bytes, want <= %d", len(overview), guideMaxOverviewBytes)
	}
	for _, forbidden := range []string{"Return only JSON", "invowk.args"} {
		if strings.Contains(overview, forbidden) {
			t.Fatalf("overview unexpectedly contains %q", forbidden)
		}
	}
	for _, want := range []string{
		"invowk agent schema",
		"invowk agent guide",
		"invowk validate",
		"NOT a security sandbox",
		"debian:stable-slim",
		"Exit Codes",
	} {
		if !strings.Contains(overview, want) {
			t.Fatalf("overview missing %q", want)
		}
	}

	overviewJSON, err := RenderGuide("json", GuideTopicOverview, commands, "0.19.0")
	if err != nil {
		t.Fatalf("RenderGuide(overview, json) error = %v", err)
	}
	var doc GuideDocument
	if err := json.Unmarshal([]byte(overviewJSON), &doc); err != nil {
		t.Fatalf("unmarshal overview JSON: %v", err)
	}
	if doc.Topic != "overview" || doc.Version != "0.19.0" || len(doc.Commands) != len(commands) {
		t.Fatalf("unexpected overview GuideDocument: %#v", doc)
	}

	topics := []GuideTopic{GuideTopicRuntimes, GuideTopicModules, GuideTopicConfig, GuideTopicSecurity, GuideTopicCLI}
	var combinedBuilder strings.Builder
	combinedBuilder.WriteString(overview)
	for _, topic := range topics {
		rendered, renderErr := RenderGuide("text", topic, commands, "0.19.0")
		if renderErr != nil {
			t.Fatalf("RenderGuide(%q, text) error = %v", topic, renderErr)
		}
		combinedBuilder.WriteByte('\n')
		combinedBuilder.WriteString(rendered)
		if strings.Contains(rendered, "Return only JSON") {
			t.Fatalf("topic %q unexpectedly contains %q", topic, "Return only JSON")
		}
		switch topic {
		case GuideTopicRuntimes:
			for _, want := range []string{"arg[1..n]", "...", "There is NO `invowk.args`", `"host"`, `"strict"`} {
				if !strings.Contains(rendered, want) {
					t.Errorf("runtimes topic missing %q", want)
				}
			}
			if strings.Contains(rendered, "virtual-only") {
				t.Errorf("runtimes topic contains invalid binary_lookup_mode %q", "virtual-only")
			}
		case GuideTopicConfig:
			for _, want := range []string{`"podman"`, `"docker"`, "virtual.utilities.enabled"} {
				if !strings.Contains(rendered, want) {
					t.Errorf("config topic missing %q", want)
				}
			}
			for _, bad := range []string{"virtual_shell.enable_uroot_utils", `"auto" | "docker"`} {
				if strings.Contains(rendered, bad) {
					t.Errorf("config topic contains invalid config guidance %q", bad)
				}
			}
		case GuideTopicOverview, GuideTopicModules, GuideTopicSecurity, GuideTopicCLI:
			if strings.Contains(rendered, "invowk.args") {
				t.Fatalf("topic %q unexpectedly contains invowk.args", topic)
			}
		default:
			if strings.Contains(rendered, "invowk.args") {
				t.Fatalf("topic %q unexpectedly contains invowk.args", topic)
			}
		}
	}
	combined := combinedBuilder.String()

	// Sync guard against canonical domain types: every valid runtime mode and capability must be documented.
	for _, rt := range []invowkfile.RuntimeMode{
		invowkfile.RuntimeNative,
		invowkfile.RuntimeVirtualSh,
		invowkfile.RuntimeVirtualLua,
		invowkfile.RuntimeContainer,
	} {
		if !strings.Contains(combined, string(rt)) {
			t.Errorf("guide topics missing runtime mode %q", rt)
		}
	}
	for _, capName := range invowkfile.ValidCapabilityNames() {
		if !strings.Contains(combined, string(capName)) {
			t.Errorf("guide topics missing capability %q", capName)
		}
	}

	if _, err := RenderGuide("yaml", GuideTopicOverview, commands, ""); err == nil {
		t.Fatal("RenderGuide(yaml) succeeded, want error")
	}
}

func TestRenderSchema_IndexAndVerbatimTargets(t *testing.T) {
	t.Parallel()

	indexText, err := RenderSchema("text", SchemaTargetAll)
	if err != nil {
		t.Fatalf("RenderSchema(all, text) error = %v", err)
	}
	for _, want := range []string{"invowkfile", "invowkmod", "config"} {
		if !strings.Contains(indexText, want) {
			t.Errorf("schema index text missing %q", want)
		}
	}

	indexJSON, err := RenderSchema("json", SchemaTargetAll)
	if err != nil {
		t.Fatalf("RenderSchema(all, json) error = %v", err)
	}
	var idx SchemaIndex
	if err := json.Unmarshal([]byte(indexJSON), &idx); err != nil {
		t.Fatalf("unmarshal SchemaIndex: %v", err)
	}
	if len(idx.Schemas) != 3 {
		t.Fatalf("len(idx.Schemas) = %d, want 3", len(idx.Schemas))
	}

	targets := []struct {
		target SchemaTarget
		want   string
	}{
		{SchemaTargetInvowkfile, invowkfile.SchemaCUE()},
		{SchemaTargetInvowkmod, invowkmod.SchemaCUE()},
		{SchemaTargetConfig, config.SchemaCUE()},
	}
	for _, tt := range targets {
		rawText, textErr := RenderSchema("text", tt.target)
		if textErr != nil {
			t.Fatalf("RenderSchema(%q, text) error = %v", tt.target, textErr)
		}
		if strings.TrimRight(rawText, "\n") != strings.TrimRight(tt.want, "\n") {
			t.Fatalf("RenderSchema(%q, text) drifted from embedded schema", tt.target)
		}

		rawJSON, jsonErr := RenderSchema("json", tt.target)
		if jsonErr != nil {
			t.Fatalf("RenderSchema(%q, json) error = %v", tt.target, jsonErr)
		}
		var doc SchemaDocument
		if err := json.Unmarshal([]byte(rawJSON), &doc); err != nil {
			t.Fatalf("unmarshal SchemaDocument(%q): %v", tt.target, err)
		}
		if doc.Schema != tt.want || doc.Bytes != len(tt.want) {
			t.Fatalf("SchemaDocument(%q) mismatch: len=%d bytes=%d", tt.target, len(doc.Schema), doc.Bytes)
		}
	}

	if _, err := RenderSchema("yaml", SchemaTargetInvowkfile); err == nil {
		t.Fatal("RenderSchema(yaml) succeeded, want error")
	}
}

func TestRenderAuditPrompt_TextAndJSON(t *testing.T) {
	t.Parallel()

	sys := "System prompt\nline 2"
	schema := map[string]any{"type": "object"}

	textOut, err := RenderAuditPrompt("text", sys, schema)
	if err != nil {
		t.Fatalf("RenderAuditPrompt(text) error = %v", err)
	}
	if textOut != sys+"\n" {
		t.Fatalf("RenderAuditPrompt(text) = %q, want %q", textOut, sys+"\n")
	}

	jsonOut, err := RenderAuditPrompt("json", sys, schema)
	if err != nil {
		t.Fatalf("RenderAuditPrompt(json) error = %v", err)
	}
	var doc AuditPromptDocument
	if err := json.Unmarshal([]byte(jsonOut), &doc); err != nil {
		t.Fatalf("unmarshal AuditPromptDocument: %v", err)
	}
	if doc.Target != "audit" || doc.SystemPrompt != sys || doc.ResponseSchema["type"] != "object" {
		t.Fatalf("unexpected AuditPromptDocument: %#v", doc)
	}

	if _, err := RenderAuditPrompt("yaml", sys, schema); err == nil {
		t.Fatal("RenderAuditPrompt(yaml) succeeded, want error")
	}
}

func TestPromptCatalogAndMultiOpDeduplication(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		name   string
		render func(format, operation string) (string, error)
	}{
		{name: "command", render: RenderCommandPrompt},
		{name: "module", render: RenderModulePrompt},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			catalogJSON, err := tc.render("json", "")
			if err != nil {
				t.Fatalf("render(json, '') error = %v", err)
			}
			var cat PromptCatalog
			if unmarshalErr := json.Unmarshal([]byte(catalogJSON), &cat); unmarshalErr != nil {
				t.Fatalf("unmarshal PromptCatalog: %v", unmarshalErr)
			}
			if cat.Schemas["invowkfile.cue"] == "" || cat.Schemas["invowkmod.cue"] == "" {
				t.Fatalf("PromptCatalog top-level schemas missing: %#v", cat.Schemas)
			}
			if len(cat.Operations) != 3 {
				t.Fatalf("len(cat.Operations) = %d, want 3", len(cat.Operations))
			}
			for _, op := range cat.Operations {
				if len(op.Schemas) != 0 {
					t.Errorf("operation %q unexpectedly duplicated schemas in catalog", op.Operation)
				}
			}

			multiText, err := tc.render("text", "")
			if err != nil {
				t.Fatalf("render(text, '') error = %v", err)
			}
			if got := strings.Count(multiText, "invowkfile.cue schema:"); got != 1 {
				t.Fatalf("multi-op text invowkfile schema count = %d, want 1", got)
			}
			if got := strings.Count(multiText, "invowkmod.cue schema:"); got != 1 {
				t.Fatalf("multi-op text invowkmod schema count = %d, want 1", got)
			}
			if len(catalogJSON) >= 100*1024 || len(multiText) >= 100*1024 {
				t.Fatalf("deduplicated prompts too large: json=%d text=%d", len(catalogJSON), len(multiText))
			}
		})
	}
}
