// Package api exposes the Go services bound to the page.
package api

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/netproxy"

	"jijin/internal/collector"
	"jijin/internal/engine"
	"jijin/internal/store"
)

// API is the root service bound with mygo.Bind. Methods become typed
// functions in src/mygo.ts after `mygo generate`.
type API struct {
	version string
	store   *store.Store
	client  *http.Client

	mu          sync.Mutex
	lastRefresh time.Time
	newsMu      sync.Mutex

	notifier      Notifier
	adviceMu      sync.Mutex
	industryMu    sync.Mutex
	industryCache map[string]string
	industryAt    time.Time
}

// New returns the bound API service. Call Start from App.WhenReady. The
// optional notifier is the desktop shell; nil keeps the service headless.
func New(notifier ...Notifier) *API {
	a := &API{version: "0.1.0"}
	if len(notifier) > 0 {
		a.notifier = notifier[0]
	}
	return a
}

// Start opens the database and prepares the HTTP client. It must run in
// App.WhenReady because MyGo paths and the system proxy are only valid then.
func (a *API) Start(ctx context.Context) error {
	if a.store != nil {
		return nil
	}
	st, err := store.Open(ctx)
	if err != nil {
		return err
	}
	a.store = st
	if _, err := st.EnsureDefaultAccount(ctx); err != nil {
		return err
	}
	transport := netproxy.Transport()
	transport.TLSHandshakeTimeout = 15 * time.Second
	transport.ResponseHeaderTimeout = 25 * time.Second
	a.client = &http.Client{Transport: transport, Timeout: 45 * time.Second}
	a.startScheduler()
	go a.refreshCalibrationsQuiet(context.Background())
	return nil
}

// Close releases resources (called from App.OnBeforeQuit when available).
func (a *API) Close() error {
	if a.store != nil {
		return a.store.Close()
	}
	return nil
}

// Health is the first end-to-end binding probe: page -> Go -> page.
type Health struct {
	Status  string `json:"status"`
	Version string `json:"version"`
	Time    string `json:"time"`
}

// Health reports that the Go side is alive.
func (a *API) Health(ctx context.Context) (Health, error) {
	return Health{Status: "ok", Version: a.version, Time: time.Now().Format(time.RFC3339)}, nil
}

// Ping echoes a message; used by the S2 spike page.
func (a *API) Ping(message string) string {
	if message == "" {
		message = "pong"
	}
	return "pong: " + message
}

func (a *API) ready() error {
	if a.store == nil {
		return errors.New("api: store not started")
	}
	return nil
}

