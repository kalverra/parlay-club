// Transitional home for the browser telemetry script. Phases 9 still move
// engagement and client timing into feature modules; until then this runs the
// original behavior under strict TypeScript with no `any`.

import type { HtmxEventDetail } from "./core/htmx.ts";
import { isUserGetRequest } from "./core/request-kind.ts";
import { isRecord, parseJSON } from "./core/storage.ts";

type HtmxEvent = Event & { detail?: HtmxEventDetail };

interface ClientTimingSample {
  v: number;
  kind: string;
  route: string;
  basis: string;
  duration_ms?: number | undefined;
  request_ms?: number | undefined;
  fcp_ms?: number;
  response_start_ms?: number | undefined;
  response_download_ms?: number | undefined;
  dom_content_loaded_ms?: number | undefined;
  load_ms?: number | undefined;
}

interface ClientTimingTap {
  element: Element;
  at: number;
  wall: number;
}

interface ClientTimingRequest {
  at: number;
  requestAt: number;
  route: string;
}

interface ClientTimingNavigationStart {
  tap: number;
  route: string;
}

export interface LegacyHooks {
  flushEngagement(): void;
}

export function initLegacy(): LegacyHooks {
  // Engagement tracking. While the app is visible and the person is active, this
  // module counts time on the current screen and named taps, then sends a small
  // beacon that carries only the pathname and counts. The server adds the account
  // from the session. Tracking fails soft and never blocks a page.
  const engagementEndpoint = "/engagement";
  const engagementVersion = 1;
  const engagementIdleTimeoutMs = 3 * 60 * 1000;
  const engagementFlushIntervalMs = 5 * 60 * 1000;
  const engagementMaxBeaconActiveMs = 10 * 60 * 1000;
  const engagementMaxPayloadBytes = 4000;
  const engagementMaxDistinctTaps = 40;
  const engagementMaxTapCount = 200;
  const engagementActivityEvents = ["pointerdown", "touchstart", "scroll", "keydown"];

  let engagementPath = window.location.pathname;
  let engagementActiveMs = 0;
  let engagementActiveSince: number | null = null;
  let engagementLastActivityAt = 0;
  let engagementIdleTimer: ReturnType<typeof setTimeout> | null = null;
  let engagementFlushTimer: ReturnType<typeof setTimeout> | null = null;
  let engagementTaps = new Map<string, number>();

  function engagementNow() {
    return typeof performance !== "undefined" && typeof performance.now === "function" ? performance.now() : Date.now();
  }

  function clearEngagementIdleTimer() {
    if (engagementIdleTimer !== null) clearTimeout(engagementIdleTimer);
    engagementIdleTimer = null;
  }

  function clearEngagementFlushTimer() {
    if (engagementFlushTimer !== null) clearTimeout(engagementFlushTimer);
    engagementFlushTimer = null;
  }

  // recordEngagementTap counts one named control tap. The name comes from the
  // template's fixed data-track allowlist, and the caps match the server's.
  function recordEngagementTap(name: unknown): void {
    if (typeof name !== "string" || !/^[a-z]+(?:-[a-z]+)*$/.test(name)) {
      return;
    }
    const current = engagementTaps.get(name) || 0;
    if (current >= engagementMaxTapCount) {
      return;
    }
    if (!engagementTaps.has(name) && engagementTaps.size >= engagementMaxDistinctTaps) {
      return;
    }
    engagementTaps.set(name, current + 1);
  }

  function sendEngagement(path: string, activeMS: number, taps: Record<string, number>): void {
    try {
      if (typeof path !== "string" || !path.startsWith("/")) {
        return;
      }
      if (typeof navigator.sendBeacon !== "function") {
        return;
      }
      const body = JSON.stringify({
        v: engagementVersion,
        path,
        active_ms: Math.max(0, Math.round(Number(activeMS) || 0)),
        taps,
      });
      if (body.length > engagementMaxPayloadBytes) {
        return;
      }
      navigator.sendBeacon(engagementEndpoint, new Blob([body], { type: "application/json" }));
    } catch {
      // Telemetry never blocks the page.
    }
  }

  function flushEngagement() {
    if (engagementActiveSince !== null) {
      const now = engagementNow();
      engagementActiveMs += Math.max(0, now - engagementActiveSince);
      engagementActiveSince = now;
    }

    const activeMs = engagementActiveMs;
    engagementActiveMs = 0;
    const taps: Record<string, number> = {};
    for (const [name, count] of engagementTaps) {
      taps[name] = count;
    }
    engagementTaps = new Map<string, number>();

    if (activeMs <= 0 && Object.keys(taps).length === 0) {
      return;
    }

    let remaining = activeMs;
    let first = true;
    do {
      const chunk = Math.min(remaining, engagementMaxBeaconActiveMs);
      remaining -= chunk;
      sendEngagement(engagementPath, chunk, first ? taps : {});
      first = false;
    } while (remaining > 0);
  }

  function stopEngagementActive(at: number): void {
    if (engagementActiveSince === null) {
      return;
    }
    engagementActiveMs += Math.max(0, at - engagementActiveSince);
    engagementActiveSince = null;
  }

  function scheduleEngagementIdle() {
    clearEngagementIdleTimer();
    if (engagementActiveSince === null) {
      return;
    }
    const remaining = Math.max(0, engagementLastActivityAt + engagementIdleTimeoutMs - engagementNow());
    engagementIdleTimer = setTimeout(() => {
      engagementIdleTimer = null;
      if (engagementActiveSince === null) {
        return;
      }
      // Stop at the cutoff, not whenever a throttled timer finally runs, so time
      // after the idle window never counts.
      stopEngagementActive(engagementLastActivityAt + engagementIdleTimeoutMs);
      clearEngagementFlushTimer();
      flushEngagement();
    }, remaining);
  }

  function scheduleEngagementFlush() {
    clearEngagementFlushTimer();
    if (engagementActiveSince === null) {
      return;
    }
    const elapsed = engagementActiveMs + Math.max(0, engagementNow() - engagementActiveSince);
    const remaining = Math.max(0, engagementFlushIntervalMs - elapsed);
    engagementFlushTimer = setTimeout(() => {
      engagementFlushTimer = null;
      if (engagementActiveSince === null) {
        return;
      }
      flushEngagement();
      scheduleEngagementFlush();
    }, remaining);
  }

  function startEngagementActive(now: number): void {
    if (engagementActiveSince !== null) {
      return;
    }
    engagementActiveSince = now;
    engagementLastActivityAt = now;
    scheduleEngagementIdle();
    scheduleEngagementFlush();
  }

  function stopEngagementForHidden() {
    clearEngagementIdleTimer();
    clearEngagementFlushTimer();
    stopEngagementActive(engagementNow());
    flushEngagement();
  }

  function handleEngagementActivity() {
    if (document.hidden) {
      return;
    }
    const now = engagementNow();
    if (engagementActiveSince === null) {
      startEngagementActive(now);
      return;
    }
    engagementLastActivityAt = now;
    scheduleEngagementIdle();
  }

  // An in-place screen change keeps the same document, so flush the old path
  // before moving the clock to the new one.
  function syncEngagementPath() {
    const next = window.location.pathname;
    if (next === engagementPath) {
      return;
    }
    const now = engagementNow();
    const wasActive = engagementActiveSince !== null;
    clearEngagementIdleTimer();
    clearEngagementFlushTimer();
    if (wasActive) {
      stopEngagementActive(now);
    }
    flushEngagement();
    engagementPath = next;
    if (wasActive && !document.hidden) {
      startEngagementActive(now);
    }
  }

  function startEngagementTracking() {
    engagementPath = window.location.pathname;
    if (!document.hidden) {
      startEngagementActive(engagementNow());
    }

    for (const eventName of engagementActivityEvents) {
      document.addEventListener(eventName, handleEngagementActivity, { capture: true, passive: true });
    }
    // A select is clicked to open it, so it counts only when its value changes.
    // Capture runs this before an inline onchange submits the form.
    for (const eventName of ["click", "change"]) {
      document.addEventListener(
        eventName,
        (event) => {
          const target = event.target instanceof Element ? event.target : null;
          const control = target ? target.closest("[data-track]") : null;
          if (!control || control instanceof HTMLSelectElement !== (event.type === "change")) {
            return;
          }
          recordEngagementTap(control.getAttribute("data-track") || "");
        },
        { capture: true, passive: true },
      );
    }
    document.addEventListener("visibilitychange", () => {
      if (document.hidden) {
        stopEngagementForHidden();
        return;
      }
      startEngagementActive(engagementNow());
    });
    window.addEventListener("pagehide", stopEngagementForHidden);
    window.addEventListener("pageshow", (event) => {
      if (event.persisted && !document.hidden) {
        engagementPath = window.location.pathname;
        startEngagementActive(engagementNow());
      }
    });
    window.addEventListener("popstate", syncEngagementPath);
    document.addEventListener("htmx:afterSwap", syncEngagementPath);
    document.addEventListener("htmx:afterSettle", syncEngagementPath);
  }

  if (document.readyState === "loading") {
    document.addEventListener("DOMContentLoaded", startEngagementTracking, { once: true });
  } else {
    startEngagementTracking();
  }

  // Client timing telemetry. A tap on a phone is measured here and reported in
  // one small beacon so the server can log where the wait went. This module owns
  // nothing in the app: it reads timestamps, sends numbers, and fails soft. A
  // beacon never blocks navigation or an HTMX swap, and a payload carries only a
  // canonical route label plus durations, never a raw URL, ID, or user detail.
  const clientTimingEndpoint = "/client-timing";
  const clientTimingVersion = 1;
  const clientTimingMaxDurationMs = 120 * 1000;
  const clientTimingMaxPayloadBytes = 4000;
  const clientTimingMaxTapAgeMs = 30 * 1000;
  const clientTimingNavigationKey = "pc_tap_start";
  const clientTimingInteractiveSelector = "[hx-get], a[href]";

  // Canonical route labels shared with the beacon handler. Anything that matches
  // no pattern is dropped rather than logged, so a stray page never creates an
  // unbounded label or leaks an ID.
  const clientTimingRoutePatterns: Array<[RegExp, string]> = [
    [/^\/$/, "/"],
    [/^\/groups\/\d+\/week$/, "/groups/{id}/week"],
    [/^\/record$/, "/record"],
    [/^\/record\/parts\/(?:graded|closest|report|history)$/, "/record/parts/{part}"],
    [/^\/record\/members\/\d+$/, "/record/members/{id}"],
    [/^\/record\/members\/\d+\/parts\/(?:graded|closest|report|history)$/, "/record/members/{id}/parts/{part}"],
    [/^\/build$/, "/build"],
    [/^\/games$/, "/games"],
    [/^\/games\/\d+\/props$/, "/games/{id}/props"],
    [/^\/players\/\d+$/, "/players/{id}"],
    [/^\/slips\/draft$/, "/slips/draft"],
    [/^\/slips\/new$/, "/slips/new"],
    [/^\/slips\/new\/games$/, "/slips/new/games"],
    [/^\/slips\/\d+$/, "/slips/{id}"],
    [/^\/slips\/\d+\/pick$/, "/slips/{id}/pick"],
    [/^\/slips\/\d+\/pick\/results$/, "/slips/{id}/pick/results"],
    [/^\/slips\/\d+\/pick\/slate$/, "/slips/{id}/pick/slate"],
    [/^\/slips\/\d+\/pick\/detail$/, "/slips/{id}/pick/detail"],
    [/^\/slips\/\d+\/pick\/signals$/, "/slips/{id}/pick/signals"],
    [/^\/slips\/\d+\/pick\/signals\/list$/, "/slips/{id}/pick/signals/list"],
    [/^\/slips\/\d+\/pick\/swap$/, "/slips/{id}/pick/swap"],
    [/^\/slips\/\d+\/pick\/dock$/, "/slips/{id}/pick/dock"],
    [/^\/slips\/\d+\/pick\/players\/\d+$/, "/slips/{id}/pick/players/{id}"],
    [/^\/slips\/\d+\/tray$/, "/slips/{id}/tray"],
    [/^\/slips\/\d+\/panel$/, "/slips/{id}/panel"],
    [/^\/slips\/\d+\/pairs$/, "/slips/{id}/pairs"],
    [/^\/slips\/\d+\/highlights$/, "/slips/{id}/highlights"],
    [/^\/slips\/\d+\/export$/, "/slips/{id}/export"],
    [/^\/slips\/\d+\/activity$/, "/slips/{id}/activity"],
    [/^\/slips\/\d+\/share-card$/, "/slips/{id}/share-card"],
    [/^\/slips\/\d+\/wagers\/me$/, "/slips/{id}/wagers/me"],
  ];
  const clientTimingRoutes = new Set(clientTimingRoutePatterns.map(([, route]) => route));

  // clientTimingPath reduces a link or request URL to its same-origin pathname.
  // A cross-origin destination answers empty, so it is never reported.
  function clientTimingPath(value: string): string {
    if (!value) {
      return "";
    }
    try {
      const url = new URL(value, window.location.href);
      if (url.origin !== window.location.origin) {
        return "";
      }
      return url.pathname;
    } catch {
      return "";
    }
  }

  // clientTimingRoute maps a pathname onto its canonical label, or empty when the
  // path is not one this change measures.
  function clientTimingRoute(value: string): string {
    const path = clientTimingPath(value);
    if (!path) {
      return "";
    }
    for (const [pattern, route] of clientTimingRoutePatterns) {
      if (pattern.test(path)) {
        return route;
      }
    }
    return "";
  }

  // clientTimingDuration keeps every measurement a bounded, finite millisecond
  // count. Absent, negative, and absurd values become undefined and drop out of
  // the payload instead of logging a misleading number.
  function clientTimingDuration(value: number): number | undefined {
    const ms = Math.round(Number(value));
    if (!Number.isFinite(ms) || ms < 0 || ms > clientTimingMaxDurationMs) {
      return undefined;
    }
    return ms;
  }

  // sendClientTiming makes one nonblocking attempt. There is no retry and no
  // fetch fallback: a duplicate sample is worse than a missing one, and either
  // would add Cloud Run work during a page change.
  function sendClientTiming(payload: ClientTimingSample | null | undefined): void {
    try {
      if (!payload || payload.v !== clientTimingVersion) {
        return;
      }
      if (typeof payload.route !== "string" || !clientTimingRoutes.has(payload.route)) {
        return;
      }
      if (payload.duration_ms === undefined) {
        return;
      }
      if (typeof navigator.sendBeacon !== "function") {
        return;
      }
      const body = JSON.stringify(payload);
      if (body.length > clientTimingMaxPayloadBytes) {
        return;
      }
      navigator.sendBeacon(clientTimingEndpoint, new Blob([body], { type: "application/json" }));
    } catch {
      // Telemetry never blocks the page.
    }
  }

  // Two frames put the report after the swapped content has had a chance to
  // paint, which is the moment a tap feels finished.
  function afterNextPaint(callback: () => void): void {
    if (typeof requestAnimationFrame !== "function") {
      setTimeout(callback, 0);
      return;
    }
    requestAnimationFrame(() => {
      requestAnimationFrame(() => {
        callback();
      });
    });
  }

  // A tap start is the pointer or key press that began the interaction. It is
  // held until the request it belongs to claims it, so a concurrent background
  // refresh cannot use it.
  let clientTimingPendingTap: ClientTimingTap | null = null;
  const clientTimingRequests = new WeakMap<object, ClientTimingRequest>();

  function rememberClientTimingTap(node: EventTarget | null): void {
    if (!(node instanceof Element)) {
      return;
    }
    const element = node.closest(clientTimingInteractiveSelector);
    if (!element) {
      return;
    }
    clientTimingPendingTap = { element, at: performance.now(), wall: Date.now() };
  }

  function takeClientTimingTap(owner: unknown): ClientTimingTap | null {
    const tap = clientTimingPendingTap;
    if (!tap) {
      return null;
    }
    if (Date.now() - tap.wall > clientTimingMaxTapAgeMs) {
      clientTimingPendingTap = null;
      return null;
    }
    // htmx reports the element that owns the request, which may be a form or a
    // target around the tapped control.
    const same =
      tap.element === owner ||
      (owner instanceof Element && (owner.contains(tap.element) || tap.element.contains(owner)));
    if (!same) {
      return null;
    }
    clientTimingPendingTap = null;
    return tap;
  }

  function clientTimingIsUserRequest(detail: HtmxEventDetail): boolean {
    return isUserGetRequest(detail);
  }

  document.addEventListener(
    "pointerdown",
    (event) => {
      if (typeof event.button === "number" && event.button !== 0) {
        return;
      }
      rememberClientTimingTap(event.target);
    },
    { capture: true, passive: true },
  );

  // Typing a search is an interaction too, so a plain character counts as the
  // start of the request it eventually sends.
  document.addEventListener(
    "keydown",
    (event) => {
      if (event.metaKey || event.ctrlKey || event.altKey) {
        return;
      }
      const key = typeof event.key === "string" ? event.key : "";
      if (key.length !== 1 && key !== "Enter" && key !== " ") {
        return;
      }
      rememberClientTimingTap(event.target);
    },
    { capture: true },
  );

  document.body.addEventListener("htmx:beforeRequest", (event: HtmxEvent) => {
    const detail = (event && event.detail) || {};
    if (!clientTimingIsUserRequest(detail)) {
      return;
    }
    const xhr = detail.xhr;
    if (!xhr) {
      return;
    }
    const requestAt = performance.now();
    const tap = takeClientTimingTap(detail.elt);
    if (!tap) {
      return;
    }
    const route = clientTimingRoute((detail.requestConfig || {}).path || "");
    if (!route) {
      return;
    }
    clientTimingRequests.set(xhr, { at: tap.at, requestAt, route });
  });

  document.addEventListener("htmx:afterSwap", (event: HtmxEvent) => {
    const detail = (event && event.detail) || {};
    const xhr = detail.xhr;
    const pending = xhr ? clientTimingRequests.get(xhr) : null;
    if (!pending) {
      return;
    }
    if (xhr && typeof xhr === "object") {
      clientTimingRequests.delete(xhr);
    }

    // htmx dispatches this on each settled element, which is connected even when
    // an outerHTML swap replaced detail.target with the new node. The request
    // target itself is usually detached by now, so it cannot decide liveness.
    const settled = event.target;
    if (!(settled instanceof Element) || !settled.isConnected) {
      return;
    }

    afterNextPaint(() => {
      sendClientTiming({
        v: clientTimingVersion,
        kind: "htmx",
        route: pending.route,
        basis: "swap-paint",
        duration_ms: clientTimingDuration(performance.now() - pending.at),
        request_ms: clientTimingDuration(performance.now() - pending.requestAt),
      });
    });
  });

  // A request that never swapped — an error, a 204, or an aborted swap — leaves
  // no sample behind.
  document.body.addEventListener("htmx:afterRequest", (event: HtmxEvent) => {
    const xhr = event.detail && event.detail.xhr;
    if (xhr && typeof xhr === "object") {
      clientTimingRequests.delete(xhr);
    }
  });

  // A full-page tap starts here and finishes on the next page, so the start is
  // stored as an absolute timestamp. The next page consumes it once.
  function clientTimingNavigationStart(anchor: Element): number {
    const tap = clientTimingPendingTap;
    if (tap && tap.element === anchor && Date.now() - tap.wall <= 1500) {
      clientTimingPendingTap = null;
      return tap.at;
    }
    return performance.now();
  }

  document.addEventListener("click", (event) => {
    // Bubble phase, after the app's own handlers, so a handled control that
    // cancelled its default is never mistaken for a page load.
    if (event.defaultPrevented) {
      return;
    }
    if (event.button !== 0 || event.metaKey || event.ctrlKey || event.shiftKey || event.altKey) {
      return;
    }
    const target = event.target instanceof Element ? event.target : null;
    const anchor = target ? target.closest("a[href]") : null;
    if (!anchor || anchor.hasAttribute("download")) {
      return;
    }
    const anchorTarget = anchor.getAttribute("target") || "";
    if (anchorTarget && anchorTarget !== "_self") {
      return;
    }
    if (anchor.closest("[hx-get], [hx-post], [hx-put], [hx-patch], [hx-delete], [hx-boost]")) {
      return;
    }

    const href = anchor.getAttribute("href") || "";
    const path = clientTimingPath(href);
    if (!path || path === window.location.pathname) {
      return;
    }
    const route = clientTimingRoute(path);
    if (!route) {
      return;
    }

    const at = clientTimingNavigationStart(anchor);
    try {
      sessionStorage.setItem(
        clientTimingNavigationKey,
        JSON.stringify({
          at: performance.timeOrigin + at,
          wall: Date.now(),
          path,
          route,
        }),
      );
    } catch {
      // A browser that refuses storage simply reports no navigation sample.
    }
  });

  // readClientTimingNavigation takes the stored start exactly once, and only
  // when this page is the destination the tap named.
  function readClientTimingNavigation(): ClientTimingNavigationStart | null {
    let stored: unknown;
    try {
      const raw = sessionStorage.getItem(clientTimingNavigationKey);
      if (!raw) {
        return null;
      }
      sessionStorage.removeItem(clientTimingNavigationKey);
      stored = parseJSON(raw);
    } catch {
      return null;
    }
    if (
      !isRecord(stored) ||
      typeof stored.at !== "number" ||
      typeof stored.wall !== "number" ||
      typeof stored.path !== "string" ||
      typeof stored.route !== "string" ||
      !Number.isFinite(stored.at) ||
      !Number.isFinite(stored.wall)
    ) {
      return null;
    }
    if (stored.path !== window.location.pathname) {
      return null;
    }
    if (stored.route !== clientTimingRoute(window.location.pathname)) {
      return null;
    }
    const age = Date.now() - stored.wall;
    if (!(age >= 0 && age <= clientTimingMaxTapAgeMs)) {
      return null;
    }
    // The tap happened on the previous page, so its absolute start must sit at
    // or before this page's time origin, and not so far back that the sample is
    // really about something else.
    const sinceTap = performance.timeOrigin - stored.at;
    if (!(sinceTap >= 0 && sinceTap <= clientTimingMaxDurationMs)) {
      return null;
    }
    return { tap: stored.at, route: stored.route };
  }

  function clientTimingPaintEntry(): PerformanceEntry | null {
    if (typeof performance.getEntriesByType !== "function") {
      return null;
    }
    for (const entry of performance.getEntriesByType("paint")) {
      if (entry && entry.name === "first-contentful-paint") {
        return entry;
      }
    }
    return null;
  }

  function clientTimingNavigationEntry(): PerformanceNavigationTiming | null {
    if (typeof performance.getEntriesByType !== "function") {
      return null;
    }
    const entries = performance.getEntriesByType("navigation");
    return entries && entries.length > 0 ? (entries[0] as PerformanceNavigationTiming) : null;
  }

  // reportClientTimingNavigation turns navigation timing plus a buffered paint
  // entry into tap-relative numbers. A browser without FCP reports DOM content
  // loaded instead and says so in the basis, so the two are never mixed silently.
  function reportClientTimingNavigation(stored: ClientTimingNavigationStart, loaded: boolean): void {
    const origin = performance.timeOrigin;
    const nav = clientTimingNavigationEntry();
    const paint = clientTimingPaintEntry();
    // Every number is measured from the tap, which happened before this page
    // began, so phase timestamps add back to the absolute clock.
    const tapTo = (time: number) => clientTimingDuration(origin + Number(time) - stored.tap);
    const fcpMs = paint ? tapTo(paint.startTime) : undefined;
    const dclMs = nav ? tapTo(nav.domContentLoadedEventEnd) : undefined;
    const duration = fcpMs === undefined ? dclMs : fcpMs;
    if (duration === undefined) {
      return;
    }

    const sample: ClientTimingSample = {
      v: clientTimingVersion,
      kind: "navigation",
      route: stored.route,
      basis: fcpMs === undefined ? "dcl" : "fcp",
      duration_ms: duration,
    };
    if (fcpMs !== undefined) {
      sample.fcp_ms = fcpMs;
    }
    if (nav) {
      if (nav.responseStart > 0) {
        sample.response_start_ms = tapTo(nav.responseStart);
        sample.response_download_ms = clientTimingDuration(nav.responseEnd - nav.responseStart);
      }
      if (nav.domContentLoadedEventEnd > 0) {
        sample.dom_content_loaded_ms = tapTo(nav.domContentLoadedEventEnd);
      }
      if (loaded && nav.loadEventEnd > 0) {
        sample.load_ms = tapTo(nav.loadEventEnd);
      }
    }
    sendClientTiming(sample);
  }

  function startClientTimingNavigation() {
    const stored = readClientTimingNavigation();
    if (!stored) {
      return;
    }

    let reported = false;
    const report = () => {
      if (reported) {
        return;
      }
      reported = true;
      reportClientTimingNavigation(stored, document.readyState === "complete");
    };

    if (document.readyState === "complete") {
      report();
      return;
    }
    window.addEventListener("load", report, { once: true });
    // A slow image or an open stream can push load out past the moment the person
    // cares about, so report what has painted after a few seconds either way.
    setTimeout(report, 5000);
  }

  if (document.readyState === "loading") {
    document.addEventListener("DOMContentLoaded", startClientTimingNavigation, { once: true });
  } else {
    startClientTimingNavigation();
  }

  return { flushEngagement };
}
