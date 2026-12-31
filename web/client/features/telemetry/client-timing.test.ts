import assert from "node:assert/strict";
import { test } from "node:test";

import { FakeElement } from "../../core/fake-dom.ts";
import { withGlobals } from "../../core/test-globals.ts";
import {
  afterNextPaint,
  claimClientTimingRequest,
  clientTimingBody,
  clientTimingDuration,
  clientTimingEndpoint,
  clientTimingMaxDurationMs,
  clientTimingMaxPayloadBytes,
  clientTimingMaxTapAgeMs,
  clientTimingNavigationDestination,
  clientTimingNavigationKey,
  clientTimingNavigationSample,
  clientTimingPath,
  clientTimingRoute,
  clientTimingRouteLabels,
  clientTimingRoutes,
  createClientTimingState,
  isSettledElementLive,
  readClientTimingNavigation,
  rememberClientTimingTap,
  sendClientTiming,
  takeClientTimingNavigationStart,
  takeClientTimingTap,
} from "./client-timing.ts";
import type { ClientTimingSample } from "./client-timing.ts";

const ORIGIN = "https://parlay.example";

function locationFor(pathname: string): { href: string; origin: string; pathname: string } {
  return { href: `${ORIGIN}${pathname}`, origin: ORIGIN, pathname };
}

function memoryStorage() {
  const data = new Map<string, string>();
  return {
    data,
    getItem: (key: string) => data.get(key) ?? null,
    setItem: (key: string, value: string) => {
      data.set(key, value);
    },
    removeItem: (key: string) => {
      data.delete(key);
    },
  };
}

void test("client timing route labels are canonical and match every browser pattern", () => {
  const expected = [
    "/",
    "/groups/{id}/week",
    "/record",
    "/record/parts/{part}",
    "/record/members/{id}",
    "/record/members/{id}/parts/{part}",
    "/build",
    "/games",
    "/games/{id}/props",
    "/players/{id}",
    "/slips/draft",
    "/slips/new",
    "/slips/new/games",
    "/slips/{id}",
    "/slips/{id}/pick",
    "/slips/{id}/pick/results",
    "/slips/{id}/pick/slate",
    "/slips/{id}/pick/detail",
    "/slips/{id}/pick/signals",
    "/slips/{id}/pick/signals/list",
    "/slips/{id}/pick/swap",
    "/slips/{id}/pick/dock",
    "/slips/{id}/pick/players/{id}",
    "/slips/{id}/tray",
    "/slips/{id}/panel",
    "/slips/{id}/pairs",
    "/slips/{id}/highlights",
    "/slips/{id}/export",
    "/slips/{id}/activity",
    "/slips/{id}/share-card",
    "/slips/{id}/wagers/me",
  ];
  assert.deepEqual([...clientTimingRouteLabels], expected);
  assert.equal(clientTimingRoutes.size, expected.length);
  for (const label of expected) {
    assert.ok(clientTimingRoutes.has(label), `route set holds ${label}`);
    assert.doesNotMatch(label, /\/\d/, "no canonical label carries a raw ID");
  }

  const samples: Array<[string, string]> = [
    ["/", "/"],
    ["/groups/42/week", "/groups/{id}/week"],
    ["/record", "/record"],
    ["/record/parts/graded", "/record/parts/{part}"],
    ["/record/members/7", "/record/members/{id}"],
    ["/record/members/7/parts/closest", "/record/members/{id}/parts/{part}"],
    ["/build", "/build"],
    ["/games", "/games"],
    ["/games/401873038/props", "/games/{id}/props"],
    ["/players/3139477", "/players/{id}"],
    ["/slips/draft", "/slips/draft"],
    ["/slips/new", "/slips/new"],
    ["/slips/new/games", "/slips/new/games"],
    ["/slips/12", "/slips/{id}"],
    ["/slips/12/pick", "/slips/{id}/pick"],
    ["/slips/12/pick/results", "/slips/{id}/pick/results"],
    ["/slips/12/pick/slate", "/slips/{id}/pick/slate"],
    ["/slips/12/pick/detail", "/slips/{id}/pick/detail"],
    ["/slips/12/pick/signals", "/slips/{id}/pick/signals"],
    ["/slips/12/pick/signals/list", "/slips/{id}/pick/signals/list"],
    ["/slips/12/pick/swap", "/slips/{id}/pick/swap"],
    ["/slips/12/pick/dock", "/slips/{id}/pick/dock"],
    ["/slips/12/pick/players/3139477", "/slips/{id}/pick/players/{id}"],
    ["/slips/12/tray", "/slips/{id}/tray"],
    ["/slips/12/panel", "/slips/{id}/panel"],
    ["/slips/12/pairs", "/slips/{id}/pairs"],
    ["/slips/12/highlights", "/slips/{id}/highlights"],
    ["/slips/12/export", "/slips/{id}/export"],
    ["/slips/12/activity", "/slips/{id}/activity"],
    ["/slips/12/share-card", "/slips/{id}/share-card"],
    ["/slips/12/wagers/me", "/slips/{id}/wagers/me"],
  ];
  for (const [path, label] of samples) {
    const location = locationFor(path);
    assert.equal(clientTimingRoute(path, location), label, `${path} maps to ${label}`);
    assert.equal(clientTimingRoute(`${ORIGIN}${path}`, location), label, `${path} URL maps to ${label}`);
  }

  const location = locationFor("/slips/12/pick");
  assert.equal(clientTimingRoute("/admin", location), "");
  assert.equal(clientTimingRoute("https://other.example/slips/12", location), "");
  assert.equal(clientTimingPath("", location), "");
  assert.equal(clientTimingPath("/slips/12?tab=all", location), "/slips/12");
});

