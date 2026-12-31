import assert from "node:assert/strict";
import { test } from "node:test";

import type { ClientContext } from "../core/context.ts";
import type { HtmxLifecycleHandler } from "../core/htmx.ts";
import { initStrips, stripIsScrollable, syncStripOverflow } from "./strips.ts";

type Listener = (event: Event) => void;

interface ListenerRecord {
  type: string;
  listener: Listener;
  options?: boolean | AddEventListenerOptions;
}

class FakeElement {
  attrs = new Set<string>();
  querySelector(): null {
    return null;
  }
  querySelectorAll(): FakeElement[] {
    return [];
  }
  matches(selector: string): boolean {
    return selector === "__never__";
  }
  setAttribute(name: string): void {
    this.attrs.add(name);
  }
  removeAttribute(name: string): void {
    this.attrs.delete(name);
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

function fakeStrip(options: {
  clientWidth: number;
  scrollWidth: number;
  active?: { left: number; right: number; width: number } | null;
}) {
  const attrs = new Set<string>();
  return {
    attrs,
    clientWidth: options.clientWidth,
    scrollWidth: options.scrollWidth,
    scrollLeft: 0,
    setAttribute(name: string) {
      attrs.add(name);
    },
    removeAttribute(name: string) {
      attrs.delete(name);
    },
    getBoundingClientRect() {
      return { left: 0, right: 100, width: 100, top: 0, bottom: 20, height: 20 };
    },
    querySelector(selector: string) {
      if (selector !== '[aria-current="true"], [aria-selected="true"], .is-active') {
        return null;
      }
      return options.active ? { getBoundingClientRect: () => options.active } : null;
    },
    querySelectorAll() {
      return [];
    },
  };
}

void test("stripIsScrollable requires content wider than the box", () => {
  assert.equal(stripIsScrollable(100, 102), true);
  assert.equal(stripIsScrollable(100, 101), false);
  assert.equal(stripIsScrollable(0, 500), false);
  assert.equal(stripIsScrollable(100, 100), false);
});

void test("syncStripOverflow marks overflowing strips and clears the rest", () => {
  const scrolling = fakeStrip({ clientWidth: 100, scrollWidth: 150 });
  const crisp = fakeStrip({ clientWidth: 100, scrollWidth: 100 });
  crisp.setAttribute("data-strip-scrollable");
  const root = {
    querySelectorAll(selector: string) {
      return selector === ".ui-strip" ? [scrolling, crisp] : [];
    },
  };
  withGlobals({ Element: FakeElement }, () => {
    syncStripOverflow(root as unknown as Document);
  });
  assert.equal(scrolling.attrs.has("data-strip-scrollable"), true);
  assert.equal(crisp.attrs.has("data-strip-scrollable"), false);
});

void test("syncStripOverflow reveals the active chip by centering it inside the strip", () => {
  const strip = fakeStrip({
    clientWidth: 100,
    scrollWidth: 200,
    active: { left: 110, right: 130, width: 20 },
  });
  const root = {
    querySelectorAll(selector: string) {
      return selector === ".ui-strip" ? [strip] : [];
    },
  };
  withGlobals({ Element: FakeElement }, () => {
    syncStripOverflow(root as unknown as Document);
  });
  assert.equal(strip.scrollLeft, 70);
});

void test("syncStripOverflow handles an element root that is itself a strip", () => {
  class StripRoot extends FakeElement {
    clientWidth = 100;
    scrollWidth = 150;
    scrollLeft = 0;
    override matches(selector: string): boolean {
      return selector === ".ui-strip";
    }
  }
  const root = new StripRoot();
  withGlobals({ Element: FakeElement }, () => {
    syncStripOverflow(root as unknown as Element);
  });
  assert.equal(root.attrs.has("data-strip-scrollable"), true);
});

void test("initStrips wires load, swap, out-of-band, settle, toggle, and resize hooks", () => {
  const documentListeners: ListenerRecord[] = [];
  const windowListeners: ListenerRecord[] = [];
  const queries: string[] = [];
  const busHandlers = new Map<string, HtmxLifecycleHandler>();
  const doc = {
    readyState: "complete",
    querySelectorAll(selector: string) {
      queries.push(selector);
      return [];
    },
    addEventListener(type: string, listener: Listener, options?: boolean | AddEventListenerOptions) {
      documentListeners.push({ type, listener, options });
    },
  };
  const win = {
    addEventListener(type: string, listener: Listener, options?: boolean | AddEventListenerOptions) {
      windowListeners.push({ type, listener, options });
    },
  };
  const ctx: ClientContext = {
    bus: {
      on(name, handler) {
        busHandlers.set(name, handler);
        return () => {};
      },
    },
  };

  withGlobals({ document: doc, window: win, Element: FakeElement, HTMLDetailsElement: FakeElement }, () => {
    initStrips(ctx);
  });

  assert.deepEqual(queries, [".ui-strip"]);
  assert.equal(busHandlers.has("htmx:afterSwap"), true);
  assert.equal(busHandlers.has("htmx:oobAfterSwap"), true);
  assert.equal(busHandlers.has("htmx:afterSettle"), true);
  const toggle = documentListeners.find((record) => record.type === "toggle");
  assert.ok(toggle, "the disclosure toggle listener registers");
  assert.equal(toggle.options, true);
  assert.equal(
    windowListeners.some((record) => record.type === "resize"),
    true,
  );
});

void test("initStrips waits for DOMContentLoaded when the document is still loading", () => {
  const documentListeners: ListenerRecord[] = [];
  const queries: string[] = [];
  const doc = {
    readyState: "loading",
    querySelectorAll(selector: string) {
      queries.push(selector);
      return [];
    },
    addEventListener(type: string, listener: Listener, options?: boolean | AddEventListenerOptions) {
      documentListeners.push({ type, listener, options });
    },
  };
  const win = {
    addEventListener() {},
  };
  const ctx: ClientContext = {
    bus: {
      on() {
        return () => {};
      },
    },
  };

  withGlobals({ document: doc, window: win, Element: FakeElement, HTMLDetailsElement: FakeElement }, () => {
    initStrips(ctx);
    assert.deepEqual(queries, []);
    const ready = documentListeners.find((record) => record.type === "DOMContentLoaded");
    assert.ok(ready, "the DOMContentLoaded listener registers");
    ready.listener({} as Event);
  });
  assert.deepEqual(queries, [".ui-strip"]);
});
