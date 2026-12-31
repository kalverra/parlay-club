// Optimistic UI for pick-board and game-detail leg selection. Immediately marks
// a tapped leg cell as selected (or unselected on remove/switch) while the HTMX
// request is in flight, preserves pending selections across concurrent swaps,
// and reverts cleanly if the server rejects the mutation.

import type { ClientContext } from "../core/context.ts";
import { formForEvent } from "../core/htmx.ts";
import type { HtmxEventDetail } from "../core/htmx.ts";

export interface PickAction {
  kind: "pick" | "switch" | "unpick";
  attr: string;
  url: string;
}

export interface PendingPickEntry {
  action: PickAction;
  signature: string;
  cell?: HTMLElement | null;
  siblingCell?: HTMLElement | null;
  button?: HTMLElement | null;
  isCell: boolean;
}

export interface OptimisticPicksState {
  pending: Map<object, PendingPickEntry>;
}

const optimisticLegFieldNames = ["game_id", "market_type", "team", "side", "player_name", "line"];
const pickCellSelector = "button.ui-ticket-cell, button.ui-market-btn";
const pickCellPickedSelector = "button.ui-ticket-cell--picked, button.ui-market-btn--picked";

export function createOptimisticPicksState(): OptimisticPicksState {
  return { pending: new Map() };
}

// Pick cells come in two surface shapes: game-line ticket cells and market
// table buttons. Both use the same state suffixes, so keep the class prefix
// tied to whichever surface the tapped button renders.
export function pickCellVariantClass(cell: Element, variant: string): string {
  const market = cell.classList.contains("ui-market-btn");
  if (variant === "picked") {
    return market ? "ui-market-btn--picked" : "ui-ticket-cell--picked";
  }
  if (variant === "good") {
    return market ? "ui-market-btn--good" : "ui-ticket-cell--good";
  }
  if (variant === "ripoff") {
    return market ? "ui-market-btn--ripoff" : "ui-ticket-cell--ripoff";
  }
  return market ? "ui-market-btn--fair" : "ui-ticket-cell--fair";
}

export function pickFormAction(form: HTMLFormElement | null): PickAction | null {
  if (!form || !form.matches("form")) {
    return null;
  }
  const hxPost = form.getAttribute("hx-post") || "";
  if (/^\/slips\/\d+\/legs$/.test(hxPost)) {
    return { kind: "pick", attr: "hx-post", url: hxPost };
  }
  const hxPut = form.getAttribute("hx-put") || "";
  if (/^\/legs\/\d+/.test(hxPut)) {
    return { kind: "switch", attr: "hx-put", url: hxPut };
  }
  const hxDelete = form.getAttribute("hx-delete") || "";
  if (/^\/legs\/\d+/.test(hxDelete)) {
    return { kind: "unpick", attr: "hx-delete", url: hxDelete };
  }
  return null;
}

export function pickFormSignature(form: HTMLFormElement, action: PickAction): string {
  const fields = optimisticLegFieldNames
    .map((name) => {
      const input = form.elements.namedItem(name);
      return input && "value" in input ? String(input.value) : "";
    })
    .join("|");
  return `${action.kind}:${action.url}:${fields}`;
}

export function findMatchingPickForm(entry: PendingPickEntry, doc: Document = document): HTMLFormElement | null {
  for (const form of doc.querySelectorAll<HTMLFormElement>(`form[${entry.action.attr}]`)) {
    const action = pickFormAction(form);
    if (action && pickFormSignature(form, action) === entry.signature) {
      return form;
    }
  }
  return null;
}

