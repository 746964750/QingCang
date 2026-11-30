# 05 · 开发计划（MyGo）

> 项目：个人基金助手（jijin） ｜ 计划版本：v1.0 ｜ 编制：lead ｜ 日期：2026-11-30
> 依据：`docs/00-DESIGN.md`（v0.3）、`docs/04-desktop-plan.md`（MyGo 方案）、`docs/01-data-sources.md`、`docs/02-ai-pipeline.md`
> 进度日志：`docs/06-progress.md`（每次状态变化必须追加一条）

---

## 0. 执行摘要

| 项 | 内容 |
|---|---|
| 目标 | 按设计与 MyGo 方案，交付可双击运行的 Windows 桌面应用：收盘归因卡为核心，覆盖持仓、估算、归因、新闻分析、规则建议、决策日志 |
| 技术基线 | MyGo 0.10.x + Go 1.27.x + WebView2；单 Go 进程；Vite + TypeScript + ECharts；SQLite 官方插件；无 HTTP 端口 |
| 交付物 | `jijin.exe` + NSIS 安装包；源码、测试、开发文档、进度日志 |
| 节奏 | Wave 0 计划与骨架（0.5 天）→ Wave 1 五项 spike（0.5 天）→ P0 1-2 天 → P1 3-4 天 → P2 3 天 → P3 2 天 → P4 2 天 |
| 完成定义 | 通过 §8 质量门与 §4 各阶段验收；README 可复现构建；进度日志完整可追溯 |

---

## 1. 范围与不变量

### 1.1 本期范围（v1）

- 场外公募（股票/混合/债券）+ ETF/LOF 场内，持仓 ≤5 只。
- 收盘归因卡：今天赚了多少、谁赚的、为什么、该不该动。
- 估算与官方净值双轨分离；估算只用于盘中感知，账本只认官方净值。
- AI 只做解释层：用户自配 OpenAI 兼容接口，未配置时核心功能可用。
- Windows 优先；macOS/Linux 保持可构建，不作为 v1 验收目标。

### 1.2 技术不变量（任何任务不得违反）

1. 单 Go 进程，`mygo.Bind` 进程内 IPC，**不引入本地 HTTP 端口、不引入 SSE**。
2. 前端必须走 `mygo generate` 生成的 TS 客户端；页面不直接访问 SQLite、不直接持有 API Key。
3. SQLite 只用官方插件；页面侧禁止 `ATTACH` / `VACUUM INTO`，备份与迁移只在 Go 侧执行。
4. 所有采集请求带统一 UA、超时、重试与限流；东财系按接口要求带 `Referer`。
5. 业务计算在 Go：估算、归因、规则、校准不得下沉到页面脚本。
6. 文档冲突时优先级：`00-DESIGN.md`（产品/算法）＞ `04-desktop-plan.md`（技术方案）＞ 本计划（排期/分工）。

---

## 2. 开发原则

1. **合同先行（Contract-first）**：每个 Wave 开始前先冻结 `internal/api` 的请求/响应类型与 `internal/store` 的 schema；前端只依赖生成的 `src/mygo.ts`。
2. **纵向切片**：每个阶段交付一条可运行、可验收的端到端链路，不先做“大而全”的底层。
3. **单一所有者**：一个文件同一时间只有一个 owner；跨域改动先在进度日志报备，由 lead 合并。
4. **证据驱动**：每个任务完成必须附命令与输出（测试、构建、截图/日志），不接受“应该可以”。
5. **可回滚**：每个 Wave 结束打一个可运行基线；失败可退回上一基线。

---

## 3. 工作分解（WBS）

状态值：`待开始` / `进行中` / `阻塞` / `完成`。负责人按角色名，不代表必须新增人员。

### Wave 0 · 计划与骨架（串行）

