package api

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"strings"
	"time"

	"jijin/internal/collector"
	"jijin/internal/engine"
	"jijin/internal/llm"
	"jijin/internal/store"
)

// Notifier delivers a desktop notification. The desktop package implements
// it; a nil notifier keeps the API headless (tests, CLI probes).
type Notifier interface {
	Notify(title, body, fundCode string) error
}

// Advice returns the persisted decision layer without re-evaluating rules.
// The analysis page calls this on open; RefreshAdvice does the evaluation.
func (a *API) Advice(ctx context.Context) (AdviceBundle, error) {
	if err := a.ready(); err != nil {
		return AdviceBundle{}, err
	}
	return a.adviceBundle(ctx)
}

// RefreshAdvice evaluates R01-R08 against the current snapshot, replaces the
// open advice list, records de-duplicated alerts and pushes notifications.
func (a *API) RefreshAdvice(ctx context.Context) (AdviceBundle, error) {
	if err := a.ready(); err != nil {
		return AdviceBundle{}, err
	}
	a.adviceMu.Lock()
	defer a.adviceMu.Unlock()

	in, coverage, err := a.ruleInput(ctx)
	if err != nil {
		return AdviceBundle{}, err
	}
	rows := engine.EvaluateRules(in)
	items := make([]store.Advice, 0, len(rows))
	for _, r := range rows {
		items = append(items, store.Advice{
			Scope: r.Scope, Target: r.Target, Action: r.Action, Reason: r.Reason,
			Confidence: r.Confidence, RuleID: r.RuleID, Status: "new",
		})
	}
	batch := time.Now().Format(time.RFC3339)
	if err := a.store.ReplaceAdvice(ctx, items, batch); err != nil {
		return AdviceBundle{}, err
	}
	if err := a.store.SetSetting(ctx, "advice.batch", batch); err != nil {
		return AdviceBundle{}, err
	}
	if err := a.persistCoverage(ctx, coverage); err != nil {
		return AdviceBundle{}, err
	}
	a.raiseAlerts(ctx, rows)
	return a.adviceBundle(ctx)
}

// SetAdviceStatus moves one advice row between new/accepted/dismissed.
func (a *API) SetAdviceStatus(ctx context.Context, id int64, status string) error {
	if err := a.ready(); err != nil {
		return err
	}
	return a.store.SetAdviceStatus(ctx, id, status)
}

// MarkAlertRead timestamps one alert as read.
func (a *API) MarkAlertRead(ctx context.Context, id int64) error {
	if err := a.ready(); err != nil {
		return err
	}
	return a.store.MarkAlertRead(ctx, id)
}

// AddJournal records a decision before its outcome is known.
func (a *API) AddJournal(ctx context.Context, in JournalInput) (JournalEntry, error) {
	if err := a.ready(); err != nil {
		return JournalEntry{}, err
	}
	if strings.TrimSpace(in.Action) == "" {
		return JournalEntry{}, fmt.Errorf("api: 决策动作不能为空")
	}
	j, err := a.store.AddJournal(ctx, store.Journal{
		Date: in.Date, Action: in.Action, Reason: in.Reason,
		Expected: in.Expected, ReviewDate: in.ReviewDate,
	})
	if err != nil {
		return JournalEntry{}, err
	}
	return journalEntry(j), nil
}

// Journal lists decision-log entries, newest first.
func (a *API) Journal(ctx context.Context, limit int) ([]JournalEntry, error) {
	if err := a.ready(); err != nil {
		return nil, err
	}
	rows, err := a.store.ListJournal(ctx, limit)
	if err != nil {
		return nil, err
	}
	out := make([]JournalEntry, 0, len(rows))
	for _, j := range rows {
		out = append(out, journalEntry(j))
	}
	return out, nil
}

// UpdateJournalReview closes the loop on a journal entry.
func (a *API) UpdateJournalReview(ctx context.Context, in JournalReviewInput) error {
	if err := a.ready(); err != nil {
		return err
	}
	if in.ID == 0 {
		return fmt.Errorf("api: 缺少日志 ID")
	}
	return a.store.UpdateJournalReview(ctx, in.ID, in.Actual, in.Verdict)
}

