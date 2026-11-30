package engine

import (
	"fmt"
	"sort"
	"strings"
)

// WeeklyHolding is one fund's slice of the weekly review.
type WeeklyHolding struct {
	FundCode   string  `json:"fundCode"`
	FundName   string  `json:"fundName"`
	StartValue float64 `json:"startValue"`
	EndValue   float64 `json:"endValue"`
	NetFlow    float64 `json:"netFlow"`
	ReturnPct  float64 `json:"returnPct"`
}

// WeeklyInput is the pure input for one weekly review. Values are yuan and
// percent; the API layer fills them from official NAVs and the ledger.
type WeeklyInput struct {
	StartDate      string
	EndDate        string
	Holdings       []WeeklyHolding
	TradeCount     int
	BuyAmount      float64
	SellAmount     float64
	AdviceCount    int
	AdviceAccepted int
	JournalDue     int
	NewsCount      int
}

// WeeklyReport is the copyable weekly review.
type WeeklyReport struct {
	StartDate      string          `json:"startDate"`
	EndDate        string          `json:"endDate"`
	StartValue     float64         `json:"startValue"`
	EndValue       float64         `json:"endValue"`
	NetFlow        float64         `json:"netFlow"`
	PnL            float64         `json:"pnl"`
	ReturnPct      float64         `json:"returnPct"`
	NoActionPct    float64         `json:"noActionPct"`
	ExcessPct      float64         `json:"excessPct"`
	Holdings       []WeeklyHolding `json:"holdings"`
	TradeCount     int             `json:"tradeCount"`
	BuyAmount      float64         `json:"buyAmount"`
	SellAmount     float64         `json:"sellAmount"`
	AdviceCount    int             `json:"adviceCount"`
	AdviceAccepted int             `json:"adviceAccepted"`
	JournalDue     int             `json:"journalDue"`
	NewsCount      int             `json:"newsCount"`
	Text           string          `json:"text"`
}

// BuildWeekly computes the week's P&L against a buy-and-hold baseline and
// renders the copyable markdown. Return uses a modified-Dietz denominator so
// mid-week cash flows do not distort the percentage.
func BuildWeekly(in WeeklyInput) WeeklyReport {
	r := WeeklyReport{
		StartDate: in.StartDate, EndDate: in.EndDate,
		TradeCount: in.TradeCount, BuyAmount: in.BuyAmount, SellAmount: in.SellAmount,
		AdviceCount: in.AdviceCount, AdviceAccepted: in.AdviceAccepted,
		JournalDue: in.JournalDue, NewsCount: in.NewsCount,
		Holdings: append([]WeeklyHolding(nil), in.Holdings...),
	}
	startTotal, endTotal, flow, weightedBase := 0.0, 0.0, 0.0, 0.0
	for _, h := range in.Holdings {
		startTotal += h.StartValue
		endTotal += h.EndValue
		flow += h.NetFlow
		if h.StartValue > 0 {
			weightedBase += h.StartValue * h.ReturnPct
		}
	}
	r.StartValue, r.EndValue, r.NetFlow = startTotal, endTotal, flow
	r.PnL = endTotal - startTotal - flow
	denom := startTotal + flow/2
	if denom > 0 {
		r.ReturnPct = r.PnL / denom * 100
	}
	if startTotal > 0 {
		r.NoActionPct = weightedBase / startTotal
	}
	r.ExcessPct = r.ReturnPct - r.NoActionPct
	r.Text = weeklyText(r)
	return r
}

func weeklyText(r WeeklyReport) string {
	var b strings.Builder
	fmt.Fprintf(&b, "# 本周复盘 %s ~ %s\n\n", r.StartDate, r.EndDate)
	fmt.Fprintf(&b, "组合：¥%.2f → ¥%.2f\n", r.StartValue, r.EndValue)
	fmt.Fprintf(&b, "本周盈亏：%+.2f 元（%+.2f%%）\n", r.PnL, r.ReturnPct)
	fmt.Fprintf(&b, "不操作基准：%+.2f%%\n", r.NoActionPct)
	fmt.Fprintf(&b, "超额：%+.2f pct\n\n", r.ExcessPct)
	fmt.Fprintf(&b, "## 操作\n")
	fmt.Fprintf(&b, "共 %d 笔，买入 ¥%.2f，卖出 ¥%.2f，净流入 ¥%.2f\n\n", r.TradeCount, r.BuyAmount, r.SellAmount, r.NetFlow)
	if len(r.Holdings) > 0 {
		rows := append([]WeeklyHolding(nil), r.Holdings...)
		sort.SliceStable(rows, func(i, j int) bool { return rows[i].ReturnPct > rows[j].ReturnPct })
		fmt.Fprintf(&b, "## 持仓表现\n")
		for _, h := range rows {
			fmt.Fprintf(&b, "- %s（%s）：%+.2f%%，浮盈 %+.2f 元\n", h.FundName, h.FundCode, h.ReturnPct, h.EndValue-h.StartValue-h.NetFlow)
		}
		b.WriteString("\n")
	}
	fmt.Fprintf(&b, "## 提醒与复盘\n")
	fmt.Fprintf(&b, "建议 %d 条，接受 %d 条；待复盘日志 %d 条；本周新闻 %d 条\n", r.AdviceCount, r.AdviceAccepted, r.JournalDue, r.NewsCount)
	return b.String()
}
