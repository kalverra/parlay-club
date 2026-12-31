// Shared modal sheet lifecycle: remember what opened a sheet, move focus inside
// when it lands, and hand focus back to the opener (or a stable fallback
// selector when an HTMX swap replaced it) on close.

import { escapeAttrValue } from "./dom.ts";
import type { HtmxEventDetail } from "./htmx.ts";
import { htmxEventDetail } from "./htmx.ts";

export interface HtmlFocusable extends HTMLElement {
  disabled?: boolean;
}

const modalReturnFocus = new WeakMap<HTMLElement, Element>();
const modalFallbackSelectors = new WeakMap<HTMLElement, string>();
const modalRequestTriggers = new WeakMap<object, Element>();

export function modalTriggerFallbackSelector(trigger: Element | null): string {
  if (!(trigger instanceof Element)) {
    return "";
  }
  const explicit = trigger.getAttribute("data-modal-return") || "";
  if (explicit) {
    return explicit;
  }
  if (trigger.id) {
    return `#${escapeAttrValue(trigger.id)}`;
  }
  for (const attr of ["hx-get", "hx-post", "hx-put", "hx-delete"]) {
    const value = trigger.getAttribute(attr);
    if (value) {
      return `${trigger.tagName.toLowerCase()}[${attr}="${escapeAttrValue(value)}"]`;
    }
  }
  const track = trigger.getAttribute("data-track") || "";
  if (track) {
    return `[data-track="${escapeAttrValue(track)}"]`;
  }
  return "";
}

export function modalFocusTarget(dialog: HTMLElement | null): HtmlFocusable | null {
  if (!dialog) {
    return null;
  }
  const preferred = dialog.querySelector<HtmlFocusable>("[data-modal-focus]");
  if (preferred && !preferred.disabled) {
    return preferred;
  }
  const autofocus = dialog.querySelector<HtmlFocusable>("[autofocus]");
  if (autofocus && !autofocus.disabled) {
    return autofocus;
  }
  const fields = dialog.querySelectorAll(
    'input:not([type="hidden"]):not([disabled]), select:not([disabled]), textarea:not([disabled])',
  );
  for (const field of fields as NodeListOf<HtmlFocusable>) {
    if (field.classList.contains("sr-only") || field.closest(".hidden, [hidden]")) {
      continue;
    }
    return field;
  }
  const heading = dialog.querySelector<HtmlFocusable>('h1, h2, [role="heading"]');
  if (heading) {
    if (!heading.hasAttribute("tabindex")) {
      heading.setAttribute("tabindex", "-1");
    }
    return heading;
  }
  return null;
}

export function restoreModalFocus(dialog: HTMLElement | null): void {
  if (!dialog) {
    return;
  }
  const direct = modalReturnFocus.get(dialog);
  const fallbackSelector = modalFallbackSelectors.get(dialog) || dialog.dataset.modalFallbackSelector || "";
  modalReturnFocus.delete(dialog);
  modalFallbackSelectors.delete(dialog);
  delete dialog.dataset.modalFallbackSelector;

  const candidates: HtmlFocusable[] = [];
  if (direct && direct.isConnected && !(direct as HtmlFocusable).disabled) {
    candidates.push(direct as HtmlFocusable);
  }
  if (fallbackSelector) {
    try {
      const fallback = document.querySelector<HtmlFocusable>(fallbackSelector);
      if (fallback && fallback !== direct && fallback.isConnected && !fallback.disabled) {
        candidates.push(fallback);
      }
    } catch {
      // Ignore selectors that no longer parse after a template change.
    }
  }
  for (const target of candidates) {
    if (typeof target.focus !== "function") {
      continue;
    }
    target.focus({ preventScroll: true });
    if (document.activeElement === target) {
      return;
    }
  }
}

export function wireModalSheetClose(dialog: HTMLElement): void {
  if (dialog.dataset.modalSheetWired === "true") {
    return;
  }
  dialog.dataset.modalSheetWired = "true";
  dialog.addEventListener("close", () => restoreModalFocus(dialog));
}

