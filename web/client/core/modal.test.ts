import assert from "node:assert/strict";
import { test } from "node:test";

import type { HtmxXhr } from "./htmx.ts";
import {
  clearSheetBodyAfterClose,
  closeModalSheet,
  modalFocusTarget,
  modalRequestTrigger,
  modalTriggerFallbackSelector,
  openModalSheet,
  rememberModalRequestTrigger,
  restoreModalFocus,
} from "./modal.ts";

type Listener = (event: Event) => void;

class FakeElement {
  id = "";
  tagName = "DIV";
  isConnected = true;
  disabled = false;
  attrs = new Map<string, string>();
  dataset: Record<string, string> = {};
  listeners = new Map<string, Listener[]>();
  parent: FakeElement | null = null;
  children: FakeElement[] = [];
  classNames = new Set<string>();
  focusedWith: unknown = undefined;

  constructor(tag = "DIV") {
    this.tagName = tag;
  }

  get classList() {
    return {
      contains: (name: string) => this.classNames.has(name),
    };
  }

  getAttribute(name: string): string | null {
    return this.attrs.get(name) ?? null;
  }

  setAttribute(name: string, value: string): void {
    this.attrs.set(name, value);
  }

  hasAttribute(name: string): boolean {
    return this.attrs.has(name);
  }

  addEventListener(type: string, listener: Listener): void {
    const list = this.listeners.get(type) ?? [];
    list.push(listener);
    this.listeners.set(type, list);
  }

  removeEventListener(type: string, listener: Listener): void {
    const list = this.listeners.get(type);
    if (!list) {
      return;
    }
    this.listeners.set(
      type,
      list.filter((entry) => entry !== listener),
    );
  }

  dispatch(type: string, event: Event): void {
    for (const listener of [...(this.listeners.get(type) ?? [])]) {
      listener(event);
    }
  }

  contains(node: unknown): boolean {
    if (node === this) {
      return true;
    }
    return this.children.some((child) => child.contains(node));
  }

  closest(selector: string): FakeElement | null {
    if (selector.includes("hidden") && this.classNames.has("hidden")) {
      return this;
    }
    return this.parent ? this.parent.closest(selector) : null;
  }

  querySelector(selector: string): FakeElement | null {
    void selector;
    return null;
  }

  querySelectorAll(selector: string): FakeElement[] {
    void selector;
    return [];
  }

  focus(options?: { preventScroll?: boolean }): void {
    this.focusedWith = options;
    const active = (globalThis as unknown as { document?: FakeDocument }).document;
    if (active) {
      active.activeElement = this;
    }
  }
}

class FakeDocument {
  activeElement: unknown = null;
  body: FakeElement = new FakeElement("BODY");
  queryResults = new Map<string, FakeElement | null>();

  querySelector<T extends Element = Element>(selector: string): T | null {
    if (!this.queryResults.has(selector)) {
      return null;
    }
    return (this.queryResults.get(selector) ?? null) as unknown as T | null;
  }
}

function withFakeDom<T>(doc: FakeDocument, run: () => T): T {
  const originalElement = Object.getOwnPropertyDescriptor(globalThis, "Element");
  const originalHTMLElement = Object.getOwnPropertyDescriptor(globalThis, "HTMLElement");
  const originalDocument = Object.getOwnPropertyDescriptor(globalThis, "document");
  Object.defineProperty(globalThis, "Element", { value: FakeElement, configurable: true });
  Object.defineProperty(globalThis, "HTMLElement", { value: FakeElement, configurable: true });
  Object.defineProperty(globalThis, "document", { value: doc, configurable: true });
  try {
    return run();
  } finally {
    restoreDescriptor("Element", originalElement);
    restoreDescriptor("HTMLElement", originalHTMLElement);
    restoreDescriptor("document", originalDocument);
  }
}

function restoreDescriptor(name: string, descriptor: PropertyDescriptor | undefined): void {
  if (descriptor) {
    Object.defineProperty(globalThis, name, descriptor);
  } else {
    Reflect.deleteProperty(globalThis, name);
  }
}

function asElement(element: FakeElement): Element {
  return element as unknown as Element;
}

function asHTMLElement(element: FakeElement): HTMLElement {
  return element as unknown as HTMLElement;
}

function eventWithTarget(target: unknown): Event {
  return { target } as unknown as Event;
}

type FakeDialog = FakeElement & {
  open: boolean;
  showModalCalls: number;
  closeCalls: number;
  showModal(): void;
  close(): void;
};

