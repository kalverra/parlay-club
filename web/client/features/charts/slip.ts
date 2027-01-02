// Live hit chance chart leg overlay toggles and SVG scrub readout. Tracks the
// active leg per slip in memory so 25-second HTMX live swaps keep the selected
// comparison intact.

import type { ClientContext } from "../../core/context.ts";
import { escapeAttrValue } from "../../core/dom.ts";
import { parseJSON } from "../../core/storage.ts";

export interface ScrubPoint {
  x: number;
  fullY: number;
  autoY?: number;
  probPct: number | string;
  deltaPct?: string;
  clockLabel?: string;
  timeLabel?: string;
  eventNote?: string;
}

export interface ScrubData {
  points: ScrubPoint[];
  useFullY: boolean;
  strokeClass: string;
}

export interface SlipChartState {
  activeSlipChartOverlays: Map<string, string>;
  activeScrubChart: Element | null;
  activeScrubPointerId: number | null;
  pinnedScrubChart: Element | null;
  scrubStartX: number;
  scrubMoved: boolean;
  scrubWasPinned: boolean;
}

export function createSlipChartState(): SlipChartState {
  return {
    activeSlipChartOverlays: new Map<string, string>(),
    activeScrubChart: null,
    activeScrubPointerId: null,
    pinnedScrubChart: null,
    scrubStartX: 0,
    scrubMoved: false,
    scrubWasPinned: false,
  };
}

function isInShareCard(el: Element | null): boolean {
  return Boolean(el && el.closest("[data-share-card]"));
}

function chartHasScrubPoints(chart: Element): boolean {
  if (isInShareCard(chart)) {
    return false;
  }
  if (parseScrubPoints(chart.getAttribute("data-chart-points")).length > 0) {
    return true;
  }
  for (const legGroup of chart.querySelectorAll("[data-overlay-leg][data-leg-points]")) {
    if (!legGroup.hasAttribute("hidden") && parseScrubPoints(legGroup.getAttribute("data-leg-points")).length > 0) {
      return true;
    }
  }
  return false;
}

export function setToggleButtonClasses(button: Element, pressed: boolean, isChip: boolean): void {
  if (isChip) {
    button.classList.toggle("border-accent", pressed);
    button.classList.toggle("bg-accent-soft", pressed);
    button.classList.toggle("text-surface-ink", pressed);
    button.classList.toggle("border-line-strong", !pressed);
    button.classList.toggle("bg-surface", !pressed);
    button.classList.toggle("text-surface-ink-muted", !pressed);
    return;
  }
  button.classList.toggle("border-accent", pressed);
  button.classList.toggle("bg-accent-soft", pressed);
  button.classList.toggle("border-line", !pressed);
  button.classList.toggle("bg-surface-2", !pressed);
}

