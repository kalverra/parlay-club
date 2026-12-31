import assert from "node:assert/strict";
import { test } from "node:test";

import type { ClientContext } from "../core/context.ts";
import { FakeDocument, FakeElement } from "../core/fake-dom.ts";
import { withGlobals } from "../core/test-globals.ts";
import { handleImageError, initImages } from "./images.ts";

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

void test("initImages listens for image errors in the capture phase", () => {
  const doc = new FakeDocument();
  const calls: Array<[string, boolean | undefined]> = [];
  doc.addEventListener = (
    type: string,
    listener: (event: Event) => void,
    options?: boolean | AddEventListenerOptions,
  ) => {
    calls.push([type, typeof options === "boolean" ? options : options?.capture]);
    void listener;
  };
  const ctx: ClientContext = { bus: { on: () => () => {} } };
  initImages(ctx, doc as unknown as Document);
  assert.deepEqual(calls, [["error", true]]);
});
