// SPDX-License-Identifier: MPL-2.0

package auditllm

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/invowk/invowk/internal/llm"
)

const (
	llmClientConfigInvalidErrMsg = "invalid LLM client config"
	llmServerUnavailableErrMsg   = "LLM server unavailable"
	llmModelNotFoundErrMsg       = "LLM model not found"

	// DefaultLLMBaseURL is the default Ollama OpenAI-compatible endpoint.
	DefaultLLMBaseURL = "http://localhost:11434/v1"
	// DefaultLLMModel is a good balance of quality and resource usage.
	DefaultLLMModel               = "qwen2.5-coder:7b"
	ollamaQwenCoderPullSuggestion = "ollama pull " + DefaultLLMModel
	// DefaultLLMTimeout is generous to accommodate slow inference on CPU.
	DefaultLLMTimeout = 2 * time.Minute

	defaultOllamaAPIKey = "ollama"
	maxLLMResponseBytes = 10 << 20
	chatCompletionsPath = "/chat/completions"
	modelsListPath      = "/models"
)

var (
	_ llm.Completer           = (*LLMClient)(nil) // compile-time interface assertion
	_ llm.StructuredCompleter = (*LLMClient)(nil) // compile-time interface assertion
	_ ModelVerifier           = (*LLMClient)(nil) // compile-time interface assertion

	// ErrLLMClientConfigInvalid is the sentinel for invalid client configuration.
	ErrLLMClientConfigInvalid = errors.New(llmClientConfigInvalidErrMsg)
	// ErrLLMServerUnavailable is the sentinel for unreachable LLM servers.
	ErrLLMServerUnavailable = errors.New(llmServerUnavailableErrMsg)
	// ErrLLMModelNotFound is the sentinel for when the configured model is not available.
	ErrLLMModelNotFound = errors.New(llmModelNotFoundErrMsg)

	// codeModelPatterns are substrings that identify code-focused models,
	// ordered by preference. Uses pattern matching rather than exact names
	// so new model versions are automatically detected.
	codeModelPatterns = []string{
		"qwen2.5-coder",
		"deepseek-coder",
		"codellama",
		"codegemma",
		"starcoder",
		"codestral",
	}
)

type (
	// ModelVerifier is an optional capability for completers that support
	// pre-flight model validation via API model listing. HTTP-based
	// completers (LLMClient) implement this; CLI-based completers do not
	// because CLI tools have no model-listing endpoint.
	ModelVerifier interface {
		VerifyModel(ctx context.Context) error
	}

	// LLMClientConfig holds the configuration for creating an LLMClient.
	// BaseURL and Model are required; APIKey is optional (empty means no auth,
	// which is the common case for local servers like Ollama).
	LLMClientConfig struct {
		BaseURL string
		Model   string
		APIKey  string
		Timeout time.Duration
	}

	// LLMClient sends chat completion requests to an OpenAI-compatible API.
	// Safe for concurrent use — each request creates its own context.
	LLMClient struct {
		httpClient *http.Client
		baseURL    string
		apiKey     string
		model      string
		url        string
	}

	// LLMClientConfigInvalidError is returned when LLMClientConfig validation fails.
	LLMClientConfigInvalidError struct {
		Reason string
	}

	// LLMRequestError is returned when the LLM API returns a non-success response.
	LLMRequestError struct {
		StatusCode int
		Body       string
	}

	// LLMServerUnavailableError is returned when the LLM server cannot be reached.
	LLMServerUnavailableError struct {
		URL string
		Err error
	}

	// LLMModelNotFoundError is returned when the configured model is not
	// available on the server. It includes available models and suggestions
	// for code-focused alternatives.
	LLMModelNotFoundError struct {
		Model      string
		Available  []string
		Suggestion string
	}

	chatCompletionRequest struct {
		Model          string                  `json:"model"`
		Messages       []chatCompletionMessage `json:"messages"`
		Temperature    float64                 `json:"temperature"`
		ResponseFormat *responseFormatParam    `json:"response_format,omitempty"`
	}

	chatCompletionMessage struct {
		Role    string `json:"role"`
		Content string `json:"content"`
	}

	responseFormatParam struct {
		Type       string          `json:"type"`
		JSONSchema jsonSchemaParam `json:"json_schema"`
	}

	jsonSchemaParam struct {
		Name        string `json:"name"`
		Description string `json:"description,omitempty"`
		Schema      any    `json:"schema"`
		Strict      bool   `json:"strict"`
	}

	chatCompletionResponse struct {
		Choices []chatCompletionChoice `json:"choices"`
	}

	chatCompletionChoice struct {
		FinishReason string                `json:"finish_reason"`
		Message      chatCompletionMessage `json:"message"`
	}

	modelListResponse struct {
		Data []modelEntry `json:"data"`
	}

	modelEntry struct {
		ID string `json:"id"`
	}

	apiErrorEnvelope struct {
		Error struct {
			Message string `json:"message"`
		} `json:"error"`
	}
)

