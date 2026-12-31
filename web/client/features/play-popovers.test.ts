import assert from "node:assert/strict";
import { test } from "node:test";

import type { ClientContext } from "../core/context.ts";
import type { HtmxLifecycleHandler } from "../core/htmx.ts";
import {
  clampPlayPopover,
  closePlayPopover,
  initPlayPopovers,
  openPlayPopover,
  playPopoverShift,
} from "./play-popovers.ts";

type Listener = (event: Event) => void;

class FakeNode {
  parent: FakeNode | null = null;
  children: FakeNode[] = [];

  contains(node: unknown): boolean {
    if (node === this) {
      return true;
    }
    return this.children.some((child) => child.contains(node));
  }
}

class FakeElement extends FakeNode {
  tagName: string;
  id = "";
  isConnected = true;
  attrs = new Map<string, string>();
  classes = new Set<string>();
  style: Record<string, string> = {};
  focused = false;
  rect = { left: 0, right: 0, width: 0, top: 0, bottom: 0, height: 0 };

  constructor(tag = "DIV") {
    super();
    this.tagName = tag;
  }

  get classList() {
    return {
      add: (name: string) => this.classes.add(name),
      remove: (name: string) => this.classes.delete(name),
      contains: (name: string) => this.classes.has(name),
    };
  }

  setAttribute(name: string, value: string): void {
    this.attrs.set(name, value);
  }

  getAttribute(name: string): string | null {
    return this.attrs.get(name) ?? null;
  }

  removeAttribute(name: string): void {
    this.attrs.delete(name);
  }

  hasAttribute(name: string): boolean {
    return this.attrs.has(name);
  }

  matches(selector: string): boolean {
    return selector.split(",").some((part) => {
      const trimmed = part.trim();
      if (trimmed.startsWith("[") && trimmed.endsWith("]")) {
        return this.attrs.has(trimmed.slice(1, -1));
      }
      return this.tagName === trimmed.toUpperCase();
    });
  }

  closest(selector: string): FakeElement | null {
    if (this.matches(selector)) {
      return this;
    }
    return this.parent instanceof FakeElement ? this.parent.closest(selector) : null;
  }

  querySelector(selector: string): FakeElement | null {
    return this.querySelectorAll(selector)[0] ?? null;
  }

  querySelectorAll(selector: string): FakeElement[] {
    const found: FakeElement[] = [];
    const visit = (node: FakeNode) => {
      for (const child of node.children) {
        if (child instanceof FakeElement) {
          if (child.matches(selector)) {
            found.push(child);
          }
          visit(child);
        }
      }
    };
    visit(this);
    return found;
  }

  appendChild(child: FakeElement): FakeElement {
    child.parent = this;
    this.children.push(child);
    return child;
  }

  getBoundingClientRect() {
    return this.rect;
  }

  focus(): void {
    this.focused = true;
    const doc = (globalThis as unknown as { document?: { activeElement?: unknown } }).document;
    if (doc) {
      doc.activeElement = this;
    }
  }
}

class FakeDocument {
  activeElement: unknown = null;
  listeners = new Map<string, Listener[]>();