export function setOptimisticCellState(
  cell: Element | null | undefined,
  picked: boolean,
  doc: Document = document,
): void {
  if (!cell) {
    return;
  }
  const cellEl = cell as HTMLElement & { disabled: boolean };
  if (cellEl.dataset.optimisticPrevClass === undefined) {
    cellEl.dataset.optimisticPrevClass = cellEl.className;
    cellEl.dataset.optimisticPrevPressed = cellEl.getAttribute("aria-pressed") ?? "";
  }

  const headerRow = cellEl.firstElementChild;
  if (picked) {
    cellEl.classList.remove(
      pickCellVariantClass(cell, "good"),
      pickCellVariantClass(cell, "fair"),
      pickCellVariantClass(cell, "ripoff"),
    );
    cellEl.classList.add(pickCellVariantClass(cell, "picked"));
    cellEl.setAttribute("aria-pressed", "true");
    if (headerRow) {
      const hiddenCheck = headerRow.querySelector<HTMLElement>("[data-optimistic-hidden-check]");
      if (hiddenCheck) {
        hiddenCheck.hidden = false;
        hiddenCheck.removeAttribute("data-optimistic-hidden-check");
      } else if (!headerRow.querySelector("[data-optimistic-check]") && headerRow.children.length < 2) {
        const check = doc.createElement("span");
        check.className = "shrink-0 text-xs font-semibold";
        check.setAttribute("aria-hidden", "true");
        check.setAttribute("data-optimistic-check", "true");
        check.textContent = "\u2713";
        headerRow.appendChild(check);
      }
    }
  } else {
    cellEl.classList.remove(pickCellVariantClass(cell, "picked"));
    cellEl.classList.add(pickCellVariantClass(cell, "fair"));
    cellEl.setAttribute("aria-pressed", "false");
    if (headerRow && headerRow.children.length > 1) {
      const check = headerRow.lastElementChild as HTMLElement | null;
      if (check) {
        check.hidden = true;
        check.setAttribute("data-optimistic-hidden-check", "true");
      }
    }
  }

  cellEl.setAttribute("aria-busy", "true");
  cellEl.disabled = true;
}

export function revertOptimisticCellState(cell: Element | null | undefined): void {
  if (!cell || !cell.isConnected) {
    return;
  }
  const cellEl = cell as HTMLElement & { disabled: boolean };
  if (cellEl.dataset.optimisticPrevClass !== undefined) {
    cellEl.className = cellEl.dataset.optimisticPrevClass;
    delete cellEl.dataset.optimisticPrevClass;
  }
  if (cellEl.dataset.optimisticPrevPressed !== undefined) {
    if (cellEl.dataset.optimisticPrevPressed === "") {
      cell.removeAttribute("aria-pressed");
    } else {
      cellEl.setAttribute("aria-pressed", cellEl.dataset.optimisticPrevPressed);
    }
    delete cellEl.dataset.optimisticPrevPressed;
  }
  cell.removeAttribute("aria-busy");
  cellEl.disabled = false;

  for (const check of cellEl.querySelectorAll<HTMLElement>("[data-optimistic-check]")) {
    check.remove();
  }
  for (const check of cellEl.querySelectorAll<HTMLElement>("[data-optimistic-hidden-check]")) {
    check.hidden = false;
    check.removeAttribute("data-optimistic-hidden-check");
  }
}

export function findSwitchSiblingCell(
  form: Element,
  cell: Element,
  putURL: string,
  doc: Document = document,
): HTMLElement | null {
  const group = form.closest(".pick-line-group");
  if (group) {
    for (const candidate of group.querySelectorAll<HTMLElement>(pickCellPickedSelector)) {
      if (candidate !== cell) {
        return candidate;
      }
    }
  }
  const match = putURL.match(/^\/legs\/(\d+)/);
  if (match) {
    const deleteForm = doc.querySelector(`form[hx-delete^="/legs/${match[1]}"]`);
    const candidate = deleteForm ? deleteForm.querySelector<HTMLElement>(pickCellPickedSelector) : null;
    if (candidate && candidate !== cell) {
      return candidate;
    }
  }
  return null;
}

export function applyOptimisticLegButton(button: HTMLElement | null | undefined): HTMLElement | null {
  if (!button) {
    return null;
  }
  button.dataset.optimisticPrevText = button.textContent;
  button.dataset.optimisticPrevClass = button.className;
  if (button.textContent.trim() === "+ Add") {
    button.textContent = "\u2713 Added";
  }
  button.classList.add("opacity-75");
  button.setAttribute("aria-busy", "true");
  (button as HTMLButtonElement).disabled = true;
  return button;
}

