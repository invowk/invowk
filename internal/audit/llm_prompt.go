// SPDX-License-Identifier: MPL-2.0

package audit

import (
	_ "embed" // required for go:embed prompts/llm_system.md
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/invowk/invowk/internal/llm"
)

const (
	untrustedScriptEndTag = "</untrusted_script>"
	llmSchemaTypeString   = "string"
)

var (
	//go:embed prompts/llm_system.md
	systemPrompt string

	// jsonFencePattern matches JSON inside markdown code fences.
	jsonFencePattern = regexp.MustCompile("(?s)```(?:json)?\\s*\\n(.+?)\\n\\s*```")

	// untrustedScriptEndPattern matches closing </untrusted_script> tags case-insensitively.
	untrustedScriptEndPattern = regexp.MustCompile("(?i)</untrusted_script>")
)

type (
	// llmFindingResponse is the expected JSON structure from the LLM.
	llmFindingResponse struct {
		Findings []llmFinding `json:"findings"`
	}

	// llmFinding is a single finding as reported by the LLM.
	llmFinding struct {
		ScriptID       string `json:"script_id,omitempty"`
		Severity       string `json:"severity"`
		Category       string `json:"category"`
		CommandName    string `json:"command_name"`
		Title          string `json:"title"`
		Description    string `json:"description"`
		Recommendation string `json:"recommendation"`
		Line           int    `json:"line,omitempty"`
	}
)

// LLMSystemPrompt returns the embedded system prompt used by invowk audit --llm.
func LLMSystemPrompt() string {
	return systemPrompt
}

// LLMFindingsResponseSchema returns the JSON schema for audit LLM findings.
func LLMFindingsResponseSchema() map[string]any {
	return map[string]any{
		"type": "object",
		"properties": map[string]any{
			"findings": map[string]any{
				"type": "array",
				"items": map[string]any{
					"type": "object",
					"properties": map[string]any{
						"script_id":      map[string]any{"type": llmSchemaTypeString},
						"severity":       map[string]any{"type": llmSchemaTypeString, "enum": []string{"info", "low", "medium", "high", "critical"}},
						"category":       map[string]any{"type": llmSchemaTypeString, "enum": []string{"integrity", "path-traversal", "exfiltration", "execution", "trust", "obfuscation"}},
						"command_name":   map[string]any{"type": llmSchemaTypeString},
						"title":          map[string]any{"type": llmSchemaTypeString},
						"description":    map[string]any{"type": llmSchemaTypeString},
						"recommendation": map[string]any{"type": llmSchemaTypeString},
						"line":           map[string]any{"type": "integer"},
					},
					"required":             []string{"script_id", "severity", "category", "command_name", "title", "description", "recommendation", "line"},
					"additionalProperties": false,
				},
			},
		},
		"required":             []string{"findings"},
		"additionalProperties": false,
	}
}

// buildUserPrompt constructs the user message containing scripts to analyze.
// Each script is formatted with metadata (command name, file path, runtimes,
// surface kind, and security-relevant options) inside explicit untrusted-data
// tags so adversarial comments cannot hijack instructions.
func buildUserPrompt(scripts []ScriptRef) string {
	var b strings.Builder
	b.WriteString("Analyze the following untrusted scripts for security vulnerabilities:\n\n")

	for i := range scripts {
		ref := &scripts[i]
		promptID := scriptPromptID(ref)
		fmt.Fprintf(&b, "Script ID: %s\n", promptID)
		fmt.Fprintf(&b, "=== Script: %s ===\n", sanitizePromptMetadata(string(ref.CommandName)))
		fmt.Fprintf(&b, "File: %s\n", sanitizePromptMetadata(string(ref.FilePath)))
		if ref.IsFile && ref.ScriptPath != "" {
			fmt.Fprintf(&b, "Script File: %s\n", sanitizePromptMetadata(string(ref.ScriptPath)))
		}
		if ref.SurfaceKind != "" {
			fmt.Fprintf(&b, "Surface: %s\n", sanitizePromptMetadata(string(ref.SurfaceKind)))
		}
		if interp := strings.TrimSpace(string(ref.Script.Interpreter)); interp != "" {
			fmt.Fprintf(&b, "Interpreter: %s\n", sanitizePromptMetadata(interp))
		}

		if len(ref.Runtimes) > 0 {
			runtimeNames := make([]string, 0, len(ref.Runtimes))
			for ri := range ref.Runtimes {
				runtimeNames = append(runtimeNames, string(ref.Runtimes[ri].Name))
			}
			fmt.Fprintf(&b, "Runtime: %s\n", strings.Join(runtimeNames, ", "))
		}
		if secCtx := scriptSecurityContextSummary(ref); secCtx != "" {
			fmt.Fprintf(&b, "Security Context: %s\n", secCtx)
		}

		fmt.Fprintf(&b, "<untrusted_script id=%q>\n", promptID)
		script := escapeUntrustedScriptBody(ref.Content())
		b.WriteString(script)
		if !strings.HasSuffix(script, "\n") {
			b.WriteByte('\n')
		}
		b.WriteString(untrustedScriptEndTag + "\n\n")
	}

	return b.String()
}

