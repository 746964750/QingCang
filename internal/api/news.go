package api

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/egoist/mygo"

	"jijin/internal/collector"
	"jijin/internal/llm"
	"jijin/internal/store"
)

// News returns the news stream with optional sentiment/fund filters.
func (a *API) News(ctx context.Context, q NewsQuery) ([]NewsItem, error) {
	if err := a.ready(); err != nil {
		return nil, err
	}
	rows, err := a.store.ListNews(ctx, store.NewsQuery{
		Keyword:   q.Keyword,
		Sentiment: q.Sentiment,
		FundCode:  q.FundCode,
		Limit:     q.Limit,
		Offset:    q.Offset,
	})
	if err != nil {
		return nil, err
	}
	out := make([]NewsItem, 0, len(rows))
	for _, row := range rows {
		out = append(out, newsItemFromStore(row))
	}
	return out, nil
}

// RefreshNews fetches the three primary sources, stores new URLs, then tries
// to analyze a few pending items when an API key is configured.
func (a *API) RefreshNews(ctx context.Context) (NewsRefreshResult, error) {
	if err := a.ready(); err != nil {
		return NewsRefreshResult{}, err
	}
	a.newsMu.Lock()
	defer a.newsMu.Unlock()
	return a.refreshNewsLocked(ctx)
}

func (a *API) refreshNewsLocked(ctx context.Context) (NewsRefreshResult, error) {
	out := NewsRefreshResult{UpdatedAt: time.Now().Format(time.RFC3339)}
	fetched := collector.FetchAllNews(ctx, a.client, 20)
	out.Fetched = len(fetched.Items)
	out.Sources = fetched.Sources
	out.Errors = fetched.Errors
	items := make([]store.News, 0, len(fetched.Items))
	for _, it := range fetched.Items {
		items = append(items, store.News{
			Source:      it.Source,
			Title:       it.Title,
			URL:         collector.NormalizeNewsURL(it.URL),
			PublishedAt: it.PublishedAt,
			Content:     it.Content,
		})
	}
	inserted, err := a.store.UpsertNews(ctx, items)
	if err != nil {
		return out, err
	}
	out.Inserted = inserted
	if a.hasAIKey() {
		n, _ := a.analyzePendingLocked(ctx, 3)
		out.Analyzed = n
	}
	return out, nil
}

// AnalyzePendingNews analyzes up to limit news items without an analysis and
// returns the number stored.
func (a *API) AnalyzePendingNews(ctx context.Context, limit int) (int, error) {
	if err := a.ready(); err != nil {
		return 0, err
	}
	if !a.hasAIKey() {
		return 0, fmt.Errorf("api: 尚未配置 AI API Key")
	}
	a.newsMu.Lock()
	defer a.newsMu.Unlock()
	return a.analyzePendingLocked(ctx, limit)
}

func (a *API) analyzePendingLocked(ctx context.Context, limit int) (int, error) {
	pending, err := a.store.PendingNews(ctx, limit)
	if err != nil {
		return 0, err
	}
	count := 0
	var lastErr error
	for _, n := range pending {
		if err := a.analyzeStoreNews(ctx, n); err != nil {
			lastErr = err
			continue
		}
		count++
	}
	if count == 0 && lastErr != nil {
		return 0, lastErr
	}
	return count, nil
}

// AnalyzeNews analyzes one stored news item and returns the updated row.
func (a *API) AnalyzeNews(ctx context.Context, id int64) (NewsItem, error) {
	if err := a.ready(); err != nil {
		return NewsItem{}, err
	}
	if !a.hasAIKey() {
		return NewsItem{}, fmt.Errorf("api: 尚未配置 AI API Key")
	}
	a.newsMu.Lock()
	defer a.newsMu.Unlock()
	row, err := a.store.GetNews(ctx, id)
	if err != nil {
		return NewsItem{}, err
	}
	if err := a.analyzeStoreNews(ctx, row.News); err != nil {
		return NewsItem{}, err
	}
	row, err = a.store.GetNews(ctx, id)
	if err != nil {
		return NewsItem{}, err
	}
	return newsItemFromStore(row), nil
}

