import assert from "node:assert/strict";
import { test } from "node:test";

import type { HtmxEventDetail } from "../core/htmx.ts";
import {
  clearTapPending,
  createFeedbackState,
  handleConfirmPulseSwap,
  handlePendingAfterRequest,
  handlePendingBeforeRequest,
  tapPendingTargets,
} from "./feedback.ts";

class FakeElement {
  tagName: string;
  nodeType = 1;
  isConnected = true;
  attrs = new Map<string, string>();
  classes = new Set<string>();
  parent: FakeElement | null = null;
  children: FakeElement[] = [];
  offsetWidth = 100;
  listeners = new Map<string, () => void>();
  classList = {
    add: (...names: string[]) => {
      for (const name of names) this.classes.add(name);
    },
    remove: (...names: string[]) => {
      for (const name of names) this.classes.delete(name);
    },
    contains: (name: string) => this.classes.has(name),
  };

  constructor(tag = "DIV") {
    this.tagName = tag;
  }
  getAttribute(name: string): string | null {
    return this.attrs.get(name) ?? null;
  }
  setAttribute(name: string, value: string): void {
    this.attrs.set(name, value);
  }
  removeAttribute(name: string): void {
    this.attrs.delete(name);
  }
  hasAttribute(name: string): boolean {
    return this.attrs.has(name);
  }
  matches(selector: string): boolean {
    if (selector === "form") return this.tagName === "FORM";
    if (selector === 'button, a[href], [role="button"]') {
      return this.tagName === "BUTTON" || this.tagName === "A";
    }
    if (selector === "[data-confirm-pulse]") return this.hasAttribute("data-confirm-pulse");
    return false;
  }
  closest(selector: string): FakeElement | null {
    if (this.matches(selector)) return this;
    return this.parent ? this.parent.closest(selector) : null;
  }
  querySelectorAll(selector: string): FakeElement[] {
    if (selector === 'button[type="submit"], button:not([type]), input[type="submit"]') {
      return this.children.filter((child) => child.tagName === "BUTTON" || child.tagName === "INPUT");
    }
    if (selector === "[data-confirm-pulse]") {
      return this.children.flatMap((child) => (child.matches(selector) ? [child] : []));
    }
    return [];
  }
  appendChild(child: FakeElement): FakeElement {
    child.parent = this;
    this.children.push(child);
    return child;
  }
  addEventListener(type: string, listener: () => void): void {
    this.listeners.set(type, listener);
  }
}

function restoreDescriptor(name: string, descriptor: PropertyDescriptor | undefined): void {
  if (descriptor) {
    Object.defineProperty(globalThis, name, descriptor);
  } else {
    Reflect.deleteProperty(globalThis, name);
  }
}

function withGlobals<T>(values: Record<string, unknown>, run: () => T): T {
  const originals = Object.fromEntries(
    Object.keys(values).map((name) => [name, Object.getOwnPropertyDescriptor(globalThis, name)]),
  );
  for (const [name, value] of Object.entries(values)) {
    Object.defineProperty(globalThis, name, { value, configurable: true });
  }
  try {
    return run();
  } finally {
    for (const [name, descriptor] of Object.entries(originals)) {
      restoreDescriptor(name, descriptor);
    }
  }
}

void test("tapPendingTargets marks a form and its submit controls", () => {
  const form = new FakeElement("FORM");
  const submit = new FakeElement("BUTTON");
  submit.setAttribute("type", "submit");
  const other = new FakeElement("SPAN");
  form.appendChild(submit);
  form.appendChild(other);

  withGlobals({ HTMLElement: FakeElement }, () => {
    const targets = tapPendingTargets({ elt: form } as unknown as HtmxEventDetail);
    assert.deepEqual(targets, [form, submit]);
  });
});

void test("tapPendingTargets marks a button and its enclosing form", () => {
  const form = new FakeElement("FORM");
  const button = new FakeElement("BUTTON");
  form.appendChild(button);
  withGlobals({ HTMLElement: FakeElement }, () => {
    const targets = tapPendingTargets({ elt: button } as unknown as HtmxEventDetail);
    assert.deepEqual(targets, [button, form]);
  });
  withGlobals({ HTMLElement: FakeElement }, () => {
    assert.deepEqual(tapPendingTargets({}), []);
  });
});

