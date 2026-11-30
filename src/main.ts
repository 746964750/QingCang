import { API, Desktop, events } from "./mygo";
import type { AdviceBundle, AdviceItem, AIUsageSummary, FundCalibration, FundSearchItem, JournalEntry, NewsItem, PositionDetail, PositionSnapshot, SectorSnapshot, Snapshot } from "./mygo";
import { renderNavChart } from "./charts";

const $ = <T extends HTMLElement>(selector: string) => document.querySelector<T>(selector)!;
const has = (selector: string) => document.querySelector(selector) !== null;

function esc(value: unknown): string {
  return String(value ?? "").replace(/[&<>"']/g, (ch) => {
    switch (ch) {
      case "&": return "&amp;";
      case "<": return "&lt;";
      case ">": return "&gt;";
      case '"': return "&quot;";
      default: return "&#39;";
    }
  });
}

function n(value: number | undefined | null, digits = 2): string {
  if (value === undefined || value === null || !Number.isFinite(value)) return "—";
  return value.toLocaleString("zh-CN", { minimumFractionDigits: digits, maximumFractionDigits: digits });
}

function money(value: number | undefined | null): string {
  if (value === undefined || value === null || !Number.isFinite(value)) return "—";
  return "¥" + n(value);
}

function signedMoney(value: number | undefined | null): string {
  if (value === undefined || value === null || !Number.isFinite(value)) return "—";
  const sign = value > 0 ? "+" : "";
  return sign + money(value);
}

function signedPct(value: number | undefined | null, digits = 2): string {
  if (value === undefined || value === null || !Number.isFinite(value)) return "—";
  const sign = value > 0 ? "+" : "";
  return `${sign}${n(value, digits)}%`;
}

function tone(value: number | undefined | null): string {
  if (value === undefined || value === null || !Number.isFinite(value) || Math.abs(value) < 0.00001) return "flat";
  return value > 0 ? "up" : "down";
}

function errorText(err: unknown): string {
  if (err instanceof Error && err.message) return err.message;
  if (typeof err === "string") return err;
  return "操作失败，请稍后重试";
}

let toastTimer = 0;
function toast(message: string, isError = false): void {
  const el = $("#toast");
  el.textContent = message;
  el.classList.toggle("error", isError);
  el.classList.remove("hidden");
  window.clearTimeout(toastTimer);
  toastTimer = window.setTimeout(() => el.classList.add("hidden"), 4200);
}

function localDate(): string {
  const d = new Date();
  return `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, "0")}-${String(d.getDate()).padStart(2, "0")}`;
}

function statusText(snap: Snapshot): string {
  if (snap.dataStatus === "empty") return "空仓 · 等待添加基金";
  if (snap.dataStatus === "missing_nav") return "净值缺失 · 请刷新";
  return "数据正常";
}

function statusClass(snap: Snapshot): string {
  if (snap.dataStatus === "ok") return "pill";
  if (snap.dataStatus === "empty") return "pill";
  return "pill warn";
}

function renderSnapshot(snap: Snapshot): void {
  $("#total-asset").textContent = money(snap.totalAsset);
  $("#total-pnl").textContent = `累计 ${signedMoney(snap.totalPnl)}`;
  $("#total-pnl").className = tone(snap.totalPnl);
  $("#total-pct").textContent = signedPct(snap.totalPct);
  $("#total-pct").className = tone(snap.totalPct);

  $("#day-pnl").textContent = signedMoney(snap.dayPnl);
  $("#day-pnl").className = tone(snap.dayPnl);
  const latestNavDate = snap.positions.reduce((max, p) => (p.navDate > max ? p.navDate : max), "");
  $("#day-pct").textContent = `净值日 ${latestNavDate || "—"} · ${signedPct(snap.dayPct)}`;
  $("#day-pct").className = "muted small " + tone(snap.dayPct);

  const hasEstimate = snap.positions.some((p) => p.estimate);
  $("#est-pnl").textContent = hasEstimate ? `≈ ${signedMoney(snap.estPnl)}` : "≈ —";
  $("#est-pnl").className = tone(hasEstimate ? snap.estPnl : 0);
  $("#est-pct").textContent = hasEstimate ? `盘中估算 ${signedPct(snap.estPct)}` : "盘中估值暂无";
  $("#est-pct").className = "muted small " + tone(hasEstimate ? snap.estPct : 0);

  $("#pos-count").textContent = String(snap.positions.length);
  const status = $("#data-status");
  status.textContent = statusText(snap);
  status.className = statusClass(snap);
  $("#updated-at").textContent = snap.updatedAt ? `更新于 ${new Date(snap.updatedAt).toLocaleTimeString("zh-CN")}` : "";

  renderAttribution(snap);
  renderEstimates(snap.positions);
  renderSectorHeat(snap.sectorHeat);
  renderPositions(snap.positions);
}

function renderAttribution(snap: Snapshot): void {
  const el = $("#attribution");
  const rows = (snap.attribution || []).filter((row) => Number.isFinite(row.contribution));
  if (!snap.attributionOk || rows.length === 0) {
    const reason = snap.attributionNote || "数据不足，无法归因";
    el.innerHTML = `<p class="muted">${esc(reason)}${snap.attributionCoverage ? `（覆盖 ${n(snap.attributionCoverage, 1)}%）` : ""}</p>`;
    return;
  }
  const max = Math.max(...rows.map((row) => Math.abs(row.contribution)), 0.01);
  el.innerHTML = rows
    .slice(0, 8)
    .map((row) => {
      const width = Math.max(2, (Math.abs(row.contribution) / max) * 100);
      const cls = tone(row.contribution);
      const weight = Math.round(row.weight);
      return `<div class="attr-row">
        <span class="attr-name" title="${esc(row.fundName || row.fundCode)}">${esc(row.fundName || row.fundCode)}</span>
        <span class="bar-track"><span class="bar-fill ${cls}" style="width:${width.toFixed(1)}%"></span></span>
        <span class="num ${cls}" title="贡献 ${signedPct(row.contribution)}">${signedPct(row.contribution)}</span>
        <span class="num ${cls}" title="权重 ${weight}%">${signedPct(row.return)}</span>
      </div>`;
    })
    .join("");
  if (!snap.attributionOk) {
    el.insertAdjacentHTML("beforeend", `<p class="muted small">覆盖不足，仅展示已有净值日数据。</p>`);
  }
}

