// SPDX-License-Identifier: MPL-2.0

package audit

import (
	"context"
	"errors"
	"fmt"
	"sync"

	"github.com/invowk/invowk/internal/llm"
)

const (
	// LLMCheckerName is the checker identifier used for LLM-powered analysis.
	LLMCheckerName = "llm"

	llmCheckerName        = LLMCheckerName
	defaultLLMConcurrency = 2

	// maxBatchChars is the target character budget per batch, leaving room
	// for the system prompt and response. Conservative at 6000 chars (~2000
	// tokens) to fit within 4096-token context windows with margin.
	maxBatchChars = 6000

	// maxScriptsPerBatch caps the number of scripts per request regardless
	// of character count, to keep the LLM focused.
	maxScriptsPerBatch = 5

	// maxScriptChars is the truncation limit for a single script. Scripts
	// exceeding this are truncated with a marker.
	maxScriptChars = 4000
)

// LLMChecker performs security analysis using a local or remote LLM via the
// OpenAI-compatible chat completions API. It batches scripts to balance
// context window utilization against parallelism, and uses a semaphore to
// limit concurrent requests.
//
// This checker is opt-in: it is NOT included in DefaultCheckers() and must
// be explicitly added via WithChecker(NewLLMChecker(...)).
type (
	LLMChecker struct {
		completer   llm.Completer
		concurrency int
	}
)

// NewLLMChecker creates an LLMChecker with the given completer and concurrency.
// The concurrency parameter controls the maximum number of parallel LLM requests.
func NewLLMChecker(completer llm.Completer, concurrency int) *LLMChecker {
	if concurrency <= 0 {
		concurrency = defaultLLMConcurrency
	}
	return &LLMChecker{
		completer:   completer,
		concurrency: concurrency,
	}
}

// Name returns the checker identifier.
func (c *LLMChecker) Name() string { return llmCheckerName }

// Category returns the primary category. LLM findings span multiple categories
// but we report the checker's primary as execution (the broadest security concern).
func (c *LLMChecker) Category() Category { return CategoryExecution }

// Check analyzes all scripts in the scan context using the LLM.
// Scripts are batched by character count and script count limits, then
// dispatched concurrently up to the configured concurrency level.
func (c *LLMChecker) Check(ctx context.Context, sc *ScanContext) ([]Finding, error) {
	prepared, truncatedRefs := prepareScriptsWithTruncated(sc.AllScripts(), maxScriptChars)
	if len(prepared) == 0 {
		return nil, nil
	}

	batches := batchScripts(prepared)

	type batchResult struct {
		findings []Finding
		err      error
	}

	results := make([]batchResult, len(batches))
	sem := make(chan struct{}, c.concurrency)
	var wg sync.WaitGroup

	for i, batch := range batches {
		wg.Add(1)
		go func(idx int, batchRefs []ScriptRef) {
			defer wg.Done()

			// Check context before acquiring semaphore.
			select {
			case <-ctx.Done():
				results[idx] = batchResult{err: fmt.Errorf("LLM analysis cancelled: %w", ctx.Err())}
				return
			default:
			}

			// Acquire semaphore slot.
			select {
			case sem <- struct{}{}:
				defer func() { <-sem }()
			case <-ctx.Done():
				results[idx] = batchResult{err: fmt.Errorf("LLM analysis cancelled: %w", ctx.Err())}
				return
			}

			findings, err := c.analyzeBatch(ctx, batchRefs)
			results[idx] = batchResult{findings: findings, err: err}
		}(i, batch)
	}

	wg.Wait()

	allFindings := make([]Finding, 0, len(truncatedRefs))
	for i := range truncatedRefs {
		ref := &truncatedRefs[i]
		allFindings = append(allFindings, Finding{
			Code:           codeLLMTruncatedScript,
			Severity:       SeverityInfo,
			Category:       CategoryIntegrity,
			SurfaceID:      ref.SurfaceID,
			SurfaceKey:     ref.SurfaceKey,
			SurfaceKind:    ref.SurfaceKind,
			CheckerName:    llmCheckerName,
			FilePath:       refFindingPath(*ref),
			Title:          "Script truncated before LLM security analysis",
			Description:    fmt.Sprintf("Command %q script exceeded %d bytes and was truncated before LLM analysis; code beyond the truncation boundary was not inspected by the LLM checker.", ref.CommandName, maxScriptChars),
			Recommendation: "Inspect the remainder of the script manually or split oversized scripts into smaller audited units",
		})
	}
	var (
		errs              []error
		anyBatchSucceeded bool
	)

	for _, r := range results {
		if r.err != nil {
			errs = append(errs, r.err)
		} else {
			anyBatchSucceeded = true
		}
		allFindings = append(allFindings, r.findings...)
	}

	if len(errs) > 0 {
		joined := errors.Join(errs...)
		if !anyBatchSucceeded {
			return nil, fmt.Errorf("all LLM analysis batches failed: %w", joined)
		}
		return allFindings, fmt.Errorf("some LLM analysis batches failed: %w", joined)
	}

	return allFindings, nil
}

// analyzeBatch sends a single batch of scripts to the LLM and parses findings.
func (c *LLMChecker) analyzeBatch(ctx context.Context, batch []ScriptRef) ([]Finding, error) {
	userPrompt := buildUserPrompt(batch)

	raw, err := c.completeBatch(ctx, userPrompt)
	if err != nil {
		return nil, fmt.Errorf("LLM completion failed: %w", err)
	}

	parsed, err := parseFindings(raw)
	if err != nil {
		return nil, err
	}

	return convertBatchFindings(parsed, batch)
}

func (c *LLMChecker) completeBatch(ctx context.Context, userPrompt string) (string, error) {
	if structured, ok := c.completer.(llm.StructuredCompleter); ok {
		raw, err := structured.CompleteJSONSchema(ctx, systemPrompt, userPrompt, llm.JSONSchemaFormat{
			Name:        "invowk_audit_findings",
			Description: "Structured security findings for analyzed Invowk scripts.",
			Schema:      LLMFindingsResponseSchema(),
			Strict:      true,
		})
		if err == nil {
			return raw, nil
		}
		if !errors.Is(err, llm.ErrStructuredOutputUnsupported) {
			return "", err
		}
	}
	return c.completer.Complete(ctx, systemPrompt, userPrompt)
}

// batchScripts groups prepared scripts into batches respecting character and
// count limits. Each batch targets maxBatchChars total script content and at
// most maxScriptsPerBatch scripts.
func batchScripts(prepared []ScriptRef) [][]ScriptRef {
	if len(prepared) == 0 {
		return nil
	}

	maxBatches := (len(prepared) + maxScriptsPerBatch - 1) / maxScriptsPerBatch
	batches := make([][]ScriptRef, 0, maxBatches)
	current := make([]ScriptRef, 0, maxScriptsPerBatch)
	currentChars := 0

	for i := range prepared {
		contentLen := len(prepared[i].Content())

		// Start a new batch if adding this script would exceed limits.
		if len(current) > 0 && (currentChars+contentLen > maxBatchChars || len(current) >= maxScriptsPerBatch) {
			batches = append(batches, current)
			current = make([]ScriptRef, 0, maxScriptsPerBatch)
			currentChars = 0
		}

		current = append(current, prepared[i])
		currentChars += contentLen
	}

	// Append final batch.
	if len(current) > 0 {
		batches = append(batches, current)
	}

	return batches
}
