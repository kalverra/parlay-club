// Reserve room for the fixed phone dock on pick pages and pulse it when the
// picked count changes. The bar grows with its tile rows, so measure the
// rendered bar instead of trusting one fixed height; #content reads
// --dock-reserve and carries a two-row fallback until this runs.

import type { ClientContext } from "../core/context.ts";
import { swappedRoot } from "../core/dom.ts";
import { triggerConfirmPulse } from "../core/pulse.ts";

export interface DockState {
  observer: ResizeObserver | null;
  observedBar: Element | null;
  observedTabBar: Element | null;
  lastPickedCount: number | null;
}

export type RootFontSizeReader = (element: Element) => string;

export function createDockState(): DockState {
  return {
    observer: null,
    observedBar: null,
    observedTabBar: null,
    lastPickedCount: null,
  };
}

export function dockReservePixels(barHeight: number, tabHeight: number, rootFontSize: number): number {
  return Math.ceil(barHeight + tabHeight + rootFontSize);
}

export function measureDockReserve(
  doc: Document = document,
  readRootFontSize: RootFontSizeReader = (element) => getComputedStyle(element).fontSize,
): void {
  const dock = doc.querySelector(".ui-pick-dock");
  if (!dock) {
    doc.documentElement.style.removeProperty("--dock-reserve");
    return;
  }
  const bar = dock.querySelector(".ui-dock-bar") || dock;
  const barHeight = bar.getBoundingClientRect().height;
  if (!(barHeight > 0)) {
    return;
  }
  const tabBar = doc.querySelector("nav.ui-tab-bar");
  const tabHeight = tabBar ? tabBar.getBoundingClientRect().height : 0;
  const rootFontSize = Number.parseFloat(readRootFontSize(doc.documentElement)) || 16;
  doc.documentElement.style.setProperty("--dock-reserve", `${dockReservePixels(barHeight, tabHeight, rootFontSize)}px`);
}

export function observeDockReserve(state: DockState, doc: Document = document): void {
  if (!state.observer && typeof ResizeObserver !== "undefined") {
    state.observer = new ResizeObserver(() => measureDockReserve(doc));
  }
  const dock = doc.querySelector(".ui-pick-dock");
  const bar = dock ? dock.querySelector(".ui-dock-bar") || dock : null;
  const tabBar = doc.querySelector("nav.ui-tab-bar");
  if (state.observer && bar !== state.observedBar) {
    if (state.observedBar) {
      state.observer.unobserve(state.observedBar);
    }
    state.observedBar = bar;
    if (bar) {
      state.observer.observe(bar);
    }
  }
  if (state.observer && tabBar !== state.observedTabBar) {
    if (state.observedTabBar) {
      state.observer.unobserve(state.observedTabBar);
    }
    state.observedTabBar = tabBar;
    if (tabBar) {
      state.observer.observe(tabBar);
    }
  }
  measureDockReserve(doc);
}

export function syncPickDockPulse(state: DockState, root: Element | Document, doc: Document = document): void {
  const dock = root instanceof Element && root.id === "pick-dock" ? root : doc.getElementById("pick-dock");
  if (!dock) {
    state.lastPickedCount = null;
    return;
  }
  const raw = dock.getAttribute("data-dock-picked");
  const picked = raw === null ? Number.NaN : Number.parseInt(raw, 10);
  if (!Number.isFinite(picked)) {
    state.lastPickedCount = null;
    return;
  }
  if (state.lastPickedCount !== null && picked !== state.lastPickedCount) {
    triggerConfirmPulse(dock);
  }
  state.lastPickedCount = picked;
}

export function initDock(ctx: ClientContext): void {
  const state = createDockState();

  window.addEventListener("resize", () => {
    observeDockReserve(state);
  });

  const start = () => {
    syncPickDockPulse(state, document);
    observeDockReserve(state);
  };
  if (document.readyState === "loading") {
    document.addEventListener("DOMContentLoaded", start);
  } else {
    start();
  }

  ctx.bus.on("htmx:afterSwap", (event) => {
    syncPickDockPulse(state, swappedRoot(event));
    observeDockReserve(state);
  });

  ctx.bus.on("htmx:oobAfterSwap", (event) => {
    syncPickDockPulse(state, swappedRoot(event));
    observeDockReserve(state);
  });
}
