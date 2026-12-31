// Shared DOM helpers: queries, the swapped-root resolver, the one attribute
// escaper, and typed dataset accessors. Feature modules never carry their own
// copies of these.

export function querySelectorElement<T extends Element = Element>(root: ParentNode, selector: string): T | null {
  return root.querySelector<T>(selector);
}

export function querySelectorElements<T extends Element = Element>(root: ParentNode, selector: string): T[] {
  return Array.from(root.querySelectorAll<T>(selector));
}

export function byId<T extends HTMLElement = HTMLElement>(id: string, doc: Document = document): T | null {
  return doc.getElementById(id) as T | null;
}

export function isElement(value: unknown): value is Element {
  return typeof Element !== "undefined" && value instanceof Element;
}

export interface SwapEventLike {
  target?: unknown;
  detail?: { target?: unknown } | null;
}

function isConnectedElement(value: unknown): value is Element {
  return (
    typeof value === "object" &&
    value !== null &&
    "nodeType" in value &&
    value.nodeType === 1 &&
    "isConnected" in value &&
    value.isConnected === true
  );
}

function elementID(value: unknown): string {
  if (typeof value !== "object" || value === null || !("id" in value)) {
    return "";
  }
  return typeof value.id === "string" ? value.id : "";
}

// Resolve the live element placed in the DOM by an HTMX swap. For outerHTML
// and OOB swaps, event.detail.target is the detached old node, while
// event.target is the newly inserted element.
export function swappedRoot(event: SwapEventLike | null | undefined, doc: Document = document): Element | Document {
  if (event && isConnectedElement(event.target)) {
    return event.target;
  }
  const target = event && event.detail ? event.detail.target : null;
  if (isConnectedElement(target)) {
    return target;
  }
  const id = elementID(target);
  if (id) {
    return doc.getElementById(id) || doc;
  }
  return doc;
}

// escapeAttrValue escapes a value for use as a CSS selector fragment, both as
// an identifier (#id) and inside a quoted attribute value ([attr="value"]).
export function escapeAttrValue(value: string): string {
  if (typeof CSS !== "undefined" && typeof CSS.escape === "function") {
    return CSS.escape(value);
  }
  return String(value).replace(/["\\]/g, "\\$&");
}

export function datasetKey(...parts: readonly string[]): string {
  return parts.join("");
}

export function datasetValue(element: HTMLElement, key: string): string | undefined {
  return element.dataset[key];
}

export function datasetString(element: HTMLElement, key: string, fallback = ""): string {
  const value = element.dataset[key];
  return value === undefined ? fallback : value;
}

export function datasetIs(element: HTMLElement, key: string, expected: string): boolean {
  return element.dataset[key] === expected;
}

export function datasetFlag(element: HTMLElement, key: string): boolean {
  return datasetIs(element, key, "true");
}

export function datasetFloat(element: HTMLElement, key: string, fallback = Number.NaN): number {
  const raw = element.dataset[key];
  if (raw === undefined || raw === "") {
    return fallback;
  }
  const parsed = Number.parseFloat(raw);
  return Number.isFinite(parsed) ? parsed : fallback;
}

export function datasetInt(element: HTMLElement, key: string, fallback = Number.NaN): number {
  const raw = element.dataset[key];
  if (raw === undefined || raw === "") {
    return fallback;
  }
  const parsed = Number.parseInt(raw, 10);
  return Number.isFinite(parsed) ? parsed : fallback;
}

export function setDatasetString(element: HTMLElement, key: string, value: string): void {
  element.dataset[key] = value;
}

export function deleteDataset(element: HTMLElement, key: string): void {
  delete element.dataset[key];
}