function renderSectorHeat(sectors: SectorSnapshot[]): void {
  const el = $("#sector-heat");
  if (!sectors || sectors.length === 0) {
    el.innerHTML = `<p class="muted">暂无板块行情，点击“刷新数据”拉取行业板块。</p>`;
    $("#sector-meta").textContent = "行业板块涨跌幅";
    return;
  }
  const top = [...sectors].sort((a, b) => Math.abs(b.pctChg) - Math.abs(a.pctChg)).slice(0, 12);
  $("#sector-meta").textContent = `共 ${sectors.length} 个行业板块 · 按绝对涨跌幅取前 12`;
  el.innerHTML = top
    .map((sector) => {
      const cls = tone(sector.pctChg);
      return `<div class="sector-tile ${cls}" title="${esc(sector.name)} ${signedPct(sector.pctChg)}">
        <span class="sector-name">${esc(sector.name)}</span>
        <span class="sector-pct ${cls}">${signedPct(sector.pctChg)}</span>
      </div>`;
    })
    .join("");
}

function renderEstimates(positions: PositionSnapshot[]): void {
  const el = $("#estimate-list");
  const rows = positions.filter((p) => p.estimate);
  if (rows.length === 0) {
    el.innerHTML = `<p class="muted">暂无盘中估值。主动权益基金在估值接口中常返回空值，收盘后以官方净值为准。</p>`;
    return;
  }
  el.innerHTML = rows
    .map((p) => {
      const e = p.estimate!;
      const estimateDate = (e.ts || "").slice(0, 10);
      const sameDay = estimateDate !== "" && estimateDate === p.navDate;
      const diff = sameDay ? e.estReturn - p.dayReturn : null;
      const conf = Math.round((e.confidence || 0) * 100);
      const compare = diff === null
        ? `上一净值日 ${signedPct(p.dayReturn)} · 待今日净值`
        : `实际 ${signedPct(p.dayReturn)}`;
      return `<div class="estimate-row">
        <div>
          <strong>${esc(p.fundName || p.fundCode)}</strong>
          <span class="confidence" title="重仓股覆盖率决定的置信度">${conf}%</span>
          <div class="muted small">≈ ${signedPct(e.estReturn)} · ${compare}</div>
        </div>
        <div class="num ${diff === null ? "muted" : tone(diff)}">${diff === null ? "待校准" : `偏差 ${signedPct(diff)}`}</div>
      </div>`;
    })
    .join("");
}

let newsFilter = "";
let newsKeyword = "";
let newsFund = "";

function sourceLabel(source: string): string {
  const labels: Record<string, string> = {
    eastmoney_rss: "东方财富",
    sina_7x24: "新浪 7×24",
    cls_roll: "财联社",
  };
  return labels[source] || source;
}

function relativeTime(iso: string): string {
  const t = Date.parse(iso);
  if (!Number.isFinite(t)) return iso || "时间未知";
  const diff = Date.now() - t;
  if (diff < 60_000) return "刚刚";
  if (diff < 3_600_000) return `${Math.floor(diff / 60_000)} 分钟前`;
  if (diff < 86_400_000) return `${Math.floor(diff / 3_600_000)} 小时前`;
  return new Date(t).toLocaleString("zh-CN", { month: "2-digit", day: "2-digit", hour: "2-digit", minute: "2-digit" });
}

function sentimentClass(value: string): string {
  if (value === "利好") return "up";
  if (value === "利空") return "down";
  return "flat";
}

function renderNews(items: NewsItem[]): void {
  const list = $("#news-list");
  const empty = $("#news-empty");
  empty.classList.toggle("hidden", items.length > 0);
  list.classList.toggle("hidden", items.length === 0);
  if (items.length === 0) {
    list.innerHTML = "";
    return;
  }
  list.innerHTML = items
    .map((item) => {
      const tags: string[] = [];
      if (item.analyzed) {
        tags.push(`<span class="tag ${sentimentClass(item.sentiment)}">${esc(item.sentiment || "中性")}</span>`);
        tags.push(`<span class="tag">强度 ${item.strength}/5</span>`);
        tags.push(`<span class="tag">${esc(item.horizon || "短期")}</span>`);
        tags.push(`<span class="tag">置信 ${Math.round((item.confidence || 0) * 100)}%</span>`);
      }
      const sectors = item.affectedSectors
        .map((s) => `<span class="tag ${sentimentClass(s.impact)}">${esc(s.name)} ${esc(s.impact)}</span>`)
        .join("");
      const funds = item.affectedFunds
        .map((f) => `<button class="news-fund-chip" data-news-fund="${esc(f.fundCode)}" title="${esc(f.impact)} · 相关度 ${Math.round(f.relevance * 100)}%">${esc(f.fundName || f.fundCode)}</button>`)
        .join("");
      const evidence = item.evidence
        .map((e) => `<li>“${esc(e.quote)}”<span class="muted"> · ${esc(e.position)}</span></li>`)
        .join("");
      const analysis = item.analyzed
        ? `<div class="news-analysis">
            <div class="news-tags">${tags.join("")}${sectors}</div>
            ${item.reasoning ? `<p class="news-reason">${esc(item.reasoning)}</p>` : ""}
            ${item.actionHint ? `<p class="news-reason muted">提示：${esc(item.actionHint)}</p>` : ""}
            ${evidence ? `<details class="news-evidence"><summary>证据原文（${item.evidence.length}）</summary><ul>${evidence}</ul></details>` : ""}
            ${funds ? `<div class="news-funds">${funds}</div>` : ""}
          </div>`
        : `<div class="news-foot"><button class="btn tiny ghost news-analyze" data-news-id="${item.id}">AI 分析</button></div>`;
      return `<article class="card news-item">
        <div class="news-head">
          <h3 class="news-title"><a href="${esc(item.url)}" data-news-url="${esc(item.url)}">${esc(item.title)}</a></h3>
          <span class="news-meta">${esc(sourceLabel(item.source))} · ${relativeTime(item.publishedAt)}</span>
        </div>
        <p class="news-summary">${esc(item.summary || "")}</p>
        ${analysis}
      </article>`;
    })
    .join("");
  const fundSelect = $<HTMLSelectElement>("#news-fund");
  const fundName = newsFund ? fundSelect.selectedOptions[0]?.textContent ?? newsFund : "";
  $("#news-status").textContent = `共 ${items.length} 条${newsFilter ? ` · ${newsFilter}` : ""}${fundName ? ` · ${fundName}` : ""}${newsKeyword ? ` · “${newsKeyword}”` : ""}`;
}

