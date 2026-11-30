# 03 · 技术栈与架构选型

> 项目：个人基金助手 ｜ 单用户、Windows 11、长期常驻
> 约束：低运维 / 会 JS+Python / 可能手机查看 / 行情 30–60s 刷新
> 状态：已定稿，待拍板 3 项（§10）
>
> ⚠️ 后续更新（2026-11-30）：本文档为选型过程存档。最终选型已由 [`04-desktop-plan.md`](04-desktop-plan.md) 的 **MyGo 桌面方案**取代（Go 单进程 + WebView2，环境实测通过）；本文的数据流、DDL、备份策略仍然有效。

## 0. 结论

**选 D：本地单体 Web 应用。**

三句话：① FastAPI 单进程同时提供 REST、SSE 和前端静态文件，SQLite(WAL) 落库、APScheduler 进程内调度，开发与运维都只面对一个进程。② Python 保住了 akshare/tushare 抓取生态，30–60s 的推送用 SSE 足够，不需要 WebSocket 或云集群。③ 手机访问走 Tailscale 私网，不暴露公网端口，数据始终留在本机。

> 一句话：**A 的开发效率 + B 的零运维体感 + C 的远程能力，不付 C 的运维代价。**

不选 B 的硬理由：tinyjs 后端是 QuickJS，跑不了 akshare/tushare/pandas；Tauri 走 Rust + Python sidecar，双运行时把打包、签名、调试成本翻倍。
不选 C 的硬理由：一个人维护 Postgres/Nginx/TLS/备份/安全更新，性价比为负；持仓数据出本机。
保留可能：将来只想要托盘提醒时，可用 tinyjs 做 6MB 外壳调本机 API，不影响主架构。

## 1. 九维对比

权重：开发 20、运维 20、推送 10、手机 10、安全 10、体积 5、维护 10、常驻 10、图表 5（合计 100）。

| 维度（权重） | A 本地 Web | B tinyjs/Tauri | C 云 Docker | D 本地单体 |
|---|:--:|:--:|:--:|:--:|
| 开发速度（20） | 5 | 2 | 3 | 5 |
| 运维成本（20） | 3 | 5 | 1 | 4 |
| 实时推送（10） | 5 | 4 | 5 | 5 |
| 手机访问（10） | 3 | 1 | 5 | 4 |
| 数据安全（10） | 4 | 5 | 2 | 4 |
| 打包体积（5） | 3 | 5 | 2 | 3 |
| 长期可维护（10） | 4 | 2 | 4 | 4 |
| 常驻定时（10） | 4 | 5 | 5 | 4 |
| 图表生态（5） | 5 | 4 | 5 | 5 |
| **加权总分** | **4.00** | **3.55** | **3.25** | **4.30** |

> B 的体积分按 tinyjs 6MB 计；若 Tauri 内嵌 Python sidecar，实际约 50MB+。

| 方案 | 真实优势 | 致命短板 |
|---|---|---|
| A | Python 抓取生态全；SSE/ECharts 零阻力 | 前后端两进程；自启、日志要自己配 |
| B | 6MB、托盘/热键/自启/更新内置、无端口 | 用不了 Python 抓取库；手机访问为零；QuickJS 生态窄 |
| C | 任意地点访问；天然常驻 | 月费+运维+公网攻击面；数据离开本机 |
| D | 单进程、单端口、单库；A 的生态 + 接近 B 的体感 | 需装一次 Tailscale；Windows 睡眠会暂停任务 |

## 2. 数据流

```mermaid
flowchart LR
  subgraph PC["Windows 本机 · 单进程"]
    SCH["APScheduler<br/>交易时段 30–60s"] --> ADP["数据适配器<br/>akshare / 东财 / RSS"]
    ADP --> DB[("SQLite WAL")]
    SCH --> JOB["净值 · 新闻 · AI 分析"]
    JOB --> DB
    DB --> SVC["服务层"]
    SVC --> API["FastAPI /api/*"]
    SVC --> BUS["asyncio.Queue"]
    BUS --> SSE["SSE /api/events"]
    API --> UI["Vue3 + ECharts"]
    SSE --> UI
    SVC --> LLM["LLM API"] --> DB
  end
  UI -. "Tailscale 私网（可选）" .-> PHONE["手机浏览器"]
```

