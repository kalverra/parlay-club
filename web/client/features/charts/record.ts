// Record Book inline SVG chart point inspector. One delegated handler serves
// every [data-record-chart] card on /record and /record/members/{id} so
// full-page loads and HTMX swaps work without per-chart init hooks.

import type { ClientContext } from "../../core/context.ts";

export interface RecordChartState {
  activeChart: Element | null;
  activePoint: Element | null;
  activePinned: boolean;
}

export interface RecordChartRect {
  left: number;
  top: number;
  width: number;
  height: number;
  bottom: number;
}

export interface RecordChartPopoverPlacement {
  left: number;
  top: number;
}

export function createRecordChartState(): RecordChartState {
  return {
    activeChart: null,
    activePoint: null,
    activePinned: false,
  };
}

export function recordChartPopover(chart: Element | null): HTMLElement | null {
  return chart ? chart.querySelector<HTMLElement>("[data-chart-popover]") : null;
}

export function recordChartFinePointer(event: PointerEvent): boolean {
  if (event.pointerType !== "mouse") {
    return false;
  }
  if (typeof window.matchMedia !== "function") {
    return true;
  }
  return window.matchMedia("(hover: hover) and (pointer: fine)").matches;
}

export function renderRecordChartPopover(popover: Element, point: Element): void {
  const title = (point.getAttribute("data-title") || "").trim();
  const subtitle = (point.getAttribute("data-subtitle") || "").trim();
  const href = (point.getAttribute("data-href") || "").trim();

  popover.replaceChildren();

  if (title) {
    const heading = document.createElement("p");
    heading.className = "font-semibold text-ink leading-snug";
    heading.textContent = title;
    popover.appendChild(heading);
  }

  if (subtitle) {
    const detail = document.createElement("p");
    detail.className = title ? "mt-0.5 text-ink-muted leading-snug" : "text-ink-muted leading-snug";
    detail.textContent = subtitle;
    popover.appendChild(detail);
  }

  if (href && href.startsWith("/")) {
    const link = document.createElement("a");
    link.href = href;
    link.className =
      "mt-1.5 inline-flex items-center font-medium text-ink underline decoration-accent decoration-2 underline-offset-2 hover:text-ink-muted";
    link.textContent = "View \u2192";
    popover.appendChild(link);
  }
}

export function recordChartPopoverPlacement(
  chartRect: RecordChartRect,
  dotRect: RecordChartRect,
  popWidth: number,
  popHeight: number,
): RecordChartPopoverPlacement {
  const pad = 8;
  const gap = 10;

  const dotCenterX = dotRect.left - chartRect.left + dotRect.width / 2;
  const dotTop = dotRect.top - chartRect.top;
  const dotBottom = dotRect.bottom - chartRect.top;

  let left = dotCenterX - popWidth / 2;
  const maxLeft = Math.max(pad, chartRect.width - popWidth - pad);
  left = Math.max(pad, Math.min(left, maxLeft));

  let top = dotTop - popHeight - gap;
  if (top < pad) {
    top = dotBottom + gap;
  }
  const maxTop = Math.max(pad, chartRect.height - popHeight - pad);
  top = Math.max(pad, Math.min(top, maxTop));

  return { left: Math.round(left), top: Math.round(top) };
}

export function positionRecordChartPopover(chart: Element, popover: HTMLElement, point: Element): void {
  const chartRect = chart.getBoundingClientRect();
  const target = point.querySelector("circle:nth-of-type(2)") || point;
  const dotRect = target.getBoundingClientRect();
  if (!chartRect.width || !chartRect.height) {
    return;
  }

  popover.style.left = "0px";
  popover.style.top = "0px";
  const popWidth = popover.offsetWidth || 0;
  const popHeight = popover.offsetHeight || 0;
  const placement = recordChartPopoverPlacement(chartRect, dotRect, popWidth, popHeight);

  popover.style.left = `${placement.left}px`;
  popover.style.top = `${placement.top}px`;
}

export function closeRecordChartPopover(
  state: RecordChartState,
  chart: Element | null | undefined = state.activeChart,
): void {
  if (state.activePoint && (!chart || chart === state.activeChart)) {
    state.activePoint.classList.remove("is-active");
    state.activePoint.setAttribute("aria-expanded", "false");
  }
  const popover = recordChartPopover(chart);
  if (popover) {
    popover.hidden = true;
    popover.style.left = "";
    popover.style.top = "";
  }
  if (!chart || chart === state.activeChart) {
    state.activeChart = null;
    state.activePoint = null;
    state.activePinned = false;
  }
}