void test("client timing durations and payload bodies enforce the bound", () => {
  assert.equal(clientTimingDuration(12.6), 13);
  assert.equal(clientTimingDuration(-1), undefined);
  assert.equal(clientTimingDuration(Number.NaN), undefined);
  assert.equal(clientTimingDuration(clientTimingMaxDurationMs + 1), undefined);

  const sample: ClientTimingSample = {
    v: 1,
    kind: "htmx",
    route: "/slips/{id}/pick/results",
    basis: "swap-paint",
    duration_ms: 120,
    request_ms: 90,
  };
  const body = clientTimingBody(sample);
  assert.ok(body);
  assert.deepEqual(JSON.parse(body), sample);

  assert.equal(clientTimingBody({ ...sample, v: 2 }), null);
  assert.equal(clientTimingBody({ ...sample, route: "/slips/12/pick" }), null);
  assert.equal(clientTimingBody({ ...sample, duration_ms: undefined }), null);
  const oversized = { ...sample, extra: "x".repeat(clientTimingMaxPayloadBytes) } as unknown as ClientTimingSample;
  assert.equal(clientTimingBody(oversized), null);
});

void test("sendClientTiming posts one JSON blob and never retries", () => {
  const calls: Array<{ url: string; data?: Blob }> = [];
  const nav = {
    sendBeacon(url: string, data?: Blob): boolean {
      calls.push({ url, data });
      return true;
    },
  };
  const sample: ClientTimingSample = {
    v: 1,
    kind: "navigation",
    route: "/groups/{id}/week",
    basis: "fcp",
    duration_ms: 400,
  };

  assert.equal(sendClientTiming(sample, nav), true);
  assert.equal(calls.length, 1);
  assert.equal(calls[0].url, clientTimingEndpoint);
  assert.equal(calls[0].data?.type, "application/json");

  const oversized = { ...sample, extra: "x".repeat(clientTimingMaxPayloadBytes) } as unknown as ClientTimingSample;
  assert.equal(sendClientTiming(oversized, nav), false);
  assert.equal(calls.length, 1, "an oversized sample sends nothing");
  assert.equal(sendClientTiming(sample, null), false);
});

void test("client timing tap pairing matches the request owner and drops stale taps", () => {
  withGlobals({ Element: FakeElement }, () => {
    const state = createClientTimingState();
    const button = new FakeElement("BUTTON");
    button.setAttribute("hx-get", "/slips/1/tray");
    const icon = new FakeElement("SPAN");
    button.appendChild(icon);
    const wrapper = new FakeElement("DIV");
    wrapper.appendChild(button);
    const unrelated = new FakeElement("DIV");

    rememberClientTimingTap(state, icon, 100, 2000);
    assert.ok(state.pendingTap);
    assert.equal(state.pendingTap.element, button);
    assert.equal(takeClientTimingTap(state, unrelated, 2500), null);
    assert.ok(state.pendingTap, "an unrelated request leaves the pending tap in place");
    const taken = takeClientTimingTap(state, wrapper, 2500);
    assert.deepEqual(taken, { element: button, at: 100, wall: 2000 });
    assert.equal(state.pendingTap, null);

    rememberClientTimingTap(state, button, 50, 3000);
    assert.equal(takeClientTimingTap(state, icon, 3100)?.at, 50);
    rememberClientTimingTap(state, button, 50, 3000);
    assert.equal(takeClientTimingTap(state, button, 3000 + clientTimingMaxTapAgeMs + 1), null);
    assert.equal(state.pendingTap, null, "an expired tap is cleared");

    rememberClientTimingTap(state, new FakeElement("DIV"), 10, 4000);
    assert.equal(state.pendingTap, null, "a node outside the interactive selector is ignored");
  });
});

