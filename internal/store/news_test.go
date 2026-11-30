package store

import (
	"context"
	"testing"
)

func TestUpsertNewsDeduplicatesByURL(t *testing.T) {
	ctx := context.Background()
	s := testStore(t)
	items := []News{
		{Source: "eastmoney_rss", Title: "第一条", URL: "https://example.com/a", PublishedAt: "2026-11-30T10:00:00+08:00", Content: "正文 A"},
		{Source: "sina_7x24", Title: "第二条", URL: "https://example.com/b", PublishedAt: "2026-11-30T11:00:00+08:00", Content: "正文 B"},
	}
	n, err := s.UpsertNews(ctx, items)
	if err != nil || n != 2 {
		t.Fatalf("first insert: n=%d err=%v", n, err)
	}
	n, err = s.UpsertNews(ctx, items)
	if err != nil || n != 0 {
		t.Fatalf("second insert should dedup: n=%d err=%v", n, err)
	}
	count, err := s.NewsCount(ctx)
	if err != nil || count != 2 {
		t.Fatalf("count=%d err=%v", count, err)
	}
	rows, err := s.ListNews(ctx, NewsQuery{Limit: 10})
	if err != nil || len(rows) != 2 {
		t.Fatalf("list: len=%d err=%v", len(rows), err)
	}
	if rows[0].Title != "第二条" {
		t.Fatalf("newest first expected, got %q", rows[0].Title)
	}
	rows, err = s.ListNews(ctx, NewsQuery{Keyword: "正文 A", Limit: 10})
	if err != nil || len(rows) != 1 || rows[0].URL != "https://example.com/a" {
		t.Fatalf("keyword filter: %+v err=%v", rows, err)
	}
}

func TestNewsAnalysisRoundTripAndFilter(t *testing.T) {
	ctx := context.Background()
	s := testStore(t)
	if _, err := s.UpsertNews(ctx, []News{{Source: "cls_roll", Title: "降准落地", URL: "https://example.com/c", PublishedAt: "2026-11-30T12:00:00+08:00", Content: "央行宣布降准"}}); err != nil {
		t.Fatal(err)
	}
	pending, err := s.PendingNews(ctx, 10)
	if err != nil || len(pending) != 1 {
		t.Fatalf("pending: len=%d err=%v", len(pending), err)
	}
	analysis := NewsAnalysis{
		NewsID: pending[0].ID, Model: "deepseek-chat", Sentiment: "利好", Strength: 4,
		Horizon: "短期", Confidence: 0.82, ActionHint: "关注银行板块",
		AffectedSectors: `[{"name":"银行","impact":"利好"}]`,
		AffectedFunds:   `[{"fund_code":"110022","impact":"利好"}]`,
		Reasoning:       "降准释放流动性", Evidence: `[{"quote":"降准0.5个百分点","position":"标题"}]`,
		RawJSON: "{}", CreatedAt: "2026-11-30T12:05:00+08:00",
	}
	if err := s.UpsertNewsAnalysis(ctx, analysis); err != nil {
		t.Fatal(err)
	}
	got, ok, err := s.GetNewsAnalysis(ctx, pending[0].ID)
	if err != nil || !ok || got.Sentiment != "利好" || got.Strength != 4 {
		t.Fatalf("analysis: %+v ok=%v err=%v", got, ok, err)
	}
	row, err := s.GetNews(ctx, pending[0].ID)
	if err != nil || row.Analysis == nil || row.Analysis.Model != "deepseek-chat" {
		t.Fatalf("news join: %+v err=%v", row, err)
	}
	rows, err := s.ListNews(ctx, NewsQuery{Sentiment: "利好", Limit: 10})
	if err != nil || len(rows) != 1 {
		t.Fatalf("sentiment filter: len=%d err=%v", len(rows), err)
	}
	rows, err = s.ListNews(ctx, NewsQuery{FundCode: "110022", Limit: 10})
	if err != nil || len(rows) != 1 {
		t.Fatalf("fund filter: len=%d err=%v", len(rows), err)
	}
	pending, err = s.PendingNews(ctx, 10)
	if err != nil || len(pending) != 0 {
		t.Fatalf("pending after analysis: len=%d err=%v", len(pending), err)
	}
}

func TestCleanupNewsDropsOldRowsAndOrphans(t *testing.T) {
	ctx := context.Background()
	s := testStore(t)
	if _, err := s.UpsertNews(ctx, []News{
		{Source: "sina_7x24", Title: "旧闻", URL: "https://example.com/old", PublishedAt: "2026-01-01T00:00:00+08:00"},
		{Source: "sina_7x24", Title: "新闻", URL: "https://example.com/new", PublishedAt: "2026-11-30T00:00:00+08:00"},
	}); err != nil {
		t.Fatal(err)
	}
	old, err := s.GetNews(ctx, 1)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.UpsertNewsAnalysis(ctx, NewsAnalysis{NewsID: old.ID, Model: "m", Sentiment: "中性", CreatedAt: "2026-01-01T01:00:00+08:00"}); err != nil {
		t.Fatal(err)
	}
	removed, err := s.CleanupNews(ctx, "2026-09-01T00:00:00+08:00")
	if err != nil || removed != 1 {
		t.Fatalf("cleanup: removed=%d err=%v", removed, err)
	}
	count, _ := s.NewsCount(ctx)
	if count != 1 {
		t.Fatalf("count after cleanup=%d", count)
	}
	if _, ok, _ := s.GetNewsAnalysis(ctx, old.ID); ok {
		t.Fatal("orphan analysis not removed")
	}
}

func TestAIUsageAggregates(t *testing.T) {
	ctx := context.Background()
	s := testStore(t)
	if err := s.AddAIUsage(ctx, AIUsageRow{Date: "2026-11-30", Model: "deepseek-chat", TokensIn: 100, TokensOut: 20, CostCNY: 0.01}); err != nil {
		t.Fatal(err)
	}
	if err := s.AddAIUsage(ctx, AIUsageRow{Date: "2026-11-30", Model: "deepseek-chat", TokensIn: 50, TokensOut: 10, CostCNY: 0.005}); err != nil {
		t.Fatal(err)
	}
	rows, in, out, cost, err := s.AIUsageSince(ctx, "2026-11-01")
	if err != nil || len(rows) != 1 || in != 150 || out != 30 {
		t.Fatalf("usage: rows=%d in=%d out=%d err=%v", len(rows), in, out, err)
	}
	if cost < 0.014 || cost > 0.016 {
		t.Fatalf("cost=%v", cost)
	}
}
