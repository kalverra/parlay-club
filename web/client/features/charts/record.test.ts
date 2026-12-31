import assert from "node:assert/strict";
import { test } from "node:test";

import type { ClientContext } from "../../core/context.ts";
import { withGlobals } from "../../core/test-globals.ts";
import {
  closeRecordChartPopover,
  createRecordChartState,
  initRecordCharts,
  openRecordChartPoint,
  positionRecordChartPopover,
  recordChartFinePointer,
  recordChartPopoverPlacement,
  renderRecordChartPopover,
} from "./record.ts";

function selectorMatches(attrs: Map<string, string>, tagName: string, selector: string): boolean {
  let rest = selector.trim();
  const tag = rest.match(/^[a-zA-Z][\w-]*/);
  if (tag) {
    if (tagName.toUpperCase() !== tag[0].toUpperCase()) {
      return false;
    }
    rest = rest.slice(tag[0].length);
  }
  while (rest.length > 0) {
    const match = rest.match(/^\[([a-zA-Z0-9_-]+)(?:="((?:[^"\\]|\\.)*)")?\]/);
    if (!match) {
      return false;
    }
    const name = match[1];
    if (!attrs.has(name)) {
      return false;
    }
    if (match[2] !== undefined) {
      const expected = match[2].replace(/\\(["\\])/g, "$1");
      if (attrs.get(name) !== expected) {
        return false;
      }
    }
    rest = rest.slice(match[0].length);
  }
  return true;
}

class FakeElement {
  tagName: string;
  parent: FakeElement | null = null;
  children: FakeElement[] = [];
  attrs = new Map<string, string>();
  classes = new Set<string>();
  className = "";
  textContent = "";
  href = "";
  hidden = false;
  style: Record<string, string> = {};
  offsetWidth = 0;
  offsetHeight = 0;
  rect: { left: number; top: number; width: number; bottom: number; height: number; right?: number } = {
    left: 0,
    right: 0,
    width: 0,
    top: 0,
    bottom: 0,
    height: 0,
  };

  constructor(tag = "DIV") {
    this.tagName = tag;
  }

  get classList() {
    return {
      add: (name: string) => this.classes.add(name),
      remove: (name: string) => this.classes.delete(name),
      contains: (name: string) => this.classes.has(name),
      toggle: (name: string, force?: boolean) => {
        const on = force === undefined ? !this.classes.has(name) : force;
        if (on) {
          this.classes.add(name);
        } else {
          this.classes.delete(name);
        }
        return on;
      },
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
    return selectorMatches(this.attrs, this.tagName, selector);
  }

  closest(selector: string): FakeElement | null {
    if (this.matches(selector)) {
      return this;
    }
    const parent: FakeElement | null = this.parent;
    return parent ? parent.closest(selector) : null;
  }

  contains(node: unknown): boolean {
    if (node === this) {
      return true;
    }
    return this.children.some((child) => child.contains(node));
  }

  appendChild(child: FakeElement): FakeElement {
    child.parent = this;
    this.children.push(child);
    return child;
  }

  replaceChildren(): void {
    this.children = [];
  }

  querySelector(selector: string): FakeElement | null {
    return this.querySelectorAll(selector)[0] ?? null;
  }

  focus(): void {
    const doc = (globalThis as unknown as { document?: { activeElement?: unknown } }).document;
    if (doc) {
      doc.activeElement = this;
    }
  }

  querySelectorAll(selector: string): FakeElement[] {
    if (selector === "circle:nth-of-type(2)") {
      const circles = this.children.filter((child) => child.tagName === "CIRCLE");
      return circles[1] ? [circles[1]] : [];
    }
    const found: FakeElement[] = [];
    const visit = (node: FakeElement) => {
      for (const child of node.children) {
        if (child.matches(selector)) {
          found.push(child);
        }
        visit(child);
      }
    };
    visit(this);
    return found;
  }

  getBoundingClientRect() {
    return this.rect;
  }
}

type Listener = (event: Event) => void;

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

  createElement(tag: string): FakeElement {
    return new FakeElement(tag.toUpperCase());
  }
}

function makeChart() {
  const chart = new FakeElement("DIV");
  const popover = new FakeElement("DIV");
  popover.setAttribute("data-chart-popover", "");
  popover.hidden = true;
  popover.offsetWidth = 80;
  popover.offsetHeight = 30;
  chart.appendChild(popover);
  return { chart, popover };
}

function makePoint(
  attrs: Record<string, string>,
  rect = { left: 100, right: 110, width: 10, top: 50, bottom: 60, height: 10 },
) {
  const point = new FakeElement("BUTTON");
  for (const [name, value] of Object.entries(attrs)) {
    point.setAttribute(name, value);
  }
  point.rect = rect;
  return point;
}

void test("recordChartPopoverPlacement centers on the dot and clamps inside the chart", () => {
  const chartRect = { left: 0, top: 0, width: 300, height: 200, bottom: 200 };
  assert.deepEqual(
    recordChartPopoverPlacement(chartRect, { left: 100, top: 50, width: 10, height: 10, bottom: 60 }, 80, 30),
    { left: 65, top: 10 },
  );

  assert.deepEqual(
    recordChartPopoverPlacement(chartRect, { left: 5, top: 5, width: 10, height: 10, bottom: 15 }, 80, 30),
    { left: 8, top: 25 },
  );

  assert.deepEqual(
    recordChartPopoverPlacement(
      { left: 0, top: 0, width: 300, height: 60, bottom: 60 },
      { left: 100, top: 40, width: 10, height: 5, bottom: 45 },
      80,
      30,
    ),
    { left: 65, top: 22 },
  );
});

void test("positionRecordChartPopover uses the second circle when present and ignores unmeasured charts", () => {
  const { chart, popover } = makeChart();
  chart.rect = { left: 0, top: 0, width: 300, height: 200, bottom: 200 };
  const point = makePoint({});
  const firstCircle = new FakeElement("CIRCLE");
  firstCircle.rect = { left: 0, top: 0, width: 0, bottom: 0, height: 0 };
  const secondCircle = new FakeElement("CIRCLE");
  secondCircle.rect = { left: 100, top: 50, width: 10, bottom: 60, height: 10 };
  point.appendChild(firstCircle);
  point.appendChild(secondCircle);

  withGlobals({}, () => {
    positionRecordChartPopover(
      chart as unknown as Element,
      popover as unknown as HTMLElement,
      point as unknown as Element,
    );
  });
  assert.equal(popover.style.left, "65px");
  assert.equal(popover.style.top, "10px");

  chart.rect = { left: 0, top: 0, width: 0, height: 0, bottom: 0 };
  popover.style.left = "5px";
  popover.style.top = "6px";
  positionRecordChartPopover(
    chart as unknown as Element,
    popover as unknown as HTMLElement,
    point as unknown as Element,
  );
  assert.equal(popover.style.left, "5px");
  assert.equal(popover.style.top, "6px");
});

void test("renderRecordChartPopover writes the title, subtitle, and only safe internal links", () => {
  const doc = new FakeDocument();
  const popover = new FakeElement("DIV");
  const point = makePoint({
    "data-title": " Week 4 ",
    "data-subtitle": " 2-1 ",
    "data-href": "/record/2026?week=4",
  });

  withGlobals({ document: doc }, () => {
    renderRecordChartPopover(popover as unknown as Element, point as unknown as Element);
  });

  assert.equal(popover.children.length, 3);
  assert.equal(popover.children[0].tagName, "P");
  assert.equal(popover.children[0].textContent, "Week 4");
  assert.equal(popover.children[0].className, "font-semibold text-ink leading-snug");
  assert.equal(popover.children[1].textContent, "2-1");
  assert.equal(popover.children[1].className, "mt-0.5 text-ink-muted leading-snug");
  assert.equal(popover.children[2].tagName, "A");
  assert.equal(popover.children[2].href, "/record/2026?week=4");
  assert.equal(popover.children[2].textContent, "View \u2192");

  const unsafe = makePoint({ "data-title": "", "data-subtitle": "Only detail", "data-href": "https://evil.test/" });
  withGlobals({ document: doc }, () => {
    renderRecordChartPopover(popover as unknown as Element, unsafe as unknown as Element);
  });
  assert.equal(popover.children.length, 1);
  assert.equal(popover.children[0].textContent, "Only detail");
  assert.equal(popover.children[0].className, "text-ink-muted leading-snug");
});

void test("open and close record chart popovers keep one point active at a time", () => {
  const doc = new FakeDocument();
  const state = createRecordChartState();
  const first = makeChart();
  first.chart.rect = { left: 0, top: 0, width: 300, height: 200, bottom: 200 };
  const firstPoint = makePoint({ "data-title": "Week 4", "data-subtitle": "2-1" });
  const secondPoint = makePoint({ "data-title": "Week 5", "data-subtitle": "3-1" });
  const second = makeChart();
  second.chart.rect = { left: 0, top: 0, width: 300, height: 200, bottom: 200 };
  const secondChartPoint = makePoint({ "data-title": "Week 6", "data-subtitle": "4-1" });

  withGlobals({ document: doc }, () => {
    openRecordChartPoint(state, first.chart as unknown as Element, firstPoint as unknown as Element, { pinned: true });
    assert.equal(state.activeChart, first.chart as unknown as Element);
    assert.equal(state.activePoint, firstPoint as unknown as Element);
    assert.equal(state.activePinned, true);
    assert.equal(firstPoint.classList.contains("is-active"), true);
    assert.equal(firstPoint.getAttribute("aria-expanded"), "true");
    assert.equal(first.popover.hidden, false);
    assert.equal(first.popover.style.left, "65px");
    assert.equal(first.popover.style.top, "10px");

    openRecordChartPoint(state, first.chart as unknown as Element, secondPoint as unknown as Element);
    assert.equal(firstPoint.classList.contains("is-active"), false);
    assert.equal(firstPoint.getAttribute("aria-expanded"), "false");
    assert.equal(secondPoint.classList.contains("is-active"), true);
    assert.equal(state.activePinned, false);

    openRecordChartPoint(state, second.chart as unknown as Element, secondChartPoint as unknown as Element);
    assert.equal(secondPoint.classList.contains("is-active"), false);
    assert.equal(first.popover.hidden, true);
    assert.equal(first.popover.style.left, "");
    assert.equal(secondChartPoint.classList.contains("is-active"), true);
    assert.equal(second.popover.hidden, false);

    closeRecordChartPopover(state, second.chart as unknown as Element);
    assert.equal(secondChartPoint.classList.contains("is-active"), false);
    assert.equal(secondChartPoint.getAttribute("aria-expanded"), "false");
    assert.equal(second.popover.hidden, true);
    assert.equal(second.popover.style.left, "");
    assert.equal(second.popover.style.top, "");
    assert.equal(state.activeChart, null);
    assert.equal(state.activePoint, null);
    assert.equal(state.activePinned, false);
  });
});

void test("initRecordCharts opens on focus, closes on focus change, and restores focus on Escape", () => {
  const doc = new FakeDocument();
  const win = { addEventListener() {} };
  const ctx: ClientContext = {
    bus: {
      on() {
        return () => {};
      },
    },
  };
  const { chart, popover } = makeChart();
  chart.rect = { left: 0, top: 0, width: 300, height: 200, bottom: 200 };
  const point = makePoint({
    "data-chart-point": "",
    "data-title": "Week 4",
    "data-subtitle": "2-1",
    "data-href": "/slips/4",
  });
  chart.appendChild(point);
  chart.setAttribute("data-record-chart", "test-chart");
  const outside = new FakeElement("BUTTON");

  withGlobals({ document: doc, window: win, Element: FakeElement, Node: FakeElement }, () => {
    initRecordCharts(ctx);

    doc.dispatch("focusin", { target: point } as unknown as Event);
    assert.equal(point.classList.contains("is-active"), true);
    assert.equal(point.getAttribute("aria-expanded"), "true");
    assert.equal(popover.hidden, false);

    doc.activeElement = outside;
    doc.dispatch("focusout", { target: point, relatedTarget: outside } as unknown as Event);
    assert.equal(point.classList.contains("is-active"), false);
    assert.equal(point.getAttribute("aria-expanded"), "false");
    assert.equal(popover.hidden, true);

    doc.dispatch("click", { target: point } as unknown as Event);
    assert.equal(point.classList.contains("is-active"), true);
    assert.equal(popover.hidden, false);
    doc.dispatch("focusout", { target: point, relatedTarget: outside } as unknown as Event);
    assert.equal(popover.hidden, false, "a pinned inspector ignores focus leaving the chart");

    doc.activeElement = point;
    doc.dispatch("keydown", { key: "Escape", target: point } as unknown as Event);
    assert.equal(point.classList.contains("is-active"), false);
    assert.equal(point.getAttribute("aria-expanded"), "false");
    assert.equal(popover.hidden, true);
    assert.equal(doc.activeElement, point, "Escape returns focus to the active point");
  });
});

void test("recordChartFinePointer requires a fine mouse pointer when matchMedia exists", () => {
  const mouse = { pointerType: "mouse" } as unknown as PointerEvent;
  const touch = { pointerType: "touch" } as unknown as PointerEvent;

  withGlobals({ window: { matchMedia: () => ({ matches: true }) } }, () => {
    assert.equal(recordChartFinePointer(mouse), true);
    assert.equal(recordChartFinePointer(touch), false);
  });
  withGlobals({ window: { matchMedia: () => ({ matches: false }) } }, () => {
    assert.equal(recordChartFinePointer(mouse), false);
  });
  withGlobals({ window: {} }, () => {
    assert.equal(recordChartFinePointer(mouse), true);
  });
});
