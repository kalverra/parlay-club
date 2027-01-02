// Sheet owners: capture each dialog shell, wire its close buttons and
// closed-body cleanup, and open it through the shared modal lifecycle once
// HTMX lands the fetched body.

import type { ClientContext } from "../core/context.ts";
import { escapeAttrValue } from "../core/dom.ts";
import { htmxEventDetail } from "../core/htmx.ts";
import {
  clearSheetBodyAfterClose,
  closeModalSheet,
  modalRequestTrigger,
  openModalSheet,
  rememberModalRequestTrigger,
} from "../core/modal.ts";
import { showToast } from "../core/toast.ts";

export interface SheetsOptions {
  resolveSheetTrigger?: (trigger: Element | null) => Element | null;
  closeUniversalSearch?: () => void;
}

let legSheet: HTMLElement | null = null;
let legSheetBody: HTMLElement | null = null;
let swapSheet: HTMLElement | null = null;
let swapSheetBody: HTMLElement | null = null;
let dockSheet: HTMLElement | null = null;
let dockSheetBody: HTMLElement | null = null;
let betAddDialog: HTMLElement | null = null;
let betAddDialogBody: HTMLElement | null = null;
let wagerDialog: HTMLElement | null = null;
let wagerDialogBody: HTMLElement | null = null;
let sandboxDrawerTrigger: HTMLElement | null = null;
let sandboxDrawerDialog: HTMLElement | null = null;
let sandboxDrawerBody: HTMLElement | null = null;

// The leg form opens in a bottom sheet. The sheet shell lives on the slip page
// and HTMX fills its body, so open it only after the fetched form lands.
export function openLegSheet(trigger: Element | null): void {
  openModalSheet(legSheet, trigger);
}

export function closeLegSheet(): void {
  closeModalSheet(legSheet);
}

function clearLegSheet(): void {
  if (legSheetBody) {
    legSheetBody.replaceChildren();
  }
}

export function openSwapSheet(trigger: Element | null): void {
  openModalSheet(swapSheet, trigger);
}

function closeSwapSheet(): void {
  closeModalSheet(swapSheet);
}

// The pick dock opens the viewer's picks in a sheet. Its body is fetched from
// /slips/{id}/tray, and the tray inside keeps itself fresh on the same signals
// as the dock, so a leg can be removed right there.
export function openDockSheet(trigger: Element | null): void {
  openModalSheet(dockSheet, trigger);
}

function closeDockSheet(): void {
  closeModalSheet(dockSheet);
}

export function openBetAddDialog(trigger: Element | null): void {
  openModalSheet(betAddDialog, trigger);
}

function closeBetAddDialog(): void {
  closeModalSheet(betAddDialog);
}

export function openWagerDialog(trigger: Element | null): void {
  openModalSheet(wagerDialog, trigger);
}

function closeWagerDialog(): void {
  closeModalSheet(wagerDialog);
}

// The tag dialog lives inside the slip body, which the in-place shell swap
// replaces. Look it up on each call instead of holding a stale element.
function openTagExplainDialog(button: Element): void {
  const dialog = document.getElementById("tag-explain-dialog");
  if (!dialog) {
    return;
  }
  const label = button.getAttribute("data-tag-label") || "";
  const tone = button.getAttribute("data-tag-tone") || "praise";
  const explanation = button.getAttribute("data-tag-explanation") || "";
  const rule = button.getAttribute("data-tag-rule") || "";
  const toneSlot = document.getElementById("tag-explain-tone");
  const titleSlot = document.getElementById("tag-explain-title");
  const bodySlot = document.getElementById("tag-explain-body");
  const ruleSlot = document.getElementById("tag-explain-rule");

  if (toneSlot) {
    toneSlot.textContent = tone === "insult" ? "Insult" : "Praise";
    toneSlot.className =
      "ui-stamp inline-block text-2xs " +
      (tone === "insult" ? "bg-danger-soft text-danger-ink" : "bg-positive-soft text-positive-ink");
  }
  if (titleSlot) {
    titleSlot.textContent = label;
  }
  if (bodySlot) {
    bodySlot.textContent = explanation;
  }
  if (ruleSlot) {
    ruleSlot.textContent = rule;
  }
  openModalSheet(dialog, button);
}

function closeTagExplainDialog(): void {
  closeModalSheet(document.getElementById("tag-explain-dialog"));
}

