// Client timing telemetry. A tap on a phone is measured here and reported in
// one small beacon so the server can log where the wait went. This module owns
// nothing in the app: it reads timestamps, sends numbers, and fails soft. A
// beacon never blocks navigation or an HTMX swap, and a payload carries only a
// canonical route label plus durations, never a raw URL, ID, or user detail.

import type { ClientContext } from "../../core/context.ts";
import { isElement } from "../../core/dom.ts";
import type { HtmxEventDetail } from "../../core/htmx.ts";
import { isUserGetRequest } from "../../core/request-kind.ts";
import { isRecord, parseJSON } from "../../core/storage.ts";

export const clientTimingEndpoint = "/client-timing";
export const clientTimingVersion = 1;
export const clientTimingMaxDurationMs = 120 * 1000;
export const clientTimingMaxPayloadBytes = 4000;
export const clientTimingMaxTapAgeMs = 30 * 1000;
export const clientTimingNavigationKey = "pc_tap_start";
export const clientTimingInteractiveSelector = "[hx-get], a[href]";

export interface ClientTimingSample {
  v: number;
  kind: string;
  route: string;
  basis: string;
  duration_ms?: number | undefined;
  request_ms?: number | undefined;
  response_start_ms?: number | undefined;
  response_download_ms?: number | undefined;
  dom_content_loaded_ms?: number | undefined;
  load_ms?: number | undefined;
  fcp_ms?: number | undefined;
}

export interface ClientTimingTap {
  element: Element;
  at: number;
  wall: number;
}

export interface ClientTimingRequest {
  at: number;
  requestAt: number;
  route: string;
}

export interface ClientTimingNavigationStart {
  tap: number;
  route: string;
}

