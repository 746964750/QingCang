package collector

import "testing"

func TestParseFundHoldingsRealLayout(t *testing.T) {
	body := []byte(`var apidata={ content:"<div><h4><label>2026年3季度股票投资明细</label><label>截止至：<font class='px12'>2026-09-30</font></label></h4><table><thead><tr><th>序号</th><th>股票代码</th><th>股票名称</th><th>最新价</th><th>涨跌幅</th><th>相关资讯</th><th>占净值<br />比例</th><th>持股数</th><th>持仓市值</th></tr></thead><tbody><tr><td>1</td><td><a>300308</a></td><td class='tol'><a>中际旭创</a></td><td class='tor'></td><td class='tor'></td><td class='xglj'><a>变动详情</a></td><td class='tor'>5.26%</td><td>123.45</td><td>6789.00</td></tr><tr><td>2</td><td><a>688361</a></td><td class='tol'><a>中科飞测</a></td><td class='tor'></td><td class='tor'></td><td class='xglj'></td><td class='tor'>5.10%</td><td>88.00</td><td>4567.00</td></tr></tbody></table></div>"};`)
	rows, report, err := ParseFundHoldings(body, "510300")
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if report != "2026-09-30" {
		t.Fatalf("report = %q, want 2026-09-30", report)
	}
	if len(rows) != 2 {
		t.Fatalf("rows = %d, want 2", len(rows))
	}
	if rows[0].StockCode != "300308" || rows[0].StockName != "中际旭创" || rows[0].Weight != 5.26 {
		t.Fatalf("first row = %+v", rows[0])
	}
}