void test("client timing claims only user-initiated get requests", () => {
  withGlobals({ Element: FakeElement }, () => {
    const state = createClientTimingState();
    const button = new FakeElement("BUTTON");
    button.setAttribute("hx-get", "/slips/1/tray");
    const location = locationFor("/slips/1/pick");

    rememberClientTimingTap(state, button, 100, 1000);
    const background = claimClientTimingRequest(
      state,
      {
        xhr: {},
        elt: button as unknown as Element,
        requestConfig: { verb: "get", path: "/slips/1/tray", triggeringEvent: { type: "refresh" } },
      },
      { requestAt: 1100, wall: 1200, location },
    );
    assert.equal(background, null);
    assert.ok(state.pendingTap, "a background refresh leaves the tap for the user request");

    const xhr = {};
    const claimed = claimClientTimingRequest(
      state,
      {
        xhr,
        elt: button as unknown as Element,
        requestConfig: { verb: "get", path: "/slips/1/tray", triggeringEvent: { type: "click" } },
      },
      { requestAt: 1100, wall: 1200, location },
    );
    assert.deepEqual(claimed, { at: 100, requestAt: 1100, route: "/slips/{id}/tray" });
    assert.equal(state.requests.get(xhr), claimed);
    assert.equal(state.pendingTap, null);

    rememberClientTimingTap(state, button, 100, 2000);
    assert.equal(
      claimClientTimingRequest(
        state,
        {
          xhr: {},
          elt: button as unknown as Element,
          requestConfig: { verb: "post", path: "/slips/1/tray", triggeringEvent: { type: "click" } },
        },
        { requestAt: 2100, wall: 2200, location },
      ),
      null,
    );
    assert.ok(state.pendingTap, "a write request leaves the tap in place");
  });
});

void test("client timing navigations consume a recent matching tap start", () => {
  withGlobals({ Element: FakeElement }, () => {
    const state = createClientTimingState();
    const anchor = new FakeElement("A");
    anchor.setAttribute("href", "/groups/1/week");
    const element = anchor as unknown as Element;
    rememberClientTimingTap(state, anchor, 100, 2000);
    assert.equal(takeClientTimingNavigationStart(state, element, 555, 3500), 100);
    assert.equal(state.pendingTap, null);

    rememberClientTimingTap(state, anchor, 100, 2000);
    assert.equal(takeClientTimingNavigationStart(state, element, 555, 3501), 555);
    assert.ok(state.pendingTap, "an old tap is not consumed by the navigation");
  });
});

void test("settled element liveness follows the connected swapped element", () => {
  withGlobals({ Element: FakeElement }, () => {
    const element = new FakeElement("DIV");
    assert.equal(isSettledElementLive(element), true);
    element.isConnected = false;
    assert.equal(isSettledElementLive(element), false);
    assert.equal(isSettledElementLive(null), false);
    assert.equal(isSettledElementLive({}), false);
  });
});

void test("afterNextPaint waits two frames or falls back to a zero timer", () => {
  const frames: Array<FrameRequestCallback> = [];
  let calls = 0;
  afterNextPaint(
    () => {
      calls += 1;
    },
    (callback) => {
      frames.push(callback);
      return frames.length;
    },
    () => {},
  );
  assert.equal(calls, 0);
  frames.shift()?.(0);
  assert.equal(calls, 0, "one frame is not enough");
  frames.shift()?.(0);
  assert.equal(calls, 1);

  const timers: Array<{ callback: () => void; ms: number }> = [];
  afterNextPaint(
    () => {
      calls += 1;
    },
    null,
    (callback, ms) => {
      timers.push({ callback, ms });
    },
  );
  assert.equal(timers.length, 1);
  assert.equal(timers[0].ms, 0);
  timers[0].callback();
  assert.equal(calls, 2);
});

