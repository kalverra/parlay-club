// The pick slate and game detail each scroll on their own on desktop, and the
// window scrolls on mobile. Save pane and window scroll positions and open
// detail disclosures before an HTMX swap so background board-updated refreshes
// do not snap the user to the top.

import type { ClientContext } from "../core/context.ts";

export interface ScrollPaneState {
  top: number;
  game: string;
}

export interface ScrollState {
  panes: Map<string, ScrollPaneState>;
  windowScroll: { x: number; y: number } | null;
  detailGame: string | null;
  detailOpenKeys: Set<string>;
}

export interface ScrollWindow {
  scrollX: number;
  scrollY: number;
  scrollTo(x: number, y: number): void;
}

export function createScrollState(): ScrollState {
  return {
    panes: new Map(),
    windowScroll: null,
    detailGame: null,
    detailOpenKeys: new Set(),
  };
}

export function snapshotScrollState(
  state: ScrollState,
  target: Element | null,
  doc: Document = document,
  win: ScrollWindow = window,
): void {
  state.panes = new Map();
  for (const pane of doc.querySelectorAll<HTMLElement>("[data-keep-scroll]")) {
    if (pane.id) {
      state.panes.set(pane.id, {
        top: pane.scrollTop,
        game: pane.getAttribute("data-game") || "",
      });
    }
  }

  if (target && (target.id === "pick-slate" || target.id === "pick-detail")) {
    state.windowScroll = { x: win.scrollX, y: win.scrollY };
  } else {
    state.windowScroll = null;
  }
}

export function restoreScrollState(
  state: ScrollState,
  target: Element | null,
  doc: Document = document,
  win: ScrollWindow = window,
): void {
  for (const pane of doc.querySelectorAll<HTMLElement>("[data-keep-scroll]")) {
    const saved = pane.id ? state.panes.get(pane.id) : null;
    if (!saved) {
      continue;
    }
    if (pane.id === "pick-detail") {
      const gameID = pane.getAttribute("data-game") || "";
      if (gameID === "" || gameID !== saved.game) {
        continue;
      }
    }
    pane.scrollTop = saved.top;
  }
  state.panes.clear();

  if (state.windowScroll !== null && target && (target.id === "pick-slate" || target.id === "pick-detail")) {
    win.scrollTo(state.windowScroll.x, state.windowScroll.y);
  }
  state.windowScroll = null;
}

export function snapshotPickDetailOpenState(
  state: ScrollState,
  target: Element | null,
  doc: Document = document,
): void {
  const detail = doc.getElementById("pick-detail");
  if (!detail || !target || (target.id !== "pick-detail" && !target.contains(detail))) {
    state.detailGame = null;
    state.detailOpenKeys = new Set();
    return;
  }

  state.detailGame = detail.getAttribute("data-game") || "";
  state.detailOpenKeys = new Set(
    Array.from(detail.querySelectorAll("details[data-keep-open][open]"))
      .map((section) => section.getAttribute("data-keep-open"))
      .filter((key): key is string => Boolean(key)),
  );
}

export function restorePickDetailOpenState(state: ScrollState, doc: Document = document): void {
  const detail = doc.getElementById("pick-detail");
  if (detail && state.detailOpenKeys.size > 0) {
    const gameID = detail.getAttribute("data-game") || "";
    if (gameID !== "" && gameID === state.detailGame) {
      for (const section of detail.querySelectorAll<HTMLElement>("details[data-keep-open]")) {
        const key = section.getAttribute("data-keep-open");
        if (key && state.detailOpenKeys.has(key)) {
          section.setAttribute("open", "");
        }
      }
    }
  }
  state.detailGame = null;
  state.detailOpenKeys = new Set();
}

export function initScrollState(ctx: ClientContext): void {
  const state = createScrollState();

  ctx.bus.on("htmx:beforeSwap", (_event, detail) => {
    const target = detail.target || null;
    snapshotScrollState(state, target);
    snapshotPickDetailOpenState(state, target);
  });

  ctx.bus.on("htmx:afterSwap", (_event, detail) => {
    const target = detail.target || null;
    restoreScrollState(state, target);
    restorePickDetailOpenState(state);
  });
}
