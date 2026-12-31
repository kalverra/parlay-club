import assert from "node:assert/strict";
import { test } from "node:test";

import { FakeDocument, FakeElement } from "../../core/fake-dom.ts";
import { withGlobals } from "../../core/test-globals.ts";
import {
  createEngagementTracker,
  engagementActivityEvents,
  engagementBody,
  engagementEndpoint,
  engagementIdleTimeoutMs,
  engagementMaxBeaconActiveMs,
  recordEngagementTap,
  sendEngagement,
} from "./engagement.ts";

class FakeWindow {
  location: { pathname: string };
  listeners = new Map<string, Array<(event: Event) => void>>();

  constructor(pathname: string) {
    this.location = { pathname };
  }

  addEventListener(type: string, listener: (event: Event) => void): void {
    const list = this.listeners.get(type) ?? [];
    list.push(listener);
    this.listeners.set(type, list);
  }

  dispatch(type: string, event: Event): void {
    for (const listener of [...(this.listeners.get(type) ?? [])]) {
      listener(event);
    }
  }
}

function fakeClock(start = 1000) {
  let now = start;
  let nextID = 1;
  const timers = new Map<number, { at: number; callback: () => void }>();

  return {
    now: () => now,
    setTimer(callback: () => void, ms: number): number {
      const id = nextID++;
      timers.set(id, { at: now + Math.max(0, ms), callback });
      return id;
    },
    clearTimer(handle: unknown): void {
      timers.delete(handle as number);
    },
    advance(ms: number): void {
      const target = now + ms;
      for (;;) {
        let next: { id: number; at: number; callback: () => void } | null = null;
        for (const [id, timer] of timers) {
          if (timer.at <= target && (next === null || timer.at < next.at)) {
            next = { id, at: timer.at, callback: timer.callback };
          }
        }
        if (next === null) {
          break;
        }
        timers.delete(next.id);
        now = next.at;
        next.callback();
      }
      now = target;
    },
  };
}

interface SentEngagement {
  path: string;
  activeMS: number;
  taps: Record<string, number>;
}

function trackerFixture(pathname = "/slips/1", start = 1000) {
  const clock = fakeClock(start);
  const doc = new FakeDocument();
  const win = new FakeWindow(pathname);
  const sent: SentEngagement[] = [];
  const tracker = createEngagementTracker({
    doc: doc as unknown as Document,
    win: win as unknown as Window,
    location: win.location as unknown as Pick<Location, "pathname">,
    nav: null,
    now: () => clock.now(),
    setTimer: (callback, ms) => clock.setTimer(callback, ms),
    clearTimer: (handle) => clock.clearTimer(handle),
    sendBeacon(path, activeMS, taps) {
      sent.push({ path, activeMS, taps });
    },
  });
  return { tracker, doc, win, clock, sent };
}

function letterName(index: number): string {
  let value = index;
  let name = "";
  do {
    name = String.fromCharCode(97 + (value % 26)) + name;
    value = Math.floor(value / 26) - 1;
  } while (value >= 0);
  return name;
}

void test("engagement tracks active time, idles out, and sends bounded fields", () => {
  const { tracker, doc, clock, sent } = trackerFixture();
  tracker.startTracking();

  for (const eventName of engagementActivityEvents) {
    assert.ok((doc.listeners.get(eventName)?.length ?? 0) > 0, `${eventName} listener is registered`);
  }

  clock.advance(10_000);
  doc.dispatch("pointerdown", { type: "pointerdown" } as Event);
  clock.advance(engagementIdleTimeoutMs);

  assert.equal(sent.length, 1);
  assert.deepEqual(sent[0], { path: "/slips/1", activeMS: 190_000, taps: {} });
  const body = engagementBody(sent[0].path, sent[0].activeMS, sent[0].taps);
  assert.ok(body);
  assert.deepEqual(JSON.parse(body), { v: 1, path: "/slips/1", active_ms: 190_000, taps: {} });
});

void test("engagement flushes every five active minutes and on hide or pagehide", () => {
  const visible = trackerFixture();
  visible.tracker.startTracking();
  visible.clock.advance(2 * 60 * 1000);
  visible.doc.dispatch("pointerdown", { type: "pointerdown" } as Event);
  visible.clock.advance(2 * 60 * 1000);
  visible.doc.dispatch("pointerdown", { type: "pointerdown" } as Event);
  visible.clock.advance(60_000);
  assert.equal(visible.sent.length, 1);
  assert.equal(visible.sent[0].activeMS, 300_000);

  visible.clock.advance(60_000);
  visible.doc.hidden = true;
  visible.doc.dispatch("visibilitychange", { type: "visibilitychange" } as Event);
  assert.equal(visible.sent.length, 2);
  assert.equal(visible.sent[1].activeMS, 60_000);

  visible.clock.advance(1000);
  visible.doc.dispatch("pointerdown", { type: "pointerdown" } as Event);
  visible.doc.hidden = false;
  visible.doc.dispatch("visibilitychange", { type: "visibilitychange" } as Event);
  visible.clock.advance(500);
  assert.equal(visible.sent.length, 2, "activity while hidden never starts a new active span");

  const hidden = trackerFixture();
  hidden.tracker.startTracking();
  hidden.clock.advance(1000);
  hidden.win.dispatch("pagehide", { type: "pagehide" } as Event);
  assert.equal(hidden.sent.length, 1);
  assert.equal(hidden.sent[0].activeMS, 1000);
});

