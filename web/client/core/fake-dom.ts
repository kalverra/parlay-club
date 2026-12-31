// Test-only fake DOM shared by client unit tests. Browser modules never import
// this file.

export interface FakeRect {
  left: number;
  right?: number;
  width: number;
  top: number;
  bottom: number;
  height: number;
}

export function selectorMatches(attrs: Map<string, string>, tagName: string, selector: string): boolean {
  let rest = selector.trim();
  const tag = rest.match(/^[a-zA-Z][\w-]*/);
  if (tag) {
    if (tagName.toUpperCase() !== tag[0].toUpperCase()) {
      return false;
    }
    rest = rest.slice(tag[0].length);
  }
  while (rest.length > 0) {
    const match = rest.match(/^\[([a-zA-Z0-9_-]+)(?:="((?:[^"\\]|\\.)*)")?\]/);
    if (!match) {
      return false;
    }
    const name = match[1];
    if (!attrs.has(name)) {
      return false;
    }
    if (match[2] !== undefined) {
      const expected = match[2].replace(/\\(["\\])/g, "$1");
      if (attrs.get(name) !== expected) {
        return false;
      }
    }
    rest = rest.slice(match[0].length);
  }
  return true;
}

export class FakeElement {
  tagName: string;
  parent: FakeElement | null = null;
  children: FakeElement[] = [];
  attrs = new Map<string, string>();
  classes = new Set<string>();
  className = "";
  dataset: Record<string, string> = {};
  textContent = "";
  href = "";
  hidden = false;
  style: Record<string, string> = {};
  offsetWidth = 0;
  offsetHeight = 0;
  scrollLeft = 0;
  scrollWidth = 0;
  rect: FakeRect = { left: 0, right: 0, width: 0, top: 0, bottom: 0, height: 0 };

  constructor(tag = "DIV") {
    this.tagName = tag;
  }

  get classList() {
    return {
      add: (name: string) => this.classes.add(name),
      remove: (name: string) => this.classes.delete(name),
      contains: (name: string) => this.classes.has(name),
      toggle: (name: string, force?: boolean) => {
        const on = force === undefined ? !this.classes.has(name) : force;
        if (on) {
          this.classes.add(name);
        } else {
          this.classes.delete(name);
        }
        return on;
      },
    };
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

  toggleAttribute(name: string, force?: boolean): boolean {
    const on = force === undefined ? !this.attrs.has(name) : force;
    if (on) {
      this.attrs.set(name, "");
    } else {
      this.attrs.delete(name);
    }
    return on;
  }

  matches(selector: string): boolean {
    return selectorMatches(this.attrs, this.tagName, selector);
  }

  closest(selector: string): FakeElement | null {
    if (this.matches(selector)) {
      return this;
    }
    const parent: FakeElement | null = this.parent;
    return parent ? parent.closest(selector) : null;
  }

  contains(node: unknown): boolean {
    if (node === this) {
      return true;
    }
    return this.children.some((child) => child.contains(node));
  }

  appendChild(child: FakeElement): FakeElement {
    child.parent = this;
    this.children.push(child);
    return child;
  }

  replaceChildren(): void {
    this.children = [];
  }

  querySelector(selector: string): FakeElement | null {
    return this.querySelectorAll(selector)[0] ?? null;
  }

  focus(): void {
    const doc = (globalThis as unknown as { document?: { activeElement?: unknown } }).document;
    if (doc) {
      doc.activeElement = this;
    }
  }

  querySelectorAll(selector: string): FakeElement[] {
    if (selector === "circle:nth-of-type(2)") {
      const circles = this.children.filter((child) => child.tagName === "CIRCLE");
      return circles[1] ? [circles[1]] : [];
    }
    const found: FakeElement[] = [];
    const visit = (node: FakeElement) => {
      for (const child of node.children) {
        if (child.matches(selector)) {
          found.push(child);
        }
        visit(child);
      }
    };
    visit(this);
    return found;
  }

  getBoundingClientRect(): FakeRect {
    return this.rect;
  }
}

type Listener = (event: Event) => void;

export class FakeDocument {
  activeElement: unknown = null;
  elements: FakeElement[] = [];
  listeners = new Map<string, Listener[]>();

  addEventListener(type: string, listener: Listener): void {
    const list = this.listeners.get(type) ?? [];
    list.push(listener);
    this.listeners.set(type, list);
  }

  dispatch(type: string, event: Event): void {
    for (const listener of [...(this.listeners.get(type) ?? [])]) {
      listener(event);
    }
  }

  createElement(tag: string): FakeElement {
    return new FakeElement(tag.toUpperCase());
  }

  querySelectorAll(selector: string): FakeElement[] {
    return this.elements.filter((element) => element.matches(selector));
  }
}
