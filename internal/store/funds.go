package store

import (
	"context"
	"fmt"
	"strings"

	"github.com/egoist/mygo/plugins/sqlite"
)

// Fund is the fund master row.
type Fund struct {
	Code          string  `json:"code"`
	Name          string  `json:"name"`
	Type          string  `json:"type"`
	Company       string  `json:"company"`
	Manager       string  `json:"manager"`
	Scale         float64 `json:"scale"`
	EstablishDate string  `json:"establishDate"`
	FeeBuy        float64 `json:"feeBuy"`
	FeeSell       float64 `json:"feeSell"`
	FeeManage     float64 `json:"feeManage"`
	UpdatedAt     string  `json:"updatedAt"`
}

// Nav is one official net-value row.
type Nav struct {
	Code        string  `json:"code"`
	Date        string  `json:"date"`
	Nav         float64 `json:"nav"`
	AccNav      float64 `json:"accNav"`
	DailyReturn float64 `json:"dailyReturn"`
}

// Estimate is one intraday estimate row. It is never used for accounting.
type Estimate struct {
	Code       string  `json:"code"`
	TS         string  `json:"ts"`
	EstNav     float64 `json:"estNav"`
	EstReturn  float64 `json:"estReturn"`
	Source     string  `json:"source"`
	Confidence float64 `json:"confidence"`
}

// Holding is one disclosed top-ten position.
type Holding struct {
	Code       string  `json:"code"`
	ReportDate string  `json:"reportDate"`
	StockCode  string  `json:"stockCode"`
	StockName  string  `json:"stockName"`
	Weight     float64 `json:"weight"`
}

// UpsertFunds inserts or updates fund master rows.
func (s *Store) UpsertFunds(ctx context.Context, funds []Fund) error {
	if len(funds) == 0 {
		return nil
	}
	stmts := make([]sqlite.Statement, 0, len(funds))
	for _, f := range funds {
		stmts = append(stmts, sqlite.Statement{
			SQL: `INSERT INTO fund(code,name,type,company,manager,scale,establish_date,fee_buy,fee_sell,fee_manage,updated_at)
			      VALUES(?,?,?,?,?,?,?,?,?,?,?)
			      ON CONFLICT(code) DO UPDATE SET name=excluded.name,type=excluded.type,company=excluded.company,
			      manager=excluded.manager,scale=excluded.scale,establish_date=excluded.establish_date,
			      fee_buy=excluded.fee_buy,fee_sell=excluded.fee_sell,fee_manage=excluded.fee_manage,updated_at=excluded.updated_at`,
			Args: []any{f.Code, f.Name, f.Type, f.Company, f.Manager, f.Scale, f.EstablishDate, f.FeeBuy, f.FeeSell, f.FeeManage, f.UpdatedAt},
		})
	}
	_, err := s.DB.Transaction(ctx, stmts)
	if err != nil {
		return fmt.Errorf("store: upsert funds: %w", err)
	}
	return nil
}

// UpsertNavs inserts or updates official net values in one transaction.
func (s *Store) UpsertNavs(ctx context.Context, navs []Nav) error {
	if len(navs) == 0 {
		return nil
	}
	stmts := make([]sqlite.Statement, 0, len(navs))
	for _, n := range navs {
		stmts = append(stmts, sqlite.Statement{
			SQL: `INSERT INTO fund_nav(code,date,nav,acc_nav,daily_return) VALUES(?,?,?,?,?)
			      ON CONFLICT(code,date) DO UPDATE SET nav=excluded.nav,acc_nav=excluded.acc_nav,daily_return=excluded.daily_return`,
			Args: []any{n.Code, n.Date, n.Nav, n.AccNav, n.DailyReturn},
		})
	}
	if _, err := s.DB.Transaction(ctx, stmts); err != nil {
		return fmt.Errorf("store: upsert navs: %w", err)
	}
	return nil
}

