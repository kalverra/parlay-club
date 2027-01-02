import assert from "node:assert/strict";
import { test } from "node:test";

import type { Html2Canvas } from "../core/globals.ts";
import { FakeDocument, FakeElement } from "../core/fake-dom.ts";
import { withGlobals } from "../core/test-globals.ts";
import type { ShareHooks } from "./share.ts";
import {
  downloadBlob,
  prepareShareClone,
  resolveShareFeedback,
  resolveShareFilename,
  resolveShareTarget,
  resolveShareTitle,
  resolveShareURL,
  setShareFeedback,
  shareSlipCardImage,
  shareSlipLink,
} from "./share.ts";

function button(attrs: Record<string, string> = {}): FakeElement {
  const element = new FakeElement("BUTTON");
  for (const [name, value] of Object.entries(attrs)) {
    element.setAttribute(name, value);
  }
  return element;
}

function shareDoc() {
  const doc = new FakeDocument();
  const dialog = new FakeElement("DIALOG");
  dialog.setAttribute("id", "slip-share-dialog");
  dialog.setAttribute("data-share-url", "/slips/9");
  const feedback = new FakeElement("P");
  feedback.setAttribute("id", "slip-share-feedback");
  feedback.classList.add("hidden");
  const card = new FakeElement("DIV");
  card.setAttribute("id", "slip-share-card");
  doc.elements.push(dialog, feedback, card);
  return { doc, dialog, feedback, card };
}

function hooks(overrides: Partial<ShareHooks> = {}): ShareHooks {
  return {
    copyText: () => Promise.resolve(true),
    sayCopied: () => {},
    loadHtml2Canvas: () => Promise.resolve(null as Html2Canvas | null),
    ...overrides,
  };
}

void test("resolveShareFeedback finds the explicit selector, id, or dialog fallback", () => {
  const { doc, dialog, feedback } = shareDoc();
  const explicit = new FakeElement("SPAN");
  explicit.setAttribute("data-feedback-slot", "");
  doc.elements.push(explicit);
  assert.equal(
    resolveShareFeedback(
      button({ "data-share-feedback": "[data-feedback-slot]" }) as unknown as Element,
      doc as unknown as Document,
    ),
    explicit as unknown as Element,
  );
  assert.equal(
    resolveShareFeedback(button() as unknown as Element, doc as unknown as Document),
    feedback as unknown as Element,
  );

  doc.elements = [dialog];
  dialog.removeAttribute("id");
  dialog.setAttribute("id", "slip-share-dialog");
  const fallback = new FakeElement("P");
  fallback.setAttribute("data-share-feedback", "");
  dialog.appendChild(fallback);
  doc.elements = [dialog];
  // Remove the top-level feedback so the dialog child is the fallback.
  const noFeedbackDoc = new FakeDocument();
  noFeedbackDoc.elements.push(dialog);
  assert.equal(
    resolveShareFeedback(button() as unknown as Element, noFeedbackDoc as unknown as Document),
    fallback as unknown as Element,
  );
});

void test("setShareFeedback writes text and toggles hidden", () => {
  const { doc, feedback } = shareDoc();
  setShareFeedback("Link copied.", undefined, doc as unknown as Document);
  assert.equal(feedback.textContent, "Link copied.");
  assert.equal(feedback.classList.contains("hidden"), false);

  setShareFeedback("", undefined, doc as unknown as Document);
  assert.equal(feedback.textContent, "");
  assert.equal(feedback.classList.contains("hidden"), true);
});

void test("resolveShareURL, target, filename, and title read the dialog and button", () => {
  const { doc, dialog, card } = shareDoc();
  assert.equal(
    resolveShareURL(button() as unknown as Element, doc as unknown as Document, "https://app.test"),
    "https://app.test/slips/9",
  );
  assert.equal(
    resolveShareURL(
      button({ "data-share-url": "/slips/2" }) as unknown as Element,
      doc as unknown as Document,
      "https://app.test",
    ),
    "https://app.test/slips/2",
  );
  assert.equal(
    resolveShareURL(
      button({ "data-share-url": "/slips/2" }) as unknown as Element,
      new FakeDocument() as unknown as Document,
      "https://app.test",
    ),
    "https://app.test/slips/2",
  );

  dialog.dataset.shareTitle = "Sunday Parlay Club";
  assert.equal(resolveShareTitle(button() as unknown as Element, doc as unknown as Document), "Sunday Parlay Club");
  assert.equal(
    resolveShareTitle(button({ "data-share-title": "Custom" }) as unknown as Element, doc as unknown as Document),
    "Custom",
  );
  assert.equal(resolveShareFilename(button() as unknown as Element), "slip.png");
  assert.equal(resolveShareFilename(button({ "data-share-filename": "card.png" }) as unknown as Element), "card.png");
  assert.equal(
    resolveShareTarget(button() as unknown as Element, doc as unknown as Document),
    card as unknown as Element,
  );
});