function renderNewsFundOptions(): void {
  const select = $<HTMLSelectElement>("#news-fund");
  const positions = currentSnapshot?.positions ?? [];
  if (newsFund && !positions.some((p) => p.fundCode === newsFund)) newsFund = "";
  const options = ['<option value="">全部基金</option>'];
  for (const p of positions) {
    options.push(`<option value="${esc(p.fundCode)}">${esc(p.fundName || p.fundCode)}</option>`);
  }
  select.innerHTML = options.join("");
  select.value = newsFund;
}

async function loadNews(): Promise<void> {
  try {
    if (!currentSnapshot) {
      currentSnapshot = await API.snapshot();
      renderNewsFundOptions();
    }
    const items = await API.news({ keyword: newsKeyword, sentiment: newsFilter, fundCode: newsFund, limit: 100, offset: 0 });
    renderNews(items);
    if (items.length === 0 && $("#news-status").textContent === "尚未抓取") {
      $("#news-status").textContent = "暂无数据";
    }
  } catch (err) {
    toast(errorText(err), true);
  }
}

async function refreshNews(): Promise<void> {
  const btn = $<HTMLButtonElement>("#refresh-news");
  btn.disabled = true;
  btn.textContent = "抓取中…";
  try {
    const r = await API.refreshNews();
    const err = r.errors.length > 0 ? `，${r.errors.length} 个源失败` : "";
    toast(`抓取 ${r.fetched} 条 · 新增 ${r.inserted} 条 · AI 分析 ${r.analyzed} 条${err}`);
    await loadNews();
  } catch (err) {
    toast(errorText(err), true);
  } finally {
    btn.disabled = false;
    btn.textContent = "抓取新闻";
  }
}

async function analyzePendingNews(): Promise<void> {
  const btn = $<HTMLButtonElement>("#analyze-news");
  btn.disabled = true;
  btn.textContent = "分析中…";
  try {
    const count = await API.analyzePendingNews(5);
    toast(count > 0 ? `已完成 ${count} 条 AI 分析` : "没有待分析的新闻");
    await loadNews();
  } catch (err) {
    toast(errorText(err), true);
  } finally {
    btn.disabled = false;
    btn.textContent = "AI 分析待处理";
  }
}

async function analyzeOneNews(id: number, btn: HTMLButtonElement): Promise<void> {
  btn.disabled = true;
  btn.textContent = "分析中…";
  try {
    await API.analyzeNews(id);
    toast("AI 分析完成");
    await loadNews();
  } catch (err) {
    toast(errorText(err), true);
    btn.disabled = false;
    btn.textContent = "AI 分析";
  }
}

function renderPositions(positions: PositionSnapshot[]): void {
  const body = $("#positions-body");
  const empty = $("#empty-state");
  const wrap = $("#positions-wrap");
  empty.classList.toggle("hidden", positions.length > 0);
  wrap.classList.toggle("hidden", positions.length === 0);
  body.innerHTML = positions
    .map((p) => {
      const estimateDate = p.estimate ? (p.estimate.ts || "").slice(0, 10) : "";
      const sameDay = p.estimate ? estimateDate !== "" && estimateDate === p.navDate : false;
      const est = p.estimate
        ? `<span class="num ${tone(p.estimate.estReturn)}">≈ ${signedPct(p.estimate.estReturn)}</span>
           <span class="confidence">${Math.round(p.estimate.confidence * 100)}%</span>
           <div class="muted small">${sameDay ? `实际 ${signedPct(p.dayReturn)}` : `上一净值日 ${signedPct(p.dayReturn)} · 待今日净值`}</div>`
        : `<span class="muted">—</span>`;
      return `<tr data-code="${esc(p.fundCode)}">
        <td>
          <div class="fund-cell">
            <strong>${esc(p.fundName || p.fundCode)}</strong>
            <span>${esc(p.fundCode)} · ${p.shares ? n(p.shares, 2) + " 份" : "未记账"}</span>
          </div>
        </td>
        <td>
          <div class="weight-cell">
            <span class="bar-track"><span class="bar-fill" style="width:${Math.min(100, p.weight).toFixed(1)}%"></span></span>
            <span class="num">${n(p.weight, 1)}%</span>
          </div>
        </td>
        <td class="num ${tone(p.dayReturn)}">${signedPct(p.dayReturn)}<div class="muted small">${signedMoney(p.dayPnl)}</div></td>
        <td class="num ${tone(p.totalPnl)}">${signedPct(p.totalPct)}<div class="muted small">${signedMoney(p.totalPnl)}</div></td>
        <td class="num">${est}</td>
        <td class="num"><button class="btn tiny ghost detail-btn" data-code="${esc(p.fundCode)}">详情</button></td>
      </tr>`;
    })
    .join("");
}

async function loadDashboard(): Promise<void> {
  const snap = await API.snapshot();
  currentSnapshot = snap;
  renderSnapshot(snap);
  renderNewsFundOptions();
}

async function addPosition(): Promise<void> {
  const input = $<HTMLInputElement>("#fund-search");
  const code = selectedFund?.code || input.value.trim();
  if (!/^\d{6}$/.test(code)) {
    toast("请先搜索并选择一只基金（6 位代码）", true);
    return;
  }
  const btn = $<HTMLButtonElement>("#add-fund");
  btn.disabled = true;
  btn.textContent = "添加中…";
  try {
    const position = await API.createPosition({ fundCode: code, note: "" });
    toast(`已添加 ${position.fundName || code}，正在拉取净值与季报`);
    input.value = "";
    selectedFund = null;
    hideSearch();
    await loadDashboard();
    if (currentSnapshot?.positions.some((p) => p.fundCode === code)) {
      await openDetail(code);
    }
  } catch (err) {
    toast(errorText(err), true);
  } finally {
    btn.disabled = false;
    btn.textContent = "添加持仓";
  }
}

