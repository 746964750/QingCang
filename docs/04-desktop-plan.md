# 04 · 桌面端落地方案（MyGo）

> 决策：**桌面应用，MyGo 0.10.0** ｜ 2026-11-30
> 依据：聪哥拍板选桌面形态；本机实测 `mygo doctor` 全绿、`mygo build` 产出可执行文件并成功启动；MyGo 的 Go 后端可覆盖全部需求，无需 Python sidecar
> 版本说明：本文件于 2026-11-30 从 tinyjs 方案切换为 MyGo 方案，切换依据见 §1

---

## 0. 结论

**用 MyGo，不用 tinyjs，也不用 Tauri + Python sidecar。**

三句话：① 本项目不需要 akshare——实测的 11 个数据接口全是 HTTPS + JSON/XML/GBK，Go 的 `net/http` 直接拿，GBK 用 `golang.org/x/text` 一行转换。② 5 只基金的估算与归因是加权求和级别，Go 毫秒完成，pandas 在这里没有用武之地。③ MyGo 的后端就是 Go 主进程，`time.Ticker` + goroutine 做定时采集，与窗口是否可见完全无关。

打包实测（探针项目）：Windows x64 `my-app.exe` **9.9MB** + NSIS 安装包 **3.3MB**；jijin 功能更多，预计 10-12MB。无端口、无本地 HTTP 服务，API Key 存 Windows 凭据管理器。

---

## 1. 为什么是 MyGo（以及为什么放弃 tinyjs）

### 1.1 先确认：这个项目不需要 Python 侧车

| 判断 | 事实 |
|---|---|
| akshare 是必需品？ | **不是**。akshare 只是把这些 HTTP 接口封装成 Python 函数 |
| 数据接口需要 Python 吗？ | 不需要。`fundcomapi` / `f10/lsjz` / `push2` / `qt.gtimg.cn` / RSS 全部是 HTTP |
| 数据处理需要 pandas 吗？ | 不需要。持仓 5 只，归因是 `Σ(权重×涨跌)`，排序取 Top3 |
| 需要 numpy 回测吗？ | v1 不需要。回撤/相关性用 Go 循环足够；真要重算，SQLite 窗口函数更直接 |

**结论**：抓取与计算都可以在 Go 里原生完成，"必须带 Python"这个前提不成立。

### 1.2 本机环境实测（2026-11-30）

| 项 | 结果 |
|---|---|
| Go | `go1.27.3 windows/amd64`（由 `GOTOOLCHAIN=auto` 经 GOPROXY 自动拉取；系统安装的是 1.26.10） |
| Bun | 1.4.5 |
| WebView2 Runtime | 158.0.4370.45 |
| `mygo doctor` | go / bun / webview2 / signtool / gh / cargo 全部通过；`makensis` 缺失，`mygo build` 自动下载 NSIS 3.13 |
| `mygo build` | 探针项目 1m12s 完成：`my-app.exe` 9.9MB + `my-app-setup-0.1.0-amd64.exe` 3.3MB |
| 启动冒烟 | 构建产物双击启动成功，进程存活、占用约 40MB 内存 |

### 1.3 三个候选的对比

| 维度 | MyGo 0.10.0 | tinyjs 0.76.x | Tauri + Python sidecar |
|---|---|---|---|
| 打包体积 | exe 9.9MB + 安装包 3.3MB（探针实测） | ~6MB（未实测） | 50MB+ |
| 运行时 | Go 单进程 + 系统 WebView2 | launcher + txiki.js 双进程 | Rust + Python 双运行时 |
| 采集 | `net/http` + `netproxy.Transport`（走系统代理，含 PAC/WPAD） | 后端 `fetch`（TLS 兼容性待验） | akshare |
| 并发/定时 | goroutine + `time.Ticker`，真并行 | 单线程事件循环 | asyncio + 守护进程 |
| GBK 解码 | `golang.org/x/text` 原生支持 | `TextDecoder('gbk')` 待 spike | Python 原生 |
| 构建 | `mygo build`，无 cgo，任意平台交叉编译 | 需对应平台构建 | 双运行时打包 |
| 托盘/自启/通知/密钥 | 官方内置（`NewTray` / `SetOpenAtLogin` / `Notification` / `Secrets`） | 官方内置 | 需分别接插件 |
| 学习成本 | Go 语法（新） | JS（已会） | Rust + Python |
| 结论 | ✅ **选用** | 备选（体积更小） | 放弃 |

### 1.4 切换的三个硬理由

