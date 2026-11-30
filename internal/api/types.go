package api

import "jijin/internal/engine"

// Snapshot is the dashboard's single read model.
type Snapshot struct {
	TotalAsset          float64                  `json:"totalAsset"`
	TotalCost           float64                  `json:"totalCost"`
	TotalPnL            float64                  `json:"totalPnl"`
	TotalPct            float64                  `json:"totalPct"`
	DayPnL              float64                  `json:"dayPnl"`
	DayPct              float64                  `json:"dayPct"`
	EstPnL              float64                  `json:"estPnl"`
	EstPct              float64                  `json:"estPct"`
	Positions           []PositionSnapshot       `json:"positions"`
	Attribution         []engine.AttributionItem `json:"attribution"`
	AttributionCoverage float64                  `json:"attributionCoverage"`
	AttributionOK       bool                     `json:"attributionOk"`
	AttributionNote     string                   `json:"attributionNote"`
	SectorHeat          []SectorSnapshot         `json:"sectorHeat"`
	UpdatedAt           string                   `json:"updatedAt"`
	DataStatus          string                   `json:"dataStatus"`
}

// SectorSnapshot is one tile of the industry heat map.
type SectorSnapshot struct {
	Code      string  `json:"code"`
	Name      string  `json:"name"`
	PctChg    float64 `json:"pctChg"`
	UpCount   int     `json:"upCount"`
	DownCount int     `json:"downCount"`
}

// PositionSnapshot is one row on the dashboard.
type PositionSnapshot struct {
	ID          int64         `json:"id"`
	FundCode    string        `json:"fundCode"`
	FundName    string        `json:"fundName"`
	Shares      float64       `json:"shares"`
	CostAmount  float64       `json:"costAmount"`
	AvgCost     float64       `json:"avgCost"`
	Nav         float64       `json:"nav"`
	NavDate     string        `json:"navDate"`
	MarketValue float64       `json:"marketValue"`
	Weight      float64       `json:"weight"`
	DayReturn   float64       `json:"dayReturn"`
	DayPnL      float64       `json:"dayPnl"`
	TotalPnL    float64       `json:"totalPnl"`
	TotalPct    float64       `json:"totalPct"`
	Estimate    *EstimateInfo `json:"estimate,omitempty"`
	EstPnL      float64       `json:"estPnl"`
	EstPct      float64       `json:"estPct"`
}

// EstimateInfo describes an intraday estimate. It is never accounting data.
type EstimateInfo struct {
	EstNav     float64 `json:"estNav"`
	EstReturn  float64 `json:"estReturn"`
	Confidence float64 `json:"confidence"`
	TS         string  `json:"ts"`
	Source     string  `json:"source"`
}

// PositionDetail is the fund detail view.
type PositionDetail struct {
	Position PositionSnapshot `json:"position"`
	Txns     []TxnRow         `json:"txns"`
	Navs     []NavPoint       `json:"navs"`
	Holdings []HoldingRow     `json:"holdings"`
	Report   string           `json:"report"`
}

// TxnRow is one ledger entry shown in the UI.
type TxnRow struct {
	ID     int64   `json:"id"`
	Type   string  `json:"type"`
	Date   string  `json:"date"`
	Shares float64 `json:"shares"`
	Price  float64 `json:"price"`
	Amount float64 `json:"amount"`
	Fee    float64 `json:"fee"`
	Note   string  `json:"note"`
}

// NavPoint is one chart point.
type NavPoint struct {
	Date        string  `json:"date"`
	Nav         float64 `json:"nav"`
	DailyReturn float64 `json:"dailyReturn"`
}

// HoldingRow is one disclosed top-ten stock.
type HoldingRow struct {
	StockCode string  `json:"stockCode"`
	StockName string  `json:"stockName"`
	Weight    float64 `json:"weight"`
}

// FundSearchItem is one autocomplete result.
type FundSearchItem struct {
	Code    string `json:"code"`
	Name    string `json:"name"`
	Type    string `json:"type"`
	Company string `json:"company"`
}