function openDialogFixture(doc: FakeDocument): FakeDialog {
  const dialog = new FakeElement("DIALOG") as FakeDialog;
  dialog.open = false;
  dialog.showModalCalls = 0;
  dialog.closeCalls = 0;
  dialog.showModal = () => {
    dialog.showModalCalls += 1;
    dialog.open = true;
  };
  dialog.close = () => {
    dialog.closeCalls += 1;
    dialog.open = false;
    doc.activeElement = doc.body;
  };
  doc.body.children.push(dialog);
  return dialog;
}

void test("modalTriggerFallbackSelector escapes both selector call shapes", () => {
  const originalCSS = Object.getOwnPropertyDescriptor(globalThis, "CSS");
  Reflect.deleteProperty(globalThis, "CSS");
  withFakeDom(new FakeDocument(), () => {
    try {
      const explicit = new FakeElement("BUTTON");
      explicit.setAttribute("data-modal-return", "#stable-return");
      assert.equal(modalTriggerFallbackSelector(asElement(explicit)), "#stable-return");

      const byID = new FakeElement("BUTTON");
      byID.id = 'leg"one';
      assert.equal(modalTriggerFallbackSelector(asElement(byID)), '#leg\\"one');

      const plainID = new FakeElement("A");
      plainID.id = "leg-sheet";
      assert.equal(modalTriggerFallbackSelector(asElement(plainID)), "#leg-sheet");

      const hxTrigger = new FakeElement("BUTTON");
      hxTrigger.setAttribute("hx-get", '/slips/1?a="b"');
      assert.equal(modalTriggerFallbackSelector(asElement(hxTrigger)), 'button[hx-get="/slips/1?a=\\"b\\""]');

      const postTrigger = new FakeElement("A");
      postTrigger.setAttribute("hx-post", "/slips/1/pick");
      assert.equal(modalTriggerFallbackSelector(asElement(postTrigger)), 'a[hx-post="/slips/1/pick"]');

      const trackTrigger = new FakeElement("BUTTON");
      trackTrigger.setAttribute("data-track", 'open"tray');
      assert.equal(modalTriggerFallbackSelector(asElement(trackTrigger)), '[data-track="open\\"tray"]');

      assert.equal(modalTriggerFallbackSelector(asElement(new FakeElement())), "");
      assert.equal(modalTriggerFallbackSelector(null), "");
    } finally {
      if (originalCSS) {
        Object.defineProperty(globalThis, "CSS", originalCSS);
      }
    }
  });
});

void test("modalFocusTarget prefers explicit focus, then autofocus, a visible field, and the heading", () => {
  withFakeDom(new FakeDocument(), () => {
    const preferred = new FakeElement("INPUT");
    const autofocus = new FakeElement("INPUT");
    const hiddenField = new FakeElement("INPUT");
    hiddenField.classNames.add("sr-only");
    const visibleField = new FakeElement("INPUT");
    const heading = new FakeElement("H2");
    const dialog = new FakeElement("DIALOG");
    dialog.querySelector = (selector: string) => {
      if (selector === "[data-modal-focus]") {
        return preferred;
      }
      if (selector === "[autofocus]") {
        return autofocus;
      }
      if (selector === 'h1, h2, [role="heading"]') {
        return heading;
      }
      return null;
    };
    dialog.querySelectorAll = () => [hiddenField, visibleField];

    assert.equal(modalFocusTarget(asHTMLElement(dialog)), preferred);

    preferred.disabled = true;
    assert.equal(modalFocusTarget(asHTMLElement(dialog)), autofocus);

    autofocus.disabled = true;
    assert.equal(modalFocusTarget(asHTMLElement(dialog)), visibleField);

    dialog.querySelectorAll = () => [hiddenField];
    assert.equal(modalFocusTarget(asHTMLElement(dialog)), heading);
    assert.equal(heading.getAttribute("tabindex"), "-1");

    dialog.querySelectorAll = () => [];
    dialog.querySelector = () => null;
    assert.equal(modalFocusTarget(asHTMLElement(dialog)), null);
    assert.equal(modalFocusTarget(null), null);
  });
});