func (a *API) adviceBundle(ctx context.Context) (AdviceBundle, error) {
	advs, err := a.store.ListAdvice(ctx, 100)
	if err != nil {
		return AdviceBundle{}, err
	}
	alerts, err := a.store.ListAlerts(ctx, 50)
	if err != nil {
		return AdviceBundle{}, err
	}
	journal, err := a.store.ListJournal(ctx, 100)
	if err != nil {
		return AdviceBundle{}, err
	}
	b := AdviceBundle{
		Advice:     make([]AdviceItem, 0, len(advs)),
		Alerts:     make([]AlertItem, 0, len(alerts)),
		Journal:    make([]JournalEntry, 0, len(journal)),
		Thresholds: riskThresholds(a.thresholds(ctx)),
		Coverage:   a.loadCoverage(ctx),
		UpdatedAt:  time.Now().Format(time.RFC3339),
	}
	names := a.fundNames(ctx)
	// Only the newest evaluation batch is "current advice"; accepted and
	// dismissed rows from earlier batches stay in the table as history but
	// must not reappear as duplicate cards.
	latestBatch, _, _ := a.store.GetSetting(ctx, "advice.batch")
	if latestBatch == "" && len(advs) > 0 {
		latestBatch = advs[0].CreatedAt
	}
	for _, v := range advs {
		if v.CreatedAt != latestBatch {
			continue
		}
		name := names[v.Target]
		if name == "" {
			name = v.Target
		}
		b.Advice = append(b.Advice, AdviceItem{
			ID: v.ID, RuleID: v.RuleID, Level: adviceLevel(v.RuleID), Scope: v.Scope,
			Target: v.Target, TargetName: name, Action: v.Action, Reason: v.Reason,
			Confidence: v.Confidence, Status: v.Status, CreatedAt: v.CreatedAt,
		})
	}
	for _, v := range alerts {
		b.Alerts = append(b.Alerts, AlertItem{
			ID: v.ID, Type: v.Type, Level: v.Level, Title: v.Title, Payload: v.Payload,
			TriggeredAt: v.TriggeredAt, ReadAt: v.ReadAt, Read: v.ReadAt != "",
		})
	}
	for _, v := range journal {
		b.Journal = append(b.Journal, journalEntry(v))
	}
	return b, nil
}

func journalEntry(j store.Journal) JournalEntry {
	today := time.Now().Format("2006-01-02")
	due := j.Actual == "" && j.ReviewDate != "" && j.ReviewDate <= today
	return JournalEntry{
		ID: j.ID, Date: j.Date, Action: j.Action, Reason: j.Reason,
		Expected: j.Expected, ReviewDate: j.ReviewDate, Actual: j.Actual,
		Verdict: j.Verdict, Due: due,
	}
}

// ruleInput assembles the pure engine input. Every field is filled from the
// same accounting snapshot the dashboard shows, so an advice row can always
// be explained by numbers the user can see.
func (a *API) ruleInput(ctx context.Context) (engine.RuleInput, AdviceCoverage, error) {
	snap, err := a.Snapshot(ctx)
	if err != nil {
		return engine.RuleInput{}, AdviceCoverage{}, err
	}
	cov := AdviceCoverage{Missing: []string{}}
	funds, err := a.store.ListFunds(ctx)
	if err != nil {
		return engine.RuleInput{}, cov, err
	}
	fundMap := make(map[string]store.Fund, len(funds))
	for _, f := range funds {
		fundMap[f.Code] = f
	}
	in := engine.RuleInput{Thresholds: a.thresholds(ctx)}
	for _, row := range snap.Positions {
		p := engine.RulePosition{
			FundCode: row.FundCode, FundName: row.FundName,
			Weight: row.Weight, MarketValue: row.MarketValue,
		}
		if f, ok := fundMap[row.FundCode]; ok {
			p.FundType, p.Scale = f.Type, f.Scale
		}
		navs, err := a.store.NavHistory(ctx, row.FundCode, 252)
		if err != nil {
			return in, cov, err
		}
		if dd, ok := navDrawdown(navs); ok {
			p.DrawdownPct, p.HasDrawdown = dd, true
			cov.Drawdown++
		}
		if pct, ok := navPercentile(navs); ok {
			p.NavPercentile, p.HasPercentile = pct, true
			cov.Percentile++
		}
		in.Positions = append(in.Positions, p)
	}
	weights := make(map[string]float64, len(snap.Positions))
	for _, row := range snap.Positions {
		weights[row.FundCode] = row.Weight
	}
	exposures, industryCoverage := a.fundIndustryExposures(ctx, snap.Positions)
	cov.Industry = industryCoverage
	in.Industries = engine.PortfolioIndustry(weights, exposures)

	held := make(map[string]bool, len(snap.Positions))
	for _, row := range snap.Positions {
		held[row.FundCode] = true
	}
	newsRows, err := a.store.ListNews(ctx, store.NewsQuery{Limit: 200})
	if err != nil {
		return in, cov, err
	}
	for _, n := range newsRows {
		if n.Analysis == nil {
			continue
		}
		cov.News++
		var affected []llm.AffectedFund
		if err := json.Unmarshal([]byte(n.Analysis.AffectedFunds), &affected); err != nil {
			continue
		}
		var codes []string
		for _, f := range affected {
			if held[f.FundCode] {
				codes = append(codes, f.FundCode)
			}
		}
		if len(codes) == 0 {
			continue
		}
		in.News = append(in.News, engine.RuleNews{
			ID: n.ID, Title: n.Title, Sentiment: n.Analysis.Sentiment,
			Strength: n.Analysis.Strength, Confidence: n.Analysis.Confidence, FundCodes: codes,
		})
	}
	cov.Missing = append(cov.Missing,
		"基金经理变更历史未采集，R06 本轮仅按规模判定",
		"申购/赎回状态未采集，R07 本轮未启用",
	)
	return in, cov, nil
}

