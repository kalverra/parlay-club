// Research chart interactions: bar tap/hover column highlights, team form
// detail strips, correlated-stat SVG overlays on the player Game Log, and the
// team page Margin/Total and EPA Matchup/Overall switches. Delegated listeners
// keep HTMX market/window swaps interactive without per-chart init hooks.

import type { ClientContext } from "../../core/context.ts";
import { datasetIs, setDatasetString, swappedRoot } from "../../core/dom.ts";

export interface ResearchChartState {
  activeResearchBar: Element | null;
  activeResearchBarPinned: boolean;
  researchBarLeaveTimer: number | null;
}

export function createResearchChartState(): ResearchChartState {
  return {
    activeResearchBar: null,
    activeResearchBarPinned: false,
    researchBarLeaveTimer: null,
  };
}

export function researchBarFinePointer(event: PointerEvent): boolean {
  if (event.pointerType !== "mouse") {
    return false;
  }
  if (typeof window.matchMedia !== "function") {
    return true;
  }
  return window.matchMedia("(hover: hover) and (pointer: fine)").matches;
}

export function researchBarChips(bar: Element): string[] {
  const chips: string[] = [];
  const add = (text: string | null | undefined) => {
    const trimmed = (text || "").trim();
    if (trimmed && !chips.includes(trimmed)) {
      chips.push(trimmed);
    }
  };
  add(bar.getAttribute("data-bar-opponent"));
  add(bar.getAttribute("data-bar-def-overall"));
  add(bar.getAttribute("data-bar-def-pos"));
  add(bar.getAttribute("data-bar-weather"));
  add(bar.getAttribute("data-bar-meta"));
  add(bar.getAttribute("data-bar-own-line"));
  for (const value of bar.querySelectorAll<HTMLElement>("[data-bar-correlated]")) {
    const label = value.getAttribute("data-bar-correlated-label") || "";
    const display = (value.textContent || "").trim();
    if (display) {
      add(label ? `${label} ${display}` : display);
    }
  }
  return chips;
}

function resetResearchBarStrip(strip: HTMLElement | null): void {
  if (!strip) {
    return;
  }
  strip.replaceChildren();
  const emptyAttr = strip.getAttribute("data-bar-detail-empty");
  const emptyText = emptyAttr === null ? "Hover or tap a game bar to inspect" : emptyAttr;
  strip.classList.remove("border-accent/50", "bg-accent-soft", "text-ink");
  strip.classList.add("border-line", "bg-surface", "text-ink-subtle");
  if (!emptyText) {
    strip.hidden = true;
    return;
  }
  strip.hidden = false;
  const placeholder = document.createElement("span");
  placeholder.textContent = emptyText;
  strip.appendChild(placeholder);
}

function renderResearchBarStrip(scope: Element | null, bar: Element | null): void {
  const strip = scope ? scope.querySelector<HTMLElement>("[data-bar-detail-strip]") : null;
  if (!strip || !bar) {
    return;
  }
  const title = (bar.getAttribute("data-bar-title") || "").trim();
  const chips = researchBarChips(bar).filter((chip) => !title.includes(chip));
  if (!title && chips.length === 0) {
    resetResearchBarStrip(strip);
    return;
  }
  strip.hidden = false;
  strip.replaceChildren();
  if (title) {
    const heading = document.createElement("span");
    heading.className = "w-full font-semibold text-ink";
    heading.textContent = title;
    strip.appendChild(heading);
  }
  for (const chip of chips) {
    const item = document.createElement("span");
    item.className = "rounded border border-line bg-surface px-1.5 py-0.5";
    item.textContent = chip;
    strip.appendChild(item);
  }
  strip.classList.remove("border-line", "bg-surface", "text-ink-subtle");
  strip.classList.add("border-accent/50", "bg-accent-soft", "text-ink");
}