// Canonical route labels shared with the beacon handler. Anything that matches
// no pattern is dropped rather than logged, so a stray page never creates an
// unbounded label or leaks an ID.
export const clientTimingRoutePatterns: ReadonlyArray<readonly [RegExp, string]> = [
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

export const clientTimingRouteLabels: readonly string[] = clientTimingRoutePatterns.map(([, route]) => route);
export const clientTimingRoutes: ReadonlySet<string> = new Set(clientTimingRouteLabels);

type LocationLike = Pick<Location, "href" | "origin">;

interface BeaconTarget {
  sendBeacon(url: string, data?: Blob): boolean;
}

// clientTimingPath reduces a link or request URL to its same-origin pathname.
// A cross-origin destination answers empty, so it is never reported.
export function clientTimingPath(value: string, locationLike: LocationLike = window.location): string {
  if (!value) {
    return "";
  }
  try {
    const url = new URL(value, locationLike.href);
    if (url.origin !== locationLike.origin) {
      return "";
    }
    return url.pathname;
  } catch {
    return "";
  }
}

// clientTimingRoute maps a pathname onto its canonical label, or empty when the
// path is not one this change measures.
export function clientTimingRoute(value: string, locationLike: LocationLike = window.location): string {
  const path = clientTimingPath(value, locationLike);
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

export interface ClientTimingNavigationDestination {
  path: string;
  route: string;
}

export function clientTimingNavigationDestination(
  href: string,
  currentPathname: string,
  locationLike: LocationLike = window.location,
): ClientTimingNavigationDestination | null {
  const path = clientTimingPath(href, locationLike);
  if (!path || path === currentPathname) {
    return null;
  }
  const route = clientTimingRoute(path, locationLike);
  if (!route) {
    return null;
  }
  return { path, route };
}

// clientTimingDuration keeps every measurement a bounded, finite millisecond
// count. Absent, negative, and absurd values become undefined and drop out of
// the payload instead of logging a misleading number.
export function clientTimingDuration(value: number): number | undefined {
  const ms = Math.round(Number(value));
  if (!Number.isFinite(ms) || ms < 0 || ms > clientTimingMaxDurationMs) {
    return undefined;
  }
  return ms;
}

export function clientTimingBody(payload: ClientTimingSample | null | undefined): string | null {
  if (!payload || payload.v !== clientTimingVersion) {
    return null;
  }
  if (typeof payload.route !== "string" || !clientTimingRoutes.has(payload.route)) {
    return null;
  }
  if (payload.duration_ms === undefined) {
    return null;
  }
  try {
    const body = JSON.stringify(payload);
    if (body.length > clientTimingMaxPayloadBytes) {
      return null;
    }
    return body;
  } catch {
    return null;
  }
}

// sendClientTiming makes one nonblocking attempt. There is no retry and no
// fetch fallback: a duplicate sample is worse than a missing one, and either
// would add Cloud Run work during a page change.
export function sendClientTiming(payload: ClientTimingSample | null | undefined, nav: BeaconTarget | null): boolean {
  try {
    const body = clientTimingBody(payload);
    if (body === null) {
      return false;
    }
    if (!nav || typeof nav.sendBeacon !== "function") {
      return false;
    }
    nav.sendBeacon(clientTimingEndpoint, new Blob([body], { type: "application/json" }));
    return true;
  } catch {
    // Telemetry never blocks the page.
    return false;
  }
}

export type RequestFrame = (callback: FrameRequestCallback) => number;

// Two frames put the report after the swapped content has had a chance to
// paint, which is the moment a tap feels finished.
export function afterNextPaint(
  callback: () => void,
  requestFrame: RequestFrame | null = typeof requestAnimationFrame === "function"
    ? (frameCallback) => requestAnimationFrame(frameCallback)
    : null,
  setTimer: (callback: () => void, ms: number) => void = (timerCallback, ms) => {
    setTimeout(timerCallback, ms);
  },
): void {
  if (!requestFrame) {
    setTimer(callback, 0);
    return;
  }
  requestFrame(() => {
    requestFrame(() => {
      callback();
    });
  });
}

export interface ClientTimingState {
  pendingTap: ClientTimingTap | null;
  requests: WeakMap<object, ClientTimingRequest>;
}

export function createClientTimingState(): ClientTimingState {
  return { pendingTap: null, requests: new WeakMap<object, ClientTimingRequest>() };
}

// A tap start is the pointer or key press that began the interaction. It is
// held until the request it belongs to claims it, so a concurrent background
// refresh cannot use it.
export function rememberClientTimingTap(
  state: ClientTimingState,
  node: unknown,
  at: number = performance.now(),
  wall: number = Date.now(),
): void {
  if (!isElement(node)) {
    return;
  }
  const element = node.closest(clientTimingInteractiveSelector);
  if (!element) {
    return;
  }
  state.pendingTap = { element, at, wall };
}

export function takeClientTimingTap(
  state: ClientTimingState,
  owner: unknown,
  wall: number = Date.now(),
): ClientTimingTap | null {
  const tap = state.pendingTap;
  if (!tap) {
    return null;
  }
  if (wall - tap.wall > clientTimingMaxTapAgeMs) {
    state.pendingTap = null;
    return null;
  }
  // htmx reports the element that owns the request, which may be a form or a
  // target around the tapped control.
  const same =
    tap.element === owner || (isElement(owner) && (owner.contains(tap.element) || tap.element.contains(owner)));
  if (!same) {
    return null;
  }
  state.pendingTap = null;
  return tap;
}

export interface ClientTimingClaimOptions {
  requestAt: number;
  wall?: number;
  location?: LocationLike;
}

// claimClientTimingRequest gates sampling to user-initiated GET requests before
// it can claim a pending tap, so a background refresh never borrows a nearby
// pointer start.
export function claimClientTimingRequest(
  state: ClientTimingState,
  detail: HtmxEventDetail,
  options: ClientTimingClaimOptions,
): ClientTimingRequest | null {
  if (!isUserGetRequest(detail)) {
    return null;
  }
  const xhr = detail.xhr;
  if (!xhr) {
    return null;
  }
  const tap = takeClientTimingTap(state, detail.elt, options.wall ?? Date.now());
  if (!tap) {
    return null;
  }
  const route = clientTimingRoute((detail.requestConfig || {}).path || "", options.location ?? window.location);
  if (!route) {
    return null;
  }
  const request: ClientTimingRequest = { at: tap.at, requestAt: options.requestAt, route };
  state.requests.set(xhr, request);
  return request;
}

export function isSettledElementLive(target: unknown): target is Element {
  return isElement(target) && target.isConnected;
}

export function takeClientTimingNavigationStart(
  state: ClientTimingState,
  anchor: Element,
  at: number = performance.now(),
  wall: number = Date.now(),
): number {
  const tap = state.pendingTap;
  if (tap && tap.element === anchor && wall - tap.wall <= 1500) {
    state.pendingTap = null;
    return tap.at;
  }
  return at;
}

export interface ReadNavigationEnvironment {
  pathname: string;
  route: (pathname: string) => string;
  now: number;
  timeOrigin: number;
  storage: Pick<Storage, "getItem" | "removeItem"> | null;
}

// readClientTimingNavigation takes the stored start exactly once, and only
// when this page is the destination the tap named.
export function readClientTimingNavigation(env: ReadNavigationEnvironment): ClientTimingNavigationStart | null {
  let raw: string | null;
  try {
    if (!env.storage) {
      return null;
    }
    raw = env.storage.getItem(clientTimingNavigationKey);
    if (!raw) {
      return null;
    }
    env.storage.removeItem(clientTimingNavigationKey);
  } catch {
    return null;
  }
  const stored = parseJSON(raw);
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
  if (stored.path !== env.pathname) {
    return null;
  }
  if (stored.route !== env.route(env.pathname)) {
    return null;
  }
  const age = env.now - stored.wall;
  if (!(age >= 0 && age <= clientTimingMaxTapAgeMs)) {
    return null;
  }
  // The tap happened on the previous page, so its absolute start must sit at
  // or before this page's time origin, and not so far back that the sample is
  // really about something else.
  const sinceTap = env.timeOrigin - stored.at;
  if (!(sinceTap >= 0 && sinceTap <= clientTimingMaxDurationMs)) {
    return null;
  }
  return { tap: stored.at, route: stored.route };
}

export interface NavigationSampleEnvironment {
  timeOrigin: number;
  nav: PerformanceNavigationTiming | null;
  paint: PerformanceEntry | null;
}

// clientTimingNavigationSample turns navigation timing plus a buffered paint
// entry into tap-relative numbers. A browser without FCP reports DOM content
// loaded instead and says so in the basis, so the two are never mixed silently.
export function clientTimingNavigationSample(
  stored: ClientTimingNavigationStart,
  loaded: boolean,
  env: NavigationSampleEnvironment,
): ClientTimingSample | null {
  const origin = env.timeOrigin;
  const nav = env.nav;
  const paint = env.paint;
  // Every number is measured from the tap, which happened before this page
  // began, so phase timestamps add back to the absolute clock.
  const tapTo = (time: number) => clientTimingDuration(origin + Number(time) - stored.tap);
  const fcpMs = paint ? tapTo(paint.startTime) : undefined;
  const dclMs = nav ? tapTo(nav.domContentLoadedEventEnd) : undefined;
  const duration = fcpMs === undefined ? dclMs : fcpMs;
  if (duration === undefined) {
    return null;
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
  return sample;
}

export function clientTimingPaintEntry(perf: Performance): PerformanceEntry | null {
  if (typeof perf.getEntriesByType !== "function") {
    return null;
  }
  for (const entry of perf.getEntriesByType("paint")) {
    if (entry && entry.name === "first-contentful-paint") {
      return entry;
    }
  }
  return null;
}

export function clientTimingNavigationEntry(perf: Performance): PerformanceNavigationTiming | null {
  if (typeof perf.getEntriesByType !== "function") {
    return null;
  }
  const entries = perf.getEntriesByType("navigation");
  return entries && entries.length > 0 ? (entries[0] as PerformanceNavigationTiming) : null;
}

export interface ClientTimingInitOptions {
  doc?: Document;
  win?: Window;
  storage?: Pick<Storage, "getItem" | "setItem" | "removeItem"> | null;
  perf?: Performance;
  nav?: BeaconTarget | null;
}

export function initClientTiming(ctx: ClientContext, options: ClientTimingInitOptions = {}): void {
  const doc = options.doc ?? document;
  const win = options.win ?? window;
  const storage =
    options.storage !== undefined ? options.storage : typeof sessionStorage === "undefined" ? null : sessionStorage;
  const perf = options.perf ?? performance;
  const nav =
    options.nav !== undefined
      ? options.nav
      : typeof navigator === "undefined" || typeof navigator.sendBeacon !== "function"
        ? null
        : navigator;
  const state = createClientTimingState();
  const nowPerf = () => perf.now();
  const nowWall = () => Date.now();

  doc.addEventListener(
    "pointerdown",
    (event) => {
      if (typeof event.button === "number" && event.button !== 0) {
        return;
      }
      rememberClientTimingTap(state, event.target, nowPerf(), nowWall());
    },
    { capture: true, passive: true },
  );

  // Typing a search is an interaction too, so a plain character counts as the
  // start of the request it eventually sends.
  doc.addEventListener(
    "keydown",
    (event) => {
      if (event.metaKey || event.ctrlKey || event.altKey) {
        return;
      }
      const key = typeof event.key === "string" ? event.key : "";
      if (key.length !== 1 && key !== "Enter" && key !== " ") {
        return;
      }
      rememberClientTimingTap(state, event.target, nowPerf(), nowWall());
    },
    { capture: true },
  );

  ctx.bus.on(
    "htmx:beforeRequest",
    (_event, detail: HtmxEventDetail) => {
      claimClientTimingRequest(state, detail, {
        requestAt: nowPerf(),
        wall: nowWall(),
        location: win.location,
      });
    },
    { target: "body" },
  );

  ctx.bus.on("htmx:afterSwap", (event, detail: HtmxEventDetail) => {
    const xhr = detail.xhr;
    const pending = xhr ? state.requests.get(xhr) : null;
    if (!pending) {
      return;
    }
    if (xhr && typeof xhr === "object") {
      state.requests.delete(xhr);
    }

    // htmx dispatches this on each settled element, which is connected even when
    // an outerHTML swap replaced detail.target with the new node. The request
    // target itself is usually detached by now, so it cannot decide liveness.
    if (!isSettledElementLive(event.target)) {
      return;
    }

    afterNextPaint(() => {
      sendClientTiming(
        {
          v: clientTimingVersion,
          kind: "htmx",
          route: pending.route,
          basis: "swap-paint",
          duration_ms: clientTimingDuration(nowPerf() - pending.at),
          request_ms: clientTimingDuration(nowPerf() - pending.requestAt),
        },
        nav,
      );
    });
  });

  // A request that never swapped — an error, a 204, or an aborted swap — leaves
  // no sample behind.
  ctx.bus.on(
    "htmx:afterRequest",
    (_event, detail: HtmxEventDetail) => {
      const xhr = detail.xhr;
      if (xhr && typeof xhr === "object") {
        state.requests.delete(xhr);
      }
    },
    { target: "body" },
  );

  doc.addEventListener("click", (event) => {
    const clickEvent = event as MouseEvent;
    // Bubble phase, after the app's own handlers, so a handled control that
    // cancelled its default is never mistaken for a page load.
    if (clickEvent.defaultPrevented) {
      return;
    }
    if (
      clickEvent.button !== 0 ||
      clickEvent.metaKey ||
      clickEvent.ctrlKey ||
      clickEvent.shiftKey ||
      clickEvent.altKey
    ) {
      return;
    }
    const target = isElement(clickEvent.target) ? clickEvent.target : null;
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
    const destination = clientTimingNavigationDestination(href, win.location.pathname, win.location);
    if (!destination) {
      return;
    }

    const at = takeClientTimingNavigationStart(state, anchor, nowPerf(), nowWall());
    try {
      storage?.setItem(
        clientTimingNavigationKey,
        JSON.stringify({
          at: perf.timeOrigin + at,
          wall: nowWall(),
          path: destination.path,
          route: destination.route,
        }),
      );
    } catch {
      // A browser that refuses storage simply reports no navigation sample.
    }
  });

  const startNavigation = () => {
    const stored = readClientTimingNavigation({
      pathname: win.location.pathname,
      route: (pathname) => clientTimingRoute(pathname, win.location),
      now: nowWall(),
      timeOrigin: perf.timeOrigin,
      storage,
    });
    if (!stored) {
      return;
    }

    let reported = false;
    const report = () => {
      if (reported) {
        return;
      }
      reported = true;
      const sample = clientTimingNavigationSample(stored, doc.readyState === "complete", {
        timeOrigin: perf.timeOrigin,
        nav: clientTimingNavigationEntry(perf),
        paint: clientTimingPaintEntry(perf),
      });
      if (sample) {
        sendClientTiming(sample, nav);
      }
    };

    if (doc.readyState === "complete") {
      report();
      return;
    }
    win.addEventListener("load", report, { once: true });
    // A slow image or an open stream can push load out past the moment the person
    // cares about, so report what has painted after a few seconds either way.
    setTimeout(report, 5000);
  };

  if (doc.readyState === "loading") {
    doc.addEventListener("DOMContentLoaded", startNavigation, { once: true });
  } else {
    startNavigation();
  }
}
