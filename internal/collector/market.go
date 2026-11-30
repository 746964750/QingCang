package collector

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"golang.org/x/text/encoding/simplifiedchinese"
)

// ETFQuote is one exchange-traded fund price. It is a market quote, never an
// official NAV, so callers must keep it out of cost and realized P&L.
type ETFQuote struct {
	Code   string  `json:"code"`
	TS     string  `json:"ts"`
	Price  float64 `json:"price"`
	PctChg float64 `json:"pctChg"`
	Volume float64 `json:"volume"` // hands
	Amount float64 `json:"amount"` // yuan
}

// StockQuote is one stock's real-time move used by the holdings estimator.
type StockQuote struct {
	Code   string
	Price  float64
	Return float64 // percent
}

// TencentSymbol maps a bare A-share/ETF/fund code to the exchange prefix
// expected by qt.gtimg.cn. Shanghai: 5/6/9; Shenzhen: 0/1/2/3; Beijing: 4/8;
// Hong Kong five-digit codes: hk. Unknown six-digit codes default to Shenzhen,
// which is the least surprising choice for funds and never used for an
// accounting decision.
func TencentSymbol(code string) string {
	code = strings.TrimSpace(code)
	if len(code) == 5 {
		return "hk" + code
	}
	if len(code) != 6 {
		return "sz" + code
	}
	switch code[0] {
	case '5', '6', '9':
		return "sh" + code
	case '4', '8':
		return "bj" + code
	default:
		return "sz" + code
	}
}

// FetchStockQuotes returns a code -> quote map for disclosed holdings.
// Missing quotes are simply absent from the map; the estimator treats them
// as uncovered instead of guessing a zero return.
func FetchStockQuotes(ctx context.Context, client *http.Client, codes []string) (map[string]StockQuote, error) {
	unique := uniqueCodes(codes)
	if len(unique) == 0 {
		return map[string]StockQuote{}, nil
	}
	symbols := make([]string, 0, len(unique))
	for _, code := range unique {
		symbols = append(symbols, TencentSymbol(code))
	}
	quotes, err := FetchTencentQuotes(ctx, client, symbols)
	if err != nil {
		return nil, err
	}
	out := make(map[string]StockQuote, len(quotes))
	for _, q := range quotes {
		out[q.Code] = StockQuote{Code: q.Code, Price: q.Price, Return: q.ChangePct}
	}
	return out, nil
}

// StockIndustry is one stock's Shenwan industry from push2 field f100.
type StockIndustry struct {
	Code     string `json:"code"`
	Name     string `json:"name"`
	Industry string `json:"industry"`
}

// FetchStockIndustries returns code -> industry for A-share holdings. One
// batched ulist request per 50 codes keeps the look-through cheap enough to
// run with every advice refresh; Hong Kong codes are skipped because push2
// reports their industry only through a different market namespace.
func FetchStockIndustries(ctx context.Context, client *http.Client, codes []string) (map[string]string, error) {
	if client == nil {
		client = http.DefaultClient
	}
	unique := uniqueCodes(codes)
	secids := make([]string, 0, len(unique))
	for _, code := range unique {
		if len(code) != 6 {
			continue
		}
		secids = append(secids, push2SecID(code))
	}
	out := make(map[string]string, len(secids))
	for start := 0; start < len(secids); start += 50 {
		end := start + 50
		if end > len(secids) {
			end = len(secids)
		}
		q := url.Values{}
		q.Set("fltt", "2")
		q.Set("invt", "2")
		q.Set("secids", strings.Join(secids[start:end], ","))
		q.Set("fields", "f12,f14,f100")
		endpoint := "https://push2.eastmoney.com/api/qt/ulist.np/get?" + q.Encode()
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
		if err != nil {
			return out, err
		}
		req.Header.Set("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) jijin/0.1")
		resp, err := client.Do(req)
		if err != nil {
			return out, fmt.Errorf("collector: stock industry batch %d: %w", start/50+1, err)
		}
		body, readErr := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
		_ = resp.Body.Close()
		if readErr != nil {
			return out, readErr
		}
		if resp.StatusCode != http.StatusOK {
			return out, fmt.Errorf("collector: stock industry batch %d status %d", start/50+1, resp.StatusCode)
		}
		rows, perr := ParseStockIndustries(body)
		if perr != nil {
			return out, perr
		}
		for _, row := range rows {
			if row.Industry != "" {
				out[row.Code] = row.Industry
			}
		}
	}
	return out, nil
}