void test("handlePendingBeforeRequest gates pending state to activation user requests", () => {
  const state = createFeedbackState();
  const button = new FakeElement("BUTTON");
  let prevented = false;
  const event = {
    defaultPrevented: false,
    preventDefault: () => {
      prevented = true;
    },
  } as unknown as Event;
  const detail = {
    elt: button,
    xhr: {},
    requestConfig: { verb: "post", triggeringEvent: { type: "input" } },
  } as unknown as HtmxEventDetail;

  withGlobals({ HTMLElement: FakeElement, Element: FakeElement }, () => {
    handlePendingBeforeRequest(event, detail, state);
    assert.equal(button.classes.has("ui-tap-pending"), false, "type-ahead requests stay unmarked");

    const clickDetail = {
      ...detail,
      requestConfig: { verb: "post", triggeringEvent: { type: "click" } },
    } as unknown as HtmxEventDetail;
    handlePendingBeforeRequest(event, clickDetail, state);
    assert.equal(button.classes.has("ui-tap-pending"), true);
    assert.equal(button.getAttribute("aria-busy"), "true");
    assert.equal(state.pendingTapRequests.has(clickDetail.xhr ?? {}), true);

    handlePendingBeforeRequest(event, clickDetail, state);
    assert.equal(prevented, true, "a second tap while pending is cancelled");
  });
});

void test("handlePendingBeforeRequest ignores background requests", () => {
  const state = createFeedbackState();
  const button = new FakeElement("BUTTON");
  const event = { defaultPrevented: false, preventDefault: () => {} } as unknown as Event;
  const detail = {
    elt: button,
    xhr: {},
    requestConfig: { verb: "get", triggeringEvent: { type: "load" } },
  } as unknown as HtmxEventDetail;
  withGlobals({ HTMLElement: FakeElement }, () => {
    handlePendingBeforeRequest(event, detail, state);
  });
  assert.equal(button.classes.has("ui-tap-pending"), false);
  assert.equal(state.pendingTapRequests.has({}), false);
});

void test("clearTapPending removes the pending class and aria-busy", () => {
  const button = new FakeElement("BUTTON");
  button.classes.add("ui-tap-pending");
  button.setAttribute("aria-busy", "true");
  clearTapPending({ targets: [button as unknown as HTMLElement], pulsed: false });
  assert.equal(button.classes.has("ui-tap-pending"), false);
  assert.equal(button.hasAttribute("aria-busy"), false);
});

void test("handlePendingAfterRequest clears pending state and pulses a marked ancestor", () => {
  const state = createFeedbackState();
  const marked = new FakeElement("DIV");
  marked.setAttribute("data-confirm-pulse", "");
  const button = new FakeElement("BUTTON");
  marked.appendChild(button);
  const xhr = {};
  const entry = { targets: [button as unknown as HTMLElement], pulsed: false };
  state.pendingTapRequests.set(xhr, entry);
  button.classes.add("ui-tap-pending");
  button.setAttribute("aria-busy", "true");

  withGlobals({ HTMLElement: FakeElement, Element: FakeElement }, () => {
    handlePendingAfterRequest({ xhr, successful: true, elt: button } as unknown as HtmxEventDetail, state);
    assert.equal(button.classes.has("ui-tap-pending"), false);
    assert.equal(marked.classes.has("ui-confirm-pulse"), true);
    marked.listeners.get("animationend")?.();
  });
});

void test("handleConfirmPulseSwap only pulses a successful swap once per pending tap", () => {
  const state = createFeedbackState();
  const root = new FakeElement("DIV");
  root.setAttribute("data-confirm-pulse", "");
  const xhr = { status: 200 };
  const entry = { targets: [], pulsed: false };
  state.pendingTapRequests.set(xhr, entry);
  const event = { target: root } as unknown as Event;
  const detail = { xhr } as unknown as HtmxEventDetail;

  const fakeDocument = { body: new FakeElement("BODY"), documentElement: new FakeElement("HTML") };
  withGlobals({ HTMLElement: FakeElement, Element: FakeElement, document: fakeDocument }, () => {
    const failed = { status: 422 } as unknown as HtmxEventDetail;
    handleConfirmPulseSwap(event, failed, state);
    assert.equal(root.classes.has("ui-confirm-pulse"), false, "error responses do not pulse");
    assert.equal(entry.pulsed, false);

    handleConfirmPulseSwap(event, detail, state);
    assert.equal(root.classes.has("ui-confirm-pulse"), true);
    assert.equal(entry.pulsed, true);
    root.listeners.get("animationend")?.();

    root.classes.clear();
    handleConfirmPulseSwap(event, detail, state);
    assert.equal(root.classes.has("ui-confirm-pulse"), false, "a second swap does not pulse again");
  });
});
