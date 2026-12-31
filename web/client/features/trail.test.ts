import assert from "node:assert/strict";
import { test } from "node:test";

import type { ClientContext } from "../core/context.ts";
import type { StorageLike } from "../core/storage.ts";
import {
  initNavigationTrail,
  initTrail,
  parseNavigationTrail,
  readNavigationTrail,
  trailURL,
  updateNavigationTrailURL,
} from "./trail.ts";

class FakeStorage implements StorageLike {
  data = new Map<string, string>();
  removed: string[] = [];
  getItem(key: string): string | null {
    return this.data.has(key) ? (this.data.get(key) ?? null) : null;
  }
  setItem(key: string, value: string): void {
    this.data.set(key, value);
  }
  removeItem(key: string): void {
    this.removed.push(key);
    this.data.delete(key);
  }
}

class FakeLink {
  href = "";
  attrs = new Map<string, string>();
  setAttribute(name: string, value: string): void {
    if (name === "href") {
      this.href = value;
    }
    this.attrs.set(name, value);
  }
  getAttribute(name: string): string | null {
    return this.attrs.get(name) ?? null;
  }
}

interface FakeDocOptions {
  header?: boolean;
  back?: boolean;
  skip?: boolean;
  readyState?: DocumentReadyState;
}

function fakeDoc(options: FakeDocOptions = {}) {
  const hasHeader = options.header !== false;
  const back = options.back === false ? null : new FakeLink();
  const header = hasHeader
    ? {
        querySelector(selector: string) {
          return selector === "[data-back]" ? back : null;
        },
      }
    : null;
  const listeners = new Map<string, Array<(event: Event) => void>>();
  const doc = {
    readyState: options.readyState ?? "complete",
    querySelector(selector: string) {
      if (selector === "[data-app-header]") {
        return header;
      }
      if (selector === "[data-trail-skip]") {
        return options.skip ? {} : null;
      }
      return null;
    },
    addEventListener(type: string, listener: EventListenerOrEventListenerObject) {
      const list = listeners.get(type) ?? [];
      list.push(typeof listener === "function" ? listener : (event) => listener.handleEvent(event));
      listeners.set(type, list);
    },
  };
  return { doc: doc as unknown as Document, back, listeners };
}

function fakeWindow(pathname: string, search = "") {
  const listeners = new Map<string, Array<(event: Event) => void>>();
  const location = { pathname, search };
  const win = {
    location,
    addEventListener(type: string, listener: EventListenerOrEventListenerObject) {
      const list = listeners.get(type) ?? [];
      list.push(typeof listener === "function" ? listener : (event) => listener.handleEvent(event));
      listeners.set(type, list);
    },
  };
  return { win: win as unknown as Window, location, listeners };
}

void test("trailURL accepts only same-site paths without control characters", () => {
  for (const allowed of ["/", "/groups/1/week", "/build/bet?book=draftkings&boost=25", "/record#top"]) {
    assert.equal(trailURL(allowed), allowed);
  }
  for (const rejected of [
    "",
    "groups/1",
    "https://app.test/groups/1",
    "//evil.test/groups/1",
    "/\\evil",
    "/groups\\1",
    "/groups/1\nweek",
    "/groups/1\u0000week",
    "/groups/1\u007fweek",
    null,
    undefined,
    42,
  ]) {
    assert.equal(trailURL(rejected), "", JSON.stringify(rejected));
  }
});

void test("parseNavigationTrail keeps only guarded entries and rejects malformed JSON", () => {
  assert.deepEqual(parseNavigationTrail(null), []);
  assert.deepEqual(parseNavigationTrail(""), []);
  assert.equal(parseNavigationTrail("not json"), null);
  assert.equal(parseNavigationTrail("{}"), null);
  assert.deepEqual(
    parseNavigationTrail(
      JSON.stringify([
        { path: "/groups/1/week", url: "/groups/1/week?tab=week" },
        { path: "relative", url: "/record" },
        { path: "/bad-url", url: "//evil.test" },
        { path: "/missing-url" },
        null,
        "entry",
        { path: "/record", url: "/record?who=me" },
      ]),
    ),
    [
      { path: "/groups/1/week", url: "/groups/1/week?tab=week" },
      { path: "/record", url: "/record?who=me" },
    ],
  );
});

void test("initNavigationTrail clears without a header and records a root screen without back", () => {
  const storage = new FakeStorage();
  storage.setItem("pc_trail", "[]");
  const noHeader = fakeDoc({ header: false });
  initNavigationTrail(noHeader.doc, { pathname: "/groups/1/week", search: "" }, storage);
  assert.deepEqual(storage.removed, ["pc_trail"]);
  assert.equal(storage.data.has("pc_trail"), false);

  const noBack = fakeDoc({ back: false });
  initNavigationTrail(noBack.doc, { pathname: "/groups/1/week", search: "?tab=week" }, storage);
  assert.deepEqual(readNavigationTrail(storage), [{ path: "/groups/1/week", url: "/groups/1/week?tab=week" }]);
});

