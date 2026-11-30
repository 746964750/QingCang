import * as echarts from "echarts";
import type { NavPoint } from "./mygo";

// ECharts inside WebView2: same API as a browser. One instance per DOM node.
export function renderNavChart(el: HTMLElement, points: NavPoint[]): echarts.ECharts {
  const existing = echarts.getInstanceByDom(el);
  if (existing) existing.dispose();
  const chart = echarts.init(el, undefined, { renderer: "canvas" });
  const css = getComputedStyle(document.documentElement);
  const up = css.getPropertyValue("--up").trim() || "#d92d20";
  const muted = css.getPropertyValue("--muted").trim() || "#6b7280";
  const line = css.getPropertyValue("--line").trim() || "#e5e7eb";
  chart.setOption({
    animation: false,
    grid: { left: 48, right: 16, top: 18, bottom: 28 },
    xAxis: {
      type: "category",
      boundaryGap: false,
      data: points.map((p) => p.date),
      axisLine: { lineStyle: { color: line } },
      axisLabel: { fontSize: 10, color: muted, hideOverlap: true },
      axisTick: { show: false },
    },
    yAxis: {
      type: "value",
      scale: true,
      splitLine: { lineStyle: { color: line, type: "dashed" } },
      axisLabel: { fontSize: 10, color: muted, formatter: (v: number) => v.toFixed(3) },
    },
    tooltip: {
      trigger: "axis",
      valueFormatter: (v: unknown) => Number(v).toFixed(4),
    },
    series: [
      {
        name: "单位净值",
        type: "line",
        smooth: true,
        symbol: "none",
        data: points.map((p) => p.nav),
        lineStyle: { width: 2, color: up },
        areaStyle: { color: "rgba(217,45,32,0.08)" },
      },
    ],
  });
  return chart;
}
