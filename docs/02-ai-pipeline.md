# 02 · 新闻 → 利好利空判定 → 结构化影响分析 → 投资建议

> 个人基金助手 ｜ v1.0 ｜ 2026-11-30 ｜ 负责人：AI 算法（P7）｜ 前置：`docs/01` 基金数据模型

## 0. 链路总览

```text
[采集] 东财RSS/财联社/新浪7x24/同花顺/巨潮/东财API ──15min轮询──▶ raw_news
[清洗] 正文抽取→时间归一→垃圾过滤→去重(SimHash+向量聚类) ──▶ clean_news(cluster_id)
[对齐] 新闻→个股/行业/主题(L1)→持仓基金(L2)【关键词表+向量召回+LLM抽取】──▶ news_fund_link
[判定] LLM 结构化 [Schema 强约束 + 引用校验]  ▶  [决策] 规则引擎出候选动作 → LLM 只做解释与排序
[回看] T+1/T+5 超额收益回看 → 命中率/校准曲线 → 周报复盘 → 阈值调参
```

**铁律**：LLM 只做「理解 + 归因 + 解释」，**不直接决定买卖**。动作由规则引擎产出，LLM 负责翻译成人话并排序。

## 1. 新闻源清单（2026-11-30 实测）

| # | 源 | 入口 | 方式 | 频率 | 反爬 | 实测 |
|---|---|---|---|---|---|---|
| 1 | 东方财富 RSS | `https://rss.eastmoney.com/rss_partener.xml` | RSS/XML | 10–15min | 低（无鉴权） | ✅ **200 / 821KB / 93 条**，`pubDate` 为 RFC822(+0800) |
| 2 | 东财 NewsAPI | `https://np-listapi.eastmoney.com/comm/web/getNewsByColumns` | JSON GET（`column=345` 要闻） | 5–10min | 中（需 UA/Referer，参数易变） | ✅ **200**，`code=1`，字段 `showTime/title/summary` |
| 3 | 财联社电报 | `https://www.cls.cn/v1/roll/get_roll_list` | JSON（**需 sign**） | 1–3min | 中高（签名+频控） | ✅ **errno=0 / 20 条** |
| 4 | 新浪 7×24 | `https://zhibo.sina.com.cn/api/zhibo/feed?zhibo_id=152` | JSON GET | 1–3min | 中（需 Referer） | ✅ **200 / 28KB / 10 条**，秒级 `create_time` |
| 5 | 同花顺快讯 | `https://news.10jqka.com.cn/tapp/news/push/stock/` | JSON GET | 5–10min | 中（cookie，偶发 403） | ✅ **200**，`code=200` |
| 6 | 巨潮公告 | `https://www.cninfo.com.cn/new/hisAnnouncement/query` | JSON **POST form** | 30–60min | 中（`column/tabName` 必填） | ✅ **200**，`totalAnnouncement=10487` |
| 7 | 证券时报 | `https://www.stcn.com/article/list/kx.html` | 页面解析 | 10min | 高（**JS 渲染**，HTML 无详情链接） | ⚠️ 200 但列表空，需 headless，B 级备用 |
| 8 | 新浪 RSS 滚动 | `https://rss.sina.com.cn/roll/finance/hot_roll.xml` | RSS | — | — | ❌ 200 但 **0 条**，`pubDate` 停在 2018-09-23，**弃用** |

**结论**：以 **1/3/4** 为主干，**2/5/6** 补充，7 二期，8 删除。

```python
# 财联社签名（实测可用）
def cls_sign(p: dict) -> str:
    q = "&".join(f"{k}={p[k]}" for k in sorted(p))
    return hashlib.md5(hashlib.sha1(q.encode()).hexdigest().encode()).hexdigest()

HEADERS = {"User-Agent": "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/124.0 Safari/537.36",
           "Referer": "https://www.cls.cn/", "Accept-Language": "zh-CN,zh;q=0.9"}
```

**工程约束**：① `source + source_id` 唯一索引前置去重，重复不调 LLM；② 单源 ≤1 req/2s、全局并发 ≤4；③ 单源连败 3 次退避 10min 并告警，**任一源挂掉不阻塞管道**；④ 仅存标题+摘要+原文链接，不绕付费墙、不存图片。