export function openRecordChartPoint(
  state: RecordChartState,
  chart: Element,
  point: Element,
  { pinned = false }: { pinned?: boolean } = {},
): void {
  const popover = recordChartPopover(chart);
  if (!popover || !point) {
    return;
  }
  if (state.activePoint && state.activePoint !== point) {
    state.activePoint.classList.remove("is-active");
    state.activePoint.setAttribute("aria-expanded", "false");
  }
  if (state.activeChart && state.activeChart !== chart) {
    closeRecordChartPopover(state, state.activeChart);
  }

  state.activeChart = chart;
  state.activePoint = point;
  state.activePinned = pinned;
  point.classList.add("is-active");
  point.setAttribute("aria-expanded", "true");

  renderRecordChartPopover(popover, point);
  popover.hidden = false;
  positionRecordChartPopover(chart, popover, point);
}

export function initRecordCharts(ctx: ClientContext): void {
  const state = createRecordChartState();

  document.addEventListener("click", (event) => {
    const target = event.target instanceof Element ? event.target : null;
    if (target && target.closest("[data-chart-popover]")) {
      return;
    }

    const point = target ? target.closest("[data-chart-point]") : null;
    const chart = point ? point.closest("[data-record-chart]") : null;
    if (chart && point) {
      if (state.activePoint === point && state.activePinned) {
        closeRecordChartPopover(state, chart);
      } else {
        openRecordChartPoint(state, chart, point, { pinned: true });
      }
      return;
    }

    if (state.activeChart) {
      closeRecordChartPopover(state, state.activeChart);
    }
  });

  document.addEventListener(
    "pointerenter",
    (event) => {
      if (!recordChartFinePointer(event)) {
        return;
      }
      const target = event.target instanceof Element ? event.target : null;
      const point = target ? target.closest("[data-chart-point]") : null;
      const chart = point ? point.closest("[data-record-chart]") : null;
      if (!chart || !point) {
        return;
      }
      if (state.activePoint === point && state.activePinned) {
        return;
      }
      openRecordChartPoint(state, chart, point, { pinned: false });
    },
    { capture: true },
  );

  document.addEventListener(
    "pointerleave",
    (event) => {
      if (!recordChartFinePointer(event) || !state.activeChart || state.activePinned) {
        return;
      }
      const target = event.target instanceof Element ? event.target : null;
      if (target !== state.activeChart) {
        return;
      }
      const related = event.relatedTarget instanceof Node ? event.relatedTarget : null;
      if (related && state.activeChart.contains(related)) {
        return;
      }
      closeRecordChartPopover(state, state.activeChart);
    },
    { capture: true },
  );

  document.addEventListener("focusin", (event) => {
    const target = event.target instanceof Element ? event.target : null;
    const point = target ? target.closest("[data-chart-point]") : null;
    const chart = point ? point.closest("[data-record-chart]") : null;
    if (!chart || !point) {
      return;
    }
    const keepPinned = state.activePoint === point && state.activePinned;
    openRecordChartPoint(state, chart, point, { pinned: keepPinned });
  });

  document.addEventListener("focusout", (event) => {
    if (!state.activeChart || state.activePinned) {
      return;
    }
    const related = event.relatedTarget instanceof Node ? event.relatedTarget : null;
    if (related && state.activeChart.contains(related)) {
      return;
    }
    closeRecordChartPopover(state, state.activeChart);
  });

  document.addEventListener("keydown", (event) => {
    const target = event.target instanceof Element ? event.target : null;
    if (event.key === "Escape" && state.activeChart) {
      const point = state.activePoint;
      const chart = state.activeChart;
      closeRecordChartPopover(state, chart);
      if (point && document.activeElement && chart.contains(document.activeElement)) {
        (point as HTMLElement).focus();
      }
      return;
    }

    if (event.key === "Enter" || event.key === " ") {
      const point = target ? target.closest("[data-chart-point]") : null;
      const chart = point ? point.closest("[data-record-chart]") : null;
      if (!chart || !point) {
        return;
      }
      event.preventDefault();
      if (state.activePoint === point && state.activePinned) {
        closeRecordChartPopover(state, chart);
      } else {
        openRecordChartPoint(state, chart, point, { pinned: true });
      }
    }
  });

  ctx.bus.on("htmx:beforeSwap", () => {
    if (state.activeChart) {
      closeRecordChartPopover(state, state.activeChart);
    }
  });

  window.addEventListener("resize", () => {
    if (!state.activeChart || !state.activeChart.isConnected || !state.activePoint) {
      if (state.activeChart) {
        closeRecordChartPopover(state);
      }
      return;
    }
    const popover = recordChartPopover(state.activeChart);
    if (popover && !popover.hidden) {
      positionRecordChartPopover(state.activeChart, popover, state.activePoint);
    }
  });
}
