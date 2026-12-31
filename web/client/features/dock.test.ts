import assert from "node:assert/strict";
import { test } from "node:test";

import {
  createDockState,
  dockReservePixels,
  measureDockReserve,
  observeDockReserve,
  syncPickDockPulse,
} from "./dock.ts";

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
    return selector === ".ui-dock-bar" ? this.bar : null;
  }
  addEventListener(type: string, listener: () => void): void {
    this.listeners.set(type, listener);
  }
}

function restoreDescriptor(name: string, descriptor: PropertyDescriptor | undefined): void {
  if (descriptor) {
    Object.defineProperty(globalThis, name, descriptor);
  } else {
    Reflect.deleteProperty(globalThis, name);
  }
}

function withGlobals<T>(values: Record<string, unknown>, run: () => T): T {
  const originals = Object.fromEntries(
    Object.keys(values).map((name) => [name, Object.getOwnPropertyDescriptor(globalThis, name)]),
  );
  for (const [name, value] of Object.entries(values)) {
    Object.defineProperty(globalThis, name, { value, configurable: true });
  }
  try {
    return run();
  } finally {
    for (const [name, descriptor] of Object.entries(originals)) {
      restoreDescriptor(name, descriptor);
    }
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

void test("measureDockReserve sets and clears --dock-reserve", () => {
  const bar = new FakeDock(64);
  const dock = new FakeDock(64);
  dock.bar = bar;
  const tab = new FakeDock(48);
  const doc = makeDoc({ dock, tab });
  measureDockReserve(doc as unknown as Document, () => "16px");
  assert.equal(doc.documentElement.style.getPropertyValue("--dock-reserve"), "128px");

  const noDock = makeDoc();
  measureDockReserve(noDock as unknown as Document, () => "16px");
  assert.equal(noDock.documentElement.style.getPropertyValue("--dock-reserve"), "");

  const unmeasured = makeDoc({ dock: new FakeDock(0) });
  unmeasured.documentElement.style.setProperty("--dock-reserve", "99px");
  measureDockReserve(unmeasured as unknown as Document, () => "16px");
  assert.equal(unmeasured.documentElement.style.getPropertyValue("--dock-reserve"), "99px");
});

void test("observeDockReserve measures and wires a ResizeObserver to the bar and tab bar", () => {
  const bar = new FakeDock(64);
  const dock = new FakeDock(64);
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
  assert.deepEqual(observed, [bar, tab]);
  assert.deepEqual(unobserved, []);
  assert.equal(doc.documentElement.style.getPropertyValue("--dock-reserve"), "128px");
  assert.equal(state.observedBar, bar as unknown as Element);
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
