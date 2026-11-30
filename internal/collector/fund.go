package collector

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"html"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
)

const fundUA = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) jijin/0.1"

// FundValuation is one row from FundValuationLast.
type FundValuation struct {
	Code        string  `json:"code"`
	Name        string  `json:"name"`
	EstNav      float64 `json:"estNav"`
	EstReturn   float64 `json:"estReturn"`
	EstTime     string  `json:"estTime"`
	HasEstimate bool    `json:"hasEstimate"`
	Nav         float64 `json:"nav"`
	NavDate     string  `json:"navDate"`
}

// FundNavPoint is one official NAV history point.
type FundNavPoint struct {
	Date        string  `json:"date"`
	Nav         float64 `json:"nav"`
	AccNav      float64 `json:"accNav"`
	DailyReturn float64 `json:"dailyReturn"`
}

// FundBaseInfo is the subset of FundBaseTypeInformation we keep.
type FundBaseInfo struct {
	Code          string
	Name          string
	Type          string
	Company       string
	Manager       string
	Scale         float64 // 亿元
	EstablishDate string
	FeeBuy        float64
	FeeSell       float64
}

// FetchFundValuations fetches the latest intraday valuations in one batch.
func FetchFundValuations(ctx context.Context, client *http.Client, codes []string) ([]FundValuation, error) {
	if len(codes) == 0 {
		return nil, fmt.Errorf("collector: no fund codes")
	}
	if len(codes) > 50 {
		codes = codes[:50]
	}
	q := url.Values{}
	q.Set("FCODES", strings.Join(codes, ","))
	q.Set("FIELDS", "FCODE,SHORTNAME,GSZZL,GZTIME,GSZ,NAV,PDATE")
	var lastErr error
	for _, host := range []string{"https://fundcomapi.tiantianfunds.com", "https://fundcomapi.eastmoney.com"} {
		body, err := fetchFundBody(ctx, client, host+"/mm/newCore/FundValuationLast?"+q.Encode(), "")
		if err != nil {
			lastErr = err
			continue
		}
		out, err := ParseFundValuations(body)
		if err == nil {
			return out, nil
		}
		lastErr = err
	}
	return nil, fmt.Errorf("collector: fund valuation: %w", lastErr)
}

// ParseFundValuations parses FundValuationLast JSON.
func ParseFundValuations(body []byte) ([]FundValuation, error) {
	var env struct {
		Data []struct {
			FCode  string      `json:"FCODE"`
			Name   string      `json:"SHORTNAME"`
			GSZ    json.Number `json:"GSZ"`
			GSZZL  json.Number `json:"GSZZL"`
			GZTime *string     `json:"GZTIME"`
			NAV    json.Number `json:"NAV"`
			PDate  string      `json:"PDATE"`
		} `json:"data"`
		Success bool `json:"success"`
	}
	dec := json.NewDecoder(bytes.NewReader(body))
	dec.UseNumber()
	if err := dec.Decode(&env); err != nil {
		return nil, fmt.Errorf("collector: decode fund valuation: %w", err)
	}
	out := make([]FundValuation, 0, len(env.Data))
	for _, d := range env.Data {
		v := FundValuation{Code: d.FCode, Name: d.Name, Nav: numFloat(d.NAV), NavDate: d.PDate}
		if d.GZTime != nil {
			v.EstTime = *d.GZTime
		}
		if d.GSZ.String() != "" && d.GSZ.String() != "null" {
			v.EstNav = numFloat(d.GSZ)
			v.EstReturn = numFloat(d.GSZZL)
			v.HasEstimate = v.EstNav > 0
		}
		if v.Code != "" {
			out = append(out, v)
		}
	}
	return out, nil
}

// FetchFundNavHistory fetches one page of official NAV history (newest first).
func FetchFundNavHistory(ctx context.Context, client *http.Client, code string, pageIndex, pageSize int) ([]FundNavPoint, int, error) {
	if pageIndex <= 0 {
		pageIndex = 1
	}
	if pageSize <= 0 {
		pageSize = 20
	}
	q := url.Values{}
	q.Set("fundCode", code)
	q.Set("pageIndex", strconv.Itoa(pageIndex))
	q.Set("pageSize", strconv.Itoa(pageSize))
	endpoint := "https://api.fund.eastmoney.com/f10/lsjz?" + q.Encode()
	body, err := fetchFundBody(ctx, client, endpoint, "https://fundf10.eastmoney.com/")
	if err != nil {
		return nil, 0, err
	}
	return ParseFundNavHistory(body)
}

