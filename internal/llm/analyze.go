package llm

import (
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
	"unicode"
)

// NewsInput is the only news data sent to the model: title and body, never
// holdings, amounts, or account data.
type NewsInput struct {
	ID      int64
	Source  string
	Title   string
	Content string
}

// FundInput is the minimal fund reference sent to the model.
type FundInput struct {
	Code string
	Name string
}

// AffectedFund is one fund mentioned by the analysis.
type AffectedFund struct {
	FundCode  string  `json:"fund_code"`
	FundName  string  `json:"fund_name"`
	Impact    string  `json:"impact"`
	LinkPath  string  `json:"link_path"`
	Relevance float64 `json:"relevance"`
}

// AffectedSector is one sector mentioned by the analysis.
type AffectedSector struct {
	Name   string `json:"name"`
	Type   string `json:"type"`
	Impact string `json:"impact"`
}

// EvidenceQuote is a verbatim quote supporting the analysis.
type EvidenceQuote struct {
	Quote    string `json:"quote"`
	Position string `json:"position"`
}

// Analysis is the strict structured output required by docs/02-ai-pipeline.md.
type Analysis struct {
	NewsID          int64            `json:"news_id"`
	Sentiment       string           `json:"sentiment"`
	Strength        int              `json:"strength"`
	Horizon         string           `json:"horizon"`
	AffectedFunds   []AffectedFund   `json:"affected_funds"`
	AffectedSectors []AffectedSector `json:"affected_sectors"`
	Reasoning       string           `json:"reasoning"`
	EvidenceQuotes  []EvidenceQuote  `json:"evidence_quotes"`
	Confidence      float64          `json:"confidence"`
	ActionHint      string           `json:"action_hint"`
	CounterEvidence string           `json:"counter_evidence,omitempty"`
}

// Result carries the parsed analysis and usage for storage.
type Result struct {
	Analysis  Analysis
	Model     string
	RawJSON   string
	TokensIn  int
	TokensOut int
}

// NewsAnalysisSchema returns the Draft 2020-12 schema sent to providers that
// support structured outputs. Local validation is the source of truth.
func NewsAnalysisSchema() map[string]any {
	fund := map[string]any{
		"type":                 "object",
		"additionalProperties": false,
		"required":             []string{"fund_code", "fund_name", "impact", "link_path", "relevance"},
		"properties": map[string]any{
			"fund_code": map[string]any{"type": "string", "pattern": "^[0-9]{6}$"},
			"fund_name": map[string]any{"type": "string"},
			"impact":    map[string]any{"type": "string", "enum": []string{"利好", "利空", "中性"}},
			"link_path": map[string]any{"type": "string"},
			"relevance": map[string]any{"type": "number", "minimum": 0, "maximum": 1},
		},
	}
	sector := map[string]any{
		"type":                 "object",
		"additionalProperties": false,
		"required":             []string{"name", "type", "impact"},
		"properties": map[string]any{
			"name":   map[string]any{"type": "string"},
			"type":   map[string]any{"type": "string", "enum": []string{"行业", "概念", "主题"}},
			"impact": map[string]any{"type": "string", "enum": []string{"利好", "利空", "中性"}},
		},
	}
	evidence := map[string]any{
		"type":                 "object",
		"additionalProperties": false,
		"required":             []string{"quote", "position"},
		"properties": map[string]any{
			"quote":    map[string]any{"type": "string", "minLength": 4, "maxLength": 120},
			"position": map[string]any{"type": "string", "enum": []string{"标题", "导语", "正文"}},
		},
	}
	return map[string]any{
		"type":                 "object",
		"additionalProperties": false,
		"required": []string{
			"news_id", "sentiment", "strength", "horizon", "affected_funds",
			"affected_sectors", "reasoning", "evidence_quotes", "confidence", "action_hint",
		},
		"properties": map[string]any{
			"news_id":          map[string]any{"type": "integer"},
			"sentiment":        map[string]any{"type": "string", "enum": []string{"利好", "利空", "中性"}},
			"strength":         map[string]any{"type": "integer", "minimum": 1, "maximum": 5},
			"horizon":          map[string]any{"type": "string", "enum": []string{"短期", "中期", "长期"}},
			"affected_funds":   map[string]any{"type": "array", "items": fund},
			"affected_sectors": map[string]any{"type": "array", "items": sector},
			"reasoning":        map[string]any{"type": "string", "minLength": 30, "maxLength": 500},
			"evidence_quotes":  map[string]any{"type": "array", "items": evidence},
			"confidence":       map[string]any{"type": "number", "minimum": 0, "maximum": 1},
			"action_hint":      map[string]any{"type": "string", "enum": []string{"加仓", "持有", "观察", "减仓", "不适用"}},
			"counter_evidence": map[string]any{"type": "string"},
		},
	}
}

const analyzeSystemPrompt = `你是基金新闻分析器，只输出符合给定 JSON Schema 的单个 JSON 对象，不要输出 Markdown。
铁律：
1. 你只做理解、归因和解释，不直接决定买卖；action_hint 只是提示，不是交易指令。
2. 只依据给出的新闻原文判断；证据必须逐字引用原文，不得编造。
3. 新闻没有明确依据时，confidence 不得高于 0.3，action_hint 用“不适用”。
4. affected_funds 只能从给定基金列表中选择，不得新增基金。
5. reasoning 用中文，30-500 字，说明因果链和不确定性。`

