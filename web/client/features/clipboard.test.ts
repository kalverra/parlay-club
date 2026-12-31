import assert from "node:assert/strict";
import { test } from "node:test";

import { FakeDocument, FakeElement } from "../core/fake-dom.ts";
import { withGlobals } from "../core/test-globals.ts";
import { copyInvite, copyText, nudgeMessage, sayCopied, shareNudge } from "./clipboard.ts";

function button(attrs: Record<string, string> = {}): FakeElement {
  const element = new FakeElement("BUTTON");
  for (const [name, value] of Object.entries(attrs)) {
    element.setAttribute(name, value);
  }
  return element;
}

void test("copyText uses the clipboard API when it succeeds", async () => {
  const copied: string[] = [];
  const doc = new FakeDocument();
  await withGlobals(
    {
      navigator: {
        clipboard: {
          writeText(text: string) {
            copied.push(text);
            return Promise.resolve();
          },
        },
      },
    },
    async () => {
      assert.equal(await copyText("https://app.test/slips/1", doc as unknown as Document), true);
    },
  );
  assert.deepEqual(copied, ["https://app.test/slips/1"]);
});

void test("copyText falls back to a hidden textarea when the clipboard refuses", async () => {
  const doc = new FakeDocument();
  let selected = false;
  let command = "";
  Object.assign(doc, {
    execCommand(name: string) {
      command = name;
      return true;
    },
  });
  const created = doc.createElement("textarea");
  created.select = () => {
    selected = true;
  };
  doc.created = [];
  doc.createElement = (tag: string) => {
    const element = new FakeElement(tag.toUpperCase());
    if (tag === "textarea") {
      element.select = () => {
        selected = true;
      };
    }
    doc.created.push(element);
    return element;
  };

  await withGlobals(
    {
      navigator: {
        clipboard: {
          writeText() {
            return Promise.reject(new Error("denied"));
          },
        },
      },
    },
    async () => {
      assert.equal(await copyText("hello", doc as unknown as Document), true);
    },
  );
  assert.equal(selected, true);
  assert.equal(command, "copy");
  assert.equal(doc.body.children.length, 0, "the fallback textarea is removed");
  assert.equal(doc.created[0]?.value, "hello");
  assert.equal(doc.created[0]?.className, "sr-only");
});

void test("copyInvite copies its target input and flashes Copied", async () => {
  const doc = new FakeDocument();
  const source = new FakeElement("INPUT");
  source.value = "/invite/abc";
  source.setAttribute("data-invite", "");
  doc.elements.push(source);
  const target = button({ "data-copy-target": "[data-invite]" });

  const timers: Array<() => void> = [];
  await withGlobals(
    {
      navigator: { clipboard: { writeText: () => Promise.resolve() } },
      setTimeout: (callback: () => void) => {
        timers.push(callback);
        return 1;
      },
    },
    async () => {
      await copyInvite(target as unknown as Element, doc as unknown as Document);
    },
  );
  assert.equal(target.textContent, "Copied");
  timers[0]?.();
  assert.equal(target.textContent, "");
});

void test("nudgeMessage reads the slip, formatted close time, and absolute link", () => {
  const close = "2026-12-31T18:30:00Z";
  const expectedClose = new Intl.DateTimeFormat(undefined, {
    weekday: "short",
    hour: "numeric",
    minute: "2-digit",
  }).format(new Date(close));
  const target = button({
    "data-nudge-slip": "Sunday slip",
    "data-nudge-close": close,
    "data-nudge-path": "/slips/12",
  });
  assert.equal(
    nudgeMessage(target as unknown as Element, "https://app.test"),
    `Waiting on you for Sunday slip. Picks close ${expectedClose}. https://app.test/slips/12`,
  );

  const fallback = button({ "data-nudge-path": "/slips/5" });
  assert.equal(
    nudgeMessage(fallback as unknown as Element, "https://app.test"),
    "Waiting on you for our slip. https://app.test/slips/5",
  );
});

void test("shareNudge prefers native share and falls back to copying", async () => {
  const target = button({ "data-nudge-path": "/slips/5" });
  const shared: Array<{ text?: string }> = [];
  await withGlobals(
    {
      window: { location: { origin: "https://app.test" } },
      navigator: {
        share(payload: { text?: string }) {
          shared.push(payload);
          return Promise.resolve();
        },
      },
    },
    async () => {
      await shareNudge(target as unknown as Element);
    },
  );
  assert.equal(shared.length, 1);
  assert.match(shared[0].text ?? "", /https:\/\/app\.test\/slips\/5$/);

  const loaded = button({ "data-nudge-path": "/slips/5" });
  const timers: Array<() => void> = [];
  await withGlobals(
    {
      window: { location: { origin: "https://app.test" } },
      document: new FakeDocument(),
      navigator: { clipboard: { writeText: () => Promise.resolve() } },
      setTimeout: (callback: () => void) => {
        timers.push(callback);
        return 1;
      },
    },
    async () => {
      await shareNudge(loaded as unknown as Element);
    },
  );
  assert.equal(loaded.textContent, "Nudge copied");
  timers[0]?.();
});

void test("sayCopied restores the original label after the flash", () => {
  const target = button();
  target.textContent = "Copy";
  const timers: Array<() => void> = [];
  withGlobals(
    {
      setTimeout: (callback: () => void) => {
        timers.push(callback);
        return 1;
      },
    },
    () => {
      sayCopied(target as unknown as Element, "Link copied");
    },
  );
  assert.equal(target.textContent, "Link copied");
  timers[0]?.();
  assert.equal(target.textContent, "Copy");
});