function setResearchBarActive(bar: Element | null, active: boolean): void {
  if (!bar) {
    return;
  }
  bar.classList.toggle("is-active", active);
  bar.setAttribute("aria-expanded", active ? "true" : "false");
  const scope = bar.closest("[data-bar-group]") || bar.closest("[data-bar-detail-scope]");
  if (!scope) {
    return;
  }
  const bars = Array.from(scope.querySelectorAll("[data-bar-inspect]"));
  const index = bars.indexOf(bar);
  if (index < 0) {
    return;
  }
  for (const row of scope.querySelectorAll<HTMLElement>("[data-chart-cols]")) {
    if (row.hasAttribute("data-player-chart-plot")) {
      continue;
    }
    const cell = row.children[index];
    if (cell) {
      cell.classList.toggle("is-bar-highlight", active);
    }
  }
}

export function cancelResearchBarLeave(state: ResearchChartState): void {
  if (state.researchBarLeaveTimer !== null) {
    window.clearTimeout(state.researchBarLeaveTimer);
    state.researchBarLeaveTimer = null;
  }
}

export function closeResearchBar(
  state: ResearchChartState,
  bar: Element | null | undefined = state.activeResearchBar,
): void {
  cancelResearchBarLeave(state);
  if (!bar) {
    state.activeResearchBar = null;
    state.activeResearchBarPinned = false;
    return;
  }
  const scope = bar.closest("[data-bar-detail-scope]");
  setResearchBarActive(bar, false);
  if (scope) {
    resetResearchBarStrip(scope.querySelector("[data-bar-detail-strip]"));
  }
  if (state.activeResearchBar === bar) {
    state.activeResearchBar = null;
    state.activeResearchBarPinned = false;
  }
}

export function openResearchBar(
  state: ResearchChartState,
  bar: Element | null,
  { pinned = false }: { pinned?: boolean } = {},
): void {
  cancelResearchBarLeave(state);
  const scope = bar ? bar.closest("[data-bar-detail-scope]") : null;
  if (!scope) {
    return;
  }
  if (state.activeResearchBar && state.activeResearchBar !== bar) {
    const prevScope = state.activeResearchBar.closest("[data-bar-detail-scope]");
    setResearchBarActive(state.activeResearchBar, false);
    if (prevScope && prevScope !== scope) {
      resetResearchBarStrip(prevScope.querySelector("[data-bar-detail-strip]"));
    }
  }
  state.activeResearchBar = bar;
  state.activeResearchBarPinned = pinned;
  setResearchBarActive(bar, true);
  renderResearchBarStrip(scope, bar);
}

export function applyResearchOverlay(chart: Element | null, key: string): void {
  if (!chart) {
    return;
  }
  for (const group of chart.querySelectorAll<HTMLElement>("[data-overlay-series]")) {
    const show = key !== "" && group.getAttribute("data-overlay-series") === key;
    group.toggleAttribute("hidden", !show);
  }
  for (const toggle of chart.querySelectorAll<HTMLElement>("[data-overlay-toggle]")) {
    const pressed = key !== "" && toggle.getAttribute("data-overlay-toggle") === key;
    toggle.setAttribute("aria-pressed", pressed ? "true" : "false");
  }
  chart.setAttribute("data-active-overlay", key);
}

export function applyTeamFormMode(chart: Element | null, mode: string): void {
  if (!chart) {
    return;
  }
  const panels = Array.from(chart.querySelectorAll<HTMLElement>("[data-team-form-panel]"));
  if (panels.length === 0) {
    return;
  }
  let active = mode;
  if (!panels.some((panel) => panel.getAttribute("data-team-form-panel") === active)) {
    active = panels[0].getAttribute("data-team-form-panel") || "margin";
  }
  for (const panel of panels) {
    const show = panel.getAttribute("data-team-form-panel") === active;
    panel.hidden = !show;
    panel.classList.toggle("hidden", !show);
  }
  for (const toggle of chart.querySelectorAll<HTMLElement>("[data-team-form-toggle]")) {
    const pressed = toggle.getAttribute("data-team-form-toggle") === active;
    toggle.setAttribute("aria-pressed", pressed ? "true" : "false");
  }
  chart.setAttribute("data-active-mode", active);
}