export function openModalSheet(dialog: HTMLElement | null, trigger: Element | null | undefined): void {
  if (!dialog) {
    return;
  }
  const dialogEl = dialog as HTMLDialogElement;
  if (typeof dialogEl.showModal !== "function") {
    return;
  }
  wireModalSheetClose(dialog);
  if (!dialogEl.open) {
    let opener = trigger instanceof Element ? trigger : null;
    if (!opener && document.activeElement instanceof Element) {
      const active = document.activeElement;
      if (active !== document.body && !dialog.contains(active)) {
        opener = active;
      }
    }
    if (opener) {
      modalReturnFocus.set(dialog, opener);
      const selector = modalTriggerFallbackSelector(opener);
      if (selector) {
        modalFallbackSelectors.set(dialog, selector);
        dialog.dataset.modalFallbackSelector = selector;
      }
    }
    dialogEl.showModal();
  }
  const focusTarget = modalFocusTarget(dialog);
  if (focusTarget && typeof focusTarget.focus === "function") {
    focusTarget.focus({ preventScroll: true });
    if (document.activeElement !== focusTarget) {
      const heading = dialog.querySelector<HTMLElement>('h1, h2, [role="heading"]');
      if (heading && heading !== focusTarget && typeof heading.focus === "function") {
        if (!heading.hasAttribute("tabindex")) {
          heading.setAttribute("tabindex", "-1");
        }
        heading.focus({ preventScroll: true });
      }
    }
  }
}

export function closeModalSheet(dialog: HTMLElement | null | undefined): void {
  if (dialog && (dialog as HTMLDialogElement).open) {
    (dialog as HTMLDialogElement).close();
  }
}

const sheetCloseCleanups = new WeakMap<HTMLElement, () => void>();
const sheetCloseFallbackMs = 220;

// Sheets animate out while the dialog is still displayed, so keep the body
// content until the close transition ends and clear it afterward. Reduced
// motion and browsers that skip transitionend for discrete display changes
// fall back to a timer just past the exit animation.
export function clearSheetBodyAfterClose(dialog: HTMLElement | null, clearBody: (() => void) | null): void {
  if (!dialog || typeof clearBody !== "function") {
    return;
  }
  const sheet = dialog;
  const clear = clearBody;
  sheet.addEventListener("close", () => {
    const cancelPrior = sheetCloseCleanups.get(sheet);
    if (cancelPrior) {
      cancelPrior();
    }
    let settled = false;
    let timer: ReturnType<typeof setTimeout> | null = null;

    function stopWaiting() {
      if (settled) {
        return;
      }
      settled = true;
      sheet.removeEventListener("transitionend", onTransitionEnd);
      if (timer !== null) {
        clearTimeout(timer);
      }
    }

    function finish() {
      if (settled) {
        return;
      }
      stopWaiting();
      if (sheetCloseCleanups.get(sheet) === stopWaiting) {
        sheetCloseCleanups.delete(sheet);
      }
      if (!(sheet as HTMLDialogElement).open) {
        clear();
      }
    }

    function onTransitionEnd(event: Event) {
      if (event.target === sheet) {
        finish();
      }
    }

    sheet.addEventListener("transitionend", onTransitionEnd);
    timer = setTimeout(finish, sheetCloseFallbackMs);
    sheetCloseCleanups.set(sheet, stopWaiting);
  });
}

export function rememberModalRequestTrigger(event: Event, detail: HtmxEventDetail = htmxEventDetail(event)): void {
  const xhr = detail.xhr;
  const elt = detail.elt instanceof Element ? detail.elt : null;
  if (xhr && typeof xhr === "object" && elt) {
    modalRequestTriggers.set(xhr, elt);
  }
}

export function modalRequestTrigger(event: Event): Element | null {
  const detail = htmxEventDetail(event);
  const xhr = detail.xhr;
  if (xhr && typeof xhr === "object" && modalRequestTriggers.has(xhr)) {
    return modalRequestTriggers.get(xhr) ?? null;
  }
  return detail.elt instanceof Element ? detail.elt : null;
}