func scriptSecurityContextSummary(ref *ScriptRef) string {
	var parts []string
	for ri := range ref.Runtimes {
		rt := &ref.Runtimes[ri]
		if len(rt.AllowedBinaries) > 0 {
			bins := make([]string, 0, len(rt.AllowedBinaries))
			for _, ab := range rt.AllowedBinaries {
				bins = append(bins, strconv.Quote(string(ab)))
			}
			parts = append(parts, fmt.Sprintf("%s.allowed_binaries=[%s]", rt.Name, strings.Join(bins, ", ")))
		}
		if rt.EnvInheritMode != "" {
			parts = append(parts, fmt.Sprintf("%s.env_inherit_mode=%s", rt.Name, sanitizePromptMetadata(string(rt.EnvInheritMode))))
		}
		if rt.EnableHostSSH {
			parts = append(parts, fmt.Sprintf("%s.enable_host_ssh=true", rt.Name))
		}
		if len(rt.Volumes) > 0 {
			vols := make([]string, 0, len(rt.Volumes))
			for _, v := range rt.Volumes {
				vols = append(vols, strconv.Quote(string(v)))
			}
			parts = append(parts, fmt.Sprintf("%s.volumes=[%s]", rt.Name, strings.Join(vols, ", ")))
		}
		if rt.WorkspaceMount != nil {
			parts = append(parts, fmt.Sprintf("%s.workspace_mount=(enabled=%t,root=%s,readonly=%t,selinux=%s)",
				rt.Name, rt.WorkspaceMount.IsEnabled(), rt.WorkspaceMount.EffectiveRoot(),
				rt.WorkspaceMount.Readonly, rt.WorkspaceMount.EffectiveSELinuxLabel()))
		}
	}
	for pi := range ref.Platforms {
		p := &ref.Platforms[pi]
		if p.Virtual != nil && p.Virtual.Filesystem != nil && p.Virtual.Filesystem.Access != "" {
			parts = append(parts, fmt.Sprintf("platform.%s.virtual.filesystem.access=%s", p.Name, p.Virtual.Filesystem.Access))
		}
	}
	return strings.Join(parts, "; ")
}

func sanitizePromptMetadata(value string) string {
	var b strings.Builder
	b.Grow(len(value))
	for _, r := range value {
		switch {
		case r == '\n':
			b.WriteString(`\n`)
		case r == '\r':
			b.WriteString(`\r`)
		case r == '\t':
			b.WriteString(`\t`)
		case unicode.IsControl(r):
			b.WriteByte(' ')
		default:
			b.WriteRune(r)
		}
	}
	return b.String()
}

func escapeUntrustedScriptBody(content string) string {
	// Break literal closing tags (case-insensitively) so script bodies cannot
	// terminate the untrusted_script delimiter early.
	return untrustedScriptEndPattern.ReplaceAllString(content, "<\\/untrusted_script>")
}

// parseFindings extracts structured findings from the LLM response text.
// It attempts direct JSON parsing first, then falls back to extracting
// JSON from markdown code fences (a common LLM output quirk).
func parseFindings(raw string) ([]llmFinding, error) {
	// Try direct JSON parse.
	var resp llmFindingResponse
	if err := json.Unmarshal([]byte(raw), &resp); err == nil {
		return resp.Findings, nil
	}

	// Fall back to extracting JSON from markdown code fences.
	matches := jsonFencePattern.FindStringSubmatch(raw)
	if len(matches) >= 2 {
		if err := json.Unmarshal([]byte(matches[1]), &resp); err == nil {
			return resp.Findings, nil
		}
	}

	// Try to find any JSON object in the response as a last resort.
	start := strings.Index(raw, "{")
	end := strings.LastIndex(raw, "}")
	if start >= 0 && end > start {
		if err := json.Unmarshal([]byte(raw[start:end+1]), &resp); err == nil {
			return resp.Findings, nil
		}
	}

	return nil, &llm.MalformedResponseError{
		RawResponse: raw,
		Err:         errors.New("could not extract JSON findings from response"),
	}
}