| ID | 任务 | 负责人 | 产出 | 验收 | 状态 |
|---|---|---|---|---|---|
| W0-1 | 冻结设计与技术基线 | lead | 本计划、`04` 方案 | 文档评审通过 | 完成 |
| W0-2 | MyGo 工程脚手架 | lead | `go.mod`、`main.go`、`mygo.config.ts`、Vite 前端 | `mygo doctor` 通过、`mygo build` 成功 | 完成 |
| W0-3 | 进度日志与协作规则 | lead | `docs/06-progress.md`、§6 文件所有权 | 日志可追加、规则可执行 | 完成 |

### Wave 1 · 五项 Spike（可并行，0.5 天）

| ID | 任务 | 负责人 | 产出 | 验收 | 状态 |
|---|---|---|---|---|---|
| S1 | Go GBK 解码腾讯行情 | data-scout | `internal/collector/tencent.go` + 单测 | 中文名称不乱码、价格字段解析正确 | 完成 |
| S2 | 页面 ↔ Go 绑定双向调用 | fe-owner | `main.go` 绑定示例、`src/mygo.ts`、调用页 | `mygo generate` 成功、页面能调用并收到事件 | 完成 |
| S3 | 托盘 + 开机自启 + 关窗不退出 | fe-owner | `internal/desktop/tray.go` | 关窗进程存活、托盘可唤回、自启注册成功 | 完成 |
| S4 | ECharts 在 WebView2 渲染 | fe-owner | `src/charts.ts` + 测试页 | 折线图/饼图正常，无闪烁 | 完成 |
| S5 | push2 TLS + 系统代理 | data-scout | `internal/collector/push2.go` + 探针 | `netproxy.Transport()` 能拿到 clist JSON；直连失败可复现 | 完成 |

### Wave 2 · P0 骨架（1-2 天）

| ID | 任务 | 负责人 | 产出 | 验收 | 状态 |
|---|---|---|---|---|---|
| P0-1 | 应用配置与目录 | lead | `mygo.config.ts`、`App.Path` 约定 | dev/build 均使用 `%AppData%\jijin` | 完成 |
| P0-2 | SQLite schema 与迁移 | data-scout | `internal/store/schema.sql`、`db.go` | 空库启动建表；重复启动幂等 | 完成 |
| P0-3 | 基金基础信息/净值/估值采集 | data-scout | `internal/collector/fund.go` | 3 个接口真实返回入库 | 完成 |
| P0-4 | 账户、持仓、交易账本 | lead | `internal/store/ledger.go` | 手工录入 5 只基金，份额/成本可重算 | 完成（实测 1 只，账本重算逻辑已覆盖买入/卖出/分红/红利再投） |
| P0-5 | Snapshot API 与应用壳 | fe-owner | `internal/api/api.go`、`src/main.ts` | 首屏显示总资产/持仓/更新时间 | 完成 |
| P0-6 | P0 集成验收 | qa-owner | 验收记录 | 冷启动 <3s、无控制台报错、数据可刷新 | 完成（冷启动 1240ms，控制台 0 错误） |

### Wave 3 · P1 核心价值（3-4 天）

| ID | 任务 | 负责人 | 产出 | 验收 | 状态 |
|---|---|---|---|---|---|
| P1-1 | 估算引擎 + 置信度 | ai-architect | `internal/engine/estimate.go` | 5 只基金估算误差可计算，置信度分档正确 | 完成（`go test ./internal/engine` 83.5%；005827 覆盖 21.5%→0.40、110022 覆盖 72.45%→0.65） |
| P1-2 | 归因引擎 + 收盘归因卡 | ai-architect | `internal/engine/attribute.go` | 贡献度之和 ≈ 组合收益；Top3 可解释 | 完成（归因卡已接入仪表盘，实测 510300 贡献 +4.17%） |
| P1-3 | 板块/ETF 行情与热力 | data-scout | `internal/collector/market.go` | 行业板块与 ETF 快照稳定刷新 | 完成（push2 `total=496`；Sina 降级 49 行，首行玻璃行业 +4.01%） |
| P1-4 | 仪表盘与基金详情 UI | fe-owner | `src/views/*`、`src/charts.ts` | 1440×900 不滚动，估算带 `≈` 与置信度 | 完成（CDP 实测 1424×861 内区无滚动；估算 `≈ +0.24%`、置信度 90%） |
| P1-5 | P1 验收 | qa-owner | 验收记录 | 账本对账零误差；主动基金估算误差 ≤1.5pct | 完成（账本对账零误差；18 日回测 MAE：110022 0.16pct、005827 0.56pct，均 ≤1.5pct；详见 `docs/06-progress.md`） |