void test("initNavigationTrail pushes, trims, and links back to the previous screen", () => {
  const storage = new FakeStorage();
  const first = { path: "/groups/1/week", url: "/groups/1/week?tab=week" };
  const second = { path: "/record", url: "/record" };
  storage.setItem("pc_trail", JSON.stringify([first, second]));

  const current = fakeDoc();
  initNavigationTrail(current.doc, { pathname: "/record", search: "?who=me" }, storage);
  assert.equal(current.back?.href, first.url);
  assert.deepEqual(readNavigationTrail(storage), [first, { path: "/record", url: "/record?who=me" }]);

  const next = fakeDoc();
  initNavigationTrail(next.doc, { pathname: "/research", search: "" }, storage);
  assert.equal(next.back?.href, "/record?who=me");
  assert.deepEqual(
    readNavigationTrail(storage)?.map((entry) => entry.path),
    ["/groups/1/week", "/record", "/research"],
  );
});

void test("initNavigationTrail skips the current screen and defers to the server parent", () => {
  const storage = new FakeStorage();
  const previous = { path: "/groups/1/week", url: "/groups/1/week?tab=week" };
  storage.setItem("pc_trail", JSON.stringify([previous]));

  const skipped = fakeDoc({ skip: true });
  initNavigationTrail(skipped.doc, { pathname: "/record", search: "" }, storage);
  assert.equal(skipped.back?.href, previous.url);
  assert.deepEqual(readNavigationTrail(storage), [previous]);
});

void test("initNavigationTrail caps the stored trail at twenty screens", () => {
  const storage = new FakeStorage();
  const trail = Array.from({ length: 20 }, (_, index) => ({
    path: `/screen/${index}`,
    url: `/screen/${index}`,
  }));
  storage.setItem("pc_trail", JSON.stringify(trail));

  const doc = fakeDoc();
  initNavigationTrail(doc.doc, { pathname: "/screen/new", search: "" }, storage);
  const stored = readNavigationTrail(storage) ?? [];
  assert.equal(stored.length, 20);
  assert.equal(stored[0]?.path, "/screen/1");
  assert.equal(stored[19]?.path, "/screen/new");
  assert.equal(doc.back?.href, "/screen/19");
});

void test("updateNavigationTrailURL rewrites the current screen only when it is shown", () => {
  const storage = new FakeStorage();
  const trail = [
    { path: "/groups/1/week", url: "/groups/1/week?tab=week" },
    { path: "/record", url: "/record" },
  ];
  storage.setItem("pc_trail", JSON.stringify(trail));

  const doc = fakeDoc();
  updateNavigationTrailURL(doc.doc, { pathname: "/record", search: "?who=me" }, storage);
  assert.deepEqual(readNavigationTrail(storage), [
    { path: "/groups/1/week", url: "/groups/1/week?tab=week" },
    { path: "/record", url: "/record?who=me" },
  ]);

  const skipped = fakeDoc({ skip: true });
  updateNavigationTrailURL(skipped.doc, { pathname: "/record", search: "?who=you" }, storage);
  assert.equal(readNavigationTrail(storage)?.[1]?.url, "/record?who=me");

  const noHeader = fakeDoc({ header: false });
  updateNavigationTrailURL(noHeader.doc, { pathname: "/record", search: "?who=you" }, storage);
  assert.equal(readNavigationTrail(storage)?.[1]?.url, "/record?who=me");
});

void test("initTrail wires history, pagehide, and initial load", () => {
  const storage = new FakeStorage();
  const initial = { path: "/groups/1/week", url: "/groups/1/week?tab=week" };
  storage.setItem("pc_trail", JSON.stringify([initial]));

  const busHandlers = new Map<string, (event: Event) => void>();
  const busOptions = new Map<string, unknown>();
  const ctx = {
    bus: {
      on(name: string, handler: (event: Event) => void, options?: unknown) {
        busHandlers.set(name, handler);
        busOptions.set(name, options);
        return () => {};
      },
    },
  } as unknown as ClientContext;

  const docState = fakeDoc({ readyState: "loading" });
  const winState = fakeWindow("/groups/1/week", "?tab=week");
  initTrail(ctx, docState.doc, winState.win, storage);

  assert.deepEqual(busOptions.get("htmx:pushedIntoHistory"), { target: "body" });
  assert.equal(winState.listeners.has("pagehide"), true);
  assert.equal(docState.listeners.has("click"), true);
  assert.equal(docState.listeners.has("DOMContentLoaded"), true);

  const loaded = docState.listeners.get("DOMContentLoaded")?.[0];
  loaded?.(new Event("DOMContentLoaded"));
  assert.deepEqual(readNavigationTrail(storage), [initial]);

  winState.location.search = "?tab=next";
  busHandlers.get("htmx:pushedIntoHistory")?.(new Event("htmx:pushedIntoHistory"));
  assert.equal(readNavigationTrail(storage)?.[0]?.url, "/groups/1/week?tab=next");

  winState.location.search = "?tab=last";
  winState.listeners.get("pagehide")?.[0]?.(new Event("pagehide"));
  assert.equal(readNavigationTrail(storage)?.[0]?.url, "/groups/1/week?tab=last");
});
