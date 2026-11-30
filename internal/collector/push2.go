package collector

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
)

// SectorQuote is one row from push2 clist (industry/concept/ETF).
type SectorQuote struct {
	Code      string  `json:"code"`
	Name      string  `json:"name"`
	Price     float64 `json:"price"`
	ChangePct float64 `json:"changePct"`
	UpCount   int     `json:"upCount"`
	DownCount int     `json:"downCount"`
	Leader    string  `json:"leader"`
	LeaderPct float64 `json:"leaderPct"`
}

// FetchPush2Sectors fetches one page of push2 clist.
// fs examples: "m:90+t:2" industry, "m:90+t:3" concept, "b:MK0021" ETF.
func FetchPush2Sectors(ctx context.Context, client *http.Client, fs string, pageSize int) ([]SectorQuote, int, error) {
	if pageSize <= 0 || pageSize > 200 {
		pageSize = 100
	}
	if client == nil {
		client = http.DefaultClient
	}
	q := url.Values{}
	q.Set("pn", "1")
	q.Set("pz", strconv.Itoa(pageSize))
	q.Set("po", "1")
	q.Set("np", "1")
	q.Set("fltt", "2")
	q.Set("invt", "2")
	q.Set("fid", "f3")
	q.Set("fs", fs)
	q.Set("fields", "f2,f3,f12,f14,f104,f105,f128,f136")
	endpoint := "https://push2.eastmoney.com/api/qt/clist/get?" + q.Encode()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, 0, err
	}
	req.Header.Set("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) jijin/0.1")
	resp, err := client.Do(req)
	if err != nil {
		return nil, 0, fmt.Errorf("collector: push2 request: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, 0, fmt.Errorf("collector: push2 status %d", resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return nil, 0, err
	}
	return ParsePush2Sectors(body)
}

type push2Envelope struct {
	RC   int `json:"rc"`
	Data *struct {
		Total int           `json:"total"`
		Diff  []push2Record `json:"diff"`
	} `json:"data"`
}

type push2Record struct {
	F2   json.Number `json:"f2"`
	F3   json.Number `json:"f3"`
	F12  string      `json:"f12"`
	F14  string      `json:"f14"`
	F104 json.Number `json:"f104"`
	F105 json.Number `json:"f105"`
	F128 string      `json:"f128"`
	F136 json.Number `json:"f136"`
}

// ParsePush2Sectors parses the JSON returned by push2 clist.
func ParsePush2Sectors(body []byte) ([]SectorQuote, int, error) {
	var env push2Envelope
	dec := json.NewDecoder(bytes.NewReader(body))
	dec.UseNumber()
	if err := dec.Decode(&env); err != nil {
		return nil, 0, fmt.Errorf("collector: decode push2: %w", err)
	}
	if env.Data == nil {
		return nil, 0, fmt.Errorf("collector: push2 empty data (rc=%d)", env.RC)
	}
	out := make([]SectorQuote, 0, len(env.Data.Diff))
	for _, r := range env.Data.Diff {
		out = append(out, SectorQuote{
			Code:      r.F12,
			Name:      r.F14,
			Price:     numFloat(r.F2),
			ChangePct: numFloat(r.F3),
			UpCount:   int(numFloat(r.F104)),
			DownCount: int(numFloat(r.F105)),
			Leader:    r.F128,
			LeaderPct: numFloat(r.F136),
		})
	}
	return out, env.Data.Total, nil
}

func numFloat(n json.Number) float64 {
	v, _ := strconv.ParseFloat(n.String(), 64)
	return v
}