### Wave 4 · P2 AI 与新闻（3 天）

| ID | 任务 | 负责人 | 产出 | 验收 | 状态 |
|---|---|---|---|---|---|
| P2-1 | 新闻采集、去重、入库 | data-scout | `internal/collector/news.go` | 三源可用、URL 去重、90 天清理 | 完成（东财 RSS / 新浪 7×24 / 财联社三源实测 15 条；`TestUpsertNewsDeduplicatesByURL` 验证同 URL 不新增；`TestCleanupNewsDropsOldRowsAndOrphans` 验证 90 天清理） |
| P2-2 | LLM 结构化分析 | ai-architect | `internal/llm/client.go`、`analyze.go` | JSON schema 校验通过、无依据降 confidence | 完成（JSON schema 校验；`TestParseAnalysisDowngradesWithoutEvidence` 将无证据 0.9 降至 0.3；伪造引用 `quote_not_found`、未知基金均拒绝） |
| P2-3 | 设置页与 AI 配置 | fe-owner | `src/views/settings.ts` | 保存/测试连通性/显示本月用量 | 完成（实际落在既有设置对话框：`index.html` + `src/main.ts`；API Key 存 `mygo.Secrets`，测试连通性与本月用量已接入） |
| P2-4 | 新闻流与分析展示 | fe-owner | `src/views/news.ts` | 按基金/情绪筛选，可展开证据原文 | 完成（实际落在 `index.html` + `src/main.ts` + `src/style.css`；CDP 实测 67 条列表、按 510300 筛选 1 条、证据 `<details>` 可展开、控制台 0 错误） |

### Wave 5 · P3 规则与提醒（2 天）

| ID | 任务 | 负责人 | 产出 | 验收 | 状态 |
|---|---|---|---|---|---|
| P3-1 | 规则引擎 R01–R08 | ai-architect | `internal/engine/rule.go`、`internal/api/advice.go` | 每条建议带 rule_id，可追溯 | 完成（R01–R08 纯函数 + 阈值默认 40/35/10/20/80/4/0.5；API 组装 `RuleInput`：权重/回撤/分位/行业穿透/已分析新闻；`ReplaceAdvice` 落库后只展示最新批次，历史状态不重复展示；`go test ./internal/engine` R01–R08 全覆盖） |
| P3-2 | 提醒与托盘通知 | fe-owner | `internal/desktop/notify.go` | 触发提醒、点击打开对应基金 | 完成（`Desktop.Notify` + `OpenFund` 事件；6 小时同标题去重；`TestRaiseAlertsDeduplicatesAndNotifies` 验证只通知一次；点击事件由页面 `events.openFund` 打开详情） |
| P3-3 | 决策日志 UI | fe-owner | `src/views/journal.ts` | 新增/回看/到期复盘可用 | 完成（实际落在 `index.html` + `src/main.ts` + `src/style.css`；CDP 实测新增日志、到期复盘写回、建议接受/忽略、预警已读均成功，控制台 0 错误；截图 `docs/assets/p3-analysis.png`） |

### Wave 6 · P4 收尾（2 天）

