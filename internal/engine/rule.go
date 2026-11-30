package engine

import (
	"fmt"
	"sort"
	"strings"
)

// RuleThresholds are the user-tunable limits used by the decision rules.
// Zero values fall back to DefaultThresholds so callers can pass a partial
// settings snapshot without accidentally disabling every rule.
type RuleThresholds struct {
	MaxFundWeight        float64
	MaxIndustryWeight    float64
	MaxPortfolioDrawdown float64
	IndexLowPercentile   float64
	IndexHighPercentile  float64
	NewsStrength         int
	MinFundScale         float64
}

// DefaultThresholds returns the documented P3 defaults. They are deliberately
// conservative for a five-fund personal portfolio and are persisted in
// settings under risk.* keys.
func DefaultThresholds() RuleThresholds {
	return RuleThresholds{
		MaxFundWeight:        40,
		MaxIndustryWeight:    35,
		MaxPortfolioDrawdown: 10,
		IndexLowPercentile:   20,
		IndexHighPercentile:  80,
		NewsStrength:         4,
		MinFundScale:         0.5,
	}
}

func (t RuleThresholds) normalized() RuleThresholds {
	d := DefaultThresholds()
	if t.MaxFundWeight <= 0 {
		t.MaxFundWeight = d.MaxFundWeight
	}
	if t.MaxIndustryWeight <= 0 {
		t.MaxIndustryWeight = d.MaxIndustryWeight
	}
	if t.MaxPortfolioDrawdown <= 0 {
		t.MaxPortfolioDrawdown = d.MaxPortfolioDrawdown
	}
	if t.IndexLowPercentile <= 0 {
		t.IndexLowPercentile = d.IndexLowPercentile
	}
	if t.IndexHighPercentile <= 0 {
		t.IndexHighPercentile = d.IndexHighPercentile
	}
	if t.NewsStrength <= 0 {
		t.NewsStrength = d.NewsStrength
	}
	if t.MinFundScale <= 0 {
		t.MinFundScale = d.MinFundScale
	}
	return t
}

// RulePosition is the slice of a position that the pure rules need. The API
// layer fills DrawdownPct/Percentile from NAV history; tests can feed values
// directly.
type RulePosition struct {
	FundCode       string
	FundName       string
	FundType       string
	Weight         float64
	MarketValue    float64
	DrawdownPct    float64
	HasDrawdown    bool
	NavPercentile  float64
	HasPercentile  bool
	Scale          float64
	ManagerChanged bool
	PurchaseStatus string
}

// RuleNews is one analysed news item relevant to the portfolio.
type RuleNews struct {
	ID         int64
	Title      string
	Sentiment  string
	Strength   int
	Confidence float64
	FundCodes  []string
}

// RuleInput is the complete pure input for EvaluateRules.
type RuleInput struct {
	Positions  []RulePosition
	Industries []IndustryExposure
	News       []RuleNews
	Thresholds RuleThresholds
}

// RuleAdvice is one explainable suggestion. RuleID makes every row traceable
// back to its rule; Level is risk/warn/info and Scope is portfolio/position.
type RuleAdvice struct {
	RuleID     string  `json:"ruleId"`
	Level      string  `json:"level"`
	Scope      string  `json:"scope"`
	Target     string  `json:"target"`
	Action     string  `json:"action"`
	Reason     string  `json:"reason"`
	Confidence float64 `json:"confidence"`
}