export function applySlipChartOverlay(state: SlipChartState, chart: Element | null, doc: Document = document): void {
  if (!chart || isInShareCard(chart)) {
    return;
  }
  const slipID = chart.getAttribute("data-slip-chart");
  if (!slipID) {
    return;
  }

  let selectedLegID = state.activeSlipChartOverlays.get(slipID) || "";
  if (selectedLegID !== "") {
    const legMatch = chart.querySelector(`[data-overlay-leg="${escapeAttrValue(selectedLegID)}"]`);
    if (!legMatch) {
      selectedLegID = "";
      state.activeSlipChartOverlays.delete(slipID);
    }
  }

  const autoGroup = chart.querySelector('[data-chart-mode="auto"]');
  const overlayGroup = chart.querySelector('[data-chart-mode="overlay"]');
  if (autoGroup) {
    autoGroup.toggleAttribute("hidden", selectedLegID !== "");
  }
  if (overlayGroup) {
    overlayGroup.toggleAttribute("hidden", selectedLegID === "");
  }

  for (const legGroup of chart.querySelectorAll<HTMLElement>("[data-overlay-leg]")) {
    legGroup.toggleAttribute("hidden", legGroup.getAttribute("data-overlay-leg") !== selectedLegID);
  }

  const yMax = chart.querySelector("[data-chart-ymax]");
  if (yMax) {
    const autoMax = chart.getAttribute("data-auto-max") || "100";
    yMax.textContent = selectedLegID !== "" ? "0\u2013100%" : `0\u2013${autoMax}%`;
  }

  const legend = chart.querySelector("[data-chart-legend]");
  if (legend) {
    const activeLeg = selectedLegID
      ? chart.querySelector(`[data-overlay-leg="${escapeAttrValue(selectedLegID)}"]`)
      : null;
    if (activeLeg) {
      const labelEl = legend.querySelector("[data-chart-legend-label]");
      const swatchEl = legend.querySelector("[data-chart-legend-swatch]");
      const legLabel = activeLeg.getAttribute("data-leg-label") || "";
      const legChance = activeLeg.getAttribute("data-leg-chance") || "";
      const legStroke = activeLeg.getAttribute("data-leg-stroke") || "";
      if (labelEl) {
        labelEl.textContent = legChance ? `${legLabel} ${legChance}` : legLabel;
      }
      if (swatchEl) {
        swatchEl.className = `inline-block w-3 shrink-0 border-t-2 border-dashed border-current ${legStroke}`;
      }
      legend.classList.remove("hidden");
      legend.classList.add("inline-flex");
    } else {
      legend.classList.add("hidden");
      legend.classList.remove("inline-flex");
    }
  }

  if (state.pinnedScrubChart === chart) {
    state.pinnedScrubChart = null;
  }
  hideChartScrub(chart);

  const buttons = doc.querySelectorAll(`[data-chart-toggle-leg][data-chart-slip="${escapeAttrValue(slipID)}"]`);
  for (const button of buttons) {
    if (isInShareCard(button)) {
      continue;
    }
    const buttonLegID = button.getAttribute("data-chart-toggle-leg") || "";
    const pressed = buttonLegID === selectedLegID;
    button.setAttribute("aria-pressed", pressed ? "true" : "false");
    setToggleButtonClasses(button, pressed, chart.contains(button));
  }
}

export function parseScrubPoints(raw: string | null): ScrubPoint[] {
  if (!raw) {
    return [];
  }
  try {
    const parsed = parseJSON(raw);
    return Array.isArray(parsed) ? (parsed as ScrubPoint[]) : [];
  } catch {
    return [];
  }
}

export function getChartScrubPoints(state: SlipChartState, chart: Element): ScrubData {
  const slipID = chart.getAttribute("data-slip-chart") || "";
  const selectedLegID = state.activeSlipChartOverlays.get(slipID) || "";
  if (selectedLegID !== "") {
    const legGroup = chart.querySelector(`[data-overlay-leg="${escapeAttrValue(selectedLegID)}"]`);
    if (legGroup) {
      const legPoints = parseScrubPoints(legGroup.getAttribute("data-leg-points"));
      if (legPoints.length > 0) {
        return { points: legPoints, useFullY: true, strokeClass: legGroup.getAttribute("data-leg-stroke") || "" };
      }
    }
  }
  return {
    points: parseScrubPoints(chart.getAttribute("data-chart-points")),
    useFullY: selectedLegID !== "",
    strokeClass: "",
  };
}

export function findNearestScrubPoint(points: ScrubPoint[], targetX: number): ScrubPoint {
  let lo = 0;
  let hi = points.length - 1;
  while (lo < hi) {
    const mid = (lo + hi) >> 1;
    if (points[mid].x < targetX) {
      lo = mid + 1;
    } else {
      hi = mid;
    }
  }
  if (lo > 0 && Math.abs(points[lo - 1].x - targetX) <= Math.abs(points[lo].x - targetX)) {
    return points[lo - 1];
  }
  return points[lo];
}

export function clientXToChartX(svg: Element, clientX: number): number {
  const rect = svg.getBoundingClientRect();
  if (!rect || rect.width <= 0) {
    return 0;
  }
  const ratio = Math.max(0, Math.min(1, (clientX - rect.left) / rect.width));
  return ratio * 320;
}

export function formatScrubReadout(pt: ScrubPoint): string {
  const timeOrClock = pt.clockLabel || pt.timeLabel || "";
  let chance = `${pt.probPct}%`;
  if (pt.deltaPct) {
    chance += ` (${pt.deltaPct})`;
  }
  const parts = [];
  if (timeOrClock) {
    parts.push(timeOrClock);
  }
  parts.push(chance);
  if (pt.eventNote) {
    parts.push(pt.eventNote);
  }
  return parts.join(" \u00b7 ");
}

