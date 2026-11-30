// Package collector contains the external data source adapters.
package collector

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"

	"golang.org/x/text/encoding/simplifiedchinese"
)

// TencentQuote is one quote parsed from qt.gtimg.cn.
type TencentQuote struct {
	Code       string  `json:"code"`
	Name       string  `json:"name"`
	Price      float64 `json:"price"`
	PrevClose  float64 `json:"prevClose"`
	Open       float64 `json:"open"`
	Change     float64 `json:"change"`
	ChangePct  float64 `json:"changePct"`
	High       float64 `json:"high"`
	Low        float64 `json:"low"`
	VolumeHand float64 `json:"volumeHand"`
	AmountWan  float64 `json:"amountWan"`
	Turnover   float64 `json:"turnover"`
	PE         float64 `json:"pe"`
	MarketCap  float64 `json:"marketCap"`
	FloatCap   float64 `json:"floatCap"`
	Timestamp  string  `json:"timestamp"`
}

// FetchTencentQuotes fetches quotes for codes such as sh510300 / sz159915.
func FetchTencentQuotes(ctx context.Context, client *http.Client, codes []string) ([]TencentQuote, error) {
	if len(codes) == 0 {
		return nil, fmt.Errorf("collector: no codes")
	}
	if client == nil {
		client = http.DefaultClient
	}
	url := "https://qt.gtimg.cn/q=" + strings.Join(codes, ",")
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) jijin/0.1")
	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("collector: tencent request: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("collector: tencent status %d", resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return nil, err
	}
	return ParseTencentQuotes(body)
}

// ParseTencentQuotes decodes a GB18030 response from qt.gtimg.cn.
func ParseTencentQuotes(body []byte) ([]TencentQuote, error) {
	decoded, err := simplifiedchinese.GB18030.NewDecoder().Bytes(body)
	if err != nil {
		return nil, fmt.Errorf("collector: decode gb18030: %w", err)
	}
	var out []TencentQuote
	for _, line := range strings.Split(string(decoded), "\n") {
		line = strings.TrimSpace(line)
		if !strings.HasPrefix(line, "v_") {
			continue
		}
		eq := strings.IndexByte(line, '=')
		if eq < 0 {
			continue
		}
		raw := strings.Trim(strings.TrimSpace(line[eq+1:]), `";`)
		fields := strings.Split(raw, "~")
		if len(fields) < 35 {
			continue
		}
		q := TencentQuote{
			Name:       fields[1],
			Code:       fields[2],
			Price:      atof(fields, 3),
			PrevClose:  atof(fields, 4),
			Open:       atof(fields, 5),
			VolumeHand: atof(fields, 6),
			Timestamp:  fields[30],
			Change:     atof(fields, 31),
			ChangePct:  atof(fields, 32),
			High:       atof(fields, 33),
			Low:        atof(fields, 34),
			AmountWan:  atof(fields, 37),
			Turnover:   atof(fields, 38),
			PE:         atof(fields, 39),
			MarketCap:  atof(fields, 44),
			FloatCap:   atof(fields, 45),
		}
		if q.Code != "" {
			out = append(out, q)
		}
	}
	return out, nil
}

func atof(fields []string, i int) float64 {
	if i < 0 || i >= len(fields) {
		return 0
	}
	v, _ := strconv.ParseFloat(strings.TrimSpace(fields[i]), 64)
	return v
}
