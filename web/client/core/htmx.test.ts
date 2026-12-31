import assert from "node:assert/strict";
import { test } from "node:test";

import type { HtmxEventDetail, HtmxStatic } from "./htmx.ts";
import { createLifecycleBus, emitClientEvent, formForEvent, htmxEventDetail, isHtmxEventDetail } from "./htmx.ts";

void test("htmxEventDetail returns the event detail object or an empty object", () => {
  const detail = { shouldSwap: false, target: null };
  const event = new CustomEvent("htmx:beforeSwap", { detail });
  assert.equal(htmxEventDetail(event), detail);

  assert.deepEqual(htmxEventDetail(new Event("htmx:afterSettle")), {});
  assert.deepEqual(htmxEventDetail(new CustomEvent("htmx:beforeSwap", { detail: "bad" })), {});
  assert.deepEqual(htmxEventDetail(null), {});
  assert.deepEqual(htmxEventDetail({ detail }), detail);
  assert.equal(isHtmxEventDetail(detail), true);
  assert.equal(isHtmxEventDetail([]), false);
});

void test("formForEvent finds the closest form from the triggering element", () => {
  const form = { tagName: "FORM" } as unknown as HTMLFormElement;
  const elt = {
    closest(selector: string) {
      return selector === "form" ? form : null;
    },
  };
  const event = new CustomEvent("htmx:beforeRequest", { detail: { elt } });

  assert.equal(formForEvent(event), form);
  assert.equal(formForEvent(new CustomEvent("htmx:beforeRequest", { detail: {} })), null);
  assert.equal(formForEvent(new CustomEvent("htmx:beforeRequest", { detail: { elt: "bad" } })), null);
  assert.equal(formForEvent(new CustomEvent("htmx:beforeRequest", { detail: { elt: { closest: "no" } } })), null);
});

void test("lifecycle bus runs handlers in registration order with typed details", () => {
  const doc = new EventTarget();
  const body = new EventTarget();
  const bus = createLifecycleBus({ document: doc, body });
  const calls: string[] = [];
  const details: HtmxEventDetail[] = [];

  bus.on("htmx:afterSwap", (event, detail) => {
    calls.push(`first:${event.type}`);
    details.push(detail);
  });
  bus.on("htmx:afterSwap", () => {
    calls.push("second");
  });

  doc.dispatchEvent(new CustomEvent("htmx:afterSwap", { detail: { shouldSwap: true } }));
  assert.deepEqual(calls, ["first:htmx:afterSwap", "second"]);
  assert.deepEqual(details[0], { shouldSwap: true });

  doc.dispatchEvent(new Event("htmx:afterSwap"));
  assert.equal(calls.length, 4);
  assert.deepEqual(details[1], {});
});

void test("lifecycle bus separates document and body targets and unsubscribes", () => {
  const doc = new EventTarget();
  const body = new EventTarget();
  const bus = createLifecycleBus({ document: doc, body });
  const calls: string[] = [];

  const off = bus.on(
    "htmx:beforeRequest",
    () => {
      calls.push("body");
    },
    { target: "body" },
  );
  bus.on("htmx:beforeRequest", () => {
    calls.push("document");
  });

  body.dispatchEvent(new CustomEvent("htmx:beforeRequest"));
  assert.deepEqual(calls, ["body"]);

  off();
  body.dispatchEvent(new CustomEvent("htmx:beforeRequest"));
  doc.dispatchEvent(new CustomEvent("htmx:beforeRequest"));
  assert.deepEqual(calls, ["body", "document"]);
});

void test("lifecycle bus without a body target is a safe no-op", () => {
  const doc = new EventTarget();
  const bus = createLifecycleBus({ document: doc, body: null });
  const off = bus.on("htmx:beforeRequest", () => {}, { target: "body" });
  off();
});

void test("emitClientEvent triggers through window.htmx when available", () => {
  const original = Object.getOwnPropertyDescriptor(globalThis, "window");
  const calls: Array<{ target: Element; name: string; detail?: unknown }> = [];
  const htmx: HtmxStatic = {
    trigger(target, name, detail) {
      calls.push({ target, name, detail });
    },
    ajax() {},
  };
  Object.defineProperty(globalThis, "window", { value: { htmx }, configurable: true });

  try {
    const target = {} as unknown as Element;
    assert.equal(emitClientEvent(target, "search-open"), true);
    assert.equal(emitClientEvent(target, "wager-prompt", { slipId: 7 }), true);
    assert.deepEqual(calls, [
      { target, name: "search-open", detail: undefined },
      { target, name: "wager-prompt", detail: { slipId: 7 } },
    ]);
    assert.equal(emitClientEvent(null, "search-open"), false);
  } finally {
    if (original) {
      Object.defineProperty(globalThis, "window", original);
    } else {
      Reflect.deleteProperty(globalThis, "window");
    }
  }
});

void test("emitClientEvent is a no-op without htmx", () => {
  const original = Object.getOwnPropertyDescriptor(globalThis, "window");
  Object.defineProperty(globalThis, "window", { value: {}, configurable: true });
  try {
    const target = {} as unknown as Element;
    assert.equal(emitClientEvent(target, "board-updated"), false);
  } finally {
    if (original) {
      Object.defineProperty(globalThis, "window", original);
    } else {
      Reflect.deleteProperty(globalThis, "window");
    }
  }
  assert.equal(emitClientEvent({} as Element, "board-updated"), false);
});
