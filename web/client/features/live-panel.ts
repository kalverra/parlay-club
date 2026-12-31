// Keep /live UI state across #live-panel HTMX/SSE swaps:
// - Manual slip expand/collapse overrides (only recorded when the user clicks a
//   slip's <summary>), so newly busted slips the user never opened still
//   auto-collapse on their own.
// - "Alive only" filter toggle persisted in sessionStorage.
// - Open per-leg research <details> panels that are still rendered after swap.

import type { ClientContext } from "../core/context.ts";
import { swappedRoot } from "../core/dom.ts";
import { readSessionFlag, writeSessionFlag } from "../core/storage.ts";
import type { StorageLike } from "../core/storage.ts";

export interface LivePanelState {
  filterAlive: boolean;
  liveSlipOpenOverrides: Map<string, boolean>;
  keptLiveLegResearchIDs: Set<string>;
}

const liveFilterAliveStorageKey = "pc_live_filter_alive";

export function readLiveFilterAlive(storage?: StorageLike | null): boolean {
  return readSessionFlag(liveFilterAliveStorageKey, false, storage);
}

export function writeLiveFilterAlive(value: boolean, storage?: StorageLike | null): void {
  writeSessionFlag(liveFilterAliveStorageKey, value, storage);
}

export function createLivePanelState(filterAlive: boolean): LivePanelState {
  const liveSlipOpenOverrides = new Map<string, boolean>();
  return {
    filterAlive,
    liveSlipOpenOverrides,
    keptLiveLegResearchIDs: new Set(),
  };
}

export function toggleLiveFilterAlive(state: LivePanelState, storage?: StorageLike | null): boolean {
  state.filterAlive = !state.filterAlive;
  writeLiveFilterAlive(state.filterAlive, storage);
  return state.filterAlive;
}

export function snapshotLivePanelState(
  state: LivePanelState,
  target: Element | null,
  panel: HTMLElement | null = document.getElementById("live-panel"),
): void {
  if (!panel || !target || (target.id !== "live-panel" && !target.contains(panel))) {
    state.keptLiveLegResearchIDs = new Set();
    return;
  }

  state.keptLiveLegResearchIDs = new Set(
    Array.from(panel.querySelectorAll("details[data-live-leg-research][open]"))
      .map((details) => details.getAttribute("data-live-leg-research"))
      .filter((id): id is string => Boolean(id)),
  );
}

export function applyLiveFilterAlive(panelState: LivePanelState, panel: HTMLElement | null): void {
  if (!panel) {
    return;
  }

  const liveFilterAlive = panelState.filterAlive;
  const button = panel.querySelector("[data-live-filter-alive]");
  if (button) {
    button.setAttribute("aria-pressed", liveFilterAlive ? "true" : "false");
    button.classList.toggle("border-accent", liveFilterAlive);
    button.classList.toggle("bg-accent", liveFilterAlive);
    button.classList.toggle("text-accent-ink", liveFilterAlive);
    button.classList.toggle("border-line-strong", !liveFilterAlive);
    button.classList.toggle("bg-surface-2", !liveFilterAlive);
    button.classList.toggle("text-ink-muted", !liveFilterAlive);
  }

  for (const card of panel.querySelectorAll<HTMLElement>("details[data-live-slip-card]")) {
    const state = card.getAttribute("data-live-slip-state") || "";
    const isAlive = state === "alive" || state === "upcoming";
    card.hidden = liveFilterAlive && !isAlive;
  }
}

export function restoreLivePanelState(
  panelState: LivePanelState,
  target: Element | null,
  swapRoot: Element | Document | null,
  documentPanel: HTMLElement | null = document.getElementById("live-panel"),
): void {
  const swapPanel = swapRoot instanceof HTMLElement && swapRoot.id === "live-panel" ? swapRoot : null;
  const panel: HTMLElement | null = swapPanel || documentPanel;
  const isLivePanelSwap =
    panel &&
    ((target && (target.id === "live-panel" || (target.contains && target.contains(panel)))) ||
      (swapRoot &&
        ((swapRoot instanceof Element && swapRoot.id === "live-panel") ||
          (swapRoot.contains && swapRoot.contains(panel)))));
  if (!isLivePanelSwap) {
    return;
  }

  const liveSlipOpenOverrides = panelState.liveSlipOpenOverrides;
  for (const card of panel.querySelectorAll<HTMLElement>("details[data-live-slip-card]")) {
    const slipID = card.getAttribute("data-live-slip-card");
    if (!slipID || !liveSlipOpenOverrides.has(slipID)) {
      continue;
    }
    if (liveSlipOpenOverrides.get(slipID)) {
      card.setAttribute("open", "");
    } else {
      card.removeAttribute("open");
    }
  }

  applyLiveFilterAlive(panelState, panel);

  const keptLiveLegResearchIDs = panelState.keptLiveLegResearchIDs;
  if (keptLiveLegResearchIDs.size > 0) {
    for (const details of panel.querySelectorAll<HTMLElement>("details[data-live-leg-research]")) {
      const legID = details.getAttribute("data-live-leg-research");
      if (legID && keptLiveLegResearchIDs.has(legID)) {
        details.setAttribute("open", "");
      }
    }
  }
  panelState.keptLiveLegResearchIDs.clear();
}

export function initLivePanel(ctx: ClientContext): void {
  const state = createLivePanelState(readLiveFilterAlive());
  const liveSlipOpenOverrides = state.liveSlipOpenOverrides;

  document.addEventListener("click", (event) => {
    const target = event.target instanceof Element ? event.target : null;
    if (!target) {
      return;
    }

    const filterButton = target.closest("[data-live-filter-alive]");
    if (filterButton) {
      toggleLiveFilterAlive(state);
      applyLiveFilterAlive(state, filterButton.closest("#live-panel") || document.getElementById("live-panel"));
      return;
    }

    const summary = target.closest("details[data-live-slip-card] > summary");
    if (!summary || target.closest("a")) {
      return;
    }
    const card = summary.parentElement;
    const slipID = card ? card.getAttribute("data-live-slip-card") : "";
    if (slipID && card) {
      liveSlipOpenOverrides.set(slipID, !card.hasAttribute("open"));
    }
  });

  const applyFilterOnLoad = () => applyLiveFilterAlive(state, document.getElementById("live-panel"));
  if (document.readyState === "loading") {
    document.addEventListener("DOMContentLoaded", applyFilterOnLoad);
  } else {
    applyFilterOnLoad();
  }

  ctx.bus.on("htmx:beforeSwap", (_event, detail) => {
    snapshotLivePanelState(state, detail.target || null);
  });
  ctx.bus.on("htmx:afterSwap", (event, detail) => {
    restoreLivePanelState(state, detail.target instanceof Element ? detail.target : null, swappedRoot(event));
  });
}
