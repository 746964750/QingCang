# 01 · 数据源侦察与接口清单

> 项目：个人基金助手 ｜ 实测：2026-11-30（数据日 2026-11-27 收盘）｜ 环境：Windows curl(schannel) + web_fetch 双通道对比
> 标注：✅已实测（附真实返回）｜⚠️文档推断/未验证｜❌不可用

## 0. 结论速览

| # | 数据类 | 主源 | 状态 | 降级方案 |
|---|---|---|---|---|
| 1 | 场外实时估值 | `fundcomapi.tiantianfunds.com` FundValuationLast | ✅（主动基金返 null） | 自建估算引擎 |
| 2 | 历史净值 | `api.fund.eastmoney.com/f10/lsjz` | ✅（需 Referer） | 蛋卷 `djapi/fund/nav/history` |
| 3 | 基础信息 | `FundMApi/FundBaseTypeInformation.ashx` | ✅（62 字段） | 蛋卷详情 + `pingzhongdata` |
| 4 | 持仓明细 | `fundf10.eastmoney.com/FundArchivesDatas.aspx` | ✅（HTML 表格） | `pingzhongdata.stockCodesNew` |
| 5 | 板块/指数 | `push2.eastmoney.com/api/qt/clist/get` | ✅（本机直连不稳） | 腾讯 `qt.gtimg.cn` |
| 6 | ETF 场内价 | 腾讯 `qt.gtimg.cn` | ✅（GBK） | 新浪 `hq.sinajs.cn` / push2 |

**一句话**：旧估值接口 `fundgz` 已死，新接口 `FundValuationLast` 可替代但**只覆盖指数/ETF/部分债基**——主动权益基金估值必须自建。这是核心工程量，也是最大风险。

**网络前提**：本机直连 `push2.eastmoney.com` 的 API 路径全部 `Empty reply from server`（TLS 层中断），但 `web_fetch` 通道 200 正常 → 部署机需实测，代码必须重试 + 备用源。编码：天天基金 UTF-8，腾讯/新浪为 GB18030。

---

## 1. 场外基金实时估值

### 1.1 旧接口 fundgz —— ❌ 已下线

```
GET https://fundgz.1234567.com.cn/js/{code}.js
```
实测 `000001/005827/110022/161725/012414`，http/https 均：