// UpsertEstimates inserts or updates intraday estimates.
func (s *Store) UpsertEstimates(ctx context.Context, estimates []Estimate) error {
	if len(estimates) == 0 {
		return nil
	}
	stmts := make([]sqlite.Statement, 0, len(estimates))
	for _, e := range estimates {
		stmts = append(stmts, sqlite.Statement{
			SQL: `INSERT INTO fund_estimate(code,ts,est_nav,est_return,source,confidence) VALUES(?,?,?,?,?,?)
			      ON CONFLICT(code,ts) DO UPDATE SET est_nav=excluded.est_nav,est_return=excluded.est_return,
			      source=excluded.source,confidence=excluded.confidence`,
			Args: []any{e.Code, e.TS, e.EstNav, e.EstReturn, e.Source, e.Confidence},
		})
	}
	if _, err := s.DB.Transaction(ctx, stmts); err != nil {
		return fmt.Errorf("store: upsert estimates: %w", err)
	}
	return nil
}

// UpsertHoldings replaces one report period's holdings for a fund.
func (s *Store) UpsertHoldings(ctx context.Context, holdings []Holding) error {
	if len(holdings) == 0 {
		return nil
	}
	stmts := make([]sqlite.Statement, 0, len(holdings)+1)
	if holdings[0].Code != "" && holdings[0].ReportDate != "" {
		stmts = append(stmts, sqlite.Statement{
			SQL:  "DELETE FROM fund_holding WHERE code=? AND report_date=?",
			Args: []any{holdings[0].Code, holdings[0].ReportDate},
		})
	}
	for _, h := range holdings {
		stmts = append(stmts, sqlite.Statement{
			SQL:  "INSERT INTO fund_holding(code,report_date,stock_code,stock_name,weight) VALUES(?,?,?,?,?)",
			Args: []any{h.Code, h.ReportDate, h.StockCode, h.StockName, h.Weight},
		})
	}
	if _, err := s.DB.Transaction(ctx, stmts); err != nil {
		return fmt.Errorf("store: upsert holdings: %w", err)
	}
	return nil
}

// GetFund returns one fund master row.
func (s *Store) GetFund(ctx context.Context, code string) (Fund, bool, error) {
	rows, err := s.DB.Query(ctx, `SELECT code,name,type,company,manager,scale,establish_date,fee_buy,fee_sell,fee_manage,updated_at FROM fund WHERE code=?`, code)
	if err != nil {
		return Fund{}, false, err
	}
	if len(rows.Values) == 0 {
		return Fund{}, false, nil
	}
	return scanFund(rows.Values[0]), true, nil
}

// ListFunds returns all fund master rows ordered by code.
func (s *Store) ListFunds(ctx context.Context) ([]Fund, error) {
	rows, err := s.DB.Query(ctx, `SELECT code,name,type,company,manager,scale,establish_date,fee_buy,fee_sell,fee_manage,updated_at FROM fund ORDER BY code`)
	if err != nil {
		return nil, err
	}
	out := make([]Fund, 0, len(rows.Values))
	for _, r := range rows.Values {
		out = append(out, scanFund(r))
	}
	return out, nil
}

func scanFund(r []any) Fund {
	return Fund{
		Code: str(r, 0), Name: str(r, 1), Type: str(r, 2), Company: str(r, 3), Manager: str(r, 4),
		Scale: f64(r, 5), EstablishDate: str(r, 6), FeeBuy: f64(r, 7), FeeSell: f64(r, 8), FeeManage: f64(r, 9), UpdatedAt: str(r, 10),
	}
}

// LatestNav returns the latest official NAV for each requested code.
func (s *Store) LatestNav(ctx context.Context, codes []string) (map[string]Nav, error) {
	out := map[string]Nav{}
	if len(codes) == 0 {
		return out, nil
	}
	ph := placeholders(len(codes))
	args := stringsToAny(codes)
	rows, err := s.DB.Query(ctx, `SELECT n.code,n.date,n.nav,n.acc_nav,n.daily_return
		FROM fund_nav n JOIN (SELECT code,MAX(date) md FROM fund_nav WHERE code IN (`+ph+`) GROUP BY code) m
		ON n.code=m.code AND n.date=m.md`, args...)
	if err != nil {
		return nil, err
	}
	for _, r := range rows.Values {
		n := Nav{Code: str(r, 0), Date: str(r, 1), Nav: f64(r, 2), AccNav: f64(r, 3), DailyReturn: f64(r, 4)}
		out[n.Code] = n
	}
	return out, nil
}