// fundIndustryExposures builds each fund's look-through industry weights from
// its disclosed top-ten holdings and push2 f100. Coverage is the share of
// portfolio market value whose holdings resolved to an industry.
func (a *API) fundIndustryExposures(ctx context.Context, rows []PositionSnapshot) (map[string][]engine.IndustryExposure, float64) {
	holdingsByFund := make(map[string][]store.Holding, len(rows))
	stockSet := make(map[string]bool)
	totalValue := 0.0
	for _, row := range rows {
		totalValue += row.MarketValue
		hs, _, err := a.store.GetHoldings(ctx, row.FundCode)
		if err != nil || len(hs) == 0 {
			continue
		}
		holdingsByFund[row.FundCode] = hs
		for _, h := range hs {
			if len(h.StockCode) == 6 {
				stockSet[h.StockCode] = true
			}
		}
	}
	codes := make([]string, 0, len(stockSet))
	for code := range stockSet {
		codes = append(codes, code)
	}
	industries := a.stockIndustries(ctx, codes)
	out := make(map[string][]engine.IndustryExposure, len(holdingsByFund))
	coveredValue := 0.0
	for _, row := range rows {
		hs := holdingsByFund[row.FundCode]
		sum := map[string]float64{}
		for _, h := range hs {
			industry := industries[h.StockCode]
			if industry == "" {
				continue
			}
			sum[industry] += h.Weight
		}
		if len(sum) == 0 {
			continue
		}
		coveredValue += row.MarketValue
		exposures := make([]engine.IndustryExposure, 0, len(sum))
		for industry, weight := range sum {
			exposures = append(exposures, engine.IndustryExposure{Industry: industry, Weight: weight})
		}
		out[row.FundCode] = exposures
	}
	if totalValue <= 0 {
		return out, 0
	}
	return out, math.Round(coveredValue/totalValue*1000) / 10
}

// stockIndustries caches the stock -> industry map for six hours: industry
// membership changes rarely and the look-through runs on every refresh.
func (a *API) stockIndustries(ctx context.Context, codes []string) map[string]string {
	if len(codes) == 0 {
		return map[string]string{}
	}
	a.industryMu.Lock()
	defer a.industryMu.Unlock()
	if a.industryCache != nil && time.Since(a.industryAt) < 6*time.Hour {
		complete := true
		for _, code := range codes {
			if a.industryCache[code] == "" {
				complete = false
				break
			}
		}
		if complete {
			return a.industryCache
		}
	}
	fetched, err := collector.FetchStockIndustries(ctx, a.client, codes)
	if err != nil || len(fetched) == 0 {
		if a.industryCache != nil {
			return a.industryCache
		}
		return map[string]string{}
	}
	a.industryCache = fetched
	a.industryAt = time.Now()
	return fetched
}

func (a *API) raiseAlerts(ctx context.Context, rows []engine.RuleAdvice) {
	since := time.Now().Add(-6 * time.Hour).Format(time.RFC3339)
	for _, r := range rows {
		if r.Level == "info" {
			continue
		}
		title := alertTitle(r)
		recent, err := a.store.RecentAlert(ctx, title, since)
		if err != nil || recent {
			continue
		}
		payload, _ := json.Marshal(r)
		if _, err := a.store.AddAlert(ctx, store.Alert{
			Type: r.RuleID, Level: r.Level, Title: title, Payload: string(payload),
		}); err != nil {
			continue
		}
		if a.notifier != nil {
			_ = a.notifier.Notify(title, r.Reason, r.Target)
		}
	}
}

func alertTitle(r engine.RuleAdvice) string {
	target := r.Target
	if target == "portfolio" {
		target = "组合"
	}
	return fmt.Sprintf("%s · %s %s", r.RuleID, target, r.Action)
}

