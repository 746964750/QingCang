// Package engine contains deterministic investment calculations.
//
// Everything in this package is pure Go: no HTTP, no database, no clock
// side effects. The API layer feeds it persisted inputs and writes the
// result back. That split keeps the formulas in docs/00-DESIGN.md §4
// testable without a live market.
package engine

import (
	"fmt"
	"math"
	"strings"
	"time"
)

// Holding is one disclosed top-ten stock. Weight is expressed in percent
// (the same unit as the fund_holding.weight column). HasReturn tells the
// engine whether Return is a real quote or a missing value; a genuine 0%
// move must not be treated as missing.
type Holding struct {
	StockCode string
	StockName string
	Weight    float64
	Return    float64
	HasReturn bool
}

// EstimateInput is the complete input for one fund's intraday estimate.
type EstimateInput struct {
	FundCode   string
	FundName   string
	FundType   string
	LatestNav  float64
	Holdings   []Holding
	ReportDate string
	Now        time.Time
	// ETFReturn is the exchange-traded fund's own real-time change in
	// percent. When set, it wins over holdings math: it is the actual
	// market price of the same portfolio, so no proxy is needed.
	ETFReturn *float64
}

// EstimateResult is one intraday estimate. EstReturn is a percentage.
// Confidence is capped at 0.85 for holdings-based estimates, matching
// docs/00-DESIGN.md §4.1; ETF quotes may use 0.90 because they are the
// instrument's own price rather than a look-through proxy.
type EstimateResult struct {
	EstReturn  float64
	EstNav     float64
	Confidence float64
	Coverage   float64 // covered holdings weight, percent of NAV
	K          float64
	Source     string
	Reason     string
}

// FundTypeCoefficient returns k from docs/00-DESIGN.md §4.1.
func FundTypeCoefficient(fundType string) float64 {
	t := strings.ToUpper(strings.TrimSpace(fundType))
	switch {
	case strings.Contains(t, "债券"):
		return 0.25
	case strings.Contains(t, "QDII"):
		return 0.85
	case strings.Contains(t, "混合"):
		return 0.90
	case strings.Contains(t, "股票"):
		return 1.00
	case strings.Contains(t, "指数"), strings.Contains(t, "ETF"), strings.Contains(t, "LOF"):
		return 1.00
	default:
		// Unknown active funds behave like a balanced equity fund rather
		// than silently assuming 100% equity exposure.
		return 0.90
	}
}

// Estimate calculates est_return = k × (Σ weight_i × return_i / W) × min(W/60, 1).
// W is the covered weight in percent; the 60 divisor is the decimal form of
// the design document's 0.6 threshold.
func Estimate(in EstimateInput) (EstimateResult, bool) {
	if in.LatestNav <= 0 {
		return EstimateResult{}, false
	}
	if in.ETFReturn != nil {
		ret := *in.ETFReturn
		return EstimateResult{
			EstReturn:  ret,
			EstNav:     in.LatestNav * (1 + ret/100),
			Confidence: 0.90,
			Coverage:   100,
			K:          1,
			Source:     "etf_quote",
			Reason:     "场内价格实时涨跌，直接采用",
		}, true
	}

	var coveredWeight, weightedReturn float64
	for _, h := range in.Holdings {
		if !h.HasReturn || h.Weight <= 0 {
			continue
		}
		coveredWeight += h.Weight
		weightedReturn += h.Weight * h.Return
	}
	if coveredWeight <= 0 {
		return EstimateResult{}, false
	}

	k := FundTypeCoefficient(in.FundType)
	average := weightedReturn / coveredWeight
	shrink := math.Min(coveredWeight/60.0, 1)
	est := k * average * shrink
	conf := confidence(coveredWeight, in.ReportDate, in.Now)

	return EstimateResult{
		EstReturn:  est,
		EstNav:     in.LatestNav * (1 + est/100),
		Confidence: conf,
		Coverage:   coveredWeight,
		K:          k,
		Source:     "holdings_calc",
		Reason: fmt.Sprintf("重仓覆盖 %.1f%%，k=%.2f，收缩系数 %.2f",
			coveredWeight, k, shrink),
	}, true
}

// confidence implements the three bands in docs/00-DESIGN.md §4.1:
//
//	W ≥ 65% and report age < 60 days  -> 0.85
//	W ≥ 50%                           -> 0.65
//	W < 50% or report older than 120d -> 0.40
func confidence(coveredWeight float64, reportDate string, now time.Time) float64 {
	ageDays, ok := reportAgeDays(reportDate, now)
	if !ok {
		return 0.40
	}
	switch {
	case coveredWeight >= 65 && ageDays >= 0 && ageDays < 60:
		return 0.85
	case coveredWeight >= 50 && ageDays <= 120:
		return 0.65
	default:
		return 0.40
	}
}

func reportAgeDays(reportDate string, now time.Time) (int, bool) {
	if reportDate == "" {
		return 0, false
	}
	d, err := time.ParseInLocation("2006-01-02", reportDate, now.Location())
	if err != nil {
		return 0, false
	}
	return int(now.Sub(d).Hours() / 24), true
}

// Calibration is the rolling bias/sigma grading described in
// docs/00-DESIGN.md §4.3. It is intentionally pure so P4 can call it from
// either a scheduler or a test.
type Calibration struct {
	Samples int
	Bias    float64 // mean(est - actual), percent
	Sigma   float64 // population standard deviation, percent
	Grade   string  // A/B/C
}

// Calibrate computes the rolling calibration grade over the supplied
// (estimate, actual) pairs. Fewer than 5 samples is graded C: not enough
// evidence to trust a correction.
func Calibrate(est, actual []float64) Calibration {
	n := len(est)
	if len(actual) < n {
		n = len(actual)
	}
	if n == 0 {
		return Calibration{Grade: "C"}
	}
	var sum float64
	errs := make([]float64, n)
	for i := 0; i < n; i++ {
		errs[i] = est[i] - actual[i]
		sum += errs[i]
	}
	bias := sum / float64(n)
	var sq float64
	for _, e := range errs {
		d := e - bias
		sq += d * d
	}
	sigma := math.Sqrt(sq / float64(n))
	grade := "C"
	if n >= 5 && math.Abs(bias) < 0.15 && sigma < 0.30 {
		grade = "A"
	} else if n >= 5 && math.Abs(bias) < 0.30 {
		grade = "B"
	}
	return Calibration{Samples: n, Bias: bias, Sigma: sigma, Grade: grade}
}