  addEventListener(type: string, listener: Listener): void {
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

class FakeWindow {
  innerWidth = 412;
  listeners = new Map<string, Listener[]>();

  addEventListener(type: string, listener: Listener): void {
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

function popoverFixture(rect = { left: 10, right: 110, width: 100, top: 0, bottom: 0, height: 0 }) {
  const wrap = new FakeElement("DIV");
  wrap.setAttribute("data-play-marker-wrap", "");
  const marker = new FakeElement("BUTTON");
  marker.setAttribute("data-play-marker", "");
  const popover = new FakeElement("DIV");
  popover.setAttribute("data-play-popover", "");
  popover.classes.add("hidden");
  popover.rect = rect;
  wrap.appendChild(marker);
  wrap.appendChild(popover);
  return { wrap, marker, popover };
}

void test("playPopoverShift keeps the popover inside the viewport and its card bounds", () => {
  const rect = { left: 100, right: 250, width: 150 };
  assert.equal(playPopoverShift({ rect, bounds: null, viewportWidth: 412 }), 0);
  assert.equal(playPopoverShift({ rect: { ...rect, left: -20, right: 130 }, bounds: null, viewportWidth: 412 }), 32);
  assert.equal(playPopoverShift({ rect: { ...rect, left: 350, right: 500 }, bounds: null, viewportWidth: 412 }), -100);
  assert.equal(
    playPopoverShift({
      rect: { ...rect, left: 40, right: 190 },
      bounds: { left: 60, right: 380, width: 320 },
      viewportWidth: 412,
    }),
    20,
  );
  assert.equal(
    playPopoverShift({
      rect: { ...rect, left: 40, right: 190 },
      bounds: { left: 60, right: 120, width: 60 },
      viewportWidth: 412,
    }),
    0,
  );
  assert.equal(
    playPopoverShift({
      rect: { ...rect, left: 2, right: 12 },
      bounds: null,
      viewportWidth: 100,
      margin: 5,
    }),
    3,
  );
});

void test("open and close play popovers update markers, wrappers, and hide classes", () => {
  const first = popoverFixture();
  const second = popoverFixture();
  const doc = new FakeDocument();
  const win = new FakeWindow();
  withGlobals({ document: doc, window: win, Element: FakeElement, Node: FakeNode }, () => {
    openPlayPopover(first.wrap as unknown as Element);
    assert.equal(first.wrap.getAttribute("data-play-open"), "true");
    assert.equal(first.marker.getAttribute("aria-expanded"), "true");
    assert.equal(first.popover.classes.has("hidden"), false);

    openPlayPopover(second.wrap as unknown as Element, { pinned: true });
    assert.equal(first.wrap.hasAttribute("data-play-open"), false);
    assert.equal(first.marker.getAttribute("aria-expanded"), "false");
    assert.equal(first.popover.classes.has("hidden"), true);
    assert.equal(second.wrap.getAttribute("data-play-open"), "true");
    assert.equal(second.marker.getAttribute("aria-expanded"), "true");
    assert.equal(second.popover.classes.has("hidden"), false);

    closePlayPopover();
    assert.equal(second.wrap.hasAttribute("data-play-open"), false);
    assert.equal(second.marker.getAttribute("aria-expanded"), "false");
    assert.equal(second.popover.classes.has("hidden"), true);
    assert.equal(second.popover.style.marginLeft, "");
  });
});

void test("clampPlayPopover shifts overflowing popovers and resets stale margins", () => {
  const doc = new FakeDocument();
  const win = new FakeWindow();
  const fixture = popoverFixture({ left: 380, right: 480, width: 100, top: 0, bottom: 0, height: 0 });
  const article = new FakeElement("ARTICLE");
  article.rect = { left: 50, right: 350, width: 300, top: 0, bottom: 0, height: 0 };
  article.appendChild(fixture.wrap);
  withGlobals({ document: doc, window: win, Element: FakeElement, Node: FakeNode }, () => {
    clampPlayPopover(fixture.wrap as unknown as Element, fixture.popover as unknown as HTMLElement);
    assert.equal(fixture.popover.style.marginLeft, "-130px");

    fixture.popover.rect = { left: 40, right: 140, width: 100, top: 0, bottom: 0, height: 0 };
    clampPlayPopover(fixture.wrap as unknown as Element, fixture.popover as unknown as HTMLElement);
    assert.equal(fixture.popover.style.marginLeft, "10px");

    fixture.popover.rect = { left: 0, right: 0, width: 0, top: 0, bottom: 0, height: 0 };
    fixture.popover.style.marginLeft = "99px";
    clampPlayPopover(fixture.wrap as unknown as Element, fixture.popover as unknown as HTMLElement);
    assert.equal(fixture.popover.style.marginLeft, "");
  });
});

void test("initPlayPopovers opens on hover and focus, pins on click, and closes outside or on Escape", () => {
  const doc = new FakeDocument();
  const win = new FakeWindow();
  const busHandlers = new Map<string, HtmxLifecycleHandler>();
  const ctx: ClientContext = {
    bus: {
      on(name, handler) {
        busHandlers.set(name, handler);
        return () => {};
      },
    },
  };
  const fixture = popoverFixture();
  const outside = new FakeElement("DIV");
  doc.activeElement = doc;

  withGlobals({ document: doc, window: win, Element: FakeElement, Node: FakeNode }, () => {
    initPlayPopovers(ctx);
    closePlayPopover();

    doc.dispatch("pointerover", {
      pointerType: "touch",
      target: fixture.marker,
      relatedTarget: null,
    } as unknown as Event);
    assert.equal(fixture.wrap.hasAttribute("data-play-open"), false);

    doc.dispatch("pointerover", {
      pointerType: "mouse",
      target: fixture.marker,
      relatedTarget: null,
    } as unknown as Event);
    assert.equal(fixture.wrap.getAttribute("data-play-open"), "true");
    assert.equal(fixture.marker.getAttribute("aria-expanded"), "true");

    doc.dispatch("pointerout", {
      pointerType: "mouse",
      target: fixture.marker,
      relatedTarget: null,
    } as unknown as Event);
    assert.equal(fixture.wrap.hasAttribute("data-play-open"), false);

    doc.dispatch("focusin", { target: fixture.marker } as unknown as Event);
    assert.equal(fixture.wrap.getAttribute("data-play-open"), "true");
    doc.dispatch("focusout", { target: fixture.marker, relatedTarget: null } as unknown as Event);
    assert.equal(fixture.wrap.hasAttribute("data-play-open"), false);

    doc.dispatch("click", { target: fixture.marker } as unknown as Event);
    assert.equal(fixture.wrap.getAttribute("data-play-open"), "true");
    assert.equal(fixture.marker.getAttribute("aria-expanded"), "true");
    doc.dispatch("pointerout", {
      pointerType: "mouse",
      target: fixture.marker,
      relatedTarget: null,
    } as unknown as Event);
    assert.equal(fixture.wrap.getAttribute("data-play-open"), "true", "a pinned popover ignores hover out");

    doc.dispatch("pointerdown", { target: outside } as unknown as Event);
    assert.equal(fixture.wrap.hasAttribute("data-play-open"), false);

    doc.dispatch("click", { target: fixture.marker } as unknown as Event);
    assert.equal(fixture.wrap.getAttribute("data-play-open"), "true");
    doc.activeElement = fixture.marker;
    doc.dispatch("keydown", { key: "Escape" } as unknown as Event);
    assert.equal(fixture.wrap.hasAttribute("data-play-open"), false);
    assert.equal(fixture.marker.focused, true);

    doc.dispatch("click", { target: fixture.marker } as unknown as Event);
    assert.equal(fixture.wrap.getAttribute("data-play-open"), "true");
    const beforeSwap = busHandlers.get("htmx:beforeSwap");
    assert.ok(beforeSwap, "the swap hook registers");
    beforeSwap({} as Event, {});
    assert.equal(fixture.wrap.hasAttribute("data-play-open"), false);
  });
});

void test("resize reclamps an open popover and closes a detached one", () => {
  const doc = new FakeDocument();
  const win = new FakeWindow();
  const ctx: ClientContext = {
    bus: {
      on() {
        return () => {};
      },
    },
  };
  const fixture = popoverFixture({ left: 380, right: 480, width: 100, top: 0, bottom: 0, height: 0 });
  withGlobals({ document: doc, window: win, Element: FakeElement, Node: FakeNode }, () => {
    initPlayPopovers(ctx);
    closePlayPopover();
    doc.dispatch("click", { target: fixture.marker } as unknown as Event);
    assert.equal(fixture.popover.style.marginLeft, "-80px");

    fixture.wrap.isConnected = false;
    win.dispatch("resize", {} as Event);
    assert.equal(fixture.wrap.hasAttribute("data-play-open"), false);
  });
});