// CreatePositionInput adds a holding to the default account.
type CreatePositionInput struct {
	FundCode string `json:"fundCode"`
	Note     string `json:"note"`
}

// AddTxnInput records a trade.
type AddTxnInput struct {
	PositionID int64   `json:"positionId"`
	Type       string  `json:"type"`
	Date       string  `json:"date"`
	Shares     float64 `json:"shares"`
	Price      float64 `json:"price"`
	Amount     float64 `json:"amount"`
	Fee        float64 `json:"fee"`
	Note       string  `json:"note"`
}

// Settings is the editable app configuration.
type Settings struct {
	AIBaseURL        string  `json:"aiBaseUrl"`
	AIModel          string  `json:"aiModel"`
	AITemperature    float64 `json:"aiTemperature"`
	MonthlyBudgetCNY float64 `json:"monthlyBudgetCny"`
	HasAIKey         bool    `json:"hasAiKey"`
}

// SettingsPatch updates a subset of settings; empty strings are ignored.
type SettingsPatch struct {
	AIBaseURL        string  `json:"aiBaseUrl"`
	AIModel          string  `json:"aiModel"`
	AIKey            string  `json:"aiKey"`
	AITemperature    float64 `json:"aiTemperature"`
	MonthlyBudgetCNY float64 `json:"monthlyBudgetCny"`
}

// RefreshResult reports what a data refresh touched.
type RefreshResult struct {
	Funds     int    `json:"funds"`
	Navs      int    `json:"navs"`
	Estimates int    `json:"estimates"`
	UpdatedAt string `json:"updatedAt"`
}

// NewsQuery filters the news stream.
type NewsQuery struct {
	Keyword   string `json:"keyword"`
	Sentiment string `json:"sentiment"`
	FundCode  string `json:"fundCode"`
	Limit     int    `json:"limit"`
	Offset    int    `json:"offset"`
}

// NewsFundRef is one fund affected by a news item.
type NewsFundRef struct {
	FundCode  string  `json:"fundCode"`
	FundName  string  `json:"fundName"`
	Impact    string  `json:"impact"`
	LinkPath  string  `json:"linkPath"`
	Relevance float64 `json:"relevance"`
}

// NewsSectorRef is one sector affected by a news item.
type NewsSectorRef struct {
	Name   string `json:"name"`
	Type   string `json:"type"`
	Impact string `json:"impact"`
}

// NewsEvidence is one verbatim quote supporting an analysis.
type NewsEvidence struct {
	Quote    string `json:"quote"`
	Position string `json:"position"`
}

// NewsItem is one row in the news stream.
type NewsItem struct {
	ID              int64           `json:"id"`
	Source          string          `json:"source"`
	Title           string          `json:"title"`
	URL             string          `json:"url"`
	PublishedAt     string          `json:"publishedAt"`
	Summary         string          `json:"summary"`
	Sentiment       string          `json:"sentiment"`
	Strength        int             `json:"strength"`
	Horizon         string          `json:"horizon"`
	Confidence      float64         `json:"confidence"`
	ActionHint      string          `json:"actionHint"`
	AffectedFunds   []NewsFundRef   `json:"affectedFunds"`
	AffectedSectors []NewsSectorRef `json:"affectedSectors"`
	Reasoning       string          `json:"reasoning"`
	Evidence        []NewsEvidence  `json:"evidence"`
	Analyzed        bool            `json:"analyzed"`
}

// NewsRefreshResult reports one news aggregation pass.
type NewsRefreshResult struct {
	Fetched   int      `json:"fetched"`
	Inserted  int      `json:"inserted"`
	Analyzed  int      `json:"analyzed"`
	Sources   []string `json:"sources"`
	Errors    []string `json:"errors"`
	UpdatedAt string   `json:"updatedAt"`
}

// AITestResult reports the outcome of a connectivity probe.
type AITestResult struct {
	OK        bool   `json:"ok"`
	Model     string `json:"model"`
	LatencyMS int64  `json:"latencyMs"`
	Message   string `json:"message"`
}

