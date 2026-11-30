package engine

import (
	"math"
	"testing"
	"time"
)

func floatPtr(v float64) *float64 { return &v }

func near(a, b, tol float64) bool { return math.Abs(a-b) <= tol }

func TestEstimateFormulaAndConfidence(t *testing.T) {
	now := time.Date(2026, 11, 30, 14, 0, 0, 0, time.Local)
	in := EstimateInput{
		FundCode: "000001", FundType: "混合型", LatestNav: 2.000, ReportDate: "2026-10-31", Now: now,
		Holdings: []Holding{
			{StockCode: "600000", Weight: 10, Return: 2, HasReturn: true},
			{StockCode: "000001", Weight: 10, Return: 2, HasReturn: true},
			{StockCode: "300750", Weight: 10, Return: 2, HasReturn: true},
			{StockCode: "600519", Weight: 10, Return: 2, HasReturn: true},
			{StockCode: "000858", Weight: 10, Return: 2, HasReturn: true},
		},
	}
	got, ok := Estimate(in)
	if !ok {
		t.Fatal("Estimate returned false")
	}
	// W=50, average=2, shrink=50/60, k=0.9 => 1.5
	if !near(got.EstReturn, 1.5, 0.0001) {
		t.Fatalf("EstReturn=%v want 1.5", got.EstReturn)
	}
	if !near(got.EstNav, 2.03, 0.0001) {
		t.Fatalf("EstNav=%v want 2.03", got.EstNav)
	}
	if got.Confidence != 0.65 {
		t.Fatalf("Confidence=%v want 0.65", got.Confidence)
	}
	if got.Source != "holdings_calc" || got.Coverage != 50 {
		t.Fatalf("unexpected result: %+v", got)
	}
}

func TestEstimateConfidenceBands(t *testing.T) {
	now := time.Date(2026, 11, 30, 14, 0, 0, 0, time.Local)
	cases := []struct {
		name   string
		weight float64
		report string
		want   float64
	}{
		{"high coverage fresh report", 70, "2026-10-15", 0.85},
		{"high coverage old report", 70, "2026-07-01", 0.40},
		{"mid coverage", 55, "2026-10-15", 0.65},
		{"low coverage", 40, "2026-10-15", 0.40},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			in := EstimateInput{FundType: "股票型", LatestNav: 1, ReportDate: tc.report, Now: now}
			in.Holdings = []Holding{{Weight: tc.weight, Return: 1, HasReturn: true}}
			got, ok := Estimate(in)
			if !ok {
				t.Fatal("Estimate returned false")
			}
			if got.Confidence != tc.want {
				t.Fatalf("Confidence=%v want %v", got.Confidence, tc.want)
			}
		})
	}
}

func TestEstimateETFPath(t *testing.T) {
	got, ok := Estimate(EstimateInput{
		FundCode: "510300", FundType: "指数型", LatestNav: 4.0,
		ETFReturn: floatPtr(1.25), Now: time.Now(),
	})
	if !ok {
		t.Fatal("Estimate returned false")
	}
	if got.Source != "etf_quote" || !near(got.EstReturn, 1.25, 0.0001) || !near(got.EstNav, 4.05, 0.0001) {
		t.Fatalf("unexpected ETF result: %+v", got)
	}
	if got.Confidence != 0.90 {
		t.Fatalf("ETF confidence=%v want 0.90", got.Confidence)
	}
}

func TestEstimateMissingData(t *testing.T) {
	if _, ok := Estimate(EstimateInput{LatestNav: 1, FundType: "股票型"}); ok {
		t.Fatal("expected false without holdings")
	}
	if _, ok := Estimate(EstimateInput{LatestNav: 0, FundType: "股票型", Holdings: []Holding{{Weight: 10, Return: 1, HasReturn: true}}}); ok {
		t.Fatal("expected false without NAV")
	}
}

func TestCalibrateGrades(t *testing.T) {
	est := []float64{0.5, 0.6, 0.4, 0.55, 0.45}
	actual := []float64{0.52, 0.58, 0.43, 0.54, 0.47}
	got := Calibrate(est, actual)
	if got.Samples != 5 || got.Grade != "A" {
		t.Fatalf("unexpected calibration: %+v", got)
	}
	if got.Bias >= 0 {
		t.Fatalf("bias should be negative, got %v", got.Bias)
	}
	short := Calibrate([]float64{1}, []float64{0})
	if short.Grade != "C" {
		t.Fatalf("few samples should grade C, got %+v", short)
	}
}
