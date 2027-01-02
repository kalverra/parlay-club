// Reserve room for the fixed phone dock on pick pages, manage its full/slim
// state in sessionStorage keyed by slip ID, and pulse it when the picked count
// changes. The dock grows with its tile rows and grabber band, so measure the
// rendered .ui-pick-dock root instead of trusting one fixed height; #content
// reads --dock-reserve and carries a two-row fallback until this runs.

import type { ClientContext } from "../core/context.ts";
import { swappedRoot } from "../core/dom.ts";
import { triggerConfirmPulse } from "../core/pulse.ts";
import { readSessionString, removeSessionString, writeSessionString } from "../core/storage.ts";
import type { StorageLike } from "../core/storage.ts";

const dockSeenStoragePrefix = "pc_dock_seen_";
export const DOCK_QUIET_MS = 8000;
export const DOCK_STRIP_DRAG_PX = 8;

export function shouldSuppressDockStripClick(startX: number | null, endX: number): boolean {
  return startX !== null && Math.abs(endX - startX) > DOCK_STRIP_DRAG_PX;
}

export type DockDisplayState = "full" | "slim";

export interface DockState {
  observer: ResizeObserver | null;
  observedDock: Element | null;
  observedTabBar: Element | null;
  lastPickedCount: number | null;
  quietTimer: ReturnType<typeof setTimeout> | null;
  quietSlipId: string | null;
  quietSig: string | null;
}

export type RootFontSizeReader = (element: Element) => string;

export function dockSeenStorageKey(slipId: string): string {
  return `${dockSeenStoragePrefix}${slipId}`;
}

export function readDockSeen(slipId: string, storage?: StorageLike | null): string | null {
  if (!slipId) {
    return null;
  }
  return readSessionString(dockSeenStorageKey(slipId), null, storage);
}

export function writeDockSeen(slipId: string, sig: string, storage?: StorageLike | null): void {
  if (!slipId) {
    return;
  }
  writeSessionString(dockSeenStorageKey(slipId), sig, storage);
}

export function clearDockSeen(slipId: string, storage?: StorageLike | null): void {
  if (!slipId) {
    return;
  }
  removeSessionString(dockSeenStorageKey(slipId), storage);
}

export function createDockState(): DockState {
  return {
    observer: null,
    observedDock: null,
    observedTabBar: null,
    lastPickedCount: null,
    quietTimer: null,
    quietSlipId: null,
    quietSig: null,
  };
}

export function dockReservePixels(dockHeight: number, tabHeight: number, rootFontSize: number): number {
  return Math.ceil(dockHeight + tabHeight + rootFontSize);
}

export function syncDockTilesOverflow(doc: Document = document): void {
  const dock = doc.getElementById("pick-dock");
  if (!dock || typeof dock.querySelector !== "function") {
    return;
  }
  const tiles = dock.querySelector(".ui-dock-tiles");
  if (!tiles) {
    return;
  }
  if (typeof tiles.scrollWidth === "number" && typeof tiles.clientWidth === "number") {
    if (tiles.scrollWidth > tiles.clientWidth + 1) {
      tiles.setAttribute("data-dock-tiles-overflow", "1");
    } else if (typeof tiles.removeAttribute === "function") {
      tiles.removeAttribute("data-dock-tiles-overflow");
    }
  }
}

export function measureDockReserve(
  doc: Document = document,
  readRootFontSize: RootFontSizeReader = (element) => getComputedStyle(element).fontSize,
): void {
  syncDockTilesOverflow(doc);
  const dock = doc.querySelector(".ui-pick-dock");
  if (!dock) {
    doc.documentElement.style.removeProperty("--dock-reserve");
    return;
  }
  const dockHeight = dock.getBoundingClientRect().height;
  if (!(dockHeight > 0)) {
    return;
  }
  const tabBar = doc.querySelector("nav.ui-tab-bar");
  const tabHeight = tabBar ? tabBar.getBoundingClientRect().height : 0;
  const rootFontSize = Number.parseFloat(readRootFontSize(doc.documentElement)) || 16;
  doc.documentElement.style.setProperty(
    "--dock-reserve",
    `${dockReservePixels(dockHeight, tabHeight, rootFontSize)}px`,
  );
}

