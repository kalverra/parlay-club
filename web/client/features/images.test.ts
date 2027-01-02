import assert from "node:assert/strict";
import { test } from "node:test";

import type { ClientContext } from "../core/context.ts";
import { FakeDocument, FakeElement } from "../core/fake-dom.ts";
import { withGlobals } from "../core/test-globals.ts";
import { handleImageError, initImages, sweepBrokenImages } from "./images.ts";

function makeMediaImage(complete: boolean, naturalWidth: number) {
  const wrapper = new FakeElement("DIV");
  wrapper.setAttribute("data-media", "");
  const img = new FakeElement("IMG") as FakeElement & { complete: boolean; naturalWidth: number };
  img.setAttribute("data-fallback-img", "");
  img.complete = complete;
  img.naturalWidth = naturalWidth;
  const badge = new FakeElement("SPAN");
  badge.setAttribute("data-fallback-badge", "");
  badge.classList.add("hidden");
  wrapper.append(img, badge);
  return { wrapper, img, badge };
}

void test("handleImageError hides a broken image and reveals its fallback badge", () => {
  const wrapper = new FakeElement("DIV");
  wrapper.setAttribute("data-media", "");
  const img = new FakeElement("IMG");
  img.setAttribute("data-fallback-img", "");
  const badge = new FakeElement("SPAN");
  badge.setAttribute("data-fallback-badge", "");
  badge.classList.add("hidden");
  wrapper.append(img, badge);

  withGlobals({ HTMLImageElement: FakeElement }, () => {
    handleImageError({ target: img } as unknown as Event);
  });
  assert.equal(img.classList.contains("hidden"), true);
  assert.equal(badge.classList.contains("hidden"), false);
  assert.equal(badge.classList.contains("flex"), true);
});

void test("handleImageError ignores unrelated images and missing wrappers", () => {
  const plain = new FakeElement("IMG");
  const broken = new FakeElement("IMG");
  broken.setAttribute("data-fallback-img", "");
  withGlobals({ HTMLImageElement: FakeElement }, () => {
    handleImageError({ target: plain } as unknown as Event);
    handleImageError({ target: broken } as unknown as Event);
    handleImageError({ target: null } as unknown as Event);
  });
  assert.equal(broken.classList.contains("hidden"), true);
});

void test("sweepBrokenImages swaps already-failed cached images and leaves loaded or pending ones alone", () => {
  const root = new FakeElement("DIV");
  const broken = makeMediaImage(true, 0);
  const loaded = makeMediaImage(true, 64);
  const pending = makeMediaImage(false, 0);
  root.append(broken.wrapper, loaded.wrapper, pending.wrapper);

  withGlobals({ HTMLImageElement: FakeElement }, () => {
    sweepBrokenImages(root as unknown as ParentNode);
  });

  assert.equal(broken.img.classList.contains("hidden"), true);
  assert.equal(broken.badge.classList.contains("hidden"), false);
  assert.equal(broken.badge.classList.contains("flex"), true);

  assert.equal(loaded.img.classList.contains("hidden"), false);
  assert.equal(loaded.badge.classList.contains("hidden"), true);

  assert.equal(pending.img.classList.contains("hidden"), false);
  assert.equal(pending.badge.classList.contains("hidden"), true);
});

void test("initImages binds error capture, sweeps on ready/load, and sweeps after HTMX swaps", () => {
  const doc = new FakeDocument();
  doc.readyState = "complete";
  const initialBroken = makeMediaImage(true, 0);
  const swappedRoot = new FakeElement("DIV");
  const swappedBroken = makeMediaImage(true, 0);
  swappedRoot.append(swappedBroken.wrapper);
  const oobRoot = new FakeElement("DIV");
  const oobBroken = makeMediaImage(true, 0);
  oobRoot.append(oobBroken.wrapper);
  doc.elements = [initialBroken.wrapper];

  const docCalls: Array<[string, boolean | undefined]> = [];
  const origAdd = doc.addEventListener.bind(doc);
  doc.addEventListener = (
    type: string,
    listener: (event: Event) => void,
    options?: boolean | AddEventListenerOptions,
  ) => {
    docCalls.push([type, typeof options === "boolean" ? options : options?.capture]);
    origAdd(type, listener, options);
  };

  const winListeners = new Map<string, Array<() => void>>();
  (doc as unknown as { defaultView: { addEventListener: (type: string, cb: () => void) => void } }).defaultView = {
    addEventListener(type, cb) {
      const list = winListeners.get(type) ?? [];
      list.push(cb);
      winListeners.set(type, list);
    },
  };

  const busHandlers = new Map<string, Array<(event: Event, detail: { target?: Element | null }) => void>>();
  const ctx: ClientContext = {
    bus: {
      on(name, handler) {
        const list = busHandlers.get(name) ?? [];
        list.push(handler);
        busHandlers.set(name, list);
        return () => {};
      },
    },
  };

  withGlobals({ HTMLImageElement: FakeElement }, () => {
    initImages(ctx, doc as unknown as Document);
    assert.deepEqual(docCalls, [
      ["error", true],
      ["DOMContentLoaded", undefined],
    ]);
    assert.equal(winListeners.has("load"), true);
    assert.equal(initialBroken.img.classList.contains("hidden"), true);
    assert.equal(initialBroken.badge.classList.contains("flex"), true);

    for (const handler of busHandlers.get("htmx:afterSwap") ?? []) {
      handler({} as Event, { target: swappedRoot as unknown as Element });
    }
    assert.equal(swappedBroken.img.classList.contains("hidden"), true);
    assert.equal(swappedBroken.badge.classList.contains("flex"), true);

    for (const handler of busHandlers.get("htmx:oobAfterSwap") ?? []) {
      handler({} as Event, { target: oobRoot as unknown as Element });
    }
    assert.equal(oobBroken.img.classList.contains("hidden"), true);
    assert.equal(oobBroken.badge.classList.contains("flex"), true);
  });
});
