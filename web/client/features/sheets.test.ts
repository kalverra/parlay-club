import assert from "node:assert/strict";
import { test } from "node:test";

import type { ClientContext } from "../core/context.ts";
import { FakeDocument, FakeElement } from "../core/fake-dom.ts";
import { withGlobals } from "../core/test-globals.ts";
import { closeLegGradeMenus, closeReceiptPills, closeSlipOverflows, handleSheetClick, initSheets } from "./sheets.ts";

function makeDialog(id: string): FakeElement {
  const dialog = new FakeElement("DIALOG");
  dialog.id = id;
  dialog.setAttribute("id", id);
  dialog.open = true;
  dialog.setAttribute("open", "");
  const body = new FakeElement("DIV");
  body.id = `${id}-body`;
  dialog.appendChild(body);
  return dialog;
}

void test("handleSheetClick closes pick-tray, leg, pick-swap, and bet-add dialogs on backdrop click", () => {
  const cases = ["pick-tray-sheet", "leg-sheet", "pick-swap", "bet-add-dialog"] as const;

  for (const id of cases) {
    const fakeDocument = new FakeDocument();
    const dialog = makeDialog(id);
    const body = dialog.children[0];
    if (id === "pick-tray-sheet") {
      body.id = "pick-tray-body";
      body.setAttribute("id", "pick-tray-body");
    } else if (id === "leg-sheet") {
      body.id = "leg-sheet-body";
      body.setAttribute("id", "leg-sheet-body");
    } else if (id === "pick-swap") {
      body.id = "pick-swap-body";
      body.setAttribute("id", "pick-swap-body");
    } else {
      body.id = "bet-add-dialog-body";
      body.setAttribute("id", "bet-add-dialog-body");
    }
    fakeDocument.elements = [dialog];

    let closeCalls = 0;
    const dialogWithClose = dialog as FakeElement & { close: () => void };
    dialogWithClose.close = () => {
      closeCalls += 1;
      dialog.open = false;
      dialog.removeAttribute("open");
    };

    const ctx: ClientContext = { bus: { on: () => () => {} } };
    withGlobals(
      {
        document: fakeDocument,
        window: { htmx: undefined },
        Element: FakeElement,
        HTMLElement: FakeElement,
        HTMLDialogElement: FakeElement,
        HTMLDetailsElement: FakeElement,
      },
      () => {
        initSheets(ctx);
        // Clicking inside the dialog body must not trigger backdrop close.
        assert.equal(handleSheetClick(body as unknown as Element), false);
        assert.equal(closeCalls, 0);
        // Clicking the dialog element itself (backdrop) closes it and stops dispatch.
        assert.equal(handleSheetClick(dialog as unknown as Element), true);
        assert.equal(closeCalls, 1);
      },
    );
  }
});

void test("closeSlipOverflows closes only open overflow menus outside the click target", () => {
  const fakeDocument = new FakeDocument();
  const menuA = new FakeElement("DETAILS");
  menuA.setAttribute("data-slip-overflow", "");
  menuA.setAttribute("open", "");
  const insideA = new FakeElement("BUTTON");
  menuA.appendChild(insideA);

  const menuB = new FakeElement("DETAILS");
  menuB.setAttribute("data-slip-overflow", "");
  menuB.setAttribute("open", "");

  const outside = new FakeElement("DIV");
  fakeDocument.elements = [menuA, menuB, outside];

  withGlobals({ document: fakeDocument }, () => {
    closeSlipOverflows({ target: insideA } as unknown as Event);
    assert.equal(menuA.open, true);
    assert.equal(menuB.open, false);

    menuB.open = true;
    menuB.setAttribute("open", "");
    closeSlipOverflows({ target: outside } as unknown as Event);
    assert.equal(menuA.open, false);
    assert.equal(menuB.open, false);
  });
});

void test("closeLegGradeMenus closes only open grade menus outside the click target", () => {
  const fakeDocument = new FakeDocument();
  const menuA = new FakeElement("DETAILS");
  menuA.setAttribute("data-leg-grade-menu", "");
  menuA.setAttribute("open", "");
  const insideA = new FakeElement("BUTTON");
  menuA.appendChild(insideA);

  const menuB = new FakeElement("DETAILS");
  menuB.setAttribute("data-leg-grade-menu", "");
  menuB.setAttribute("open", "");

  const outside = new FakeElement("P");
  fakeDocument.elements = [menuA, menuB, outside];

  withGlobals({ document: fakeDocument }, () => {
    closeLegGradeMenus({ target: insideA } as unknown as Event);
    assert.equal(menuA.open, true);
    assert.equal(menuB.open, false);

    menuB.open = true;
    menuB.setAttribute("open", "");
    closeLegGradeMenus({ target: outside } as unknown as Event);
    assert.equal(menuA.open, false);
    assert.equal(menuB.open, false);
  });
});

void test("closeReceiptPills closes sibling pills on outside click while sparing term tips", () => {
  const fakeDocument = new FakeDocument();
  const chancePill = new FakeElement("DETAILS");
  chancePill.setAttribute("data-chance-pill", "2");
  chancePill.setAttribute("open", "");
  const chanceSummary = new FakeElement("SUMMARY");
  chancePill.appendChild(chanceSummary);

  const valuePill = new FakeElement("DETAILS");
  valuePill.setAttribute("data-value-pill", "fair");
  valuePill.setAttribute("open", "");
  const valueSummary = new FakeElement("SUMMARY");
  valuePill.appendChild(valueSummary);

  const tipBody = new FakeElement("SPAN");
  tipBody.setAttribute("data-term-tip-body", "");
  const tipLink = new FakeElement("A");
  tipBody.appendChild(tipLink);

  const outside = new FakeElement("DIV");
  fakeDocument.elements = [chancePill, valuePill, tipBody, outside];

  withGlobals({ document: fakeDocument, Element: FakeElement }, () => {
    // Clicking inside a floating term tip must leave open receipt pills intact.
    closeReceiptPills({ target: tipLink } as unknown as Event);
    assert.equal(chancePill.open, true);
    assert.equal(valuePill.open, true);

    // Clicking inside chance pill keeps it open and closes the sibling value pill.
    closeReceiptPills({ target: chanceSummary } as unknown as Event);
    assert.equal(chancePill.open, true);
    assert.equal(valuePill.open, false);

    // Clicking outside closes the remaining open pill.
    closeReceiptPills({ target: outside } as unknown as Event);
    assert.equal(chancePill.open, false);
  });
});

void test("initSheets closes sibling receipt pills on capture toggle", () => {
  const fakeDocument = new FakeDocument();
  const chancePill = new FakeElement("DETAILS");
  chancePill.setAttribute("data-chance-pill", "2");
  chancePill.setAttribute("open", "");

  const valuePill = new FakeElement("DETAILS");
  valuePill.setAttribute("data-value-pill", "good");
  valuePill.setAttribute("open", "");

  fakeDocument.elements = [chancePill, valuePill];
  const ctx: ClientContext = { bus: { on: () => () => {} } };

  withGlobals(
    {
      document: fakeDocument,
      window: { htmx: undefined },
      Element: FakeElement,
      HTMLElement: FakeElement,
      HTMLDialogElement: FakeElement,
      HTMLDetailsElement: FakeElement,
    },
    () => {
      initSheets(ctx);
      fakeDocument.dispatch("toggle", { target: valuePill } as unknown as Event);
    },
  );

  assert.equal(chancePill.open, false);
  assert.equal(valuePill.open, true);
});
