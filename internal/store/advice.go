package store

import (
	"context"
	"fmt"
	"time"

	"github.com/egoist/mygo/plugins/sqlite"
)

// Advice is one persisted, traceable suggestion produced by the rule engine.
type Advice struct {
	ID         int64
	Scope      string
	Target     string
	Action     string
	Reason     string
	Confidence float64
	RuleID     string
	Status     string
	CreatedAt  string
}

// Alert is a user-visible notification record. Payload is opaque JSON so the
// UI can carry rule metadata without schema changes.
type Alert struct {
	ID          int64
	Type        string
	Level       string
	Title       string
	Payload     string
	TriggeredAt string
	ReadAt      string
}

// Journal is a decision-log entry with a review date and outcome.
type Journal struct {
	ID         int64
	Date       string
	Action     string
	Reason     string
	Expected   string
	ReviewDate string
	Actual     string
	Verdict    string
}

// ReplaceAdvice replaces all currently open (status='new') advice rows while
// preserving accepted/dismissed history. It runs in one transaction so readers
// never see a half-written list. createdAt must be identical for every row in
// one evaluation so the API can expose exactly that batch, including an empty
// result; an empty value uses the current time.
func (s *Store) ReplaceAdvice(ctx context.Context, items []Advice, createdAt string) error {
	now := createdAt
	if now == "" {
		now = time.Now().Format(time.RFC3339)
	}
	stmts := make([]sqlite.Statement, 0, len(items)+1)
	stmts = append(stmts, sqlite.Statement{SQL: "DELETE FROM advice WHERE status = 'new'"})
	for _, it := range items {
		status := it.Status
		if status == "" {
			status = "new"
		}
		stmts = append(stmts, sqlite.Statement{
			SQL:  "INSERT INTO advice(scope,target,action,reason,confidence,rule_id,status,created_at) VALUES(?,?,?,?,?,?,?,?)",
			Args: []any{it.Scope, it.Target, it.Action, it.Reason, it.Confidence, it.RuleID, status, now},
		})
	}
	if _, err := s.DB.Transaction(ctx, stmts); err != nil {
		return fmt.Errorf("store: replace advice: %w", err)
	}
	return nil
}

// ListAdvice returns the newest advice rows first.
func (s *Store) ListAdvice(ctx context.Context, limit int) ([]Advice, error) {
	if limit <= 0 {
		limit = 50
	}
	if limit > 500 {
		limit = 500
	}
	rows, err := s.DB.Query(ctx, "SELECT id,scope,target,action,reason,confidence,rule_id,status,created_at FROM advice ORDER BY created_at DESC, id DESC LIMIT ?", limit)
	if err != nil {
		return nil, fmt.Errorf("store: list advice: %w", err)
	}
	out := make([]Advice, 0, len(rows.Values))
	for _, v := range rows.Values {
		out = append(out, Advice{
			ID:         int64(f64(v, 0)),
			Scope:      str(v, 1),
			Target:     str(v, 2),
			Action:     str(v, 3),
			Reason:     str(v, 4),
			Confidence: f64(v, 5),
			RuleID:     str(v, 6),
			Status:     str(v, 7),
			CreatedAt:  str(v, 8),
		})
	}
	return out, nil
}

// SetAdviceStatus updates the lifecycle state of one advice row.
func (s *Store) SetAdviceStatus(ctx context.Context, id int64, status string) error {
	switch status {
	case "new", "accepted", "dismissed":
	default:
		return fmt.Errorf("store: invalid advice status %q", status)
	}
	if _, err := s.DB.Execute(ctx, "UPDATE advice SET status = ? WHERE id = ?", status, id); err != nil {
		return fmt.Errorf("store: set advice status: %w", err)
	}
	return nil
}

// AddAlert inserts one alert and returns it with the generated ID.
func (s *Store) AddAlert(ctx context.Context, a Alert) (Alert, error) {
	at := a.TriggeredAt
	if at == "" {
		at = time.Now().Format(time.RFC3339)
	}
	res, err := s.DB.Execute(ctx, "INSERT INTO alert(type,level,title,payload,triggered_at) VALUES(?,?,?,?,?)", a.Type, a.Level, a.Title, a.Payload, at)
	if err != nil {
		return Alert{}, fmt.Errorf("store: add alert: %w", err)
	}
	if res.LastInsertID > 0 {
		a.ID = res.LastInsertID
	}
	a.TriggeredAt = at
	return a, nil
}