void test("shareSlipLink shares, copies, or reports a copy failure", async () => {
  const { doc, feedback } = shareDoc();
  const copied: string[] = [];
  const copiedLabels: Array<string | undefined> = [];
  await withGlobals(
    {
      window: { location: { origin: "https://app.test" } },
      navigator: {},
      Element: FakeElement,
      document: doc,
    },
    async () => {
      const target = button({ "data-share-url": "/slips/2" });
      await shareSlipLink(
        target as unknown as Element,
        hooks({
          copyText: (text: string) => {
            copied.push(text);
            return Promise.resolve(true);
          },
          sayCopied: (_button: Element, label?: string) => {
            copiedLabels.push(label);
          },
        }),
        doc as unknown as Document,
      );
    },
  );
  assert.deepEqual(copied, ["https://app.test/slips/2"]);
  assert.deepEqual(copiedLabels, ["Link copied"]);
  assert.equal(feedback.textContent, "Link copied to clipboard.");
  assert.equal(feedback.classList.contains("hidden"), false);

  await withGlobals(
    {
      window: { location: { origin: "https://app.test" } },
      navigator: {},
      Element: FakeElement,
      document: doc,
    },
    async () => {
      await shareSlipLink(
        button({ "data-share-url": "/slips/2" }) as unknown as Element,
        hooks({
          copyText: () => Promise.resolve(false),
        }),
        doc as unknown as Document,
      );
    },
  );
  assert.equal(feedback.textContent, "Could not copy link.");
});

void test("shareSlipLink prefers native share and ignores an aborted share", async () => {
  const { doc, feedback } = shareDoc();
  const shared: unknown[] = [];
  let copied = false;
  await withGlobals(
    {
      window: { location: { origin: "https://app.test" } },
      navigator: {
        share(payload: unknown) {
          shared.push(payload);
          return Promise.resolve();
        },
      },
      Element: FakeElement,
      document: doc,
    },
    async () => {
      await shareSlipLink(
        button({ "data-share-url": "/slips/2" }) as unknown as Element,
        hooks({
          copyText: () => {
            copied = true;
            return Promise.resolve(true);
          },
        }),
        doc as unknown as Document,
      );
    },
  );
  assert.deepEqual(shared, [{ title: "Sunday Parlay Club", url: "https://app.test/slips/2" }]);
  assert.equal(feedback.textContent, "Shared link.");
  assert.equal(copied, false);

  setShareFeedback("", undefined, doc as unknown as Document);
  await withGlobals(
    {
      window: { location: { origin: "https://app.test" } },
      navigator: {
        share() {
          const error = new Error("cancel");
          error.name = "AbortError";
          return Promise.reject(error);
        },
      },
      Element: FakeElement,
      document: doc,
    },
    async () => {
      await shareSlipLink(
        button({ "data-share-url": "/slips/2" }) as unknown as Element,
        hooks({
          copyText: () => Promise.resolve(true),
        }),
        doc as unknown as Document,
      );
    },
  );
  assert.equal(feedback.textContent, "");
  assert.equal(feedback.classList.contains("hidden"), true);
});

void test("shareSlipCardImage guards disabled buttons and reports a missing loader", async () => {
  const { doc, feedback } = shareDoc();
  let loads = 0;
  const target = button({ "data-share-feedback": "#unused" }) as FakeElement & { disabled: boolean };
  target.setAttribute("data-share-target", "[data-share-card]");
  target.disabled = false;
  const card = doc.elements.find((element) => element.id === "slip-share-card");
  doc.elements.push(Object.assign(new FakeElement("DIV"), { attrs: new Map([["data-share-card", ""]]) }));
  doc.elements.push(card as FakeElement);

  await withGlobals({ Element: FakeElement, HTMLElement: FakeElement }, async () => {
    await shareSlipCardImage(
      target as unknown as HTMLElement & { disabled: boolean },
      hooks({
        loadHtml2Canvas: () => {
          loads += 1;
          return Promise.resolve(null);
        },
      }),
      doc as unknown as Document,
    );
  });
  assert.equal(loads, 1);
  assert.equal(feedback.textContent, "Screenshot tool unavailable. Copy the link instead.");
  assert.equal(target.disabled, false);

  target.disabled = true;
  loads = 0;
  await withGlobals({ Element: FakeElement, HTMLElement: FakeElement }, async () => {
    await shareSlipCardImage(
      target as unknown as HTMLElement & { disabled: boolean },
      hooks({
        loadHtml2Canvas: () => {
          loads += 1;
          return Promise.resolve(null);
        },
      }),
      doc as unknown as Document,
    );
  });
  assert.equal(loads, 0);
});

