import assert from "node:assert/strict";
import { test } from "node:test";

import {
  findMatchingPickForm,
  findSwitchSiblingCell,
  pickCellVariantClass,
  pickFormAction,
  pickFormSignature,
  revertOptimisticCellState,
  setOptimisticCellState,
} from "./optimistic-picks.ts";

class FakeElement {
  tagName: string;
  attrs = new Map<string, string>();
  dataset: Record<string, string | undefined> = {};
  className = "";
  children: FakeElement[] = [];
  parent: FakeElement | null = null;
  isConnected = true;
  disabled = false;
  hidden = false;
  textContent = "";
  firstElementChild: FakeElement | null = null;
  classList: {
    contains(name: string): boolean;
    add(...names: string[]): void;
    remove(...names: string[]): void;
  };

  constructor(tag = "DIV") {
    this.tagName = tag;
    this.classList = {
      contains: (name: string) => this.className.split(/\s+/).includes(name),
      add: (...names: string[]) => {
        const current = new Set(this.className.split(/\s+/).filter(Boolean));
        for (const name of names) current.add(name);
        this.className = [...current].join(" ");
      },
      remove: (...names: string[]) => {
        const remove = new Set(names);
        this.className = this.className
          .split(/\s+/)
          .filter((name) => name && !remove.has(name))
          .join(" ");
      },
    };
  }

  get lastElementChild(): FakeElement | null {
    return this.children[this.children.length - 1] ?? null;
  }

  setAttribute(name: string, value: string): void {
    this.attrs.set(name, value);
  }
  getAttribute(name: string): string | null {
    return this.attrs.get(name) ?? null;
  }
  removeAttribute(name: string): void {
    this.attrs.delete(name);
  }
  hasAttribute(name: string): boolean {
    return this.attrs.has(name);
  }
  appendChild(child: FakeElement): FakeElement {
    child.parent = this;
    this.children.push(child);
    return child;
  }
  remove(): void {
    if (this.parent) {
      this.parent.children = this.parent.children.filter((child) => child !== this);
      this.parent = null;
    }
  }
  matches(selector: string): boolean {
    if (selector === "form") return this.tagName === "FORM";
    if (selector === ".pick-line-group") return this.className.split(/\s+/).includes("pick-line-group");
    if (selector.startsWith("[") && selector.endsWith("]")) {
      return this.hasAttribute(selector.slice(1, -1));
    }
    return false;
  }
  closest(selector: string): FakeElement | null {
    if (this.matches(selector)) return this;
    return this.parent ? this.parent.closest(selector) : null;
  }
  private descendants(): FakeElement[] {
    const result: FakeElement[] = [];
    for (const child of this.children) {
      result.push(child, ...child.descendants());
    }
    return result;
  }
  querySelectorAll(selector: string): FakeElement[] {
    if (selector === "button.ui-ticket-cell--picked, button.ui-market-btn--picked") {
      return this.descendants().filter((el) => el.tagName === "BUTTON" && el.className.includes("--picked"));
    }
    if (selector === "[data-optimistic-check]" || selector === "[data-optimistic-hidden-check]") {
      const attr = selector.slice(1, -1);
      return this.descendants().filter((el) => el.hasAttribute(attr));
    }
    return [];
  }
  querySelector(selector: string): FakeElement | null {
    return this.querySelectorAll(selector)[0] ?? null;
  }
}

class FakeDocument {
  createElement(tag: string): FakeElement {
    return new FakeElement(tag.toUpperCase());
  }
  querySelectorAll(): FakeElement[] {
    return [];
  }
  querySelector(): FakeElement | null {
    return null;
  }
}