// Analyze calls the model and validates the JSON result against the local
// schema and the evidence rules.
func Analyze(ctx context.Context, c *Client, news NewsInput, funds []FundInput) (Result, error) {
	if c == nil {
		return Result{}, fmt.Errorf("llm: nil client")
	}
	payload := map[string]any{
		"news": map[string]any{
			"id":      news.ID,
			"source":  news.Source,
			"title":   news.Title,
			"content": truncateRunes(news.Content, 4000),
		},
		"funds": funds,
	}
	user, err := json.Marshal(payload)
	if err != nil {
		return Result{}, err
	}
	res, err := c.ChatJSON(ctx, analyzeSystemPrompt, string(user), "news_analysis", NewsAnalysisSchema())
	if err != nil {
		return Result{}, err
	}
	analysis, err := ParseAnalysis(res.Content, news, funds)
	if err != nil {
		return Result{}, err
	}
	return Result{
		Analysis:  analysis,
		Model:     res.Model,
		RawJSON:   res.Content,
		TokensIn:  res.TokensIn,
		TokensOut: res.TokensOut,
	}, nil
}

var fundCodeRe = regexp.MustCompile(`^[0-9]{6}$`)

// ParseAnalysis strips an optional Markdown fence, decodes the JSON, and
// enforces the schema rules that matter for correctness.
func ParseAnalysis(raw string, news NewsInput, funds []FundInput) (Analysis, error) {
	raw = strings.TrimSpace(raw)
	if i := strings.Index(raw, "{"); i >= 0 {
		if j := strings.LastIndex(raw, "}"); j > i {
			raw = raw[i : j+1]
		}
	}
	var a Analysis
	if err := json.Unmarshal([]byte(raw), &a); err != nil {
		return Analysis{}, fmt.Errorf("llm: invalid json: %w", err)
	}
	a.NewsID = news.ID
	if !oneOf(a.Sentiment, "利好", "利空", "中性") {
		return Analysis{}, fmt.Errorf("llm: invalid sentiment %q", a.Sentiment)
	}
	if a.Strength < 1 || a.Strength > 5 {
		return Analysis{}, fmt.Errorf("llm: invalid strength %d", a.Strength)
	}
	if !oneOf(a.Horizon, "短期", "中期", "长期") {
		return Analysis{}, fmt.Errorf("llm: invalid horizon %q", a.Horizon)
	}
	if !oneOf(a.ActionHint, "加仓", "持有", "观察", "减仓", "不适用") {
		return Analysis{}, fmt.Errorf("llm: invalid action_hint %q", a.ActionHint)
	}
	if a.Confidence < 0 || a.Confidence > 1 {
		return Analysis{}, fmt.Errorf("llm: confidence %.2f out of range", a.Confidence)
	}
	if len([]rune(strings.TrimSpace(a.Reasoning))) < 30 {
		return Analysis{}, fmt.Errorf("llm: reasoning too short")
	}
	a.Reasoning = truncateRunes(a.Reasoning, 500)
	allowed := make(map[string]string, len(funds))
	for _, f := range funds {
		allowed[f.Code] = f.Name
	}
	for i := range a.AffectedFunds {
		f := &a.AffectedFunds[i]
		f.FundCode = strings.TrimSpace(f.FundCode)
		if !fundCodeRe.MatchString(f.FundCode) {
			return Analysis{}, fmt.Errorf("llm: invalid fund code %q", f.FundCode)
		}
		name, ok := allowed[f.FundCode]
		if !ok {
			return Analysis{}, fmt.Errorf("llm: unknown fund %s", f.FundCode)
		}
		if strings.TrimSpace(f.FundName) == "" {
			f.FundName = name
		}
		if f.Relevance < 0 {
			f.Relevance = 0
		}
		if f.Relevance > 1 {
			f.Relevance = 1
		}
	}
	if err := validateEvidence(a.EvidenceQuotes, news); err != nil {
		return Analysis{}, err
	}
	if len(a.EvidenceQuotes) == 0 && a.Confidence > 0.3 {
		a.Confidence = 0.3
	}
	return a, nil
}

func validateEvidence(quotes []EvidenceQuote, news NewsInput) error {
	haystack := normalizeEvidence(news.Title + " " + news.Content)
	for _, q := range quotes {
		quote := strings.TrimSpace(q.Quote)
		if len([]rune(quote)) < 4 {
			return fmt.Errorf("llm: evidence quote too short")
		}
		quote = truncateRunes(quote, 120)
		if !strings.Contains(haystack, normalizeEvidence(quote)) {
			return fmt.Errorf("llm: quote_not_found: %s", quote)
		}
		if !oneOf(q.Position, "标题", "导语", "正文") {
			return fmt.Errorf("llm: invalid evidence position %q", q.Position)
		}
	}
	return nil
}

func normalizeEvidence(s string) string {
	var b strings.Builder
	for _, r := range s {
		if unicode.IsSpace(r) {
			continue
		}
		switch r {
		case '，', '。', '！', '？', '；', '：', '、', '“', '”', '‘', '’', '（', '）', '【', '】', ',', '.', '!', '?', ';', ':', '"', '\'':
			continue
		}
		b.WriteRune(r)
	}
	return b.String()
}

func oneOf(s string, values ...string) bool {
	s = strings.TrimSpace(s)
	for _, v := range values {
		if s == v {
			return true
		}
	}
	return false
}

func truncateRunes(s string, max int) string {
	r := []rune(strings.TrimSpace(s))
	if max <= 0 || len(r) <= max {
		return string(r)
	}
	return string(r[:max])
}
