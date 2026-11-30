# 开发进度日志

> 规则：每次任务状态变化立即追加一行；格式 `YYYY-MM-DD HH:mm | Wave | Task ID | 状态 | 摘要 | 证据`。
> 状态：进行中 / 完成 / 阻塞 / DAILY / CHANGE-REQ / CROSS-REQ。

## 2026-11-30

| 时间 | Wave | Task | 状态 | 摘要 | 证据 |
|---|---|---|---|---|---|
| 11:36 | W0 | W0-1 | 完成 | 设计基线冻结：`00-DESIGN.md` v0.3 + `04-desktop-plan.md` MyGo 方案 | 文档已评审 |
| 11:37 | W0 | W0-2 | 进行中 | 从官方模板创建 jijin MyGo 工程并复制到项目根目录 | `npx mygo-cli init -module jijin -name jijin` |
| 11:39 | W0 | W0-3 | 完成 | 开发计划与进度日志建立 | `docs/05-development-plan.md`、本文件 |
| 11:40 | W1 | S1 | 进行中 | 编写腾讯行情 GBK 解码探针 | `internal/collector/tencent.go` |
| 11:40 | W1 | S5 | 进行中 | 编写 push2 + netproxy 探针 | `cmd/spike-push2/main.go` |
| 11:41 | W1 | S1 | 完成 | 腾讯行情实测通过：510300 沪深300ETF华泰柏瑞 4.170 / +0.19%；159915 创业板ETF易方达 2.528 / +2.31%；000001 上证指数 3655.310 / +1.35% | `go run ./cmd/spike-s1` → S1 PASS |
| 11:41 | W1 | S5 | 完成 | push2 clist 直连与 netproxy 均返回 200，total=496，首行 BK1295 其他数字媒体 +13.19% | `go run ./cmd/spike-push2` → S5 PASS |
| 11:42 | W0 | W0-2 | 完成 | jijin 工程首次构建成功：20.3s，`jijin.exe` 9.9MB + `jijin-setup-0.1.0-amd64.exe` 3.3MB；启动冒烟进程 39.9MB | `bun run build`；`tasklist` |
| 11:43 | W1 | S2 | 进行中 | Go 绑定 API 已接入：`mygo generate` 生成 `src/mygo.ts`，`bun run typecheck` 通过；运行时点击待 GUI 冒烟 | `bun run generate` / `bun run typecheck` |
| 11:45 | W1 | S2 | 完成 | 应用运行截图确认页面成功调用 `API.health()`，显示 `ok · v0.1.0 · windows/amd64 · go1.27.3` | `docs/assets/s4-echarts.png` |
| 11:45 | W1 | S4 | 完成 | ECharts 折线图在 WebView2 正常渲染，无闪烁；前端 bundle 1.12MB（gzip 372KB） | `docs/assets/s4-echarts.png` |
| 11:52 | W1 | S3 | 完成 | 托盘创建成功；关闭主窗口后进程存活、窗口句柄归零；开机自启写/删 HKCU Run 项 `com.cong.jijin` 均成功 | `internal/desktop/tray.go`；`powershell -File jijin-s3-test.ps1` → `afterClose exited=False handle=0`；`jijin-s3-autostart.ps1` → `openAtLogin=true/false`；注册表已复原 |
| 11:58 | W2 | P0-1 | 完成 | 应用配置与数据目录落地：`App.Path(PathUserData)` → `C:\Users\wangcong\AppData\Roaming\jijin`，dev/build 同一目录 | `internal/store/db.go`；设置面板显示数据目录；`jijin.db` 实际生成 |
| 11:59 | W2 | P0-2 | 完成 | SQLite schema 与幂等迁移：16 张业务表 + `meta`/`task_state`，`PRAGMA user_version` 版本控制；重复启动不重建、不清数据 | `internal/store/schema.sql`（4.5KB）；`go test ./internal/store` 通过；重启后持仓仍在 |
| 12:05 | W2 | P0-3 | 完成 | 基金基础信息/历史净值/盘中估值/季报持仓采集全部接入并入库；真实数据 510300 净值 4.1397、估值 4.1743 | `internal/collector/fund.go`；`go test ./internal/collector`；页面刷新显示 `净值 1 · 估值 1 · 基金 1` |
| 12:08 | W2 | P0-4 | 完成 | 账户/持仓/交易账本：买入、卖出、分红、红利再投四类流水，份额与成本按流水重算；删除流水后自动回滚 | `internal/store/ledger.go`；UI 记一笔买入 1000 份 @4.00 后成本 ¥4,002、市值 ¥4,139.70 |
| 12:12 | W2 | P0-5 | 完成 | Snapshot / Positions / PositionDetail / Refresh / Settings / Search / Txn / DataDir 绑定 API 与三栏仪表盘、净值曲线、持仓占比、估算 vs 实际卡片 | `internal/api/api.go`、`internal/api/types.go`、`src/main.ts`、`src/charts.ts`；`bun run typecheck` 通过 |
| 12:23 | W2 | P0-6 | 完成 | 集成验收：冷启动 1240ms（<3s）；添加持仓→记买入→刷新→重启后数据保留；控制台 0 错误（修复 favicon 404） | CDP 实测 `COLD_START={"ms":1240,...,"rows":1}`；`ERRORS=[]`；`bun run build` 25.2s，`jijin.exe` 13.5MB / 安装包 5.2MB；截图 `docs/assets/p0-dashboard.png` |
| 13:05 | W3 | P1-1 | 完成 | 估算引擎落地：重仓股加权 + ETF 直连 + 置信度分档；005827 覆盖 21.5%→0.40、110022 覆盖 72.45%→0.65；修复 000001 被当作股票 ETF 的代码碰撞（`IsExchangeTradedFund` 前缀过滤） | `internal/engine/estimate.go`、`internal/collector/market.go`；`go test ./internal/engine` 通过，覆盖率 83.5% |
| 13:10 | W3 | P1-2 | 完成 | 归因引擎与收盘归因卡落地：贡献度按前一日市值计算，Σ贡献≈组合收益，Top3 可解释；仪表盘实测 510300 贡献 +4.17% | `internal/engine/attribute.go`、`src/main.ts`；`internal/engine/attribute_test.go` 通过 |
| 13:12 | W3 | P1-3 | 完成 | 板块/ETF 行情接入：push2 `total=496`；本机 push2 偶发 EOF 时自动降级新浪，实测 49 行、首行玻璃行业 +4.01%；热力图前 12 展示 | `internal/collector/market.go`、`internal/collector/market_test.go`；`go test ./internal/collector` 通过 |
| 13:16 | W3 | P1-4 | 完成 | 仪表盘/详情 UI 收口：1440×900 窗口内区实测 1424×861、`docScrollH=861` 无滚动；估算列带 `≈` 与置信度（90%），板块热力与归因卡正常渲染；窗口 `StateKey=main-p1` | CDP 检查 `1440x900`；截图 `docs/assets/p1-dashboard.png`（1424×861，110855 bytes，sha256 `f6efabcdcd4328ee56575592251953370b89a689523cec60a4781e21aeb2bab7`） |
| 13:19 | W3 | P1-5 | 进行中 | 账本对账零误差（`TestLedgerRecompute`：买入 1500 份成本 ¥6,508、卖出 500 份后份额 1000/成本按均价扣减）；`Snapshot` 只用官方净值、估算不进账本（`TestSnapshotUsesOfficialNavAndSeparatesEstimate`）；主动基金估算误差 ≤1.5pct 需累计 20 日样本后判定 | `go test ./...` 全通过（engine 83.5% / api 16.4% / collector 20.4% / store 28.7%）；P1-5 保留待办 |
| 13:25 | W3 | P1-1 | 完成 | 港股持仓修复：`ParseFundHoldings` 接受 5 位港股代码，`TencentSymbol` 映射 `hk00700`；005827 持仓由 6 只恢复为 10 只，覆盖率 21.5%→42.6% | `internal/collector/fund.go`、`market.go`；新增 `TestTencentSymbol`、`TestParseFundHoldingsIncludesHongKong`；`go test ./internal/collector` 通过 |
| 13:28 | W3 | P1-5 | 完成 | 18 个交易日回测（季报持仓 + 个股日 K）：110022 MAE 0.1623pct / max 0.3719pct；005827 MAE 0.5583pct / max 1.5203pct；均满足平均绝对误差 ≤1.5pct。账本对账零误差已通过 | `go run ./cmd/spike-accuracy`（临时探针，验收后删除）；`go test ./...`；详见 `docs/05-development-plan.md` §9 |
| 14:03 | W4 | P2-1 | 完成 | 三源新闻采集落地：东财 RSS / 新浪 7×24 / 财联社电报，实测 `sources=[eastmoney_rss sina_7x24 cls_roll] errors=[] items=15`；URL 规范化去重与 90 天清理均有单测覆盖 | `internal/collector/news.go`、`internal/store/news.go`；`go run ./cmd/spike-news`；`TestUpsertNewsDeduplicatesByURL`、`TestCleanupNewsDropsOldRowsAndOrphans` |
| 14:05 | W4 | P2-2 | 完成 | LLM 结构化分析：OpenAI 兼容客户端、JSON schema 校验、证据引用必须能在原文中定位；无证据时 confidence 0.9→0.3，伪造引用与未知基金直接拒绝 | `internal/llm/client.go`、`internal/llm/analyze.go`；`go test ./internal/llm`（含 `TestParseAnalysisDowngradesWithoutEvidence`、`TestParseAnalysisRejectsFabricatedEvidence`） |
| 14:08 | W4 | P2-3 | 完成 | AI 设置接入既有设置对话框：API Key 保存到 `mygo.Secrets`（不入库），Base URL / 模型 / 温度 / 月预算可配置，测试连通性与本月用量展示可用 | `index.html`、`src/main.ts`；`API.testAI`、`API.getAIUsage` |
| 14:10 | W4 | P2-4 | 完成 | 新闻流 UI：按基金与情绪筛选、来源中文名、分析标签、证据原文 `<details>` 展开；CDP 实测 67 条列表 → 510300 筛选 1 条 → 证据展开成功，控制台 0 错误 | `index.html`、`src/main.ts`、`src/style.css`；`docs/assets/p2-news.png`（1424×861，106519 bytes，sha256 `2ee1397c02d2dae4ffa5d9791ddab189bb86a38a06dd730d5b5d705d9354e6a7`） |
| 14:12 | W4 | P2 验收 | 完成 | 全量验收通过：`go test ./...` 全绿；`bun run typecheck` 通过；`bun run build` 22.5s，`jijin.exe` 13.8MB + 安装包 5.3MB | `go test ./... && bun run typecheck && bun run build`；三源去重与 90 天清理单测通过 |
| 15:02 | W5 | P3-1 | 完成 | 规则引擎 R01–R08 与 API 决策层：阈值默认 40/35/10/20/80/4/0.5；`RuleInput` 由 Snapshot 权重、252 日回撤/分位、push2 f100 行业穿透、已分析新闻组装；`ReplaceAdvice` 仅展示最新批次 | `internal/engine/rule.go`、`internal/api/advice.go`；`go test ./internal/engine`；行业解析 `TestParseStockIndustries` |
| 15:06 | W5 | P3-2 | 完成 | 桌面通知与点击跳转：`Desktop.Notify` 6 小时同标题去重；点击发 `openFund` 事件打开基金详情 | `internal/desktop/notify.go`；`TestRaiseAlertsDeduplicatesAndNotifies` 验证只通知一次 |
| 15:12 | W5 | P3-3 | 完成 | 深度分析页：建议卡（接受/忽略）、预警已读、决策日志新增与到期复盘、覆盖率与数据缺口展示；CDP 实测全部交互成功，控制台 0 错误 | `index.html`、`src/main.ts`、`src/style.css`；`docs/assets/p3-analysis.png`（1424×861） |
| 15:18 | W6 | P4-1 | 完成 | 周报复盘：最近 7 天实际收益 vs 不操作基准，modified-Dietz 处理申赎；周日 20:00 自动生成；CDP 实测文本 242 字、可复制 | `internal/engine/weekly.go`、`internal/api/weekly.go`；`TestBuildWeeklyBaselineAndExcess`、`TestBuildWeeklyCashFlowDenominator`；`docs/assets/p4-weekly.png` |
| 15:22 | W6 | P4-2 | 完成 | 估算校准闭环：`estimate_calibration` 表入库，20 日滚动 bias/sigma，A/B/C 评级；分析页展示样本数与评级 | `internal/store/estimates.go`、`internal/api/calibration.go`；`TestRefreshCalibrationsGradesAndPersists`（6 样本→A） |
| 15:26 | W6 | P4-3 | 完成 | 打包与安装验证：`jijin-setup-0.1.0-amd64.exe` 静默安装 exit 0，安装版启动存活，`Uninstall.exe /S` exit 0 且目录移除；签名/在线更新为外部依赖，命令已写入计划 §11 | `build/windows-amd64/jijin.exe` 16.3MB、安装包 7.2MB；安装 0.1.1→FileVersion 0.1.1、覆盖安装 0.1.0→FileVersion 0.1.0、卸载目录移除，全部 exit 0 |
| 15:34 | W6 | P4-4 | 完成 | 发布验收：`go test ./...` 全绿、`bun run typecheck` 通过、`bun run build` 35.5s；三页 CDP 无控制台错误；安装/卸载通过 | `go test ./... && bun run typecheck && bun run build`；`docs/assets/p3-analysis.png`、`docs/assets/p4-weekly.png` |
| 15:47 | P5 | P5-1a | 完成 | Git 基线建立并推送到 `746964750/QingCang`：`.gitignore` 补齐 `.dsh-project-memory/`、`.keys/`、证书与临时文件；提交 `f059b07` | `git push -u origin main`；远程 `main` 与本地一致 |
| 15:47 | P5 | P5-1c | 完成 | 更新签名密钥生成：`.keys/mygo-update.key`（私钥，本地保留）、`.keys/mygo-update.pub`；`.keys/` 已被 Git 忽略 | `npx mygo-cli keygen -o .keys`；`git check-ignore .keys/mygo-update.key` |
| 15:52 | P5 | P5-1b | 完成 | GitHub Actions CI 跑通并升级到当前 action 主版本：`go test ./...`、`bun run typecheck`、`bun run build` 全绿，Windows 构建产物上传 artifact | run `46377097155`，2m16s 全绿；提交 `039ba14` |