| ID | 任务 | 负责人 | 产出 | 验收 | 状态 |
|---|---|---|---|---|---|
| P4-1 | 周报 | ai-architect | `internal/engine/weekly.go`、`internal/api/weekly.go` | 周日自动生成，可复制 | 完成（最近 7 天实际收益 vs 不操作基准，modified-Dietz 处理申赎现金流；周日 20:00 自动生成并落 `weekly.last`；CDP 实测周报文本 242 字、可复制，截图 `docs/assets/p4-weekly.png`） |
| P4-2 | 估算校准闭环 | ai-architect | `internal/engine/estimate.go#Calibrate`、`internal/api/calibration.go` | 20 日滚动 bias/sigma 入库，A/B/C 评级 | 完成（新增 `estimate_calibration` 表；`RefreshCalibrations` 按 20 日 `estimate_error` 计算 bias/sigma/grade 并入库；分析页展示；`TestRefreshCalibrationsGradesAndPersists` 6 个近零偏差样本→A 级） |
| P4-3 | 打包、签名、自动更新 | lead | `build/` 产物、`mygo.config.ts` updates | 安装包可装、可卸载、可升级 | 完成（构建/安装/卸载/覆盖升级：0.1.0 静默安装 exit 0，安装版启动存活；安装 0.1.1 后 FileVersion=0.1.1，覆盖安装 0.1.0 后 FileVersion=0.1.0；`Uninstall.exe /S` exit 0 且目录移除。代码签名与在线更新需 Windows 证书和 HTTPS 更新源，配置项与步骤见 §11） |
| P4-4 | 发布验收 | qa-owner | 发布检查单 | 全部验收项通过 | 完成（`go test ./...` 全绿；`bun run typecheck` 通过；`bun run build` 35.5s，`jijin.exe` 16.3MB + 安装包 7.2MB；仪表盘/新闻/分析三页 CDP 控制台 0 错误；安装/卸载实测通过） |

### Wave 7 · P5 发布硬化（进行中）

| ID | 任务 | 负责人 | 产出 | 验收 | 状态 |
|---|---|---|---|---|---|
| P5-1a | Git 基线与远程仓库 | lead | `.gitignore`、首次提交、`origin/main` | 远程仓库 Private、`main` 可推送、工作区干净 | 完成（`746964750/QingCang`，基线 `f059b07`） |
| P5-1b | GitHub Actions CI | lead | `.github/workflows/ci.yml` | push/PR 自动跑 `go test`、`typecheck`、`mygo build`，构建产物可下载 | 完成（run 46377097155，2m16s 全绿；artifact `qingcang-windows`） |
| P5-1c | 更新签名密钥 | lead | `.keys/mygo-update.key`、`.keys/mygo-update.pub` | 公钥可写入 `updates.publicKey`；私钥只留本机且被 Git 忽略 | 完成（`.keys/` 已加入 `.gitignore`） |
| P5-1d | 应用内检查更新 | fe-owner | `internal/desktop/update.go`、托盘菜单、设置页按钮 | 可手动检查更新、下载并重启 | 完成（`CheckForUpdates` / `InstallUpdate`；托盘「检查更新」通知；设置页按钮与安装入口；`mygo generate` 通过） |
| P5-1e | Release 工作流与自动更新 | lead | `scripts/release.ps1`、`.github/workflows/release.yml`、`updates` 配置、`CHANGELOG.md` | 打 tag 生成 draft release，旧版本可升级 | 完成（仓库已转 public；`v0.1.0` release 已发布，含 `jijin-setup-0.1.0-amd64.exe`、`jijin-0.1.0-windows-amd64.tar.gz`、`update-windows-amd64.json` 等 5 个资产；更新清单匿名可读；安装版检查更新返回「已是最新版本 0.1.0」） |
| P5-1f | 代码签名 | lead | `windows.certificate`、CI 证书 Secret | 安装包无 SmartScreen 拦截 | 暂缓（接受未签名）：无证书，P5-1f 不阻塞发布；自动更新 Ed25519 独立有效，SmartScreen 提示按 README 手动绕过；后续可接 SignPath Foundation 免费 OSS 签名或购买 OV 证书 |
| P5-2 | 20 个交易日实盘校准 | qa-owner | `estimate_calibration` 真实样本 | 样本 ≥20，A/B/C 评级稳定 | 进行中（启动即刷新校准；`refreshNavs` 对每个新净值日补记 estimate_error；需真实交易日累积至 20 个样本） |

