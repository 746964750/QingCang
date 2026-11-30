package collector

import (
	"strings"
	"testing"

	"golang.org/x/text/encoding/simplifiedchinese"
)

func TestParseTencentQuotesGBK(t *testing.T) {
	fields := make([]string, 46)
	fields[0] = "1"
	fields[1] = "沪深300ETF华泰柏瑞"
	fields[2] = "510300"
	fields[3] = "4.162"
	fields[4] = "3.959"
	fields[5] = "3.973"
	fields[6] = "30280345"
	fields[30] = "20261127161500"
	fields[31] = "0.203"
	fields[32] = "5.13"
	fields[33] = "4.162"
	fields[34] = "3.958"
	fields[37] = "12345.67"
	fields[38] = "1.23"
	fields[39] = "12.5"
	fields[44] = "1234.5"
	fields[45] = "1200.1"

	line := `v_sh510300="` + strings.Join(fields, "~") + `";`
	encoded, err := simplifiedchinese.GB18030.NewEncoder().Bytes([]byte(line))
	if err != nil {
		t.Fatalf("encode fixture: %v", err)
	}

	quotes, err := ParseTencentQuotes(encoded)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if len(quotes) != 1 {
		t.Fatalf("got %d quotes, want 1", len(quotes))
	}
	q := quotes[0]
	if q.Name != "沪深300ETF华泰柏瑞" {
		t.Fatalf("name = %q", q.Name)
	}
	if q.Code != "510300" || q.Price != 4.162 || q.ChangePct != 5.13 {
		t.Fatalf("unexpected quote: %+v", q)
	}
	if q.MarketCap != 1234.5 || q.Timestamp != "20261127161500" {
		t.Fatalf("field mapping error: %+v", q)
	}
}

func TestParseTencentQuotesIgnoresNoise(t *testing.T) {
	body := []byte("garbage\nv_bad=\"1~2~\";\n")
	quotes, err := ParseTencentQuotes(body)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if len(quotes) != 0 {
		t.Fatalf("got %d quotes, want 0", len(quotes))
	}
}
