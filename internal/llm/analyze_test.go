package llm

import (
	"strings"
	"testing"
)

func validNews() NewsInput {
	return NewsInput{
		ID:      42,
		Source:  "cls_roll",
		Title:   "央行宣布降准0.5个百分点",
		Content: "央行决定于本月十五日下调金融机构存款准备金率0.5个百分点，释放长期资金约1万亿元。",
	}
}

func validFunds() []FundInput {
	return []FundInput{{Code: "110022", Name: "易方达消费行业股票"}}
}

func TestParseAnalysisValidWithEvidence(t *testing.T) {
	raw := "```json\n" + `{
		"news_id": 0,
		"sentiment": "利好",
		"strength": 4,
		"horizon": "短期",
		"affected_funds": [{"fund_code":"110022","fund_name":"","impact":"利好","link_path":"/fund/110022","relevance":0.8}],
		"affected_sectors": [{"name":"银行","type":"行业","impact":"利好"}],
		"reasoning": "降准释放长期流动性，银行负债成本下降，同时提升市场风险偏好，对权益类基金构成短期支撑。",
		"evidence_quotes": [{"quote":"下调金融机构存款准备金率0.5个百分点","position":"正文"}],
		"confidence": 0.82,
		"action_hint": "观察"
	}` + "\n```"
	a, err := ParseAnalysis(raw, validNews(), validFunds())
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if a.NewsID != 42 {
		t.Fatalf("news id overwritten: %d", a.NewsID)
	}
	if a.AffectedFunds[0].FundName != "易方达消费行业股票" {
		t.Fatalf("fund name not filled: %+v", a.AffectedFunds[0])
	}
	if a.Confidence != 0.82 {
		t.Fatalf("confidence=%v", a.Confidence)
	}
}

func TestParseAnalysisDowngradesWithoutEvidence(t *testing.T) {
	raw := `{
		"news_id": 1, "sentiment": "中性", "strength": 2, "horizon": "短期",
		"affected_funds": [], "affected_sectors": [],
		"reasoning": "这条新闻没有提供明确的因果依据，只能判断为中性事件，需要更多数据验证实际影响。",
		"evidence_quotes": [], "confidence": 0.9, "action_hint": "不适用"
	}`
	a, err := ParseAnalysis(raw, validNews(), validFunds())
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if a.Confidence != 0.3 {
		t.Fatalf("confidence should downgrade to 0.3, got %v", a.Confidence)
	}
}

func TestParseAnalysisRejectsFabricatedEvidence(t *testing.T) {
	raw := `{
		"news_id": 1, "sentiment": "利好", "strength": 3, "horizon": "短期",
		"affected_funds": [], "affected_sectors": [],
		"reasoning": "新闻内容与引用不一致时必须拒绝，这条推理本身长度足够三十个字符用于通过长度检查。",
		"evidence_quotes": [{"quote":"央行加息两个百分点","position":"正文"}],
		"confidence": 0.8, "action_hint": "观察"
	}`
	_, err := ParseAnalysis(raw, validNews(), validFunds())
	if err == nil || !strings.Contains(err.Error(), "quote_not_found") {
		t.Fatalf("want quote_not_found, got %v", err)
	}
}

func TestParseAnalysisRejectsUnknownFund(t *testing.T) {
	raw := `{
		"news_id": 1, "sentiment": "利好", "strength": 3, "horizon": "短期",
		"affected_funds": [{"fund_code":"000001","fund_name":"未知","impact":"利好","link_path":"/x","relevance":0.5}],
		"affected_sectors": [],
		"reasoning": "只能引用持仓白名单内的基金，未知基金代码必须被本地校验器拒绝并返回明确错误。",
		"evidence_quotes": [{"quote":"下调金融机构存款准备金率0.5个百分点","position":"正文"}],
		"confidence": 0.6, "action_hint": "观察"
	}`
	_, err := ParseAnalysis(raw, validNews(), validFunds())
	if err == nil || !strings.Contains(err.Error(), "unknown fund") {
		t.Fatalf("want unknown fund, got %v", err)
	}
}

func TestParseAnalysisRejectsBadEnums(t *testing.T) {
	cases := []string{
		`{"sentiment":"看多","strength":3,"horizon":"短期","affected_funds":[],"affected_sectors":[],"reasoning":"这条推理长度足够三十个字符用于通过最小长度校验，但情绪枚举非法。","evidence_quotes":[],"confidence":0.2,"action_hint":"观察"}`,
		`{"sentiment":"利好","strength":9,"horizon":"短期","affected_funds":[],"affected_sectors":[],"reasoning":"这条推理长度足够三十个字符用于通过最小长度校验，但强度超出范围。","evidence_quotes":[],"confidence":0.2,"action_hint":"观察"}`,
		`{"sentiment":"利好","strength":3,"horizon":"短期","affected_funds":[],"affected_sectors":[],"reasoning":"这条推理长度足够三十个字符用于通过最小长度校验，但动作提示非法。","evidence_quotes":[],"confidence":0.2,"action_hint":"买入"}`,
	}
	for i, raw := range cases {
		if _, err := ParseAnalysis(raw, validNews(), validFunds()); err == nil {
			t.Fatalf("case %d should fail", i)
		}
	}
}