function openGradeDrawer(trigger: Element): void {
  const scope = trigger.closest("[data-grade-scope]");
  const drawer = scope ? scope.querySelector<HTMLElement>("dialog[data-grade-drawer]") : null;
  if (!drawer) {
    return;
  }
  openModalSheet(drawer, trigger);
  const target = trigger.getAttribute("data-focus-diag");
  for (const row of drawer.querySelectorAll<HTMLElement>("[data-diag-row]")) {
    row.classList.remove("ring-2", "ring-accent");
  }
  if (target) {
    const focusRow = drawer.querySelector(`[data-diag-row="${escapeAttrValue(target)}"]`);
    if (focusRow) {
      focusRow.classList.add("ring-2", "ring-accent");
      focusRow.scrollIntoView({ block: "nearest", behavior: "smooth" });
    }
  }
}

function closeGradeDrawer(drawer: Element | null): void {
  closeModalSheet(drawer as HTMLElement | null);
}

// Sandbox control drawer: opens the bottom-sheet dialog when the header pill
// is tapped and clears its body on close so the next open fetches fresh state.
function openSandboxDrawer(trigger?: Element | null): void {
  openModalSheet(sandboxDrawerDialog, trigger || sandboxDrawerTrigger);
}

function closeSandboxDrawer(): void {
  closeModalSheet(sandboxDrawerDialog);
}

// handleSheetClick handles sheet clicks and reports whether the caller should
// stop dispatching. Returning false means "keep dispatching", not "nothing
// happened": the tag-explain and pickem backdrops close their sheets but still
// let the shared click tail close the group switcher and help popovers.
export function handleSheetClick(target: Element): boolean {
  if (target.closest("[data-close-leg-sheet]")) {
    closeLegSheet();
    return true;
  }
  if (target.closest("[data-close-swap-sheet]")) {
    closeSwapSheet();
    return true;
  }
  if (target.closest("[data-close-dock]")) {
    closeDockSheet();
    return true;
  }
  if (target.closest("[data-close-bet-add-dialog]")) {
    closeBetAddDialog();
    return true;
  }
  if (target.closest("[data-close-wager-dialog]")) {
    closeWagerDialog();
    return true;
  }
  if (target.closest("[data-close-sandbox-drawer]")) {
    closeSandboxDrawer();
    return true;
  }
  const tagExplainButton = target.closest("[data-tag-explain]");
  if (tagExplainButton) {
    openTagExplainDialog(tagExplainButton);
    return true;
  }
  if (target.closest("[data-close-tag-explain]")) {
    closeTagExplainDialog();
    return true;
  }
  if (target.closest("[data-open-pickem-slip]")) {
    openModalSheet(document.getElementById("pickem-to-slip-dialog"), target.closest("[data-open-pickem-slip]"));
    return true;
  }
  if (target.closest("[data-close-pickem-slip]")) {
    closeModalSheet(document.getElementById("pickem-to-slip-dialog"));
    return true;
  }
  const gradeDrawerTrigger = target.closest("[data-grade-drawer-trigger]");
  if (gradeDrawerTrigger) {
    openGradeDrawer(gradeDrawerTrigger);
    return true;
  }
  if (target.closest("[data-close-grade-drawer]")) {
    closeGradeDrawer(target.closest<HTMLElement>("dialog[data-grade-drawer]"));
    return true;
  }
  const openDrawerBackdrop = target instanceof HTMLDialogElement && target.matches("dialog[data-grade-drawer]");
  if (openDrawerBackdrop) {
    closeGradeDrawer(target);
    return true;
  }
  if (target instanceof HTMLDialogElement && target.id === "pick-tray-sheet") {
    closeDockSheet();
    return true;
  }
  if (target instanceof HTMLDialogElement && target.id === "leg-sheet") {
    closeLegSheet();
    return true;
  }
  if (target instanceof HTMLDialogElement && target.id === "pick-swap") {
    closeSwapSheet();
    return true;
  }
  if (target instanceof HTMLDialogElement && target.id === "bet-add-dialog") {
    closeBetAddDialog();
    return true;
  }
  if (target instanceof HTMLDialogElement && target.id === "wager-dialog") {
    closeWagerDialog();
    return true;
  }
  if (target instanceof HTMLDialogElement && target.id === "tag-explain-dialog") {
    closeTagExplainDialog();
    return false;
  }
  if (target instanceof HTMLDialogElement && target.id === "pickem-to-slip-dialog") {
    closeModalSheet(target);
    return false;
  }
  return false;
}