export function observeDockReserve(state: DockState, doc: Document = document): void {
  if (!state.observer && typeof ResizeObserver !== "undefined") {
    state.observer = new ResizeObserver(() => measureDockReserve(doc));
  }
  const dock = doc.querySelector(".ui-pick-dock");
  const tabBar = doc.querySelector("nav.ui-tab-bar");
  if (state.observer && dock !== state.observedDock) {
    if (state.observedDock) {
      state.observer.unobserve(state.observedDock);
    }
    state.observedDock = dock;
    if (dock) {
      state.observer.observe(dock);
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

function findDock(root: Element | Document, doc: Document): Element | null {
  return root instanceof Element && root.id === "pick-dock" ? root : doc.getElementById("pick-dock");
}

function syncDockToggleAria(dock: Element, next: DockDisplayState): void {
  const toggle = dock.querySelector("[data-dock-toggle]");
  if (!toggle) {
    return;
  }
  toggle.setAttribute("aria-expanded", next === "full" ? "true" : "false");
  toggle.setAttribute("aria-label", next === "full" ? "Collapse picks dock" : "Expand picks dock");
}

export function clearDockQuietTimer(state: DockState): void {
  if (state.quietTimer !== null) {
    clearTimeout(state.quietTimer);
    state.quietTimer = null;
  }
  state.quietSlipId = null;
  state.quietSig = null;
}

export function scheduleDockQuietSlim(
  state: DockState,
  dock: Element,
  doc: Document = document,
  storage?: StorageLike | null,
): void {
  const slipId = dock.getAttribute("data-slip-id") || "";
  const sig = dock.getAttribute("data-dock-sig") ?? "";
  if (!slipId) {
    clearDockQuietTimer(state);
    return;
  }
  if (state.quietTimer !== null && state.quietSlipId === slipId && state.quietSig === sig) {
    return;
  }
  clearDockQuietTimer(state);
  state.quietSlipId = slipId;
  state.quietSig = sig;
  state.quietTimer = setTimeout(() => {
    state.quietTimer = null;
    state.quietSlipId = null;
    state.quietSig = null;
    const current = doc.getElementById("pick-dock");
    if (!current) {
      return;
    }
    if ((current.getAttribute("data-slip-id") || "") !== slipId) {
      return;
    }
    if ((current.getAttribute("data-dock-sig") ?? "") !== sig) {
      return;
    }
    writeDockSeen(slipId, sig, storage);
    current.setAttribute("data-dock-state", "slim");
    syncDockToggleAria(current, "slim");
    observeDockReserve(state, doc);
  }, DOCK_QUIET_MS);
}

export function applyDockState(
  state: DockState,
  root: Element | Document,
  doc: Document = document,
  storage?: StorageLike | null,
): void {
  const dock = findDock(root, doc);
  if (!dock) {
    clearDockQuietTimer(state);
    observeDockReserve(state, doc);
    return;
  }
  const slipId = dock.getAttribute("data-slip-id") || "";
  if (!slipId) {
    clearDockQuietTimer(state);
    observeDockReserve(state, doc);
    return;
  }
  const sig = dock.getAttribute("data-dock-sig") ?? "";
  const seen = readDockSeen(slipId, storage);
  const next: DockDisplayState = seen !== null && sig === seen ? "slim" : "full";
  dock.setAttribute("data-dock-state", next);
  syncDockToggleAria(dock, next);
  if (next === "slim") {
    clearDockQuietTimer(state);
  } else {
    scheduleDockQuietSlim(state, dock, doc, storage);
  }
  observeDockReserve(state, doc);
}

export function markDockSeen(state: DockState, doc: Document = document, storage?: StorageLike | null): void {
  const dock = doc.getElementById("pick-dock");
  if (!dock) {
    return;
  }
  const slipId = dock.getAttribute("data-slip-id") || "";
  if (!slipId) {
    return;
  }
  const sig = dock.getAttribute("data-dock-sig") ?? "";
  writeDockSeen(slipId, sig, storage);
  clearDockQuietTimer(state);
  dock.setAttribute("data-dock-state", "slim");
  syncDockToggleAria(dock, "slim");
  observeDockReserve(state, doc);
}

export function toggleDockState(state: DockState, doc: Document = document, storage?: StorageLike | null): void {
  const dock = doc.getElementById("pick-dock");
  if (!dock) {
    return;
  }
  const slipId = dock.getAttribute("data-slip-id") || "";
  const sig = dock.getAttribute("data-dock-sig") ?? "";
  const current = dock.getAttribute("data-dock-state") === "slim" ? "slim" : "full";
  if (current === "slim") {
    clearDockSeen(slipId, storage);
    dock.setAttribute("data-dock-state", "full");
    syncDockToggleAria(dock, "full");
    scheduleDockQuietSlim(state, dock, doc, storage);
  } else {
    writeDockSeen(slipId, sig, storage);
    clearDockQuietTimer(state);
    dock.setAttribute("data-dock-state", "slim");
    syncDockToggleAria(dock, "slim");
  }
  observeDockReserve(state, doc);
}

export function syncPickDockPulse(state: DockState, root: Element | Document, doc: Document = document): void {
  const dock = findDock(root, doc);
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
  let stripDragStartX: number | null = null;
  let suppressNextDockClick = false;

  window.addEventListener("resize", () => {
    observeDockReserve(state);
  });

  document.addEventListener("pointerdown", (event) => {
    const target = event.target instanceof Element ? event.target : null;
    stripDragStartX = target && target.closest(".ui-dock-tiles") ? event.clientX : null;
    suppressNextDockClick = false;
  });

  document.addEventListener("pointermove", (event) => {
    if (stripDragStartX !== null && shouldSuppressDockStripClick(stripDragStartX, event.clientX)) {
      suppressNextDockClick = true;
    }
  });

  document.addEventListener("pointerup", (event) => {
    if (shouldSuppressDockStripClick(stripDragStartX, event.clientX)) {
      suppressNextDockClick = true;
    }
    stripDragStartX = null;
  });

  document.addEventListener("pointercancel", () => {
    stripDragStartX = null;
    suppressNextDockClick = false;
  });

  document.addEventListener(
    "click",
    (event) => {
      const target = event.target instanceof Element ? event.target : null;
      if (target && target.closest(".ui-dock-bar") && suppressNextDockClick) {
        suppressNextDockClick = false;
        event.preventDefault();
        event.stopPropagation();
        return;
      }
      if (!target || !target.closest("[data-dock-toggle]")) {
        return;
      }
      event.preventDefault();
      toggleDockState(state);
    },
    true,
  );

  const start = () => {
    syncPickDockPulse(state, document);
    applyDockState(state, document);
  };
  if (document.readyState === "loading") {
    document.addEventListener("DOMContentLoaded", start);
  } else {
    start();
  }

  ctx.bus.on("htmx:afterSwap", (event) => {
    const root = swappedRoot(event);
    if (root instanceof Element && root.id === "pick-tray-body") {
      markDockSeen(state);
    }
    syncPickDockPulse(state, root);
    applyDockState(state, root);
  });

  ctx.bus.on("htmx:oobAfterSwap", (event) => {
    const root = swappedRoot(event);
    syncPickDockPulse(state, root);
    applyDockState(state, root);
  });
}