```
写：调度器 → 适配器(限速/重试) → 规范化 → UPSERT → 发事件
读：浏览器 → GET 全量快照 → EventSource 收增量 → 图表重绘
析：手动/定时 → 持仓+净值+新闻 → LLM → analysis(版本化) → 通知
```

> 域知识：场外基金没有"实时行情"，盘中只有估值，收盘后才有官方净值。`quote_snapshot` 存估值/场内价，`nav_history` 存官方净值，两者不要混表。

## 3. 实时推送：SSE

| 方案 | 适配度 | 判断 |
|---|---|---|
| SSE | 最合适 | 单向推送、浏览器原生 EventSource、自动重连、`Last-Event-ID` 补发；30–60s 频率毫无压力 |
| WebSocket | 过度设计 | 双向能力用不上；心跳、重连、鉴权、背压全要自己写 |
| 短轮询 | 可用 | 最省事，但多标签页重复请求，抓取与请求耦合 |

落地规则：
1. 后端只抓一次，广播给所有连接；每个连接一个 `asyncio.Queue`，15s 发一次 `: ping`。
2. 前端先 `GET /api/quotes` 拿全量，再 `new EventSource('/api/events')`；重连后重新拉全量，避免状态缺口。
3. 仅交易时段 30–60s；午休/收盘降到 5 分钟；页面 `visibilitychange` 隐藏时暂停重绘。
4. 单 worker（`--workers 1`）。多 worker 需要 Redis pub/sub，本项目不引入。

## 4. 后端语言：Python

| 维度 | Python | Node/TS |
|---|---|---|
| 抓取生态 | akshare/tushare/pandas 原生 | 需重写，或起 Python 子进程 |
| LLM SDK | openai/anthropic 官方，成熟 | 同样成熟 |
| 数据处理 | pandas/numpy 强 | 一般 |
| 前端复用 | 前端独立 TS，后端语言不影响 | 可共享类型定义 |
| 常驻稳定 | 成熟 | 成熟 |

**结论：Python 3.12 + FastAPI + Pydantic v2 + SQLAlchemy 2.0，用 `uv` 管环境。**
理由只有一条：抓取生态是本项目最重的依赖，换 Node 等于把最贵的部分重写。
约束：akshare 锁定小版本；所有数据源调用收口在 `services/market.py`，换源只改一个文件。
前端固定 Vue3 + TypeScript + ECharts 5 + Pinia，构建产物由 FastAPI 托管；不引入 SSR/Next。

## 5. 存储：SQLite

| 方案 | 适用 | 结论 |
|---|---|---|
| SQLite | 单机、单写多读、WAL、备份=复制文件 | **主库** |
| Postgres | 多用户、远程、高并发写 | 单人项目过度；上云再迁 |
| DuckDB | OLAP、批量分析、Parquet | 不进主链路；可做离线分析副本 |

单基金每天 1 条净值 + 交易时段约 500 条快照，一年 < 20 万行，SQLite 毫无压力。

建表要点：
- 金额/净值用整数缩放：净值 ×10000、份额 ×100，避免 REAL 浮点误差。
- 时间：快照用 epoch 秒（INTEGER），净值用 `YYYY-MM-DD`，统一 `Asia/Shanghai`。
- 新闻按 `url` 唯一 + `content_hash` 去重；分析结果只追加不覆盖，保留模型与 prompt 指纹。
- 快照保留 90 天，定时归档/删除；净值和交易永久保留。