void test("downloadBlob clicks a temporary download link and revokes it", () => {
  const doc = new FakeDocument();
  const revoked: string[] = [];
  const timers: Array<() => void> = [];
  withGlobals(
    {
      URL: {
        createObjectURL: () => "blob:slip",
        revokeObjectURL: (url: string) => {
          revoked.push(url);
        },
      },
      setTimeout: (callback: () => void) => {
        timers.push(callback);
        return 1;
      },
      document: doc,
    },
    () => {
      downloadBlob(new Blob(["x"], { type: "image/png" }), "card.png", doc as unknown as Document);
      const link = doc.created[0] as FakeElement & { download?: string };
      assert.equal(link.href, "blob:slip");
      assert.equal(link.download, "card.png");
      assert.equal(link.clicked, 1);
      assert.equal(doc.body.children.length, 0);
      timers[0]?.();
    },
  );
  assert.deepEqual(revoked, ["blob:slip"]);
});

void test("prepareShareClone hides closed details and freezes animations and pointer events", () => {
  const doc = new FakeDocument();
  const closedChild = new FakeElement("DIV");
  const animated = new FakeElement("SPAN");
  animated.setAttribute("id", "slip-share-card");
  doc.querySelectorAll = (selector: string) => {
    if (selector.includes("details:not([open])")) {
      return [closedChild];
    }
    return [animated];
  };
  doc.getElementById = (id: string) => (id === "slip-share-card" ? animated : null);

  prepareShareClone(doc as unknown as Document);

  assert.equal(closedChild.style.display, "none");
  assert.equal(animated.style.pointerEvents, "none");
  assert.equal(animated.style.animation, "none");
  assert.equal(animated.style.transition, "none");
});

void test("shareSlipCardImage captures at 2x with non-transparent background fallback and downloads PNG", async () => {
  const { doc, feedback, card } = shareDoc();
  const target = button({ "data-share-filename": "poster.png" }) as FakeElement & { disabled: boolean };
  target.disabled = false;
  let capturedTarget: Element | null = null;
  const captured: { options: Record<string, unknown> | null } = { options: null };
  const revoked: string[] = [];

  const RealURL = globalThis.URL;
  const fakeURL = Object.assign(
    function FakeURL(input: string, base?: string) {
      return new RealURL(input, base);
    },
    {
      createObjectURL: () => "blob:poster",
      revokeObjectURL: (url: string) => {
        revoked.push(url);
      },
    },
  );
  await withGlobals(
    {
      window: { location: { origin: "https://app.test" } },
      Element: FakeElement,
      HTMLElement: FakeElement,
      document: doc,
      navigator: {},
      getComputedStyle: (el: Element) =>
        (el as unknown) === card ? { backgroundColor: "rgba(0, 0, 0, 0)" } : { backgroundColor: "rgb(17, 24, 39)" },
      URL: fakeURL,
      setTimeout: (cb: () => void) => {
        cb();
        return 1;
      },
    },
    async () => {
      await shareSlipCardImage(
        target as unknown as HTMLElement & { disabled: boolean },
        hooks({
          loadHtml2Canvas: () =>
            Promise.resolve(((el: Element, options: Record<string, unknown>) => {
              capturedTarget = el;
              captured.options = options;
              return Promise.resolve({
                toBlob(cb: (blob: Blob | null) => void) {
                  cb(new Blob(["png"], { type: "image/png" }));
                },
              });
            }) as unknown as Html2Canvas),
        }),
        doc as unknown as Document,
      );
    },
  );

  assert.equal(capturedTarget, card as unknown as Element);
  assert.equal(captured.options?.scale, 2);
  assert.equal(captured.options?.backgroundColor, "rgb(17, 24, 39)");
  assert.equal(captured.options?.onclone, prepareShareClone);
  const link = doc.created[0] as FakeElement & { download?: string };
  assert.equal(link.download, "poster.png");
  assert.equal(link.clicked, 1);
  assert.deepEqual(revoked, ["blob:poster"]);
  assert.equal(feedback.textContent, "Downloaded card PNG.");
  assert.equal(target.disabled, false);
});
