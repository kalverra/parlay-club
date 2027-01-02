import assert from "node:assert/strict";
import { test } from "node:test";

import type { StorageLike } from "../core/storage.ts";
import { withGlobals } from "../core/test-globals.ts";
import {
  DOCK_QUIET_MS,
  DOCK_STRIP_DRAG_PX,
  applyDockState,
  clearDockQuietTimer,
  createDockState,
  dockReservePixels,
  dockSeenStorageKey,
  markDockSeen,
  measureDockReserve,
  observeDockReserve,
  readDockSeen,
  shouldSuppressDockStripClick,
  syncDockTilesOverflow,
  syncPickDockPulse,
  toggleDockState,
  writeDockSeen,
} from "./dock.ts";

class FakeStorage implements StorageLike {
  data = new Map<string, string>();
  getItem(key: string): string | null {
    return this.data.has(key) ? (this.data.get(key) ?? null) : null;
  }
  setItem(key: string, value: string): void {
    this.data.set(key, value);
  }
  removeItem(key: string): void {
    this.data.delete(key);
  }
}

class FakeStyle {
  values = new Map<string, string>();
  setProperty(name: string, value: string): void {
    this.values.set(name, value);
  }
  removeProperty(name: string): void {
    this.values.delete(name);
  }
  getPropertyValue(name: string): string {
    return this.values.get(name) ?? "";
  }
}

class FakeRect {
  height: number;
  constructor(height: number) {
    this.height = height;
  }
  getBoundingClientRect() {
    return { height: this.height };
  }
}

class FakeDock extends FakeRect {
  attrs = new Map<string, string>();
  id = "";
  isConnected = true;
  classes = new Set<string>();
  offsetWidth = 100;
  listeners = new Map<string, () => void>();
  classList = {
    add: (name: string) => this.classes.add(name),
    remove: (name: string) => this.classes.delete(name),
    contains: (name: string) => this.classes.has(name),
  };
  bar: FakeDock | null = null;
  toggle: FakeDock | null = null;

  constructor(height: number, attrs: Record<string, string> = {}) {
    super(height);
    for (const [key, value] of Object.entries(attrs)) this.attrs.set(key, value);
  }
  getAttribute(name: string): string | null {
    return this.attrs.get(name) ?? null;
  }
  setAttribute(name: string, value: string): void {
    this.attrs.set(name, value);
  }
  querySelector(selector: string): FakeDock | null {
    if (selector === ".ui-dock-bar") return this.bar;
    if (selector === "[data-dock-toggle]") return this.toggle;
    return null;
  }
  addEventListener(type: string, listener: () => void): void {
    this.listeners.set(type, listener);
  }
}

function makeDoc(options: { dock?: FakeDock | null; tab?: FakeDock | null } = {}) {
  const documentElement = { style: new FakeStyle() };
  return {
    documentElement,
    querySelector(selector: string) {
      if (selector === ".ui-pick-dock") return options.dock ?? null;
      if (selector === "nav.ui-tab-bar") return options.tab ?? null;
      return null;
    },
    getElementById(id: string) {
      return id === "pick-dock" && options.dock ? options.dock : null;
    },
  };
}

void test("dockReservePixels rounds the bar, tab bar, and one root font line up", () => {
  assert.equal(dockReservePixels(60, 40, 16), 116);
  assert.equal(dockReservePixels(60.2, 40.1, 16.4), 117);
  assert.equal(dockReservePixels(0, 0, 16), 16);
});

void test("measureDockReserve measures the dock root and shrinks when slim", () => {
  const bar = new FakeDock(64);
  const dock = new FakeDock(108);
  dock.bar = bar;
  const tab = new FakeDock(48);
  const doc = makeDoc({ dock, tab });
  measureDockReserve(doc as unknown as Document, () => "16px");
  assert.equal(doc.documentElement.style.getPropertyValue("--dock-reserve"), "172px");

  // Slimming the dock shrinks its measured root height and updates --dock-reserve.
  dock.height = 44;
  measureDockReserve(doc as unknown as Document, () => "16px");
  assert.equal(doc.documentElement.style.getPropertyValue("--dock-reserve"), "108px");

  const noDock = makeDoc();
  measureDockReserve(noDock as unknown as Document, () => "16px");
  assert.equal(noDock.documentElement.style.getPropertyValue("--dock-reserve"), "");

  const unmeasured = makeDoc({ dock: new FakeDock(0) });
  unmeasured.documentElement.style.setProperty("--dock-reserve", "99px");
  measureDockReserve(unmeasured as unknown as Document, () => "16px");
  assert.equal(unmeasured.documentElement.style.getPropertyValue("--dock-reserve"), "99px");
});