export function revertOptimisticLegButton(button: HTMLElement | null | undefined): void {
  if (!button || !button.isConnected) {
    return;
  }
  if (button.dataset.optimisticPrevText !== undefined) {
    button.textContent = button.dataset.optimisticPrevText;
    delete button.dataset.optimisticPrevText;
  }
  if (button.dataset.optimisticPrevClass !== undefined) {
    button.className = button.dataset.optimisticPrevClass;
    delete button.dataset.optimisticPrevClass;
  }
  button.removeAttribute("aria-busy");
  (button as HTMLButtonElement).disabled = false;
}

function beginOptimisticPick(state: OptimisticPicksState, event: Event, detail: HtmxEventDetail): void {
  const xhr = detail.xhr;
  const form = formForEvent(event);
  const action = pickFormAction(form);
  if (!xhr || !form || !action) {
    return;
  }

  const cell = form.querySelector<HTMLElement>(pickCellSelector);
  if (cell) {
    const picked = action.kind !== "unpick";
    setOptimisticCellState(cell, picked);
    const siblingCell = action.kind === "switch" ? findSwitchSiblingCell(form, cell, action.url) : null;
    if (siblingCell) {
      setOptimisticCellState(siblingCell, false);
    }
    state.pending.set(xhr, {
      action,
      signature: pickFormSignature(form, action),
      cell,
      siblingCell,
      isCell: true,
    });
    return;
  }

  if (action.kind === "pick") {
    const button = form.querySelector<HTMLElement>('button[type="submit"]');
    if (button) {
      applyOptimisticLegButton(button);
      state.pending.set(xhr, {
        action,
        signature: pickFormSignature(form, action),
        button,
        isCell: false,
      });
    }
  }
}

function settleOptimisticPick(state: OptimisticPicksState, detail: HtmxEventDetail): void {
  const xhr = detail.xhr;
  if (!xhr || !state.pending.has(xhr)) {
    return;
  }
  const entry = state.pending.get(xhr);
  state.pending.delete(xhr);
  if (!entry) {
    return;
  }

  if (!detail.successful) {
    if (entry.isCell) {
      revertOptimisticCellState(entry.cell);
      revertOptimisticCellState(entry.siblingCell);
    } else {
      revertOptimisticLegButton(entry.button);
    }
  }
}

function reapplyOptimisticPicks(state: OptimisticPicksState): void {
  if (state.pending.size === 0) {
    return;
  }
  for (const entry of state.pending.values()) {
    if (!entry.isCell || (entry.cell && entry.cell.isConnected)) {
      continue;
    }
    const form = findMatchingPickForm(entry);
    if (!form) {
      continue;
    }
    const cell = form.querySelector<HTMLElement>(pickCellSelector);
    if (!cell) {
      continue;
    }
    entry.cell = cell;
    setOptimisticCellState(cell, entry.action.kind !== "unpick");
    if (entry.action.kind === "switch") {
      entry.siblingCell = findSwitchSiblingCell(form, cell, entry.action.url);
      if (entry.siblingCell) {
        setOptimisticCellState(entry.siblingCell, false);
      }
    }
  }
}

export function initOptimisticPicks(ctx: ClientContext): void {
  const state = createOptimisticPicksState();

  ctx.bus.on("htmx:beforeRequest", (event, detail) => beginOptimisticPick(state, event, detail), {
    target: "body",
  });

  ctx.bus.on("htmx:beforeSwap", (_event, detail) => {
    if (!detail || !detail.target || detail.target.isConnected || !detail.target.id) {
      return;
    }
    const liveTarget = document.getElementById(detail.target.id);
    if (liveTarget) {
      detail.target = liveTarget;
    }
  });

  ctx.bus.on(
    "htmx:afterRequest",
    (_event, detail) => {
      settleOptimisticPick(state, detail);
    },
    { target: "body" },
  );

  ctx.bus.on("htmx:afterSwap", () => {
    reapplyOptimisticPicks(state);
  });
}