// Error implements the error interface.
func (e *LLMClientConfigInvalidError) Error() string {
	return fmt.Sprintf("%s: %s", llmClientConfigInvalidErrMsg, e.Reason)
}

// Unwrap returns the sentinel for errors.Is chains.
func (e *LLMClientConfigInvalidError) Unwrap() error { return ErrLLMClientConfigInvalid }

// Error implements the error interface.
func (e *LLMRequestError) Error() string {
	return fmt.Sprintf("%s (status %d): %s", llm.ErrLLMRequestFailed, e.StatusCode, e.Body)
}

// Unwrap returns the sentinel for errors.Is chains.
func (e *LLMRequestError) Unwrap() error { return llm.ErrLLMRequestFailed }

// Error implements the error interface.
func (e *LLMServerUnavailableError) Error() string {
	return fmt.Sprintf("%s at %q: %v", llmServerUnavailableErrMsg, e.URL, e.Err)
}

// Unwrap returns the sentinel for errors.Is chains.
func (e *LLMServerUnavailableError) Unwrap() error { return ErrLLMServerUnavailable }

// Error implements the error interface.
func (e *LLMModelNotFoundError) Error() string {
	msg := fmt.Sprintf("%s: %q is not available on the server", llmModelNotFoundErrMsg, e.Model)
	if e.Suggestion != "" {
		msg += "; try: " + e.Suggestion
	}
	if len(e.Available) > 0 {
		// Show up to 10 available models to avoid flooding the terminal.
		shown := e.Available
		suffix := ""
		if len(shown) > 10 {
			shown = shown[:10]
			suffix = fmt.Sprintf(" (and %d more)", len(e.Available)-10)
		}
		msg += fmt.Sprintf("\navailable models: %s%s", strings.Join(shown, ", "), suffix)
	}
	return msg
}

// Unwrap returns the sentinel for errors.Is chains.
func (e *LLMModelNotFoundError) Unwrap() error { return ErrLLMModelNotFound }

// Validate checks that all required fields are present and valid.
func (c LLMClientConfig) Validate() error {
	if c.BaseURL == "" {
		return &LLMClientConfigInvalidError{Reason: "base URL is required"}
	}
	if c.Model == "" {
		return &LLMClientConfigInvalidError{Reason: "model is required"}
	}
	if c.Timeout < 0 {
		return &LLMClientConfigInvalidError{Reason: "timeout must be non-negative"}
	}
	return nil
}

// withDefaults returns a copy with zero-valued fields set to defaults.
func (c LLMClientConfig) withDefaults() LLMClientConfig {
	if c.BaseURL == "" {
		c.BaseURL = DefaultLLMBaseURL
	}
	if c.Model == "" {
		c.Model = DefaultLLMModel
	}
	if c.Timeout == 0 {
		c.Timeout = DefaultLLMTimeout
	}
	return c
}