1. **S5（push2 TLS）从"最高风险"变成"可解"**：data-scout 实测本机直连 `push2.eastmoney.com` 出现 `Empty reply from server`，代理通道正常。MyGo 提供 `netproxy.Transport()`，让 Go 请求走和页面一致的系统代理链路（环境变量 → 系统设置 → PAC/WPAD），这是 tinyjs 下要自己搭代理才能做到的事。
2. **GBK 不再是 spike**：Go 扩展库直接支持 GBK/GB18030 解码，腾讯行情中文乱码问题在语言层面消失。
3. **单进程 + 真并发**：采集、计算、SQLite 全在一个 Go 进程里，goroutine 调度不受 WebView 节流影响；同时保留"无端口、无本地服务"的桌面形态。

**代价**：包体积从 tinyjs 的 ~6MB 增到 ~10MB；需要写 Go（聪哥主栈是 JS/Python，预留 1 天熟悉成本，见 §10）。

---

## 2. 能力核对表

| 需求 | MyGo 能力 | 结论 |
|---|---|---|
| HTTP 采集 | Go `net/http` + `netproxy.Transport` | ✅ |
| JSON / XML 解析 | `encoding/json` + `encoding/xml` | ✅ |
| GBK 解码（腾讯行情） | `golang.org/x/text/encoding/simplifiedchinese` | ✅ 无需 spike |
| 结构化存储 | 官方 `sqlite` 插件（Zig 预编译，无 cgo） | ✅ |
| 定时任务 | `time.Ticker` + goroutine | ✅ |
| 后台常驻 | 托盘 + `win.OnClose` 阻止关闭 + `win.Hide()` | ✅ |
| 页面 ↔ 后端 | `mygo.Bind` + `mygo generate` 生成 TS 客户端 | ✅ |
| 图表 | WebView2 + ECharts | ✅ |
| API Key 保管 | `mygo.Secrets`（Windows 凭据管理器） | ✅ |
| 开机自启 | `mygo.App.SetOpenAtLogin` | ✅ |
| 防休眠 | `mygo.Power.KeepAwake` | ✅ |
| 桌面通知 | `mygo.NewNotification` | ✅ |
| 打包 | `mygo build`，无 cgo 交叉编译；Windows 出 exe + NSIS | ✅ 本机实测 |

**已知坑（MyGo 文档/实测确认，设计时必须绕开）**：

| 坑 | 应对 |
|---|---|
| 页面侧 SQL 拒绝 `ATTACH` / `DETACH` / `VACUUM INTO` | 备份与跨库操作放 Go 绑定方法，用 Go 侧 `db.Execute` |
| `mygo generate` 产出的是 TypeScript 客户端（依赖 `mygo-runtime`） | 前端用 Vite + TypeScript，放弃"无构建" |
| WebView2 自定义协议 1MB 才交付、无 SSE | 用 30s 快照轮询；需要即时通知用 `mygo.NewEvent` 事件 |
| `App.Run` 必须在主 goroutine，初始化过早会 panic | 数据库迁移、托盘、窗口全部放 `App.WhenReady` |
| 托盘不阻止退出：最后窗口关闭即退出 | `win.OnClose` + `PreventDefault` + `Hide`；`OnBeforeQuit` 置退出标志 |
| 绑定方法各自 goroutine 可阻塞；事件回调在主线程 | 采集/计算可阻塞；菜单、快捷键回调立即返回 |
| dev 构建 identifier 为 `<identifier>.dev` | 数据目录与 Secrets 服务名 dev/正式天然隔离，不要混用 |
| Windows 未签名触发 SmartScreen | 自用可忽略；分发前配 `windows.certificate` 或 `signCommand` |

---

## 3. 进程与通信

```
┌─────────────────────────────────────────────────────┐
│  jijin.exe（Go 单进程，~10MB）                       │
│                                                      │
│  ┌────────────────────────────────────────────────┐  │
│  │  Window（WebView2）                             │  │
│  │  Vite + TypeScript + ECharts                    │  │
│  └───────────────┬────────────────────────────────┘  │
│                  │ mygo.Bind / 生成 TS 客户端          │
│  ┌───────────────▼────────────────────────────────┐  │
│  │  api       暴露给页面的方法（Go struct）          │  │
│  ├────────────────────────────────────────────────┤  │
│  │  collector 行情 / 净值 / 新闻（net/http）         │  │
│  │  engine    估算 / 归因 / 规则 / 校准（goroutine）  │  │
│  │  store     SQLite (WAL, 官方插件)                │  │
│  │  llm       OpenAI 兼容客户端                     │  │
│  └────────────────────────────────────────────────┘  │
└──────────────────────────────────────────────────────┘
                 │
                 ▼
        LLM API（用户自配 baseUrl / model / key）
```

**没有 HTTP、没有端口、没有 SSE。** 页面要数据就调 Go 绑定方法；Go 要推数据就用 `mygo.NewEvent[T]` 发事件（页面 `events.xxx.on(...)` 订阅）。

