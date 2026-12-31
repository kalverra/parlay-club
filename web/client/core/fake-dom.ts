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

function matchesSimpleElement(element: FakeElement, selector: string): boolean {
  let candidate = selector.trim();
  if (!candidate) {
    return false;
  }
  if (candidate.startsWith("#") && !candidate.includes(" ") && !candidate.includes("[")) {
    return element.id === candidate.slice(1);
  }
  if (candidate.startsWith(".") && !candidate.includes(" ") && !candidate.includes("[")) {
    return element.classes.has(candidate.slice(1));
  }
  let checked = false;
  if (candidate.endsWith(":checked")) {
    checked = true;
    candidate = candidate.slice(0, -":checked".length);
  }
  if (checked && !element.checked) {
    return false;
  }
  return selectorMatches(element.attrs, element.tagName, candidate);
}

export class FakeElement {
  tagName: string;
  nodeType = 1;
  isConnected = true;
  parent: FakeElement | null = null;
  children: FakeElement[] = [];
  attrs = new Map<string, string>();
  classes = new Set<string>();
  className = "";
  dataset: Record<string, string> = {};
  textContent = "";
  href = "";
  id = "";
  hidden = false;
  checked = false;
  disabled = false;
  open = false;
  value = "";
  style: Record<string, string> = {};
  offsetWidth = 0;
  offsetHeight = 0;
  scrollLeft = 0;
  scrollWidth = 0;
  scrollTop = 0;
  clicked = 0;
  submitted = 0;
  listeners = new Map<string, Array<(event: Event) => void>>();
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
    if (name === "id") {
      this.id = value;
    }
    if (name === "open") {
      this.open = true;
    }
  }

  getAttribute(name: string): string | null {
    return this.attrs.get(name) ?? null;
  }

  removeAttribute(name: string): void {
    this.attrs.delete(name);
    if (name === "id") {
      this.id = "";
    }
    if (name === "open") {
      this.open = false;
    }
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
    return selector.split(",").some((part) => {
      const chain = part.trim().split(/\s+/).filter(Boolean);
      if (chain.length === 0) {
        return false;
      }
      if (!matchesSimpleElement(this, chain[chain.length - 1])) {
        return false;
      }
      let ancestor = this.parent;
      for (let index = chain.length - 2; index >= 0; index -= 1) {
        while (ancestor && !matchesSimpleElement(ancestor, chain[index])) {
          ancestor = ancestor.parent;
        }
        if (!ancestor) {
          return false;
        }
        ancestor = ancestor.parent;
      }
      return true;
    });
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

  append(...nodes: FakeElement[]): void {
    for (const node of nodes) {
      this.appendChild(node);
    }
  }

  remove(): void {
    if (!this.parent) {
      return;
    }
    this.parent.children = this.parent.children.filter((child) => child !== this);
    this.parent = null;
  }

  replaceChildren(): void {
    this.children = [];
  }

  select(): void {}

  click(): void {
    this.clicked += 1;
    this.dispatchEvent({ type: "click", target: this } as unknown as Event);
  }

  submit(): void {
    this.submitted += 1;
  }

  addEventListener(type: string, listener: (event: Event) => void): void {
    const list = this.listeners.get(type) ?? [];
    list.push(listener);
    this.listeners.set(type, list);
  }

  dispatchEvent(event: Event): void {
    for (const listener of [...(this.listeners.get(event.type) ?? [])]) {
      listener(event);
    }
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

function matchesTree(root: FakeElement, selector: string): FakeElement[] {
  const found: FakeElement[] = [];
  if (root.matches(selector)) {
    found.push(root);
  }
  found.push(...root.querySelectorAll(selector));
  return found;
}

function findAll(root: FakeElement, predicate: (element: FakeElement) => boolean): FakeElement[] {
  const found: FakeElement[] = [];
  if (predicate(root)) {
    found.push(root);
  }
  for (const child of root.children) {
    found.push(...findAll(child, predicate));
  }
  return found;
}

type Listener = (event: Event) => void;

export class FakeDocument {
  activeElement: unknown = null;
  body = new FakeElement("BODY");
  documentElement = new FakeElement("HTML");
  head = new FakeElement("HEAD");
  cookie = "";
  hidden = false;
  readyState: DocumentReadyState = "complete";
  elements: FakeElement[] = [];
  created: FakeElement[] = [];
  listeners = new Map<string, Listener[]>();

  addEventListener(type: string, listener: Listener, _options?: boolean | AddEventListenerOptions): void {
    void _options;
    const list = this.listeners.get(type) ?? [];
    list.push(listener);
    this.listeners.set(type, list);
  }

  removeEventListener(type: string, listener: Listener): void {
    const list = this.listeners.get(type) ?? [];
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

  createElement(tag: string): FakeElement {
    const element = new FakeElement(tag.toUpperCase());
    this.created.push(element);
    return element;
  }

  getElementById(id: string): FakeElement | null {
    for (const root of this.elements) {
      const match = findAll(root, (element) => element.id === id || element.attrs.get("id") === id)[0];
      if (match) {
        return match;
      }
    }
    return findAll(this.body, (element) => element.id === id || element.attrs.get("id") === id)[0] ?? null;
  }

  querySelector(selector: string): FakeElement | null {
    return this.querySelectorAll(selector)[0] ?? null;
  }

  querySelectorAll(selector: string): FakeElement[] {
    const found: FakeElement[] = [];
    for (const root of this.elements) {
      found.push(...matchesTree(root, selector));
    }
    for (const match of matchesTree(this.body, selector)) {
      if (!found.includes(match)) {
        found.push(match);
      }
    }
    return found;
  }
}