// NewLLMClient creates an LLMClient configured for the given endpoint.
// It uses stdlib net/http directly against OpenAI-compatible Chat Completions
// and Models REST endpoints, avoiding ambient environment overrides.
func NewLLMClient(cfg LLMClientConfig) (*LLMClient, error) {
	cfg = cfg.withDefaults()
	if err := cfg.Validate(); err != nil {
		return nil, err
	}

	apiKey := cfg.APIKey
	if apiKey == "" {
		// Suppress unauthenticated local-server quirks and preserve explicit bearer semantics.
		apiKey = defaultOllamaAPIKey
	}

	return &LLMClient{
		httpClient: &http.Client{Timeout: cfg.Timeout},
		baseURL:    strings.TrimRight(cfg.BaseURL, "/"),
		apiKey:     apiKey,
		model:      cfg.Model,
		url:        cfg.BaseURL,
	}, nil
}

// Complete sends a chat completion request with the given system and user prompts.
// Returns the assistant's response content. The context controls the request
// lifecycle; callers should set appropriate deadlines for LLM inference.
func (c *LLMClient) Complete(ctx context.Context, systemPrompt, userPrompt string) (string, error) {
	reqBody := chatCompletionRequest{
		Model: c.model,
		Messages: []chatCompletionMessage{
			{Role: "system", Content: systemPrompt},
			{Role: "user", Content: userPrompt},
		},
		Temperature: 0.0,
	}

	var resp chatCompletionResponse
	if err := c.doJSON(ctx, http.MethodPost, c.baseURL+chatCompletionsPath, reqBody, &resp); err != nil {
		return "", c.classifyError(err)
	}

	return completionContent(&resp)
}

// CompleteJSONSchema requests schema-constrained JSON from providers known to
// support OpenAI Structured Outputs. Other OpenAI-compatible backends fall back
// to prompt-only completion through ErrStructuredOutputUnsupported.
func (c *LLMClient) CompleteJSONSchema(ctx context.Context, systemPrompt, userPrompt string, format llm.JSONSchemaFormat) (string, error) {
	if !c.supportsStructuredOutput() {
		return "", llm.ErrStructuredOutputUnsupported
	}
	if strings.TrimSpace(format.Name) == "" {
		return "", &LLMClientConfigInvalidError{Reason: "structured output schema name is required"}
	}

	reqBody := chatCompletionRequest{
		Model: c.model,
		Messages: []chatCompletionMessage{
			{Role: "system", Content: systemPrompt},
			{Role: "user", Content: userPrompt},
		},
		Temperature: 0.0,
		ResponseFormat: &responseFormatParam{
			Type: "json_schema",
			JSONSchema: jsonSchemaParam{
				Name:        format.Name,
				Description: format.Description,
				Schema:      format.Schema,
				Strict:      format.Strict,
			},
		},
	}

	var resp chatCompletionResponse
	if err := c.doJSON(ctx, http.MethodPost, c.baseURL+chatCompletionsPath, reqBody, &resp); err != nil {
		return "", c.classifyError(err)
	}

	return completionContent(&resp)
}

// VerifyModel checks that the configured model is available on the server by
// querying GET /v1/models. Returns nil if the model exists, or a descriptive
// LLMModelNotFoundError with available models and suggestions if not.
// Server connectivity errors are returned directly for consistent handling.
func (c *LLMClient) VerifyModel(ctx context.Context) error {
	var list modelListResponse
	if err := c.doJSON(ctx, http.MethodGet, c.baseURL+modelsListPath, nil, &list); err != nil {
		return c.classifyError(err)
	}

	available := make([]string, 0, len(list.Data))
	for i := range list.Data {
		id := list.Data[i].ID
		available = append(available, id)
		if id == c.model {
			return nil
		}
	}

	// Also check for prefix matches — Ollama returns model IDs like
	// "qwen2.5-coder:7b" but users might specify "qwen2.5-coder:7b-q4_0".
	for _, name := range available {
		if strings.HasPrefix(name, c.model) || strings.HasPrefix(c.model, name) {
			return nil
		}
	}

	return &LLMModelNotFoundError{
		Model:      c.model,
		Available:  available,
		Suggestion: suggestCodeModel(available),
	}
}