void test("observeDockReserve measures and wires a ResizeObserver to the dock root and tab bar", () => {
  const bar = new FakeDock(64);
  const dock = new FakeDock(108);
  dock.bar = bar;
  const tab = new FakeDock(48);
  const doc = makeDoc({ dock, tab });
  const observed: unknown[] = [];
  const unobserved: unknown[] = [];
  let created = 0;
  class FakeResizeObserver {
    constructor(callback: ResizeObserverCallback) {
      void callback;
      created += 1;
    }
    observe(element: Element): void {
      observed.push(element);
    }
    unobserve(element: Element): void {
      unobserved.push(element);
    }
    disconnect(): void {}
  }
  const state = createDockState();
  withGlobals({ ResizeObserver: FakeResizeObserver, getComputedStyle: () => ({ fontSize: "16px" }) }, () => {
    observeDockReserve(state, doc as unknown as Document);
    observeDockReserve(state, doc as unknown as Document);
  });
  assert.equal(created, 1, "one observer lives for the page");
  assert.deepEqual(observed, [dock, tab]);
  assert.deepEqual(unobserved, []);
  assert.equal(doc.documentElement.style.getPropertyValue("--dock-reserve"), "172px");
  assert.equal(state.observedDock, dock as unknown as Element);
  assert.equal(state.observedTabBar, tab as unknown as Element);
});

void test("syncPickDockPulse pulses the dock only when the picked count changes", () => {
  const dock = new FakeDock(64, { "data-dock-picked": "2" });
  const doc = makeDoc({ dock });
  const state = createDockState();

  withGlobals({ Element: FakeDock, HTMLElement: FakeDock }, () => {
    syncPickDockPulse(state, doc as unknown as Document, doc as unknown as Document);
    assert.equal(state.lastPickedCount, 2);
    assert.equal(dock.classes.has("ui-confirm-pulse"), false);

    syncPickDockPulse(state, doc as unknown as Document, doc as unknown as Document);
    assert.equal(dock.classes.has("ui-confirm-pulse"), false, "an unchanged count stays quiet");

    dock.setAttribute("data-dock-picked", "3");
    syncPickDockPulse(state, doc as unknown as Document, doc as unknown as Document);
    assert.equal(state.lastPickedCount, 3);
    assert.equal(dock.classes.has("ui-confirm-pulse"), true);
    dock.listeners.get("animationend")?.();
    assert.equal(dock.classes.has("ui-confirm-pulse"), false);
  });
});

void test("syncPickDockPulse resets when the dock disappears or has no count", () => {
  const state = createDockState();
  state.lastPickedCount = 4;
  withGlobals({ Element: FakeDock }, () => {
    const emptyDoc = makeDoc();
    syncPickDockPulse(state, emptyDoc as unknown as Document, emptyDoc as unknown as Document);
    assert.equal(state.lastPickedCount, null);

    const dock = new FakeDock(64);
    const doc = makeDoc({ dock });
    syncPickDockPulse(state, doc as unknown as Document, doc as unknown as Document);
    assert.equal(state.lastPickedCount, null, "a missing data-dock-picked resets the baseline");
  });
});

void test("syncPickDockPulse accepts a swapped dock element as root", () => {
  const dock = new FakeDock(64, { "data-dock-picked": "1" });
  dock.id = "pick-dock";
  const state = createDockState();
  withGlobals({ Element: FakeDock }, () => {
    syncPickDockPulse(state, dock as unknown as Element, makeDoc() as unknown as Document);
  });
  assert.equal(state.lastPickedCount, 1);
});