// ParseStockIndustries decodes the ulist.np payload used by
// FetchStockIndustries. A missing or blank f100 is dropped instead of being
// mapped to "其他", so the caller can report an honest coverage number.
func ParseStockIndustries(body []byte) ([]StockIndustry, error) {
	var payload struct {
		Data struct {
			Diff []struct {
				Code     string `json:"f12"`
				Name     string `json:"f14"`
				Industry string `json:"f100"`
			} `json:"diff"`
		} `json:"data"`
	}
	if err := json.Unmarshal(body, &payload); err != nil {
		return nil, fmt.Errorf("collector: decode stock industries: %w", err)
	}
	out := make([]StockIndustry, 0, len(payload.Data.Diff))
	for _, row := range payload.Data.Diff {
		industry := strings.TrimSpace(row.Industry)
		if industry == "" || industry == "-" {
			continue
		}
		out = append(out, StockIndustry{Code: row.Code, Name: row.Name, Industry: industry})
	}
	return out, nil
}

// push2SecID maps a six-digit A-share code to the push2 market prefix:
// 1 for Shanghai, 0 for Shenzhen and Beijing.
func push2SecID(code string) string {
	switch code[0] {
	case '5', '6', '9':
		return "1." + code
	default:
		return "0." + code
	}
}

// IsExchangeTradedFund reports whether a six-digit fund code belongs to an
// exchange-traded fund/LOF. This guard matters because Tencent uses the same
// six-digit namespace for stocks: 000001 is both 华夏成长混合 and 平安银行.
// Only 15/16/18 (Shenzhen) and 50/51/52/56/58 (Shanghai) fund prefixes are
// allowed to reach the ETF quote path.
func IsExchangeTradedFund(code string) bool {
	code = strings.TrimSpace(code)
	if len(code) != 6 {
		return false
	}
	switch code[:2] {
	case "15", "16", "18", "50", "51", "52", "56", "58":
		return true
	default:
		return false
	}
}

// FetchETFQuotes fetches real-time prices for exchange-traded funds. It uses
// the Tencent endpoint because push2's clist is designed for lists and was
// path-rate-limited during S5; a single qt.gtimg.cn request accepts a batch.
func FetchETFQuotes(ctx context.Context, client *http.Client, codes []string) ([]ETFQuote, error) {
	filtered := make([]string, 0, len(codes))
	for _, code := range codes {
		if IsExchangeTradedFund(code) {
			filtered = append(filtered, code)
		}
	}
	unique := uniqueCodes(filtered)
	if len(unique) == 0 {
		return nil, nil
	}
	symbols := make([]string, 0, len(unique))
	for _, code := range unique {
		symbols = append(symbols, TencentSymbol(code))
	}
	quotes, err := FetchTencentQuotes(ctx, client, symbols)
	if err != nil {
		return nil, err
	}
	out := make([]ETFQuote, 0, len(quotes))
	for _, q := range quotes {
		out = append(out, ETFQuote{
			Code:   q.Code,
			TS:     quoteTimestamp(q.Timestamp),
			Price:  q.Price,
			PctChg: q.ChangePct,
			Volume: q.VolumeHand,
			Amount: q.AmountWan * 10000,
		})
	}
	return out, nil
}

// FetchSectorQuotes returns industry sector quotes. Push2 is the primary
// source; Sina's industry board is the fallback because the push2 edge has
// been intermittently closing connections (S5 probe, later repeated).
func FetchSectorQuotes(ctx context.Context, client *http.Client) ([]SectorQuote, error) {
	rows, err := fetchPush2SectorQuotes(ctx, client)
	if err == nil && len(rows) > 0 {
		return rows, nil
	}
	if fallback, ferr := FetchSinaSectorQuotes(ctx, client); ferr == nil && len(fallback) > 0 {
		return fallback, nil
	}
	if err != nil {
		return nil, err
	}
	return rows, nil
}