export function applyEPAView(card: Element | null, view: string): void {
  if (!card) {
    return;
  }
  const panels = Array.from(card.querySelectorAll<HTMLElement>("[data-epa-view-panel]"));
  if (panels.length === 0) {
    return;
  }
  let active = view;
  if (!panels.some((panel) => panel.getAttribute("data-epa-view-panel") === active)) {
    active = panels[0].getAttribute("data-epa-view-panel") || "matchup";
  }
  for (const panel of panels) {
    const show = panel.getAttribute("data-epa-view-panel") === active;
    panel.hidden = !show;
    panel.classList.toggle("hidden", !show);
  }
  for (const toggle of card.querySelectorAll<HTMLElement>("[data-epa-view-toggle]")) {
    const pressed = toggle.getAttribute("data-epa-view-toggle") === active;
    toggle.setAttribute("aria-pressed", pressed ? "true" : "false");
  }
  card.setAttribute("data-epa-view", active);
}

export function initPlayerChartScroll(root: ParentNode | null): void {
  const scope: ParentNode = root instanceof Element || root instanceof Document ? root : document;
  const charts: HTMLElement[] = [];
  if (scope instanceof HTMLElement && scope.matches("[data-player-chart-scroll]")) {
    charts.push(scope);
  }
  if (scope.querySelectorAll) {
    charts.push(...scope.querySelectorAll<HTMLElement>("[data-player-chart-scroll]"));
  }
  for (const chart of charts) {
    if (!chart || datasetIs(chart, "scrollReady", "true")) {
      continue;
    }
    setDatasetString(chart, "scrollReady", "true");
    // Open on the most recent games so L5/L10/Season line up on the right
    // when a narrow screen still needs horizontal scrolling.
    chart.scrollLeft = chart.scrollWidth;
  }
}

export function initResearchCharts(root: Element | Document | null): void {
  const scope: ParentNode = root instanceof Element || root instanceof Document ? root : document;
  initPlayerChartScroll(scope);
  const teamCharts: HTMLElement[] = [];
  if (scope instanceof HTMLElement && scope.matches("[data-team-form-chart]")) {
    teamCharts.push(scope);
  }
  if (scope.querySelectorAll) {
    teamCharts.push(...scope.querySelectorAll<HTMLElement>("[data-team-form-chart]"));
  }
  for (const chart of teamCharts) {
    if (datasetIs(chart, "researchReady", "true")) {
      continue;
    }
    setDatasetString(chart, "researchReady", "true");
    applyTeamFormMode(chart, chart.getAttribute("data-default-mode") || "margin");
  }

  const epaCards: HTMLElement[] = [];
  if (scope instanceof HTMLElement && scope.matches("[data-epa-card]")) {
    epaCards.push(scope);
  }
  if (scope.querySelectorAll) {
    epaCards.push(...scope.querySelectorAll<HTMLElement>("[data-epa-card]"));
  }
  for (const card of epaCards) {
    if (datasetIs(card, "researchReady", "true")) {
      continue;
    }
    setDatasetString(card, "researchReady", "true");
    applyEPAView(card, "matchup");
  }

  const overlayCharts: HTMLElement[] = [];
  if (scope instanceof HTMLElement && scope.matches("[data-player-chart-card]")) {
    overlayCharts.push(scope);
  }
  if (scope.querySelectorAll) {
    overlayCharts.push(...scope.querySelectorAll<HTMLElement>("[data-player-chart-card]"));
  }
  const seen = new Set<Element>();
  for (const chart of overlayCharts) {
    if (!chart || seen.has(chart) || !chart.querySelector("[data-overlay-series]")) {
      continue;
    }
    seen.add(chart);
    applyResearchOverlay(chart, chart.getAttribute("data-active-overlay") || "");
  }
}

