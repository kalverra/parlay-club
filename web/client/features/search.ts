// Header search. The trigger and dialog only render for signed-in people, so
// every helper is a no-op on public pages. Opening stays behind the shared
// modal-sheet lifecycle so focus returns to the opener and the single
// showModal guard holds.

import type { ClientContext } from "../core/context.ts";
import { swappedRoot } from "../core/dom.ts";
import type { HtmxEventDetail as CoreHtmxEventDetail } from "../core/htmx.ts";
import { closeModalSheet, openModalSheet } from "../core/modal.ts";

type HtmxEvent = Event & { detail?: HtmxEventDetail };

interface HtmxEventDetail extends CoreHtmxEventDetail {
  elt?: HTMLElement | null;
  target?: HTMLElement | null;
}

export type SearchToast = (message: string, tone?: string) => void;

let universalSearchDialog: HTMLDialogElement | null = null;
let universalSearchTrigger: HTMLElement | null = null;
let universalSearchInput: HTMLInputElement | null = null;
let universalSearchResults: HTMLElement | null = null;
const universalSearchBoostParams = ["bb", "bp", "bt", "bl", "bo", "blo", "bg"];
let activeSearchOption: HTMLElement | null = null;

export function anyOtherDialogOpen(dialog: Element): boolean {
  for (const openDialog of document.querySelectorAll<HTMLElement>("dialog[open]")) {
    if (openDialog !== dialog) {
      return true;
    }
  }
  return false;
}

function searchOptionElements(dialog: Element | null): HTMLElement[] {
  if (!dialog) {
    return [];
  }
  return Array.from(dialog.querySelectorAll<HTMLElement>("[data-search-option]")).filter(
    (option) =>
      option instanceof HTMLElement &&
      !(option as HTMLButtonElement).disabled &&
      !option.closest(".hidden, [hidden]") &&
      option.getAttribute("aria-disabled") !== "true",
  );
}

function setActiveSearchOption(dialog: Element | null, option: HTMLElement | null): void {
  for (const candidate of searchOptionElements(dialog)) {
    const active = candidate === option;
    candidate.classList.toggle("bg-surface-2", active);
    if (active) {
      candidate.setAttribute("data-search-active", "true");
      candidate.scrollIntoView({ block: "nearest" });
    } else {
      candidate.removeAttribute("data-search-active");
    }
  }
  activeSearchOption = option || null;
}

export function modalTriggerOutsideSearch(trigger: Element | null): Element | null {
  if (universalSearchDialog && trigger instanceof Node && universalSearchDialog.contains(trigger)) {
    return universalSearchTrigger || trigger;
  }
  return trigger;
}

// Pick-board boost changes swap #pick-body without re-rendering the header, so
// the search endpoint URL must pick up the live boost fields from #pick-state
// at request time. The rendered slip, build, and return path stay intact.
export function universalSearchURLWithLiveBoost(rawURL: string): string {
  if (!rawURL) {
    return rawURL;
  }
  const pickState = document.getElementById("pick-state");
  if (!pickState) {
    return rawURL;
  }
  const origin = window.location && window.location.origin ? window.location.origin : "http://localhost";
  let parsed: URL;
  try {
    parsed = new URL(rawURL, origin);
  } catch {
    return rawURL;
  }
  const liveBoost: Record<string, string> = {};
  for (const param of universalSearchBoostParams) {
    const field = pickState.querySelector<HTMLInputElement>(`input[name="${param}"]`);
    const value = field && typeof field.value === "string" ? field.value.trim() : "";
    if (value) {
      liveBoost[param] = value;
      parsed.searchParams.set(param, value);
    } else {
      parsed.searchParams.delete(param);
    }
  }
  const from = parsed.searchParams.get("from");
  if (from) {
    try {
      const fromURL = new URL(from, origin);
      for (const param of universalSearchBoostParams) {
        fromURL.searchParams.delete(param);
      }
      for (const param of universalSearchBoostParams) {
        if (liveBoost[param]) {
          fromURL.searchParams.append(param, liveBoost[param]);
        }
      }
      parsed.searchParams.set("from", fromURL.pathname + fromURL.search);
    } catch {
      // Keep the rendered return path when it cannot be parsed.
    }
  }
  return parsed.pathname + parsed.search;
}

export function openUniversalSearch(trigger: Element | null | undefined): void {
  if (!universalSearchDialog) {
    return;
  }
  if (universalSearchDialog.open) {
    if (universalSearchInput) {
      universalSearchInput.focus({ preventScroll: true });
    }
    return;
  }
  openModalSheet(universalSearchDialog, trigger || universalSearchTrigger);
  if (universalSearchInput) {
    universalSearchInput.value = "";
    if (universalSearchResults) {
      const baseURL =
        universalSearchInput.getAttribute("hx-get") ||
        universalSearchResults.getAttribute("data-search-results-url") ||
        "";
      const boostURL = universalSearchURLWithLiveBoost(baseURL);
      if (boostURL) {
        universalSearchResults.setAttribute("data-search-results-url", boostURL);
      }
    }
  }
  setActiveSearchOption(universalSearchDialog, null);
  if (window.htmx && document.body) {
    window.htmx.trigger(document.body, "search-open");
  }
}