## 2. 实体对齐：新闻 → 我的持仓基金

**三级映射**：`新闻 → L1 个股(600519)/行业(申万二级:白酒)/主题(算力租赁)` → `L2 我的基金(161725 招商中证白酒)`

| L1→L2 边 | 来源 | 权重 | 说明 |
|---|---|---|---|
| 重仓股边 | 季报前十大重仓股 + 占比 | 0.5 | 占比 <1% 不建边 |
| 行业边 | 基金合同/名称行业标签 + 重仓股行业分布 | 0.3 | 指数基金按跟踪指数成分建边 |
| 主题边 | 名称关键词（算力/新能源/医药）+ 经理风格 | 0.2 | 未命中靠 LLM 抽取 + 人工确认 |

| 通路 | 实现 | 召回 | 精度 | 延迟 |
|---|---|---|---|---|
| A 关键词表 | `security_alias`（简称/曾用名/代码/别名）+ Aho-Corasick | 高 | 中（「中国平安」vs「平安银行」歧义） | <10ms |
| B 向量召回 | 标题+摘要→bge-m3→与行业/主题描述库余弦 top-k=10 | 中 | 中高 | ~50ms |
| C LLM 抽取 | 仅对 A/B 未命中的「重要新闻」抽 `entities[]` | 低 | 高 | 1–3s |

**融合打分**：`score = 0.45*A_norm + 0.35*B_cos + 0.20*C_conf`
- `A_norm` 按别名类型加权：全称 1.0 / 简称 0.9 / 代码 0.95；`B_cos < 0.72` 直接置 0（中文财经语料经验阈值）；未调用 C 则为 0。
- **门控**：`≥0.55` 落库进判定；`0.35–0.55` 进人工复核（日 ≤20 条）；`<0.35` 丢弃。

```sql
CREATE TABLE security_alias (      -- 解决简称歧义的唯一事实来源
  alias TEXT NOT NULL,             -- 贵州茅台 / 茅台 / 600519
  sec_code TEXT NOT NULL, sec_name TEXT NOT NULL,
  sec_type TEXT NOT NULL,          -- stock | index | theme
  weight REAL NOT NULL DEFAULT 1.0, PRIMARY KEY (alias, sec_code));

CREATE TABLE fund_profile (        -- 对齐原料，按季报更新
  fund_code TEXT PRIMARY KEY, fund_name TEXT NOT NULL,
  fund_type TEXT,                  -- 指数|主动权益|债券|QDII|货币
  track_index TEXT, industry_tags TEXT, theme_tags TEXT,
  top_holdings TEXT,               -- JSON [{code,name,ratio}]
  report_date TEXT NOT NULL);      -- 缺此字段必错配
```

> `top_holdings` 按季报更新（1/4/7/10 月中下旬）。**必须带 `report_date`**，否则会用上季度重仓股解释本季度新闻。

## 3. 去重与聚合

| 层 | 方法 | 阈值 | 拦截率 | 成本 |
|---|---|---|---|---|
| L1 精确 | URL 规范化（去 utm/track）+ 标题 MD5 | 完全一致 | 35–45% | ~0 |
| L2 近似 | **SimHash** 64bit（中文先分词去停用词） | **汉明距离 ≤3** | +15–25% | ~0 |
| L3 语义 | bge-m3 余弦 | **≥0.90 判同事件** | +5–10% | 低 |
| L4 归并 | LLM 判「是否同一事件」+ 生成事件标题 | 仅对 L3 命中簇（≈5%） | — | 中 |

**阈值说明**：财经标题短（15–30 字），SimHash >3 会误并「A 中标」与「B 中标」；余弦 0.85 会把「同一政策的不同解读」并簇导致 `strength` 被稀释，0.92 以上漏并明显。**时间窗 72h** 内归并，超窗视为「事件演进」新建簇并挂 `prev_cluster_id`（利好兑现 vs 二次发酵判定不同）。

