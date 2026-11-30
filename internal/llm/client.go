// Package llm implements the OpenAI-compatible chat client and the news
// analysis schema used by the AI explanation layer. It never decides trades.
package llm

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

// Config is the OpenAI-compatible endpoint configuration.
type Config struct {
	BaseURL     string
	APIKey      string
	Model       string
	Temperature float64
	MaxTokens   int
}

// Client is a minimal OpenAI-compatible chat client.
type Client struct {
	cfg  Config
	http *http.Client
}

// New returns a client. A nil HTTP client uses a 60-second default.
func New(cfg Config, hc *http.Client) *Client {
	if hc == nil {
		hc = &http.Client{Timeout: 60 * time.Second}
	}
	return &Client{cfg: cfg, http: hc}
}

// ChatResult is one completion plus token usage.
type ChatResult struct {
	Content   string
	Model     string
	TokensIn  int
	TokensOut int
}

type chatMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type responseFormat struct {
	Type       string         `json:"type"`
	JSONSchema map[string]any `json:"json_schema,omitempty"`
}

type chatRequest struct {
	Model          string          `json:"model"`
	Messages       []chatMessage   `json:"messages"`
	Temperature    float64         `json:"temperature"`
	TopP           float64         `json:"top_p,omitempty"`
	MaxTokens      int             `json:"max_tokens,omitempty"`
	ResponseFormat *responseFormat `json:"response_format,omitempty"`
}

type chatResponse struct {
	Model   string `json:"model"`
	Choices []struct {
		Message struct {
			Content string `json:"content"`
		} `json:"message"`
		FinishReason string `json:"finish_reason"`
	} `json:"choices"`
	Usage struct {
		PromptTokens     int `json:"prompt_tokens"`
		CompletionTokens int `json:"completion_tokens"`
		TotalTokens      int `json:"total_tokens"`
	} `json:"usage"`
	Error *struct {
		Message string `json:"message"`
		Type    string `json:"type"`
	} `json:"error"`
}

// Chat sends a plain chat completion without a JSON schema.
func (c *Client) Chat(ctx context.Context, system, user string) (ChatResult, error) {
	return c.doChat(ctx, system, user, nil)
}

// ChatJSON asks the provider for strict JSON using a JSON schema. Providers
// that reject response_format are retried once without it; local validation
// still enforces the schema on the returned text.
func (c *Client) ChatJSON(ctx context.Context, system, user, schemaName string, schema map[string]any) (ChatResult, error) {
	format := &responseFormat{
		Type: "json_schema",
		JSONSchema: map[string]any{
			"name":   schemaName,
			"strict": true,
			"schema": schema,
		},
	}
	res, err := c.doChat(ctx, system, user, format)
	if err == nil {
		return res, nil
	}
	if !isFormatRejection(err) {
		return ChatResult{}, err
	}
	return c.doChat(ctx, system, user, nil)
}

type httpStatusError struct {
	Status int
	Body   string
}

func (e *httpStatusError) Error() string {
	return fmt.Sprintf("llm: http %d: %s", e.Status, e.Body)
}

func isFormatRejection(err error) bool {
	he, ok := err.(*httpStatusError)
	if !ok || (he.Status != http.StatusBadRequest && he.Status != http.StatusUnprocessableEntity) {
		return false
	}
	body := strings.ToLower(he.Body)
	return strings.Contains(body, "response_format") || strings.Contains(body, "json_schema") || strings.Contains(body, "json mode")
}

func (c *Client) doChat(ctx context.Context, system, user string, format *responseFormat) (ChatResult, error) {
	if strings.TrimSpace(c.cfg.APIKey) == "" {
		return ChatResult{}, fmt.Errorf("llm: api key not configured")
	}
	if strings.TrimSpace(c.cfg.BaseURL) == "" {
		return ChatResult{}, fmt.Errorf("llm: base url not configured")
	}
	if strings.TrimSpace(c.cfg.Model) == "" {
		return ChatResult{}, fmt.Errorf("llm: model not configured")
	}
	temperature := c.cfg.Temperature
	if temperature <= 0 {
		temperature = 0.1
	}
	maxTokens := c.cfg.MaxTokens
	if maxTokens <= 0 {
		maxTokens = 1200
	}
	reqBody := chatRequest{
		Model:          c.cfg.Model,
		Messages:       []chatMessage{{Role: "system", Content: system}, {Role: "user", Content: user}},
		Temperature:    temperature,
		TopP:           0.9,
		MaxTokens:      maxTokens,
		ResponseFormat: format,
	}
	body, err := json.Marshal(reqBody)
	if err != nil {
		return ChatResult{}, err
	}
	endpoint := chatEndpoint(c.cfg.BaseURL)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(body))
	if err != nil {
		return ChatResult{}, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+c.cfg.APIKey)
	req.Header.Set("User-Agent", "jijin/0.1")
	resp, err := c.http.Do(req)
	if err != nil {
		return ChatResult{}, fmt.Errorf("llm: request: %w", err)
	}
	defer resp.Body.Close()
	respBody, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return ChatResult{}, err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return ChatResult{}, &httpStatusError{Status: resp.StatusCode, Body: truncate(string(respBody), 400)}
	}
	var doc chatResponse
	if err := json.Unmarshal(respBody, &doc); err != nil {
		return ChatResult{}, fmt.Errorf("llm: decode response: %w", err)
	}
	if doc.Error != nil {
		return ChatResult{}, fmt.Errorf("llm: %s", doc.Error.Message)
	}
	if len(doc.Choices) == 0 {
		return ChatResult{}, fmt.Errorf("llm: empty choices")
	}
	return ChatResult{
		Content:   doc.Choices[0].Message.Content,
		Model:     firstNonEmpty(doc.Model, c.cfg.Model),
		TokensIn:  doc.Usage.PromptTokens,
		TokensOut: doc.Usage.CompletionTokens,
	}, nil
}

func chatEndpoint(base string) string {
	base = strings.TrimRight(strings.TrimSpace(base), "/")
	if strings.HasSuffix(base, "/chat/completions") {
		return base
	}
	return base + "/chat/completions"
}

func truncate(s string, n int) string {
	r := []rune(strings.TrimSpace(s))
	if len(r) <= n {
		return string(r)
	}
	return string(r[:n]) + "…"
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if strings.TrimSpace(v) != "" {
			return v
		}
	}
	return ""
}

// EstimateCostCNY returns a rough cost estimate from token usage. It is used
// only for the monthly usage display, never for billing.
func EstimateCostCNY(model string, tokensIn, tokensOut int) float64 {
	inRate, outRate := 2.0, 8.0 // CNY per million tokens
	m := strings.ToLower(model)
	switch {
	case strings.Contains(m, "qwen"):
		inRate, outRate = 0.8, 2.0
	case strings.Contains(m, "gpt-4"), strings.Contains(m, "gpt-5"):
		inRate, outRate = 18.0, 72.0
	case strings.Contains(m, "deepseek"):
		inRate, outRate = 2.0, 8.0
	}
	return float64(tokensIn)/1e6*inRate + float64(tokensOut)/1e6*outRate
}