// Snapshot computes the dashboard read model from official NAVs and
// intraday estimates. Estimates never enter cost or realized P&L.
func (a *API) Snapshot(ctx context.Context) (Snapshot, error) {
	if err := a.ready(); err != nil {
		return Snapshot{}, err
	}
	ps, err := a.store.ListPositions(ctx)
	if err != nil {
		return Snapshot{}, err
	}
	codes := make([]string, 0, len(ps))
	for _, p := range ps {
		codes = append(codes, p.FundCode)
	}
	navs, err := a.store.LatestNav(ctx, codes)
	if err != nil {
		return Snapshot{}, err
	}
	ests, err := a.store.LatestEstimates(ctx, codes)
	if err != nil {
		return Snapshot{}, err
	}
	sectors, err := a.store.LatestSectorQuotes(ctx, 600)
	if err != nil {
		return Snapshot{}, err
	}
	snap := Snapshot{UpdatedAt: time.Now().Format(time.RFC3339), DataStatus: "ok"}
	snap.SectorHeat = make([]SectorSnapshot, 0, len(sectors))
	for _, s := range sectors {
		snap.SectorHeat = append(snap.SectorHeat, SectorSnapshot{Code: s.SectorCode, Name: s.Name, PctChg: s.PctChg})
	}
	if len(ps) == 0 {
		snap.DataStatus = "empty"
		snap.Positions = []PositionSnapshot{}
		snap.Attribution = []engine.AttributionItem{}
		return snap, nil
	}
	rows := make([]PositionSnapshot, 0, len(ps))
	for _, p := range ps {
		row := PositionSnapshot{
			ID: p.ID, FundCode: p.FundCode, FundName: p.FundName, Shares: p.Shares,
			CostAmount: p.CostAmount, AvgCost: p.AvgCost,
		}
		if n, ok := navs[p.FundCode]; ok {
			row.Nav, row.NavDate = n.Nav, n.Date
			row.MarketValue = p.Shares * n.Nav
			prev := n.Nav
			if n.DailyReturn != 0 {
				prev = n.Nav / (1 + n.DailyReturn/100)
			}
			row.DayReturn = n.DailyReturn
			row.DayPnL = p.Shares * (n.Nav - prev)
		}
		row.TotalPnL = row.MarketValue - p.CostAmount
		if p.CostAmount > 0 {
			row.TotalPct = row.TotalPnL / p.CostAmount * 100
		}
		if e, ok := ests[p.FundCode]; ok {
			row.Estimate = &EstimateInfo{EstNav: e.EstNav, EstReturn: e.EstReturn, Confidence: e.Confidence, TS: e.TS, Source: e.Source}
			if row.Nav > 0 && e.EstNav > 0 {
				row.EstPnL = p.Shares * (e.EstNav - row.Nav)
				row.EstPct = (e.EstNav/row.Nav - 1) * 100
			}
		}
		snap.TotalAsset += row.MarketValue
		snap.TotalCost += row.CostAmount
		snap.DayPnL += row.DayPnL
		snap.EstPnL += row.EstPnL
		rows = append(rows, row)
	}
	snap.TotalPnL = snap.TotalAsset - snap.TotalCost
	if snap.TotalCost > 0 {
		snap.TotalPct = snap.TotalPnL / snap.TotalCost * 100
	}
	if snap.TotalAsset > 0 {
		snap.EstPct = snap.EstPnL / snap.TotalAsset * 100
	}
	if prevAsset := snap.TotalAsset - snap.DayPnL; prevAsset > 0 {
		snap.DayPct = snap.DayPnL / prevAsset * 100
	}
	for i := range rows {
		if snap.TotalAsset > 0 {
			rows[i].Weight = rows[i].MarketValue / snap.TotalAsset * 100
		}
	}
	sort.SliceStable(rows, func(i, j int) bool { return rows[i].MarketValue > rows[j].MarketValue })
	snap.Positions = rows
	snap.DataStatus = dataStatus(rows)

	inputs := make([]engine.AttributionInput, 0, len(rows))
	for _, row := range rows {
		prevValue := row.MarketValue
		if row.DayReturn != 0 {
			prevValue = row.MarketValue / (1 + row.DayReturn/100)
		}
		inputs = append(inputs, engine.AttributionInput{
			FundCode: row.FundCode, FundName: row.FundName,
			PrevValue: prevValue, Return: row.DayReturn,
			HasReturn:  row.NavDate != "" && row.Nav > 0,
			CurrentVal: row.MarketValue,
		})
	}
	attribution := engine.BuildAttribution(inputs)
	snap.Attribution = attribution.Rows
	snap.AttributionCoverage = attribution.Coverage
	snap.AttributionOK = attribution.CoverageOK
	snap.AttributionNote = attribution.Note
	return snap, nil
}

// EstPnL and EstPct are aggregate estimate fields kept on Snapshot for the
// dashboard's "≈" row. They are informational only.
func (s *Snapshot) addEstimateTotals() {}

func dataStatus(rows []PositionSnapshot) string {
	if len(rows) == 0 {
		return "empty"
	}
	for _, r := range rows {
		if r.Nav == 0 {
			return "missing_nav"
		}
	}
	return "ok"
}

// Positions returns every position snapshot with current NAV.
func (a *API) Positions(ctx context.Context) ([]PositionSnapshot, error) {
	snap, err := a.Snapshot(ctx)
	if err != nil {
		return nil, err
	}
	return snap.Positions, nil
}