```sql
PRAGMA journal_mode=WAL;
PRAGMA foreign_keys=ON;

CREATE TABLE fund (
  code TEXT PRIMARY KEY, name TEXT NOT NULL, type TEXT, updated_at TEXT NOT NULL
);

CREATE TABLE holding (
  id INTEGER PRIMARY KEY,
  fund_code TEXT NOT NULL REFERENCES fund(code),
  shares_e2 INTEGER NOT NULL,      -- 份额 ×100
  cost_nav_e4 INTEGER NOT NULL,    -- 成本净值 ×10000
  opened_at TEXT, account TEXT, note TEXT
);

CREATE TABLE nav_history (
  fund_code TEXT NOT NULL REFERENCES fund(code),
  nav_date TEXT NOT NULL,
  unit_nav_e4 INTEGER NOT NULL,
  acc_nav_e4 INTEGER,
  daily_return_bp INTEGER,         -- 万分之一，+125 = +1.25%
  PRIMARY KEY (fund_code, nav_date)
);

CREATE TABLE quote_snapshot (
  fund_code TEXT NOT NULL,
  ts INTEGER NOT NULL,             -- epoch 秒
  price_e4 INTEGER, est_nav_e4 INTEGER, change_bp INTEGER,
  source TEXT NOT NULL,
  PRIMARY KEY (fund_code, ts)
);
CREATE INDEX idx_quote_ts ON quote_snapshot(ts);

CREATE TABLE news (
  id INTEGER PRIMARY KEY,
  source TEXT NOT NULL, url TEXT NOT NULL UNIQUE,
  title TEXT NOT NULL, published_at TEXT, content TEXT,
  content_hash TEXT, fetched_at TEXT NOT NULL
);

CREATE TABLE analysis (
  id INTEGER PRIMARY KEY,
  fund_code TEXT, kind TEXT NOT NULL,        -- daily / news / qa
  model TEXT NOT NULL, prompt_hash TEXT NOT NULL,
  content TEXT NOT NULL, tokens_in INTEGER, tokens_out INTEGER,
  created_at TEXT NOT NULL
);
CREATE INDEX idx_analysis_fund ON analysis(fund_code, created_at DESC);

CREATE TABLE job_run (
  id INTEGER PRIMARY KEY, job TEXT NOT NULL, status TEXT NOT NULL,
  started_at TEXT NOT NULL, finished_at TEXT, error TEXT
);
```

## 6. 定时任务：APScheduler

| 方案 | 判断 |
|---|---|
| APScheduler 3.x | **选它**：同进程、CronTrigger、`coalesce`、`max_instances=1`、`misfire_grace_time` |
| Windows 计划任务 | 只能拉起进程，表达不了"交易时段每 30s"；用于开机自启，不用于业务调度 |
| node-cron | 后端不是 Node，直接排除 |

- 用 `MemoryJobStore`，任务在代码里注册，重启即重建；跑批历史写 `job_run`。
- 启动时补一次：净值不是今天 → 立即抓；交易时段快照为空 → 立即抓。
- 任务表：行情 30s（仅交易时段）、净值 20:30 重试 3 次、新闻 10 分钟、AI 分析 21:00、备份 02:00。
- 节假日用交易日历判断，不靠"周一到周五"硬编码。

## 7. 目录结构

