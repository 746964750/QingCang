package api

import (
	"context"
	"fmt"
	"math"
	"testing"

	"jijin/internal/engine"
	"jijin/internal/store"
)

func TestNavDrawdown(t *testing.T) {
	navs := make([]store.Nav, 0, 30)
	for i := 0; i < 30; i++ {
		navs = append(navs, store.Nav{Nav: 1.0 + float64(i)*0.01})
	}
	// newest first: 2.0 -> 1.5 is a 25% drawdown from the 2.0 high.
	navs[0].Nav = 1.5
	navs[1].Nav = 2.0
	for i := 2; i < 30; i++ {
		navs[i].Nav = 2.0 - float64(i)*0.01
	}
	got, ok := navDrawdown(navs)
	if !ok {
		t.Fatal("drawdown should be available")
	}
	if math.Abs(got-25) > 0.001 {
		t.Fatalf("drawdown = %.4f, want 25", got)
	}
	if _, ok := navDrawdown(navs[:10]); ok {
		t.Fatal("short window must not produce a drawdown")
	}
}

func TestNavPercentile(t *testing.T) {
	navs := make([]store.Nav, 0, 21)
	for i := 0; i < 21; i++ {
		navs = append(navs, store.Nav{Nav: float64(i + 1)})
	}
	// newest is the highest value: 20 of 20 values below it -> 100.
	navs[0], navs[20] = navs[20], navs[0]
	got, ok := navPercentile(navs)
	if !ok || math.Abs(got-100) > 0.001 {
		t.Fatalf("percentile = %.4f ok=%v, want 100", got, ok)
	}
	// newest is the lowest value: 0 below -> 0th percentile must be valid.
	navs[0].Nav = 0.5
	got, ok = navPercentile(navs)
	if !ok || got != 0 {
		t.Fatalf("percentile = %.4f ok=%v, want 0", got, ok)
	}
}

func TestAdviceLevel(t *testing.T) {
	cases := map[string]string{"R01": "warn", "R02": "warn", "R03": "risk", "R04": "info", "R05": "info", "R06": "warn", "R07": "risk", "R08": "warn"}
	for id, want := range cases {
		if got := adviceLevel(id); got != want {
			t.Errorf("adviceLevel(%s)=%s want %s", id, got, want)
		}
	}
}

func TestAlertTitleUsesPortfolioLabel(t *testing.T) {
	got := alertTitle(engine.RuleAdvice{RuleID: "R03", Target: "portfolio", Action: "检查仓位与止损纪律"})
	want := "R03 · 组合 检查仓位与止损纪律"
	if got != want {
		t.Fatalf("alertTitle=%q want %q", got, want)
	}
}

type fakeNotifier struct {
	titles []string
	codes  []string
}

func (f *fakeNotifier) Notify(title, _ string, fundCode string) error {
	f.titles = append(f.titles, title)
	f.codes = append(f.codes, fundCode)
	return nil
}

func TestRaiseAlertsDeduplicatesAndNotifies(t *testing.T) {
	ctx := context.Background()
	st, err := store.OpenAt(ctx, t.TempDir())
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	defer st.Close()
	fn := &fakeNotifier{}
	a := &API{store: st, notifier: fn}
	rows := []engine.RuleAdvice{
		{RuleID: "R01", Level: "warn", Scope: "position", Target: "510300", Action: "减仓", Reason: "仓位超限", Confidence: 0.9},
		{RuleID: "R04", Level: "info", Scope: "position", Target: "510300", Action: "观察", Reason: "低分位", Confidence: 0.7},
	}
	a.raiseAlerts(ctx, rows)
	a.raiseAlerts(ctx, rows) // second pass inside six hours must not duplicate
	if len(fn.titles) != 1 || fn.codes[0] != "510300" {
		t.Fatalf("notifications=%v codes=%v, want one for 510300", fn.titles, fn.codes)
	}
	alerts, err := st.ListAlerts(ctx, 10)
	if err != nil {
		t.Fatalf("list alerts: %v", err)
	}
	if len(alerts) != 1 || alerts[0].Type != "R01" {
		t.Fatalf("alerts=%+v, want single R01", alerts)
	}
}

func TestRefreshCalibrationsGradesAndPersists(t *testing.T) {
	ctx := context.Background()
	st, err := store.OpenAt(ctx, t.TempDir())
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	defer st.Close()
	if err := st.UpsertFunds(ctx, []store.Fund{{Code: "510300", Name: "沪深300ETF"}}); err != nil {
		t.Fatalf("fund: %v", err)
	}
	account, err := st.EnsureDefaultAccount(ctx)
	if err != nil {
		t.Fatalf("account: %v", err)
	}
	if _, err := st.EnsurePosition(ctx, account.ID, "510300", ""); err != nil {
		t.Fatalf("position: %v", err)
	}
	// Six nearly unbiased pairs -> A.
	for i := 0; i < 6; i++ {
		date := fmt.Sprintf("2026-11-%02d", 10+i)
		if err := st.UpsertEstimateError(ctx, store.EstimateError{
			Code: "510300", Date: date, EstReturn: 1.0 + float64(i)*0.01,
			ActualReturn: 0.95 + float64(i)*0.01, Err: 0.05,
		}); err != nil {
			t.Fatalf("error row: %v", err)
		}
	}
	a := &API{store: st}
	rows, err := a.RefreshCalibrations(ctx)
	if err != nil {
		t.Fatalf("refresh: %v", err)
	}
	if len(rows) != 1 || rows[0].Samples != 6 || rows[0].Grade != "A" {
		t.Fatalf("rows=%+v want 6 samples grade A", rows)
	}
	stored, err := st.ListCalibrations(ctx)
	if err != nil || len(stored) != 1 {
		t.Fatalf("stored=%+v err=%v", stored, err)
	}
}

func TestRefreshAdviceEmptyBatchHidesOldAcceptedRows(t *testing.T) {
	ctx := context.Background()
	st, err := store.OpenAt(ctx, t.TempDir())
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	defer st.Close()
	// An accepted row from an earlier batch must not resurface as current.
	if err := st.ReplaceAdvice(ctx, []store.Advice{{
		Scope: "position", Target: "510300", Action: "减仓", Reason: "旧建议",
		Confidence: 0.9, RuleID: "R01", Status: "accepted",
	}}, "2026-01-01T10:00:00+08:00"); err != nil {
		t.Fatalf("seed advice: %v", err)
	}
	a := &API{store: st}
	bundle, err := a.RefreshAdvice(ctx)
	if err != nil {
		t.Fatalf("refresh: %v", err)
	}
	if len(bundle.Advice) != 0 {
		t.Fatalf("advice=%+v, want empty batch", bundle.Advice)
	}
}
