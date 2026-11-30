package engine

import (
	"math"
	"testing"
)

func hasRule(rows []RuleAdvice, id string) bool {
	for _, r := range rows {
		if r.RuleID == id {
			return true
		}
	}
	return false
}

func TestDefaultThresholds(t *testing.T) {
	got := DefaultThresholds()
	want := RuleThresholds{
		MaxFundWeight:        40,
		MaxIndustryWeight:    35,
		MaxPortfolioDrawdown: 10,
		IndexLowPercentile:   20,
		IndexHighPercentile:  80,
		NewsStrength:         4,
		MinFundScale:         0.5,
	}
	if got != want {
		t.Fatalf("DefaultThresholds()=%+v want %+v", got, want)
	}
}

func TestEvaluateRulesR01FundWeight(t *testing.T) {
	rows := EvaluateRules(RuleInput{Positions: []RulePosition{{FundCode: "510300", FundName: "沪深300ETF", Weight: 55}}})
	if !hasRule(rows, "R01") {
		t.Fatalf("R01 not triggered: %+v", rows)
	}
	rows = EvaluateRules(RuleInput{Positions: []RulePosition{{FundCode: "510300", Weight: 40}}})
	if hasRule(rows, "R01") {
		t.Fatalf("R01 must be strict greater-than: %+v", rows)
	}
}

func TestEvaluateRulesR02Industry(t *testing.T) {
	rows := EvaluateRules(RuleInput{
		Industries: []IndustryExposure{{Industry: "电子", Weight: 48}},
	})
	if !hasRule(rows, "R02") {
		t.Fatalf("R02 not triggered: %+v", rows)
	}
}

func TestEvaluateRulesR03Drawdown(t *testing.T) {
	rows := EvaluateRules(RuleInput{Positions: []RulePosition{
		{FundCode: "A", MarketValue: 100, DrawdownPct: 20, HasDrawdown: true},
		{FundCode: "B", MarketValue: 100, DrawdownPct: 2, HasDrawdown: true},
	}})
	if !hasRule(rows, "R03") {
		t.Fatalf("R03 not triggered: %+v", rows)
	}
	if rows[0].RuleID != "R03" || rows[0].Level != "risk" {
		t.Fatalf("R03 should sort first and be risk: %+v", rows)
	}
}

func TestEvaluateRulesR04R05IndexPercentile(t *testing.T) {
	low := EvaluateRules(RuleInput{Positions: []RulePosition{{FundCode: "510300", FundType: "股票指数", NavPercentile: 10, HasPercentile: true}}})
	if !hasRule(low, "R04") {
		t.Fatalf("R04 not triggered: %+v", low)
	}
	zero := EvaluateRules(RuleInput{Positions: []RulePosition{{FundCode: "510300", FundType: "ETF", NavPercentile: 0, HasPercentile: true}}})
	if !hasRule(zero, "R04") {
		t.Fatalf("R04 must treat zero percentile as valid low: %+v", zero)
	}
	high := EvaluateRules(RuleInput{Positions: []RulePosition{{FundCode: "510300", FundType: "LOF", NavPercentile: 90, HasPercentile: true}}})
	if !hasRule(high, "R05") {
		t.Fatalf("R05 not triggered: %+v", high)
	}
	nonIndex := EvaluateRules(RuleInput{Positions: []RulePosition{{FundCode: "005827", FundType: "混合型-偏股", NavPercentile: 10, HasPercentile: true}}})
	if hasRule(nonIndex, "R04") || hasRule(nonIndex, "R05") {
		t.Fatalf("non-index fund must not trigger percentile rules: %+v", nonIndex)
	}
}

func TestEvaluateRulesR06ScaleAndManager(t *testing.T) {
	small := EvaluateRules(RuleInput{Positions: []RulePosition{{FundCode: "A", Scale: 0.3}}})
	if !hasRule(small, "R06") {
		t.Fatalf("R06 scale not triggered: %+v", small)
	}
	changed := EvaluateRules(RuleInput{Positions: []RulePosition{{FundCode: "A", Scale: 10, ManagerChanged: true}}})
	if !hasRule(changed, "R06") {
		t.Fatalf("R06 manager not triggered: %+v", changed)
	}
}

func TestEvaluateRulesR07PurchaseStatus(t *testing.T) {
	suspended := EvaluateRules(RuleInput{Positions: []RulePosition{{FundCode: "A", PurchaseStatus: "暂停申购"}}})
	if !hasRule(suspended, "R07") || suspended[0].Level != "risk" {
		t.Fatalf("R07 suspended not triggered: %+v", suspended)
	}
	limited := EvaluateRules(RuleInput{Positions: []RulePosition{{FundCode: "A", PurchaseStatus: "限大额"}}})
	if !hasRule(limited, "R07") || limited[0].Level != "warn" {
		t.Fatalf("R07 limited not triggered: %+v", limited)
	}
}

func TestEvaluateRulesR08News(t *testing.T) {
	rows := EvaluateRules(RuleInput{
		Positions: []RulePosition{{FundCode: "510300"}},
		News: []RuleNews{{
			ID: 1, Title: "降准落地", Sentiment: "利好", Strength: 5, Confidence: 0.8, FundCodes: []string{"510300"},
		}},
	})
	if !hasRule(rows, "R08") {
		t.Fatalf("R08 not triggered: %+v", rows)
	}
	weak := EvaluateRules(RuleInput{
		Positions: []RulePosition{{FundCode: "510300"}},
		News:      []RuleNews{{Title: "无关", Sentiment: "利好", Strength: 3, FundCodes: []string{"510300"}}},
	})
	if hasRule(weak, "R08") {
		t.Fatalf("R08 must respect strength threshold: %+v", weak)
	}
}

func TestEvaluateRulesSortsBySeverityThenRule(t *testing.T) {
	rows := EvaluateRules(RuleInput{Positions: []RulePosition{
		{FundCode: "A", Weight: 90, NavPercentile: 95, HasPercentile: true, FundType: "指数"},
	}})
	if len(rows) < 2 {
		t.Fatalf("expected multiple rules, got %+v", rows)
	}
	if rows[0].Level != "warn" {
		t.Fatalf("warn should precede info: %+v", rows)
	}
}

func TestWeightedDrawdown(t *testing.T) {
	got, ok := weightedDrawdown([]RulePosition{
		{MarketValue: 100, DrawdownPct: 10, HasDrawdown: true},
		{MarketValue: 300, DrawdownPct: 2, HasDrawdown: true},
	})
	if !ok {
		t.Fatal("expected data")
	}
	if math.Abs(got-4) > 1e-9 {
		t.Fatalf("weightedDrawdown=%v want 4", got)
	}
	if _, ok := weightedDrawdown(nil); ok {
		t.Fatal("empty positions must return false")
	}
}