// Closes the top bar's group sheet when a tap lands outside it.
export function closeGroupSwitcher(event: Event): void {
  for (const switcher of document.querySelectorAll<HTMLDetailsElement>("details[data-group-switcher][open]")) {
    if (!switcher.contains(event.target as Node | null)) {
      switcher.open = false;
    }
  }
}

// Closes an open help popover when a tap lands outside it, so two popovers
// never stack awkwardly on a phone. Term tips close in their own document
// listener so early-return controls cannot leave one open.
export function closeHelpPopovers(event: Event): void {
  for (const popover of document.querySelectorAll<HTMLDetailsElement>("details[data-help-popover][open]")) {
    if (!popover.contains(event.target as Node | null)) {
      popover.open = false;
    }
  }
}

// Closes any open slip overflow menu when a tap lands outside it.
export function closeSlipOverflows(event: Event): void {
  for (const menu of document.querySelectorAll<HTMLDetailsElement>("details[data-slip-overflow][open]")) {
    if (!menu.contains(event.target as Node | null)) {
      menu.open = false;
    }
  }
}

// Closes any open leg grade dropdown when a tap lands outside it.
export function closeLegGradeMenus(event: Event): void {
  for (const menu of document.querySelectorAll<HTMLDetailsElement>("details[data-leg-grade-menu][open]")) {
    if (!menu.contains(event.target as Node | null)) {
      menu.open = false;
    }
  }
}

// Closes open chance/value receipt pills when tapping outside them or opening
// another receipt pill, while leaving them open for clicks inside a floating
// term tip popover.
export function closeReceiptPills(event: Event): void {
  const target = event.target instanceof Element ? event.target : null;
  if (target?.closest("[data-term-tip-body]")) {
    return;
  }
  for (const pill of document.querySelectorAll<HTMLDetailsElement>(
    "details[data-chance-pill][open], details[data-value-pill][open]",
  )) {
    if (!pill.contains(target)) {
      pill.open = false;
    }
  }
}