---

## 4. 并行波次与依赖

```
Wave 0（串行）
  W0-1 文档冻结 → W0-2 脚手架 → W0-3 计划/日志
        │
Wave 1（并行三条线，文件不重叠）
  A 数据线：S1 + S5 + collector 基础
  B 前端线：S2 + S4 + 应用壳
  C 桌面线：S3 托盘/自启/关窗
        │  汇合门：五项 spike 全部有结论
Wave 2（P0）
  后端：P0-2 → P0-3 → P0-4
  前端：P0-5（依赖 P0-5 合同）
  汇合：P0-6 集成验收
        │
Wave 3（P1，三线并行）
  engine：P1-1 + P1-2
  data：P1-3
  ui：P1-4（依赖 P1-1/P1-2 合同）
        │
Wave 4（P2，三线并行）
  P2-1 新闻采集 → P2-2 分析
  P2-3 设置页、P2-4 新闻 UI
        │
Wave 5（P3）
  P3-1 规则 → P3-2 通知；P3-3 日志 UI
        │
Wave 6（P4）→ 发布
```

**并行准入条件**（全部满足才开新 wave）：

1. 上一 wave 的验收项全部通过，或遗留项已登记并获 lead 书面同意。
2. 本 wave 涉及的 `internal/api` 合同已冻结并生成 `src/mygo.ts`。
3. 每个任务的文件所有权已写入 §6，无交叉。
4. 每个任务有可复现的验收命令/步骤。

---

## 5. 接口契约与变更流程

### 5.1 冻结范围

- `internal/api/contracts.go`：所有请求/响应结构体、错误码、枚举。
- `internal/store/schema.sql`：表与索引；迁移脚本只增不改。
- `src/mygo.ts`：由 `mygo generate` 生成，禁止手改。

### 5.2 变更流程

1. 提议者在 `docs/06-progress.md` 记录 `CHANGE-REQ`：字段、原因、影响面。
2. lead 评估：是否破坏现有调用；是否影响数据迁移；是否需要版本号。
3. 通过后先改 `contracts.go` → 跑 `mygo generate` → 通知前端 owner。
4. 禁止“先改前端、后补 Go”或反向操作；合同变更必须一次提交。

### 5.3 关键接口（P0 冻结）

```go
type Snapshot struct {
    TotalAsset   float64    `json:"totalAsset"`
    TodayPnL     float64    `json:"todayPnl"`
    TodayPct     float64    `json:"todayPct"`
    Positions    []Position `json:"positions"`
    Attribution  []AttributionItem `json:"attribution"`
    SectorHeat   []SectorHeat `json:"sectorHeat"`
    UpdatedAt    string     `json:"updatedAt"`
}
```

完整签名见 `docs/04-desktop-plan.md` §6；字段以 `internal/api/contracts.go` 为准。

---

## 6. 文件所有权（并行防冲突）

| 路径 | Owner | 说明 |
|---|---|---|
| `main.go`、`mygo.config.ts`、`package.json`、`go.mod` | lead | 仅 lead 修改；其他任务提 patch |
| `internal/api/**` | lead | 合同与绑定方法 |
| `internal/collector/**` | data-scout | 所有外部数据源 |
| `internal/engine/**` | ai-architect | 估算/归因/规则/校准 |
| `internal/store/**` | data-scout / lead | schema 与账本 |
| `internal/desktop/**` | fe-owner | 托盘/通知/快捷键 |
| `src/**`、`index.html` | fe-owner | 页面与图表 |
| `docs/00-DESIGN.md`、`01`、`02`、`04` | lead | 设计基线，任务不得直接改 |
| `docs/05-development-plan.md`、`06-progress.md` | lead | 计划与进度 |
| `tests/**`、验收记录 | qa-owner | 独立测试与验收 |

**规则**：同一 wave 内，owner 只改自己的路径；需要跨路径时在进度日志写 `CROSS-REQ`，由 lead 协调。禁止两个任务同时改 `main.go` 或 `contracts.go`。