```
HTTP 404  Content-Type: text/html  Content-Length: 3924
Last-Modified: Wed, 03 Sep 2025 05:28:26 GMT
<body>…页面未找到 - 东方财富网…</body>
```
加 UA + `Referer: https://fund.eastmoney.com/` 无效。社区确认 2026-07-21 起 301 跳 notfound（[leek-fund#677](https://github.com/LeekHub/leek-fund/issues/677)）。**凡还在用 fundgz 的教程均已过期。**

### 1.2 新接口 FundValuationLast —— ✅ 已实测（推荐主源）

```
GET https://fundcomapi.tiantianfunds.com/mm/newCore/FundValuationLast
    ?FCODES=161725,001632,510300,000001,005827
    &FIELDS=FCODE,SHORTNAME,GSZZL,GZTIME,GSZ,NAV,PDATE
备用域 https://fundcomapi.eastmoney.com/mm/newCore/FundValuationLast（同数据，jf 不同）
```

```json
{"data":[
 {"NAV":0.5707,"GZTIME":"2026-11-27 15:00","SHORTNAME":"招商中证白酒指数(LOF)A",
  "FCODE":"161725","PDATE":"2026-11-27","GSZZL":1.15,"GSZ":0.5721},
 {"NAV":4.1397,"GZTIME":"2026-11-27 15:00","FCODE":"510300","GSZZL":4.17,"GSZ":4.1398},
 {"NAV":1.015,"GZTIME":null,"SHORTNAME":"华夏成长混合","FCODE":"000001","GSZ":null}],
 "errorCode":0,"success":true,"totalCount":29889,"jf":"ali"}
```

| 字段 | 含义 |
|---|---|
| `GSZ` / `GSZZL` | 盘中估算净值 / 估算涨跌幅 %（**null = 该基金不提供估值**） |
| `GZTIME` | 估值时间戳（收盘后定格 `15:00`） |
| `NAV` / `PDATE` | 最新官方单位净值 / 净值日期 |
| `totalCount` | 29889 = 全市场基金数 |

- **鉴权**：无需 Referer/Token，空 UA 也 200，只需 `FCODES`+`FIELDS`。
- **批量**：一次多只，建议 ≤50 只/次；`jf` 暴露边缘节点（ali/huawei/prod），可作多线路重试依据。
- **关键限制**：主动权益基金（000001/005827/110022）`GSZ/GSZZL/GZTIME` 恒为 null —— 天天基金已停止对非指数类提供估值。
- **封禁风险**：中。60s/次 + 指数退避即可。

### 1.3 其他估值替代 —— 全部不可用

| 源 | 端点 | 结论 |
|---|---|---|
| 蛋卷估值 | `danjuanfunds.com/djapi/fund/estimate/{code}` | ❌ `{"result_code":300001,"message":"请重新登录"}` |
| 韭圈儿 | `api.jiucaishuo.com/v2/fund/*` | ❌ HTTP 405（GET/POST 均拒），需 App 签名 |
| 天天移动端 | `fundmobapi.eastmoney.com/FundMNewApi/*` | ❌ 全系 `ErrCode 61136403 "网络繁忙"` |
| 雪球 | `stock.xueqiu.com/v5/stock/quote.json` | ❌ `{"error_code":"400016"}` 需 Cookie |
| 天天旧 F10 | `fund.eastmoney.com/f10/F10DataApi.aspx?type=lsjz` | ❌ 302 空体（已废） |

### 1.4 主动基金：自建估算引擎（必做）

```
估算净值 = 上期净值 × (1 + Σ(持仓权重ᵢ × 个股涨跌幅ᵢ) + 残差仓位 × 基准指数涨跌幅 - 费用项)
```
持仓权重取季报「占净值比例」（前十大覆盖 30%~70%）；残差仓位按类型映射基准（沪深300/中证500/创业板指/中债总财富）；每交易日 21:00 用官方净值反推残差并滚动修正。


## 2. 历史净值（收益曲线 / 回测）

### 2.1 天天基金 lsjz —— ✅ 已实测（主源）

```
GET https://api.fund.eastmoney.com/f10/lsjz?fundCode={code}&pageIndex=1&pageSize=20
Header: Referer: https://fundf10.eastmoney.com/      # 缺则 Data 为空
```

```json
{"Data":{"LSJZList":[
 {"FSRQ":"2026-11-27","DWJZ":"1.0150","LJJZ":"3.5880","JZZZL":"12.78",
  "SGZT":"开放申购","SHZT":"开放赎回","NAVTYPE":"1"}],
 "FundType":"002","Feature":"215"},
 "ErrCode":0,"TotalCount":6054,"PageSize":3,"PageIndex":1}
```

| 字段 | 含义 | 字段 | 含义 |
|---|---|---|---|
| `FSRQ` | 净值日期 | `DWJZ` | 单位净值 |
| `LJJZ` | 累计净值 | `JZZZL` | 日涨跌幅 % |
| `SGZT`/`SHZT` | 申购/赎回状态 | `TotalCount` | 全量净值点数（000001 = 6054） |

全量回填 ≈ 31 请求/基金（pageSize=200）；增量每日 `pageSize=10` 一次即可。

### 2.2 蛋卷净值历史 —— ✅ 已实测（降级源）

```
GET https://danjuanfunds.com/djapi/fund/nav/history/{code}?page=1&size=3
Header: Referer: https://danjuanfunds.com/
```
```json
{"data":{"items":[{"date":"2026-11-27","nav":"1.3711","percentage":"2.62"}],
 "current_page":1,"size":3,"total_items":1974,"total_pages":658},"result_code":0}
```

### 2.3 pingzhongdata —— ✅ 已实测（全量曲线金矿，768 KB JS）

```
GET https://fund.eastmoney.com/pingzhongdata/{code}.js      # 正则 var (\w+)\s*= 提取
```
| 变量 | 内容 |
|---|---|
| `Data_netWorthTrend` | 单位净值 `[{x:ts,y:净值,equityReturn:日涨幅}]` |
| `Data_ACWorthTrend` | 累计净值 `[[ts,val]]` |
| `Data_grandTotal` | 本基金 vs 同类 vs 沪深300 累计收益 |
| `Data_currentFundManager` | 经理姓名/星级/年限/管理规模/能力评分 |
| `Data_assetAllocation` | 股票/债券/现金仓位（近 4 期） |
| `Data_buySedemption` | 期间申购/赎回/总份额（近 4 期） |
| `fS_name`/`fund_Rate`/`fund_sourceRate` | 名称 / 现费率 / 原费率 |
| `stockCodesNew` | 持仓 secid 列表（`0.300308` 格式，可直接喂行情） |

一次请求拿净值曲线+经理+仓位+费率，但体积大 → **只走盘后，不进盘中链路**。


## 3. 基金基础信息

### 3.1 FundBaseTypeInformation.ashx —— ✅ 已实测（62 字段，主源）

```
GET https://fundmobapi.eastmoney.com/FundMApi/FundBaseTypeInformation.ashx
    ?FCODE=000001&deviceid=1&plat=Android&product=EFund&version=6.2.8
Header: Referer: https://fund.eastmoney.com/
```

| 字段 | 含义 | 样例 |
|---|---|---|
| `SHORTNAME`/`FTYPE` | 名称 / 类型 | 华夏成长混合 / 混合型-灵活 |
| `DWJZ`/`FSRQ`/`RZDF` | 最新净值/日期/日涨幅 | 1.015 / 2026-11-27 / 12.78 |
| `ENDNAV` / `FEGM` | **净资产(元)** / 份额 | 2918669087.76（29.19亿）/ 2389046217.84 |
| `JJGS` / `JJJL` | 基金公司 / 经理 | 华夏基金 / 郑晓辉,刘睿聪 |
| `SGZT`/`SHZT` | 申购 / 赎回状态 | 开放申购 / 开放赎回 |
| `SOURCERATE`/`RATE` | 原费率 / 现费率 | 1.50% / 0.15% |
| `MINSG`/`MINRG` | 首次/追加申购下限 | 10 / 5000 |
| `RISKLEVEL` | 风险等级 1-5 | 4 |
| `SYL_1N/6Y/3Y`+`RANK*` | 各期收益 + 同类排名 | -0.68 / 812 / 2281 |

> ⚠️ 路径是 `FundMApi/*.ashx`（可用）；`FundMNewApi/*`（全封）。同域两套路由，别用错。

### 3.2 蛋卷详情 —— ✅ 已实测（降级/交叉校验）

```
GET https://danjuanfunds.com/djapi/fund/{code}      Header: Referer: https://danjuanfunds.com/
```
返 `fd_name/fd_type/found_date/totshare(29.19亿)/keeper_name/manager_name(刘睿聪 郑晓辉)/risk_level(4)/subscribe_status` + `fund_derived{end_date,unit_nav,nav_grtd,nav_grl1m/3m/6m/1y/3y/5y}`。优点：含区间收益，免二次计算。

### 3.3 基金搜索 —— ✅ 已实测

```
GET https://fundsuggest.eastmoney.com/FundSearch/api/FundSearchAPI.ashx?m=1&key={关键词}
```
返 `Datas[].{CODE,NAME,JP,FundBaseInfo{FTYPE,JJGS,JJJL,SHORTNAME}}`，用于代码/名称自动补全（前端防抖 300ms）。


## 4. 持仓明细（季报前十大）

### 4.1 FundArchivesDatas jjcc —— ✅ 已实测（主源）

```
GET https://fundf10.eastmoney.com/FundArchivesDatas.aspx?type=jjcc&code=000001&topline=10&year=&month=&rt=0.1
Header: Referer: https://fundf10.eastmoney.com/ccmx_000001.html
```

返回 **JS + HTML 表格**（非 JSON）：`var apidata={ content:"<div class='box'>…2026年3季度股票投资明细…截止至：2026-09-30…<table class='w782 comm tzxq'>…" }`，正则剥标签后：

| 序 | 代码 | 名称 | 占净值比 | 持股(万股) | 市值(万元) |
|---|---|---|---|---|---|
| 1 | 300308 | 中际旭创 | 5.26% | 19.00 | 15,360.36 |
| 2 | 688361 | 中科飞测 | 5.10% | 42.64 | 14,885.06 |
| 3 | 688347 | 华虹公司 | 4.18% | 58.73 | 12,211.18 |

- 表尾 `<div id='gpdmList'>0.300308,1.688012,…</div>` → **直接是 secid 列表，可批量喂 push2 行情**（估算引擎黄金字段）。
- `arryear:[2026,2025,…]` 可回溯历年季报。

### 4.2 更新频率与滞后性（估值误差第一大来源）

| 报告期 | 披露截止 | 实际可抓 | 滞后 |
|---|---|---|---|
| Q1(3/31) | 4/22 前 | 4 月下旬 | ~3 周 |
| Q2(6/30) | 7/22 前 | 7 月下旬 | ~3 周 |
| Q3(9/30) | 10/22 前 | 10 月下旬 | ~3 周 |
| Q4/年报(12/31) | 次年 3/31 前 | 次年 3 月底 | ~3 个月 |

**实测佐证**：2026-11-30 抓到的最新持仓截止日仍是 **2026-09-30** → 已滞后 2 个月，且到 12/31 前不再更新，**估算引擎最多用到 4.5 个月前的仓位**。

### 4.3 备选 stockCodesNew

`pingzhongdata.stockCodesNew` 只有代码无权重，**只能确认"买了什么"，不能算权重**；权重必须走 4.1。


## 5. A 股板块 / 概念 / 指数行情

### 5.1 push2 clist —— ✅ 已实测（行业 496 / 概念 562 / ETF 1400 / 成分 25）

```
GET https://push2.eastmoney.com/api/qt/clist/get
    ?pn=1&pz=100&po=1&np=1&fltt=2&invt=2&fid=f3&fs={FS}&fields={FIELDS}
```

| `fs` | 含义 | 实测 total | | `fs` | 含义 | 实测 |
|---|---|---|---|---|---|---|
| `m:90+t:2` | **行业板块** | ✅ 496 | | `b:MK0021` | **ETF 列表** | ✅ 1400 |
| `m:90+t:3` | **概念板块** | ✅ 562 | | `b:MK0022` | LOF 列表 | ⚠️未验证 |
| `m:90+t:1` | 地域板块 | ⚠️未验证 | | `b:BK1326` | **板块成分** | ✅ 25 |
| `m:1+t:2` | 沪A | ⚠️未验证 | | `m:0+t:6` | 深A | ⚠️未验证 |

```json
// 行业板块 fs=m:90+t:2
{"rc":0,"data":{"total":496,"diff":[
 {"f2":36281.19,"f3":17.6,"f12":"BK1326","f14":"半导体设备",
  "f104":25,"f105":0,"f128":"三佳科技","f136":10.02,"f140":"600520","f141":1}]}}
// 概念板块 fs=m:90+t:3  total:562  [{"f2":1820.17,"f3":15.44,"f12":"BK1152","f14":"高带宽内存",…}]
// 板块成分 fs=b:BK1326  total:25   [{"f2":114.4,"f3":20.0,"f5":103769,"f8":3.39,"f9":112.67,"f12":"688409","f14":"富创精密","f23":7.51}]
// ETF 列表 fs=b:MK0021  total:1400  [{"f2":0.508,"f3":20.09,"f12":"589190","f14":"科创芯片ETF华宝",…}]
```

**字段字典（clist 通用）**

| 字段 | 含义 | 字段 | 含义 |
|---|---|---|---|
| `f2` | 最新价/点位 | `f3` | 涨跌幅 % |
| `f4` | 涨跌额 | `f5`/`f6` | 成交量(手) / 成交额(元) |
| `f8` | 换手率 % | `f9` | 市盈率(动) |
| `f12`/`f13` | 代码 / 市场(0深 1沪) | `f14` | 名称 |
| `f15/16/17/18` | 高/低/开/昨收 | `f23` | 市净率 |
| `f104`/`f105` | 上涨/下跌家数 | `f128` | 领涨股名称 |
| `f136` | 领涨股涨跌幅 % | `f140`/`f141` | 领涨股代码 / 市场 |

`fltt=2` 使数值人类可读（已除权），`invt=2` 必带。全量 496 板块按 `pz=100` 需 5 页。

### 5.2 指数行情：⚠️ stock/get 与 ulist 不稳定

`/api/qt/stock/get?secid=1.000001` 与 `/api/qt/ulist.np/get` 在本机**与 web_fetch 通道均多次 `socket hang up`**，而同域 `clist` 稳定 200 → **路径级限流**。**结论：指数行情改用腾讯**（§6.1）。

### 5.3 push2his K 线 —— ✅ 部分可用

```
GET http://push2his.eastmoney.com/api/qt/stock/kline/get
    ?secid=1.000001&klt=101&fqt=1&lmt=2&end=20500101&fields1=f1,f2,f3&fields2=f51,f52,f53,f54,f55,f56,f57
```
```json
{"data":{"klines":["2026-11-27,3482.38,3606.49,3610.72,3467.41,634626966,929777242144.20"]}}
```
字段序 `日期,开,收,高,低,量,额`（**收在第二位**，非标准 OHLC，易踩坑）。`klt`：101 日 / 102 周 / 103 月 / 1,5,15,30,60 分钟。同域 `clist`/`stock/get` 空回 → **只走 kline 路径**。


## 6. ETF / LOF 场内实时价格

### 6.1 腾讯 qt.gtimg.cn —— ✅ 已实测（推荐，最稳）

```
GET https://qt.gtimg.cn/q=sh510300,sz159915,sh588000
GET https://qt.gtimg.cn/q=sh000001,sz399001,sz399006,sh000300     # 指数同接口
```
```
v_sh510300="1~沪深300ETF华泰柏瑞~510300~4.162~3.959~3.973~30280345~…~
20261127161500~0.203~5.13~4.162~3.958~…~4.355~3.563~…"
```
按 `~` 切：`1`名称 `2`代码 `3`现价 `4`昨收 `5`今开 `6`成交量(手) `30`时间 `31`涨跌额 `32`涨跌幅% `33`最高 `34`最低 `37`成交额(万) `38`换手率 `39`PE `44`总市值(亿) `45`流通市值(亿)。

- **GB18030**，需 `iconv` / `TextDecoder('gbk')`。
- 指数同接口：`v_sh000001="1~上证指数~000001~3606.49~3476.88~…"`（+129.61）。
- 无 Referer 要求，延迟约 3s，**比 push2 稳定一个数量级**。

### 6.2 新浪 hq.sinajs.cn —— ✅ 已实测（降级源）

```
GET https://hq.sinajs.cn/list=sh510300,sz159915
Header: Referer: https://finance.sina.com.cn/        # 必需，缺则空
```
`var hq_str_sh510300="沪深300ETF华泰柏瑞,3.973,3.959,4.162,4.162,3.958,…,2026-11-27,15:34:59,…"`；字段序 `名称,今开,昨收,现价,最高,最低,买一,卖一,成交量,成交额,…,日期,时间`。**GB18030**。

### 6.3 push2 ETF 快照（批量场景）

`fs=b:MK0021&fields=f2,f3,f5,f6,f12,f14,f15,f16,f17,f18` → 一次拿全 1400 只 ETF 现价/涨跌幅/量额（✅ 实测）。适合列表页，不适合单只高频轮询。


## 7. 净值时间线与估值误差

### 7.1 一个交易日的真实时间线

| 时间 | 事件 | 数据表现 |
|---|---|---|
| 09:30–11:30 / 13:00–15:00 | 连续竞价 | 估值 `GZTIME` 随分钟推进；ETF 实时 |
| **15:00** | 收盘 | 估值定格 `GZTIME=15:00`（实测即如此） |
| 15:00–20:00 | 基金公司清算、托管行复核、费用计提 | 无公开数据，估值仍是最后值 |
| **20:00–23:00** | **官方净值陆续披露** | `PDATE` 更新为当日，`lsjz` 出现当日行 |
| 21:00 前后 | 货基万份收益 / 7 日年化 | 货基专表 |
| 次日 09:00 前 | 全部披露完毕（QDII 延 T+1/T+2） | — |

### 7.2 盘中估值误差来源（按影响排序）

| # | 来源 | 量级 | 缓解 |
|---|---|---|---|
| 1 | **持仓滞后**（季报截止至下一季报，最长 4.5 个月） | 大（主动 0.5~2 pct） | 净值反推残差、监控换手异常 |
| 2 | **仅披露前十大**（覆盖 30%~70%） | 大 | 残差按基准指数拟合 + 行业暴露修正 |
| 3 | 经理季报间调仓 | 中~大 | 21:00 校准，误差突变告警 |
| 4 | 停牌/涨跌停/新股未上市 | 中 | 停牌股按停牌前价或指数替代 |
| 5 | 债券/现金/衍生品估值 | 小~中 | 按仓位比例乘债券指数 |
| 6 | 管理费/托管费按日计提 | 小（年化 1.5% → 日 0.004%） | 固定扣减 |
| 7 | 大额申赎摊薄 | 小 | 忽略 |
| 8 | 指数基金 vs 跟踪指数偏离 | 小 | 优先用跟踪指数 |

**结论**：指数/ETF 联接直接用 `GSZ` 即可（实测 161725 估 0.5721 vs 净值 0.5707，误差 +0.25%）；**主动基金必须自建估算 + 每日校准**，并把误差做成一等公民（UI 标注"估算 ±0.8%"）。


## 8. 缓存与调度建议

| 数据 | 频率 | 时点 | 存储 |
|---|---|---|---|
| 场外估值 FundValuationLast | **60s** | 交易日 09:30–15:05 | 内存 + `estimate_today` |
| 板块/概念 clist | **60s** | 09:30–15:05 | 内存（5~6 页） |
| ETF/指数（腾讯） | **30s** | 09:30–15:05 | 内存 |
| 官方净值 lsjz | **1 次/日**，失败重试至 23:30（每 30 min） | 20:00 起 | `nav`(code+date 唯一) |
| 持仓 jjcc | **季报后 1 次**（1/4/7/10 月 20 日后每日探测） | 盘后 | `holdings`(code+report_date) |
| 基础信息 | **1 次/周** | 周末 | `fund` |
| 全量曲线 pingzhongdata | **1 次/日** | 21:30 后 | 文件缓存 `cache/{code}.js` |
| 基金搜索 | 实时（防抖 300ms） | — | 不落库 |
| push2his K 线 | 1 次/日 | 盘后 | `kline` |

**实现**：APScheduler `CronTrigger(day_of_week='mon-fri')` + 节假日日历跳过。
**限流纪律**：单域名并发 ≤2，间隔 ≥300ms，失败指数退避（1s→2s→4s，max 3 次），带 UA，东财系带对应 Referer。


## 9. 稳定性与封禁风险

| 源 | 稳定性 | 封禁风险 | 观察 |
|---|---|---|---|
| `fundcomapi.tiantianfunds.com` | 高 | 中 | 无鉴权、批量友好；保留 eastmoney 备用域 |
| `api.fund.eastmoney.com/f10/lsjz` | 高 | 中 | 缺 Referer 直接空数据，软校验 |
| `fundf10.eastmoney.com` | 高 | 中 | JS+HTML，需正则，改版风险 |
| `push2.eastmoney.com` | **中** | **中高** | 本机 TLS 被断、stock/get/ulist 限流；必须重试+降级 |
| `push2his.eastmoney.com` | 中 | 中 | 仅 kline 路径可用 |
| `qt.gtimg.cn` | **高** | 低 | 十年未变，GBK，指数/ETF/个股通吃 |
| `hq.sinajs.cn` | 高 | 低 | 需 Referer |
| `danjuanfunds.com` | 中高 | 中 | 详情/净值免登录，估值需登录 |
| `fundmobapi FundMNewApi/*` | ❌ | — | 全系 61136403，别碰 |

**降级链**：估值 `FundValuationLast` → 自建估算；净值 `lsjz` → 蛋卷；板块 `push2` → 腾讯指数 + 本地板块映射；ETF `push2` → 腾讯 → 新浪。


## 10. 待拍板决策

| # | 决策 | 选项 | 建议 |
|---|---|---|---|
| 1 | 主动基金估值 | A. 只显示"暂无估值" B. 自建估算引擎 | **B**，先 A 上线，B 作 v1.1 |
| 2 | 板块行情主源 | A. push2（字段全） B. 腾讯（稳但无板块） | **A 主 + 腾讯兜底** |
| 3 | 是否用 akshare | A. 裸写 requests B. akshare 封装 | **A**（akshare 版本漂移重，可留作备用适配器） |
| 4 | 历史净值存储 | A. 全量落库（6054 点/基金） B. 按需拉取 | **A**（SQLite 存 10 只基金 6 万行无压力，回测必需） |


## 附：最小可用请求集合（复制即用）

```bash
# 1) 估值（批量，无需 header）
curl "https://fundcomapi.tiantianfunds.com/mm/newCore/FundValuationLast?FCODES=161725,510300&FIELDS=FCODE,SHORTNAME,GSZ,GSZZL,GZTIME,NAV,PDATE"
# 2) 历史净值（必须 Referer）
curl -H "Referer: https://fundf10.eastmoney.com/" \
  "https://api.fund.eastmoney.com/f10/lsjz?fundCode=000001&pageIndex=1&pageSize=20"
# 3) 基础信息（必须 Referer）
curl -H "Referer: https://fund.eastmoney.com/" \
  "https://fundmobapi.eastmoney.com/FundMApi/FundBaseTypeInformation.ashx?FCODE=000001&deviceid=1&plat=Android&product=EFund&version=6.2.8"
# 4) 持仓（必须 Referer）
curl -H "Referer: https://fundf10.eastmoney.com/ccmx_000001.html" \
  "https://fundf10.eastmoney.com/FundArchivesDatas.aspx?type=jjcc&code=000001&topline=10&year=&month=&rt=0.1"
# 5) 行业板块
curl "https://push2.eastmoney.com/api/qt/clist/get?pn=1&pz=100&po=1&np=1&fltt=2&invt=2&fid=f3&fs=m:90+t:2&fields=f2,f3,f12,f14,f104,f105,f128"
# 6) ETF 实时（GBK）
curl "https://qt.gtimg.cn/q=sh510300,sz159915" | iconv -f gb18030 -t utf-8
```