**聚合输出**：每簇保留 1 条 `representative`（发布时间最早 + 来源权威度最高）+ N 条 `duplicates`（仅存 URL/来源/时间）。LLM 只读 representative + 最多 3 条异源补充，**不做全文拼接**（省 token、避免重复放大）。权威度：巨潮公告 > 财联社/证券时报 > 东财/新浪 > 同花顺 > 自媒体。

## 4. LLM 结构化输出 Schema（重点）

JSON Schema Draft 2020-12，配合 `response_format={"type":"json_schema","json_schema":{...,"strict":true}}` 或 vLLM `guided_json`。**禁止软约束**——实测 800 token 长文本下「请输出 JSON」的解析失败率 3–8%。

```json
{
  "$schema": "https://json-schema.org/draft/2020-12/schema",
  "title": "NewsImpact", "type": "object", "additionalProperties": false,
  "required": ["news_id","sentiment","strength","horizon","affected_funds",
               "affected_sectors","reasoning","evidence_quotes","confidence","action_hint"],
  "properties": {
    "news_id": { "type": "string", "description": "输入新闻唯一 ID，原样回填" },
    "sentiment": { "type": "string", "enum": ["利好","利空","中性"],
                   "description": "对主体板块/个股的方向判断；无法判断填 中性" },
    "strength": { "type": "integer", "minimum": 1, "maximum": 5,
                  "description": "1可忽略 2轻微 3一般 4显著 5重大(政策级/业绩级)" },
    "horizon": { "type": "string", "enum": ["短期","中期","长期"],
                 "description": "短期1-5交易日；中期1-3月；长期>3月" },
    "affected_funds": {
      "type": "array", "minItems": 0, "maxItems": 10,
      "items": {
        "type": "object", "additionalProperties": false,
        "required": ["fund_code","fund_name","impact","link_path"],
        "properties": {
          "fund_code": { "type": "string", "pattern": "^[0-9]{6}$" },
          "fund_name": { "type": "string" },
          "impact": { "type": "string", "enum": ["利好","利空","中性"] },
          "link_path": { "type": "string",
            "description": "传导路径：白酒行业->重仓股贵州茅台(占比9.8%)->招商中证白酒" },
          "relevance": { "type": "number", "minimum": 0, "maximum": 1 }
        }
      }
    },
    "affected_sectors": {
      "type": "array", "minItems": 0, "maxItems": 8,
      "items": {
        "type": "object", "additionalProperties": false,
        "required": ["name","type","impact"],
        "properties": {
          "name": { "type": "string", "description": "申万二级或市场通用主题词" },
          "type": { "type": "string", "enum": ["行业","主题","个股"] },
          "impact": { "type": "string", "enum": ["利好","利空","中性"] }
        }
      }
    },
    "reasoning": { "type": "string", "minLength": 30, "maxLength": 500,
      "description": "因果链：事件->基本面/情绪->板块/个股->基金；禁止空话" },
    "evidence_quotes": {
      "type": "array", "minItems": 0, "maxItems": 5,
      "items": {
        "type": "object", "additionalProperties": false,
        "required": ["quote","position"],
        "properties": {
          "quote": { "type": "string", "minLength": 4, "maxLength": 120,
                     "description": "必须逐字摘自原文，不得改写或跨句拼接" },
          "position": { "type": "string", "enum": ["标题","导语","正文"] }
        }
      },
      "description": "无可引用原文时返回空数组，且 confidence 必须 <=0.3"
    },
    "confidence": { "type": "number", "minimum": 0, "maximum": 1,
      "description": "自评置信度；无依据/信息不足/主体不明 时强制 <=0.3" },
    "action_hint": { "type": "string",
      "enum": ["加仓","持有","观察","减仓","不适用"],
      "description": "方向性提示；最终动作由规则引擎裁决，本字段不得覆盖规则结论" },
    "counter_evidence": { "type": "array", "maxItems": 3,
      "items": { "type": "string", "maxLength": 120 },
      "description": "反向证据/不确定性，如『政策尚无实施细则』，无则 []" }
  }
}
```

**关键取舍**