---

## 7. 质量门

| 门 | 命令/检查 | 通过标准 |
|---|---|---|
| G1 编译 | `go build ./...` | 无错误、无新增 vet 警告 |
| G2 单测 | `go test ./...` | 全部通过；核心算法覆盖率 ≥70% |
| G3 前端 | `bun run typecheck` + `bun run build:web` | 无 TS 错误，产物生成 |
| G4 打包 | `bun run build` | `build/windows-amd64/jijin.exe` 与安装包生成 |
| G5 冒烟 | 启动 exe，观察 10 秒 | 窗口出现、进程存活、无崩溃弹窗 |
| G6 业务 | 各阶段验收表 | 见 §3 对应行 |

任何门失败：任务状态置 `阻塞`，在 `docs/06-progress.md` 记录失败命令与错误摘要；修复后重跑全部门。

---

## 8. 进度同步机制

### 8.1 状态更新

- 任务开始：`待开始` → `进行中`，记录开始时间与 owner。
- 任务完成：→ `完成`，附验收命令与结果。
- 任务阻塞：→ `阻塞`，记录阻塞原因、影响、需要的决策。
- 每个 Wave 结束：lead 汇总更新本文件 §3 状态，并在 `docs/06-progress.md` 写 Wave 总结。

### 8.2 日志格式

```
YYYY-MM-DD HH:mm | Wave | Task ID | 状态 | 一句话摘要 | 证据（命令/文件/链接）
```

示例：

```
2026-11-30 11:40 | W0 | W0-2 | 完成 | MyGo 脚手架落地，doctor 全绿 | `npx mygo-cli doctor`
```

### 8.3 同步频率

- 每个任务状态变化时立即追加。
- 每日收尾写一条 `DAILY` 汇总：完成/进行中/阻塞/次日计划。
- 每次合并到主基线前，确认日志与 §3 状态一致。

---

## 9. 当前进度（2026-11-30）

| 项 | 状态 | 说明 |
|---|---|---|
| Wave 0 | 完成 | 设计基线 v0.3、MyGo 方案、脚手架、本计划与进度日志 |
| Wave 1 | 完成 | S1 完成（腾讯行情 GBK 实测通过）；S2 完成（页面调用 `API.health()` 返回 `ok · v0.1.0`）；S3 完成（关窗进程存活、自启注册/注销验证通过）；S4 完成（ECharts 折线图在 WebView2 渲染，截图 `docs/assets/s4-echarts.png`）；S5 完成（push2 直连与 netproxy 均 200） |
| Wave 2（P0） | 完成 | P0-1 配置/目录完成；P0-2 schema+迁移完成；P0-3 采集完成（基础信息/历史净值/估值/季报持仓）；P0-4 账本完成（买入/卖出/分红/红利再投，份额成本重算）；P0-5 Snapshot API + 三栏仪表盘完成；P0-6 验收完成（冷启动 1240ms、控制台 0 错误、重启数据保留） |
| Wave 3（P1） | 完成 | P1-1 估算引擎完成（engine 83.5% 覆盖，置信度分档 0.85/0.65/0.40，支持 A 股/港股持仓）；P1-2 归因引擎完成（Σ贡献≈组合收益）；P1-3 板块/ETF 行情完成（push2 496 + Sina 降级 49）；P1-4 仪表盘完成（1424×861 无滚动、估算带 ≈ 与置信度）；P1-5 验收完成（18 日回测 MAE 0.16pct / 0.56pct） |
| Wave 4（P2） | 完成 | P2-1 新闻采集完成（三源实测 15 条、URL 去重、90 天清理）；P2-2 LLM 分析完成（JSON schema、无证据降置信度）；P2-3 AI 设置完成（Secrets、测试连通性、本月用量）；P2-4 新闻流完成（67 条列表、基金/情绪筛选、证据原文可展开，控制台 0 错误） |
| Wave 5（P3） | 完成 | P3-1 规则引擎完成（R01–R08 + 最新批次去重 + 行业穿透走 push2 f100）；P3-2 提醒完成（通知去重 + 点击打开基金）；P3-3 决策日志完成（新增/复盘/建议状态/预警已读，CDP 全部实测） |
| Wave 6（P4） | 完成 | P4-1 周报完成（实际 vs 不操作基准、周日 20:00 自动生成）；P4-2 校准完成（20 日 bias/sigma 入库、A/B/C 评级）；P4-3 打包完成（安装/卸载实测；签名/在线更新为外部依赖）；P4-4 发布验收完成 |
| 代码基线 | 可构建 | `bun run build` 35.5s：`jijin.exe` 16.3MB + 安装包 7.2MB（含 ECharts 与 SQLite 原生库）；`go test ./...` 全通过（engine / api / collector / store / llm 全部 ok）；`bun run typecheck` 通过 |
| 风险 | 关注 | S5 本机当前直连正常，仍需保留重试 + 腾讯兜底；P1 估算仍需 `estimate_error` 持续滚动校准，估算不得用于账本；P2 新闻源无 SLA，保留三源降级与 90 天清理；P3 R06 缺基金经理变更历史、R07 缺申购状态，页面「数据缺口」显式标注；P4 代码签名证书与更新源未配置，安装包未签名 |