// ParseFundNavHistory parses lsjz JSON.
func ParseFundNavHistory(body []byte) ([]FundNavPoint, int, error) {
	var env struct {
		Data struct {
			List []struct {
				FSRQ  string `json:"FSRQ"`
				DWJZ  string `json:"DWJZ"`
				LJJZ  string `json:"LJJZ"`
				JZZZL string `json:"JZZZL"`
			} `json:"LSJZList"`
		} `json:"Data"`
		TotalCount int `json:"TotalCount"`
		ErrCode    int `json:"ErrCode"`
	}
	if err := json.Unmarshal(body, &env); err != nil {
		return nil, 0, fmt.Errorf("collector: decode nav history: %w", err)
	}
	out := make([]FundNavPoint, 0, len(env.Data.List))
	for _, r := range env.Data.List {
		if r.FSRQ == "" {
			continue
		}
		out = append(out, FundNavPoint{Date: r.FSRQ, Nav: parseFloat(r.DWJZ), AccNav: parseFloat(r.LJJZ), DailyReturn: parseFloat(r.JZZZL)})
	}
	return out, env.TotalCount, nil
}

// FetchFundBase fetches fund profile fields.
func FetchFundBase(ctx context.Context, client *http.Client, code string) (FundBaseInfo, error) {
	q := url.Values{}
	q.Set("FCODE", code)
	q.Set("deviceid", "1")
	q.Set("plat", "Android")
	q.Set("product", "EFund")
	q.Set("version", "6.2.8")
	body, err := fetchFundBody(ctx, client, "https://fundmobapi.eastmoney.com/FundMApi/FundBaseTypeInformation.ashx?"+q.Encode(), "https://fund.eastmoney.com/")
	if err != nil {
		return FundBaseInfo{}, err
	}
	return ParseFundBase(body, code)
}

// ParseFundBase parses FundBaseTypeInformation JSON.
func ParseFundBase(body []byte, code string) (FundBaseInfo, error) {
	var env struct {
		Datas map[string]any `json:"Datas"`
	}
	if err := json.Unmarshal(body, &env); err != nil {
		return FundBaseInfo{}, fmt.Errorf("collector: decode fund base: %w", err)
	}
	d := env.Datas
	if d == nil {
		return FundBaseInfo{}, fmt.Errorf("collector: fund base empty for %s", code)
	}
	scale := anyFloat(d["ENDNAV"]) / 1e8
	return FundBaseInfo{
		Code:          code,
		Name:          anyString(d["SHORTNAME"]),
		Type:          anyString(d["FTYPE"]),
		Company:       anyString(d["JJGS"]),
		Manager:       anyString(d["JJJL"]),
		Scale:         scale,
		EstablishDate: normalizeDate(anyString(d["ISSBDATE"])),
		FeeBuy:        parsePercent(anyString(d["RATE"])),
		FeeSell:       parsePercent(anyString(d["SOURCERATE"])),
	}, nil
}

// FundSearchResult is one autocomplete row.
type FundSearchResult struct {
	Code    string `json:"code"`
	Name    string `json:"name"`
	Type    string `json:"type"`
	Company string `json:"company"`
}

// SearchFunds queries Eastmoney's fund suggestion endpoint.
func SearchFunds(ctx context.Context, client *http.Client, keyword string) ([]FundSearchResult, error) {
	keyword = strings.TrimSpace(keyword)
	if keyword == "" {
		return nil, nil
	}
	q := url.Values{}
	q.Set("m", "1")
	q.Set("key", keyword)
	body, err := fetchFundBody(ctx, client, "https://fundsuggest.eastmoney.com/FundSearch/api/FundSearchAPI.ashx?"+q.Encode(), "https://fund.eastmoney.com/")
	if err != nil {
		return nil, err
	}
	var env struct {
		Datas []struct {
			Code         string `json:"CODE"`
			Name         string `json:"NAME"`
			FundBaseInfo struct {
				Type    string `json:"FTYPE"`
				Company string `json:"JJGS"`
			} `json:"FundBaseInfo"`
		} `json:"Datas"`
	}
	if err := json.Unmarshal(body, &env); err != nil {
		return nil, fmt.Errorf("collector: decode fund search: %w", err)
	}
	out := make([]FundSearchResult, 0, len(env.Datas))
	for _, d := range env.Datas {
		if d.Code == "" {
			continue
		}
		out = append(out, FundSearchResult{Code: d.Code, Name: d.Name, Type: d.FundBaseInfo.Type, Company: d.FundBaseInfo.Company})
		if len(out) >= 20 {
			break
		}
	}
	return out, nil
}

