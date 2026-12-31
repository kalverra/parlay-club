// Interaction feedback: confirm mutations with a short pulse and give every
// user-initiated HTMX tap an immediate pending state so feedback lands well
// inside the Doherty threshold instead of waiting on the response.

import type { ClientContext } from "../core/context.ts";
import { swappedRoot } from "../core/dom.ts";
import type { HtmxEventDetail } from "../core/htmx.ts";
import { confirmPulseElements, triggerConfirmPulse } from "../core/pulse.ts";
import { isUserTapOrWrite } from "../core/request-kind.ts";

export interface PendingTapEntry {
  targets: HTMLElement[];
  pulsed: boolean;
}

export interface FeedbackState {
  pendingTapRequests: WeakMap<object, PendingTapEntry>;
}

const tapPendingClass = "ui-tap-pending";

export function createFeedbackState(): FeedbackState {
  return { pendingTapRequests: new WeakMap() };
}

export function tapPendingTargets(detail: HtmxEventDetail): HTMLElement[] {
  const elt = detail && detail.elt instanceof HTMLElement ? detail.elt : null;
  const targets: HTMLElement[] = [];
  if (!elt) {
    return targets;
  }
  const add = (element: unknown) => {
    if (element instanceof HTMLElement && !targets.includes(element)) {
      targets.push(element);
    }
  };
  if (elt.matches("form")) {
    add(elt);
    for (const submit of elt.querySelectorAll<HTMLElement>(
      'button[type="submit"], button:not([type]), input[type="submit"]',
    )) {
      add(submit);
    }
    return targets;
  }
  if (elt.matches('button, a[href], [role="button"]')) {
    add(elt);
    const form = elt.closest("form");
    if (form) {
      add(form);
    }
  }
  return targets;
}

export function clearTapPending(entry: PendingTapEntry): void {
  for (const element of entry.targets) {
    element.classList.remove(tapPendingClass);
    element.removeAttribute("aria-busy");
  }
}

export function handleConfirmPulseSwap(event: Event, detail: HtmxEventDetail, state: FeedbackState): void {
  const xhr = detail.xhr;
  const entry = xhr && typeof xhr === "object" ? state.pendingTapRequests.get(xhr) : null;
  if (!entry || entry.pulsed) {
    return;
  }
  if (xhr && typeof xhr.status === "number" && xhr.status >= 400) {
    return;
  }
  const elements = confirmPulseElements(swappedRoot(event));
  if (elements.length === 0) {
    return;
  }
  entry.pulsed = true;
  for (const element of elements) {
    triggerConfirmPulse(element);
  }
}

export function handlePendingBeforeRequest(event: Event, detail: HtmxEventDetail, state: FeedbackState): void {
  if (event.defaultPrevented) {
    return;
  }
  if (!isUserTapOrWrite(detail)) {
    return;
  }
  // Type-ahead forms send requests while the user types. Marking the form
  // pending would dim it and block taps on its own search and filter inputs,
  // so only activation triggers get the pending state.
  const triggeringEvent = detail.requestConfig && detail.requestConfig.triggeringEvent;
  const triggerType = String((triggeringEvent && triggeringEvent.type) || "").toLowerCase();
  if (triggerType === "input" || triggerType === "keyup" || triggerType === "keydown" || triggerType === "search") {
    return;
  }
  const targets = tapPendingTargets(detail);
  if (targets.length === 0) {
    return;
  }
  if (targets.some((element) => element.classList.contains(tapPendingClass))) {
    event.preventDefault();
    return;
  }
  for (const element of targets) {
    element.classList.add(tapPendingClass);
    element.setAttribute("aria-busy", "true");
  }
  const xhr = detail.xhr;
  if (xhr && typeof xhr === "object") {
    state.pendingTapRequests.set(xhr, { targets, pulsed: false });
  }
}

export function handlePendingAfterRequest(detail: HtmxEventDetail, state: FeedbackState): void {
  const xhr = detail.xhr;
  const entry = xhr && typeof xhr === "object" ? state.pendingTapRequests.get(xhr) : null;
  if (!entry) {
    return;
  }
  if (xhr) state.pendingTapRequests.delete(xhr);
  clearTapPending(entry);
  if (!detail.successful || entry.pulsed) {
    return;
  }
  // hx-swap="none" mutations have no swapped target, so pulse the control's
  // nearest marked ancestor once the response lands.
  const sources: Element[] = [];
  for (const candidate of [detail.elt, detail.target]) {
    if (candidate instanceof Element) {
      sources.push(candidate);
    }
  }
  for (const source of sources) {
    const marked = source.closest("[data-confirm-pulse]");
    if (marked) {
      triggerConfirmPulse(marked);
      break;
    }
  }
}

export function initFeedback(ctx: ClientContext): void {
  const state = createFeedbackState();

  ctx.bus.on("htmx:beforeRequest", (event, detail) => handlePendingBeforeRequest(event, detail, state), {
    target: "body",
  });

  ctx.bus.on(
    "htmx:afterRequest",
    (_event, detail) => {
      handlePendingAfterRequest(detail, state);
    },
    { target: "body" },
  );

  ctx.bus.on("htmx:afterSwap", (event, detail) => {
    handleConfirmPulseSwap(event, detail, state);
  });

  ctx.bus.on("htmx:oobAfterSwap", (event, detail) => {
    handleConfirmPulseSwap(event, detail, state);
  });
}