// EvaluateRules applies R01-R08. It is a pure function: no clock, network or
// database access. Rows are sorted by severity and rule ID so the UI and the
// notification layer see a stable order.
func EvaluateRules(in RuleInput) []RuleAdvice {
	t := in.Thresholds.normalized()
	var out []RuleAdvice

	for _, p := range in.Positions {
		name := p.FundName
		if name == "" {
			name = p.FundCode
		}
		// R01: single-fund concentration.
		if p.Weight > t.MaxFundWeight {
			out = append(out, RuleAdvice{
				RuleID: "R01", Level: "warn", Scope: "position", Target: p.FundCode,
				Action:     fmt.Sprintf("将单只基金仓位降至 %.0f%% 以下", t.MaxFundWeight),
				Reason:     fmt.Sprintf("%s 当前占比 %.1f%%，超过单只上限 %.0f%%。", name, p.Weight, t.MaxFundWeight),
				Confidence: 0.95,
			})
		}
		// R06: fund scale / manager change.
		if p.ManagerChanged {
			out = append(out, RuleAdvice{
				RuleID: "R06", Level: "warn", Scope: "position", Target: p.FundCode,
				Action:     "核查基金经理变更后的策略一致性",
				Reason:     fmt.Sprintf("%s 的基金经理近期发生变更，历史业绩参考价值下降。", name),
				Confidence: 0.80,
			})
		} else if p.Scale > 0 && p.Scale < t.MinFundScale {
			out = append(out, RuleAdvice{
				RuleID: "R06", Level: "warn", Scope: "position", Target: p.FundCode,
				Action:     "关注清盘与流动性风险",
				Reason:     fmt.Sprintf("%s 规模约 %.2f 亿元，低于 %.1f 亿元的安全线。", name, p.Scale, t.MinFundScale),
				Confidence: 0.85,
			})
		}
		// R07: purchase / redemption status.
		status := strings.TrimSpace(p.PurchaseStatus)
		if strings.Contains(status, "暂停") {
			out = append(out, RuleAdvice{
				RuleID: "R07", Level: "risk", Scope: "position", Target: p.FundCode,
				Action:     "暂停申购，无法按计划加仓",
				Reason:     fmt.Sprintf("%s 当前申购状态为「%s」。", name, status),
				Confidence: 0.90,
			})
		} else if strings.Contains(status, "限") {
			out = append(out, RuleAdvice{
				RuleID: "R07", Level: "warn", Scope: "position", Target: p.FundCode,
				Action:     "注意单日申购额度",
				Reason:     fmt.Sprintf("%s 当前申购状态为「%s」。", name, status),
				Confidence: 0.85,
			})
		}
		// R04/R05: index fund valuation percentile. Only index-like funds are
		// eligible; a percentile of zero is a valid low reading, so the
		// HasPercentile flag is required.
		if p.HasPercentile && isIndexLike(p.FundType) {
			switch {
			case p.NavPercentile <= t.IndexLowPercentile:
				out = append(out, RuleAdvice{
					RuleID: "R04", Level: "info", Scope: "position", Target: p.FundCode,
					Action:     "估值低位，可考虑分批布局",
					Reason:     fmt.Sprintf("%s 最新净值处于近一年 %.0f%% 分位，低于 %.0f%% 低位线。", name, p.NavPercentile, t.IndexLowPercentile),
					Confidence: 0.70,
				})
			case p.NavPercentile >= t.IndexHighPercentile:
				out = append(out, RuleAdvice{
					RuleID: "R05", Level: "info", Scope: "position", Target: p.FundCode,
					Action:     "不追高，可考虑分批止盈",
					Reason:     fmt.Sprintf("%s 最新净值处于近一年 %.0f%% 分位，高于 %.0f%% 高位线。", name, p.NavPercentile, t.IndexHighPercentile),
					Confidence: 0.70,
				})
			}
		}
	}

	// R02: industry concentration via the same piercing helper the dashboard
	// uses. The top industry is the only one that can breach the limit.
	if len(in.Industries) > 0 {
		top := in.Industries[0]
		if top.Weight > t.MaxIndustryWeight {
			out = append(out, RuleAdvice{
				RuleID: "R02", Level: "warn", Scope: "portfolio", Target: top.Industry,
				Action:     "控制行业暴露，降低单一行业权重",
				Reason:     fmt.Sprintf("行业「%s」穿透后占比 %.1f%%，超过上限 %.0f%%。", top.Industry, top.Weight, t.MaxIndustryWeight),
				Confidence: 0.85,
			})
		}
	}

	// R03: weighted portfolio drawdown estimate. It is explicitly labelled
	// as an estimate because the snapshot only carries each fund's latest NAV.
	if drawdown, ok := weightedDrawdown(in.Positions); ok && drawdown > t.MaxPortfolioDrawdown {
		out = append(out, RuleAdvice{
			RuleID: "R03", Level: "risk", Scope: "portfolio", Target: "portfolio",
			Action:     "检查仓位与止损纪律",
			Reason:     fmt.Sprintf("按持仓市值加权的回撤估计为 %.1f%%，超过 %.0f%% 预警线（估算值，以官方净值为准）。", drawdown, t.MaxPortfolioDrawdown),
			Confidence: 0.75,
		})
	}

	// R08: high-strength analysed news that touches a held fund.
	if len(in.News) > 0 {
		held := make(map[string]bool, len(in.Positions))
		for _, p := range in.Positions {
			held[p.FundCode] = true
		}
		for _, n := range in.News {
			if n.Strength < t.NewsStrength {
				continue
			}
			if n.Sentiment != "利好" && n.Sentiment != "利空" {
				continue
			}
			for _, code := range n.FundCodes {
				if !held[code] {
					continue
				}
				out = append(out, RuleAdvice{
					RuleID: "R08", Level: "warn", Scope: "position", Target: code,
					Action:     "复核相关新闻对持仓的影响",
					Reason:     fmt.Sprintf("强度 %d/5 的%s新闻《%s》命中持仓。", n.Strength, n.Sentiment, n.Title),
					Confidence: n.Confidence,
				})
			}
		}
	}

	sort.SliceStable(out, func(i, j int) bool {
		ri, rj := levelRank(out[i].Level), levelRank(out[j].Level)
		if ri != rj {
			return ri > rj
		}
		if out[i].RuleID != out[j].RuleID {
			return out[i].RuleID < out[j].RuleID
		}
		return out[i].Target < out[j].Target
	})
	return out
}

func weightedDrawdown(positions []RulePosition) (float64, bool) {
	total := 0.0
	weighted := 0.0
	for _, p := range positions {
		if !p.HasDrawdown {
			continue
		}
		base := p.MarketValue
		if base <= 0 {
			base = p.Weight
		}
		if base <= 0 {
			continue
		}
		total += base
		weighted += base * p.DrawdownPct
	}
	if total <= 0 {
		return 0, false
	}
	return weighted / total, true
}

func isIndexLike(fundType string) bool {
	t := strings.ToUpper(strings.TrimSpace(fundType))
	if strings.Contains(t, "指数") {
		return true
	}
	for _, token := range []string{"ETF", "LOF", "INDEX"} {
		if strings.Contains(t, token) {
			return true
		}
	}
	return false
}

func levelRank(level string) int {
	switch level {
	case "risk":
		return 3
	case "warn":
		return 2
	default:
		return 1
	}
}
