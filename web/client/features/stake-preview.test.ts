import assert from "node:assert/strict";
import { test } from "node:test";

import {
  PREVIEW_STAKE_STORAGE_KEY,
  applyPreviewStake,
  formatPreviewDollars,
  readSavedPreviewStake,
  restoreTrayPayoutStake,
  savePreviewStake,
  setPayoutChipState,
  updatePayoutContainer,
} from "./stake-preview.ts";

class FakeStorage {
  values = new Map<string, string>();
  getItem(key: string): string | null {
    return this.values.get(key) ?? null;
  }
  setItem(key: string, value: string): void {
    this.values.set(key, value);
  }
  removeItem(key: string): void {
    this.values.delete(key);
  }
}

class FakeClassList {
  classes = new Set<string>();
  add(...names: string[]): void {
    for (const name of names) this.classes.add(name);
  }
  remove(...names: string[]): void {
    for (const name of names) this.classes.delete(name);
  }
  contains(name: string): boolean {
    return this.classes.has(name);
  }
}

class FakeElement {
  attrs = new Map<string, string>();
  classes = new FakeClassList();
  textContent = "";
  childrenBySelector = new Map<string, FakeElement[]>();
  querySelectorMap = new Map<string, FakeElement | null>();
  matchesValue = false;
  labels: { label: FakeElement; profit: FakeElement; chips: FakeElement[] } = {
    label: null as unknown as FakeElement,
    profit: null as unknown as FakeElement,
    chips: [],
  };

  get classList() {
    return this.classes;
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
  matches(selector: string): boolean {
    return selector === "[data-payout]" ? this.matchesValue : false;
  }
  querySelector(selector: string): FakeElement | null {
    return this.querySelectorMap.get(selector) ?? null;
  }
  querySelectorAll(selector: string): FakeElement[] {
    return this.childrenBySelector.get(selector) ?? [];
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

function makeContainer(options: { odds?: string; chips?: string[] } = {}): FakeElement {
  const container = new FakeElement();
  container.attrs.set("data-decimal-odds", options.odds ?? "2.5");
  const label = new FakeElement();
  const profit = new FakeElement();
  container.querySelectorMap.set("[data-payout-label]", label);
  container.querySelectorMap.set("[data-payout-profit]", profit);
  const chips = (options.chips ?? []).map((stake) => {
    const chip = new FakeElement();
    chip.attrs.set("data-payout-stake", stake);
    return chip;
  });
  container.childrenBySelector.set("[data-payout-stake]", chips);
  container.labels = { label, profit, chips };
  return container;
}

void test("formatPreviewDollars prints whole and cent amounts and rejects invalid values", () => {
  assert.equal(formatPreviewDollars(0), "$0");
  assert.equal(formatPreviewDollars(5), "$5");
  assert.equal(formatPreviewDollars(12.5), "$12.50");
  assert.equal(formatPreviewDollars(5.555), "$5.56");
  assert.equal(formatPreviewDollars(0.004), "$0");
  assert.equal(formatPreviewDollars(-1), "");
  assert.equal(formatPreviewDollars(Number.NaN), "");
  assert.equal(formatPreviewDollars(Number.POSITIVE_INFINITY), "");
});

void test("readSavedPreviewStake and savePreviewStake round-trip positive stakes", () => {
  const storage = new FakeStorage();
  assert.equal(readSavedPreviewStake(storage), null);
  storage.setItem(PREVIEW_STAKE_STORAGE_KEY, "0");
  assert.equal(readSavedPreviewStake(storage), null);
  storage.setItem(PREVIEW_STAKE_STORAGE_KEY, "nope");
  assert.equal(readSavedPreviewStake(storage), null);
  storage.setItem(PREVIEW_STAKE_STORAGE_KEY, "25");
  assert.equal(readSavedPreviewStake(storage), 25);
  savePreviewStake(12.5, storage);
  assert.equal(storage.getItem(PREVIEW_STAKE_STORAGE_KEY), "12.5");
  assert.equal(readSavedPreviewStake(storage), 12.5);
});

void test("updatePayoutContainer updates labels, profit, chips, and bankroll sync", () => {
  const container = makeContainer({ odds: "2.5", chips: ["5", "10", "25"] });
  const synced: Array<[Element, number]> = [];
  updatePayoutContainer(container as unknown as Element, 10, (el, stake) => {
    synced.push([el, stake]);
  });
  assert.equal(container.labels.label.textContent, "$10");
  assert.equal(container.labels.profit.textContent, "$15");
  assert.equal(container.labels.chips[1].getAttribute("aria-pressed"), "true");
  assert.equal(container.labels.chips[1].classList.contains("border-accent"), true);
  assert.equal(container.labels.chips[0].getAttribute("aria-pressed"), "false");
  assert.equal(container.labels.chips[0].classList.contains("border-line-strong"), true);
  assert.deepEqual(synced, [[container, 10]]);

  updatePayoutContainer(container as unknown as Element, 0);
  assert.equal(container.labels.label.textContent, "$10", "invalid stakes leave the labels alone");
});

void test("setPayoutChipState matches chips by formatted stake label", () => {
  const container = makeContainer({ chips: ["5.00", "10"] });
  setPayoutChipState(container as unknown as Element, 5);
  assert.equal(container.labels.chips[0].getAttribute("aria-pressed"), "true");
  assert.equal(container.labels.chips[1].getAttribute("aria-pressed"), "false");
});

void test("applyPreviewStake updates every payout container in the document", () => {
  const clicked = makeContainer({ odds: "3" });
  const dock = makeContainer({ odds: "2" });
  const doc = {
    querySelectorAll(selector: string) {
      return selector === "[data-payout]" ? [clicked, dock] : [];
    },
  };
  withGlobals({ Element: FakeElement }, () => {
    applyPreviewStake(clicked as unknown as Element, 20, null, doc as unknown as Document);
  });
  assert.equal(clicked.labels.profit.textContent, "$40");
  assert.equal(dock.labels.profit.textContent, "$20");
});

void test("restoreTrayPayoutStake applies the saved stake to swapped payout blocks", () => {
  const container = makeContainer({ odds: "2" });
  const root = new FakeElement();
  root.matchesValue = true;
  root.childrenBySelector.set("[data-payout]", [container]);
  const storage = new FakeStorage();
  storage.setItem(PREVIEW_STAKE_STORAGE_KEY, "25");
  const synced: number[] = [];

  withGlobals({ Element: FakeElement }, () => {
    restoreTrayPayoutStake(root as unknown as Element, (_el, stake) => synced.push(stake), {} as Document, storage);
  });
  assert.equal(container.labels.label.textContent, "$25");
  assert.equal(container.labels.profit.textContent, "$25");
  assert.deepEqual(synced, [25]);
});