void test("open modal sheet stores the opener and focus restore returns focus once", () => {
  const doc = new FakeDocument();
  doc.body = new FakeElement("BODY");
  withFakeDom(doc, () => {
    const dialog = openDialogFixture(doc);
    const opener = new FakeElement("BUTTON");
    opener.id = "open-leg";
    doc.body.children.push(opener);

    openModalSheet(asHTMLElement(dialog), asElement(opener));
    openModalSheet(asHTMLElement(dialog), asElement(opener));
    assert.equal(dialog.showModalCalls, 1, "the sheet opens once while already open");
    assert.equal(dialog.dataset.modalFallbackSelector, "#open-leg");
    assert.equal(dialog.dataset.modalSheetWired, "true");

    dialog.dispatch("close", eventWithTarget(dialog));
    assert.equal(opener.focusedWith instanceof Object, true);
    assert.deepEqual(opener.focusedWith, { preventScroll: true });
    assert.equal(doc.activeElement, opener);
    assert.equal(dialog.dataset.modalFallbackSelector, undefined);

    const secondOpener = new FakeElement("BUTTON");
    openModalSheet(asHTMLElement(dialog), asElement(secondOpener));
    closeModalSheet(asHTMLElement(dialog));
    assert.equal(dialog.closeCalls, 1);
    closeModalSheet(asHTMLElement(dialog));
    assert.equal(dialog.closeCalls, 1, "closing an already closed sheet is a no-op");
  });
});

void test("restoreModalFocus falls back to a stable selector and ignores broken selectors", () => {
  const doc = new FakeDocument();
  doc.body = new FakeElement("BODY");
  withFakeDom(doc, () => {
    const dialog = openDialogFixture(doc);
    const opener = new FakeElement("BUTTON");
    opener.id = "swapped-opener";
    const fallback = new FakeElement("BUTTON");
    fallback.id = "swapped-opener";
    doc.queryResults.set("#swapped-opener", fallback);

    openModalSheet(asHTMLElement(dialog), asElement(opener));
    opener.isConnected = false;
    const closeEvent = eventWithTarget(dialog);
    dialog.dispatch("close", closeEvent);
    assert.equal(fallback.focusedWith instanceof Object, true);
    assert.equal(doc.activeElement, fallback);
    assert.equal(dialog.dataset.modalFallbackSelector, undefined);

    const brokenDialog = openDialogFixture(doc);
    const brokenOpener = new FakeElement("BUTTON");
    brokenOpener.id = "broken-opener";
    openModalSheet(asHTMLElement(brokenDialog), asElement(brokenOpener));
    brokenOpener.isConnected = false;
    doc.querySelector = () => {
      throw new Error("invalid selector");
    };
    doc.activeElement = doc.body;
    assert.doesNotThrow(() => restoreModalFocus(asHTMLElement(brokenDialog)));
    assert.equal(doc.activeElement, doc.body);
  });
});

void test("clearSheetBodyAfterClose waits for the close transition and skips re-opened sheets", (t) => {
  t.mock.timers.enable({ apis: ["setTimeout"] });
  const doc = new FakeDocument();
  withFakeDom(doc, () => {
    const dialog = openDialogFixture(doc);
    let clears = 0;
    clearSheetBodyAfterClose(asHTMLElement(dialog), () => {
      clears += 1;
    });
    assert.equal(clears, 0);

    dialog.open = false;
    dialog.dispatch("close", eventWithTarget(dialog));
    dialog.dispatch("transitionend", eventWithTarget(dialog));
    assert.equal(clears, 1);

    const second = openDialogFixture(doc);
    let secondClears = 0;
    clearSheetBodyAfterClose(asHTMLElement(second), () => {
      secondClears += 1;
    });
    second.open = false;
    second.dispatch("close", eventWithTarget(second));
    second.open = true;
    second.dispatch("transitionend", eventWithTarget(second));
    assert.equal(secondClears, 0, "a re-opened sheet keeps its body");

    const timed = openDialogFixture(doc);
    let timedClears = 0;
    clearSheetBodyAfterClose(asHTMLElement(timed), () => {
      timedClears += 1;
    });
    timed.open = false;
    timed.dispatch("close", eventWithTarget(timed));
    t.mock.timers.tick(220);
    assert.equal(timedClears, 1, "the timer clears when transitionend never fires");
  });
});

void test("modal request triggers remember the initiating element by xhr", () => {
  withFakeDom(new FakeDocument(), () => {
    const trigger = new FakeElement("BUTTON");
    const xhr = {} as HtmxXhr;
    const event = new CustomEvent("htmx:beforeRequest", { detail: { xhr, elt: asElement(trigger) } });
    rememberModalRequestTrigger(event);
    assert.equal(modalRequestTrigger(event), asElement(trigger));

    const otherXhr = {} as HtmxXhr;
    const otherEvent = new CustomEvent("htmx:beforeRequest", { detail: { xhr: otherXhr } });
    assert.equal(modalRequestTrigger(otherEvent), null);
    const eltEvent = new CustomEvent("htmx:beforeRequest", { detail: { elt: asElement(trigger) } });
    assert.equal(modalRequestTrigger(eltEvent), asElement(trigger));
  });
});
