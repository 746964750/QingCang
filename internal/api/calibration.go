package api

import (
	"context"
	"fmt"
	"time"

	"jijin/internal/engine"
	"jijin/internal/store"
)

// FundCalibration is the 20-day rolling estimate quality for one fund.
type FundCalibration struct {
	FundCode  string  `json:"fundCode"`
	FundName  string  `json:"fundName"`
	Samples   int     `json:"samples"`
	Bias      float64 `json:"bias"`
	Sigma     float64 `json:"sigma"`
	Grade     string  `json:"grade"`
	UpdatedAt string  `json:"updatedAt"`
	Note      string  `json:"note"`
}

// Calibrations returns the persisted calibration board.
func (a *API) Calibrations(ctx context.Context) ([]FundCalibration, error) {
	if err := a.ready(); err != nil {
		return nil, err
	}
	rows, err := a.store.ListCalibrations(ctx)
	if err != nil {
		return nil, err
	}
	names := a.fundNames(ctx)
	out := make([]FundCalibration, 0, len(rows))
	for _, r := range rows {
		out = append(out, fundCalibration(r, names[r.Code]))
	}
	return out, nil
}

// RefreshCalibrations recomputes every tracked fund's bias/sigma from the
// latest 20 closed estimate-error pairs and persists the snapshot.
func (a *API) RefreshCalibrations(ctx context.Context) ([]FundCalibration, error) {
	if err := a.ready(); err != nil {
		return nil, err
	}
	for _, code := range a.trackedCodes() {
		points, err := a.store.ListEstimateErrors(ctx, code, 20)
		if err != nil {
			return nil, err
		}
		est := make([]float64, 0, len(points))
		actual := make([]float64, 0, len(points))
		for _, p := range points {
			est = append(est, p.EstReturn)
			actual = append(actual, p.ActualReturn)
		}
		c := engine.Calibrate(est, actual)
		row := store.CalibrationRow{
			Code: code, Samples: c.Samples, Bias: c.Bias, Sigma: c.Sigma,
			Grade: c.Grade, UpdatedAt: time.Now().Format(time.RFC3339),
		}
		if err := a.store.UpsertCalibration(ctx, row); err != nil {
			return nil, err
		}
	}
	return a.Calibrations(ctx)
}

func fundCalibration(r store.CalibrationRow, name string) FundCalibration {
	if name == "" {
		name = r.Code
	}
	note := ""
	switch {
	case r.Samples < 5:
		note = fmt.Sprintf("样本 %d/5，暂按 C 级", r.Samples)
	case r.Grade == "A":
		note = "偏差与波动都小，估算可信"
	case r.Grade == "B":
		note = "有偏差，仅作参考"
	default:
		note = "偏差大，只看趋势"
	}
	return FundCalibration{
		FundCode: r.Code, FundName: name, Samples: r.Samples, Bias: r.Bias,
		Sigma: r.Sigma, Grade: r.Grade, UpdatedAt: r.UpdatedAt, Note: note,
	}
}

func (a *API) refreshCalibrationsQuiet(ctx context.Context) {
	ctx, cancel := context.WithTimeout(ctx, time.Minute)
	defer cancel()
	_, _ = a.RefreshCalibrations(ctx)
}
