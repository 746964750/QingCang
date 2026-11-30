package collector

import "testing"

func TestIsExchangeTradedFund(t *testing.T) {
	cases := map[string]bool{
		"510300": true,
		"159915": true,
		"161725": true,
		"501050": true,
		"588000": true,
		"000001": false,
		"005827": false,
		"110022": false,
		"":       false,
	}
	for code, want := range cases {
		if got := IsExchangeTradedFund(code); got != want {
			t.Errorf("IsExchangeTradedFund(%q)=%v want %v", code, got, want)
		}
	}
}

func TestTencentSymbol(t *testing.T) {
	cases := map[string]string{
		"600519": "sh600519",
		"510300": "sh510300",
		"000001": "sz000001",
		"159915": "sz159915",
		"830799": "bj830799",
		"00700":  "hk00700",
		"09988":  "hk09988",
	}
	for code, want := range cases {
		if got := TencentSymbol(code); got != want {
			t.Errorf("TencentSymbol(%q)=%q want %q", code, got, want)
		}
	}
}

func TestParseFundHoldingsIncludesHongKong(t *testing.T) {
	body := []byte(`var apidata={ content:"<div><h4><label>2026年3季度股票投资明细</label><label>截止至：<font class='px12'>2026-09-30</font></label></h4><table><thead><tr><th>序号</th><th>股票代码</th><th>股票名称</th><th>最新价</th><th>涨跌幅</th><th>相关资讯</th><th>占净值<br />比例</th><th>持股数</th><th>持仓市值</th></tr></thead><tbody><tr><td>1</td><td><a>00700</a></td><td class='tol'><a>腾讯控股</a></td><td class='tor'></td><td class='tor'></td><td class='xglj'></td><td class='tor'>9.52%</td><td>100.00</td><td>5000.00</td></tr><tr><td>2</td><td><a>600519</a></td><td class='tol'><a>贵州茅台</a></td><td class='tor'></td><td class='tor'></td><td class='xglj'></td><td class='tor'>8.10%</td><td>10.00</td><td>4000.00</td></tr></tbody></table></div>"};`)
	rows, _, err := ParseFundHoldings(body, "005827")
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if len(rows) != 2 || rows[0].StockCode != "00700" || rows[0].StockName != "腾讯控股" {
		t.Fatalf("rows=%+v", rows)
	}
}

func TestParseSinaSectorQuotes(t *testing.T) {
	body := []byte(`var S_Finance_bankuai_sinaindustry = {"new_blhy":"new_blhy,玻璃行业,19,13.15,0.50,4.0075,1,2,sz002623,10.01,20.00,1.82,福耀玻璃","new_dzqj":"new_dzqj,电子器件,152,21.81,1.15,5.5767,3,4,sz300115,20.00,29.22,4.87,长盈精密"};`)
	rows := ParseSinaSectorQuotes(body)
	if len(rows) != 2 {
		t.Fatalf("rows=%d want 2", len(rows))
	}
	if rows[0].Code != "new_blhy" || rows[0].Name != "玻璃行业" || rows[0].ChangePct != 4.0075 {
		t.Fatalf("unexpected first row: %+v", rows[0])
	}
}

func TestParseStockIndustries(t *testing.T) {
	body := []byte(`{"rc":0,"data":{"total":3,"diff":[{"f12":"600519","f14":"贵州茅台","f100":"白酒Ⅱ"},{"f12":"000858","f14":"五 粮 液","f100":"白酒Ⅱ"},{"f12":"00700","f14":"腾讯控股","f100":"-"}]}}`)
	rows, err := ParseStockIndustries(body)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if len(rows) != 2 {
		t.Fatalf("rows=%d want 2", len(rows))
	}
	if rows[0].Code != "600519" || rows[0].Industry != "白酒Ⅱ" {
		t.Fatalf("unexpected row: %+v", rows[0])
	}
}

func TestPush2SecID(t *testing.T) {
	cases := map[string]string{
		"600519": "1.600519",
		"510300": "1.510300",
		"000858": "0.000858",
		"300750": "0.300750",
		"830799": "0.830799",
	}
	for code, want := range cases {
		if got := push2SecID(code); got != want {
			t.Errorf("push2SecID(%q)=%q want %q", code, got, want)
		}
	}
}
