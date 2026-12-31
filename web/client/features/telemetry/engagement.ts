// Active-time and named-tap tracking. While the app is visible and the person
// is active, this module counts time on the current screen and named taps, then
// sends a small beacon that carries only the pathname and counts. The server
// adds the account from the session. Tracking fails soft and never blocks a
// page.

import type { ClientContext } from "../../core/context.ts";
import { isElement } from "../../core/dom.ts";

export const engagementEndpoint = "/engagement";
export const engagementVersion = 1;
export const engagementIdleTimeoutMs = 3 * 60 * 1000;
export const engagementFlushIntervalMs = 5 * 60 * 1000;
export const engagementMaxBeaconActiveMs = 10 * 60 * 1000;
export const engagementMaxPayloadBytes = 4000;
export const engagementMaxDistinctTaps = 40;
export const engagementMaxTapCount = 200;
export const engagementActivityEvents = ["pointerdown", "touchstart", "scroll", "keydown"] as const;

export interface EngagementHooks {
  flushEngagement(): void;
}

interface BeaconTarget {
  sendBeacon(url: string, data?: Blob): boolean;
}

type TimerHandle = ReturnType<typeof setTimeout> | number;

export interface EngagementEnvironmentOverrides {
  doc?: Document;
  win?: Window;
  nav?: BeaconTarget | null;
  now?: () => number;
  setTimer?: (callback: () => void, ms: number) => TimerHandle;
  clearTimer?: (handle: TimerHandle) => void;
  location?: Pick<Location, "pathname">;
  sendBeacon?: (path: string, activeMs: number, taps: Record<string, number>) => void;
}

interface EngagementEnvironment {
  doc: Document;
  win: Window;
  nav: BeaconTarget | null;
  now: () => number;
  setTimer: (callback: () => void, ms: number) => TimerHandle;
  clearTimer: (handle: TimerHandle) => void;
  location: Pick<Location, "pathname">;
  sendBeacon: (path: string, activeMs: number, taps: Record<string, number>) => void;
}

export interface EngagementPayload {
  v: number;
  path: string;
  active_ms: number;
  taps: Record<string, number>;
}

// engagementBody builds one bounded payload, or null when the path is invalid
// or the serialized beacon is too large.
export function engagementBody(path: string, activeMS: number, taps: Record<string, number>): string | null {
  if (typeof path !== "string" || !path.startsWith("/")) {
    return null;
  }
  const payload: EngagementPayload = {
    v: engagementVersion,
    path,
    active_ms: Math.max(0, Math.round(Number(activeMS) || 0)),
    taps,
  };
  const body = JSON.stringify(payload);
  if (body.length > engagementMaxPayloadBytes) {
    return null;
  }
  return body;
}

export function sendEngagement(
  path: string,
  activeMS: number,
  taps: Record<string, number>,
  nav: BeaconTarget | null,
): boolean {
  try {
    const body = engagementBody(path, activeMS, taps);
    if (body === null) {
      return false;
    }
    if (!nav || typeof nav.sendBeacon !== "function") {
      return false;
    }
    nav.sendBeacon(engagementEndpoint, new Blob([body], { type: "application/json" }));
    return true;
  } catch {
    // Telemetry never blocks the page.
    return false;
  }
}

// recordEngagementTap counts one named control tap. The name comes from the
// template's fixed data-track allowlist, and the caps match the server's.
export function recordEngagementTap(taps: Map<string, number>, name: unknown): boolean {
  if (typeof name !== "string" || !/^[a-z]+(?:-[a-z]+)*$/.test(name)) {
    return false;
  }
  const current = taps.get(name) || 0;
  if (current >= engagementMaxTapCount) {
    return false;
  }
  if (!taps.has(name) && taps.size >= engagementMaxDistinctTaps) {
    return false;
  }
  taps.set(name, current + 1);
  return true;
}

function isSelectElement(element: Element): boolean {
  return typeof HTMLSelectElement !== "undefined" ? element instanceof HTMLSelectElement : element.tagName === "SELECT";
}

function defaultEnvironment(overrides: EngagementEnvironmentOverrides): EngagementEnvironment {
  const doc = overrides.doc ?? document;
  const win = overrides.win ?? window;
  const nav =
    overrides.nav !== undefined
      ? overrides.nav
      : typeof navigator === "undefined" || typeof navigator.sendBeacon !== "function"
        ? null
        : navigator;
  const now =
    overrides.now ??
    (() =>
      typeof performance !== "undefined" && typeof performance.now === "function" ? performance.now() : Date.now());
  const setTimer = overrides.setTimer ?? ((callback, ms) => setTimeout(callback, ms));
  const clearTimer =
    overrides.clearTimer ??
    ((handle) => {
      clearTimeout(handle as ReturnType<typeof setTimeout>);
    });
  const location = overrides.location ?? win.location;
  const sendBeacon = overrides.sendBeacon ?? ((path, activeMS, taps) => void sendEngagement(path, activeMS, taps, nav));
  return { doc, win, nav, now, setTimer, clearTimer, location, sendBeacon };
}

export interface EngagementTracker {
  startTracking(): void;
  recordTap(name: unknown): void;
  handleActivity(): void;
  flush(): void;
  syncPath(): void;
  stopForHidden(): void;
}