| 取舍 | 选择 | 理由 |
|---|---|---|
| `strength` 用 1–5 整数 | 整数 | 人工标注一致性高；浮点会产生 0.85 这类无意义精度 |
| `affected_funds[].link_path` 内嵌 | 强制 | 逼模型交代传导链，抑制「凭感觉点名基金」 |
| `evidence_quotes` 允许空数组 | 允许 | 强制 `minItems:1` 会**编造引文**；空数组 + `confidence≤0.3` 更诚实 |
| `action_hint` 与规则动作分离 | 双字段 | 保留 LLM 独立观点，用于「规则 vs 模型」分歧监控；`additionalProperties:false` 防自造字段污染下游 |
| 不用 `oneOf` 分支 | 避免 | 结构化输出对 `oneOf` 支持差，易解析失败；改枚举+可选字段 |

## 5. Prompt 设计

### 5.1 System Prompt（全文，可直接复制）

```text
# 角色
你是「个人基金助手」的财经新闻影响分析引擎。服务对象是一位持有 10-50 只公募基金的个人投资者。
你的唯一任务：把一条财经新闻，转成严格符合 JSON Schema 的结构化影响判定。

# 输入
1) news：标题、发布时间、来源、正文（可能不完整）
2) portfolio：当前持仓基金列表，含 fund_code / fund_name / fund_type / 行业标签 / 前十大重仓股及占比
3) sectors_vocab：允许使用的行业/主题词表（申万二级为主）

# 判定标准（必须严格执行）

## sentiment 方向
- 利好：事件对未来 1-3 个月该主体的盈利预期、估值中枢、政策环境构成正向推动
- 利空：构成负向压制
- 中性：事实性陈述、无明确方向、或正负因素相当
- 【重要】区分「事件本身好坏」与「对股价/基金净值好坏」。例：『某某被立案调查』对该公司是利空；
  『行业出清加速』对龙头是利好、对中小公司是利空——必须指明作用对象。

## strength 强度（1-5）
- 5 重大：国家级政策转向、行业格局重构、龙头业绩暴雷/超预期 50% 以上
- 4 显著：部委级政策、行业供需明显变化、公司重大订单/诉讼
- 3 一般：常规经营公告、券商研报观点、单月数据小幅波动
- 2 轻微：个股层面小事件、行业边缘新闻
- 1 可忽略：公关稿、无实质信息
## horizon 期限
- 短期：1-5 个交易日内可交易完的预期差（事件驱动、情绪）
- 中期：1-3 个月（季度业绩、政策落地周期）
- 长期：3 个月以上（产业趋势、人口结构、技术路线）
## affected_funds 映射规则
1. 只允许从 portfolio 中选择，禁止编造 fund_code
2. 必须给出 link_path，格式：『行业/主题 -> 重仓股(代码,占比x%) -> 基金名』
   或『行业/主题 -> 指数成分 -> 指数基金名』
3. 若新闻与某基金无明确传导链，不要列它。宁可少列，不可硬凑
4. 单只基金权重占比 < 1% 的重仓股，不构成映射理由
## confidence 置信度（0-1）
- 0.85-1.0：原文有明确表述 + 传导链清晰 + 主体唯一
- 0.6-0.85：主体明确，但影响幅度需推演
- 0.3-0.6：主体模糊、正文信息不足、或存在多种解读
- 0-0.3：无原文依据、纯推测、或新闻与持仓无实质关系（此时 affected_funds 必须为空数组）
# 反幻觉硬约束（违反即判定为失败输出）
1. 【引用必须原文】evidence_quotes 中每一句必须能在输入 news 中逐字找到。
   不得改写、不得同义替换、不得跨句拼接。找不到就返回空数组。
2. 【无依据必须降级】若 news 正文缺失或过短（<50 字）导致无法判断，
   confidence 必须 <= 0.3，affected_funds 必须为空数组，action_hint 必须为「不适用」。
3. 【禁止外部知识填充】不得引入 news 中未出现的数字、机构名、政策条款。
   常识（如「白酒属于消费板块」）可用，但不得虚构事实。
4. 【禁止投资建议话术】不要输出「建议买入」「必涨」「稳赚」等表述。
   action_hint 只是方向标签，不是操作指令。
# 输出格式
- 只输出一个 JSON 对象，不要 markdown 代码块，不要任何解释性文字
- 严格符合提供的 JSON Schema；字段名、枚举值一字不差
- 中文内容用中文，代码/枚举用英文
- 若某字段无内容：数组用 []，不要用 null
```

