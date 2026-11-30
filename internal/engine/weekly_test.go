package engine

import (
	"math"
	"strings"
	"testing"
)

func TestBuildWeeklyBaselineAndExcess(t *testing.T) {
	r := BuildWeekly(WeeklyInput{
		StartDate: "2026-11-24", EndDate: "2026-11-30",
		Holdings: []WeeklyHolding{
			{FundCode: "510300", FundName: "沪深300ETF", StartValue: 600, EndValue: 660, ReturnPct: 10},
			{FundCode: "005827", FundName: "易方达蓝筹", StartValue: 400, EndValue: 440, ReturnPct: 10},
		},
		TradeCount: 2, BuyAmount: 100, SellAmount: 0,
	})
	if math.Abs(r.PnL-100) > 0.001 {
		t.Fatalf("pnl=%.3f want 100", r.PnL)
	}
	if math.Abs(r.ReturnPct-10) > 0.001 {
		t.Fatalf("return=%.3f want 10", r.ReturnPct)
	}
	if math.Abs(r.NoActionPct-10) > 0.001 || math.Abs(r.ExcessPct) > 0.001 {
		t.Fatalf("noaction=%.3f excess=%.3f", r.NoActionPct, r.ExcessPct)
	}
	if !strings.Contains(r.Text, "本周复盘") || !strings.Contains(r.Text, "不操作基准") {
		t.Fatalf("text missing sections: %s", r.Text)
	}
}

func TestBuildWeeklyCashFlowDenominator(t *testing.T) {
	r := BuildWeekly(WeeklyInput{
		StartDate: "2026-11-24", EndDate: "2026-11-30",
		Holdings: []WeeklyHolding{{FundCode: "510300", FundName: "沪深300ETF", StartValue: 1000, EndValue: 1200, NetFlow: 100, ReturnPct: 10}},
	})
	if math.Abs(r.PnL-100) > 0.001 {
		t.Fatalf("pnl=%.3f want 100", r.PnL)
	}
	want := 100.0 / 1050 * 100
	if math.Abs(r.ReturnPct-want) > 0.001 {
		t.Fatalf("return=%.4f want %.4f", r.ReturnPct, want)
	}
}

func TestBuildWeeklyEmpty(t *testing.T) {
	r := BuildWeekly(WeeklyInput{StartDate: "2026-11-24", EndDate: "2026-11-30"})
	if r.ReturnPct != 0 || r.PnL != 0 || !strings.Contains(r.Text, "本周复盘") {
		t.Fatalf("empty report unexpected: %+v", r)
	}
}
