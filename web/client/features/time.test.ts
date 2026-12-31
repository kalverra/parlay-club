import assert from "node:assert/strict";
import { test } from "node:test";

import type { ClientContext } from "../core/context.ts";
import { FakeDocument, FakeElement } from "../core/fake-dom.ts";
import { withGlobals } from "../core/test-globals.ts";
import { formatTimeElement, formatTimes, initTime } from "./time.ts";

const iso = "2026-12-31T18:30:00Z";
const expected = new Intl.DateTimeFormat(undefined, {
  weekday: "short",
  hour: "numeric",
  minute: "2-digit",
}).format(new Date(iso));

function timeElement(value: string | null = iso): FakeElement {
  const element = new FakeElement("TIME");
  if (value !== null) {
    element.setAttribute("datetime", value);
  }
  return element;
}

function captureBus() {
  const handlers = new Map<string, Array<(event: Event) => void>>();
  const ctx: ClientContext = {
    bus: {
      on(name, handler) {
        const list = handlers.get(name) ?? [];
        list.push((event) => handler(event, {}));
        handlers.set(name, list);
        return () => {};
      },
    },
  };
  return { ctx, handlers };
}

void test("formatTimeElement formats valid ISO times and ignores invalid ones", () => {
  assert.deepEqual(expected.length > 0, true);
  const valid = timeElement();
  formatTimeElement(valid as unknown as Element);
  assert.equal(valid.textContent, expected);

  const invalid = timeElement("not-a-date");
  invalid.textContent = "Original";
  formatTimeElement(invalid as unknown as Element);
  assert.equal(invalid.textContent, "Original");

  const missing = timeElement(null);
  missing.textContent = "Original";
  formatTimeElement(missing as unknown as Element);
  assert.equal(missing.textContent, "Original");
});

void test("formatTimes formats a matching root and all descendant time elements", () => {
  const root = timeElement();
  const child = timeElement();
  const nested = new FakeElement("DIV");
  nested.appendChild(child);
  root.appendChild(nested);
  withGlobals({ Element: FakeElement }, () => {
    formatTimes(root as unknown as Element);
  });
  assert.equal(root.textContent, expected);
  assert.equal(child.textContent, expected);

  withGlobals({ Element: FakeElement }, () => {
    formatTimes(null);
    formatTimes(undefined);
  });
});

void test("initTime formats on load and after document and out-of-band swaps", () => {
  const doc = new FakeDocument();
  const existing = timeElement();
  doc.elements.push(existing);
  const { ctx, handlers } = captureBus();

  withGlobals({ Element: FakeElement, document: doc }, () => {
    initTime(ctx, doc as unknown as Document);
  });
  assert.equal(existing.textContent, expected);
  assert.equal((handlers.get("htmx:afterSwap") ?? []).length, 1);
  assert.equal((handlers.get("htmx:oobAfterSwap") ?? []).length, 1);

  const swapped = timeElement();
  const event = { target: swapped } as unknown as Event;
  withGlobals({ Element: FakeElement, document: doc }, () => {
    handlers.get("htmx:afterSwap")?.[0](event);
  });
  assert.equal(swapped.textContent, expected);

  const oob = timeElement();
  const oobEvent = { target: oob } as unknown as Event;
  withGlobals({ Element: FakeElement, document: doc }, () => {
    handlers.get("htmx:oobAfterSwap")?.[0](oobEvent);
  });
  assert.equal(oob.textContent, expected);
});