export function showChartScrub(state: SlipChartState, chart: Element | null, clientX: number): void {
  if (!chart || isInShareCard(chart)) {
    return;
  }
  const svg = chart.querySelector("svg");
  const scrubGroup = chart.querySelector("[data-chart-scrub]");
  const scrubLine = chart.querySelector("[data-chart-scrub-line]");
  const scrubDot = chart.querySelector("[data-chart-scrub-dot]");
  const readout = chart.querySelector("[data-chart-readout]");
  if (!svg || !scrubGroup || !scrubLine || !scrubDot) {
    return;
  }

  const { points, useFullY, strokeClass } = getChartScrubPoints(state, chart);
  if (!points || points.length === 0) {
    return;
  }

  const x = clientXToChartX(svg, clientX);
  const pt = findNearestScrubPoint(points, x);
  if (!pt) {
    return;
  }

  if (!scrubDot.hasAttribute("data-default-class")) {
    scrubDot.setAttribute("data-default-class", scrubDot.getAttribute("class") || "");
  }
  const defaultClass = scrubDot.getAttribute("data-default-class") || "";
  scrubDot.setAttribute("class", strokeClass || defaultClass);

  const y = useFullY ? pt.fullY : typeof pt.autoY === "number" ? pt.autoY : pt.fullY;

  const px = pt.x.toFixed(1);
  const py = y.toFixed(1);
  scrubLine.setAttribute("x1", px);
  scrubLine.setAttribute("x2", px);
  scrubDot.setAttribute("cx", px);
  scrubDot.setAttribute("cy", py);
  scrubGroup.removeAttribute("hidden");

  if (readout) {
    readout.textContent = formatScrubReadout(pt);
    readout.removeAttribute("data-scrub-empty");
  }
}

export function hideChartScrub(chart: Element | null): void {
  if (!chart) {
    return;
  }
  const scrubGroup = chart.querySelector("[data-chart-scrub]");
  if (scrubGroup) {
    scrubGroup.setAttribute("hidden", "");
  }
  const readout = chart.querySelector("[data-chart-readout]");
  if (readout) {
    readout.textContent = "";
    readout.toggleAttribute("data-scrub-empty", chartHasScrubPoints(chart));
  }
}

export function restoreSlipChartOverlays(
  state: SlipChartState,
  root: Element | Document | null,
  doc: Document = document,
): void {
  state.activeScrubChart = null;
  state.activeScrubPointerId = null;
  state.pinnedScrubChart = null;
  state.scrubWasPinned = false;
  state.scrubMoved = false;
  const scope: ParentNode = root instanceof Element || root instanceof Document ? root : doc;
  if (scope instanceof Element && scope.matches("[data-slip-chart]")) {
    applySlipChartOverlay(state, scope, doc);
  }
  for (const chart of scope.querySelectorAll<HTMLElement>("[data-slip-chart]")) {
    applySlipChartOverlay(state, chart, doc);
  }
}

export function toggleSlipChartOverlay(
  state: SlipChartState,
  slipID: string,
  legID: string,
  doc: Document = document,
): void {
  const current = state.activeSlipChartOverlays.get(slipID) || "";
  const next = legID === "" || current === legID ? "" : legID;
  if (next === "") {
    state.activeSlipChartOverlays.delete(slipID);
  } else {
    state.activeSlipChartOverlays.set(slipID, next);
  }

  for (const chart of doc.querySelectorAll(`[data-slip-chart="${escapeAttrValue(slipID)}"]`)) {
    if (isInShareCard(chart)) {
      continue;
    }
    applySlipChartOverlay(state, chart, doc);
  }
}

function clearActiveScrub(state: SlipChartState, event: PointerEvent): void {
  if (!state.activeScrubChart || event.pointerId !== state.activeScrubPointerId) {
    return;
  }
  hideChartScrub(state.activeScrubChart);
  if (state.pinnedScrubChart === state.activeScrubChart) {
    state.pinnedScrubChart = null;
  }
  state.activeScrubChart = null;
  state.activeScrubPointerId = null;
  state.scrubWasPinned = false;
  state.scrubMoved = false;
}

