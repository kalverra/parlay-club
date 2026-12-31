import assert from "node:assert/strict";
import { test } from "node:test";

import { FakeDocument, FakeElement } from "./fake-dom.ts";
import { withGlobals } from "./test-globals.ts";
import { showToast, toastToneClasses } from "./toast.ts";

void test("showToast renders an error alert in the body", () => {
  const doc = new FakeDocument();
  const timers: Array<{ callback: () => void; delay: number }> = [];

  withGlobals(
    {
      document: doc,
      setTimeout: (callback: () => void, delay: number) => {
        timers.push({ callback, delay });
        return 1;
      },
      clearTimeout: () => {},
    },
    () => {
      showToast("That didn't go through.");
    },
  );

  assert.equal(doc.body.children.length, 1);
  const toast = doc.body.children[0];
  assert.equal(toast.id, "app-toast");
  assert.equal(toast.getAttribute("role"), "alert");
  assert.equal(toast.textContent, "That didn't go through.");
  assert.match(toast.className, /border-danger/);
  assert.match(toast.className, /bg-danger-soft/);
  assert.equal(timers.length, 1);
  assert.equal(timers[0].delay, 4000);

  timers[0].callback();
  assert.equal(doc.body.children.length, 0);
});

void test("showToast uses a status role and positive tone for success", () => {
  const doc = new FakeDocument();
  withGlobals({ document: doc, setTimeout: () => 1, clearTimeout: () => {} }, () => {
    showToast("Added to your slip.", "success");
  });

  const toast = doc.body.children[0];
  assert.equal(toast.getAttribute("role"), "status");
  assert.match(toast.className, /border-positive/);
  assert.match(toast.className, /bg-positive-soft/);
  assert.equal(toastToneClasses("success"), "border-positive bg-positive-soft px-3 py-2 text-sm text-positive-ink");
  assert.equal(toastToneClasses("error"), "border-danger bg-danger-soft px-3 py-2 text-sm text-danger-ink");
});

void test("showToast replaces an old toast and prefers the topmost open dialog", () => {
  const doc = new FakeDocument();
  const firstDialog = new FakeElement("DIALOG");
  firstDialog.setAttribute("open", "");
  const secondDialog = new FakeElement("DIALOG");
  secondDialog.setAttribute("open", "");
  doc.body.append(firstDialog, secondDialog);

  withGlobals({ document: doc, setTimeout: () => 1, clearTimeout: () => {} }, () => {
    showToast("First");
    assert.equal(secondDialog.children.length, 1);
    assert.equal(doc.body.children.filter((child) => child.id === "app-toast").length, 0);

    showToast("Second");
    assert.equal(secondDialog.children.length, 1);
    assert.equal(secondDialog.children[0].textContent, "Second");
  });
});
