import assert from "node:assert/strict";
import { test } from "node:test";

import {
  createScrollState,
  restorePickDetailOpenState,
  restoreScrollState,
  snapshotPickDetailOpenState,
  snapshotScrollState,
} from "./scroll-state.ts";

class FakeNode {
  attrs = new Map<string, string>();
  scrollTop = 0;
  id = "";
  descendants: FakeNode[] = [];

  getAttribute(name: string): string | null {
    return this.attrs.get(name) ?? null;
  }
  setAttribute(name: string, value: string): void {
    this.attrs.set(name, value);
  }
  removeAttribute(name: string): void {
    this.attrs.delete(name);
  }
  hasAttribute(name: string): boolean {
    return this.attrs.has(name);
  }
  contains(node: unknown): boolean {
    return node === this || this.descendants.some((child) => child.contains(node));
  }
  querySelectorAll(selector: string): FakeNode[] {
    if (selector === "details[data-keep-open][open]") {
      return this.descendants.filter((child) => child.hasAttribute("open"));
    }
    if (selector === "details[data-keep-open]") {
      return this.descendants;
    }
    return [];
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

void test("snapshotScrollState and restoreScrollState keep pane and window scroll", () => {
  const slate = new FakeNode();
  slate.id = "pick-slate";
  slate.scrollTop = 140;
  const detail = new FakeNode();
  detail.id = "pick-detail";
  detail.scrollTop = 260;
  detail.setAttribute("data-game", "g1");
  const panes = [slate, detail];
  const doc = {
    querySelectorAll(selector: string) {
      return selector === "[data-keep-scroll]" ? panes : [];
    },
  };
  const win = {
    scrollX: 3,
    scrollY: 420,
    calls: [] as Array<[number, number]>,
    scrollTo(x: number, y: number) {
      this.calls.push([x, y]);
    },
  };
  const target = detail;
  const state = createScrollState();

  snapshotScrollState(state, target as unknown as Element, doc as unknown as Document, win);
  assert.deepEqual(state.windowScroll, { x: 3, y: 420 });
  assert.equal(state.panes.get("pick-slate")?.top, 140);
  assert.equal(state.panes.get("pick-detail")?.game, "g1");

  const swappedSlate = new FakeNode();
  swappedSlate.id = "pick-slate";
  const swappedDetail = new FakeNode();
  swappedDetail.id = "pick-detail";
  swappedDetail.setAttribute("data-game", "g1");
  const swappedPanes = [swappedSlate, swappedDetail];
  const swappedDoc = {
    querySelectorAll(selector: string) {
      return selector === "[data-keep-scroll]" ? swappedPanes : [];
    },
  };
  restoreScrollState(state, target as unknown as Element, swappedDoc as unknown as Document, win);

  assert.equal(swappedSlate.scrollTop, 140);
  assert.equal(swappedDetail.scrollTop, 260);
  assert.deepEqual(win.calls, [[3, 420]]);
  assert.equal(state.panes.size, 0);
  assert.equal(state.windowScroll, null);
});

void test("restoreScrollState skips detail scroll for a different game and non-pick targets", () => {
  const detail = new FakeNode();
  detail.id = "pick-detail";
  detail.scrollTop = 50;
  detail.setAttribute("data-game", "g1");
  const doc = {
    querySelectorAll(selector: string) {
      return selector === "[data-keep-scroll]" ? [detail] : [];
    },
  };
  const win = {
    scrollX: 0,
    scrollY: 0,
    calls: [] as Array<[number, number]>,
    scrollTo(x: number, y: number) {
      this.calls.push([x, y]);
    },
  };
  const state = createScrollState();
  snapshotScrollState(state, detail as unknown as Element, doc as unknown as Document, win);

  const otherDetail = new FakeNode();
  otherDetail.id = "pick-detail";
  otherDetail.setAttribute("data-game", "g2");
  const swappedDoc = {
    querySelectorAll(selector: string) {
      return selector === "[data-keep-scroll]" ? [otherDetail] : [];
    },
  };
  restoreScrollState(state, detail as unknown as Element, swappedDoc as unknown as Document, win);
  assert.equal(otherDetail.scrollTop, 0, "a new game keeps its own scroll position");

  const otherTarget = new FakeNode();
  otherTarget.id = "slip-panel";
  snapshotScrollState(state, otherTarget as unknown as Element, doc as unknown as Document, win);
  assert.equal(state.windowScroll, null, "only pick panes remember window scroll");
});

void test("snapshotPickDetailOpenState and restorePickDetailOpenState restore matching open sections", () => {
  const keyed = new FakeNode();
  keyed.setAttribute("data-keep-open", "detail-filters");
  keyed.setAttribute("open", "");
  const detail = new FakeNode();
  detail.id = "pick-detail";
  detail.setAttribute("data-game", "g1");
  detail.descendants = [keyed];
  const doc = {
    getElementById(id: string) {
      return id === "pick-detail" ? detail : null;
    },
  };
  const state = createScrollState();
  snapshotPickDetailOpenState(state, detail as unknown as Element, doc as unknown as Document);
  assert.equal(state.detailGame, "g1");
  assert.deepEqual([...state.detailOpenKeys], ["detail-filters"]);

  const freshKeyed = new FakeNode();
  freshKeyed.setAttribute("data-keep-open", "detail-filters");
  const freshDetail = new FakeNode();
  freshDetail.id = "pick-detail";
  freshDetail.setAttribute("data-game", "g1");
  freshDetail.descendants = [freshKeyed];
  const swappedDoc = {
    getElementById(id: string) {
      return id === "pick-detail" ? freshDetail : null;
    },
  };
  withGlobals({}, () => {
    restorePickDetailOpenState(state, swappedDoc as unknown as Document);
  });
  assert.equal(freshKeyed.hasAttribute("open"), true, "the open disclosure stays open after the swap");
  assert.equal(state.detailOpenKeys.size, 0);
});

void test("snapshotPickDetailOpenState clears when the swap target does not contain the detail", () => {
  const detail = new FakeNode();
  detail.id = "pick-detail";
  detail.setAttribute("data-game", "g1");
  const doc = {
    getElementById(id: string) {
      return id === "pick-detail" ? detail : null;
    },
  };
  const state = createScrollState();
  state.detailGame = "old";
  state.detailOpenKeys = new Set(["detail-filters"]);
  const other = new FakeNode();
  other.id = "pick-slate";
  snapshotPickDetailOpenState(state, other as unknown as Element, doc as unknown as Document);
  assert.equal(state.detailGame, null);
  assert.equal(state.detailOpenKeys.size, 0);
});