// RecentAlert reports whether an alert with the same title exists at or after
// the given RFC3339 timestamp. It is used for notification de-duplication.
func (s *Store) RecentAlert(ctx context.Context, title, since string) (bool, error) {
	rows, err := s.DB.Query(ctx, "SELECT 1 FROM alert WHERE title = ? AND triggered_at >= ? LIMIT 1", title, since)
	if err != nil {
		return false, fmt.Errorf("store: recent alert: %w", err)
	}
	return len(rows.Values) > 0, nil
}

// ListAlerts returns the newest alerts first.
func (s *Store) ListAlerts(ctx context.Context, limit int) ([]Alert, error) {
	if limit <= 0 {
		limit = 20
	}
	if limit > 200 {
		limit = 200
	}
	rows, err := s.DB.Query(ctx, "SELECT id,type,level,title,payload,triggered_at,COALESCE(read_at,'') FROM alert ORDER BY triggered_at DESC, id DESC LIMIT ?", limit)
	if err != nil {
		return nil, fmt.Errorf("store: list alerts: %w", err)
	}
	out := make([]Alert, 0, len(rows.Values))
	for _, v := range rows.Values {
		out = append(out, Alert{
			ID:          int64(f64(v, 0)),
			Type:        str(v, 1),
			Level:       str(v, 2),
			Title:       str(v, 3),
			Payload:     str(v, 4),
			TriggeredAt: str(v, 5),
			ReadAt:      str(v, 6),
		})
	}
	return out, nil
}

// MarkAlertRead timestamps one alert as read.
func (s *Store) MarkAlertRead(ctx context.Context, id int64) error {
	if _, err := s.DB.Execute(ctx, "UPDATE alert SET read_at = ? WHERE id = ? AND read_at IS NULL", time.Now().Format(time.RFC3339), id); err != nil {
		return fmt.Errorf("store: mark alert read: %w", err)
	}
	return nil
}

// AddJournal inserts a decision-log entry.
func (s *Store) AddJournal(ctx context.Context, j Journal) (Journal, error) {
	date := j.Date
	if date == "" {
		date = time.Now().Format("2006-01-02")
	}
	res, err := s.DB.Execute(ctx,
		"INSERT INTO journal(date,action,reason,expected,review_date,actual,verdict) VALUES(?,?,?,?,?,?,?)",
		date, j.Action, j.Reason, j.Expected, j.ReviewDate, j.Actual, j.Verdict)
	if err != nil {
		return Journal{}, fmt.Errorf("store: add journal: %w", err)
	}
	j.Date = date
	if res.LastInsertID > 0 {
		j.ID = res.LastInsertID
	}
	return j, nil
}

// ListJournal returns all entries, newest first.
func (s *Store) ListJournal(ctx context.Context, limit int) ([]Journal, error) {
	if limit <= 0 {
		limit = 100
	}
	if limit > 500 {
		limit = 500
	}
	rows, err := s.DB.Query(ctx, "SELECT id,date,action,reason,expected,review_date,actual,verdict FROM journal ORDER BY date DESC, id DESC LIMIT ?", limit)
	if err != nil {
		return nil, fmt.Errorf("store: list journal: %w", err)
	}
	out := make([]Journal, 0, len(rows.Values))
	for _, v := range rows.Values {
		out = append(out, Journal{
			ID:         int64(f64(v, 0)),
			Date:       str(v, 1),
			Action:     str(v, 2),
			Reason:     str(v, 3),
			Expected:   str(v, 4),
			ReviewDate: str(v, 5),
			Actual:     str(v, 6),
			Verdict:    str(v, 7),
		})
	}
	return out, nil
}

// UpdateJournalReview writes the actual outcome and verdict for one entry.
func (s *Store) UpdateJournalReview(ctx context.Context, id int64, actual, verdict string) error {
	if _, err := s.DB.Execute(ctx, "UPDATE journal SET actual = ?, verdict = ? WHERE id = ?", actual, verdict, id); err != nil {
		return fmt.Errorf("store: update journal review: %w", err)
	}
	return nil
}