func (c *LLMClient) doJSON(ctx context.Context, method, endpoint string, reqBody, dst any) error {
	var body io.Reader = http.NoBody
	if reqBody != nil {
		payload, err := json.Marshal(reqBody)
		if err != nil {
			return fmt.Errorf("marshal LLM request: %w", err)
		}
		body = bytes.NewReader(payload)
	}

	req, err := http.NewRequestWithContext(ctx, method, endpoint, body)
	if err != nil {
		return fmt.Errorf("build LLM HTTP request: %w", err)
	}

	req.Header.Set("Authorization", "Bearer "+c.apiKey)
	req.Header.Set("Accept", "application/json")
	if reqBody != nil {
		req.Header.Set("Content-Type", "application/json")
	}

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("send LLM HTTP request: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	rawBody, err := io.ReadAll(io.LimitReader(resp.Body, maxLLMResponseBytes))
	if err != nil {
		return fmt.Errorf("read LLM response: %w", err)
	}

	if resp.StatusCode < http.StatusOK || resp.StatusCode >= http.StatusMultipleChoices {
		return &LLMRequestError{
			StatusCode: resp.StatusCode,
			Body:       extractAPIErrorMessage(rawBody),
		}
	}

	if err := json.Unmarshal(rawBody, dst); err != nil {
		return fmt.Errorf("decode LLM response: %w", err)
	}

	return nil
}

func (c *LLMClient) supportsStructuredOutput() bool {
	parsed, err := url.Parse(c.url)
	if err != nil {
		return false
	}
	return strings.EqualFold(parsed.Hostname(), "api.openai.com")
}

// classifyError maps HTTP, context, and network errors to typed audit errors.
func (c *LLMClient) classifyError(err error) error {
	if reqErr, ok := errors.AsType[*LLMRequestError](err); ok && reqErr != nil {
		return reqErr
	}

	// Context cancellation or deadline exceeded — pass through directly
	// so the scanner's partial-results model handles it naturally.
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return err
	}

	// Check for network-level errors (connection refused, DNS failure).
	if netErr, ok := errors.AsType[*net.OpError](err); ok && netErr != nil {
		return &LLMServerUnavailableError{URL: c.url, Err: err}
	}

	return fmt.Errorf("%w: %w", llm.ErrLLMRequestFailed, err)
}

func extractAPIErrorMessage(rawBody []byte) string {
	var env apiErrorEnvelope
	if err := json.Unmarshal(rawBody, &env); err == nil {
		if msg := strings.TrimSpace(env.Error.Message); msg != "" {
			return msg
		}
	}
	return strings.TrimSpace(string(rawBody))
}

func completionContent(resp *chatCompletionResponse) (string, error) {
	if len(resp.Choices) == 0 {
		return "", fmt.Errorf("%w: no choices in response", llm.ErrLLMEmptyResponse)
	}

	choice := resp.Choices[0]

	// Check for content filtering.
	if choice.FinishReason == "content_filter" {
		return "", fmt.Errorf("%w: model refused to analyze content", llm.ErrLLMResponseContentFiltered)
	}

	content := strings.TrimSpace(choice.Message.Content)
	if content == "" {
		return "", fmt.Errorf("%w: empty content in response", llm.ErrLLMEmptyResponse)
	}

	return content, nil
}

// suggestCodeModel returns the best code-focused model from the available list,
// or an install hint if none are found. Uses pattern matching on model names
// to dynamically detect code-focused models regardless of version/quantization.
func suggestCodeModel(available []string) string {
	// For each pattern (in preference order), find the largest matching model.
	for _, pattern := range codeModelPatterns {
		var best string
		for _, avail := range available {
			if strings.Contains(strings.ToLower(avail), pattern) {
				// Prefer models with more characters in the name — a rough
				// heuristic that favors larger variants (32b > 14b > 7b)
				// without parsing version numbers.
				if best == "" || len(avail) > len(best) {
					best = avail
				}
			}
		}
		if best != "" {
			return best
		}
	}

	return ollamaQwenCoderPullSuggestion
}