```
jijin/
├─ pyproject.toml
├─ uv.lock
├─ .env.example
├─ .gitignore
├─ README.md
├─ docs/
│  ├─ 01-requirements.md   # 规划中：需求
│  ├─ 02-domain.md         # 规划中：领域模型
│  └─ 03-stack.md          # 本文
├─ app/
│  ├─ __main__.py          # python -m app：读配置启动 uvicorn
│  ├─ main.py              # FastAPI 装配、静态托管、生命周期
│  ├─ config.py            # pydantic-settings 读 .env
│  ├─ db.py                # engine/session、WAL、迁移入口
│  ├─ models.py            # SQLAlchemy 表模型
│  ├─ schemas.py           # Pydantic 出入参
│  ├─ deps.py
│  ├─ api/
│  │  ├─ funds.py          # 基金/持仓 CRUD
│  │  ├─ quotes.py         # 快照/净值查询
│  │  ├─ news.py
│  │  ├─ analysis.py       # 触发/读取 AI 分析
│  │  └─ events.py         # SSE
│  ├─ services/
│  │  ├─ market.py         # akshare 适配、限速、重试、规范化
│  │  ├─ news.py           # RSS/网页抓取、去重
│  │  ├─ llm.py            # OpenAI 兼容客户端
│  │  ├─ portfolio.py      # 盈亏/仓位计算
│  │  └─ bus.py            # 进程内 pub/sub
│  ├─ jobs/
│  │  ├─ scheduler.py      # APScheduler 启动/注册
│  │  └─ tasks.py          # quote/nav/news/analysis/backup
│  └─ static/              # 前端构建产物（git 忽略）
├─ web/
│  ├─ package.json
│  ├─ vite.config.ts       # dev 代理 /api、/events → 8787
│  ├─ index.html
│  └─ src/
│     ├─ main.ts
│     ├─ App.vue
│     ├─ api/client.ts
│     ├─ stores/portfolio.ts
│     ├─ components/QuoteTable.vue
│     ├─ components/NavChart.vue
│     ├─ components/NewsList.vue
│     └─ pages/Dashboard.vue
├─ scripts/
│  ├─ dev.ps1              # 同时起后端与 vite
│  ├─ build.ps1            # web build → app/static
│  ├─ run.ps1              # 生产启动、崩溃重启、日志
│  └─ install-task.ps1     # 注册登录自启计划任务
└─ data/
   ├─ jijin.db
   ├─ backups/
   └─ logs/app.log
```

## 8. 开发 → 长期运行

| 阶段 | 动作 | 验收 |
|---|---|---|
| 开发 | `uv sync`；`uv run uvicorn app.main:app --reload --port 8787`；`pnpm -C web dev` | 前端 HMR、后端热重载 |
| 构建 | `pnpm -C web build`（`vite.config.ts` 已设 outDir=`../app/static`）；`uv run python -m app` | 只开 8787 一个端口全站可用 |
| 自启 | 管理员运行 `scripts/install-task.ps1`：登录时触发、延迟 30s、运行 `run.ps1` | 重启电脑后无需人工介入 |
| 守护 | `run.ps1` 循环拉起 uvicorn；日志按天切；异常退出写 `job_run` | 杀掉进程 10s 内自动恢复 |
| 手机 | PC 与手机装 Tailscale；`BIND_HOST` 绑 Tailscale IP，或 `tailscale serve` | 4G 可访问，公网扫不到 8787 |
| 备份 | 每日 02:00 `VACUUM INTO data/backups/jijin-YYYYMMDD.db`，保留 14 份 | 随机抽一份可打开且表齐全 |

Windows 细节：
- 计划任务用"登录时"，不要用 SYSTEM（用户目录、密钥、Tailscale 身份都在用户会话里）。
- 睡眠会暂停任务：台式机把电源计划设为"接通电源永不睡眠"；笔记本接受暂停，靠 `misfire_grace_time` + 启动补抓。
- 只监听 `127.0.0.1` 或 Tailscale IP；绝不做公网端口映射。
- 密钥放 `.env`（不入库、不进 git）；Tailscale 身份就是远程访问的鉴权边界。

## 9. 风险与边界

| 风险 | 处理 |
|---|---|
| akshare 接口变更 | 锁版本 + 适配器隔离 + 失败重试与降级到备用源 |
| 基金估值不准 | 页面明确标注"估值"，以官方净值为准 |
| SQLite 并发写锁 | 单进程 + WAL + 短事务；不做多 worker |
| 任务重复执行 | `max_instances=1` + `coalesce=True` + 进程单实例锁 |
| 数据损坏 | 每日 `VACUUM INTO` 备份，保留 14 天 |

## 10. 需要拍板

1. **手机访问**：Tailscale 私网（推荐）还是公网云部署？影响是否引入远程层。
2. **数据源**：akshare 免费（够用但偶发不稳）还是 tushare pro（需 token/积分）？影响 `market.py` 适配器。
3. **前端框架**：默认 Vue3 + ECharts；若你更熟 React，现在换成本最低。