export function closeUniversalSearch(): void {
  if (!universalSearchDialog) {
    return;
  }
  setActiveSearchOption(universalSearchDialog, null);
  closeModalSheet(universalSearchDialog);
}

export function isEditableShortcutTarget(target: unknown): boolean {
  if (!(target instanceof Element)) {
    return false;
  }
  return Boolean(target.closest("input, textarea, select, [contenteditable]"));
}

export function initSearch(ctx: ClientContext, showToast: SearchToast): void {
  universalSearchDialog = document.getElementById("universal-search-dialog") as HTMLDialogElement | null;
  universalSearchTrigger = document.getElementById("universal-search-trigger");
  universalSearchInput = document.getElementById("universal-search-q") as HTMLInputElement | null;
  universalSearchResults = document.getElementById("universal-search-results");
  activeSearchOption = null;

  if (universalSearchDialog) {
    universalSearchDialog.addEventListener("click", (event) => {
      if (event.target === universalSearchDialog) {
        closeUniversalSearch();
      }
    });
    universalSearchDialog.addEventListener("cancel", (event) => {
      event.preventDefault();
      closeUniversalSearch();
    });
    universalSearchDialog.addEventListener("focusin", (event) => {
      if (!(event.target instanceof Element)) {
        return;
      }
      const option = event.target.closest("[data-search-option]");
      if (option && universalSearchDialog && universalSearchDialog.contains(option)) {
        setActiveSearchOption(universalSearchDialog, option as HTMLElement);
      }
    });
    document.body.addEventListener("search-leg-added", () => {
      closeUniversalSearch();
      showToast("Added to your slip.", "success");
    });
    ctx.bus.on("htmx:afterSwap", (event) => {
      const root = swappedRoot(event);
      if (root instanceof Element && root.id === "universal-search-results") {
        setActiveSearchOption(universalSearchDialog, null);
      }
    });
  }

  if (universalSearchTrigger && universalSearchDialog) {
    universalSearchTrigger.addEventListener("click", () => openUniversalSearch(universalSearchTrigger));
  }

  if (universalSearchInput) {
    universalSearchInput.addEventListener("htmx:configRequest", (event: HtmxEvent) => {
      if (!event.detail) {
        return;
      }
      const boostURL = universalSearchURLWithLiveBoost(event.detail.path || "");
      if (boostURL) {
        event.detail.path = boostURL;
        if (universalSearchResults) {
          universalSearchResults.setAttribute("data-search-results-url", boostURL);
        }
      }
    });
    universalSearchInput.addEventListener("input", () => {
      setActiveSearchOption(universalSearchDialog, null);
    });
  }

  document.addEventListener("click", (event) => {
    const target = event.target instanceof Element ? event.target : null;
    if (!target) {
      return;
    }
    if (target.closest("[data-close-search-dialog]")) {
      closeUniversalSearch();
      return;
    }
    if (target.closest("[data-close-search-on-add]")) {
      closeUniversalSearch();
      return;
    }
  });

  document.addEventListener("keydown", (event) => {
    if (!universalSearchDialog) {
      return;
    }
    const shortcut = (event.metaKey || event.ctrlKey) && !event.altKey && event.key.toLowerCase() === "k";
    if (!universalSearchDialog.open) {
      if (anyOtherDialogOpen(universalSearchDialog)) {
        return;
      }
      if (shortcut) {
        event.preventDefault();
        openUniversalSearch(universalSearchTrigger);
        return;
      }
      if (
        event.key === "/" &&
        !event.metaKey &&
        !event.ctrlKey &&
        !event.altKey &&
        !isEditableShortcutTarget(event.target)
      ) {
        event.preventDefault();
        openUniversalSearch(universalSearchTrigger);
      }
      return;
    }
    if (shortcut) {
      event.preventDefault();
      if (universalSearchInput) {
        universalSearchInput.focus({ preventScroll: true });
      }
      return;
    }
    if (event.key === "Escape") {
      event.preventDefault();
      closeUniversalSearch();
      return;
    }
    const options = searchOptionElements(universalSearchDialog);
    const focusedOption =
      event.target instanceof Element ? event.target.closest<HTMLElement>("[data-search-option]") : null;
    const onSearchInput = event.target === universalSearchInput;
    const onSearchOption = focusedOption !== null && options.includes(focusedOption);
    if ((event.key === "ArrowDown" || event.key === "ArrowUp") && (onSearchInput || onSearchOption)) {
      if (options.length === 0) {
        return;
      }
      event.preventDefault();
      const current = activeSearchOption ? options.indexOf(activeSearchOption) : -1;
      let next;
      if (event.key === "ArrowDown") {
        next = current >= 0 ? (current + 1) % options.length : 0;
      } else {
        next = current >= 0 ? (current - 1 + options.length) % options.length : options.length - 1;
      }
      setActiveSearchOption(universalSearchDialog, options[next]);
      options[next].focus({ preventScroll: true });
      return;
    }
    if (
      onSearchInput &&
      event.key === "Enter" &&
      activeSearchOption &&
      activeSearchOption.isConnected &&
      options.includes(activeSearchOption)
    ) {
      event.preventDefault();
      activeSearchOption.click();
    }
  });
}
