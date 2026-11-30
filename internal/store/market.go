package store

import (
	"context"
	"fmt"

	"github.com/egoist/mygo/plugins/sqlite"
)

// SectorQuote is one persisted industry sector snapshot.
type SectorQuote struct {
	SectorCode string  `json:"sectorCode"`
	TS         string  `json:"ts"`
	Name       string  `json:"name"`
	PctChg     float64 `json:"pctChg"`
	NetInflow  float64 `json:"netInflow"`
	Turnover   float64 `json:"turnover"`
}

// ETFQuote is one persisted exchange-traded fund quote.
type ETFQuote struct {
	Code   string  `json:"code"`
	TS     string  `json:"ts"`
	Price  float64 `json:"price"`
	PctChg float64 `json:"pctChg"`
	Volume float64 `json:"volume"`
	Amount float64 `json:"amount"`
}

// UpsertSectorQuotes writes a batch of sector rows. A failure rolls back the
// whole batch so the UI never sees a half-updated heat map.
func (s *Store) UpsertSectorQuotes(ctx context.Context, rows []SectorQuote) error {
	if len(rows) == 0 {
		return nil
	}
	stmts := make([]sqlite.Statement, 0, len(rows))
	for _, row := range rows {
		stmts = append(stmts, sqlite.Statement{
			SQL: `INSERT INTO sector_quote(sector_code, ts, name, pct_chg, net_inflow, turnover)
			      VALUES(?,?,?,?,?,?)
			      ON CONFLICT(sector_code, ts) DO UPDATE SET
			        name=excluded.name, pct_chg=excluded.pct_chg,
			        net_inflow=excluded.net_inflow, turnover=excluded.turnover`,
			Args: []any{row.SectorCode, row.TS, row.Name, row.PctChg, row.NetInflow, row.Turnover},
		})
	}
	if _, err := s.DB.Transaction(ctx, stmts); err != nil {
		return fmt.Errorf("store: upsert sector quotes: %w", err)
	}
	return nil
}

// LatestSectorQuotes returns the newest batch, sorted by change percent.
func (s *Store) LatestSectorQuotes(ctx context.Context, limit int) ([]SectorQuote, error) {
	if limit <= 0 || limit > 1000 {
		limit = 600
	}
	rows, err := s.DB.Query(ctx, `SELECT sector_code, ts, name, pct_chg, net_inflow, turnover
		FROM sector_quote
		WHERE ts = (SELECT MAX(ts) FROM sector_quote)
		ORDER BY pct_chg DESC LIMIT ?`, limit)
	if err != nil {
		return nil, err
	}
	out := make([]SectorQuote, 0, len(rows.Values))
	for _, v := range rows.Values {
		out = append(out, SectorQuote{
			SectorCode: str(v, 0),
			TS:         str(v, 1),
			Name:       str(v, 2),
			PctChg:     f64(v, 3),
			NetInflow:  f64(v, 4),
			Turnover:   f64(v, 5),
		})
	}
	return out, nil
}

// UpsertETFQuotes writes a batch of ETF quotes keyed by (code, ts).
func (s *Store) UpsertETFQuotes(ctx context.Context, rows []ETFQuote) error {
	if len(rows) == 0 {
		return nil
	}
	stmts := make([]sqlite.Statement, 0, len(rows))
	for _, row := range rows {
		stmts = append(stmts, sqlite.Statement{
			SQL: `INSERT INTO etf_quote(code, ts, price, pct_chg, volume, amount)
			      VALUES(?,?,?,?,?,?)
			      ON CONFLICT(code, ts) DO UPDATE SET
			        price=excluded.price, pct_chg=excluded.pct_chg,
			        volume=excluded.volume, amount=excluded.amount`,
			Args: []any{row.Code, row.TS, row.Price, row.PctChg, row.Volume, row.Amount},
		})
	}
	if _, err := s.DB.Transaction(ctx, stmts); err != nil {
		return fmt.Errorf("store: upsert etf quotes: %w", err)
	}
	return nil
}

// LatestETFQuotes returns the newest quote for each requested code.
func (s *Store) LatestETFQuotes(ctx context.Context, codes []string) (map[string]ETFQuote, error) {
	out := make(map[string]ETFQuote)
	if len(codes) == 0 {
		return out, nil
	}
	q := `SELECT e.code, e.ts, e.price, e.pct_chg, e.volume, e.amount
		FROM etf_quote e
		JOIN (SELECT code, MAX(ts) AS ts FROM etf_quote GROUP BY code) m
		  ON m.code = e.code AND m.ts = e.ts
		WHERE e.code IN (` + placeholders(len(codes)) + `)`
	args := stringsToAny(codes)
	rows, err := s.DB.Query(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	for _, v := range rows.Values {
		quote := ETFQuote{
			Code:   str(v, 0),
			TS:     str(v, 1),
			Price:  f64(v, 2),
			PctChg: f64(v, 3),
			Volume: f64(v, 4),
			Amount: f64(v, 5),
		}
		out[quote.Code] = quote
	}
	return out, nil
}
