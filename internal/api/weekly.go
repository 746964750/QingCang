package api

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"jijin/internal/engine"
	"jijin/internal/store"
)

// WeeklyResult is the copyable weekly review plus when it was generated.
type WeeklyResult struct {
	Report      engine.WeeklyReport `json:"report"`
	GeneratedAt string              `json:"generatedAt"`
	Stored      bool                `json:"stored"`
}

// Weekly returns the last generated review. It computes one on first use so
// the page is never empty.
func (a *API) Weekly(ctx context.Context) (WeeklyResult, error) {
	if err := a.ready(); err != nil {
		return WeeklyResult{}, err
	}
	if raw, ok, err := a.store.GetSetting(ctx, "weekly.last"); err == nil && ok {
		var out WeeklyResult
		if err := json.Unmarshal([]byte(raw), &out); err == nil && out.Report.EndDate != "" {
			out.Stored = true
			return out, nil
		}
	}
	return a.GenerateWeekly(ctx)
}

// GenerateWeekly rebuilds the review from official NAVs, the ledger and the
// decision log, then persists it as weekly.last.
func (a *API) GenerateWeekly(ctx context.Context) (WeeklyResult, error) {
	if err := a.ready(); err != nil {
		return WeeklyResult{}, err
	}
	report, err := a.buildWeekly(ctx)
	if err != nil {
		return WeeklyResult{}, err
	}
	out := WeeklyResult{Report: report, GeneratedAt: time.Now().Format(time.RFC3339)}
	raw, err := json.Marshal(out)
	if err != nil {
		return WeeklyResult{}, err
	}
	if err := a.store.SetSetting(ctx, "weekly.last", string(raw)); err != nil {
		return WeeklyResult{}, err
	}
	return out, nil
}

func (a *API) buildWeekly(ctx context.Context) (engine.WeeklyReport, error) {
	snap, err := a.Snapshot(ctx)
	if err != nil {
		return engine.WeeklyReport{}, err
	}
	end := time.Now()
	start := end.AddDate(0, 0, -6)
	startDate, endDate := start.Format("2006-01-02"), end.Format("2006-01-02")
	in := engine.WeeklyInput{StartDate: startDate, EndDate: endDate}
	for _, row := range snap.Positions {
		txns, err := a.store.ListTxns(ctx, row.ID)
		if err != nil {
			return engine.WeeklyReport{}, err
		}
		startShares := row.Shares
		for _, t := range txns {
			if t.Date <= startDate || t.Date > endDate {
				continue
			}
			switch t.Type {
			case "buy", "bonus":
				startShares -= t.Shares
			case "sell":
				startShares += t.Shares
			}
			if t.Type == "buy" {
				in.TradeCount++
				in.BuyAmount += t.Amount + t.Fee
			}
			if t.Type == "sell" {
				in.TradeCount++
				in.SellAmount += t.Amount - t.Fee
			}
		}
		h := engine.WeeklyHolding{
			FundCode: row.FundCode, FundName: row.FundName,
			EndValue: row.MarketValue, NetFlow: 0,
		}
		navs, err := a.store.NavHistory(ctx, row.FundCode, 60)
		if err != nil {
			return engine.WeeklyReport{}, err
		}
		if nav, ok := navOnOrBefore(navs, startDate); ok && nav.Nav > 0 && startShares > 0 && row.Nav > 0 {
			h.StartValue = startShares * nav.Nav
			h.ReturnPct = (row.Nav/nav.Nav - 1) * 100
		}
		for _, t := range txns {
			if t.Date <= startDate || t.Date > endDate {
				continue
			}
			if t.Type == "buy" {
				h.NetFlow += t.Amount + t.Fee
			}
			if t.Type == "sell" {
				h.NetFlow -= t.Amount - t.Fee
			}
		}
		in.Holdings = append(in.Holdings, h)
	}
	advice, err := a.store.ListAdvice(ctx, 200)
	if err != nil {
		return engine.WeeklyReport{}, err
	}
	for _, adv := range advice {
		in.AdviceCount++
		if adv.Status == "accepted" {
			in.AdviceAccepted++
		}
	}
	journal, err := a.store.ListJournal(ctx, 200)
	if err != nil {
		return engine.WeeklyReport{}, err
	}
	today := end.Format("2006-01-02")
	for _, j := range journal {
		if j.Actual == "" && j.ReviewDate != "" && j.ReviewDate <= today {
			in.JournalDue++
		}
	}
	news, err := a.store.ListNews(ctx, store.NewsQuery{Limit: 200})
	if err != nil {
		return engine.WeeklyReport{}, err
	}
	for _, n := range news {
		if n.PublishedAt >= startDate {
			in.NewsCount++
		}
	}
	return engine.BuildWeekly(in), nil
}

// navOnOrBefore picks the newest NAV row not later than date. NavHistory is
// newest-first, so the first match is the right one.
func navOnOrBefore(navs []store.Nav, date string) (store.Nav, bool) {
	for _, n := range navs {
		if n.Date != "" && n.Date <= date {
			return n, true
		}
	}
	return store.Nav{}, false
}

// WeeklyToText is kept for the copy button: it returns the markdown body and
// fails loudly if the stored report is empty.
func (a *API) WeeklyToText(ctx context.Context) (string, error) {
	res, err := a.Weekly(ctx)
	if err != nil {
		return "", err
	}
	if res.Report.Text == "" {
		return "", fmt.Errorf("api: 周报为空")
	}
	return res.Report.Text, nil
}