export function initSlipCharts(ctx: ClientContext): void {
  const state = createSlipChartState();

  document.addEventListener("pointerdown", (event) => {
    const pointerTarget = event.target instanceof Element ? event.target : null;
    const svg = pointerTarget ? pointerTarget.closest("[data-slip-chart] svg") : null;
    const chart = svg ? svg.closest("[data-slip-chart]") : null;
    if (!svg || !chart || isInShareCard(chart)) {
      if (state.pinnedScrubChart && (!pointerTarget || !state.pinnedScrubChart.contains(pointerTarget))) {
        hideChartScrub(state.pinnedScrubChart);
        state.pinnedScrubChart = null;
      }
      return;
    }
    if (state.pinnedScrubChart && state.pinnedScrubChart !== chart) {
      hideChartScrub(state.pinnedScrubChart);
      state.pinnedScrubChart = null;
    }
    state.scrubWasPinned = state.pinnedScrubChart === chart;
    state.scrubStartX = event.clientX;
    state.scrubMoved = false;
    state.activeScrubChart = chart;
    state.activeScrubPointerId = event.pointerId;
    showChartScrub(state, chart, event.clientX);
  });

  document.addEventListener("pointermove", (event) => {
    if (state.activeScrubChart && event.pointerId === state.activeScrubPointerId) {
      if (Math.abs(event.clientX - state.scrubStartX) > 4) {
        state.scrubMoved = true;
      }
      showChartScrub(state, state.activeScrubChart, event.clientX);
      return;
    }
    if (event.pointerType === "mouse" && !state.activeScrubChart) {
      const pointerTarget = event.target instanceof Element ? event.target : null;
      const svg = pointerTarget ? pointerTarget.closest("[data-slip-chart] svg") : null;
      if (svg) {
        const chart = svg.closest("[data-slip-chart]");
        if (chart && !isInShareCard(chart)) {
          showChartScrub(state, chart, event.clientX);
        }
      }
    }
  });

  document.addEventListener("pointerup", (event) => {
    if (!state.activeScrubChart || event.pointerId !== state.activeScrubPointerId) {
      return;
    }
    if (event.pointerType === "mouse") {
      clearActiveScrub(state, event);
      return;
    }
    const chart = state.activeScrubChart;
    const unpin = state.scrubWasPinned && !state.scrubMoved;
    state.activeScrubChart = null;
    state.activeScrubPointerId = null;
    state.scrubWasPinned = false;
    state.scrubMoved = false;
    if (unpin) {
      hideChartScrub(chart);
      state.pinnedScrubChart = null;
    } else {
      state.pinnedScrubChart = chart;
    }
  });
  document.addEventListener("pointercancel", (event) => clearActiveScrub(state, event));

  document.addEventListener("pointerout", (event) => {
    if (event.pointerType !== "mouse" || state.activeScrubChart) {
      return;
    }
    const pointerTarget = event.target instanceof Element ? event.target : null;
    const svg = pointerTarget ? pointerTarget.closest("[data-slip-chart] svg") : null;
    if (!svg) {
      return;
    }
    if (event.relatedTarget instanceof Node && svg.contains(event.relatedTarget)) {
      return;
    }
    const chart = svg.closest("[data-slip-chart]");
    if (chart && !isInShareCard(chart)) {
      if (state.pinnedScrubChart === chart) {
        state.pinnedScrubChart = null;
      }
      hideChartScrub(chart);
    }
  });

  document.addEventListener("click", (event) => {
    const chartTarget = event.target instanceof Element ? event.target : null;
    const toggle = chartTarget ? chartTarget.closest("[data-chart-toggle-leg][data-chart-slip]") : null;
    if (!toggle || isInShareCard(toggle)) {
      return;
    }

    const slipID = toggle.getAttribute("data-chart-slip");
    if (!slipID) {
      return;
    }
    const legID = toggle.getAttribute("data-chart-toggle-leg") || "";
    toggleSlipChartOverlay(state, slipID, legID);

    if (!toggle.closest("[data-slip-chart]")) {
      for (const mainChart of document.querySelectorAll(`[data-slip-chart="${escapeAttrValue(slipID)}"]`)) {
        if (isInShareCard(mainChart)) {
          continue;
        }
        const rect = mainChart.getBoundingClientRect();
        if ((rect.top < 48 || rect.bottom > window.innerHeight) && typeof mainChart.scrollIntoView === "function") {
          mainChart.scrollIntoView({ behavior: "smooth", block: "nearest" });
        }
        break;
      }
    }
  });

  ctx.bus.on("htmx:afterSwap", () => {
    restoreSlipChartOverlays(state, document);
  });
}