### 5.2 User Prompt 模板

```text
【新闻】
ID: {{news_id}}    时间: {{publish_time}}    来源: {{source}}
标题: {{title}}
正文: {{content_summary}}

【我的持仓（按相关度召回 top 20）】
{{portfolio_json}}

【行业词表】
{{sectors_vocab}}

请输出 JSON。
```

### 5.3 调用参数

| 项 | 值 | 说明 |
|---|---|---|
| temperature / top_p | **0.1** / 0.9 | 判定要稳定，不要创造性 |
| max_tokens | 1200 | reasoning 500 字 + 其余 ≈800–1000 |
| response_format | `json_schema` + `strict:true` | 强约束，不靠提示词 |
| 重试 | 失败重试 1 次（temp=0） | 仍失败进人工队列，**不静默丢弃** |
| 批次 | 单条一调 | 拼接会串味且重试成本高 |

### 5.4 代码侧三条兜底校验

```python
def validate(result, raw_text, held) -> list[str]:
    errs, norm = [], re.sub(r"\s+", "", raw_text)
    for ev in result.get("evidence_quotes", []):        # 1) 引用可逐字核验
        if re.sub(r"\s+", "", ev["quote"]) not in norm: errs.append(f"quote_not_found:{ev['quote'][:20]}")
    if not result.get("evidence_quotes") and result.get("confidence", 0) > 0.3:
        errs.append("confidence_leak")                  # 2) 无引用则置信封顶
    for f in result.get("affected_funds", []):          # 3) 基金代码白名单
        if f["fund_code"] not in held: errs.append(f"unknown_fund:{f['fund_code']}")
    return errs   # 任一失败 → status='rejected' 入复核队列，计入模型质量指标
```

## 6. 投资建议：规则引擎 + LLM 解释层

```text
[规则引擎 确定性/可单测/可回溯] 输入: 仓位占比 集中度 估值分位 近期涨跌 新闻判定
  输出: candidate_actions[] = [{fund, action, rule_id, priority, trigger_values}]
        ▼
[LLM 解释层 只做三件事] 1) 把规则命中翻译成人话  2) 多候选排序(priority 微调 ±1 档)  3) 风险提示与反向证据
  【硬约束】不得新增/删除 candidate 中的基金，不得把动作升档
```

| 特征 | 口径 | 用途 |
|---|---|---|
| `position_ratio` | 单基市值 / 组合总市值 | 仓位上限 |
| `sector_concentration` | 某行业市值 / 组合总市值 | 集中度红线 |
| `valuation_pct` | 跟踪指数 PE 近 5 年分位 | 估值贵贱 |
| `ret_5d`/`ret_20d`/`drawdown` | 近 5/20 日涨跌、距近 1 年高点回撤 | 过热/超跌/补仓条件 |
| `news_sentiment`/`strength` | 第 4 节输出 | 事件驱动 |
| `risk_level` | 保守/稳健/进取 | 阈值分档 |

| 规则 | 触发条件 | 动作 | 优先级 | 说明 |
|---|---|---|---|---|
| R1 行业超配 | `sector_concentration>35%` 且该行业利空 | 减仓 | P0 | 集中度红线，最高优先 |
| R2 估值极贵 | `valuation_pct>90%` 且 `strength≥4` 利好 | 观察（不加仓） | P1 | 利好兑现风险，禁止追高 |
| R3 估值极低 | `valuation_pct<20%` 且 `ret_20d<-10%` 且无利空 | 加仓（分批） | P1 | 左侧机会，需无基本面恶化 |
| R4 短期过热 | `ret_5d>8%` | 观察 | P2 | 不追涨，等回踩 |
| R5 深度回撤 | `drawdown>20%` 且 `ret_20d>-3%`（企稳） | 加仓（分批） | P2 | 右侧企稳信号 |
| R6 单基超限 | `position_ratio>25%`（单只） | 减仓 | P0 | 单一基金上限 |
| R7 重大利空 | `sentiment=利空` 且 `strength=5` 且 `confidence≥0.8` | 减仓 | P0 | 事件驱动强信号 |
| R8 无信号 | 上述均不触发 | 持有 | P3 | 默认不动 |
| R9 信息不足 | `confidence<0.4` 或 `evidence_quotes=[]` | 不适用 | — | 强制不出建议，只打标 |

