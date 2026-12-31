// Live value flashes. Before a swap, remember the text of every [data-live-key]
// in the target. After the swap, briefly flash only the keys that existed
// before and changed. A key that turns up for the first time (a new game or
// filter) never flashes, so navigation stays quiet.

import type { ClientContext } from "../core/context.ts";
import type { HtmxEventDetail } from "../core/htmx.ts";

export interface LiveSwapSnapshot {
  id: string;
  at: number;
  values: Map<string, string> | null;
}

export interface LiveFlashState {
  snapshots: LiveSwapSnapshot[];
}

export function createLiveFlashState(): LiveFlashState {
  return { snapshots: [] };
}

const liveFlashClass = "live-flash";
const liveSnapshotTTLMs = 10 * 1000;

export function snapshotLiveValues(root: Element | Document | null | undefined): Map<string, string> | null {
  const values = new Map<string, string>();
  if (!root || !root.querySelectorAll) {
    return values;
  }

  for (const element of root.querySelectorAll<HTMLElement>("[data-live-key]")) {
    const key = element.getAttribute("data-live-key");
    if (key && !values.has(key)) {
      values.set(key, element.textContent.trim());
    }
  }
  return values;
}

export function rememberLiveValues(state: LiveFlashState, target: Element | null, now: number = Date.now()): void {
  if (!target || !target.querySelectorAll) {
    return;
  }

  state.snapshots.push({
    id: target.id || "",
    at: now,
    values: snapshotLiveValues(target),
  });
}

export function takeLiveValues(
  state: LiveFlashState,
  root: Element | Document | null,
  now: number = Date.now(),
): Map<string, string> | null {
  state.snapshots = state.snapshots.filter((snapshot) => now - snapshot.at < liveSnapshotTTLMs);

  const id = root instanceof Element && root.id ? root.id : "";
  for (let i = state.snapshots.length - 1; i >= 0; i -= 1) {
    if (state.snapshots[i].id === id) {
      return state.snapshots.splice(i, 1)[0].values;
    }
  }
  return null;
}

export function liveSwapRoot(detail: HtmxEventDetail): Element | Document {
  const elt = detail.elt;
  if (elt && elt.nodeType === 1 && elt.isConnected) {
    return elt;
  }
  const target = detail.target;
  if (target && target.id) {
    return document.getElementById(target.id) || target;
  }
  return target || document;
}

export function flashLiveChanges(root: Element | Document | null, before: Map<string, string> | null): void {
  if (!before || !root || !root.querySelectorAll) {
    return;
  }

  for (const element of root.querySelectorAll<HTMLElement>("[data-live-key]")) {
    const key = element.getAttribute("data-live-key");
    if (!key || !before.has(key) || before.get(key) === element.textContent.trim()) {
      continue;
    }

    element.classList.add(liveFlashClass);
    const clear = () => element.classList.remove(liveFlashClass);
    element.addEventListener("animationend", clear, { once: true });
    element.addEventListener("animationcancel", clear, { once: true });
    // A reduced-motion rule turns the animation off, so animationend may
    // never fire. Clear the class on a timer either way.
    setTimeout(clear, 1000);
  }
}

export function initLiveFlash(ctx: ClientContext): void {
  const state = createLiveFlashState();

  ctx.bus.on("htmx:beforeSwap", (_event, detail) => {
    if (detail.shouldSwap !== false) {
      rememberLiveValues(state, detail.target || null);
    }
  });

  ctx.bus.on("htmx:afterSwap", (_event, detail) => {
    const flashRoot = liveSwapRoot(detail);
    const liveValues = takeLiveValues(state, flashRoot);
    flashLiveChanges(flashRoot, liveValues);
  });
}