**刷新模型**：页面每 30 秒调一次 `api.snapshot()` 拿全量快照（几 KB，进程内 IPC，开销可忽略）。比事件订阅简单，且天然容错——断一次不影响下一轮。事件只用于"必须立刻知道"的场景：净值披露完成、规则告警触发。

---

## 4. 定时设计

Go 侧只用一个 `time.NewTicker(10 * time.Second)` 心跳 + 时间判断，不引入 cron 库。

| 触发条件 | 任务 | 说明 |
|---|---|---|
| 交易日 09:30–15:00，每 60s | 板块 + ETF 行情 → 重算估算 | 非交易时段自动跳过 |
| 交易日 15:05 | 拉当日 ETF 收盘价 | 场内有真实收盘价 |
| 交易日 21:00–23:00，每 30min | 拉官方净值，直到全部更新 | 主动基金披露晚，需要重试 |
| 每 10min（07:00–23:00） | 新闻抓取 → 去重 → 入队分析 | 单源 ≤1 req/2s |
| 每日 02:00 | `VACUUM INTO` 备份，保留 14 份 | 顺带清理 90 天前新闻正文 |
| 启动时 | 补抓缺失日期 + 重算最近 20 日校准 | 关机/睡眠后的补偿 |

**幂等**：每个任务带 `last_run_at`，重复触发直接跳过。采集写入用 `INSERT OR REPLACE`。

**实现要点**：心跳 goroutine 只做时间判断，真正任务 `go task()` 异步执行，避免长任务阻塞下一拍；同一任务用 `sync.Mutex` 或 `atomic.Bool` 防重入。

---

## 5. 存储

单文件 `App.Path(mygo.PathUserData)/jijin.db`（Windows：`%AppData%\jijin\jijin.db`），WAL 模式。表结构沿用 `00-DESIGN.md §3.2`，两处调整：

1. 增加 `etf_quote`（场内实时价/收盘价），与 `fund_estimate` 分开——场内有真价，场外只有估算，混在一张表会污染语义。
2. `settings` 表存用户配置（仓位上限、提醒阈值、AI provider），API Key 单独进 `mygo.Secrets`，**绝不入库**。

**SQLite 并发**：官方插件是单写者模型，写操作包在短事务里，不做长事务；批量写入用 `Transaction` 包住 200 条以内。备份用 Go 侧 `db.Execute("VACUUM INTO ?", path)`，不经过页面。

---

## 6. 后端接口（Go 绑定方法）

```go
type API struct{ ... }

func (a *API) Snapshot(ctx context.Context) (Snapshot, error)   // 总资产、今日盈亏、归因、板块热力
func (a *API) Positions(ctx context.Context) ([]Position, error)
func (a *API) Position(ctx context.Context, code string) (PositionDetail, error)
func (a *API) News(ctx context.Context, q NewsQuery) ([]NewsItem, error)
func (a *API) Advice(ctx context.Context) ([]Advice, error)
func (a *API) AddJournal(ctx context.Context, e JournalEntry) error
func (a *API) GetSettings(ctx context.Context) (Settings, error)
func (a *API) SetSettings(ctx context.Context, patch SettingsPatch) error
func (a *API) TestAI(ctx context.Context) (AITestResult, error)
func (a *API) RunAI(ctx context.Context) error
```

`mygo generate` 生成 `src/mygo.ts`，页面侧得到类型安全客户端：

```ts
import { api } from "./mygo";
const snap = await api.snapshot();
```

错误统一用 Go `error` 返回，生成的客户端抛 `CallError`；页面只在顶层捕获一次并 toast，不做异常分支地狱。

---

## 7. AI 配置层（用户自填）

统一走 **OpenAI 兼容协议**——DeepSeek、通义（dashscope 兼容模式）、Kimi、OpenAI、本地 Ollama 都支持，一套客户端打通。

```json
{
  "provider": "openai-compatible",
  "baseUrl": "https://api.deepseek.com/v1",
  "model": "deepseek-chat",
  "temperature": 0.2,
  "maxTokens": 1200,
  "monthlyBudgetCNY": 50,
  "routing": { "classify": "cheap", "explain": "strong" }
}
```

| 项 | 存放位置 | 理由 |
|---|---|---|
| `apiKey` | `mygo.Secrets`（Windows 凭据管理器） | 不进数据库、不进明文配置、不进日志 |
| 其余配置 | `settings` 表 | 可导出、可备份 |
| 用量统计 | `ai_usage` 表（日期、tokens、估算费用） | 月预算到 80% 提醒一次 |

**分级路由**：新闻分类用便宜模型（每天 200 条），归因解释用强模型（每天 3-5 次）。这是成本控制的主要手段。

**未配置时的降级**：AI 功能整体隐藏，归因卡只显示规则层结果（数字 + 板块），不显示"为什么"段落。**不能因为没有 API Key 就让核心功能不可用**——归因卡的骨架不依赖 LLM。

---

## 8. 目录结构