// AIUsageModel is one model's usage within the current month.
type AIUsageModel struct {
	Model     string  `json:"model"`
	TokensIn  int     `json:"tokensIn"`
	TokensOut int     `json:"tokensOut"`
	CostCNY   float64 `json:"costCny"`
}

// AIUsageSummary is the current month's AI usage.
type AIUsageSummary struct {
	Month     string         `json:"month"`
	TokensIn  int            `json:"tokensIn"`
	TokensOut int            `json:"tokensOut"`
	CostCNY   float64        `json:"costCny"`
	BudgetCNY float64        `json:"budgetCny"`
	Models    []AIUsageModel `json:"models"`
}

// AdviceItem is one persisted rule suggestion rendered in the analysis view.
type AdviceItem struct {
	ID         int64   `json:"id"`
	RuleID     string  `json:"ruleId"`
	Level      string  `json:"level"`
	Scope      string  `json:"scope"`
	Target     string  `json:"target"`
	TargetName string  `json:"targetName"`
	Action     string  `json:"action"`
	Reason     string  `json:"reason"`
	Confidence float64 `json:"confidence"`
	Status     string  `json:"status"`
	CreatedAt  string  `json:"createdAt"`
}

// AlertItem is one user-visible notification record.
type AlertItem struct {
	ID          int64  `json:"id"`
	Type        string `json:"type"`
	Level       string `json:"level"`
	Title       string `json:"title"`
	Payload     string `json:"payload"`
	TriggeredAt string `json:"triggeredAt"`
	ReadAt      string `json:"readAt"`
	Read        bool   `json:"read"`
}

// JournalEntry is one decision-log row with its review state.
type JournalEntry struct {
	ID         int64  `json:"id"`
	Date       string `json:"date"`
	Action     string `json:"action"`
	Reason     string `json:"reason"`
	Expected   string `json:"expected"`
	ReviewDate string `json:"reviewDate"`
	Actual     string `json:"actual"`
	Verdict    string `json:"verdict"`
	Due        bool   `json:"due"`
}

// RiskThresholds exposes the rule limits currently in force.
type RiskThresholds struct {
	MaxFundWeight        float64 `json:"maxFundWeight"`
	MaxIndustryWeight    float64 `json:"maxIndustryWeight"`
	MaxPortfolioDrawdown float64 `json:"maxPortfolioDrawdown"`
	IndexLowPercentile   float64 `json:"indexLowPercentile"`
	IndexHighPercentile  float64 `json:"indexHighPercentile"`
	NewsStrength         int     `json:"newsStrength"`
	MinFundScale         float64 `json:"minFundScale"`
}

// AdviceCoverage reports how much of the portfolio the rule inputs cover.
// Missing data is listed explicitly so the UI never implies a rule ran on
// evidence it did not have.
type AdviceCoverage struct {
	Industry   float64  `json:"industry"`
	Drawdown   int      `json:"drawdown"`
	Percentile int      `json:"percentile"`
	News       int      `json:"news"`
	Missing    []string `json:"missing"`
}

// AdviceBundle is the analysis view's single read model.
type AdviceBundle struct {
	Advice     []AdviceItem   `json:"advice"`
	Alerts     []AlertItem    `json:"alerts"`
	Journal    []JournalEntry `json:"journal"`
	Thresholds RiskThresholds `json:"thresholds"`
	Coverage   AdviceCoverage `json:"coverage"`
	UpdatedAt  string         `json:"updatedAt"`
}

// JournalInput records a decision before its outcome is known.
type JournalInput struct {
	Date       string `json:"date"`
	Action     string `json:"action"`
	Reason     string `json:"reason"`
	Expected   string `json:"expected"`
	ReviewDate string `json:"reviewDate"`
}

// JournalReviewInput closes the loop on a journal entry.
type JournalReviewInput struct {
	ID      int64  `json:"id"`
	Actual  string `json:"actual"`
	Verdict string `json:"verdict"`
}
