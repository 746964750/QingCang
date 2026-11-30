package store

import (
	"context"
	"fmt"
)

// EstimateError is one closed estimation loop row (estimate vs official NAV).
type EstimateError struct {
	Code         string  `json:"code"`
	Date         string  `json:"date"`
	EstReturn    float64 `json:"estReturn"`
	ActualReturn float64 `json:"actualReturn"`
	Err          float64 `json:"err"`
}

// LatestEstimateForDate returns the last estimate written on a calendar date.
// The date prefix match is deliberate: the estimate timestamp has minute
// precision while the official NAV only has a date.
func (s *Store) LatestEstimateForDate(ctx context.Context, code, date string) (Estimate, bool, error) {
	rows, err := s.DB.Query(ctx, `SELECT code, ts, est_nav, est_return, source, confidence
		FROM fund_estimate
		WHERE code=? AND substr(ts,1,10)=?
		ORDER BY ts DESC LIMIT 1`, code, date)
	if err != nil {
		return Estimate{}, false, err
	}
	if len(rows.Values) == 0 {
		return Estimate{}, false, nil
	}
	r := rows.Values[0]
	return Estimate{Code: str(r, 0), TS: str(r, 1), EstNav: f64(r, 2), EstReturn: f64(r, 3), Source: str(r, 4), Confidence: f64(r, 5)}, true, nil
}

// UpsertEstimateError records err = estimate - actual for one fund/date.
func (s *Store) UpsertEstimateError(ctx context.Context, e EstimateError) error {
	_, err := s.DB.Execute(ctx, `INSERT INTO estimate_error(code,date,est_return,actual_return,err)
		VALUES(?,?,?,?,?)
		ON CONFLICT(code,date) DO UPDATE SET
		  est_return=excluded.est_return, actual_return=excluded.actual_return, err=excluded.err`,
		e.Code, e.Date, e.EstReturn, e.ActualReturn, e.Err)
	if err != nil {
		return fmt.Errorf("store: upsert estimate error: %w", err)
	}
	return nil
}

// ListEstimateErrors returns the newest N error rows for a fund, oldest first
// so callers can feed them straight into engine.Calibrate.
func (s *Store) ListEstimateErrors(ctx context.Context, code string, limit int) ([]EstimateError, error) {
	if limit <= 0 || limit > 500 {
		limit = 20
	}
	rows, err := s.DB.Query(ctx, `SELECT code,date,est_return,actual_return,err
		FROM estimate_error WHERE code=? ORDER BY date DESC LIMIT ?`, code, limit)
	if err != nil {
		return nil, err
	}
	out := make([]EstimateError, 0, len(rows.Values))
	for i := len(rows.Values) - 1; i >= 0; i-- {
		r := rows.Values[i]
		out = append(out, EstimateError{Code: str(r, 0), Date: str(r, 1), EstReturn: f64(r, 2), ActualReturn: f64(r, 3), Err: f64(r, 4)})
	}
	return out, nil
}

// DeleteOldSectorQuotes keeps the heat-map table bounded. Retention is
// expressed in days; the scheduler calls it once per day.
func (s *Store) DeleteOldSectorQuotes(ctx context.Context, keepDays int) error {
	if keepDays <= 0 {
		keepDays = 7
	}
	_, err := s.DB.Execute(ctx, `DELETE FROM sector_quote WHERE ts < datetime('now', ?)`, fmt.Sprintf("-%d days", keepDays))
	if err != nil {
		return fmt.Errorf("store: prune sector quotes: %w", err)
	}
	return nil
}

// CalibrationRow is the persisted 20-day rolling estimate quality for a fund.
type CalibrationRow struct {
	Code      string  `json:"code"`
	Samples   int     `json:"samples"`
	Bias      float64 `json:"bias"`
	Sigma     float64 `json:"sigma"`
	Grade     string  `json:"grade"`
	UpdatedAt string  `json:"updatedAt"`
}

// UpsertCalibration stores one fund's calibration snapshot.
func (s *Store) UpsertCalibration(ctx context.Context, c CalibrationRow) error {
	_, err := s.DB.Execute(ctx, `INSERT INTO estimate_calibration(code,samples,bias,sigma,grade,updated_at)
		VALUES(?,?,?,?,?,?)
		ON CONFLICT(code) DO UPDATE SET
		  samples=excluded.samples, bias=excluded.bias, sigma=excluded.sigma,
		  grade=excluded.grade, updated_at=excluded.updated_at`,
		c.Code, c.Samples, c.Bias, c.Sigma, c.Grade, c.UpdatedAt)
	if err != nil {
		return fmt.Errorf("store: upsert calibration: %w", err)
	}
	return nil
}

// ListCalibrations returns every stored calibration, worst grade first.
func (s *Store) ListCalibrations(ctx context.Context) ([]CalibrationRow, error) {
	rows, err := s.DB.Query(ctx, `SELECT code,samples,bias,sigma,grade,COALESCE(updated_at,'')
		FROM estimate_calibration ORDER BY CASE grade WHEN 'C' THEN 0 WHEN 'B' THEN 1 ELSE 2 END, code`)
	if err != nil {
		return nil, fmt.Errorf("store: list calibrations: %w", err)
	}
	out := make([]CalibrationRow, 0, len(rows.Values))
	for _, r := range rows.Values {
		out = append(out, CalibrationRow{
			Code: str(r, 0), Samples: int(f64(r, 1)), Bias: f64(r, 2),
			Sigma: f64(r, 3), Grade: str(r, 4), UpdatedAt: str(r, 5),
		})
	}
	return out, nil
}
