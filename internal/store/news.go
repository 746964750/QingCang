package store

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/egoist/mygo/plugins/sqlite"
)

// News is one stored news item. URL is unique and is the L1 dedup key.
type News struct {
	ID          int64  `json:"id"`
	Source      string `json:"source"`
	Title       string `json:"title"`
	URL         string `json:"url"`
	PublishedAt string `json:"publishedAt"`
	Content     string `json:"content"`
	Simhash     string `json:"simhash"`
	ClusterID   string `json:"clusterId"`
}

// NewsAnalysis is the structured LLM result for one news item. JSON list
// fields are stored as JSON text so the schema stays migration-free.
type NewsAnalysis struct {
	NewsID          int64   `json:"newsId"`
	Model           string  `json:"model"`
	Sentiment       string  `json:"sentiment"`
	Strength        int     `json:"strength"`
	Horizon         string  `json:"horizon"`
	Confidence      float64 `json:"confidence"`
	ActionHint      string  `json:"actionHint"`
	AffectedSectors string  `json:"affectedSectors"`
	AffectedFunds   string  `json:"affectedFunds"`
	Reasoning       string  `json:"reasoning"`
	Evidence        string  `json:"evidence"`
	RawJSON         string  `json:"rawJson"`
	CreatedAt       string  `json:"createdAt"`
}

// NewsRow is a news item plus its optional analysis.
type NewsRow struct {
	News
	Analysis *NewsAnalysis `json:"analysis,omitempty"`
}

// NewsQuery filters the news stream. Limit defaults to 50 and caps at 200.
type NewsQuery struct {
	Keyword   string `json:"keyword"`
	Sentiment string `json:"sentiment"`
	FundCode  string `json:"fundCode"`
	Limit     int    `json:"limit"`
	Offset    int    `json:"offset"`
}

// NewsCount returns the total number of stored news rows.
func (s *Store) NewsCount(ctx context.Context) (int, error) {
	rows, err := s.DB.Query(ctx, "SELECT COUNT(*) FROM news")
	if err != nil {
		return 0, err
	}
	if len(rows.Values) == 0 || len(rows.Values[0]) == 0 {
		return 0, nil
	}
	return int(f64(rows.Values[0], 0)), nil
}

// UpsertNews inserts items, ignoring duplicate URLs. It returns the number of
// new rows. Because sqlite.Transaction does not expose per-row changes, the
// count is the difference of NewsCount before and after the batch.
func (s *Store) UpsertNews(ctx context.Context, items []News) (int, error) {
	if len(items) == 0 {
		return 0, nil
	}
	before, err := s.NewsCount(ctx)
	if err != nil {
		return 0, err
	}
	stmts := make([]sqlite.Statement, 0, len(items))
	for _, it := range items {
		if strings.TrimSpace(it.URL) == "" || strings.TrimSpace(it.Title) == "" {
			continue
		}
		published := it.PublishedAt
		if published == "" {
			published = time.Now().Format(time.RFC3339)
		}
		stmts = append(stmts, sqlite.Statement{
			SQL: `INSERT INTO news(source,title,url,published_at,content,simhash,cluster_id)
			      VALUES(?,?,?,?,?,?,?)
			      ON CONFLICT(url) DO NOTHING`,
			Args: []any{it.Source, it.Title, it.URL, published, it.Content, it.Simhash, it.ClusterID},
		})
	}
	if len(stmts) == 0 {
		return 0, nil
	}
	if _, err := s.DB.Transaction(ctx, stmts); err != nil {
		return 0, fmt.Errorf("store: upsert news: %w", err)
	}
	after, err := s.NewsCount(ctx)
	if err != nil {
		return 0, err
	}
	return after - before, nil
}

// ListNews returns news joined with analysis, newest first.
func (s *Store) ListNews(ctx context.Context, q NewsQuery) ([]NewsRow, error) {
	limit := q.Limit
	if limit <= 0 {
		limit = 50
	}
	if limit > 200 {
		limit = 200
	}
	offset := q.Offset
	if offset < 0 {
		offset = 0
	}
	var where []string
	var args []any
	if kw := strings.TrimSpace(q.Keyword); kw != "" {
		where = append(where, "(n.title LIKE ? OR n.content LIKE ?)")
		like := "%" + kw + "%"
		args = append(args, like, like)
	}
	if sent := strings.TrimSpace(q.Sentiment); sent != "" {
		where = append(where, "a.sentiment = ?")
		args = append(args, sent)
	}
	if code := strings.TrimSpace(q.FundCode); code != "" {
		where = append(where, "a.affected_funds LIKE ?")
		args = append(args, "%"+code+"%")
	}
	query := `SELECT n.id,n.source,n.title,n.url,n.published_at,n.content,n.simhash,n.cluster_id,
	                 a.news_id,a.model,a.sentiment,a.strength,a.horizon,a.confidence,a.action_hint,
	                 a.affected_sectors,a.affected_funds,a.reasoning,a.evidence,a.raw_json,a.created_at
	          FROM news n LEFT JOIN news_analysis a ON a.news_id=n.id`
	if len(where) > 0 {
		query += " WHERE " + strings.Join(where, " AND ")
	}
	query += " ORDER BY n.published_at DESC, n.id DESC LIMIT ? OFFSET ?"
	args = append(args, limit, offset)
	rows, err := s.DB.Query(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("store: list news: %w", err)
	}
	out := make([]NewsRow, 0, len(rows.Values))
	for _, row := range rows.Values {
		out = append(out, scanNewsRow(row))
	}
	return out, nil
}