```
jijin/
├─ mygo.config.ts              # name/slug/identifier/version、dev/build 命令、打包配置
├─ go.mod
├─ main.go                     # 入口：Bind、WhenReady、托盘、Run
├─ internal/
│  ├─ api/
│  │  └─ api.go                # 暴露给页面的方法
│  ├─ collector/
│  │  ├─ fund.go               # 净值 / 估值 / 基础信息 / 持仓
│  │  ├─ market.go             # 板块 / 指数 / ETF
│  │  └─ news.go               # RSS / 快讯 / 公告
│  ├─ engine/
│  │  ├─ estimate.go           # 盘中估算
│  │  ├─ attribute.go          # 归因
│  │  ├─ rule.go               # 规则引擎
│  │  └─ calibrate.go          # 误差校准
│  ├─ llm/
│  │  ├─ client.go             # OpenAI 兼容
│  │  └─ prompts/
│  └─ store/
│     ├─ db.go
│     └─ schema.sql
├─ src/                        # Vite + TypeScript 前端
│  ├─ main.ts
│  ├─ mygo.ts                  # mygo generate 产出，勿手改
│  ├─ charts.ts
│  └─ style.css
├─ index.html
├─ resources/
│  └─ icon.png                 # 1024×1024
├─ dist/                       # 前端构建产物（mygo build 嵌入 exe）
└─ data/                       # 运行时生成，不入库
   ├─ jijin.db
   └─ backups/
```

---

## 9. 开工前 Spike（半天，只做验证不写业务）

| # | 验证项 | 通过标准 | 不通过时的退路 |
|---|---|---|---|
| S1 | Go GBK 解码腾讯行情 | 中文不乱码（单测即可，预期必过） | 改用 push2（UTF-8）为主源，腾讯只取数字字段 |
| S2 | 页面 ↔ Go 绑定互调 | `mygo generate` + 双向调用通，返回 JSON | 降级为纯轮询 |
| S3 | 托盘 + 开机自启 + 关窗不退出 | 关窗后进程存活、托盘可唤回、登录自启生效 | 退化为普通窗口应用 |
| S4 | ECharts 在 WebView2 渲染 | 折线 + 饼图正常，无闪烁 | 换轻量图表库（uPlot） |
| S5 | push2 本机 TLS 直连 | 能拿到 JSON | 切 `netproxy.Transport()` 走系统代理；再不行用 HTTP/1.1 或腾讯兜底 |

**S5 是最高风险项**：data-scout 实测本机直连 push2 出现 `Empty reply from server`，但代理通道正常。MyGo 的 `netproxy.Transport()` 可以直接复用系统代理（含 PAC/WPAD），这是本方案相对 tinyjs 的关键优势，第一天必须验证。

---

## 10. 里程碑（调整后）

| 阶段 | 内容 | 工期 |
|---|---|---|
| **S 阶段** | 5 项 spike 全部跑通 | 0.5 天 |
| **P0** | MyGo 应用骨架、建表、手动录入 5 只基金、拉净值 | 1-2 天（首次写 Go 预留 +1 天） |
| **P1** | 估算 + 盈亏 + 板块热力 + 归因卡（无 AI） | 3-4 天 |
| **P2** | AI 配置层 + 新闻管道 + 利好判定 | 3 天 |
| **P3** | 规则引擎 + 提醒 + 决策日志 | 2 天 |
| **P4** | 周报 + 估算校准 + 打包 | 2 天 |

与 tinyjs 方案基本持平：少掉双进程与命名管道，多出 Go 上手与 Vite 构建链。

---

## 11. 风险

| 风险 | 影响 | 应对 |
|---|---|---|
| MyGo 仍是 0.x，API 可能变动 | 升级即返工 | 锁 `mygo-cli@0.10.x` / `go.mod` 固定 mygo 版本，升级走分支回归 |
| Go 学习曲线 | 前期开发变慢 | P0 预留 +1 天；只用一个 `main.go` + `internal/` 分层，不引入复杂框架 |
| Windows 未签名 | SmartScreen 警告 | 自用可忽略；分发前配代码签名 |
| WebView2 运行时缺失 | 页面打不开 | Windows 11 自带；安装包可检测并提示安装 |
| 免费接口封禁/改版 | 数据断供 | 多源冗余 + 本地缓存兜底 + 接口抽象层 |
| SQLite 单写者 | 并发写冲突 | 短事务 + 单 goroutine 写入队列 |
| 单一 Go 运行时，无 Python 兜底 | 复杂分析受限 | v1 不承诺复杂回测；需要时再引入外部进程 |

---

*本方案替代 `03-stack.md` 中的「方案 D：本地单体 Web」，同时替代本文件此前的 tinyjs 版本。`03-stack.md` 保留作为选型过程的存档，其中数据流、DDL、备份策略仍然有效。*
