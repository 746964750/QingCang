package collector

import (
	"strings"
	"testing"
)

func TestParseEastmoneyRSS(t *testing.T) {
	body := []byte("\xef\xbb\xbf" + `<?xml version="1.0" encoding="utf-8"?>
<rss version="2.0"><channel>
<item>
  <title>央行开展逆回购操作</title>
  <link>https://finance.eastmoney.com/a/202611301234.html?utm_source=rss</link>
  <description><![CDATA[<p>公开市场净投放<b>500亿元</b>。</p>]]></description>
  <pubDate>Mon, 30 Nov 2026 10:00:00 +0800</pubDate>
  <guid>em-1</guid>
</item>
<item><title></title><link>https://example.com/skip</link></item>
</channel></rss>`)
	rows, err := ParseEastmoneyRSS(body, 10)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if len(rows) != 1 {
		t.Fatalf("rows=%d", len(rows))
	}
	if rows[0].Source != "eastmoney_rss" || rows[0].Title != "央行开展逆回购操作" {
		t.Fatalf("unexpected row: %+v", rows[0])
	}
	if !strings.Contains(rows[0].Summary, "净投放") || strings.Contains(rows[0].Summary, "<") {
		t.Fatalf("summary not cleaned: %q", rows[0].Summary)
	}
	if rows[0].PublishedAt != "2026-11-30T10:00:00+08:00" {
		t.Fatalf("published=%q", rows[0].PublishedAt)
	}
}

func TestParseSinaNews(t *testing.T) {
	body := []byte(`{"result":{"status":{"code":0,"msg":"ok"},"data":{"feed":{"list":[
	{"id":101,"rich_text":"【沪深两市成交额突破万亿】截至收盘，成交额合计1.2万亿元。","create_time":"2026-11-30 14:55:00","docurl":"https://finance.sina.com.cn/1.shtml","ext":""},
	{"id":102,"rich_text":"没有方括号的快讯。第二句。","create_time":"2026-11-30 14:56:00","docurl":"","ext":"{\"docurl\":\"https://finance.sina.com.cn/2.shtml\"}"}
	]}}}}`)
	rows, err := ParseSinaNews(body, 10)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if len(rows) != 2 {
		t.Fatalf("rows=%d", len(rows))
	}
	if rows[0].Title != "沪深两市成交额突破万亿" || rows[0].URL == "" {
		t.Fatalf("first row: %+v", rows[0])
	}
	if rows[1].URL != "https://finance.sina.com.cn/2.shtml" {
		t.Fatalf("ext url fallback failed: %+v", rows[1])
	}
	if rows[0].PublishedAt != "2026-11-30T14:55:00+08:00" {
		t.Fatalf("published=%q", rows[0].PublishedAt)
	}
}

func TestParseSinaNewsStatusError(t *testing.T) {
	_, err := ParseSinaNews([]byte(`{"result":{"status":{"code":1001,"msg":"bad"}}}`), 10)
	if err == nil || !strings.Contains(err.Error(), "1001") {
		t.Fatalf("want status error, got %v", err)
	}
}

func TestParseCLSNews(t *testing.T) {
	body := []byte(`{"errno":0,"msg":"ok","data":{"roll_data":[
	{"id":9001,"title":"财联社电报：A股收盘","content":"沪指收涨1.2%。","brief":"","ctime":1796020800,"shareurl":""},
	{"id":9002,"title":"","content":"没有标题时用正文首段作为标题","brief":"","ctime":1796020900,"shareurl":"https://www.cls.cn/detail/9002"}
	]}}`)
	rows, err := ParseCLSNews(body, 10)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if len(rows) != 2 {
		t.Fatalf("rows=%d", len(rows))
	}
	if rows[0].URL != "https://www.cls.cn/detail/9001" {
		t.Fatalf("default url: %+v", rows[0])
	}
	if rows[1].Title == "" {
		t.Fatalf("title fallback failed: %+v", rows[1])
	}
	if rows[0].Source != "cls_roll" || rows[0].SourceID != "9001" {
		t.Fatalf("source fields: %+v", rows[0])
	}
}

func TestParseCLSNewsErrno(t *testing.T) {
	_, err := ParseCLSNews([]byte(`{"errno":"-1","msg":"sign error"}`), 10)
	if err == nil || !strings.Contains(err.Error(), "sign error") {
		t.Fatalf("want errno error, got %v", err)
	}
}

func TestCLSSignDeterministic(t *testing.T) {
	q := "app=CailianpressWeb&category=&last_time=&os=web&refresh_type=1&rn=20&sv=7.7.5"
	a := clsSign(q)
	b := clsSign(q)
	if len(a) != 32 || a != b {
		t.Fatalf("sign=%q len=%d", a, len(a))
	}
	if clsSign(q+"&x=1") == a {
		t.Fatal("sign should change with query")
	}
}

func TestNormalizeNewsURL(t *testing.T) {
	cases := map[string]string{
		"https://x.com/a?utm_source=rss&id=2#frag": "https://x.com/a?id=2",
		"https://x.com/a?spm=abc":                  "https://x.com/a",
		"  https://x.com/a  ":                      "https://x.com/a",
	}
	for in, want := range cases {
		if got := NormalizeNewsURL(in); got != want {
			t.Fatalf("NormalizeNewsURL(%q)=%q want %q", in, got, want)
		}
	}
}