// Position returns one fund's detail by fund code.
func (a *API) Position(ctx context.Context, code string) (PositionDetail, error) {
	if err := a.ready(); err != nil {
		return PositionDetail{}, err
	}
	ps, err := a.store.ListPositions(ctx)
	if err != nil {
		return PositionDetail{}, err
	}
	var target *store.Position
	for i := range ps {
		if ps[i].FundCode == code {
			target = &ps[i]
			break
		}
	}
	if target == nil {
		return PositionDetail{}, fmt.Errorf("api: position %s not found", code)
	}
	snap, err := a.Snapshot(ctx)
	if err != nil {
		return PositionDetail{}, err
	}
	detail := PositionDetail{}
	for _, row := range snap.Positions {
		if row.FundCode == code {
			detail.Position = row
			break
		}
	}
	txns, err := a.store.ListTxns(ctx, target.ID)
	if err != nil {
		return PositionDetail{}, err
	}
	detail.Txns = make([]TxnRow, 0, len(txns))
	for _, t := range txns {
		detail.Txns = append(detail.Txns, TxnRow{ID: t.ID, Type: t.Type, Date: t.Date, Shares: t.Shares, Price: t.Price, Amount: t.Amount, Fee: t.Fee, Note: t.Note})
	}
	navs, err := a.store.NavHistory(ctx, code, 250)
	if err != nil {
		return PositionDetail{}, err
	}
	for i := len(navs) - 1; i >= 0; i-- {
		detail.Navs = append(detail.Navs, NavPoint{Date: navs[i].Date, Nav: navs[i].Nav, DailyReturn: navs[i].DailyReturn})
	}
	holdings, report, err := a.store.GetHoldings(ctx, code)
	if err != nil {
		return PositionDetail{}, err
	}
	detail.Report = report
	for _, h := range holdings {
		detail.Holdings = append(detail.Holdings, HoldingRow{StockCode: h.StockCode, StockName: h.StockName, Weight: h.Weight})
	}
	return detail, nil
}

// CreatePosition adds a fund to the default account and fetches its data.
func (a *API) CreatePosition(ctx context.Context, in CreatePositionInput) (PositionSnapshot, error) {
	if err := a.ready(); err != nil {
		return PositionSnapshot{}, err
	}
	code := strings.TrimSpace(in.FundCode)
	if code == "" {
		return PositionSnapshot{}, errors.New("api: fund code is required")
	}
	acct, err := a.store.EnsureDefaultAccount(ctx)
	if err != nil {
		return PositionSnapshot{}, err
	}
	if _, err := a.store.EnsurePosition(ctx, acct.ID, code, in.Note); err != nil {
		return PositionSnapshot{}, err
	}
	_, _ = a.RefreshFund(ctx, code)
	snap, err := a.Snapshot(ctx)
	if err != nil {
		return PositionSnapshot{}, err
	}
	for _, p := range snap.Positions {
		if p.FundCode == code {
			return p, nil
		}
	}
	return PositionSnapshot{}, nil
}

// DeletePosition removes a position and its ledger.
func (a *API) DeletePosition(ctx context.Context, id int64) error {
	if err := a.ready(); err != nil {
		return err
	}
	return a.store.DeletePosition(ctx, id)
}

// AddTxn records a buy/sell/dividend/bonus and recomputes the position.
func (a *API) AddTxn(ctx context.Context, in AddTxnInput) (PositionSnapshot, error) {
	if err := a.ready(); err != nil {
		return PositionSnapshot{}, err
	}
	if in.PositionID == 0 || in.Shares < 0 {
		return PositionSnapshot{}, errors.New("api: invalid transaction")
	}
	if _, err := a.store.AddTxn(ctx, store.Txn{
		PositionID: in.PositionID, Type: in.Type, Date: in.Date, Shares: in.Shares, Price: in.Price, Amount: in.Amount, Fee: in.Fee, Note: in.Note,
	}); err != nil {
		return PositionSnapshot{}, err
	}
	snap, err := a.Snapshot(ctx)
	if err != nil {
		return PositionSnapshot{}, err
	}
	for _, p := range snap.Positions {
		if p.ID == in.PositionID {
			return p, nil
		}
	}
	return PositionSnapshot{}, nil
}