func (a *API) analyzeStoreNews(ctx context.Context, n store.News) error {
	cfg, key, err := a.aiConfig(ctx)
	if err != nil {
		return err
	}
	if strings.TrimSpace(key) == "" {
		return fmt.Errorf("api: 尚未配置 AI API Key")
	}
	funds := a.trackedFundInputs(ctx)
	client := llm.New(llm.Config{
		BaseURL:     cfg.AIBaseURL,
		APIKey:      key,
		Model:       cfg.AIModel,
		Temperature: 0.1,
		MaxTokens:   1200,
	}, a.client)
	res, err := llm.Analyze(ctx, client, llm.NewsInput{ID: n.ID, Source: n.Source, Title: n.Title, Content: n.Content}, funds)
	if err != nil {
		return err
	}
	fundsJSON, _ := json.Marshal(res.Analysis.AffectedFunds)
	sectorsJSON, _ := json.Marshal(res.Analysis.AffectedSectors)
	evidenceJSON, _ := json.Marshal(res.Analysis.EvidenceQuotes)
	if err := a.store.UpsertNewsAnalysis(ctx, store.NewsAnalysis{
		NewsID:          n.ID,
		Model:           res.Model,
		Sentiment:       res.Analysis.Sentiment,
		Strength:        res.Analysis.Strength,
		Horizon:         res.Analysis.Horizon,
		Confidence:      res.Analysis.Confidence,
		ActionHint:      res.Analysis.ActionHint,
		AffectedSectors: string(sectorsJSON),
		AffectedFunds:   string(fundsJSON),
		Reasoning:       res.Analysis.Reasoning,
		Evidence:        string(evidenceJSON),
		RawJSON:         res.RawJSON,
		CreatedAt:       time.Now().Format(time.RFC3339),
	}); err != nil {
		return err
	}
	return a.store.AddAIUsage(ctx, store.AIUsageRow{
		Date:      time.Now().Format("2006-01-02"),
		Model:     res.Model,
		TokensIn:  res.TokensIn,
		TokensOut: res.TokensOut,
		CostCNY:   llm.EstimateCostCNY(res.Model, res.TokensIn, res.TokensOut),
	})
}

func (a *API) trackedFundInputs(ctx context.Context) []llm.FundInput {
	ps, err := a.store.ListPositions(ctx)
	if err != nil {
		return nil
	}
	out := make([]llm.FundInput, 0, len(ps))
	for _, p := range ps {
		out = append(out, llm.FundInput{Code: p.FundCode, Name: p.FundName})
	}
	return out
}

// TestAI sends a minimal completion to verify the endpoint and key. Values in
// patch override the saved settings so the dialog can test before saving.
func (a *API) TestAI(ctx context.Context, patch SettingsPatch) (AITestResult, error) {
	if err := a.ready(); err != nil {
		return AITestResult{}, err
	}
	cfg, key, err := a.aiConfig(ctx)
	if err != nil {
		return AITestResult{}, err
	}
	if strings.TrimSpace(patch.AIBaseURL) != "" {
		cfg.AIBaseURL = strings.TrimSpace(patch.AIBaseURL)
	}
	if strings.TrimSpace(patch.AIModel) != "" {
		cfg.AIModel = strings.TrimSpace(patch.AIModel)
	}
	if strings.TrimSpace(patch.AIKey) != "" {
		key = patch.AIKey
	}
	res := AITestResult{Model: cfg.AIModel}
	if strings.TrimSpace(key) == "" {
		res.Message = "尚未保存 API Key"
		return res, nil
	}
	if strings.TrimSpace(cfg.AIBaseURL) == "" || strings.TrimSpace(cfg.AIModel) == "" {
		res.Message = "请先填写 Base URL 与模型"
		return res, nil
	}
	start := time.Now()
	client := llm.New(llm.Config{BaseURL: cfg.AIBaseURL, APIKey: key, Model: cfg.AIModel, Temperature: 0, MaxTokens: 8}, a.client)
	_, err = client.Chat(ctx, "你是连通性探针，只回复 pong。", "ping")
	res.LatencyMS = time.Since(start).Milliseconds()
	if err != nil {
		res.Message = err.Error()
		return res, nil
	}
	res.OK = true
	res.Message = "连接成功"
	return res, nil
}