let selectedFund: FundSearchItem | null = null;
let searchTimer = 0;

function hideSearch(): void {
  const box = $("#search-results");
  box.classList.add("hidden");
  box.innerHTML = "";
}

function renderSearchResults(items: FundSearchItem[]): void {
  const box = $("#search-results");
  if (items.length === 0) {
    box.innerHTML = `<div class="muted small" style="padding:8px 10px">没有匹配的基金</div>`;
    box.classList.remove("hidden");
    return;
  }
  box.innerHTML = items
    .map(
      (item) =>
        `<button type="button" class="search-item" data-code="${esc(item.code)}" data-name="${esc(item.name)}" data-type="${esc(item.type)}" data-company="${esc(item.company)}">
          <strong>${esc(item.name)} <span style="font-weight:400">${esc(item.code)}</span></strong>
          <span>${esc(item.type)}${item.company ? " · " + esc(item.company) : ""}</span>
        </button>`,
    )
    .join("");
  box.classList.remove("hidden");
}

async function searchFunds(keyword: string): Promise<void> {
  try {
    const items = await API.searchFunds(keyword);
    renderSearchResults(items);
  } catch (err) {
    toast(errorText(err), true);
  }
}

let currentSnapshot: Snapshot | null = null;
let currentDetail: PositionDetail | null = null;
let navChart: ReturnType<typeof renderNavChart> | null = null;

function renderDetail(detail: PositionDetail): void {
  const p = detail.position;
  $("#detail-title").textContent = p.fundName || p.fundCode;
  $("#detail-code").textContent = `${p.fundCode}${p.navDate ? " · 净值日 " + p.navDate : ""}`;
  $("#detail-summary").innerHTML = [
    ["份额", n(p.shares, 2)],
    ["成本", money(p.costAmount)],
    ["平均成本", n(p.avgCost, 4)],
    ["最新净值", n(p.nav, 4)],
    ["盘中估算", p.estimate ? `≈ ${signedPct(p.estimate.estReturn)} · 置信 ${Math.round(p.estimate.confidence * 100)}%` : "—"],
    ["市值", money(p.marketValue)],
    ["累计盈亏", `${signedMoney(p.totalPnl)} (${signedPct(p.totalPct)})`],
  ]
    .map(
      ([label, value]) =>
        `<div class="summary-item"><span class="label">${label}</span><strong class="${label === "累计盈亏" ? tone(p.totalPnl) : ""}">${value}</strong></div>`,
    )
    .join("");

  $("#detail-report").textContent = detail.report ? `季报期 ${detail.report}` : "";
  navChart = renderNavChart($("#nav-chart"), detail.navs);

  const holdings = $("#holdings");
  holdings.innerHTML =
    detail.holdings.length === 0
      ? `<p class="muted small">尚未拉取季报重仓，点击“刷新该基金”。</p>`
      : detail.holdings
          .map(
            (h) => `<div class="holding-row">
              <strong>${esc(h.stockName)}</strong>
              <span class="muted">${esc(h.stockCode)}</span>
              <span class="num">${n(h.weight, 2)}%</span>
            </div>`,
          )
          .join("");

  const txns = $("#txns");
  const labels: Record<string, string> = { buy: "买入", sell: "卖出", dividend: "分红", bonus: "红利再投" };
  txns.innerHTML =
    detail.txns.length === 0
      ? `<p class="muted small">还没有交易记录。买入后成本和份额会按账本重算。</p>`
      : detail.txns
          .map(
            (t) => `<div class="txn-row">
              <span class="type">${labels[t.type] || esc(t.type)}</span>
              <span class="muted">${esc(t.date)}</span>
              <span class="num">${n(t.shares, 2)} 份</span>
              <span class="num">${money(t.amount)}<div class="muted small">费 ${money(t.fee)}</div></span>
              <button class="icon-btn txn-del" data-id="${t.id}" title="删除">×</button>
            </div>`,
          )
          .join("");
}

async function openDetail(code: string): Promise<void> {
  const drawer = $("#detail");
  drawer.classList.remove("hidden");
  $("#detail-title").textContent = "加载中…";
  try {
    const detail = await API.position(code);
    currentDetail = detail;
    renderDetail(detail);
  } catch (err) {
    toast(errorText(err), true);
  }
}

function closeDetail(): void {
  $("#detail").classList.add("hidden");
  currentDetail = null;
  if (navChart) {
    navChart.dispose();
    navChart = null;
  }
}

function switchView(name: string): void {
  document.querySelectorAll<HTMLButtonElement>(".tab").forEach((btn) => btn.classList.toggle("active", btn.dataset.view === name));
  for (const view of ["dashboard", "news", "analysis"]) {
    $(`#view-${view}`).classList.toggle("hidden", view !== name);
  }
  if (name === "dashboard") void loadDashboard().catch((err) => toast(errorText(err), true));
  if (name === "news") void loadNews();
  if (name === "analysis") void loadAdvice();
}

async function refreshAll(): Promise<void> {
  const btn = $<HTMLButtonElement>("#refresh");
  btn.disabled = true;
  btn.textContent = "刷新中…";
  try {
    const result = await API.refreshAll();
    toast(`已刷新 ${result.funds} 只基金 · ${result.navs} 条净值 · ${result.estimates} 条估值`);
    await loadDashboard();
    if (currentDetail) await openDetail(currentDetail.position.fundCode);
  } catch (err) {
    toast(errorText(err), true);
  } finally {
    btn.disabled = false;
    btn.textContent = "刷新数据";
  }
}

async function refreshOne(code: string): Promise<void> {
  try {
    await API.refreshFund(code);
    await openDetail(code);
    await loadDashboard();
    toast("已刷新该基金");
  } catch (err) {
    toast(errorText(err), true);
  }
}