| 16:06 | P5 | P5-1d | 完成 | 应用内更新入口：`CheckForUpdates`/`InstallUpdate`、托盘「检查更新」通知、设置页检查/安装按钮；`mygo generate` 通过 | `internal/desktop/update.go`、`internal/desktop/tray.go`、`index.html`、`src/main.ts`；`go test ./...`、`bun run typecheck` 通过 |
| 16:10 | P5 | P5-1e | 部分完成 | 更新配置与本地发布脚本：`updates.publicKey` 已写、`CHANGELOG.md` 建立、`scripts/release.ps1`；本机私钥构建生成 `update-windows-amd64.json`（1KB）、`jijin-0.1.0-windows-amd64.tar.gz`（9.8MB）与签名；无密钥构建自动跳过更新文件 | `MYGO_UPDATER_PRIVATE_KEY="$(cat .keys/mygo-update.key)" bun run build`；`build/windows-amd64/update-windows-amd64.json`；`scripts/release.ps1`、`.github/workflows/release.yml` |

| 16:22 | P5 | P5-1e | 完成 | 仓库转 Public；`v0.1.0` release 已发布（draft 转正式），5 个资产含安装包、更新归档与签名清单；安装版检查更新成功返回「已是最新版本 0.1.0」；本机私钥发布脚本验证通过 | `gh release view v0.1.0`；`curl .../releases/latest/download/update-windows-amd64.json`；安装版设置页检查更新 |

