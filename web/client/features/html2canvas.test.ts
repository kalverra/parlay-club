import assert from "node:assert/strict";
import { test } from "node:test";

import type { Html2Canvas } from "../core/globals.ts";
import { FakeDocument, FakeElement } from "../core/fake-dom.ts";
import { withGlobals } from "../core/test-globals.ts";
import { createHtml2CanvasLoaderState, hideClosedDetailsInClone, loadHtml2Canvas } from "./html2canvas.ts";

void test("loadHtml2Canvas resolves an already loaded library or a missing source", async () => {
  const doc = new FakeDocument();
  const fake = (() => Promise.resolve()) as unknown as Html2Canvas;
  await withGlobals({ document: doc, window: { html2canvas: fake } }, async () => {
    assert.equal(await loadHtml2Canvas(createHtml2CanvasLoaderState()), fake);
  });

  await withGlobals({ document: doc, window: {} }, async () => {
    const state = createHtml2CanvasLoaderState();
    assert.equal(await loadHtml2Canvas(state), null);
    assert.equal(doc.head.children.length, 0);
  });
});

void test("loadHtml2Canvas injects the body-named script once and caches it", async () => {
  const doc = new FakeDocument();
  doc.body.setAttribute("data-html2canvas-src", "/static/html2canvas-pro.min.js");
  const win: { html2canvas?: Html2Canvas } = {};
  const fake = (() => Promise.resolve()) as unknown as Html2Canvas;
  const state = createHtml2CanvasLoaderState();

  await withGlobals({ document: doc, window: win }, async () => {
    const pending = loadHtml2Canvas(state);
    assert.equal(doc.head.children.length, 1);
    const script = doc.head.children[0] as FakeElement & {
      src?: string;
      async?: boolean;
      onload?: () => void;
      onerror?: () => void;
    };
    assert.equal(script.src, "/static/html2canvas-pro.min.js");
    assert.equal(script.async, true);

    const again = loadHtml2Canvas(state);
    assert.equal(doc.head.children.length, 1, "a second call reuses the first script");
    win.html2canvas = fake;
    script.onload?.();
    assert.equal(await pending, fake);
    assert.equal(await again, fake);
  });
});

void test("loadHtml2Canvas resets after a script error so a later open retries", async () => {
  const doc = new FakeDocument();
  doc.body.setAttribute("data-html2canvas-src", "/static/html2canvas-pro.min.js");
  const state = createHtml2CanvasLoaderState();

  await withGlobals({ document: doc, window: {} }, async () => {
    const pending = loadHtml2Canvas(state);
    const script = doc.head.children[0] as FakeElement & { onerror?: () => void };
    script.onerror?.();
    assert.equal(await pending, null);
    assert.equal(state.promise, null);

    void loadHtml2Canvas(state);
    assert.equal(doc.head.children.length, 2, "the next open injects a fresh script");
  });
});

void test("hideClosedDetailsInClone hides non-summary children of closed details", () => {
  const hiddenChild = new FakeElement("P");
  const selector = "details:not([open]) > :not(summary)";
  const clonedDoc = {
    querySelectorAll(query: string) {
      return query === selector ? [hiddenChild] : [];
    },
  } as unknown as Document;

  hideClosedDetailsInClone(clonedDoc);
  assert.equal(hiddenChild.style.display, "none");
});