async function deletePosition(): Promise<void> {
  if (!currentDetail) return;
  const p = currentDetail.position;
  if (!window.confirm(`删除 ${p.fundName || p.fundCode} 及其全部交易记录？此操作不可撤销。`)) return;
  try {
    await API.deletePosition(p.id);
    closeDetail();
    await loadDashboard();
    toast("已删除持仓");
  } catch (err) {
    toast(errorText(err), true);
  }
}

async function deleteTxn(id: number): Promise<void> {
  if (!window.confirm("删除这条交易记录？持仓成本和份额会重新计算。")) return;
  try {
    await API.deleteTxn(id);
    if (currentDetail) await openDetail(currentDetail.position.fundCode);
    await loadDashboard();
    toast("已删除交易记录");
  } catch (err) {
    toast(errorText(err), true);
  }
}

function syncTxnFields(): void {
  const type = $<HTMLSelectElement>("#txn-type").value;
  const shares = $<HTMLInputElement>("#txn-shares");
  const price = $<HTMLInputElement>("#txn-price");
  const amount = $<HTMLInputElement>("#txn-amount");
  shares.disabled = type === "dividend";
  price.disabled = type === "dividend" || type === "bonus";
  amount.disabled = type !== "dividend";
  shares.required = type !== "dividend";
  price.required = type === "buy" || type === "sell";
  amount.required = type === "dividend";
}

async function submitTxn(event: Event): Promise<void> {
  event.preventDefault();
  if (!currentDetail) return;
  const type = $<HTMLSelectElement>("#txn-type").value;
  const in_ = {
    positionId: currentDetail.position.id,
    type,
    date: $<HTMLInputElement>("#txn-date").value || localDate(),
    shares: Number($<HTMLInputElement>("#txn-shares").value || 0),
    price: Number($<HTMLInputElement>("#txn-price").value || 0),
    amount: Number($<HTMLInputElement>("#txn-amount").value || 0),
    fee: Number($<HTMLInputElement>("#txn-fee").value || 0),
    note: "",
  };
  if ((type === "buy" || type === "sell") && (in_.shares <= 0 || in_.price <= 0)) {
    toast("买入/卖出需要填写份额和价格", true);
    return;
  }
  if (type === "bonus" && in_.shares <= 0) {
    toast("红利再投需要填写增加的份额", true);
    return;
  }
  if (type === "dividend" && in_.amount <= 0) {
    toast("现金分红需要填写金额", true);
    return;
  }
  try {
    await API.addTxn(in_);
    $<HTMLFormElement>("#txn-form").reset();
    $<HTMLInputElement>("#txn-date").value = localDate();
    syncTxnFields();
    await openDetail(currentDetail.position.fundCode);
    await loadDashboard();
    toast("已记账并重算持仓");
  } catch (err) {
    toast(errorText(err), true);
  }
}

function renderAIUsage(usage: AIUsageSummary): void {
  const cost = usage.costCny || 0;
  const budget = usage.budgetCny || 0;
  const pct = budget > 0 ? Math.min(100, (cost / budget) * 100) : 0;
  $("#ai-usage").textContent = `本月 AI 用量：输入 ${usage.tokensIn} / 输出 ${usage.tokensOut} tokens · ¥${cost.toFixed(2)} / 预算 ¥${budget.toFixed(2)}（${pct.toFixed(0)}%）`;
}

async function testAI(): Promise<void> {
  const btn = $<HTMLButtonElement>("#test-ai");
  const out = $("#ai-test-result");
  btn.disabled = true;
  out.textContent = "测试中…";
  try {
    const result = await API.testAI({
      aiBaseUrl: $<HTMLInputElement>("#set-base-url").value.trim(),
      aiModel: $<HTMLInputElement>("#set-model").value.trim(),
      aiKey: $<HTMLInputElement>("#set-key").value,
      aiTemperature: Number($<HTMLInputElement>("#set-temperature").value || 0.2),
      monthlyBudgetCny: Number($<HTMLInputElement>("#set-budget").value || 50),
    });
    out.textContent = result.ok ? `连接成功 · ${result.model} · ${result.latencyMs}ms` : `未通过：${result.message}`;
    out.classList.toggle("down-text", !result.ok);
  } catch (err) {
    out.textContent = errorText(err);
  } finally {
    btn.disabled = false;
  }
}

async function openSettings(): Promise<void> {
  try {
    const settings = await API.getSettings();
    $<HTMLInputElement>("#set-base-url").value = settings.aiBaseUrl;
    $<HTMLInputElement>("#set-model").value = settings.aiModel;
    $<HTMLInputElement>("#set-temperature").value = String(settings.aiTemperature);
    $<HTMLInputElement>("#set-budget").value = String(settings.monthlyBudgetCny);
    $<HTMLInputElement>("#set-key").value = "";
    $("#settings-key-state").textContent = settings.hasAiKey ? "已保存 API Key（存于 Windows 凭据管理器）" : "尚未保存 API Key";
    $("#ai-test-result").textContent = "";
    $("#data-dir").textContent = `数据目录：${await API.dataDir()}`;
    try {
      renderAIUsage(await API.getAIUsage());
    } catch {
      $("#ai-usage").textContent = "本月 AI 用量：暂无数据";
    }
    $<HTMLDialogElement>("#settings-dialog").showModal();
  } catch (err) {
    toast(errorText(err), true);
  }
}

async function checkUpdate(): Promise<void> {
  const btn = $<HTMLButtonElement>("#check-update");
  const install = $<HTMLButtonElement>("#install-update");
  const result = $("#update-result");
  btn.disabled = true;
  result.textContent = "检查中…";
  try {
    const status = await Desktop.checkForUpdates();
    if (!status.enabled) {
      result.textContent = "当前构建未启用自动更新";
      install.classList.add("hidden");
      return;
    }
    if (status.available) {
      result.textContent = `发现新版本 ${status.version}`;
      install.classList.remove("hidden");
    } else {
      result.textContent = `已是最新版本 ${status.currentVersion}`;
      install.classList.add("hidden");
    }
  } catch (err) {
    result.textContent = errorText(err);
  } finally {
    btn.disabled = false;
  }
}