// DeleteTxn removes a ledger entry.
func (a *API) DeleteTxn(ctx context.Context, id int64) error {
	if err := a.ready(); err != nil {
		return err
	}
	return a.store.DeleteTxn(ctx, id)
}

// RefreshFund fetches base info, latest NAV, valuation and quarterly holdings.
func (a *API) RefreshFund(ctx context.Context, code string) (RefreshResult, error) {
	if err := a.ready(); err != nil {
		return RefreshResult{}, err
	}
	code = strings.TrimSpace(code)
	if code == "" {
		return RefreshResult{}, errors.New("api: fund code is required")
	}
	res := RefreshResult{UpdatedAt: time.Now().Format(time.RFC3339)}
	base, err := collector.FetchFundBase(ctx, a.client, code)
	if err == nil {
		if err := a.store.UpsertFunds(ctx, []store.Fund{{
			Code: base.Code, Name: base.Name, Type: base.Type, Company: base.Company, Manager: base.Manager,
			Scale: base.Scale, EstablishDate: base.EstablishDate, FeeBuy: base.FeeBuy, FeeSell: base.FeeSell,
			UpdatedAt: res.UpdatedAt,
		}}); err == nil {
			res.Funds = 1
		}
	}
	var latest store.Nav
	if points, _, err := collector.FetchFundNavHistory(ctx, a.client, code, 1, 30); err == nil && len(points) > 0 {
		navs := make([]store.Nav, 0, len(points))
		for _, p := range points {
			navs = append(navs, store.Nav{Code: code, Date: p.Date, Nav: p.Nav, AccNav: p.AccNav, DailyReturn: p.DailyReturn})
		}
		if err := a.store.UpsertNavs(ctx, navs); err == nil {
			res.Navs = len(navs)
			latest = navs[0]
		}
	}
	if rows, report, err := collector.FetchFundHoldings(ctx, a.client, code); err == nil && len(rows) > 0 {
		hs := make([]store.Holding, 0, len(rows))
		for _, h := range rows {
			hs = append(hs, store.Holding{Code: code, ReportDate: report, StockCode: h.StockCode, StockName: h.StockName, Weight: h.Weight})
		}
		_ = a.store.UpsertHoldings(ctx, hs)
	}
	// Close the calibration loop against the estimate that was written
	// earlier on the NAV date, before this refresh overwrites it.
	if latest.Date != "" {
		_ = a.recordEstimateError(ctx, code, latest.Date, latest.DailyReturn)
	}
	if wrote, err := a.refreshEstimateAndStore(ctx, code); err == nil && wrote {
		res.Estimates = 1
	}
	a.mu.Lock()
	a.lastRefresh = time.Now()
	a.mu.Unlock()
	return res, nil
}

// BackfillFund fetches the full NAV history page by page (200 per page).
func (a *API) BackfillFund(ctx context.Context, code string) (int, error) {
	if err := a.ready(); err != nil {
		return 0, err
	}
	total := 0
	for page := 1; page <= 60; page++ {
		points, count, err := collector.FetchFundNavHistory(ctx, a.client, code, page, 200)
		if err != nil {
			return total, err
		}
		if len(points) == 0 {
			break
		}
		navs := make([]store.Nav, 0, len(points))
		for _, p := range points {
			navs = append(navs, store.Nav{Code: code, Date: p.Date, Nav: p.Nav, AccNav: p.AccNav, DailyReturn: p.DailyReturn})
		}
		if err := a.store.UpsertNavs(ctx, navs); err != nil {
			return total, err
		}
		total += len(points)
		if page*200 >= count {
			break
		}
	}
	return total, nil
}