void test("engagement chunks long active spans and sends taps only in the first beacon", () => {
  let now = 1000;
  const doc = new FakeDocument();
  const win = new FakeWindow("/slips/7/pick");
  const sent: SentEngagement[] = [];
  const tracker = createEngagementTracker({
    doc: doc as unknown as Document,
    win: win as unknown as Window,
    location: win.location as unknown as Pick<Location, "pathname">,
    nav: null,
    now: () => now,
    setTimer: () => 0,
    clearTimer: () => {},
    sendBeacon(path, activeMS, taps) {
      sent.push({ path, activeMS, taps });
    },
  });

  withGlobals({ Element: FakeElement }, () => {
    tracker.startTracking();
    now += 11 * 60 * 1000;
    const button = new FakeElement("BUTTON");
    button.setAttribute("data-track", "open-tray");
    doc.dispatch("click", { type: "click", target: button } as unknown as Event);
    tracker.flush();
  });

  assert.equal(sent.length, 2);
  assert.equal(sent[0].activeMS, engagementMaxBeaconActiveMs);
  assert.equal(sent[1].activeMS, 60_000);
  assert.deepEqual(sent[0].taps, { "open-tray": 1 });
  assert.deepEqual(sent[1].taps, {});
});

void test("engagement counts selects on change only and other controls on click only", () => {
  const { tracker, doc, sent } = trackerFixture();
  const select = new FakeElement("SELECT");
  select.setAttribute("data-track", "cycle-theme");
  const button = new FakeElement("BUTTON");
  button.setAttribute("data-track", "open-tray");

  withGlobals({ Element: FakeElement }, () => {
    tracker.startTracking();
    doc.dispatch("click", { type: "click", target: select } as unknown as Event);
    doc.dispatch("change", { type: "change", target: button } as unknown as Event);
    doc.dispatch("click", { type: "click", target: button } as unknown as Event);
    doc.dispatch("change", { type: "change", target: select } as unknown as Event);
    tracker.flush();
  });

  assert.equal(sent.length, 1);
  assert.deepEqual(sent[0].taps, { "cycle-theme": 1, "open-tray": 1 });
});

void test("engagement caps tap names, counts, and payload size", () => {
  const taps = new Map<string, number>();
  for (let index = 0; index < 40; index += 1) {
    assert.equal(recordEngagementTap(taps, letterName(index)), true);
  }
  assert.equal(recordEngagementTap(taps, letterName(40)), false, "distinct taps stop at forty");
  assert.equal(recordEngagementTap(taps, "Bad Name"), false);
  assert.equal(recordEngagementTap(taps, "tap_1"), false);
  assert.equal(recordEngagementTap(taps, ""), false);
  assert.equal(recordEngagementTap(taps, undefined), false);

  const repeated = new Map<string, number>();
  for (let index = 0; index < 200; index += 1) {
    assert.equal(recordEngagementTap(repeated, "open-tray"), true);
  }
  assert.equal(repeated.get("open-tray"), 200);
  assert.equal(recordEngagementTap(repeated, "open-tray"), false, "one tap stops at two hundred");

  assert.equal(engagementBody("https://example.com/slips/1", 0, {}), null);
  assert.equal(engagementBody(`/${"x".repeat(4000)}`, 0, {}), null);
  const body = engagementBody("/slips/1", 1234.6, { "open-tray": 1 });
  assert.ok(body);
  assert.deepEqual(JSON.parse(body), {
    v: 1,
    path: "/slips/1",
    active_ms: 1235,
    taps: { "open-tray": 1 },
  });
});

void test("sendEngagement posts one JSON blob to the beacon endpoint", () => {
  const calls: Array<{ url: string; data?: Blob }> = [];
  const nav = {
    sendBeacon(url: string, data?: Blob): boolean {
      calls.push({ url, data });
      return true;
    },
  };

  assert.equal(sendEngagement("/slips/1", 500, { "open-tray": 1 }, nav), true);
  assert.equal(calls.length, 1);
  assert.equal(calls[0].url, engagementEndpoint);
  assert.equal(calls[0].data?.type, "application/json");
  assert.equal(
    sendEngagement(
      "/slips/1",
      500,
      {},
      {
        sendBeacon() {
          throw new Error("refused");
        },
      },
    ),
    false,
  );
});
