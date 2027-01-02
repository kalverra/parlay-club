import assert from "node:assert/strict";
import { test } from "node:test";

import { FakeDocument, FakeElement } from "../core/fake-dom.ts";
import { createLifecycleBus } from "../core/htmx.ts";
import type { HtmxEventDetail } from "../core/htmx.ts";
import type { StorageLike } from "../core/storage.ts";
import {
  applyBoostPrefillToRequest,
  boostGoalStorageKey,
  initBoost,
  parseBoostGoalPrefill,
  readBoostGoalPrefill,
  syncBoostGoalPrefillFromDOM,
  transferBoostPrefillOnCommit,
  writeBoostGoalPrefill,
} from "./boost.ts";

function memoryStorage(): StorageLike & { data: Map<string, string> } {
  const data = new Map<string, string>();
  return {
    data,
    getItem: (key) => data.get(key) ?? null,
    setItem: (key, value) => {
      data.set(key, value);
    },
    removeItem: (key) => {
      data.delete(key);
    },
  };
}

void test("boost prefill storage keys and guards round-trip typed values", () => {
  assert.equal(boostGoalStorageKey("42"), "pc_boost_goal_42");
  assert.equal(parseBoostGoalPrefill(null), null);
  assert.equal(parseBoostGoalPrefill("{}"), null);
  assert.equal(parseBoostGoalPrefill("not json"), null);
  assert.deepEqual(parseBoostGoalPrefill('{"book":25,"boostPct":true}'), { book: "25", boostPct: "true" });
  assert.deepEqual(parseBoostGoalPrefill('{"book":"draftkings","boostPct":25}'), {
    book: "draftkings",
    boostPct: "25",
  });

  const storage = memoryStorage();
  writeBoostGoalPrefill("42", { book: "draftkings", boostPct: "25" }, storage);
  assert.deepEqual(readBoostGoalPrefill("42", storage), { book: "draftkings", boostPct: "25" });
  writeBoostGoalPrefill("42", { book: "", boostPct: "" }, storage);
  assert.equal(storage.data.has(boostGoalStorageKey("42")), false);
});

void test("syncBoostGoalPrefillFromDOM records, clears, and preserves the live goal", () => {
  const doc = new FakeDocument();
  const dock = new FakeElement("DIV");
  dock.setAttribute("id", "pick-dock");
  dock.setAttribute("data-slip-id", "7");
  dock.setAttribute("data-boost-book", "draftkings");
  dock.setAttribute("data-boost-pct", "25");
  const bar = new FakeElement("DIV");
  bar.setAttribute("id", "pick-boost-bar");
  doc.elements.push(dock, bar);
  const storage = memoryStorage();

  syncBoostGoalPrefillFromDOM(doc as unknown as Document, storage);
  assert.deepEqual(readBoostGoalPrefill("7", storage), { book: "draftkings", boostPct: "25" });

  dock.removeAttribute("data-boost-book");
  syncBoostGoalPrefillFromDOM(doc as unknown as Document, storage);
  assert.equal(readBoostGoalPrefill("7", storage), null);

  writeBoostGoalPrefill("7", { book: "fanduel", boostPct: "50" }, storage);
  bar.setAttribute("data-boost-active", "");
  syncBoostGoalPrefillFromDOM(doc as unknown as Document, storage);
  assert.deepEqual(readBoostGoalPrefill("7", storage), { book: "fanduel", boostPct: "50" });
});

void test("applyBoostPrefillToRequest fills get wager queries only when missing", () => {
  const storage = memoryStorage();
  writeBoostGoalPrefill("9", { book: "draftkings", boostPct: "25" }, storage);

  const detail: HtmxEventDetail = {
    path: "/slips/9/wagers/me",
    verb: "GET",
    parameters: {},
  };
  applyBoostPrefillToRequest(detail, storage);
  assert.deepEqual(detail.parameters, { book: "draftkings", boost: "25" });

  const existing: HtmxEventDetail = {
    path: "/slips/9/wagers/me?book=fanduel&boost=50",
    verb: "get",
    parameters: { book: "fanduel" },
  };
  applyBoostPrefillToRequest(existing, storage);
  assert.deepEqual(existing.parameters, { book: "fanduel" });

  const write: HtmxEventDetail = { path: "/slips/9/wagers/me", verb: "post", parameters: {} };
  applyBoostPrefillToRequest(write, storage);
  assert.deepEqual(write.parameters, {});

  const otherPath: HtmxEventDetail = { path: "/slips/9/panel", verb: "get", parameters: {} };
  applyBoostPrefillToRequest(otherPath, storage);
  assert.deepEqual(otherPath.parameters, {});
});

