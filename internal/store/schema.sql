-- jijin schema v1. All statements are idempotent so startup can replay them.
-- 基金基础信息
CREATE TABLE IF NOT EXISTS fund (
  code TEXT PRIMARY KEY,
  name TEXT NOT NULL,
  type TEXT,
  company TEXT,
  manager TEXT,
  scale REAL,
  establish_date TEXT,
  fee_buy REAL,
  fee_sell REAL,
  fee_manage REAL,
  updated_at TEXT
);

-- 官方净值（T+1，收益与账本的唯一结算依据）
CREATE TABLE IF NOT EXISTS fund_nav (
  code TEXT NOT NULL,
  date TEXT NOT NULL,
  nav REAL,
  acc_nav REAL,
  daily_return REAL,
  PRIMARY KEY (code, date)
);
CREATE INDEX IF NOT EXISTS idx_fund_nav_date ON fund_nav(date);

-- 盘中估值（估算，非官方，禁止进入账本）
CREATE TABLE IF NOT EXISTS fund_estimate (
  code TEXT NOT NULL,
  ts TEXT NOT NULL,
  est_nav REAL,
  est_return REAL,
  source TEXT,
  confidence REAL,
  PRIMARY KEY (code, ts)
);
CREATE INDEX IF NOT EXISTS idx_fund_estimate_ts ON fund_estimate(ts);

-- 估算误差（校准与信用账户）
CREATE TABLE IF NOT EXISTS estimate_error (
  code TEXT NOT NULL,
  date TEXT NOT NULL,
  est_return REAL,
  actual_return REAL,
  err REAL,
  PRIMARY KEY (code, date)
);

-- 季报重仓股
CREATE TABLE IF NOT EXISTS fund_holding (
  code TEXT NOT NULL,
  report_date TEXT NOT NULL,
  stock_code TEXT NOT NULL,
  stock_name TEXT,
  weight REAL,
  PRIMARY KEY (code, report_date, stock_code)
);
CREATE INDEX IF NOT EXISTS idx_fund_holding_report ON fund_holding(code, report_date);

-- 行业板块行情快照
CREATE TABLE IF NOT EXISTS sector_quote (
  sector_code TEXT NOT NULL,
  ts TEXT NOT NULL,
  name TEXT,
  pct_chg REAL,
  net_inflow REAL,
  turnover REAL,
  PRIMARY KEY (sector_code, ts)
);

-- 场内 ETF/LOF 真价（与估算分表，避免语义污染）
CREATE TABLE IF NOT EXISTS etf_quote (
  code TEXT NOT NULL,
  ts TEXT NOT NULL,
  price REAL,
  pct_chg REAL,
  volume REAL,
  amount REAL,
  PRIMARY KEY (code, ts)
);

-- 账户与持仓
CREATE TABLE IF NOT EXISTS account (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  name TEXT NOT NULL,
  channel TEXT
);

CREATE TABLE IF NOT EXISTS position (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  account_id INTEGER NOT NULL,
  fund_code TEXT NOT NULL,
  shares REAL NOT NULL DEFAULT 0,
  cost_amount REAL NOT NULL DEFAULT 0,
  first_buy_date TEXT,
  dividend_mode TEXT,
  note TEXT
);
CREATE UNIQUE INDEX IF NOT EXISTS idx_position_account_fund ON position(account_id, fund_code);

-- 交易流水（份额与成本的唯一真相）
CREATE TABLE IF NOT EXISTS txn (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  position_id INTEGER NOT NULL,
  type TEXT NOT NULL,
  date TEXT NOT NULL,
  shares REAL NOT NULL,
  price REAL NOT NULL,
  amount REAL NOT NULL,
  fee REAL NOT NULL DEFAULT 0,
  note TEXT
);
CREATE INDEX IF NOT EXISTS idx_txn_position ON txn(position_id, date);

-- 新闻与分析
CREATE TABLE IF NOT EXISTS news (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  source TEXT,
  title TEXT,
  url TEXT UNIQUE,
  published_at TEXT,
  content TEXT,
  simhash TEXT,
  cluster_id TEXT
);
CREATE INDEX IF NOT EXISTS idx_news_published ON news(published_at);

CREATE TABLE IF NOT EXISTS news_analysis (
  news_id INTEGER PRIMARY KEY,
  model TEXT,
  sentiment TEXT,
  strength INTEGER,
  horizon TEXT,
  confidence REAL,
  action_hint TEXT,
  affected_sectors TEXT,
  affected_funds TEXT,
  reasoning TEXT,
  evidence TEXT,
  raw_json TEXT,
  created_at TEXT
);

-- 建议、提醒、决策日志
CREATE TABLE IF NOT EXISTS advice (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  scope TEXT,
  target TEXT,
  action TEXT,
  reason TEXT,
  confidence REAL,
  rule_id TEXT,
  status TEXT DEFAULT 'new',
  created_at TEXT
);

CREATE TABLE IF NOT EXISTS alert (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  type TEXT,
  level TEXT,
  title TEXT,
  payload TEXT,
  triggered_at TEXT,
  read_at TEXT
);

CREATE TABLE IF NOT EXISTS journal (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  date TEXT,
  action TEXT,
  reason TEXT,
  expected TEXT,
  review_date TEXT,
  actual TEXT,
  verdict TEXT
);

-- 配置与辅助表
CREATE TABLE IF NOT EXISTS settings (
  key TEXT PRIMARY KEY,
  value TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS ai_usage (
  date TEXT NOT NULL,
  model TEXT NOT NULL,
  tokens_in INTEGER NOT NULL DEFAULT 0,
  tokens_out INTEGER NOT NULL DEFAULT 0,
  cost_cny REAL NOT NULL DEFAULT 0,
  PRIMARY KEY (date, model)
);

CREATE TABLE IF NOT EXISTS meta (
  key TEXT PRIMARY KEY,
  value TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS task_state (
  task TEXT PRIMARY KEY,
  last_run_at TEXT
);

-- 估算校准（P4）：20 日滚动 bias/sigma 与 A/B/C 评级
CREATE TABLE IF NOT EXISTS estimate_calibration (
  code TEXT PRIMARY KEY,
  samples INTEGER NOT NULL DEFAULT 0,
  bias REAL NOT NULL DEFAULT 0,
  sigma REAL NOT NULL DEFAULT 0,
  grade TEXT NOT NULL DEFAULT 'C',
  updated_at TEXT
);