void test("dockSeenStorageKey scopes state per slip", () => {
  assert.equal(dockSeenStorageKey("42"), "pc_dock_seen_42");
  assert.notEqual(dockSeenStorageKey("42"), dockSeenStorageKey("43"));
});

void test("applyDockState starts full on first load (including empty slip) and slims when seen matches", () => {
  const storage = new FakeStorage();
  const state = createDockState();
  const toggle = new FakeDock(44);
  const dock = new FakeDock(108, { "data-slip-id": "7", "data-dock-sig": "", "data-dock-state": "full" });
  dock.id = "pick-dock";
  dock.toggle = toggle;
  const doc = makeDoc({ dock });

  withGlobals({ Element: FakeDock, getComputedStyle: () => ({ fontSize: "16px" }) }, () => {
    // Absent storage key keeps an empty slip full on first load.
    assert.equal(readDockSeen("7", storage), null);
    applyDockState(state, doc as unknown as Document, doc as unknown as Document, storage);
    assert.equal(dock.getAttribute("data-dock-state"), "full");
    assert.equal(toggle.getAttribute("aria-expanded"), "true");

    // Once seen (even empty), it slims.
    writeDockSeen("7", "", storage);
    applyDockState(state, doc as unknown as Document, doc as unknown as Document, storage);
    assert.equal(dock.getAttribute("data-dock-state"), "slim");
    assert.equal(toggle.getAttribute("aria-expanded"), "false");

    // Same signature on a stream swap stays slim.
    applyDockState(state, dock as unknown as Element, doc as unknown as Document, storage);
    assert.equal(dock.getAttribute("data-dock-state"), "slim");

    // Changed signature reopens full.
    dock.setAttribute("data-dock-sig", "10:-3.5:-110");
    applyDockState(state, dock as unknown as Element, doc as unknown as Document, storage);
    assert.equal(dock.getAttribute("data-dock-state"), "full");
    assert.equal(toggle.getAttribute("aria-expanded"), "true");

    // Another slip does not inherit slip 7's seen signature.
    const otherDock = new FakeDock(108, { "data-slip-id": "8", "data-dock-sig": "", "data-dock-state": "full" });
    otherDock.id = "pick-dock";
    const otherDoc = makeDoc({ dock: otherDock });
    applyDockState(state, otherDoc as unknown as Document, otherDoc as unknown as Document, storage);
    assert.equal(otherDock.getAttribute("data-dock-state"), "full");
  });
  clearDockQuietTimer(state);
});

void test("shouldSuppressDockStripClick suppresses clicks only after horizontal drag past threshold", () => {
  assert.equal(shouldSuppressDockStripClick(null, 20), false);
  assert.equal(shouldSuppressDockStripClick(100, 100), false);
  assert.equal(shouldSuppressDockStripClick(100, 100 + DOCK_STRIP_DRAG_PX), false);
  assert.equal(shouldSuppressDockStripClick(100, 100 + DOCK_STRIP_DRAG_PX + 1), true);
  assert.equal(shouldSuppressDockStripClick(100, 100 - DOCK_STRIP_DRAG_PX - 1), true);
});

void test("markDockSeen slims the dock and toggleDockState switches both ways", () => {
  const storage = new FakeStorage();
  const state = createDockState();
  const toggle = new FakeDock(44);
  const dock = new FakeDock(108, { "data-slip-id": "9", "data-dock-sig": "1::100", "data-dock-state": "full" });
  dock.id = "pick-dock";
  dock.toggle = toggle;
  const doc = makeDoc({ dock });

  withGlobals({ Element: FakeDock, getComputedStyle: () => ({ fontSize: "16px" }) }, () => {
    markDockSeen(state, doc as unknown as Document, storage);
    assert.equal(readDockSeen("9", storage), "1::100");
    assert.equal(dock.getAttribute("data-dock-state"), "slim");
    assert.equal(toggle.getAttribute("aria-expanded"), "false");

    toggleDockState(state, doc as unknown as Document, storage);
    assert.equal(dock.getAttribute("data-dock-state"), "full");
    assert.equal(toggle.getAttribute("aria-expanded"), "true");
    assert.equal(readDockSeen("9", storage), null);

    toggleDockState(state, doc as unknown as Document, storage);
    assert.equal(dock.getAttribute("data-dock-state"), "slim");
    assert.equal(toggle.getAttribute("aria-expanded"), "false");
    assert.equal(readDockSeen("9", storage), "1::100");
  });
  clearDockQuietTimer(state);
});