void test("transferBoostPrefillOnCommit moves the goal to the committed slip", () => {
  const storage = memoryStorage();
  writeBoostGoalPrefill("3", { book: "draftkings", boostPct: "25" }, storage);
  const form = new FakeElement("FORM");
  form.setAttribute("data-draft-commit-form", "");
  form.setAttribute("hx-post", "/slips/3/commit");

  transferBoostPrefillOnCommit(
    {
      elt: form as unknown as Element,
      xhr: { getResponseHeader: (name: string) => (name === "Hx-Redirect" ? "/slips/8" : null) },
    },
    storage,
  );
  assert.deepEqual(readBoostGoalPrefill("8", storage), { book: "draftkings", boostPct: "25" });
  assert.equal(readBoostGoalPrefill("3", storage), null);

  transferBoostPrefillOnCommit({ elt: new FakeElement("DIV") as unknown as Element }, storage);
  assert.deepEqual(readBoostGoalPrefill("8", storage), { book: "draftkings", boostPct: "25" });
});

void test("boost dialog auto-opens on data-boost-open and closes on button or OOB swap", () => {
  const doc = new FakeDocument();
  const dialog = new FakeElement("DIALOG") as FakeElement & {
    open: boolean;
    shown: number;
    closed: number;
    showModal: () => void;
    close: () => void;
  };
  dialog.open = false;
  dialog.shown = 0;
  dialog.closed = 0;
  dialog.showModal = () => {
    dialog.open = true;
    dialog.shown += 1;
  };
  dialog.close = () => {
    dialog.open = false;
    dialog.closed += 1;
  };
  dialog.id = "pick-boost-dialog";
  dialog.setAttribute("id", "pick-boost-dialog");
  dialog.setAttribute("data-boost-open", "1");

  const tray = new FakeElement("DIALOG") as FakeElement & {
    open: boolean;
    closed: number;
    close: () => void;
  };
  tray.open = true;
  tray.closed = 0;
  tray.close = () => {
    tray.open = false;
    tray.closed += 1;
  };
  tray.id = "pick-tray-sheet";
  tray.setAttribute("id", "pick-tray-sheet");

  const openBtn = new FakeElement("BUTTON");
  openBtn.setAttribute("data-boost-dialog-open", "");
  const closeBtn = new FakeElement("BUTTON");
  closeBtn.setAttribute("data-close-boost-dialog", "");
  dialog.appendChild(closeBtn);
  tray.appendChild(openBtn);
  doc.body.append(tray, dialog);

  const origElement = globalThis.Element;
  (globalThis as unknown as { Element: unknown }).Element = FakeElement;
  try {
    const bus = createLifecycleBus({
      document: doc as unknown as EventTarget,
      body: doc.body as unknown as EventTarget,
    });
    initBoost({ bus }, doc as unknown as Document);
    doc.dispatch("DOMContentLoaded", { type: "DOMContentLoaded" } as unknown as Event);
    assert.equal(dialog.shown, 1);
    assert.equal(dialog.open, true);
    assert.equal(tray.closed, 1);

    doc.dispatch("click", {
      type: "click",
      target: closeBtn,
      preventDefault: () => {},
    } as unknown as Event);
    assert.equal(dialog.closed, 1);
    assert.equal(dialog.open, false);

    doc.dispatch("click", {
      type: "click",
      target: openBtn,
      preventDefault: () => {},
    } as unknown as Event);
    assert.equal(dialog.shown, 2);
    assert.equal(dialog.open, true);

    doc.dispatch("htmx:oobBeforeSwap", {
      type: "htmx:oobBeforeSwap",
      detail: { target: dialog as unknown as Element },
    } as unknown as Event);
    assert.equal(dialog.open, false);
  } finally {
    (globalThis as unknown as { Element: unknown }).Element = origElement;
  }
});
