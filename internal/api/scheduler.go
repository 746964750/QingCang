package api

import (
	"context"
	"time"

	"jijin/internal/collector"
	"jijin/internal/store"
)

// startScheduler runs the lightweight in-process scheduler described in
// docs/04-desktop-plan.md §4: no cron library, just a ticker and local-time
// checks. It is intentionally conservative: one refresh at a time.
func (a *API) startScheduler() {
	go func() {
		// Warm up shortly after the window appears, so a cold start never blocks.
		time.Sleep(2 * time.Second)
		a.scheduledTick(time.Now())
		ticker := time.NewTicker(60 * time.Second)
		defer ticker.Stop()
		for now := range ticker.C {
			a.scheduledTick(now)
		}
	}()
}

func (a *API) scheduledTick(now time.Time) {
	if a.store == nil || a.client == nil {
		return
	}
	// Sunday 20:00: refresh the weekly review before the weekend early-return;
	// Monday then opens with the review already generated.
	if now.Weekday() == time.Sunday && now.Hour() == 20 && now.Minute() < 1 {
		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
			defer cancel()
			_, _ = a.GenerateWeekly(ctx)
		}()
	}
	// Weekends have no intraday quotes.
	if now.Weekday() == time.Saturday || now.Weekday() == time.Sunday {
		return
	}
	minutes := now.Hour()*60 + now.Minute()
	// 09:30-15:05: refresh intraday estimates every 60s.
	if minutes >= 9*60+30 && minutes <= 15*60+5 {
		a.refreshEstimates()
		// Re-evaluate the decision rules a few minutes after each estimate
		// pass so advice always reflects the numbers on the dashboard.
		if now.Minute()%15 == 5 {
			go a.refreshAdviceQuiet(context.Background())
		}
	}
	// 21:00-23:30: refresh official NAV every 30 minutes.
	if minutes >= 21*60 && minutes <= 23*60+30 {
		if now.Minute()%30 < 1 {
			a.refreshNavs()
			go a.refreshCalibrationsQuiet(context.Background())
			go a.refreshAdviceQuiet(context.Background())
		}
	}
	// 07:00-23:00: aggregate news every 10 minutes. Runs off the scheduler
	// goroutine because each pass may wait on three upstreams plus the LLM.
	if minutes >= 7*60 && minutes <= 23*60 && now.Minute()%10 == 0 {
		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
			defer cancel()
			a.newsMu.Lock()
			_, _ = a.refreshNewsLocked(ctx)
			a.newsMu.Unlock()
			a.refreshAdviceQuiet(ctx)
		}()
	}
	// 02:00: drop news older than 90 days.
	if now.Hour() == 2 && now.Minute() < 1 {
		a.cleanupNewsScheduled(context.Background())
	}
}

func (a *API) trackedCodes() []string {
	ps, err := a.store.ListPositions(context.Background())
	if err != nil {
		return nil
	}
	seen := map[string]bool{}
	var codes []string
	for _, p := range ps {
		if p.FundCode != "" && !seen[p.FundCode] {
			seen[p.FundCode] = true
			codes = append(codes, p.FundCode)
		}
	}
	return codes
}

func (a *API) refreshEstimates() {
	codes := a.trackedCodes()
	if len(codes) == 0 {
		return
	}
	ctx := context.Background()
	for _, code := range codes {
		_, _ = a.refreshEstimateAndStore(ctx, code)
	}
	// Sector breadth is heavier (five push2 pages); five-minute cadence is
	// enough for a personal dashboard and keeps upstream load polite.
	if time.Now().Minute()%5 == 0 {
		_ = a.RefreshMarket(ctx)
	}
}

func (a *API) refreshNavs() {
	codes := a.trackedCodes()
	for _, code := range codes {
		points, _, err := collector.FetchFundNavHistory(context.Background(), a.client, code, 1, 10)
		if err != nil || len(points) == 0 {
			continue
		}
		navs := make([]store.Nav, 0, len(points))
		for _, p := range points {
			navs = append(navs, store.Nav{Code: code, Date: p.Date, Nav: p.Nav, AccNav: p.AccNav, DailyReturn: p.DailyReturn})
		}
		_ = a.store.UpsertNavs(context.Background(), navs)
	}
}

// marketState is exposed for diagnostics only.
func marketState(now time.Time) string {
	if now.Weekday() == time.Saturday || now.Weekday() == time.Sunday {
		return "weekend"
	}
	m := now.Hour()*60 + now.Minute()
	switch {
	case m < 9*60+30:
		return "preopen"
	case m <= 15*60+5:
		return "trading"
	default:
		return "closed"
	}
}

// refreshAdviceQuiet re-evaluates the rules in the background. Failures are
// silent by design: the analysis page shows the last good snapshot and the
// user can always trigger a manual refresh.
func (a *API) refreshAdviceQuiet(ctx context.Context) {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	_, _ = a.RefreshAdvice(ctx)
}