// FetchFundHoldings fetches the newest quarterly top-ten holdings.
func FetchFundHoldings(ctx context.Context, client *http.Client, code string) ([]HoldingRow, string, error) {
	q := url.Values{}
	q.Set("type", "jjcc")
	q.Set("code", code)
	q.Set("topline", "10")
	q.Set("year", "")
	q.Set("month", "")
	q.Set("rt", "0.1")
	endpoint := "https://fundf10.eastmoney.com/FundArchivesDatas.aspx?" + q.Encode()
	body, err := fetchFundBody(ctx, client, endpoint, "https://fundf10.eastmoney.com/ccmx_"+code+".html")
	if err != nil {
		return nil, "", err
	}
	return ParseFundHoldings(body, code)
}

// HoldingRow is one disclosed holding.
type HoldingRow struct {
	StockCode string  `json:"stockCode"`
	StockName string  `json:"stockName"`
	Weight    float64 `json:"weight"`
}

var (
	reportDateRe = regexp.MustCompile(`截止至[：:]\s*(\d{4}-\d{2}-\d{2})`)
	trRe         = regexp.MustCompile(`(?is)<tr[^>]*>(.*?)</tr>`)
	tdRe         = regexp.MustCompile(`(?is)<td[^>]*>(.*?)</td>`)
	tagRe        = regexp.MustCompile(`(?s)<[^>]+>`)
)

// ParseFundHoldings parses the JS+HTML table returned by FundArchivesDatas.
func ParseFundHoldings(body []byte, code string) ([]HoldingRow, string, error) {
	text := string(body)
	report := ""
	plain := html.UnescapeString(tagRe.ReplaceAllString(text, ""))
	if m := reportDateRe.FindStringSubmatch(plain); len(m) == 2 {
		report = m[1]
	}
	type rowCells []string
	var rows []rowCells
	for _, tr := range trRe.FindAllStringSubmatch(text, -1) {
		tds := tdRe.FindAllStringSubmatch(tr[1], -1)
		if len(tds) < 4 {
			continue
		}
		cells := make([]string, len(tds))
		for i, td := range tds {
			cells[i] = strings.TrimSpace(html.UnescapeString(tagRe.ReplaceAllString(td[1], "")))
		}
		rows = append(rows, cells)
	}
	weightCol := 6
	for _, cells := range rows {
		for i, cell := range cells {
			if strings.Contains(cell, "占净值") {
				weightCol = i
				break
			}
		}
	}
	var out []HoldingRow
	for _, cells := range rows {
		if len(cells) <= weightCol {
			continue
		}
		stockCode := cells[1]
		if !regexp.MustCompile(`^\d{5,6}$`).MatchString(stockCode) {
			continue
		}
		weight := parsePercent(cells[weightCol])
		if weight <= 0 {
			continue
		}
		out = append(out, HoldingRow{StockCode: stockCode, StockName: cells[2], Weight: weight})
		if len(out) >= 10 {
			break
		}
	}
	if report == "" {
		// Fallback: derive from "2026年3季度" heading.
		re := regexp.MustCompile(`(\d{4})年(\d)季度`)
		if m := re.FindStringSubmatch(text); len(m) == 3 {
			year, _ := strconv.Atoi(m[1])
			q, _ := strconv.Atoi(m[2])
			month := q * 3
			day := 31
			if month == 6 || month == 9 {
				day = 30
			}
			report = fmt.Sprintf("%04d-%02d-%02d", year, month, day)
		}
	}
	if len(out) == 0 {
		return nil, report, fmt.Errorf("collector: no holdings parsed for %s", code)
	}
	return out, report, nil
}

func fetchFundBody(ctx context.Context, client *http.Client, endpoint, referer string) ([]byte, error) {
	if client == nil {
		client = &http.Client{Timeout: 20 * time.Second}
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", fundUA)
	if referer != "" {
		req.Header.Set("Referer", referer)
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("collector: status %d", resp.StatusCode)
	}
	return io.ReadAll(io.LimitReader(resp.Body, 8<<20))
}

func parseFloat(v string) float64 {
	f, _ := strconv.ParseFloat(strings.TrimSpace(v), 64)
	return f
}

func parsePercent(v string) float64 {
	v = strings.TrimSpace(strings.TrimSuffix(v, "%"))
	return parseFloat(v)
}

func anyString(v any) string {
	switch x := v.(type) {
	case string:
		return x
	case float64:
		return strconv.FormatFloat(x, 'f', -1, 64)
	case json.Number:
		return x.String()
	default:
		return ""
	}
}

func anyFloat(v any) float64 {
	switch x := v.(type) {
	case float64:
		return x
	case string:
		return parseFloat(x)
	case json.Number:
		f, _ := x.Float64()
		return f
	default:
		return 0
	}
}

func normalizeDate(v string) string {
	if len(v) >= 10 {
		return v[:10]
	}
	return v
}