async function installUpdate(): Promise<void> {
  const btn = $<HTMLButtonElement>("#install-update");
  btn.disabled = true;
  btn.textContent = "下载中…";
  try {
    await Desktop.installUpdate();
  } catch (err) {
    toast(errorText(err), true);
    btn.disabled = false;
    btn.textContent = "安装并重启";
  }
}

async function saveSettings(event: Event): Promise<void> {
  event.preventDefault();
  const patch = {
    aiBaseUrl: $<HTMLInputElement>("#set-base-url").value.trim(),
    aiModel: $<HTMLInputElement>("#set-model").value.trim(),
    aiKey: $<HTMLInputElement>("#set-key").value,
    aiTemperature: Number($<HTMLInputElement>("#set-temperature").value || 0.2),
    monthlyBudgetCny: Number($<HTMLInputElement>("#set-budget").value || 50),
  };
  try {
    await API.setSettings(patch);
    $<HTMLDialogElement>("#settings-dialog").close();
    toast("设置已保存");
  } catch (err) {
    toast(errorText(err), true);
  }
}

/* ---- Deep analysis (P3) ---- */

let adviceBusy = false;

function levelLabel(level: string): string {
  if (level === "risk") return "风险";
  if (level === "warn") return "提醒";
  return "观察";
}

function renderAdviceCoverage(bundle: AdviceBundle): void {
  const c = bundle.coverage;
  $("#advice-coverage").innerHTML = [
    `<span class="advice-stat">行业穿透 <b>${n(c.industry, 1)}%</b></span>`,
    `<span class="advice-stat">回撤样本 <b>${c.drawdown}</b> 只</span>`,
    `<span class="advice-stat">分位样本 <b>${c.percentile}</b> 只</span>`,
    `<span class="advice-stat">已分析新闻 <b>${c.news}</b> 条</span>`,
  ].join("");
  const t = bundle.thresholds;
  $("#advice-thresholds").innerHTML = [
    `<span class="advice-stat">单基上限 <b>${n(t.maxFundWeight, 0)}%</b></span>`,
    `<span class="advice-stat">行业上限 <b>${n(t.maxIndustryWeight, 0)}%</b></span>`,
    `<span class="advice-stat">回撤线 <b>${n(t.maxPortfolioDrawdown, 0)}%</b></span>`,
    `<span class="advice-stat">新闻强度 ≥ <b>${t.newsStrength}</b></span>`,
  ].join("");
  const missing = c.missing || [];
  $("#advice-missing").classList.toggle("hidden", missing.length === 0);
  $("#advice-missing-list").innerHTML = missing.map((m) => `<li>${esc(m)}</li>`).join("");
}

function renderAdviceList(items: AdviceItem[]): void {
  $("#advice-count").textContent = items.length ? `${items.length} 条` : "";
  $("#advice-empty").classList.toggle("hidden", items.length > 0);
  $("#advice-list").innerHTML = items.map((item) => {
    const status = item.status || "new";
    const buttons = status === "new"
      ? `<div class="advice-buttons">
           <button class="btn ghost" data-advice-id="${item.id}" data-advice-status="accepted">接受</button>
           <button class="btn ghost" data-advice-id="${item.id}" data-advice-status="dismissed">忽略</button>
         </div>`
      : `<span class="advice-status">${status === "accepted" ? "已接受" : "已忽略"}</span>`;
    const target = item.target && item.target !== "portfolio"
      ? `<button class="advice-target" data-fund-code="${esc(item.target)}">${esc(item.targetName || item.target)}</button>`
      : `<span class="advice-target">组合</span>`;
    return `<article class="advice-item level-${esc(item.level)} status-${esc(status)}">
      <div class="advice-head">
        <span class="advice-rule">${esc(item.ruleId)}</span>
        <span class="advice-action">${esc(item.action)}</span>
        <span class="advice-conf">${levelLabel(item.level)} · 置信度 ${Math.round((item.confidence || 0) * 100)}%</span>
      </div>
      <p class="advice-reason">${esc(item.reason)}</p>
      <div class="advice-foot">${target}${buttons}</div>
    </article>`;
  }).join("");
}

function renderAlerts(bundle: AdviceBundle): void {
  const alerts = bundle.alerts;
  $("#alert-count").textContent = alerts.length ? `${alerts.length} 条` : "";
  $("#alert-empty").classList.toggle("hidden", alerts.length > 0);
  $("#alert-list").innerHTML = alerts.map((a) => `<article class="alert-item level-${esc(a.level)} ${a.read ? "read" : ""}">
      <span class="alert-dot"></span>
      <div class="alert-main">
        <div class="alert-title">${esc(a.title)}</div>
        <div class="alert-time">${relativeTime(a.triggeredAt)}${a.read ? " · 已读" : ""}</div>
      </div>
      ${a.read ? "" : `<button class="btn tiny ghost" data-alert-id="${a.id}">已读</button>`}
    </article>`).join("");
}

function renderJournal(entries: JournalEntry[]): void {
  $("#journal-empty").classList.toggle("hidden", entries.length > 0);
  $("#journal-list").innerHTML = entries.map((j) => {
    const due = j.due ? `<span class="journal-due">待复盘</span>` : "";
    const review = j.actual || j.verdict
      ? `<div class="journal-body"><span>实际：${esc(j.actual || "—")}</span><span>结论：${esc(j.verdict || "—")}</span></div>`
      : j.reviewDate
        ? `<details class="journal-review"><summary>复盘（计划 ${esc(j.reviewDate)}）</summary>
             <div class="journal-review-form">
               <input data-review-actual="${j.id}" placeholder="实际结果" />
               <select data-review-verdict="${j.id}"><option>符合预期</option><option>偏离</option><option>判断错误</option></select>
               <button class="btn primary" data-review-id="${j.id}">保存</button>
             </div>
           </details>`
        : "";
    return `<article class="journal-item">
      <div class="journal-head">
        <span class="journal-date">${esc(j.date)}</span>
        <span class="journal-action">${esc(j.action)}</span>
        ${due}
      </div>
      <div class="journal-body">
        ${j.reason ? `<span>理由：${esc(j.reason)}</span>` : ""}
        ${j.expected ? `<span>预期：${esc(j.expected)}</span>` : ""}
      </div>
      ${review}
    </article>`;
  }).join("");
}