// fetchPush2SectorQuotes walks the five push2 pages needed for the 496
// industry sectors. pageSize 100 keeps each response small; the total is read
// from the first page so a future universe change cannot silently truncate
// the list.
func fetchPush2SectorQuotes(ctx context.Context, client *http.Client) ([]SectorQuote, error) {
	if client == nil {
		client = http.DefaultClient
	}
	const fs = "m:90+t:2"
	var out []SectorQuote
	total := -1
	for page := 1; page <= 10; page++ {
		q := url.Values{}
		q.Set("pn", strconv.Itoa(page))
		q.Set("pz", "100")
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
			return nil, err
		}
		req.Header.Set("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) jijin/0.1")
		resp, err := client.Do(req)
		if err != nil {
			return nil, fmt.Errorf("collector: sector page %d: %w", page, err)
		}
		body, readErr := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
		_ = resp.Body.Close()
		if readErr != nil {
			return nil, readErr
		}
		if resp.StatusCode != http.StatusOK {
			return nil, fmt.Errorf("collector: sector page %d status %d", page, resp.StatusCode)
		}
		rows, pageTotal, err := ParsePush2Sectors(body)
		if err != nil {
			return nil, fmt.Errorf("collector: sector page %d: %w", page, err)
		}
		if total < 0 {
			total = pageTotal
		}
		out = append(out, rows...)
		if len(rows) == 0 || len(out) >= total {
			break
		}
	}
	return out, nil
}

var sinaIndustryPair = regexp.MustCompile(`"([^"]+)"\s*:\s*"([^"]*)"`)

// FetchSinaSectorQuotes reads the Sina industry board (roughly 50 broad
// industries). The response is a GB18030 JavaScript object, not JSON:
//
//	var S_Finance_bankuai_sinaindustry = {"new_blhy":"new_blhy,玻璃行业,19,...,4.0075,..."}
//
// Fields after the code are: name, member count, average price, average
// change, change percent. Only code/name/percent are needed for the heat map.
func FetchSinaSectorQuotes(ctx context.Context, client *http.Client) ([]SectorQuote, error) {
	if client == nil {
		client = http.DefaultClient
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://vip.stock.finance.sina.com.cn/q/view/newSinaHy.php", nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) jijin/0.1")
	req.Header.Set("Referer", "https://finance.sina.com.cn/")
	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("collector: sina industry: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("collector: sina industry status %d", resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
	if err != nil {
		return nil, err
	}
	decoded, err := simplifiedchinese.GB18030.NewDecoder().Bytes(body)
	if err != nil {
		return nil, fmt.Errorf("collector: decode sina gb18030: %w", err)
	}
	return ParseSinaSectorQuotes(decoded), nil
}

// ParseSinaSectorQuotes parses the already-decoded UTF-8 JavaScript object
// returned by newSinaHy.php.
func ParseSinaSectorQuotes(decoded []byte) []SectorQuote {
	matches := sinaIndustryPair.FindAllStringSubmatch(string(decoded), -1)
	out := make([]SectorQuote, 0, len(matches))
	for _, m := range matches {
		fields := strings.Split(m[2], ",")
		if len(fields) < 6 {
			continue
		}
		name := strings.TrimSpace(fields[1])
		pct, perr := strconv.ParseFloat(strings.TrimSpace(fields[5]), 64)
		if name == "" || perr != nil {
			continue
		}
		out = append(out, SectorQuote{Code: m[1], Name: name, ChangePct: pct})
	}
	return out
}

// SectorTS returns a stable timestamp string for a batch of sector quotes.
// The upstream feed has no per-row timestamp, so the sample time is the
// honest value to persist.
func SectorTS(now time.Time) string { return now.Format("2006-01-02 15:04:05") }

func uniqueCodes(codes []string) []string {
	seen := make(map[string]bool, len(codes))
	out := make([]string, 0, len(codes))
	for _, code := range codes {
		code = strings.TrimSpace(code)
		if code == "" || seen[code] {
			continue
		}
		seen[code] = true
		out = append(out, code)
	}
	return out
}

func quoteTimestamp(raw string) string {
	if len(raw) == 14 {
		if t, err := time.ParseInLocation("20060102150405", raw, time.Local); err == nil {
			return t.Format("2006-01-02 15:04:05")
		}
	}
	return time.Now().Format("2006-01-02 15:04:05")
}