void test("pickCellVariantClass uses the market prefix for market buttons", () => {
  const ticket = new FakeElement("BUTTON");
  ticket.className = "ui-ticket-cell ui-ticket-cell--fair";
  const market = new FakeElement("BUTTON");
  market.className = "ui-market-btn ui-market-btn--fair";
  const ticketEl = ticket as unknown as Element;
  const marketEl = market as unknown as Element;
  assert.equal(pickCellVariantClass(ticketEl, "picked"), "ui-ticket-cell--picked");
  assert.equal(pickCellVariantClass(ticketEl, "good"), "ui-ticket-cell--good");
  assert.equal(pickCellVariantClass(ticketEl, "ripoff"), "ui-ticket-cell--ripoff");
  assert.equal(pickCellVariantClass(ticketEl, "fair"), "ui-ticket-cell--fair");
  assert.equal(pickCellVariantClass(marketEl, "picked"), "ui-market-btn--picked");
  assert.equal(pickCellVariantClass(marketEl, "good"), "ui-market-btn--good");
  assert.equal(pickCellVariantClass(marketEl, "ripoff"), "ui-market-btn--ripoff");
});

void test("pickFormAction recognizes pick, switch, and unpick forms", () => {
  const form = (attrs: Record<string, string>) => {
    const element = new FakeElement("FORM");
    for (const [key, value] of Object.entries(attrs)) element.setAttribute(key, value);
    return element as unknown as HTMLFormElement;
  };
  assert.deepEqual(pickFormAction(form({ "hx-post": "/slips/12/legs" })), {
    kind: "pick",
    attr: "hx-post",
    url: "/slips/12/legs",
  });
  assert.deepEqual(pickFormAction(form({ "hx-put": "/legs/4?from=detail" })), {
    kind: "switch",
    attr: "hx-put",
    url: "/legs/4?from=detail",
  });
  assert.deepEqual(pickFormAction(form({ "hx-delete": "/legs/7" })), {
    kind: "unpick",
    attr: "hx-delete",
    url: "/legs/7",
  });
  assert.equal(pickFormAction(form({ "hx-post": "/slips/draft/legs" })), null);
  assert.equal(pickFormAction(null), null);
});

void test("pickFormSignature captures the leg identity fields in order", () => {
  const values: Record<string, string> = {
    game_id: "g1",
    market_type: "spread",
    team: "KC",
    side: "home",
    player_name: "",
    line: "-3.5",
  };
  const form = {
    elements: {
      namedItem(name: string) {
        return name in values ? { value: values[name] } : null;
      },
    },
  };
  const action = { kind: "pick" as const, attr: "hx-post", url: "/slips/1/legs" };
  assert.equal(
    pickFormSignature(form as unknown as HTMLFormElement, action),
    "pick:/slips/1/legs:g1|spread|KC|home||-3.5",
  );
});

void test("setOptimisticCellState marks the cell picked and revert restores it", () => {
  const doc = new FakeDocument();
  withGlobals({ document: doc }, () => {
    const cell = new FakeElement("BUTTON");
    cell.className = "ui-ticket-cell ui-ticket-cell--fair";
    const header = new FakeElement("SPAN");
    cell.appendChild(header);
    cell.firstElementChild = header;

    setOptimisticCellState(cell as unknown as Element, true, doc as unknown as Document);
    assert.equal(cell.className, "ui-ticket-cell ui-ticket-cell--picked");
    assert.equal(cell.getAttribute("aria-pressed"), "true");
    assert.equal(cell.getAttribute("aria-busy"), "true");
    assert.equal(cell.disabled, true);
    assert.equal(cell.dataset.optimisticPrevClass, "ui-ticket-cell ui-ticket-cell--fair");
    assert.equal(cell.dataset.optimisticPrevPressed, "");
    const check = header.querySelector("[data-optimistic-check]");
    assert.ok(check, "a picked cell gains a check mark");
    assert.equal(check.textContent, "\u2713");

    revertOptimisticCellState(cell as unknown as Element);
    assert.equal(cell.className, "ui-ticket-cell ui-ticket-cell--fair");
    assert.equal(cell.hasAttribute("aria-pressed"), false);
    assert.equal(cell.hasAttribute("aria-busy"), false);
    assert.equal(cell.disabled, false);
    assert.equal(cell.dataset.optimisticPrevClass, undefined);
    assert.equal(header.querySelector("[data-optimistic-check]"), null);
  });
});