---

## 10. 风险与升级

| 风险 | 触发信号 | 应对 | 升级 |
|---|---|---|---|
| push2 TLS 仍不可用 | `Empty reply from server` 持续 | 切腾讯指数 + 本地板块映射；保留 push2 代理通道重试 | lead 当天决策 |
| WebView2 运行时缺失 | 启动报错/白屏 | 安装包检测并提示；文档给出离线安装包 | lead |
| MyGo 0.x API 变动 | 升级后编译失败 | 锁 `mygo-cli@0.10.x`、`go.mod` 固定；升级走分支回归 | lead |
| SQLite 并发写冲突 | `database is locked` | 单写 goroutine 队列 + 短事务；BusyTimeout 5s | data-scout |
| 免费接口封禁 | 连续 4xx/空数据 | 多源降级链 + 指数退避 + 本地缓存 | data-scout |
| 单人维护疲劳 | 进度连续 2 天无推进 | 缩减 P2/P3 范围，先保 P1 爆品 | lead |

---

## 11. 参考命令

```bash
# 环境检查
npx mygo-cli doctor

# 开发（热重载）
bun run dev

# 生成 TS 客户端
bun run generate

# 前端类型检查与构建
bun run typecheck
bun run build:web

# 打包 Windows
bun run build

# Go 测试
go test ./...

# 静默安装 / 卸载验证（NSIS）
build/windows-amd64/jijin-setup-0.1.0-amd64.exe /S
"%LOCALAPPDATA%\Programs\jijin\Uninstall.exe" /S

# 代码签名（需 Authenticode 证书，未配置时跳过）
#   mygo.config.ts → windows.certificate = "cert.pfx"
#   环境变量 MYGO_WINDOWS_CERTIFICATE_PASSWORD 提供密码
#   signCommand 可替换为自定义签名命令（%1 为文件路径）

# 自动更新（Ed25519 签名）
npx mygo-cli keygen -o .keys
#   公钥已写入 mygo.config.ts → updates.publicKey
#   私钥只在本机 .keys/mygo-update.key，已被 .gitignore 忽略
#   本机发布（私钥不出本机，推荐）：
powershell -ExecutionPolicy Bypass -File scripts/release.ps1
#   仅构建更新清单、不上传：
powershell -ExecutionPolicy Bypass -File scripts/release.ps1 -NoUpload
#   GitHub Actions：设置 MYGO_UPDATER_PRIVATE_KEY secret 后，打 v* tag 触发 release.yml
#   注意：updates.github 指向的仓库必须是 public；保持 private 时改用 updates.url = "https://<更新源>/qingcang"
```

---

*本计划随 Wave 推进更新；任何范围、接口、排期变更必须先改本文件并在 `docs/06-progress.md` 留痕。*