// convertBatchFindings maps LLM findings to audit Findings for a batch.
// A non-empty findings array is an LLM response contract: unusable finding
// entries are reported as malformed responses so explicit LLM analysis cannot
// be silently interpreted as clean.
func convertBatchFindings(parsed []llmFinding, batch []ScriptRef) ([]Finding, error) {
	// Build lookups for efficient exact matching.
	byID := make(map[string]*ScriptRef, len(batch))
	byName := make(map[string]*ScriptRef, len(batch))
	nameCounts := make(map[string]int, len(batch))
	for i := range batch {
		ref := &batch[i]
		byID[scriptPromptID(ref)] = ref
		name := string(ref.CommandName)
		byName[name] = ref
		nameCounts[name]++
	}

	var findings []Finding
	var errs []error

	for i := range parsed {
		lf := &parsed[i]

		ref, ok := matchLLMFindingToScript(lf, byID, byName, nameCounts, batch)
		if !ok {
			errs = append(errs, malformedLLMFindingError(i, fmt.Sprintf("finding could not be matched to a script (script_id=%q, command_name=%q)", lf.ScriptID, lf.CommandName)))
			continue
		}

		f, err := buildFinding(lf, ref)
		if err != nil {
			errs = append(errs, malformedLLMFindingError(i, err.Error()))
			continue
		}
		findings = append(findings, f)
	}

	if len(errs) > 0 {
		return findings, errors.Join(errs...)
	}
	return findings, nil
}

func matchLLMFindingToScript(
	lf *llmFinding,
	byID, byName map[string]*ScriptRef,
	nameCounts map[string]int,
	batch []ScriptRef,
) (*ScriptRef, bool) {
	if lf.ScriptID != "" {
		ref, ok := byID[lf.ScriptID]
		return ref, ok
	}
	if lf.CommandName != "" && nameCounts[lf.CommandName] == 1 {
		ref, ok := byName[lf.CommandName]
		return ref, ok
	}
	if len(batch) == 1 {
		return &batch[0], true
	}
	return nil, false
}

func scriptPromptID(ref *ScriptRef) string {
	return fmt.Sprintf(
		"surface=%s;file=%s;command=%s;impl=%d",
		url.QueryEscape(ref.SurfaceID),
		url.QueryEscape(string(ref.FilePath)),
		url.QueryEscape(string(ref.CommandName)),
		ref.ImplIndex,
	)
}

//goplint:ignore -- LLM response conversion builds provider-facing diagnostics from JSON finding ordinal and reason.
func malformedLLMFindingError(index int, reason string) error {
	return &llm.MalformedResponseError{
		Err: fmt.Errorf("invalid LLM finding %d: %s", index, reason),
	}
}

// buildFinding validates severity/category and constructs a Finding from an
// LLM-reported finding and its attributed ScriptRef.
func buildFinding(lf *llmFinding, ref *ScriptRef) (Finding, error) {
	sev, err := ParseSeverity(lf.Severity)
	if err != nil {
		return Finding{}, fmt.Errorf("invalid severity %q: %w", lf.Severity, err)
	}

	category := Category(lf.Category)
	if err := category.Validate(); err != nil {
		return Finding{}, fmt.Errorf("invalid category %q: %w", lf.Category, err)
	}

	return Finding{
		Severity:       sev,
		Category:       category,
		SurfaceID:      ref.SurfaceID,
		SurfaceKey:     ref.SurfaceKey,
		SurfaceKind:    ref.SurfaceKind,
		CheckerName:    llmCheckerName,
		FilePath:       refFindingPath(*ref),
		Line:           lf.Line,
		Title:          lf.Title,
		Description:    lf.Description,
		Recommendation: lf.Recommendation,
	}, nil
}

// truncateScript limits a script's content to at most maxChars bytes without
// splitting multi-byte UTF-8 runes. Returns the original string if within limits.
func truncateScript(content string, maxChars int) (string, bool) {
	if maxChars <= 0 {
		if content == "" {
			return "", false
		}
		return "\n[TRUNCATED at 0 chars]", true
	}
	if len(content) <= maxChars {
		return content, false
	}
	cut := 0
	for i, r := range content {
		next := i + utf8.RuneLen(r)
		if next > maxChars {
			break
		}
		cut = next
	}
	return content[:cut] + fmt.Sprintf("\n[TRUNCATED at %d chars]", maxChars), true
}

// prepareScripts filters scripts suitable for LLM analysis and applies truncation.
func prepareScripts(scripts []ScriptRef, maxScriptChars int) []ScriptRef {
	prepared, _ := prepareScriptsWithTruncated(scripts, maxScriptChars)
	return prepared
}

func prepareScriptsWithTruncated(scripts []ScriptRef, maxScriptChars int) (prepared, truncated []ScriptRef) {
	prepared = make([]ScriptRef, 0, len(scripts))

	for i := range scripts {
		content := scripts[i].Content()
		if strings.TrimSpace(content) == "" {
			continue
		}

		body, wasTruncated := truncateScript(content, maxScriptChars)
		ref := scripts[i]
		ref.resolvedContent = body
		prepared = append(prepared, ref)
		if wasTruncated {
			truncated = append(truncated, scripts[i])
		}
	}

	return prepared, truncated
}