// GetAIUsage returns this month's token usage and budget.
func (a *API) GetAIUsage(ctx context.Context) (AIUsageSummary, error) {
	if err := a.ready(); err != nil {
		return AIUsageSummary{}, err
	}
	now := time.Now()
	from := now.Format("2006-01") + "-01"
	rows, totalIn, totalOut, totalCost, err := a.store.AIUsageSince(ctx, from)
	if err != nil {
		return AIUsageSummary{}, err
	}
	budget := 50.0
	if s, ok, _ := a.store.GetSetting(ctx, "ai.monthlyBudgetCny"); ok && s != "" {
		fmt.Sscanf(s, "%f", &budget)
	}
	models := make([]AIUsageModel, 0, len(rows))
	for _, r := range rows {
		models = append(models, AIUsageModel{Model: r.Model, TokensIn: r.TokensIn, TokensOut: r.TokensOut, CostCNY: r.CostCNY})
	}
	return AIUsageSummary{
		Month:     now.Format("2006-01"),
		TokensIn:  totalIn,
		TokensOut: totalOut,
		CostCNY:   totalCost,
		BudgetCNY: budget,
		Models:    models,
	}, nil
}

func (a *API) aiConfig(ctx context.Context) (Settings, string, error) {
	s, err := a.GetSettings(ctx)
	if err != nil {
		return Settings{}, "", err
	}
	key := ""
	if b, err := mygo.Secrets.Get("ai.apiKey"); err == nil {
		key = string(b)
	}
	return s, key, nil
}

func (a *API) hasAIKey() bool {
	_, err := mygo.Secrets.Get("ai.apiKey")
	return err == nil
}

func (a *API) cleanupNewsScheduled(ctx context.Context) {
	cutoff := time.Now().AddDate(0, 0, -90).Format(time.RFC3339)
	_, _ = a.store.CleanupNews(ctx, cutoff)
}

func newsItemFromStore(row store.NewsRow) NewsItem {
	item := NewsItem{
		ID:          row.ID,
		Source:      row.Source,
		Title:       row.Title,
		URL:         row.URL,
		PublishedAt: row.PublishedAt,
		Summary:     truncateRunes(row.Content, 200),
	}
	if row.Analysis == nil {
		return item
	}
	a := row.Analysis
	item.Analyzed = true
	item.Sentiment = a.Sentiment
	item.Strength = a.Strength
	item.Horizon = a.Horizon
	item.Confidence = a.Confidence
	item.ActionHint = a.ActionHint
	item.Reasoning = a.Reasoning
	var funds []llm.AffectedFund
	_ = json.Unmarshal([]byte(a.AffectedFunds), &funds)
	for _, f := range funds {
		item.AffectedFunds = append(item.AffectedFunds, NewsFundRef{
			FundCode: f.FundCode, FundName: f.FundName, Impact: f.Impact, LinkPath: f.LinkPath, Relevance: f.Relevance,
		})
	}
	var sectors []llm.AffectedSector
	_ = json.Unmarshal([]byte(a.AffectedSectors), &sectors)
	for _, s := range sectors {
		item.AffectedSectors = append(item.AffectedSectors, NewsSectorRef{Name: s.Name, Type: s.Type, Impact: s.Impact})
	}
	var evidence []llm.EvidenceQuote
	_ = json.Unmarshal([]byte(a.Evidence), &evidence)
	for _, e := range evidence {
		item.Evidence = append(item.Evidence, NewsEvidence{Quote: e.Quote, Position: e.Position})
	}
	return item
}

func truncateRunes(s string, max int) string {
	r := []rune(strings.TrimSpace(s))
	if max <= 0 || len(r) <= max {
		return string(r)
	}
	return string(r[:max]) + "…"
}