function renderAdvice(bundle: AdviceBundle): void {
  renderAdviceCoverage(bundle);
  renderAdviceList(bundle.advice || []);
  renderAlerts(bundle);
  renderJournal(bundle.journal || []);
}

async function loadAdvice(): Promise<void> {
  try {
    renderAdvice(await API.advice());
  } catch (err) {
    toast(errorText(err), true);
  }
  void loadCalibrations();
}

function renderCalibrations(rows: FundCalibration[]): void {
  $("#calibration-empty").classList.toggle("hidden", rows.length > 0);
  $("#calibration-list").innerHTML = rows.map((r) => `<div class="calibration-row">
      <span class="calibration-code">${esc(r.fundCode)}</span>
      <span class="calibration-name">${esc(r.fundName)}</span>
      <span class="calibration-num">样本 ${r.samples}</span>
      <span class="calibration-num">偏差 ${r.bias >= 0 ? "+" : ""}${n(r.bias, 3)}pct</span>
      <span class="calibration-num calibration-sigma">波动 ${n(r.sigma, 3)}pct</span>
      <span class="grade grade-${esc((r.grade || "C").toLowerCase())}" title="${esc(r.note)}">${esc(r.grade || "C")}</span>
    </div>`).join("");
}

async function loadCalibrations(): Promise<void> {
  try {
    renderCalibrations(await API.refreshCalibrations());
  } catch (err) {
    toast(errorText(err), true);
  }
}

async function openWeekly(): Promise<void> {
  try {
    const res = await API.weekly();
    $<HTMLElement>("#weekly-text").textContent = res.report.text;
    $<HTMLDialogElement>("#weekly-dialog").showModal();
    if (!res.stored) toast("已生成本周复盘");
  } catch (err) {
    toast(errorText(err), true);
  }
}

async function regenerateWeekly(): Promise<void> {
  const btn = $<HTMLButtonElement>("#regen-weekly");
  btn.disabled = true;
  btn.textContent = "生成中…";
  try {
    const res = await API.generateWeekly();
    $<HTMLElement>("#weekly-text").textContent = res.report.text;
    toast("周报已重新生成");
  } catch (err) {
    toast(errorText(err), true);
  } finally {
    btn.disabled = false;
    btn.textContent = "重新生成";
  }
}

async function copyWeekly(): Promise<void> {
  const text = $<HTMLElement>("#weekly-text").textContent || "";
  try {
    await navigator.clipboard.writeText(text);
    toast("已复制到剪贴板");
  } catch {
    toast("复制失败，请手动选择文本", true);
  }
}

async function refreshAdvice(): Promise<void> {
  if (adviceBusy) return;
  adviceBusy = true;
  const btn = $<HTMLButtonElement>("#refresh-advice");
  btn.disabled = true;
  btn.textContent = "评估中…";
  try {
    const bundle = await API.refreshAdvice();
    renderAdvice(bundle);
    toast(bundle.advice.length ? `已生成 ${bundle.advice.length} 条建议` : "当前没有触发任何规则");
  } catch (err) {
    toast(errorText(err), true);
  } finally {
    adviceBusy = false;
    btn.disabled = false;
    btn.textContent = "重新评估";
  }
}

async function setAdviceStatus(id: number, status: string): Promise<void> {
  try {
    await API.setAdviceStatus(id, status);
    await loadAdvice();
  } catch (err) {
    toast(errorText(err), true);
  }
}

async function markAlertRead(id: number): Promise<void> {
  try {
    await API.markAlertRead(id);
    await loadAdvice();
  } catch (err) {
    toast(errorText(err), true);
  }
}

async function submitJournal(event: Event): Promise<void> {
  event.preventDefault();
  const action = $<HTMLInputElement>("#journal-action").value.trim();
  if (!action) {
    toast("先填写操作内容", true);
    return;
  }
  try {
    await API.addJournal({
      date: $<HTMLInputElement>("#journal-date").value || localDate(),
      action,
      reason: $<HTMLInputElement>("#journal-reason").value.trim(),
      expected: $<HTMLInputElement>("#journal-expected").value.trim(),
      reviewDate: $<HTMLInputElement>("#journal-review").value,
    });
    $<HTMLFormElement>("#journal-form").reset();
    $<HTMLInputElement>("#journal-date").value = localDate();
    toast("已记录，到期复盘");
    await loadAdvice();
  } catch (err) {
    toast(errorText(err), true);
  }
}

async function saveJournalReview(id: number): Promise<void> {
  const actual = document.querySelector<HTMLInputElement>(`[data-review-actual="${id}"]`)?.value.trim() || "";
  const verdict = document.querySelector<HTMLSelectElement>(`[data-review-verdict="${id}"]`)?.value || "";
  try {
    await API.updateJournalReview({ id, actual, verdict });
    toast("复盘已保存");
    await loadAdvice();
  } catch (err) {
    toast(errorText(err), true);
  }
}

