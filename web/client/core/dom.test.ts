import assert from "node:assert/strict";
import { test } from "node:test";

import {
  byId,
  datasetFlag,
  datasetFloat,
  datasetInt,
  datasetIs,
  datasetKey,
  datasetString,
  datasetValue,
  deleteDataset,
  escapeAttrValue,
  isElement,
  querySelectorElement,
  querySelectorElements,
  setDatasetString,
  swappedRoot,
} from "./dom.ts";

function fakeElement(data: Record<string, string> = {}): HTMLElement {
  return { dataset: { ...data } } as unknown as HTMLElement;
}

void test("query helpers forward to the root", () => {
  const child = {} as Element;
  const root = {
    querySelector: (selector: string) => (selector === "#hit" ? child : null),
    querySelectorAll: (selector: string) => (selector === ".item" ? [child] : []),
  } as unknown as ParentNode;

  assert.equal(querySelectorElement(root, "#hit"), child);
  assert.equal(querySelectorElement(root, "#missing"), null);
  assert.deepEqual(querySelectorElements(root, ".item"), [child]);
  assert.deepEqual(querySelectorElements(root, ".missing"), []);
});

void test("byId reads from the document", () => {
  const element = { id: "leg-sheet" } as unknown as HTMLElement;
  const doc = {
    getElementById: (id: string) => (id === "leg-sheet" ? element : null),
  } as unknown as Document;

  assert.equal(byId("leg-sheet", doc), element);
  assert.equal(byId("missing", doc), null);
});

void test("isElement narrows real elements", () => {
  const original = Object.getOwnPropertyDescriptor(globalThis, "Element");
  class FakeElement {}
  Object.defineProperty(globalThis, "Element", { value: FakeElement, configurable: true });
  try {
    assert.equal(isElement(new FakeElement()), true);
    assert.equal(isElement({}), false);
    assert.equal(isElement(null), false);
  } finally {
    if (original) {
      Object.defineProperty(globalThis, "Element", original);
    } else {
      Reflect.deleteProperty(globalThis, "Element");
    }
  }
});

void test("swappedRoot prefers a connected event target", () => {
  const target = { nodeType: 1, isConnected: true, id: "new" } as unknown as Element;
  const doc = { getElementById: () => null } as unknown as Document;
  assert.equal(swappedRoot({ target, detail: { target: null } }, doc), target);
});

void test("swappedRoot falls back to the detail target", () => {
  const detached = { nodeType: 1, isConnected: false, id: "new" } as unknown as Element;
  const target = { nodeType: 1, isConnected: true, id: "new" } as unknown as Element;
  const doc = { getElementById: () => null } as unknown as Document;
  assert.equal(swappedRoot({ target: detached, detail: { target } }, doc), target);
});

void test("swappedRoot looks up a detached target by id", () => {
  const detached = { nodeType: 1, isConnected: false, id: "pick-slate" } as unknown as Element;
  const live = { nodeType: 1, isConnected: true, id: "pick-slate" } as unknown as Element;
  const doc = { getElementById: (id: string) => (id === "pick-slate" ? live : null) } as unknown as Document;
  assert.equal(swappedRoot({ target: detached, detail: { target: detached } }, doc), live);
});

void test("swappedRoot returns the document when nothing matches", () => {
  const doc = { getElementById: () => null } as unknown as Document;
  const detached = { nodeType: 1, isConnected: false, id: "gone" } as unknown as Element;
  assert.equal(swappedRoot(null, doc), doc);
  assert.equal(swappedRoot({}, doc), doc);
  assert.equal(swappedRoot({ target: detached, detail: { target: detached } }, doc), doc);
  assert.equal(swappedRoot({ detail: { target: { nodeType: 1, isConnected: false } } }, doc), doc);
});

void test("escapeAttrValue escapes the fallback call shapes", () => {
  assert.equal(escapeAttrValue("plain-id"), "plain-id");
  assert.equal(escapeAttrValue('leg"one'), 'leg\\"one');
  assert.equal(escapeAttrValue("leg\\one"), "leg\\\\one");
  assert.equal(`[data-overlay-leg="${escapeAttrValue('leg"one')}"]`, '[data-overlay-leg="leg\\"one"]');
  assert.equal(`#${escapeAttrValue("leg-sheet")}`, "#leg-sheet");
});

void test("escapeAttrValue prefers CSS.escape when present", () => {
  const original = Object.getOwnPropertyDescriptor(globalThis, "CSS");
  Object.defineProperty(globalThis, "CSS", {
    value: { escape: (value: string) => `<${value}>` },
    configurable: true,
  });
  try {
    assert.equal(escapeAttrValue('a"b'), '<a"b>');
  } finally {
    if (original) {
      Object.defineProperty(globalThis, "CSS", original);
    } else {
      Reflect.deleteProperty(globalThis, "CSS");
    }
  }
});

void test("dataset accessors read typed values", () => {
  const element = fakeElement({
    label: "Slip",
    empty: "",
    trueFlag: "true",
    oneFlag: "1",
    amount: "12.5",
    count: "4",
    bad: "nope",
  });

  assert.equal(datasetKey("weeksLeft", "Week"), "weeksLeftWeek");
  assert.equal(datasetKey("limitUsed", "Week", "Spend"), "limitUsedWeekSpend");
  assert.equal(datasetValue(element, "label"), "Slip");
  assert.equal(datasetValue(element, "missing"), undefined);
  assert.equal(datasetString(element, "label"), "Slip");
  assert.equal(datasetString(element, "empty"), "");
  assert.equal(datasetString(element, "missing", "fallback"), "fallback");
  assert.equal(datasetIs(element, "oneFlag", "1"), true);
  assert.equal(datasetFlag(element, "trueFlag"), true);
  assert.equal(datasetFlag(element, "oneFlag"), false);
  assert.equal(datasetFloat(element, "amount"), 12.5);
  assert.equal(datasetFloat(element, "missing", 3), 3);
  assert.equal(datasetFloat(element, "bad", 3), 3);
  assert.equal(Number.isNaN(datasetFloat(element, "bad")), true);
  assert.equal(datasetInt(element, "count"), 4);
  assert.equal(datasetInt(element, "amount"), 12);
  assert.equal(datasetInt(element, "missing", 2), 2);
  assert.equal(datasetInt(element, "bad", 2), 2);
});

void test("dataset writers update and delete keys", () => {
  const element = fakeElement();
  setDatasetString(element, "optimisticPrevClass", "old");
  assert.equal(element.dataset.optimisticPrevClass, "old");
  deleteDataset(element, "optimisticPrevClass");
  assert.equal("optimisticPrevClass" in element.dataset, false);
});