export function initSheets(ctx: ClientContext, options: SheetsOptions = {}): void {
  const resolveSheetTrigger = options.resolveSheetTrigger || ((trigger: Element | null) => trigger);
  const closeUniversalSearch = options.closeUniversalSearch || (() => {});
  legSheet = document.getElementById("leg-sheet");
  legSheetBody = document.getElementById("leg-sheet-body");
  swapSheet = document.getElementById("pick-swap");
  swapSheetBody = document.getElementById("pick-swap-body");
  dockSheet = document.getElementById("pick-tray-sheet");
  dockSheetBody = document.getElementById("pick-tray-body");
  betAddDialog = document.getElementById("bet-add-dialog");
  betAddDialogBody = document.getElementById("bet-add-dialog-body");
  wagerDialog = document.getElementById("wager-dialog");
  wagerDialogBody = document.getElementById("wager-dialog-body");
  sandboxDrawerTrigger = document.getElementById("sandbox-drawer-trigger");
  sandboxDrawerDialog = document.getElementById("sandbox-drawer-dialog");
  sandboxDrawerBody = document.getElementById("sandbox-drawer-body");

  if (legSheet) {
    clearSheetBodyAfterClose(legSheet, clearLegSheet);
    document.body.addEventListener("leg-saved", closeLegSheet);
  }

  if (swapSheet) {
    clearSheetBodyAfterClose(swapSheet, () => {
      if (swapSheetBody) {
        swapSheetBody.replaceChildren();
      }
    });
    document.body.addEventListener("tray-updated", closeSwapSheet);
  }

  if (dockSheet) {
    clearSheetBodyAfterClose(dockSheet, () => {
      if (dockSheetBody) {
        dockSheetBody.replaceChildren();
      }
    });
  }

  if (betAddDialog) {
    clearSheetBodyAfterClose(betAddDialog, () => {
      if (betAddDialogBody) {
        betAddDialogBody.replaceChildren();
      }
    });
    document.body.addEventListener("slip-updated", closeBetAddDialog);
  }

  if (wagerDialog) {
    clearSheetBodyAfterClose(wagerDialog, () => {
      if (wagerDialogBody) {
        wagerDialogBody.replaceChildren();
      }
    });
    document.body.addEventListener("wager-saved", closeWagerDialog);
    document.body.addEventListener("wager-prompt", (event: Event) => {
      const detail = htmxEventDetail(event);
      const rawSlipId = detail.slipId;
      const slipId = typeof rawSlipId === "number" || typeof rawSlipId === "string" ? rawSlipId : "";
      if (!slipId || !wagerDialogBody || !window.htmx) {
        return;
      }
      window.htmx.ajax("GET", `/slips/${slipId}/wagers/me?prompt=1`, {
        target: wagerDialogBody,
        swap: "innerHTML",
      });
    });
  }

  if (sandboxDrawerTrigger && sandboxDrawerDialog) {
    sandboxDrawerTrigger.addEventListener("click", () => openSandboxDrawer(sandboxDrawerTrigger));
    sandboxDrawerDialog.addEventListener("click", (event) => {
      if (event.target === sandboxDrawerDialog) {
        closeSandboxDrawer();
      }
    });
    clearSheetBodyAfterClose(sandboxDrawerDialog, () => {
      if (sandboxDrawerBody) {
        sandboxDrawerBody.replaceChildren();
      }
    });
  }

  ctx.bus.on(
    "htmx:beforeRequest",
    (event, detail) => {
      rememberModalRequestTrigger(event, detail);
    },
    { target: "body" },
  );

  // Close sibling receipt pills when another opens via keyboard as well as tap.
  document.addEventListener(
    "toggle",
    (event) => {
      const target = event.target;
      if (!(target instanceof HTMLDetailsElement) || !target.open) {
        return;
      }
      if (!target.matches("details[data-chance-pill], details[data-value-pill]")) {
        return;
      }
      for (const pill of document.querySelectorAll<HTMLDetailsElement>(
        "details[data-chance-pill][open], details[data-value-pill][open]",
      )) {
        if (pill !== target) {
          pill.open = false;
        }
      }
    },
    true,
  );

  ctx.bus.on("htmx:beforeSwap", (_event, detail) => {
    if (detail.xhr?.status === 422 && detail.target?.id === "pick-tray") {
      detail.shouldSwap = true;
      detail.isError = false;
    }
  });

  ctx.bus.on("htmx:afterSwap", (event, detail) => {
    const target: Element | Document = detail.target || document;
    const sheetTrigger = resolveSheetTrigger(modalRequestTrigger(event));
    const targetID = target instanceof Element ? target.id : "";
    if (targetID === "leg-sheet-body") {
      openLegSheet(sheetTrigger);
    }
    if (targetID === "pick-swap-body") {
      closeUniversalSearch();
      openSwapSheet(sheetTrigger);
    }
    if (targetID === "pick-tray-body") {
      openDockSheet(sheetTrigger);
    }
    if (targetID === "bet-add-dialog-body") {
      closeUniversalSearch();
      openBetAddDialog(sheetTrigger);
    }
    if (targetID === "wager-dialog-body") {
      openWagerDialog(sheetTrigger);
    }
  });

  ctx.bus.on(
    "htmx:afterRequest",
    (event, detail) => {
      if (!detail.successful) {
        return;
      }
      const source = detail.elt instanceof Element ? detail.elt : event.target instanceof Element ? event.target : null;
      if (!source) {
        return;
      }
      const reasoningForm = source.matches("[data-leg-reasoning-form]")
        ? source
        : source.closest("[data-leg-reasoning-form]");
      if (reasoningForm instanceof HTMLFormElement) {
        const nextUrl =
          reasoningForm.dataset.reasoningAdvanceNext === "1" ? reasoningForm.dataset.reasoningNextUrl : "";
        const clearing = reasoningForm.dataset.reasoningClearing === "1";
        delete reasoningForm.dataset.reasoningAdvanceNext;
        delete reasoningForm.dataset.reasoningClearing;
        if (nextUrl && legSheetBody && window.htmx) {
          showToast("Saved — next leg", "success");
          window.htmx.ajax("GET", nextUrl, { target: legSheetBody, swap: "innerHTML" });
        } else {
          showToast(clearing ? "Take cleared" : "Take saved", "success");
          closeLegSheet();
        }
      }
    },
    { target: "body" },
  );
}
