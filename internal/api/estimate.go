package api

import (
	"context"
	"time"

	"jijin/internal/collector"
	"jijin/internal/engine"
	"jijin/internal/store"
)

// refreshEstimate computes and persists one fund's intraday estimate.
//
// Flow:
//  1. read the fund master, latest official NAV and newest quarterly holdings;
//  2. try the exchange-traded quote first (ETF/LOF have a real price);
//  3. otherwise fetch the disclosed holdings' real-time returns and run the
//     pure engine formula.
//
// It never touches cost, shares or realized P&L; the result goes only to
// fund_estimate. A missing NAV or a fund without usable inputs returns
// (nil, nil) so callers can skip it without failing the whole refresh.
func (a *API) refreshEstimate(ctx context.Context, code string) (*store.Estimate, error) {
	fund, ok, err := a.store.GetFund(ctx, code)
	if err != nil {
		return nil, err
	}
	if !ok {
		fund = store.Fund{Code: code}
	}
	navs, err := a.store.LatestNav(ctx, []string{code})
	if err != nil {
		return nil, err
	}
	nav, ok := navs[code]
	if !ok || nav.Nav <= 0 {
		return nil, nil
	}
	holdings, report, err := a.store.GetHoldings(ctx, code)
	if err != nil {
		return nil, err
	}

	input := engine.EstimateInput{
		FundCode:   code,
		FundName:   fund.Name,
		FundType:   fund.Type,
		LatestNav:  nav.Nav,
		ReportDate: report,
		Now:        time.Now(),
	}

	// Exchange-traded price wins: it is the actual price of this portfolio.
	// Guard against stock-code collisions (000001 is also 平安银行).
	if collector.IsExchangeTradedFund(code) {
		if quotes, err := collector.FetchETFQuotes(ctx, a.client, []string{code}); err == nil && len(quotes) > 0 && quotes[0].Price > 0 {
			ret := quotes[0].PctChg
			input.ETFReturn = &ret
		}
	}
	if input.ETFReturn == nil {
		codes := make([]string, 0, len(holdings))
		for _, h := range holdings {
			if h.StockCode != "" {
				codes = append(codes, h.StockCode)
			}
		}
		quotes, qerr := collector.FetchStockQuotes(ctx, a.client, codes)
		if qerr == nil {
			input.Holdings = make([]engine.Holding, 0, len(holdings))
			for _, h := range holdings {
				q, found := quotes[h.StockCode]
				input.Holdings = append(input.Holdings, engine.Holding{
					StockCode: h.StockCode,
					StockName: h.StockName,
					Weight:    h.Weight,
					Return:    q.Return,
					HasReturn: found,
				})
			}
		}
	}

	result, ok := engine.Estimate(input)
	if !ok {
		return nil, nil
	}
	ts := time.Now().Format("2006-01-02 15:04")
	return &store.Estimate{
		Code:       code,
		TS:         ts,
		EstNav:     result.EstNav,
		EstReturn:  result.EstReturn,
		Source:     result.Source,
		Confidence: result.Confidence,
	}, nil
}

// refreshEstimateAndStore wraps refreshEstimate with persistence. It returns
// true when a new estimate row was written.
func (a *API) refreshEstimateAndStore(ctx context.Context, code string) (bool, error) {
	est, err := a.refreshEstimate(ctx, code)
	if err != nil {
		return false, err
	}
	if est == nil {
		return false, nil
	}
	if err := a.store.UpsertEstimates(ctx, []store.Estimate{*est}); err != nil {
		return false, err
	}
	return true, nil
}

// recordEstimateError closes the calibration loop when today's official NAV
// arrives. It looks for the latest estimate written on the NAV date and
// stores err = estimate - actual in estimate_error. This is the "信用账户"
// required by docs/00-DESIGN.md §4.3; it never feeds back into accounting.
func (a *API) recordEstimateError(ctx context.Context, code, navDate string, actualReturn float64) error {
	if navDate == "" {
		return nil
	}
	est, ok, err := a.store.LatestEstimateForDate(ctx, code, navDate)
	if err != nil || !ok {
		return err
	}
	return a.store.UpsertEstimateError(ctx, store.EstimateError{
		Code: code, Date: navDate,
		EstReturn: est.EstReturn, ActualReturn: actualReturn,
		Err: est.EstReturn - actualReturn,
	})
}

// RefreshMarket refreshes the industry heat map and all tracked ETF quotes.
// It is safe to call from the manual refresh button and from the scheduler.
func (a *API) RefreshMarket(ctx context.Context) error {
	if err := a.ready(); err != nil {
		return err
	}
	now := time.Now()
	sectors, err := collector.FetchSectorQuotes(ctx, a.client)
	if err != nil {
		return err
	}
	rows := make([]store.SectorQuote, 0, len(sectors))
	ts := collector.SectorTS(now)
	for _, s := range sectors {
		rows = append(rows, store.SectorQuote{
			SectorCode: s.Code, TS: ts, Name: s.Name,
			PctChg: s.ChangePct, NetInflow: 0, Turnover: 0,
		})
	}
	if err := a.store.UpsertSectorQuotes(ctx, rows); err != nil {
		return err
	}
	codes := a.trackedCodes()
	if len(codes) > 0 {
		quotes, qerr := collector.FetchETFQuotes(ctx, a.client, codes)
		if qerr == nil && len(quotes) > 0 {
			out := make([]store.ETFQuote, 0, len(quotes))
			for _, q := range quotes {
				out = append(out, store.ETFQuote{
					Code: q.Code, TS: q.TS, Price: q.Price, PctChg: q.PctChg,
					Volume: q.Volume, Amount: q.Amount,
				})
			}
			if err := a.store.UpsertETFQuotes(ctx, out); err != nil {
				return err
			}
		}
	}
	return nil
}

// EstimateStats returns a compact diagnostic for tests and the status line.
func (a *API) EstimateStats(ctx context.Context, code string) (engine.Calibration, error) {
	if err := a.ready(); err != nil {
		return engine.Calibration{}, err
	}
	points, err := a.store.ListEstimateErrors(ctx, code, 20)
	if err != nil {
		return engine.Calibration{}, err
	}
	est := make([]float64, 0, len(points))
	actual := make([]float64, 0, len(points))
	for _, p := range points {
		est = append(est, p.EstReturn)
		actual = append(actual, p.ActualReturn)
	}
	return engine.Calibrate(est, actual), nil
}