export function initResearch(ctx: ClientContext): void {
  const state = createResearchChartState();

  if (document.readyState === "loading") {
    document.addEventListener("DOMContentLoaded", () => {
      initResearchCharts(document);
    });
  } else {
    initResearchCharts(document);
  }

  document.addEventListener("click", (event) => {
    const target = event.target instanceof Element ? event.target : null;
    if (!target) {
      return;
    }

    const bar = target.closest("[data-bar-inspect]");
    if (bar) {
      if (state.activeResearchBar === bar && state.activeResearchBarPinned) {
        closeResearchBar(state, bar);
      } else {
        openResearchBar(state, bar, { pinned: true });
      }
      return;
    }

    const overlayToggle = target.closest<HTMLElement>("[data-overlay-toggle]");
    if (overlayToggle && !(overlayToggle as HTMLButtonElement).disabled) {
      const chart = overlayToggle.closest("[data-player-chart-card]");
      if (chart) {
        const key = overlayToggle.getAttribute("data-overlay-toggle") || "";
        const current = chart.getAttribute("data-active-overlay") || "";
        applyResearchOverlay(chart, current === key ? "" : key);
      }
      if (state.activeResearchBar) {
        closeResearchBar(state, state.activeResearchBar);
      }
      return;
    }

    const teamToggle = target.closest("[data-team-form-toggle]");
    if (teamToggle) {
      const chart = teamToggle.closest("[data-team-form-chart]");
      const mode = teamToggle.getAttribute("data-team-form-toggle") || "";
      if (chart) {
        applyTeamFormMode(chart, mode);
      }
      if (state.activeResearchBar) {
        closeResearchBar(state, state.activeResearchBar);
      }
      return;
    }

    const epaToggle = target.closest("[data-epa-view-toggle]");
    if (epaToggle) {
      const card = epaToggle.closest("[data-epa-card]");
      const view = epaToggle.getAttribute("data-epa-view-toggle") || "";
      if (card) {
        applyEPAView(card, view);
      }
      return;
    }

    if (state.activeResearchBar && !target.closest("[data-bar-detail-strip]")) {
      closeResearchBar(state, state.activeResearchBar);
    }
  });

  document.addEventListener(
    "pointerenter",
    (event) => {
      if (!researchBarFinePointer(event)) {
        return;
      }
      const target = event.target instanceof Element ? event.target : null;
      if (target && target.closest("[data-bar-detail-strip]")) {
        cancelResearchBarLeave(state);
        return;
      }
      const bar = target ? target.closest("[data-bar-inspect]") : null;
      if (!bar) {
        return;
      }
      if (state.activeResearchBar === bar && state.activeResearchBarPinned) {
        return;
      }
      openResearchBar(state, bar, { pinned: false });
    },
    { capture: true },
  );

  document.addEventListener(
    "pointerleave",
    (event) => {
      if (!researchBarFinePointer(event) || !state.activeResearchBar || state.activeResearchBarPinned) {
        return;
      }
      const target = event.target instanceof Element ? event.target : null;
      const scope = target ? target.closest("[data-bar-detail-scope]") : null;
      if (!scope || !scope.contains(state.activeResearchBar)) {
        return;
      }
      const related = event.relatedTarget instanceof Node ? event.relatedTarget : null;
      if (related && scope.contains(related)) {
        return;
      }
      cancelResearchBarLeave(state);
      const barToClose = state.activeResearchBar;
      state.researchBarLeaveTimer = window.setTimeout(() => {
        state.researchBarLeaveTimer = null;
        if (state.activeResearchBar === barToClose && !state.activeResearchBarPinned) {
          closeResearchBar(state, barToClose);
        }
      }, 150);
    },
    { capture: true },
  );

  document.addEventListener("focusin", (event) => {
    const target = event.target instanceof Element ? event.target : null;
    const bar = target ? target.closest("[data-bar-inspect]") : null;
    if (!bar) {
      return;
    }
    if (state.activeResearchBar === bar && state.activeResearchBarPinned) {
      return;
    }
    openResearchBar(state, bar, { pinned: false });
  });

  document.addEventListener("focusout", (event) => {
    if (!state.activeResearchBar || state.activeResearchBarPinned) {
      return;
    }
    const related = event.relatedTarget instanceof Node ? event.relatedTarget : null;
    const scope = state.activeResearchBar.closest("[data-bar-detail-scope]");
    if (related && scope && scope.contains(related)) {
      return;
    }
    closeResearchBar(state, state.activeResearchBar);
  });

  document.addEventListener("keydown", (event) => {
    if (event.key !== "Escape" || !state.activeResearchBar) {
      return;
    }
    const bar = state.activeResearchBar;
    (bar as HTMLElement).focus();
    closeResearchBar(state, bar);
  });

  ctx.bus.on("htmx:beforeSwap", () => {
    if (state.activeResearchBar) {
      closeResearchBar(state, state.activeResearchBar);
    }
  });
  ctx.bus.on("htmx:afterSwap", (event) => {
    initResearchCharts(swappedRoot(event));
  });
}