func (a *API) persistCoverage(ctx context.Context, c AdviceCoverage) error {
	if c.Missing == nil {
		c.Missing = []string{}
	}
	raw, err := json.Marshal(c)
	if err != nil {
		return err
	}
	if err := a.store.SetSetting(ctx, "advice.coverage", string(raw)); err != nil {
		return err
	}
	return a.store.SetSetting(ctx, "advice.updatedAt", time.Now().Format(time.RFC3339))
}

func (a *API) loadCoverage(ctx context.Context) AdviceCoverage {
	out := AdviceCoverage{Missing: []string{}}
	raw, ok, err := a.store.GetSetting(ctx, "advice.coverage")
	if err != nil || !ok {
		return out
	}
	if err := json.Unmarshal([]byte(raw), &out); err != nil {
		return AdviceCoverage{Missing: []string{}}
	}
	if out.Missing == nil {
		out.Missing = []string{}
	}
	return out
}

func (a *API) thresholds(ctx context.Context) engine.RuleThresholds {
	t := engine.DefaultThresholds()
	read := func(key string, dst *float64) {
		if raw, ok, err := a.store.GetSetting(ctx, key); err == nil && ok {
			var v float64
			if _, err := fmt.Sscanf(raw, "%f", &v); err == nil && v > 0 {
				*dst = v
			}
		}
	}
	read("risk.maxFundWeight", &t.MaxFundWeight)
	read("risk.maxIndustryWeight", &t.MaxIndustryWeight)
	read("risk.maxPortfolioDrawdown", &t.MaxPortfolioDrawdown)
	read("risk.indexLowPercentile", &t.IndexLowPercentile)
	read("risk.indexHighPercentile", &t.IndexHighPercentile)
	read("risk.minFundScale", &t.MinFundScale)
	if raw, ok, err := a.store.GetSetting(ctx, "risk.newsStrength"); err == nil && ok {
		var v int
		if _, err := fmt.Sscanf(raw, "%d", &v); err == nil && v > 0 {
			t.NewsStrength = v
		}
	}
	return t
}

// RiskThresholds returns the limits currently in force for the settings view.
func (a *API) RiskThresholds(ctx context.Context) (RiskThresholds, error) {
	if err := a.ready(); err != nil {
		return RiskThresholds{}, err
	}
	return riskThresholds(a.thresholds(ctx)), nil
}

func riskThresholds(t engine.RuleThresholds) RiskThresholds {
	return RiskThresholds{
		MaxFundWeight: t.MaxFundWeight, MaxIndustryWeight: t.MaxIndustryWeight,
		MaxPortfolioDrawdown: t.MaxPortfolioDrawdown,
		IndexLowPercentile:   t.IndexLowPercentile, IndexHighPercentile: t.IndexHighPercentile,
		NewsStrength: t.NewsStrength, MinFundScale: t.MinFundScale,
	}
}

func (a *API) fundNames(ctx context.Context) map[string]string {
	out := map[string]string{}
	funds, err := a.store.ListFunds(ctx)
	if err != nil {
		return out
	}
	for _, f := range funds {
		out[f.Code] = f.Name
	}
	return out
}

// adviceLevel maps a rule ID back to its severity for stored rows, which do
// not carry a level column.
func adviceLevel(ruleID string) string {
	switch ruleID {
	case "R03", "R07":
		return "risk"
	case "R04", "R05":
		return "info"
	default:
		return "warn"
	}
}

// navDrawdown returns the drawdown from the highest NAV in the window to the
// latest NAV, in percent. Fewer than 20 points is not a meaningful window.
func navDrawdown(navs []store.Nav) (float64, bool) {
	if len(navs) < 20 {
		return 0, false
	}
	latest := navs[0].Nav
	high := 0.0
	for _, n := range navs {
		if n.Nav > high {
			high = n.Nav
		}
	}
	if high <= 0 || latest <= 0 {
		return 0, false
	}
	return (high - latest) / high * 100, true
}

// navPercentile returns the latest NAV's percentile within the window,
// 0-100. A flat series reads as the middle rather than a misleading zero.
func navPercentile(navs []store.Nav) (float64, bool) {
	if len(navs) < 20 {
		return 0, false
	}
	latest := navs[0].Nav
	if latest <= 0 {
		return 0, false
	}
	below, equal := 0, 0
	for _, n := range navs {
		switch {
		case n.Nav < latest:
			below++
		case n.Nav == latest:
			equal++
		}
	}
	// Mid-rank ties so a flat series reads near 50 instead of a misleading 0.
	rank := float64(below) + float64(equal-1)/2
	return rank / float64(len(navs)-1) * 100, true
}