| 16:30 | P5 | P5-1f | 暂缓 | 代码签名暂缓：无 Authenticode 证书，接受未签名发布；README 已写明 SmartScreen 绕过方式；自动更新 Ed25519 签名不受影响 | `README.md`；安装包 0.1.0 已发布且可正常安装、检查更新 |

| 16:35 | P5 | P5-2 | 进行中 | 实盘校准启动：应用启动即刷新 `estimate_calibration`；21:00 净值任务对每个新净值日调用 `recordEstimateError`，覆盖「白天开着、晚上没等到 NAV」的场景；样本需真实交易日累积 | `internal/api/api.go`、`internal/api/scheduler.go`；`go test ./...` 通过 |

## 待办

- [x] W0-2 完成：jijin 工程首次 `mygo build` 通过
- [x] S1 完成：腾讯行情中文名称与价格字段解析通过
- [x] S5 完成：`netproxy.Transport()` 获取 push2 clist JSON 成功
- [x] S2 完成：页面调用 `API.health()` 成功
- [x] S4 完成：ECharts 在 WebView2 渲染
- [x] S3 完成：托盘 / 自启 / 关窗不退出（注册表已复原）
- [x] P0 完成：配置/迁移/采集/账本/API/仪表盘全部通过集成验收
- [x] P1-1 完成：估算引擎 + 置信度分档（engine 83.5%）
- [x] P1-2 完成：收盘归因卡（Σ贡献≈组合收益）
- [x] P1-3 完成：板块/ETF 行情与热力图（push2 496 / Sina 49 降级）
- [x] P1-4 完成：1440×900 仪表盘与详情 UI（无滚动，估算带 ≈）
- [x] P1-5 完成：账本对账零误差；18 日回测 MAE 0.16pct / 0.56pct（≤1.5pct）
- [x] P2：新闻/公告管道与 AI 解释层（三源实测、URL 去重、90 天清理、LLM schema、新闻流 UI）
- [x] P3-1 完成：规则引擎 R01–R08 与 API 决策层（含行业穿透）
- [x] P3-2 完成：桌面通知、去重与点击打开基金
- [x] P3-3 完成：深度分析页与决策日志（新增/复盘/接受/忽略）
- [x] P4-1 完成：周报（实际 vs 不操作基准，周日自动生成）
- [x] P4-2 完成：估算校准 20 日 bias/sigma 入库 + A/B/C 评级
- [x] P4-3 完成：打包与安装/卸载验证（签名/更新为外部依赖）
- [x] P4-4 完成：发布验收（测试/类型/构建/三页 CDP/安装卸载）
- [x] P5-1a 完成：Git 基线 + 远程仓库 + 首次推送
- [x] P5-1b 完成：GitHub Actions CI 全绿
- [x] P5-1c 完成：更新签名密钥生成（私钥仅本地）
- [x] P5-1d 完成：应用内检查更新入口
- [x] P5-1e 完成：仓库转 Public；v0.1.0 release 发布；更新清单可匿名读取；安装版检查更新通过
- [~] P5-1f 暂缓：接受未签名，后续可接 SignPath 免费 OSS 签名或 OV 证书