void test("setOptimisticCellState unpick hides the check and revert unhides it", () => {
  const doc = new FakeDocument();
  withGlobals({ document: doc }, () => {
    const cell = new FakeElement("BUTTON");
    cell.className = "ui-market-btn ui-market-btn--picked";
    cell.setAttribute("aria-pressed", "true");
    const header = new FakeElement("SPAN");
    const label = new FakeElement("SPAN");
    const check = new FakeElement("SPAN");
    header.appendChild(label);
    header.appendChild(check);
    cell.appendChild(header);
    cell.firstElementChild = header;

    setOptimisticCellState(cell as unknown as Element, false, doc as unknown as Document);
    assert.equal(cell.className, "ui-market-btn ui-market-btn--fair");
    assert.equal(cell.getAttribute("aria-pressed"), "false");
    assert.equal(check.hidden, true);
    assert.equal(check.getAttribute("data-optimistic-hidden-check"), "true");

    revertOptimisticCellState(cell as unknown as Element);
    assert.equal(cell.className, "ui-market-btn ui-market-btn--picked");
    assert.equal(cell.getAttribute("aria-pressed"), "true");
    assert.equal(check.hidden, false);
    assert.equal(check.hasAttribute("data-optimistic-hidden-check"), false);
  });
});

void test("findSwitchSiblingCell prefers the group sibling and falls back to the delete form", () => {
  const group = new FakeElement("DIV");
  group.className = "pick-line-group";
  const form = new FakeElement("FORM");
  group.appendChild(form);
  const cell = new FakeElement("BUTTON");
  cell.className = "ui-market-btn--picked";
  const sibling = new FakeElement("BUTTON");
  sibling.className = "ui-ticket-cell--picked";
  group.appendChild(cell);
  group.appendChild(sibling);
  form.parent = group;
  cell.parent = form;

  const otherForm = new FakeElement("FORM");
  const otherCell = new FakeElement("BUTTON");
  otherCell.className = "ui-ticket-cell--picked";
  otherForm.appendChild(otherCell);
  const doc = {
    querySelector(selector: string) {
      return selector === 'form[hx-delete^="/legs/9"]' ? otherForm : null;
    },
  };
  assert.equal(
    findSwitchSiblingCell(
      form as unknown as Element,
      cell as unknown as Element,
      "/legs/9",
      doc as unknown as Document,
    ),
    sibling as unknown as HTMLElement,
  );
  const loneForm = new FakeElement("FORM");
  const loneCell = new FakeElement("BUTTON");
  aloneParent(loneForm, loneCell);
  assert.equal(
    findSwitchSiblingCell(
      loneForm as unknown as Element,
      loneCell as unknown as Element,
      "/legs/9",
      doc as unknown as Document,
    ),
    otherCell as unknown as HTMLElement,
  );
});

function aloneParent(form: FakeElement, cell: FakeElement): void {
  form.appendChild(cell);
}

void test("findMatchingPickForm matches by action attribute and signature", () => {
  const values: Record<string, string> = {
    game_id: "g1",
    market_type: "spread",
    team: "KC",
    side: "home",
    player_name: "",
    line: "-3.5",
  };
  const asForm = {
    matches: (selector: string) => selector === "form",
    getAttribute: (name: string) => (name === "hx-post" ? "/slips/1/legs" : null),
    elements: {
      namedItem(name: string) {
        return name in values ? { value: values[name] } : null;
      },
    },
  } as unknown as HTMLFormElement;
  const doc = {
    querySelectorAll(selector: string) {
      return selector === "form[hx-post]" ? [asForm] : [];
    },
  };
  const entry = {
    action: { kind: "pick" as const, attr: "hx-post", url: "/slips/1/legs" },
    signature: "pick:/slips/1/legs:g1|spread|KC|home||-3.5",
    isCell: true,
  };
  assert.equal(findMatchingPickForm(entry, doc as unknown as Document), asForm);
  assert.equal(
    findMatchingPickForm({ ...entry, signature: "pick:/slips/1/legs:other" }, doc as unknown as Document),
    null,
  );
});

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