void test("client timing navigation ignores same-path links and unknown routes", () => {
  const location = locationFor("/slips/12/pick");
  assert.deepEqual(clientTimingNavigationDestination("/slips/12/pick", "/slips/12/pick", location), null);
  assert.deepEqual(clientTimingNavigationDestination("#comments", "/slips/12/pick", location), null);
  assert.equal(clientTimingNavigationDestination("/admin", "/slips/12/pick", location), null);
  assert.deepEqual(clientTimingNavigationDestination("/slips/12/tray", "/slips/12/pick", location), {
    path: "/slips/12/tray",
    route: "/slips/{id}/tray",
  });
});

void test("client timing navigation samples fall back from FCP to DCL", () => {
  const stored = { tap: 9500, route: "/groups/{id}/week" };
  const nav = {
    responseStart: 300,
    responseEnd: 360,
    domContentLoadedEventEnd: 700,
    loadEventEnd: 1200,
  } as unknown as PerformanceNavigationTiming;

  const withPaint = clientTimingNavigationSample(stored, true, {
    timeOrigin: 10_000,
    nav,
    paint: { name: "first-contentful-paint", startTime: 600 } as PerformanceEntry,
  });
  assert.deepEqual(withPaint, {
    v: 1,
    kind: "navigation",
    route: "/groups/{id}/week",
    basis: "fcp",
    duration_ms: 1100,
    fcp_ms: 1100,
    response_start_ms: 800,
    response_download_ms: 60,
    dom_content_loaded_ms: 1200,
    load_ms: 1700,
  });

  const withDcl = clientTimingNavigationSample(stored, false, {
    timeOrigin: 10_000,
    nav,
    paint: null,
  });
  assert.deepEqual(withDcl, {
    v: 1,
    kind: "navigation",
    route: "/groups/{id}/week",
    basis: "dcl",
    duration_ms: 1200,
    response_start_ms: 800,
    response_download_ms: 60,
    dom_content_loaded_ms: 1200,
  });

  assert.equal(clientTimingNavigationSample(stored, true, { timeOrigin: 10_000, nav: null, paint: null }), null);
});

void test("readClientTimingNavigation consumes one valid stored start", () => {
  const pathname = "/slips/42/pick";
  const location = locationFor(pathname);
  const route = (path: string) => clientTimingRoute(path, location);
  const valid = JSON.stringify({
    at: 9500,
    wall: 99_000,
    path: pathname,
    route: "/slips/{id}/pick",
  });

  const storage = memoryStorage();
  storage.setItem(clientTimingNavigationKey, valid);
  assert.deepEqual(readClientTimingNavigation({ pathname, route, now: 100_000, timeOrigin: 10_000, storage }), {
    tap: 9500,
    route: "/slips/{id}/pick",
  });
  assert.equal(storage.data.has(clientTimingNavigationKey), false, "the stored start is consumed once");
  assert.equal(readClientTimingNavigation({ pathname, route, now: 100_000, timeOrigin: 10_000, storage }), null);

  const cases: string[] = [
    "not json",
    JSON.stringify({ at: 9500, wall: 99_000, path: "/slips/42/tray", route: "/slips/{id}/pick" }),
    JSON.stringify({ at: 9500, wall: 99_000, path: pathname, route: "/slips/{id}/tray" }),
    JSON.stringify({ at: 9500, wall: 99_000 - clientTimingMaxTapAgeMs - 1, path: pathname, route: "/slips/{id}/pick" }),
    JSON.stringify({ at: 10_001, wall: 99_000, path: pathname, route: "/slips/{id}/pick" }),
    JSON.stringify({
      at: 10_000 - clientTimingMaxDurationMs - 1,
      wall: 99_000,
      path: pathname,
      route: "/slips/{id}/pick",
    }),
  ];
  for (const raw of cases) {
    const badStorage = memoryStorage();
    badStorage.setItem(clientTimingNavigationKey, raw);
    assert.equal(
      readClientTimingNavigation({ pathname, route, now: 100_000, timeOrigin: 10_000, storage: badStorage }),
      null,
      `rejects stored start ${raw}`,
    );
    assert.equal(badStorage.data.has(clientTimingNavigationKey), false, "a rejected start is still consumed");
  }
});