// NavHistory returns NAV rows newest first.
func (s *Store) NavHistory(ctx context.Context, code string, limit int) ([]Nav, error) {
	if limit <= 0 || limit > 5000 {
		limit = 250
	}
	rows, err := s.DB.Query(ctx, `SELECT code,date,nav,acc_nav,daily_return FROM fund_nav WHERE code=? ORDER BY date DESC LIMIT ?`, code, limit)
	if err != nil {
		return nil, err
	}
	out := make([]Nav, 0, len(rows.Values))
	for _, r := range rows.Values {
		out = append(out, Nav{Code: str(r, 0), Date: str(r, 1), Nav: f64(r, 2), AccNav: f64(r, 3), DailyReturn: f64(r, 4)})
	}
	return out, nil
}

// LatestEstimates returns the newest estimate per code.
func (s *Store) LatestEstimates(ctx context.Context, codes []string) (map[string]Estimate, error) {
	out := map[string]Estimate{}
	if len(codes) == 0 {
		return out, nil
	}
	ph := placeholders(len(codes))
	rows, err := s.DB.Query(ctx, `SELECT e.code,e.ts,e.est_nav,e.est_return,e.source,e.confidence
		FROM fund_estimate e JOIN (SELECT code,MAX(ts) mt FROM fund_estimate WHERE code IN (`+ph+`) GROUP BY code) m
		ON e.code=m.code AND e.ts=m.mt`, stringsToAny(codes)...)
	if err != nil {
		return nil, err
	}
	for _, r := range rows.Values {
		e := Estimate{Code: str(r, 0), TS: str(r, 1), EstNav: f64(r, 2), EstReturn: f64(r, 3), Source: str(r, 4), Confidence: f64(r, 5)}
		out[e.Code] = e
	}
	return out, nil
}

// GetHoldings returns the newest report period's holdings for a fund.
func (s *Store) GetHoldings(ctx context.Context, code string) ([]Holding, string, error) {
	var report string
	rows, err := s.DB.Query(ctx, `SELECT report_date FROM fund_holding WHERE code=? ORDER BY report_date DESC LIMIT 1`, code)
	if err != nil {
		return nil, "", err
	}
	if len(rows.Values) == 0 {
		return nil, "", nil
	}
	report = str(rows.Values[0], 0)
	rows, err = s.DB.Query(ctx, `SELECT code,report_date,stock_code,stock_name,weight FROM fund_holding WHERE code=? AND report_date=? ORDER BY weight DESC`, code, report)
	if err != nil {
		return nil, "", err
	}
	out := make([]Holding, 0, len(rows.Values))
	for _, r := range rows.Values {
		out = append(out, Holding{Code: str(r, 0), ReportDate: str(r, 1), StockCode: str(r, 2), StockName: str(r, 3), Weight: f64(r, 4)})
	}
	return out, report, nil
}

func placeholders(n int) string {
	if n <= 0 {
		return "NULL"
	}
	return strings.TrimSuffix(strings.Repeat("?,", n), ",")
}

func stringsToAny(v []string) []any {
	out := make([]any, len(v))
	for i := range v {
		out[i] = v[i]
	}
	return out
}

func str(r []any, i int) string {
	if i >= len(r) || r[i] == nil {
		return ""
	}
	if s, ok := r[i].(string); ok {
		return s
	}
	return fmt.Sprint(r[i])
}

func f64(r []any, i int) float64 {
	if i >= len(r) || r[i] == nil {
		return 0
	}
	switch v := r[i].(type) {
	case float64:
		return v
	case int64:
		return float64(v)
	case string:
		var f float64
		_, _ = fmt.Sscan(v, &f)
		return f
	default:
		return 0
	}
}
