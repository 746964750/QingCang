package engine

import (
	"math"
	"testing"
)

func TestBuildAttributionSumsToPortfolioReturn(t *testing.T) {
	input := []AttributionInput{
		{FundCode: "A", FundName: "甲", PrevValue: 5000, Return: 2, HasReturn: true, CurrentVal: 5100},
		{FundCode: "B", FundName: "乙", PrevValue: 3000, Return: -1, HasReturn: true, CurrentVal: 2970},
		{FundCode: "C", FundName: "丙", PrevValue: 2000, Return: 0, HasReturn: true, CurrentVal: 2000},
	}
	got := BuildAttribution(input)
	// Portfolio return = (100 - 30 + 0) / 10000 = 0.7%.
	if !near(got.TotalReturn, 0.7, 0.0001) {
		t.Fatalf("TotalReturn=%v want 0.7", got.TotalReturn)
	}
	if !got.CoverageOK || !near(got.Coverage, 100, 0.0001) {
		t.Fatalf("coverage=%v ok=%v", got.Coverage, got.CoverageOK)
	}
	if len(got.Rows) != 3 || got.Rows[0].FundCode != "A" {
		t.Fatalf("rows not sorted by contribution: %+v", got.Rows)
	}
	if len(got.TopPositive) != 1 || got.TopPositive[0] != "A" {
		t.Fatalf("TopPositive=%v", got.TopPositive)
	}
	if len(got.TopNegative) != 1 || got.TopNegative[0] != "B" {
		t.Fatalf("TopNegative=%v", got.TopNegative)
	}
	var sum float64
	for _, row := range got.Rows {
		sum += row.Contribution
	}
	if math.Abs(sum-got.TotalReturn) > 1e-9 {
		t.Fatalf("sum contributions=%v total=%v", sum, got.TotalReturn)
	}
}

func TestBuildAttributionLowCoverage(t *testing.T) {
	got := BuildAttribution([]AttributionInput{
		{FundCode: "A", PrevValue: 9000, HasReturn: false},
		{FundCode: "B", PrevValue: 1000, Return: 1, HasReturn: true},
	})
	if got.CoverageOK {
		t.Fatal("expected coverage below 30% to fail")
	}
	if got.Note != "数据不足，无法归因" {
		t.Fatalf("Note=%q", got.Note)
	}
}

func TestPortfolioIndustry(t *testing.T) {
	weights := map[string]float64{"A": 60, "B": 40}
	exposures := map[string][]IndustryExposure{
		"A": {{Industry: "电子", Weight: 50}, {Industry: "银行", Weight: 50}},
		"B": {{Industry: "电子", Weight: 100}},
	}
	got := PortfolioIndustry(weights, exposures)
	if len(got) != 2 {
		t.Fatalf("got %+v", got)
	}
	if got[0].Industry != "电子" || !near(got[0].Weight, 70, 0.0001) {
		t.Fatalf("first=%+v want 电子 70", got[0])
	}
	if !near(got[1].Weight, 30, 0.0001) {
		t.Fatalf("bank weight=%v want 30", got[1].Weight)
	}
}
