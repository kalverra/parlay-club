// Typed HTMX event boundaries, the lifecycle bus, and typed client custom
// events. HTMX dispatches plain DOM events with loosely shaped details, so
// every entry point normalizes the detail before handing it to a handler.

import { isRecord } from "./storage.ts";

export interface HtmxTriggeringEvent {
  type?: string;
}

export interface HtmxRequestConfig {
  verb?: string;
  path?: string;
  triggeringEvent?: HtmxTriggeringEvent | null;
  [key: string]: unknown;
}

export interface HtmxXhr {
  status?: number;
  responseText?: string;
  getResponseHeader?: (name: string) => string | null;
  [key: string]: unknown;
}

export interface HtmxEventDetail {
  elt?: Element | null;
  target?: Element | null;
  xhr?: HtmxXhr | null;
  requestConfig?: HtmxRequestConfig | null;
  path?: string;
  verb?: string;
  parameters?: Record<string, string>;
  shouldSwap?: boolean;
  isError?: boolean;
  successful?: boolean;
  failed?: boolean;
  [key: string]: unknown;
}

export type HtmxEventName =
  | "htmx:beforeRequest"
  | "htmx:beforeSwap"
  | "htmx:afterSwap"
  | "htmx:oobAfterSwap"
  | "htmx:afterRequest"
  | "htmx:afterSettle"
  | "htmx:configRequest"
  | "htmx:beforeOnLoad"
  | "htmx:pushedIntoHistory"
  | "htmx:responseError"
  | "htmx:sendError"
  | "htmx:timeout";

export function isHtmxEventDetail(value: unknown): value is HtmxEventDetail {
  return isRecord(value);
}

export function htmxEventDetail(event: unknown): HtmxEventDetail {
  if (!isRecord(event)) {
    return {};
  }
  const detail = event.detail;
  return isHtmxEventDetail(detail) ? detail : {};
}

export function formForEvent(event: unknown): HTMLFormElement | null {
  const source: unknown = htmxEventDetail(event).elt;
  if (!isRecord(source) || typeof source.closest !== "function") {
    return null;
  }
  const closest = source.closest as (selector: string) => Element | null;
  return closest.call(source, "form") as HTMLFormElement | null;
}

export type HtmxLifecycleHandler = (event: Event, detail: HtmxEventDetail) => void;

export interface HtmxLifecycleRegistrationOptions {
  target?: "document" | "body";
}

export interface HtmxLifecycleBus {
  on(name: HtmxEventName, handler: HtmxLifecycleHandler, options?: HtmxLifecycleRegistrationOptions): () => void;
}

export interface HtmxLifecycleRoots {
  document: EventTarget;
  body?: EventTarget | null;
}

function resolveRoots(roots?: HtmxLifecycleRoots): { document: EventTarget; body: EventTarget | null } {
  if (roots) {
    return { document: roots.document, body: roots.body ?? null };
  }
  if (typeof document === "undefined") {
    return { document: new EventTarget(), body: null };
  }
  return { document, body: document.body };
}

// createLifecycleBus attaches each handler directly to the requested root so
// registration order matches native listener order. That keeps today's
// snapshot-before-swap and restore-after-swap ordering intact.
export function createLifecycleBus(roots?: HtmxLifecycleRoots): HtmxLifecycleBus {
  const resolved = resolveRoots(roots);
  return {
    on(name, handler, options = {}) {
      const root = options.target === "body" ? resolved.body : resolved.document;
      if (!root) {
        return () => {};
      }
      const listener = (event: Event) => {
        handler(event, htmxEventDetail(event));
      };
      root.addEventListener(name, listener);
      return () => root.removeEventListener(name, listener);
    },
  };
}

export interface ClientEventMap {
  "search-open": undefined;
  "search-leg-added": undefined;
  "leg-saved": undefined;
  "tray-updated": undefined;
  "slip-updated": undefined;
  "board-updated": undefined;
  "wager-saved": undefined;
  "wager-prompt": { slipId: number };
  "refresh-on-visible": undefined;
}

export type ClientEventName = keyof ClientEventMap;

export interface HtmxAjaxOptions {
  target?: string | Element;
  select?: string;
  swap?: string;
  values?: Record<string, string>;
  source?: Element;
  [key: string]: unknown;
}

export interface HtmxStatic {
  trigger(target: Element, name: string, detail?: unknown): void;
  ajax(method: string, url: string, options?: HtmxAjaxOptions): void;
}

export function emitClientEvent<K extends ClientEventName>(
  target: Element | null | undefined,
  name: K,
  detail?: ClientEventMap[K],
): boolean {
  if (!target || typeof window === "undefined" || !window.htmx) {
    return false;
  }
  window.htmx.trigger(target, name, detail);
  return true;
}