function bindEvents(): void {
  document.querySelectorAll<HTMLButtonElement>(".tab").forEach((btn) =>
    btn.addEventListener("click", () => switchView(btn.dataset.view || "dashboard")),
  );

  $("#refresh").addEventListener("click", () => void refreshAll());
  $("#open-settings").addEventListener("click", () => void openSettings());
  $("#close-settings").addEventListener("click", () => $<HTMLDialogElement>("#settings-dialog").close());
  $("#cancel-settings").addEventListener("click", () => $<HTMLDialogElement>("#settings-dialog").close());
  $("#settings-form").addEventListener("submit", (e) => void saveSettings(e));
  $("#test-ai").addEventListener("click", () => void testAI());
  $("#check-update").addEventListener("click", () => void checkUpdate());
  $("#install-update").addEventListener("click", () => void installUpdate());

  $("#refresh-news").addEventListener("click", () => void refreshNews());
  $("#analyze-news").addEventListener("click", () => void analyzePendingNews());
  $("#news-fund").addEventListener("change", () => {
    newsFund = $<HTMLSelectElement>("#news-fund").value;
    void loadNews();
  });
  const newsSearch = $<HTMLInputElement>("#news-search");
  let newsTimer = 0;
  newsSearch.addEventListener("input", () => {
    window.clearTimeout(newsTimer);
    newsTimer = window.setTimeout(() => {
      newsKeyword = newsSearch.value.trim();
      void loadNews();
    }, 300);
  });
  newsSearch.addEventListener("keydown", (event) => {
    if (event.key === "Enter") {
      window.clearTimeout(newsTimer);
      newsKeyword = newsSearch.value.trim();
      void loadNews();
    }
  });
  document.querySelectorAll<HTMLButtonElement>(".news-filters .chip").forEach((chip) => {
    chip.addEventListener("click", () => {
      document.querySelectorAll(".news-filters .chip").forEach((x) => x.classList.remove("active"));
      chip.classList.add("active");
      newsFilter = chip.dataset.newsFilter || "";
      void loadNews();
    });
  });
  $("#news-list").addEventListener("click", (event) => {
    const target = event.target as HTMLElement;
    const analyze = target.closest<HTMLButtonElement>(".news-analyze");
    if (analyze?.dataset.newsId) {
      void analyzeOneNews(Number(analyze.dataset.newsId), analyze);
      return;
    }
    const fund = target.closest<HTMLButtonElement>(".news-fund-chip");
    if (fund?.dataset.newsFund) {
      void openDetail(fund.dataset.newsFund);
      return;
    }
    const link = target.closest<HTMLAnchorElement>("a[data-news-url]");
    if (link) {
      event.preventDefault();
      void Desktop.openURL(link.dataset.newsUrl || link.href).catch((err) => toast(errorText(err), true));
    }
  });

  const search = $<HTMLInputElement>("#fund-search");
  search.addEventListener("input", () => {
    selectedFund = null;
    window.clearTimeout(searchTimer);
    const keyword = search.value.trim();
    if (keyword.length === 0) {
      hideSearch();
      return;
    }
    searchTimer = window.setTimeout(() => void searchFunds(keyword), 300);
  });
  search.addEventListener("blur", () => window.setTimeout(hideSearch, 180));

  $("#search-results").addEventListener("click", (event) => {
    const target = (event.target as HTMLElement).closest<HTMLButtonElement>(".search-item");
    if (!target) return;
    selectedFund = {
      code: target.dataset.code || "",
      name: target.dataset.name || "",
      type: target.dataset.type || "",
      company: target.dataset.company || "",
    };
    search.value = selectedFund.code;
    hideSearch();
  });

  $("#add-fund").addEventListener("click", () => void addPosition());

  $("#positions-body").addEventListener("click", (event) => {
    const target = (event.target as HTMLElement).closest<HTMLElement>("tr[data-code]");
    if (target?.dataset.code) void openDetail(target.dataset.code);
  });

  $("#close-detail").addEventListener("click", closeDetail);
  $("#refresh-fund").addEventListener("click", () => {
    if (currentDetail) void refreshOne(currentDetail.position.fundCode);
  });
  $("#delete-position").addEventListener("click", () => void deletePosition());
  $("#txn-form").addEventListener("submit", (e) => void submitTxn(e));
  $("#txn-type").addEventListener("change", syncTxnFields);
  $("#txns").addEventListener("click", (event) => {
    const target = (event.target as HTMLElement).closest<HTMLButtonElement>(".txn-del");
    if (target?.dataset.id) void deleteTxn(Number(target.dataset.id));
  });

  $("#refresh-advice").addEventListener("click", () => void refreshAdvice());
  $("#open-weekly").addEventListener("click", () => void openWeekly());
  $("#close-weekly").addEventListener("click", () => $<HTMLDialogElement>("#weekly-dialog").close());
  $("#regen-weekly").addEventListener("click", () => void regenerateWeekly());
  $("#copy-weekly").addEventListener("click", () => void copyWeekly());
  $("#advice-list").addEventListener("click", (event) => {
    const el = event.target as HTMLElement;
    const action = el.closest<HTMLButtonElement>("[data-advice-id]");
    if (action?.dataset.adviceId && action.dataset.adviceStatus) {
      void setAdviceStatus(Number(action.dataset.adviceId), action.dataset.adviceStatus);
      return;
    }
    const fund = el.closest<HTMLButtonElement>("[data-fund-code]");
    if (fund?.dataset.fundCode) void openDetail(fund.dataset.fundCode);
  });
  $("#alert-list").addEventListener("click", (event) => {
    const btn = (event.target as HTMLElement).closest<HTMLButtonElement>("[data-alert-id]");
    if (btn?.dataset.alertId) void markAlertRead(Number(btn.dataset.alertId));
  });
  $("#journal-form").addEventListener("submit", (e) => void submitJournal(e));
  $("#journal-list").addEventListener("click", (event) => {
    const btn = (event.target as HTMLElement).closest<HTMLButtonElement>("[data-review-id]");
    if (btn?.dataset.reviewId) void saveJournalReview(Number(btn.dataset.reviewId));
  });

  window.addEventListener("resize", () => navChart?.resize());
  window.addEventListener("keydown", (event) => {
    if (event.key === "Escape") {
      closeDetail();
      const dialog = $<HTMLDialogElement>("#settings-dialog");
      if (dialog.open) dialog.close();
    }
  });
}

async function boot(): Promise<void> {
  bindEvents();
  syncTxnFields();
  $<HTMLInputElement>("#txn-date").value = localDate();
  $<HTMLInputElement>("#journal-date").value = localDate();
  events.openFund.on((code) => {
    void openDetail(code);
  });
  const autoStart = $<HTMLInputElement>("#autostart");
  if (has("#autostart")) {
    try {
      autoStart.checked = await Desktop.autoStart();
      autoStart.addEventListener("change", async () => {
        try {
          await Desktop.setAutoStart(autoStart.checked);
        } catch (err) {
          toast(errorText(err), true);
        }
      });
    } catch {
      // Tray/autostart is optional; the dashboard still works without it.
    }
  }
  try {
    await loadDashboard();
  } catch (err) {
    toast(errorText(err), true);
  }
}

void boot();
