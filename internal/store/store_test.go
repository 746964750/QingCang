package store

import (
	"context"
	"path/filepath"
	"testing"
)

func testStore(t *testing.T) *Store {
	t.Helper()
	dir := t.TempDir()
	s, err := OpenAt(context.Background(), filepath.Join(dir, "data"))
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	t.Cleanup(func() { _ = s.Close() })
	return s
}

func TestMigrateIdempotent(t *testing.T) {
	s := testStore(t)
	if err := s.Migrate(context.Background()); err != nil {
		t.Fatalf("second migrate: %v", err)
	}
	rows, err := s.DB.Query(context.Background(), `SELECT name FROM sqlite_master WHERE type='table' AND name='fund'`)
	if err != nil || len(rows.Values) != 1 {
		t.Fatalf("fund table missing: %v rows=%v", err, rows.Values)
	}
}

func TestLedgerRecompute(t *testing.T) {
	ctx := context.Background()
	s := testStore(t)
	acct, err := s.EnsureDefaultAccount(ctx)
	if err != nil {
		t.Fatal(err)
	}
	pid, err := s.EnsurePosition(ctx, acct.ID, "510300", "")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.AddTxn(ctx, Txn{PositionID: pid, Type: "buy", Date: "2026-01-02", Shares: 1000, Price: 4.0, Fee: 5}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.AddTxn(ctx, Txn{PositionID: pid, Type: "buy", Date: "2026-02-02", Shares: 500, Price: 5.0, Fee: 3}); err != nil {
		t.Fatal(err)
	}
	p, ok, err := s.GetPosition(ctx, pid)
	if err != nil || !ok {
		t.Fatalf("position: %v ok=%v", err, ok)
	}
	if p.Shares != 1500 || p.CostAmount != 6508 {
		t.Fatalf("after buys: shares=%v cost=%v", p.Shares, p.CostAmount)
	}
	if _, err := s.AddTxn(ctx, Txn{PositionID: pid, Type: "sell", Date: "2026-03-02", Shares: 500, Price: 6.0, Fee: 2}); err != nil {
		t.Fatal(err)
	}
	p, _, _ = s.GetPosition(ctx, pid)
	wantCost := 6508 - (6508.0/1500.0)*500
	if p.Shares != 1000 || p.CostAmount < wantCost-0.01 || p.CostAmount > wantCost+0.01 {
		t.Fatalf("after sell: shares=%v cost=%v want=%v", p.Shares, p.CostAmount, wantCost)
	}
	if p.FirstBuyDate != "2026-01-02" {
		t.Fatalf("first buy=%q", p.FirstBuyDate)
	}
}

func TestSettings(t *testing.T) {
	ctx := context.Background()
	s := testStore(t)
	if _, ok, err := s.GetSetting(ctx, "missing"); err != nil || ok {
		t.Fatalf("missing setting: ok=%v err=%v", ok, err)
	}
	if err := s.SetSetting(ctx, "ai.baseUrl", "https://api.deepseek.com/v1"); err != nil {
		t.Fatal(err)
	}
	v, ok, err := s.GetSetting(ctx, "ai.baseUrl")
	if err != nil || !ok || v != "https://api.deepseek.com/v1" {
		t.Fatalf("get setting: %q ok=%v err=%v", v, ok, err)
	}
}
