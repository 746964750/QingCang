package engine

import (
	"math"
	"sort"
)

// AttributionInput is one fund's contribution ingredients. PrevValue is the
// previous trading day's market value (shares × previous NAV); using it
// instead of today's value makes Σ contribution equal the portfolio return.
type AttributionInput struct {
	FundCode   string
	FundName   string
	PrevValue  float64
	Return     float64 // percent, official NAV daily return
	HasReturn  bool
	CurrentVal float64
}

// AttributionItem is one row of the close attribution card.
type AttributionItem struct {
	FundCode     string  `json:"fundCode"`
	FundName     string  `json:"fundName"`
	Value        float64 `json:"value"`
	Weight       float64 `json:"weight"`       // percent of previous portfolio
	Return       float64 `json:"return"`       // percent
	Contribution float64 `json:"contribution"` // percentage points
	IsTop        bool    `json:"isTop"`
}

// AttributionResult is the complete card. TotalReturn is Σ contribution.
// Coverage is the share of previous value that had an official NAV return.
type AttributionResult struct {
	Rows        []AttributionItem
	TotalReturn float64
	Coverage    float64
	CoverageOK  bool
	TopPositive []string
	TopNegative []string
	Note        string
}

// BuildAttribution computes contribution_j = (value_j / total_value) × ret_j
// from docs/00-DESIGN.md §4.2. Rows are sorted by contribution descending.
// When coverage is below 30% it refuses to present a full decomposition and
// returns Note "数据不足，无法归因".
func BuildAttribution(input []AttributionInput) AttributionResult {
	var totalPrev float64
	for _, in := range input {
		if in.PrevValue > 0 {
			totalPrev += in.PrevValue
		}
	}
	res := AttributionResult{CoverageOK: true}
	if totalPrev <= 0 {
		res.CoverageOK = false
		res.Note = "数据不足，无法归因"
		return res
	}

	rows := make([]AttributionItem, 0, len(input))
	var coveredValue float64
	for _, in := range input {
		if in.PrevValue <= 0 {
			continue
		}
		weight := in.PrevValue / totalPrev * 100
		row := AttributionItem{
			FundCode: in.FundCode,
			FundName: in.FundName,
			Value:    in.CurrentVal,
			Weight:   weight,
		}
		if in.HasReturn {
			row.Return = in.Return
			row.Contribution = weight / 100 * in.Return
			coveredValue += in.PrevValue
			res.TotalReturn += row.Contribution
		}
		rows = append(rows, row)
	}
	res.Coverage = coveredValue / totalPrev * 100
	if res.Coverage < 30 {
		res.CoverageOK = false
		res.Note = "数据不足，无法归因"
	}
	sort.SliceStable(rows, func(i, j int) bool {
		return rows[i].Contribution > rows[j].Contribution
	})

	positive := make([]AttributionItem, 0)
	negative := make([]AttributionItem, 0)
	for _, row := range rows {
		if row.Contribution > 0.0001 {
			positive = append(positive, row)
		}
		if row.Contribution < -0.0001 {
			negative = append(negative, row)
		}
	}
	sort.SliceStable(positive, func(i, j int) bool { return positive[i].Contribution > positive[j].Contribution })
	sort.SliceStable(negative, func(i, j int) bool { return negative[i].Contribution < negative[j].Contribution })
	for i := range positive {
		if i >= 3 {
			break
		}
		res.TopPositive = append(res.TopPositive, positive[i].FundCode)
	}
	for i := range negative {
		if i >= 3 {
			break
		}
		res.TopNegative = append(res.TopNegative, negative[i].FundCode)
	}
	// Mark top three absolute contributors for the UI's bold styling.
	for i := range rows {
		if i < 3 && math.Abs(rows[i].Contribution) > 0.0001 {
			rows[i].IsTop = true
		}
	}
	res.Rows = rows
	if len(rows) == 0 {
		res.CoverageOK = false
		res.Note = "暂无持仓，无法归因"
	}
	return res
}

// IndustryExposure is one fund's look-through industry weight.
type IndustryExposure struct {
	Industry string  `json:"industry"`
	Weight   float64 `json:"weight"` // percent of the fund's covered holdings
}

// PortfolioIndustry combines fund-level industry exposures weighted by the
// fund's share of the portfolio, as in docs/00-DESIGN.md §4.4.
func PortfolioIndustry(fundWeights map[string]float64, exposures map[string][]IndustryExposure) []IndustryExposure {
	sum := map[string]float64{}
	for code, fundWeight := range fundWeights {
		for _, e := range exposures[code] {
			sum[e.Industry] += fundWeight * e.Weight / 100
		}
	}
	out := make([]IndustryExposure, 0, len(sum))
	for industry, weight := range sum {
		out = append(out, IndustryExposure{Industry: industry, Weight: weight})
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Weight > out[j].Weight })
	return out
}