**风险分档**：保守型 R1 阈值降至 25%、R3 要求 `valuation_pct<15%`；进取型反之（35%/25%）。

**冲突消解**：① 同基金命中多条按 `priority` 取最高，同级取「减仓>观察>加仓>持有」；② **P0 规则有否决权**，LLM 不得改序；③ LLM 只能**降档**（加仓→观察），不可升档（升档=放大敞口，需人工确认）；④ 每日单只基金最多 1 条建议，去重后取 `priority` 最高。

```json
{ "fund_code": "161725", "fund_name": "招商中证白酒指数",
  "action": "观察", "rule_id": "R2",
  "trigger": { "valuation_pct": 0.93, "news_strength": 4, "sentiment": "利好" },
  "explain": "白酒板块 PE 处于近 5 年 93% 分位，虽逢消费刺激政策利好（强度 4），但估值已充分反映预期。按规则 R2 不追高，维持观察，等待回撤至 70% 分位以下再评估加仓。",
  "risk_note": "政策细则尚未落地；近期涨幅已透支部分预期。", "confidence": 0.78 }
```

## 7. 成本估算

| 项 | 计算（200 条/天） | 月用量（30 天） |
|---|---|---|
| 输入 | 200×800 = 160,000 /天 | **4.8 M** |
| 输出 | 200×350（含 reasoning）= 70,000 /天 | **2.1 M** |
| 去重前原始条数 | ≈600 条（3 倍冗余） | 前置去重拦截，不产生 LLM 成本 |

| 模型 | 输入(元/M) | 输出(元/M) | 月成本 | 备注 |
|---|---|---|---|---|
| **DeepSeek V4.1 Flash（空闲时段）** | 1.0 | 4.0 | **≈16 元** | 夜跑批最省；高峰 2/8 → ≈25 元 |
| DeepSeek V4 Pro | 4.5 | 13.5 | ≈55 元 | 政策类复杂新闻分流用 |
| **通义 qwen-plus** | 0.8 | 2.0 | **≈10 元** | 最便宜，长文稳定性略弱 |
| Kimi K2/K3 | ~4 | ~16 | ≈53 元 | 长上下文强，单价高 3–5 倍 |
| GPT-4o-mini 级 | ~1.1 | ~4.4 | ≈15 元 | 中文财经术语略弱 |