// GetNews returns one news item with its analysis.
func (s *Store) GetNews(ctx context.Context, id int64) (NewsRow, error) {
	rows, err := s.DB.Query(ctx, `SELECT n.id,n.source,n.title,n.url,n.published_at,n.content,n.simhash,n.cluster_id,
		a.news_id,a.model,a.sentiment,a.strength,a.horizon,a.confidence,a.action_hint,
		a.affected_sectors,a.affected_funds,a.reasoning,a.evidence,a.raw_json,a.created_at
		FROM news n LEFT JOIN news_analysis a ON a.news_id=n.id WHERE n.id=?`, id)
	if err != nil {
		return NewsRow{}, fmt.Errorf("store: get news: %w", err)
	}
	if len(rows.Values) == 0 {
		return NewsRow{}, fmt.Errorf("store: news %d not found", id)
	}
	return scanNewsRow(rows.Values[0]), nil
}

// PendingNews returns news items without an analysis, newest first.
func (s *Store) PendingNews(ctx context.Context, limit int) ([]News, error) {
	if limit <= 0 {
		limit = 5
	}
	if limit > 50 {
		limit = 50
	}
	rows, err := s.DB.Query(ctx, `SELECT n.id,n.source,n.title,n.url,n.published_at,n.content,n.simhash,n.cluster_id
		FROM news n LEFT JOIN news_analysis a ON a.news_id=n.id
		WHERE a.news_id IS NULL ORDER BY n.published_at DESC, n.id DESC LIMIT ?`, limit)
	if err != nil {
		return nil, fmt.Errorf("store: pending news: %w", err)
	}
	out := make([]News, 0, len(rows.Values))
	for _, row := range rows.Values {
		out = append(out, News{
			ID:          int64(f64(row, 0)),
			Source:      str(row, 1),
			Title:       str(row, 2),
			URL:         str(row, 3),
			PublishedAt: str(row, 4),
			Content:     str(row, 5),
			Simhash:     str(row, 6),
			ClusterID:   str(row, 7),
		})
	}
	return out, nil
}

// UpsertNewsAnalysis writes one structured analysis.
func (s *Store) UpsertNewsAnalysis(ctx context.Context, a NewsAnalysis) error {
	if a.CreatedAt == "" {
		a.CreatedAt = time.Now().Format(time.RFC3339)
	}
	_, err := s.DB.Execute(ctx, `INSERT INTO news_analysis(news_id,model,sentiment,strength,horizon,confidence,
		action_hint,affected_sectors,affected_funds,reasoning,evidence,raw_json,created_at)
		VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?)
		ON CONFLICT(news_id) DO UPDATE SET model=excluded.model,sentiment=excluded.sentiment,
		strength=excluded.strength,horizon=excluded.horizon,confidence=excluded.confidence,
		action_hint=excluded.action_hint,affected_sectors=excluded.affected_sectors,
		affected_funds=excluded.affected_funds,reasoning=excluded.reasoning,evidence=excluded.evidence,
		raw_json=excluded.raw_json,created_at=excluded.created_at`,
		a.NewsID, a.Model, a.Sentiment, a.Strength, a.Horizon, a.Confidence,
		a.ActionHint, a.AffectedSectors, a.AffectedFunds, a.Reasoning, a.Evidence, a.RawJSON, a.CreatedAt)
	if err != nil {
		return fmt.Errorf("store: upsert news analysis: %w", err)
	}
	return nil
}

// GetNewsAnalysis returns one analysis by news id.
func (s *Store) GetNewsAnalysis(ctx context.Context, newsID int64) (NewsAnalysis, bool, error) {
	rows, err := s.DB.Query(ctx, `SELECT news_id,model,sentiment,strength,horizon,confidence,action_hint,
		affected_sectors,affected_funds,reasoning,evidence,raw_json,created_at
		FROM news_analysis WHERE news_id=?`, newsID)
	if err != nil {
		return NewsAnalysis{}, false, fmt.Errorf("store: get news analysis: %w", err)
	}
	if len(rows.Values) == 0 {
		return NewsAnalysis{}, false, nil
	}
	row := rows.Values[0]
	return NewsAnalysis{
		NewsID:          int64(f64(row, 0)),
		Model:           str(row, 1),
		Sentiment:       str(row, 2),
		Strength:        int(f64(row, 3)),
		Horizon:         str(row, 4),
		Confidence:      f64(row, 5),
		ActionHint:      str(row, 6),
		AffectedSectors: str(row, 7),
		AffectedFunds:   str(row, 8),
		Reasoning:       str(row, 9),
		Evidence:        str(row, 10),
		RawJSON:         str(row, 11),
		CreatedAt:       str(row, 12),
	}, true, nil
}