export function createEngagementTracker(overrides: EngagementEnvironmentOverrides = {}): EngagementTracker {
  const env = defaultEnvironment(overrides);
  let path = env.location.pathname;
  let activeMs = 0;
  let activeSince: number | null = null;
  let lastActivityAt = 0;
  let idleTimer: TimerHandle | null = null;
  let flushTimer: TimerHandle | null = null;
  let taps = new Map<string, number>();

  function clearIdleTimer(): void {
    if (idleTimer !== null) {
      env.clearTimer(idleTimer);
    }
    idleTimer = null;
  }

  function clearFlushTimer(): void {
    if (flushTimer !== null) {
      env.clearTimer(flushTimer);
    }
    flushTimer = null;
  }

  function recordTap(name: unknown): void {
    recordEngagementTap(taps, name);
  }

  function flush(): void {
    if (activeSince !== null) {
      const now = env.now();
      activeMs += Math.max(0, now - activeSince);
      activeSince = now;
    }

    const currentActiveMs = activeMs;
    activeMs = 0;
    const tapCounts: Record<string, number> = {};
    for (const [name, count] of taps) {
      tapCounts[name] = count;
    }
    taps = new Map<string, number>();

    if (currentActiveMs <= 0 && Object.keys(tapCounts).length === 0) {
      return;
    }

    let remaining = currentActiveMs;
    let first = true;
    do {
      const chunk = Math.min(remaining, engagementMaxBeaconActiveMs);
      remaining -= chunk;
      env.sendBeacon(path, chunk, first ? tapCounts : {});
      first = false;
    } while (remaining > 0);
  }

  function stopActive(at: number): void {
    if (activeSince === null) {
      return;
    }
    activeMs += Math.max(0, at - activeSince);
    activeSince = null;
  }

  function scheduleIdle(): void {
    clearIdleTimer();
    if (activeSince === null) {
      return;
    }
    const remaining = Math.max(0, lastActivityAt + engagementIdleTimeoutMs - env.now());
    idleTimer = env.setTimer(() => {
      idleTimer = null;
      if (activeSince === null) {
        return;
      }
      // Stop at the cutoff, not whenever a throttled timer finally runs, so time
      // after the idle window never counts.
      stopActive(lastActivityAt + engagementIdleTimeoutMs);
      clearFlushTimer();
      flush();
    }, remaining);
  }

  function scheduleFlush(): void {
    clearFlushTimer();
    if (activeSince === null) {
      return;
    }
    const elapsed = activeMs + Math.max(0, env.now() - activeSince);
    const remaining = Math.max(0, engagementFlushIntervalMs - elapsed);
    flushTimer = env.setTimer(() => {
      flushTimer = null;
      if (activeSince === null) {
        return;
      }
      flush();
      scheduleFlush();
    }, remaining);
  }

  function startActive(now: number): void {
    if (activeSince !== null) {
      return;
    }
    activeSince = now;
    lastActivityAt = now;
    scheduleIdle();
    scheduleFlush();
  }

  function stopForHidden(): void {
    clearIdleTimer();
    clearFlushTimer();
    stopActive(env.now());
    flush();
  }

  function handleActivity(): void {
    if (env.doc.hidden) {
      return;
    }
    const now = env.now();
    if (activeSince === null) {
      startActive(now);
      return;
    }
    lastActivityAt = now;
    scheduleIdle();
  }

  // An in-place screen change keeps the same document, so flush the old path
  // before moving the clock to the new one.
  function syncPath(): void {
    const next = env.location.pathname;
    if (next === path) {
      return;
    }
    const now = env.now();
    const wasActive = activeSince !== null;
    clearIdleTimer();
    clearFlushTimer();
    if (wasActive) {
      stopActive(now);
    }
    flush();
    path = next;
    if (wasActive && !env.doc.hidden) {
      startActive(now);
    }
  }

  function startTracking(): void {
    path = env.location.pathname;
    if (!env.doc.hidden) {
      startActive(env.now());
    }

    for (const eventName of engagementActivityEvents) {
      env.doc.addEventListener(eventName, handleActivity, { capture: true, passive: true });
    }
    // A select is clicked to open it, so it counts only when its value changes.
    // Capture runs this before an inline onchange submits the form.
    for (const eventName of ["click", "change"]) {
      env.doc.addEventListener(
        eventName,
        (event) => {
          const target = isElement(event.target) ? event.target : null;
          const control = target ? target.closest("[data-track]") : null;
          if (!control || isSelectElement(control) !== (event.type === "change")) {
            return;
          }
          recordTap(control.getAttribute("data-track") || "");
        },
        { capture: true, passive: true },
      );
    }
    env.doc.addEventListener("visibilitychange", () => {
      if (env.doc.hidden) {
        stopForHidden();
        return;
      }
      startActive(env.now());
    });
    env.win.addEventListener("pagehide", stopForHidden);
    env.win.addEventListener("pageshow", (event) => {
      if (event.persisted && !env.doc.hidden) {
        path = env.location.pathname;
        startActive(env.now());
      }
    });
    env.win.addEventListener("popstate", syncPath);
  }

  return { startTracking, recordTap, handleActivity, flush, syncPath, stopForHidden };
}

export function initEngagement(ctx: ClientContext, overrides: EngagementEnvironmentOverrides = {}): EngagementHooks {
  const tracker = createEngagementTracker(overrides);
  const doc = overrides.doc ?? document;
  const start = () => {
    tracker.startTracking();
    ctx.bus.on("htmx:afterSwap", () => {
      tracker.syncPath();
    });
    ctx.bus.on("htmx:afterSettle", () => {
      tracker.syncPath();
    });
  };

  if (doc.readyState === "loading") {
    doc.addEventListener("DOMContentLoaded", start, { once: true });
  } else {
    start();
  }

  return {
    flushEngagement() {
      tracker.flush();
    },
  };
}