void test("shouldSuppressDockStripClick suppresses clicks only after horizontal drag past threshold", () => {
  assert.equal(shouldSuppressDockStripClick(null, 20), false);
  assert.equal(shouldSuppressDockStripClick(100, 100), false);
  assert.equal(shouldSuppressDockStripClick(100, 100 + DOCK_STRIP_DRAG_PX), false);
  assert.equal(shouldSuppressDockStripClick(100, 100 + DOCK_STRIP_DRAG_PX + 1), true);
  assert.equal(shouldSuppressDockStripClick(100, 100 - DOCK_STRIP_DRAG_PX - 1), true);
});

void test("quiet timer slims the dock after DOCK_QUIET_MS without resetting on identical swaps", () => {
  const storage = new FakeStorage();
  const state = createDockState();
  const toggle = new FakeDock(44);
  const dock = new FakeDock(108, { "data-slip-id": "11", "data-dock-sig": "5::120", "data-dock-state": "full" });
  dock.id = "pick-dock";
  dock.toggle = toggle;
  const doc = makeDoc({ dock });
  const scheduled: Array<{ fn: () => void; ms: number }> = [];
  const fakeSetTimeout = (fn: () => void, ms: number) => {
    scheduled.push({ fn, ms });
    return scheduled.length as unknown as ReturnType<typeof setTimeout>;
  };
  const fakeClearTimeout = () => {};

  withGlobals(
    {
      Element: FakeDock,
      getComputedStyle: () => ({ fontSize: "16px" }),
      setTimeout: fakeSetTimeout,
      clearTimeout: fakeClearTimeout,
    },
    () => {
      applyDockState(state, doc as unknown as Document, doc as unknown as Document, storage);
      assert.equal(scheduled.length, 1);
      assert.equal(scheduled[0].ms, DOCK_QUIET_MS);

      // Re-applying with same slip and sig keeps the existing timer.
      applyDockState(state, doc as unknown as Document, doc as unknown as Document, storage);
      assert.equal(scheduled.length, 1);

      // Firing the timer records the signature and slims the dock.
      scheduled[0].fn();
      assert.equal(readDockSeen("11", storage), "5::120");
      assert.equal(dock.getAttribute("data-dock-state"), "slim");
      assert.equal(toggle.getAttribute("aria-expanded"), "false");
    },
  );
  clearDockQuietTimer(state);
});

void test("shouldSuppressDockStripClick suppresses clicks only after horizontal drag past threshold", () => {
  assert.equal(shouldSuppressDockStripClick(null, 20), false);
  assert.equal(shouldSuppressDockStripClick(100, 100), false);
  assert.equal(shouldSuppressDockStripClick(100, 100 + DOCK_STRIP_DRAG_PX), false);
  assert.equal(shouldSuppressDockStripClick(100, 100 + DOCK_STRIP_DRAG_PX + 1), true);
  assert.equal(shouldSuppressDockStripClick(100, 100 - DOCK_STRIP_DRAG_PX - 1), true);
});

void test("syncDockTilesOverflow marks overflowing dock tile strips and clears when they fit", () => {
  const tiles = new FakeDock(40);
  const attrs = new Map<string, string>();
  const tilesEl = Object.assign(tiles, {
    scrollWidth: 280,
    clientWidth: 200,
    setAttribute: (name: string, value: string) => attrs.set(name, value),
    removeAttribute: (name: string) => attrs.delete(name),
  });
  const dock = new FakeDock(80);
  dock.querySelector = (selector: string) => (selector === ".ui-dock-tiles" ? tilesEl : null);
  const doc = makeDoc({ dock });

  syncDockTilesOverflow(doc as unknown as Document);
  assert.equal(attrs.get("data-dock-tiles-overflow"), "1");

  tilesEl.scrollWidth = 180;
  syncDockTilesOverflow(doc as unknown as Document);
  assert.equal(attrs.has("data-dock-tiles-overflow"), false);
});