// RefreshAll refreshes every fund referenced by a position or the fund table.
func (a *API) RefreshAll(ctx context.Context) (RefreshResult, error) {
	if err := a.ready(); err != nil {
		return RefreshResult{}, err
	}
	codeSet := map[string]bool{}
	ps, _ := a.store.ListPositions(ctx)
	for _, p := range ps {
		codeSet[p.FundCode] = true
	}
	funds, _ := a.store.ListFunds(ctx)
	for _, f := range funds {
		codeSet[f.Code] = true
	}
	out := RefreshResult{}
	for code := range codeSet {
		r, err := a.RefreshFund(ctx, code)
		if err != nil {
			continue
		}
		out.Funds += r.Funds
		out.Navs += r.Navs
		out.Estimates += r.Estimates
	}
	// The heat map is independent of individual funds; a failure there must
	// not invalidate the fund refresh that already succeeded.
	_ = a.RefreshMarket(ctx)
	out.UpdatedAt = time.Now().Format(time.RFC3339)
	return out, nil
}

// SearchFunds autocompletes fund codes and names.
func (a *API) SearchFunds(ctx context.Context, keyword string) ([]FundSearchItem, error) {
	if err := a.ready(); err != nil {
		return nil, err
	}
	items, err := collector.SearchFunds(ctx, a.client, keyword)
	if err != nil {
		return nil, err
	}
	out := make([]FundSearchItem, 0, len(items))
	for _, it := range items {
		out = append(out, FundSearchItem{Code: it.Code, Name: it.Name, Type: it.Type, Company: it.Company})
	}
	return out, nil
}

// GetSettings returns AI configuration; the API key itself is never returned.
func (a *API) GetSettings(ctx context.Context) (Settings, error) {
	if err := a.ready(); err != nil {
		return Settings{}, err
	}
	base, _, _ := a.store.GetSetting(ctx, "ai.baseUrl")
	model, _, _ := a.store.GetSetting(ctx, "ai.model")
	temp, _, _ := a.store.GetSetting(ctx, "ai.temperature")
	budget, _, _ := a.store.GetSetting(ctx, "ai.monthlyBudgetCny")
	s := Settings{AIBaseURL: base, AIModel: model, AITemperature: 0.2, MonthlyBudgetCNY: 50}
	if temp != "" {
		fmt.Sscanf(temp, "%f", &s.AITemperature)
	}
	if budget != "" {
		fmt.Sscanf(budget, "%f", &s.MonthlyBudgetCNY)
	}
	if _, err := mygo.Secrets.Get("ai.apiKey"); err == nil {
		s.HasAIKey = true
	}
	return s, nil
}

// SetSettings updates AI configuration; the key goes to Credential Manager.
func (a *API) SetSettings(ctx context.Context, patch SettingsPatch) error {
	if err := a.ready(); err != nil {
		return err
	}
	if patch.AIBaseURL != "" {
		if err := a.store.SetSetting(ctx, "ai.baseUrl", strings.TrimSpace(patch.AIBaseURL)); err != nil {
			return err
		}
	}
	if patch.AIModel != "" {
		if err := a.store.SetSetting(ctx, "ai.model", strings.TrimSpace(patch.AIModel)); err != nil {
			return err
		}
	}
	if patch.AITemperature > 0 {
		if err := a.store.SetSetting(ctx, "ai.temperature", fmt.Sprintf("%.2f", patch.AITemperature)); err != nil {
			return err
		}
	}
	if patch.MonthlyBudgetCNY > 0 {
		if err := a.store.SetSetting(ctx, "ai.monthlyBudgetCny", fmt.Sprintf("%.2f", patch.MonthlyBudgetCNY)); err != nil {
			return err
		}
	}
	if patch.AIKey != "" {
		if err := mygo.Secrets.Set("ai.apiKey", []byte(patch.AIKey)); err != nil {
			return fmt.Errorf("api: save api key: %w", err)
		}
	}
	return nil
}

// DataDir returns the user-data directory, for the About panel.
func (a *API) DataDir() string {
	if a.store == nil {
		return ""
	}
	return a.store.Dir()
}
