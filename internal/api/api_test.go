package api

import (
	"context"
	"math"
	"testing"

	"jijin/internal/store"
)

func TestSnapshotUsesOfficialNavAndSeparatesEstimate(t *testing.T) {
	ctx := context.Background()
	st, err := store.OpenAt(ctx, t.TempDir())
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	defer st.Close()

	if err := st.UpsertFunds(ctx, []store.Fund{{Code: "000001", Name: "测试基金", Type: "混合型"}}); err != nil {
		t.Fatalf("upsert fund: %v", err)
	}
	if err := st.UpsertNavs(ctx, []store.Nav{
		{Code: "000001", Date: "2026-11-27", Nav: 1.0, DailyReturn: 0},
		{Code: "000001", Date: "2026-11-28", Nav: 1.1, DailyReturn: 10},
	}); err != nil {
		t.Fatalf("upsert nav: %v", err)
	}
	if err := st.UpsertEstimates(ctx, []store.Estimate{
		{Code: "000001", TS: "2026-11-30 14:30", EstNav: 1.2, EstReturn: 9.09, Source: "holdings_calc", Confidence: 0.8},
	}); err != nil {
		t.Fatalf("upsert estimate: %v", err)
	}

	account, err := st.EnsureDefaultAccount(ctx)
	if err != nil {
		t.Fatalf("default account: %v", err)
	}
	positionID, err := st.EnsurePosition(ctx, account.ID, "000001", "")
	if err != nil {
		t.Fatalf("position: %v", err)
	}
	if _, err := st.AddTxn(ctx, store.Txn{
		PositionID: positionID, Type: "buy", Date: "2026-11-25", Shares: 1000, Price: 1.0, Fee: 0,
	}); err != nil {
		t.Fatalf("txn: %v", err)
	}

	a := &API{version: "test", store: st}
	snap, err := a.Snapshot(ctx)
	if err != nil {
		t.Fatalf("snapshot: %v", err)
	}
	if math.Abs(snap.TotalAsset-1100) > 0.001 {
		t.Fatalf("total asset = %.4f, want 1100", snap.TotalAsset)
	}
	if math.Abs(snap.TotalCost-1000) > 0.001 {
		t.Fatalf("total cost = %.4f, want 1000", snap.TotalCost)
	}
	if math.Abs(snap.TotalPnL-100) > 0.001 {
		t.Fatalf("total pnl = %.4f, want 100", snap.TotalPnL)
	}
	if math.Abs(snap.DayPnL-100) > 0.001 {
		t.Fatalf("day pnl = %.4f, want 100", snap.DayPnL)
	}
	if math.Abs(snap.EstPnL-100) > 0.001 {
		t.Fatalf("estimate pnl = %.4f, want 100", snap.EstPnL)
	}
	wantEstPct := 100.0 / 1100.0 * 100
	if math.Abs(snap.EstPct-wantEstPct) > 0.001 {
		t.Fatalf("estimate pct = %.4f, want %.4f", snap.EstPct, wantEstPct)
	}
	if len(snap.Positions) != 1 {
		t.Fatalf("positions = %d, want 1", len(snap.Positions))
	}
	p := snap.Positions[0]
	if math.Abs(p.Nav-1.1) > 0.001 || p.NavDate != "2026-11-28" {
		t.Fatalf("latest official nav = %.4f @ %s, want 1.1 @ 2026-11-28", p.Nav, p.NavDate)
	}
	if p.Estimate == nil || math.Abs(p.Estimate.EstNav-1.2) > 0.001 {
		t.Fatalf("estimate not attached: %+v", p.Estimate)
	}
	if math.Abs(p.MarketValue-1100) > 0.001 {
		t.Fatalf("market value = %.4f, want 1100 (estimate must not enter ledger)", p.MarketValue)
	}
}