// CleanupNews deletes news older than cutoff (RFC3339 string) and orphaned
// analyses. It returns the number of news rows removed.
func (s *Store) CleanupNews(ctx context.Context, cutoff string) (int, error) {
	before, err := s.NewsCount(ctx)
	if err != nil {
		return 0, err
	}
	if _, err := s.DB.Execute(ctx, "DELETE FROM news WHERE published_at < ?", cutoff); err != nil {
		return 0, fmt.Errorf("store: cleanup news: %w", err)
	}
	if _, err := s.DB.Execute(ctx, "DELETE FROM news_analysis WHERE news_id NOT IN (SELECT id FROM news)"); err != nil {
		return 0, fmt.Errorf("store: cleanup news analysis: %w", err)
	}
	after, err := s.NewsCount(ctx)
	if err != nil {
		return 0, err
	}
	return before - after, nil
}

// LatestNewsPublishedAt returns the newest publication time, or "" when the
// table is empty.
func (s *Store) LatestNewsPublishedAt(ctx context.Context) (string, error) {
	rows, err := s.DB.Query(ctx, "SELECT COALESCE(MAX(published_at),'') FROM news")
	if err != nil {
		return "", err
	}
	if len(rows.Values) == 0 || len(rows.Values[0]) == 0 {
		return "", nil
	}
	return str(rows.Values[0], 0), nil
}

// AIUsageRow is one day/model usage aggregate.
type AIUsageRow struct {
	Date      string  `json:"date"`
	Model     string  `json:"model"`
	TokensIn  int     `json:"tokensIn"`
	TokensOut int     `json:"tokensOut"`
	CostCNY   float64 `json:"costCny"`
}

// AddAIUsage accumulates token usage for a day and model.
func (s *Store) AddAIUsage(ctx context.Context, row AIUsageRow) error {
	if strings.TrimSpace(row.Date) == "" {
		row.Date = time.Now().Format("2006-01-02")
	}
	_, err := s.DB.Execute(ctx, `INSERT INTO ai_usage(date,model,tokens_in,tokens_out,cost_cny)
		VALUES(?,?,?,?,?)
		ON CONFLICT(date,model) DO UPDATE SET tokens_in=tokens_in+excluded.tokens_in,
		tokens_out=tokens_out+excluded.tokens_out,cost_cny=cost_cny+excluded.cost_cny`,
		row.Date, row.Model, row.TokensIn, row.TokensOut, row.CostCNY)
	if err != nil {
		return fmt.Errorf("store: add ai usage: %w", err)
	}
	return nil
}

// AIUsageSince returns rows whose date is >= fromDate plus totals.
func (s *Store) AIUsageSince(ctx context.Context, fromDate string) ([]AIUsageRow, int, int, float64, error) {
	rows, err := s.DB.Query(ctx, `SELECT date,model,tokens_in,tokens_out,cost_cny FROM ai_usage
		WHERE date >= ? ORDER BY date DESC, model`, fromDate)
	if err != nil {
		return nil, 0, 0, 0, fmt.Errorf("store: ai usage: %w", err)
	}
	out := make([]AIUsageRow, 0, len(rows.Values))
	totalIn, totalOut := 0, 0
	totalCost := 0.0
	for _, row := range rows.Values {
		r := AIUsageRow{
			Date:      str(row, 0),
			Model:     str(row, 1),
			TokensIn:  int(f64(row, 2)),
			TokensOut: int(f64(row, 3)),
			CostCNY:   f64(row, 4),
		}
		out = append(out, r)
		totalIn += r.TokensIn
		totalOut += r.TokensOut
		totalCost += r.CostCNY
	}
	return out, totalIn, totalOut, totalCost, nil
}

func scanNewsRow(row []any) NewsRow {
	n := News{
		ID:          int64(f64(row, 0)),
		Source:      str(row, 1),
		Title:       str(row, 2),
		URL:         str(row, 3),
		PublishedAt: str(row, 4),
		Content:     str(row, 5),
		Simhash:     str(row, 6),
		ClusterID:   str(row, 7),
	}
	var analysis *NewsAnalysis
	if len(row) > 8 && row[8] != nil {
		analysis = &NewsAnalysis{
			NewsID:          int64(f64(row, 8)),
			Model:           str(row, 9),
			Sentiment:       str(row, 10),
			Strength:        int(f64(row, 11)),
			Horizon:         str(row, 12),
			Confidence:      f64(row, 13),
			ActionHint:      str(row, 14),
			AffectedSectors: str(row, 15),
			AffectedFunds:   str(row, 16),
			Reasoning:       str(row, 17),
			Evidence:        str(row, 18),
			RawJSON:         str(row, 19),
			CreatedAt:       str(row, 20),
		}
	}
	return NewsRow{News: n, Analysis: analysis}
}