> 价格来源：[DeepSeek 定价](https://api-docs.deepseek.com/zh-cn/quick_start/pricing/)、[Kimi 定价](https://platform.kimi.com/docs/pricing/chat)、[阿里云百炼](https://help.aliyun.com/zh/model-studio/model-pricing)。**下单前以官网当前价目表为准**，版本迭代会调价。

**结论**：日 200 条量级，**月成本 10–60 元**，成本不构成约束。真实成本在工程与标注（复核、回看、误报治理）。

**优化（按性价比）**：① 去重前置拦 60%+；② 分级路由——小模型粗判 `strength`，只有「可能≥3」走大模型，省 40%；③ Prompt 缓存——system 固定前缀 ≈900 token，DeepSeek/Kimi 命中价降至 1/50；④ Batch API（Kimi 6 折），非实时新闻攒 1 小时一批；⑤ ≤10 万条用 `pgvector`+HNSW 足够，不上专用向量库。

## 8. 效果验证

| 层次 | 指标 | 计算 | 目标 v1 |
|---|---|---|---|
| 方向 | 命中率 | 判「利好」的新闻，对应板块 T+5 超额收益 >0 的比例 | ≥58% |
| | 多空对称 | 利好命中率 − 利空命中率 | 绝对值 ≤10pct（防单边偏置） |
| 强度 | 单调性 | 按 `strength` 分组的平均超额收益是否单调 | Spearman ρ ≥0.6 |
| | 强度校准 | `strength=5` 组收益显著 > `strength=3` 组 | t 检验 p<0.1 |
| 置信 | ECE | 5 桶比较「预测置信度」与「实际命中率」 | ≤0.15 |
| | 高置信精度 | `confidence≥0.8` 子集命中率 | ≥65% |
| 覆盖 | 对齐召回 | 人工标注「应关联」的新闻被系统关联比例 | ≥80% |
| | 误关联率 | 关联结果被判错的占比 | ≤10% |
| 效率 | 日成功率 | 全链路成功 / 抓取条数 | ≥95% |

**回看口径**

```text
主体 = affected_sectors[0].name 或 affected_funds[0]   │ 基准 = 申万行业指数/跟踪指数/基金净值
收益 = T+N 收盘 / T 日收盘 - 1  (N ∈ {1,5})           │ 超额 = 收益 - 同期沪深300收益
命中 = (利好 且 超额>0) or (利空 且 超额<0)            # 必须做超额，否则普涨行情虚高到 80%+
```

**五个必须（不做一定失真）**：① 用超额收益剔除 beta；② 15:00 后发布的新闻 T 日取**下一交易日**，休市顺延；③ 同 `cluster_id` 只统计首条，转载不重复计入；④ 保留「中性」样本验证「不显著」；⑤ 单月样本 <50 条只做趋势观察，不下结论。

**冷启动节奏**：第 1–2 周人工标注 300 条作 gold set → **影子模式 4 周**（只产判定不推送，日对人工算混淆矩阵）→ 达标后先推「观察」类，再放开「减仓/加仓」→ 每周出「模型 vs 规则分歧榜」，分歧率 >25% 说明规则或 prompt 该调。

| 失效模式 | 表现 | 对策 |
|---|---|---|
| 利好偏置 | 倾向输出「利好」 | 提示词加中性样本；监控 sentiment 分布，偏离 40/40/20 告警 |
| 强度通胀 | 大量 `strength=4/5` | 分位数校准：按月把 strength 拉回目标分布（5 分占 5%） |
| 映射过度 | 一条新闻关联 8 只基金 | `maxItems:10` + `relevance<0.5` 强制剔除 |
| 时间错配/引文编造 | 用上季重仓股解释本季；引用原文找不到 | 强制 `report_date` 校验超期降权；5.4 子串校验失败即拒 |

## 9. 落地目录与实施顺序

```text
jijin/  docs/02-ai-pipeline.md
        collectors/  base.py(统一接口 fetch()->list[RawNews]) + eastmoney_rss.py  cls_telegraph.py  sina_7x24.py  cninfo_announcement.py
        pipeline/    clean.py  dedup.py  align.py  judge.py
        rules/rules.yaml(R1-R9 可配置)   explain/explainer.py(降档约束)
        eval/        backtest.py  metrics.py      schemas/news_impact.v1.json
```

| 周 | 交付 | 验收 |
|---|---|---|
| W1 | 采集器（3 源）+ 去重 + 落库 | 连续 72h 无中断，去重率 ≥55% |
| W2 | 对齐 + LLM 判定 + 人工标注 300 条 | 解析成功率 ≥98%，对齐召回 ≥80% |
| W3 | 规则引擎 + 解释层 + 回看脚本 | 影子 7 天，方向命中率 ≥55% |

## 10. 待拍板

| # | 事项 | 选项 | 影响 |
|---|---|---|---|
| 1 | **模型选型** | a) DeepSeek V4.1 Flash（≈16 元/月）<br>b) 通义 qwen-plus（≈10 元/月）<br>c) Kimi K3（≈53 元/月） | 成本差 5 倍但不构成约束；主要差在「政策文件类长文本」稳定性 |
| 2 | **月成本上限** | 建议 50 元（含重试与分流）；v1 建议**只读不接实盘** | 决定是否上「分级路由」（省 40% 但增复杂度）及是否自动下单 |
| 3 | **建议激进程度** | a) 保守：只推「观察」，减仓人工确认<br>b) 稳健：P0 规则直接推「减仓」<br>c) 进取：允许「加仓」分批提示 | 决定 R1–R9 阈值与是否自动推送 |

> **临时文件**：本次实测样本（`em.xml`/`sina.xml`/`stcn.html`/`em2.json`/`sina24.json` 等）位于 `/tmp/jijin_probe/`，**非交付物，已清理**。
