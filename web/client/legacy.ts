// Transitional home for the browser client script. Every concern moves out to
// its own typed feature module a phase at a time; until then this runs the
// original behavior under strict TypeScript with no `any`.

import { escapeAttrValue, swappedRoot } from "./core/dom.ts";
import { formForEvent } from "./core/htmx.ts";
import type { HtmxEventDetail as CoreHtmxEventDetail } from "./core/htmx.ts";
import { isUserGetRequest, isUserTapOrWrite } from "./core/request-kind.ts";
import { isRecord, parseJSON } from "./core/storage.ts";

type HtmxEvent = Event & { detail?: HtmxEventDetail };

interface HtmxEventDetail extends CoreHtmxEventDetail {
  elt?: HTMLElement | null;
  target?: HTMLElement | null;
}

type HtmlEl = HTMLElement;

interface HtmlFocusable extends HTMLElement {
  disabled?: boolean;
}

interface TermTipLink {
  label: string;
  href: string;
}

interface TermTipState {
  slug: string;
  title: string | null;
  contextHtml: string | null;
  summaryHtml: string;
  exampleHtml: string | null;
  href: string;
  links: TermTipLink[];
}

interface TermRegistryEntry {
  term?: string;
  summaryHtml?: string;
  exampleHtml?: string;
  href?: string;
  contexts?: Record<string, string>;
}

type TermRegistry = Record<string, TermRegistryEntry>;

interface ThemeEntry {
  id: string;
  label: string;
  shortLabel: string;
  colorScheme: string;
  themeColor: string;
}

interface TrailEntry {
  path: string;
  url: string;
}

interface PickAction {
  kind: "pick" | "switch" | "unpick";
  attr: string;
  url: string;
}

interface PendingPickEntry {
  action: PickAction;
  signature: string;
  cell?: HtmlEl | null;
  siblingCell?: HtmlEl | null;
  button?: HTMLElement | null;
  isCell: boolean;
}

interface PendingTapEntry {
  targets: HtmlEl[];
  pulsed: boolean;
}

interface PlayPopoverParts {
  wrap: Element;
  marker: HTMLElement;
  popover: HTMLElement;
}

interface ScrubPoint {
  x: number;
  fullY: number;
  autoY?: number;
  probPct: number | string;
  deltaPct?: string;
  clockLabel?: string;
  timeLabel?: string;
  eventNote?: string;
}

interface ScrubData {
  points: ScrubPoint[];
  useFullY: boolean;
  strokeClass: string;
}

interface ConvictionInput {
  rated?: number;
  vibes?: number;
  playerProb?: number;
}

interface ResolvedConviction {
  rated: number;
  vibes: number;
  playerProb: number;
}

interface KellyResult {
  amount: number;
  unit?: number;
  baseUnit?: number;
  scale?: number;
  units?: string;
  label: string;
  note: string;
}

interface HorizonResult {
  amount: number;
  weeklyBudget: number;
  weeksLeft: number;
  remainingBets: number;
  label: string;
  note: string;
}

interface LimitState {
  active: boolean;
  status: string;
  ratio: number;
  percent: number;
  width: number;
  barClass: string;
  name: string;
  summary: string;
  headline: string;
  copy: string;
}

interface ClientTimingSample {
  v: number;
  kind: string;
  route: string;
  basis: string;
  duration_ms?: number | undefined;
  request_ms?: number | undefined;
  fcp_ms?: number;
  response_start_ms?: number | undefined;
  response_download_ms?: number | undefined;
  dom_content_loaded_ms?: number | undefined;
  load_ms?: number | undefined;
}

interface ClientTimingTap {
  element: Element;
  at: number;
  wall: number;
}

interface ClientTimingRequest {
  at: number;
  requestAt: number;
  route: string;
}

interface BoostPrefill {
  book: string;
  boostPct: string;
}

interface PushPromptElement extends HTMLElement {
  _refreshPushPrompt?: () => Promise<void>;
}

interface LiveSwapSnapshot {
  id: string;
  at: number;
  values: Map<string, string> | null;
}

interface ClientTimingNavigationStart {
  tap: number;
  route: string;
}

export function initLegacy(): void {
  // Formats <time datetime="..."> elements in the browser's local zone.
  //
  // Every page that shows a time renders it as a <time> element with a UTC ISO
  // datetime, so the server never has to guess the reader's zone. This runs on
  // first load and after every HTMX swap, which is what inserts new times.

  const localTimeFormat = new Intl.DateTimeFormat(undefined, {
    weekday: "short",
    hour: "numeric",
    minute: "2-digit",
  });

  function formatTimeElement(element: Element): void {
    const iso = element.getAttribute("datetime");
    if (!iso) {
      return;
    }

    const when = new Date(iso);
    if (Number.isNaN(when.getTime())) {
      return;
    }

    element.textContent = localTimeFormat.format(when);
  }

  function formatTimes(root: Element | Document | null | undefined): void {
    if (!root) {
      return;
    }

    if (root instanceof Element && root.matches("time[datetime]")) {
      formatTimeElement(root);
    }

    if (!root.querySelectorAll) {
      return;
    }

    for (const element of root.querySelectorAll<HTMLElement>("time[datetime]")) {
      formatTimeElement(element);
    }
  }

  // The pick slate and game detail each scroll on their own on desktop, and the
  // window scrolls on mobile. Save pane and window scroll positions before an HTMX
  // swap so background board-updated refreshes do not snap the user to the top.
  let keptScrollPanes = new Map<string, { top: number; game: string }>();
  let keptWindowScroll: { x: number; y: number } | null = null;
  let keptDetailGame: string | null = null;
  let keptDetailOpenKeys = new Set<string>();

  function snapshotScrollState(target: Element | null): void {
    keptScrollPanes = new Map();
    for (const pane of document.querySelectorAll<HTMLElement>("[data-keep-scroll]")) {
      if (pane.id) {
        keptScrollPanes.set(pane.id, {
          top: pane.scrollTop,
          game: pane.getAttribute("data-game") || "",
        });
      }
    }

    if (target && (target.id === "pick-slate" || target.id === "pick-detail")) {
      keptWindowScroll = { x: window.scrollX, y: window.scrollY };
    } else {
      keptWindowScroll = null;
    }
  }

  function restoreScrollState(target: Element | null): void {
    for (const pane of document.querySelectorAll<HTMLElement>("[data-keep-scroll]")) {
      const saved = pane.id ? keptScrollPanes.get(pane.id) : null;
      if (!saved) {
        continue;
      }
      if (pane.id === "pick-detail") {
        const gameID = pane.getAttribute("data-game") || "";
        if (gameID === "" || gameID !== saved.game) {
          continue;
        }
      }
      pane.scrollTop = saved.top;
    }
    keptScrollPanes.clear();

    if (keptWindowScroll !== null && target && (target.id === "pick-slate" || target.id === "pick-detail")) {
      window.scrollTo(keptWindowScroll.x, keptWindowScroll.y);
    }
    keptWindowScroll = null;
  }

  function snapshotPickDetailOpenState(target: Element | null): void {
    const detail = document.getElementById("pick-detail");
    if (!detail || !target || (target.id !== "pick-detail" && !target.contains(detail))) {
      keptDetailGame = null;
      keptDetailOpenKeys = new Set();
      return;
    }

    keptDetailGame = detail.getAttribute("data-game") || "";
    keptDetailOpenKeys = new Set(
      Array.from(detail.querySelectorAll("details[data-keep-open][open]"))
        .map((section) => section.getAttribute("data-keep-open"))
        .filter((key): key is string => Boolean(key)),
    );
  }

  function restorePickDetailOpenState() {
    const detail = document.getElementById("pick-detail");
    if (detail && keptDetailOpenKeys.size > 0) {
      const gameID = detail.getAttribute("data-game") || "";
      if (gameID !== "" && gameID === keptDetailGame) {
        for (const section of detail.querySelectorAll<HTMLElement>("details[data-keep-open]")) {
          const key = section.getAttribute("data-keep-open");
          if (key && keptDetailOpenKeys.has(key)) {
            section.setAttribute("open", "");
          }
        }
      }
    }
    keptDetailGame = null;
    keptDetailOpenKeys = new Set();
  }

  // Keep /live UI state across #live-panel HTMX/SSE swaps:
  // - Manual slip expand/collapse overrides (only recorded when the user clicks a
  //   slip's <summary>), so newly busted slips the user never opened still
  //   auto-collapse on their own.
  // - "Alive only" filter toggle persisted in sessionStorage.
  // - Open per-leg research <details> panels that are still rendered after swap.
  const liveFilterAliveStorageKey = "pc_live_filter_alive";
  const liveSlipOpenOverrides = new Map<string, boolean>();
  let liveFilterAlive = readLiveFilterAlive();
  let keptLiveLegResearchIDs = new Set<string>();

  function readLiveFilterAlive() {
    try {
      return sessionStorage.getItem(liveFilterAliveStorageKey) === "1";
    } catch {
      return false;
    }
  }

  function writeLiveFilterAlive(value: boolean): void {
    try {
      sessionStorage.setItem(liveFilterAliveStorageKey, value ? "1" : "0");
    } catch {
      // Ignore storage errors in restricted contexts.
    }
  }

  function snapshotLivePanelState(target: Element | null): void {
    const panel = document.getElementById("live-panel");
    if (!panel || !target || (target.id !== "live-panel" && !target.contains(panel))) {
      keptLiveLegResearchIDs = new Set();
      return;
    }

    keptLiveLegResearchIDs = new Set(
      Array.from(panel.querySelectorAll("details[data-live-leg-research][open]"))
        .map((details) => details.getAttribute("data-live-leg-research"))
        .filter((id): id is string => Boolean(id)),
    );
  }

  function applyLiveFilterAlive(panel: HTMLElement | null): void {
    if (!panel) {
      return;
    }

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

  function restoreLivePanelState(target: Element | null, swapRoot: Element | Document | null): void {
    const swapPanel = swapRoot instanceof HTMLElement && swapRoot.id === "live-panel" ? swapRoot : null;
    const panel: HTMLElement | null = swapPanel || document.getElementById("live-panel");
    const isLivePanelSwap =
      panel &&
      ((target && (target.id === "live-panel" || (target.contains && target.contains(panel)))) ||
        (swapRoot &&
          ((swapRoot instanceof Element && swapRoot.id === "live-panel") ||
            (swapRoot.contains && swapRoot.contains(panel)))));
    if (!isLivePanelSwap) {
      return;
    }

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

    applyLiveFilterAlive(panel);

    if (keptLiveLegResearchIDs.size > 0) {
      for (const details of panel.querySelectorAll<HTMLElement>("details[data-live-leg-research]")) {
        const legID = details.getAttribute("data-live-leg-research");
        if (legID && keptLiveLegResearchIDs.has(legID)) {
          details.setAttribute("open", "");
        }
      }
    }
    keptLiveLegResearchIDs.clear();
  }

  document.addEventListener("click", (event) => {
    const target = event.target instanceof Element ? event.target : null;
    if (!target) {
      return;
    }

    const filterButton = target.closest("[data-live-filter-alive]");
    if (filterButton) {
      liveFilterAlive = !liveFilterAlive;
      writeLiveFilterAlive(liveFilterAlive);
      applyLiveFilterAlive(filterButton.closest("#live-panel") || document.getElementById("live-panel"));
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

  // Live value flashes. Before a swap, remember the text of every [data-live-key]
  // in the target. After the swap, briefly flash only the keys that existed
  // before and changed. A key that turns up for the first time (a new game or
  // filter) never flashes, so navigation stays quiet.
  const liveFlashClass = "live-flash";
  const liveSnapshotTTLMs = 10 * 1000;
  let liveSwapSnapshots: LiveSwapSnapshot[] = [];

  function snapshotLiveValues(root: Element | Document | null | undefined): Map<string, string> | null {
    const values = new Map<string, string>();
    if (!root || !root.querySelectorAll) {
      return values;
    }

    for (const element of root.querySelectorAll<HTMLElement>("[data-live-key]")) {
      const key = element.getAttribute("data-live-key");
      if (key && !values.has(key)) {
        values.set(key, element.textContent.trim());
      }
    }
    return values;
  }

  function rememberLiveValues(target: Element | null): void {
    if (!target || !target.querySelectorAll) {
      return;
    }

    liveSwapSnapshots.push({
      id: target.id || "",
      at: Date.now(),
      values: snapshotLiveValues(target),
    });
  }

  function takeLiveValues(root: Element | Document | null): Map<string, string> | null {
    const now = Date.now();
    liveSwapSnapshots = liveSwapSnapshots.filter((snapshot) => now - snapshot.at < liveSnapshotTTLMs);

    const id = root instanceof Element && root.id ? root.id : "";
    for (let i = liveSwapSnapshots.length - 1; i >= 0; i -= 1) {
      if (liveSwapSnapshots[i].id === id) {
        return liveSwapSnapshots.splice(i, 1)[0].values;
      }
    }
    return null;
  }

  function liveSwapRoot(event: HtmxEvent): Element | Document {
    const detail = (event && event.detail) || {};
    const elt = detail.elt;
    if (elt && elt.nodeType === 1 && elt.isConnected) {
      return elt;
    }
    const target = detail.target;
    if (target && target.id) {
      return document.getElementById(target.id) || target;
    }
    return target || document;
  }

  function flashLiveChanges(root: Element | Document | null, before: Map<string, string> | null): void {
    if (!before || !root || !root.querySelectorAll) {
      return;
    }

    for (const element of root.querySelectorAll<HTMLElement>("[data-live-key]")) {
      const key = element.getAttribute("data-live-key");
      if (!key || !before.has(key) || before.get(key) === element.textContent.trim()) {
        continue;
      }

      element.classList.add(liveFlashClass);
      const clear = () => element.classList.remove(liveFlashClass);
      element.addEventListener("animationend", clear, { once: true });
      element.addEventListener("animationcancel", clear, { once: true });
      // A reduced-motion rule turns the animation off, so animationend may
      // never fire. Clear the class on a timer either way.
      setTimeout(clear, 1000);
    }
  }

  // Shared modal sheet lifecycle: remember what opened a sheet, move focus inside
  // when it lands, and hand focus back to the opener (or a stable fallback
  // selector when an HTMX swap replaced it) on close.
  const modalReturnFocus = new WeakMap<HTMLElement, Element>();
  const modalFallbackSelectors = new WeakMap<HTMLElement, string>();
  const modalRequestTriggers = new WeakMap<object, Element>();

  function modalTriggerFallbackSelector(trigger: Element | null): string {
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

  function modalFocusTarget(dialog: HTMLElement | null): HtmlFocusable | null {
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

  function restoreModalFocus(dialog: HTMLElement | null): void {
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

  function wireModalSheetClose(dialog: HTMLElement): void {
    if (dialog.dataset.modalSheetWired === "true") {
      return;
    }
    dialog.dataset.modalSheetWired = "true";
    dialog.addEventListener("close", () => restoreModalFocus(dialog));
  }

  function openModalSheet(dialog: HTMLElement | null, trigger: Element | null | undefined): void {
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

  function closeModalSheet(dialog: HTMLElement | null | undefined): void {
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
  function clearSheetBodyAfterClose(dialog: HTMLElement | null, clearBody: (() => void) | null): void {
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
          if (timer !== null) clearTimeout(timer);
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

      function onTransitionEnd(event: TransitionEvent) {
        if (event.target === sheet) {
          finish();
        }
      }

      sheet.addEventListener("transitionend", onTransitionEnd);
      timer = setTimeout(finish, sheetCloseFallbackMs);
      sheetCloseCleanups.set(sheet, stopWaiting);
    });
  }

  function modalRequestTrigger(event: HtmxEvent): Element | null {
    const detail = (event && event.detail) || {};
    const xhr = detail.xhr;
    if (xhr && typeof xhr === "object" && modalRequestTriggers.has(xhr)) {
      return modalRequestTriggers.get(xhr) ?? null;
    }
    return detail.elt instanceof Element ? detail.elt : null;
  }

  document.body.addEventListener("htmx:beforeRequest", (event: HtmxEvent) => {
    const detail = (event && event.detail) || {};
    const xhr = detail.xhr;
    const elt = detail.elt instanceof Element ? detail.elt : null;
    if (xhr && typeof xhr === "object" && elt) {
      modalRequestTriggers.set(xhr, elt);
    }
  });

  document.addEventListener("htmx:beforeSwap", (event: HtmxEvent) => {
    const target = (event.detail && event.detail.target) || null;
    snapshotScrollState(target);
    snapshotPickDetailOpenState(target);
    snapshotLivePanelState(target);

    if (!event.detail || event.detail.shouldSwap !== false) {
      rememberLiveValues(event.detail && event.detail.target ? event.detail.target : null);
    }

    if (event.detail?.xhr?.status === 422 && event.detail?.target?.id === "pick-tray") {
      event.detail.shouldSwap = true;
      event.detail.isError = false;
    }
  });

  // HTMX swaps in partials, so format whatever arrived and whatever was there
  // before the swap.
  document.addEventListener("htmx:afterSwap", (event: HtmxEvent) => {
    const target: Element | Document = (event.detail && event.detail.target) || document;
    const swapRoot = swappedRoot(event);
    const flashRoot = liveSwapRoot(event);
    const liveValues = takeLiveValues(flashRoot);
    formatTimes(swapRoot);
    renderLiveStatus();
    handleConfirmPulseSwap(event);
    syncPickDockPulse(swapRoot);
    observeDockReserve();

    const livePageRoot = document.querySelector("section[data-live-mode]");
    const livePanel = document.getElementById("slip-panel");
    if (livePageRoot && livePanel) {
      const pageMode = livePageRoot.getAttribute("data-live-mode");
      const panelMode = livePanel.getAttribute("data-live-mode");
      if (pageMode !== null && panelMode !== null && pageMode !== panelMode) {
        swapSlipShell(livePageRoot, panelMode);
        return;
      }
    }

    flashLiveChanges(flashRoot, liveValues);

    restoreScrollState(target instanceof Element ? target : null);
    restorePickDetailOpenState();
    restoreLivePanelState(target instanceof Element ? target : null, swapRoot);
    restoreSlipChartOverlays(document);
    restoreTrayPayoutStake(swapRoot);
    initResearchCharts(swapRoot);
    syncStripOverflow(swapRoot);

    const sheetTrigger = modalTriggerOutsideSearch(modalRequestTrigger(event));
    const targetID = target instanceof Element ? target.id : "";
    if (targetID === "leg-sheet-body") {
      openLegSheet(sheetTrigger);
      initReasoningForms(target instanceof Element ? target : null);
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

  document.addEventListener("htmx:oobAfterSwap", (event: HtmxEvent) => {
    formatTimes(swappedRoot(event));
    renderLiveStatus();
    handleConfirmPulseSwap(event);
    syncPickDockPulse(swappedRoot(event));
    observeDockReserve();
    syncStripOverflow(document);
  });

  document.addEventListener("htmx:afterSettle", () => {
    syncStripOverflow(document);
  });

  // Inline term explainers render as manual popovers in the top layer so
  // scrolling strips, transforms, and overflow-hidden cards never clip them.
  // Anchor to the summary trigger and clamp inside the viewport.
  const termTipViewportMargin = 8;
  const termTipGap = 6;
  const termRegistryURL = "/docs/terms.json";

  let termRegistryPromise: Promise<TermRegistry> | null = null;
  const termTipStacks = new WeakMap<Element, TermTipState[]>();
  const termTipAnchors = new WeakMap<Element, Element>();

  function loadTermRegistry(): Promise<TermRegistry> {
    if (!termRegistryPromise) {
      termRegistryPromise = fetch(termRegistryURL, { credentials: "same-origin" })
        .then((response) => {
          if (!response.ok) {
            throw new Error(`Could not load term explainers (${response.status}).`);
          }
          return response.json() as Promise<TermRegistry>;
        })
        .catch((error) => {
          termRegistryPromise = null;
          throw error;
        });
    }
    return termRegistryPromise;
  }

  function termTipBodyFor(details: Element | null): HTMLElement | null {
    return details ? details.querySelector("[data-term-tip-body]") : null;
  }

  function showTermTipBody(details: Element | null): void {
    const body = termTipBodyFor(details);
    if (!body || typeof body.showPopover !== "function") {
      return;
    }
    try {
      if (!body.matches(":popover-open")) {
        body.showPopover();
      }
    } catch {
      // Older browsers fall back to the fixed-position body.
    }
  }

  function hideTermTipBody(details: Element | null): void {
    const body = termTipBodyFor(details);
    if (!body || typeof body.hidePopover !== "function") {
      return;
    }
    try {
      if (body.matches(":popover-open")) {
        body.hidePopover();
      }
    } catch {
      // Older browsers keep the fixed-position body until details closes it.
    }
  }

  function termTipGlossaryLink(body: Element | null): HTMLAnchorElement | null {
    if (!body) {
      return null;
    }
    for (const child of body.children) {
      if (
        child instanceof HTMLAnchorElement &&
        !child.hasAttribute("data-term-drill") &&
        !child.hasAttribute("data-term-tip-link")
      ) {
        return child;
      }
    }
    return null;
  }

  function termCurrentPath() {
    return window.location.pathname + window.location.search;
  }

  function termHrefWithFrom(href: string): string {
    if (!href) {
      return href;
    }
    let url;
    try {
      url = new URL(href, window.location.origin);
    } catch {
      return href;
    }
    if (url.origin !== window.location.origin || (url.pathname !== "/docs" && !url.pathname.startsWith("/docs/"))) {
      return href;
    }
    if (!url.searchParams.has("from")) {
      const from = termCurrentPath();
      if (from) {
        url.searchParams.set("from", from);
      }
    }
    return `${url.pathname}${url.search}${url.hash}`;
  }

  function rewriteTermHrefs(root: Element | null): void {
    if (!root) {
      return;
    }
    for (const link of root.querySelectorAll<HTMLElement>("a[href]")) {
      const href = link.getAttribute("href") || "";
      const next = termHrefWithFrom(href);
      if (next && next !== href) {
        link.setAttribute("href", next);
      }
    }
  }

  function snapshotTermTip(details: Element): TermTipState | null {
    const body = termTipBodyFor(details);
    if (!body) {
      return null;
    }
    const title = body.querySelector("[data-term-tip-title]");
    const context = body.querySelector("[data-term-tip-context]");
    const summary = body.querySelector("[data-term-tip-summary]");
    const example = body.querySelector("[data-term-tip-example]");
    const glossary = termTipGlossaryLink(body);
    const links = Array.from(body.querySelectorAll("[data-term-tip-link]"))
      .map((link) => ({
        label: link.textContent || "",
        href: link.getAttribute("href") || "",
      }))
      .filter((link) => link.label && link.href);
    return {
      slug: details.getAttribute("data-term-tip") || "",
      title: title ? title.textContent : "",
      contextHtml: context ? context.innerHTML : null,
      summaryHtml: summary ? summary.innerHTML : "",
      exampleHtml: example ? example.innerHTML : null,
      href: glossary ? glossary.getAttribute("href") || "" : "",
      links,
    };
  }

  function termTipContextHtml(entry: TermRegistryEntry | null, contextKey: string): string | null {
    if (!entry || !contextKey || !entry.contexts) {
      return null;
    }
    return entry.contexts[contextKey] || null;
  }

  function termTipStateFromEntry(slug: string, entry: TermRegistryEntry, contextKey = ""): TermTipState {
    return {
      slug,
      title: entry.term || slug,
      contextHtml: termTipContextHtml(entry, contextKey),
      summaryHtml: entry.summaryHtml || "",
      exampleHtml: entry.exampleHtml || "",
      href: entry.href || `/docs/glossary#term-${slug}`,
      links: [],
    };
  }

  function ensureTermTipCard(details: Element): TermTipState[] | null {
    let stack = termTipStacks.get(details);
    if (!stack) {
      const root = snapshotTermTip(details);
      if (!root) {
        return null;
      }
      stack = [root];
      termTipStacks.set(details, stack);
    }
    return stack;
  }

  function renderTermTipState(details: Element, state: TermTipState | null, stack: TermTipState[]): void {
    const body = termTipBodyFor(details);
    if (!body || !state) {
      return;
    }
    const title = body.querySelector("[data-term-tip-title]");
    if (title) {
      title.textContent = state.title;
    }
    const back = body.querySelector<HTMLElement>("[data-term-tip-back]");
    if (back) {
      const parent = stack.length > 1 ? stack[stack.length - 2] : null;
      back.hidden = !parent;
      back.textContent = parent ? `\u2190 ${parent.title}` : "\u2190";
      back.setAttribute("aria-label", parent ? `Back to ${parent.title}` : "Back");
    }

    let summary = body.querySelector<HTMLElement>("[data-term-tip-summary]");
    if (!summary) {
      summary = document.createElement("span");
      summary.setAttribute("data-term-tip-summary", "");
      body.insertBefore(summary, termTipGlossaryLink(body));
    }

    let context = body.querySelector<HTMLElement>("[data-term-tip-context]");
    if (state.contextHtml) {
      if (!context) {
        context = document.createElement("span");
        context.setAttribute("data-term-tip-context", "");
        body.insertBefore(context, summary);
      }
      context.innerHTML = state.contextHtml;
      rewriteTermHrefs(context);
    } else if (context) {
      context.remove();
    }

    summary.innerHTML = state.summaryHtml;
    rewriteTermHrefs(summary);

    let example = body.querySelector<HTMLElement>("[data-term-tip-example]");
    if (state.exampleHtml) {
      if (!example) {
        example = document.createElement("span");
        example.setAttribute("data-term-tip-example", "");
        body.insertBefore(example, termTipGlossaryLink(body));
      }
      example.innerHTML = state.exampleHtml;
      rewriteTermHrefs(example);
    } else if (example) {
      example.remove();
    }

    for (const oldLink of body.querySelectorAll<HTMLElement>("[data-term-tip-link]")) {
      oldLink.remove();
    }
    const glossary = termTipGlossaryLink(body);
    if (state.links) {
      for (const item of state.links) {
        if (!item || !item.label || !item.href) {
          continue;
        }
        const link = document.createElement("a");
        link.setAttribute("data-term-tip-link", "");
        link.textContent = item.label;
        link.setAttribute("href", item.href);
        body.insertBefore(link, glossary);
      }
    }
    if (glossary && state.href) {
      glossary.setAttribute("href", termHrefWithFrom(state.href));
    }
    rewriteTermHrefs(body);
  }

  function applyTermTipVisitedGuard(details: Element, stack: TermTipState[]): void {
    const body = termTipBodyFor(details);
    if (!body) {
      return;
    }
    const visited = new Set(stack.map((item) => item.slug));
    for (const link of body.querySelectorAll<HTMLElement>("[data-term-drill]")) {
      const slug = link.getAttribute("data-term-drill") || "";
      if (!visited.has(slug)) {
        continue;
      }
      const span = document.createElement("span");
      span.textContent = link.textContent;
      link.replaceWith(span);
    }
  }

  function resetTermTipCard(details: Element | null): void {
    if (!details) {
      return;
    }
    const stack = termTipStacks.get(details);
    if (stack && stack.length > 0) {
      const root = stack[0];
      renderTermTipState(details, root, [root]);
      applyTermTipVisitedGuard(details, [root]);
    }
    termTipStacks.delete(details);
  }

  function closeTermTip(details: Element | null): void {
    if (!details) {
      return;
    }
    const hadFocus = details.contains(document.activeElement);
    const floating = details.hasAttribute("data-term-tip-floating");
    const anchor = floating ? termTipAnchors.get(details) : null;
    const detailsEl = details as HTMLDetailsElement;
    if (detailsEl.open) {
      detailsEl.open = false;
    }
    resetTermTipCard(details);
    resetTermTipBody(details);
    if (floating) {
      termTipAnchors.delete(details);
      details.remove();
    }
    if (hadFocus) {
      if (floating && anchor instanceof HTMLElement) {
        anchor.focus({ preventScroll: true });
        return;
      }
      const summary = details.querySelector<HTMLElement>("summary");
      if (summary) {
        summary.focus({ preventScroll: true });
      }
    }
  }

  function backTermTip(details: Element): void {
    const stack = termTipStacks.get(details);
    if (!stack || stack.length <= 1) {
      return;
    }
    const active = document.activeElement;
    const focusWasInCard = active instanceof Element && details.contains(active);
    stack.pop();
    const state = stack[stack.length - 1];
    renderTermTipState(details, state, stack);
    applyTermTipVisitedGuard(details, stack);
    positionTermTipBody(details);
    if (focusWasInCard) {
      const current = document.activeElement;
      const focusLost =
        !(current instanceof Element) ||
        !details.contains(current) ||
        (current instanceof HTMLElement && current.hidden);
      if (focusLost) {
        const title = details.querySelector("[data-term-tip-title]");
        if (title instanceof HTMLElement) {
          title.setAttribute("tabindex", "-1");
          title.focus();
        }
      }
    }
  }

  async function drillTermTip(details: Element, link: Element): Promise<void> {
    const slug = link.getAttribute("data-term-drill") || "";
    if (!slug || slug === details.getAttribute("data-term-tip")) {
      return;
    }
    const stack = ensureTermTipCard(details);
    if (!stack || stack.some((item) => item.slug === slug)) {
      return;
    }
    const href = termHrefWithFrom(link.getAttribute("href") || "");
    let registry;
    try {
      registry = await loadTermRegistry();
    } catch {
      if (href) {
        window.location.assign(href);
      }
      return;
    }
    const entry = registry ? registry[slug] : null;
    if (!entry) {
      if (href) {
        window.location.assign(href);
      }
      return;
    }
    const currentStack = termTipStacks.get(details);
    if (!details.isConnected || !(details as HTMLDetailsElement).open || currentStack !== stack) {
      return;
    }
    if (currentStack.some((item) => item.slug === slug)) {
      return;
    }
    const state = termTipStateFromEntry(slug, entry);
    currentStack.push(state);
    const active = document.activeElement;
    const focusWasInCard = active instanceof Element && details.contains(active);
    renderTermTipState(details, state, currentStack);
    applyTermTipVisitedGuard(details, currentStack);
    positionTermTipBody(details);
    if (focusWasInCard && !details.contains(document.activeElement)) {
      const backButton = details.querySelector("[data-term-tip-back]");
      if (backButton instanceof HTMLElement && !backButton.hidden) {
        backButton.focus();
      } else {
        const title = details.querySelector("[data-term-tip-title]");
        if (title instanceof HTMLElement) {
          title.setAttribute("tabindex", "-1");
          title.focus();
        }
      }
    }
  }

  function createStandaloneTermTip(slug: string, entry: TermRegistryEntry, anchor: Element): HTMLDetailsElement {
    const details = document.createElement("details");
    details.setAttribute("data-term-tip", slug);
    details.setAttribute("data-term-tip-floating", "");
    details.innerHTML = `<summary hidden></summary><span data-term-tip-body popover="manual"><span data-term-tip-header><button type="button" data-term-tip-back data-track="term-back" aria-label="Back" hidden>&larr;</button><span data-term-tip-title></span><button type="button" data-term-tip-close data-track="term-close" aria-label="Close">&times;</button></span><span data-term-tip-summary></span><span data-term-tip-example></span><a href="">Full glossary &rarr;</a></span>`;
    const body = termTipBodyFor(details);
    const title = details.querySelector("[data-term-tip-title]");
    if (title) {
      title.textContent = entry.term || slug;
    }
    const summary = details.querySelector("[data-term-tip-summary]");
    if (summary) {
      summary.innerHTML = entry.summaryHtml || "";
    }
    const example = details.querySelector("[data-term-tip-example]");
    if (example) {
      if (entry.exampleHtml) {
        example.innerHTML = entry.exampleHtml;
      } else {
        example.remove();
      }
    }
    const glossary = termTipGlossaryLink(body);
    if (glossary) {
      glossary.setAttribute("href", entry.href || `/docs/glossary#term-${slug}`);
    }
    termTipAnchors.set(details, anchor);
    return details;
  }

  async function openStandaloneTermTip(link: Element): Promise<void> {
    const slug = link.getAttribute("data-term-drill") || "";
    const href = termHrefWithFrom(link.getAttribute("href") || "");
    const contextKey = link.getAttribute("data-term-drill-context") || "";
    const extraLabel = link.getAttribute("data-term-drill-link") || "";
    const extraHref = link.getAttribute("data-term-drill-href") || "";
    if (!slug) {
      if (href) {
        window.location.assign(href);
      }
      return;
    }
    let registry;
    try {
      registry = await loadTermRegistry();
    } catch {
      if (href) {
        window.location.assign(href);
      }
      return;
    }
    const entry = registry ? registry[slug] : null;
    if (!entry) {
      if (href) {
        window.location.assign(href);
      }
      return;
    }
    if (!link.isConnected) {
      return;
    }
    for (const other of document.querySelectorAll<HTMLElement>("details[data-term-tip][open]")) {
      closeTermTip(other);
    }
    const details = createStandaloneTermTip(slug, entry, link);
    const root = termTipStateFromEntry(slug, entry, contextKey);
    if (extraLabel && extraHref) {
      root.links = [{ label: extraLabel, href: extraHref }];
    }
    const stack = [root];
    termTipStacks.set(details, stack);
    document.body.appendChild(details);
    details.open = true;
    renderTermTipState(details, root, stack);
    applyTermTipVisitedGuard(details, stack);
    showTermTipBody(details);
    positionTermTipBody(details);
  }

  function positionTermTipBody(details: Element | null): void {
    const summary = details ? details.querySelector<Element>("summary") : null;
    const body = details ? details.querySelector<HTMLElement>("[data-term-tip-body]") : null;
    const anchor = details ? termTipAnchors.get(details) || summary : null;
    if (!anchor || !body) {
      return;
    }
    const triggerRect = anchor.getBoundingClientRect();
    const popWidth = body.offsetWidth;
    const popHeight = body.offsetHeight;
    if (!popWidth) {
      return;
    }
    const minLeft = termTipViewportMargin;
    const maxLeft = Math.max(minLeft, window.innerWidth - popWidth - termTipViewportMargin);
    const left = Math.min(Math.max(triggerRect.left, minLeft), maxLeft);

    const spaceBelow = window.innerHeight - triggerRect.bottom - termTipGap - termTipViewportMargin;
    const spaceAbove = triggerRect.top - termTipGap - termTipViewportMargin;
    let top = triggerRect.bottom + termTipGap;
    if (popHeight > spaceBelow && spaceAbove > spaceBelow) {
      top = Math.max(termTipViewportMargin, triggerRect.top - popHeight - termTipGap);
    } else {
      top = Math.min(top, Math.max(termTipViewportMargin, window.innerHeight - popHeight - termTipViewportMargin));
    }

    body.style.left = `${Math.round(left)}px`;
    body.style.top = `${Math.round(top)}px`;
  }

  function resetTermTipBody(details: Element | null): void {
    hideTermTipBody(details);
    const body = details ? details.querySelector<HTMLElement>("[data-term-tip-body]") : null;
    if (body) {
      body.style.left = "";
      body.style.top = "";
    }
  }

  function clampOpenTermTips() {
    for (const details of document.querySelectorAll<HTMLElement>("details[data-term-tip][open]")) {
      positionTermTipBody(details);
    }
  }

  // <details> toggle events do not bubble, so listen in capture phase and
  // re-measure any strip that just gained layout inside a disclosure.
  document.addEventListener(
    "toggle",
    (event) => {
      if (event.target instanceof HTMLDetailsElement) {
        syncStripOverflow(event.target);
        if (event.target.matches("details[data-term-tip]")) {
          if (event.target.open) {
            for (const other of document.querySelectorAll<HTMLElement>("details[data-term-tip][open]")) {
              if (other !== event.target) {
                closeTermTip(other);
              }
            }
            const stack = ensureTermTipCard(event.target);
            if (stack) {
              renderTermTipState(event.target, stack[0], stack);
              applyTermTipVisitedGuard(event.target, stack);
            }
            showTermTipBody(event.target);
            positionTermTipBody(event.target);
          } else {
            resetTermTipCard(event.target);
            resetTermTipBody(event.target);
            if (event.target.matches("[data-term-tip-floating]")) {
              termTipAnchors.delete(event.target);
              event.target.remove();
            }
          }
        }
      }
    },
    true,
  );

  document.addEventListener("click", (event) => {
    const target = event.target;
    if (!(target instanceof Element)) {
      return;
    }
    for (const tip of document.querySelectorAll<HTMLElement>("details[data-term-tip][open]")) {
      if (!tip.contains(target)) {
        closeTermTip(tip);
      }
    }
    const details = target.closest("details[data-term-tip]");
    const drill = target.closest("[data-term-drill]");
    if (!details) {
      if (!drill) {
        return;
      }
      if (
        drill.parentElement &&
        drill.parentElement.closest("button, a[href], summary, label, input, select, textarea, details[data-term-tip]")
      ) {
        event.preventDefault();
        return;
      }
      if (event.metaKey || event.ctrlKey || event.shiftKey || event.altKey || event.button !== 0) {
        return;
      }
      event.preventDefault();
      void openStandaloneTermTip(drill);
      return;
    }
    if (target.closest("[data-term-tip-close]")) {
      event.preventDefault();
      closeTermTip(details);
      return;
    }
    const back = target.closest("[data-term-tip-back]");
    if (back) {
      event.preventDefault();
      backTermTip(details);
      return;
    }
    if (!drill || !details.contains(drill)) {
      return;
    }
    if (event.metaKey || event.ctrlKey || event.shiftKey || event.altKey || event.button !== 0) {
      return;
    }
    event.preventDefault();
    void drillTermTip(details, drill);
  });

  function closeOffscreenTermTips() {
    for (const details of document.querySelectorAll<HTMLElement>("details[data-term-tip][open]")) {
      const anchor = termTipAnchors.get(details) || details.querySelector("summary");
      if (!anchor) {
        continue;
      }
      const rect = anchor.getBoundingClientRect();
      if (rect.bottom < 0 || rect.top > window.innerHeight) {
        closeTermTip(details);
      }
    }
  }

  // A swap can remove the trigger a floating card is anchored to, so close the
  // card before the DOM changes instead of leaving it pointing at a stale link.
  document.addEventListener("htmx:beforeSwap", () => {
    for (const tip of document.querySelectorAll<HTMLElement>("details[data-term-tip][data-term-tip-floating]")) {
      closeTermTip(tip);
    }
  });

  window.addEventListener(
    "scroll",
    () => {
      clampOpenTermTips();
      closeOffscreenTermTips();
    },
    { passive: true, capture: true },
  );
  document.addEventListener("keydown", (event) => {
    if (event.key === "Escape") {
      for (const popover of document.querySelectorAll<HTMLDetailsElement>("details[data-help-popover][open]")) {
        popover.open = false;
      }
      for (const tip of document.querySelectorAll<HTMLElement>("details[data-term-tip][open]")) {
        closeTermTip(tip);
      }
    }
  });

  // Edge-fade cues belong only on strips that actually overflow. Mark each strip
  // when its content is wider than its box so non-scrolling strips stay crisp.
  function syncStripOverflow(root: Element | Document | null): void {
    const strips: HTMLElement[] = [];
    if (root instanceof Element && root.matches(".ui-strip")) {
      strips.push(root as HTMLElement);
    }
    if (root && typeof root.querySelectorAll === "function") {
      strips.push(...root.querySelectorAll<HTMLElement>(".ui-strip"));
    }
    for (const strip of strips) {
      if (strip.clientWidth > 0 && strip.scrollWidth > strip.clientWidth + 1) {
        strip.setAttribute("data-strip-scrollable", "");
        revealActiveStripItem(strip);
      } else {
        strip.removeAttribute("data-strip-scrollable");
      }
    }
  }

  // Keep the selected chip visible inside a horizontal strip without moving its
  // first item out of view when it is already on screen.
  function revealActiveStripItem(strip: HTMLElement): void {
    const active = strip.querySelector('[aria-current="true"], [aria-selected="true"], .is-active');
    if (!active) {
      return;
    }
    const stripRect = strip.getBoundingClientRect();
    const activeRect = active.getBoundingClientRect();
    if (activeRect.left >= stripRect.left && activeRect.right <= stripRect.right) {
      return;
    }
    const delta = activeRect.left + activeRect.width / 2 - (stripRect.left + stripRect.width / 2);
    strip.scrollLeft += delta;
  }

  // Reserve room for the fixed phone dock on pick pages. The bar grows with its
  // tile rows, so measure the rendered bar instead of trusting one fixed height;
  // #content reads --dock-reserve and carries a two-row fallback until this runs.
  let dockReserveObserver: ResizeObserver | null = null;
  let observedDockBar: Element | null = null;
  let observedDockTabBar: Element | null = null;

  function measureDockReserve() {
    const dock = document.querySelector(".ui-pick-dock");
    if (!dock) {
      document.documentElement.style.removeProperty("--dock-reserve");
      return;
    }
    const bar = dock.querySelector(".ui-dock-bar") || dock;
    const barHeight = bar.getBoundingClientRect().height;
    if (!(barHeight > 0)) {
      return;
    }
    const tabBar = document.querySelector("nav.ui-tab-bar");
    const tabHeight = tabBar ? tabBar.getBoundingClientRect().height : 0;
    const rootFontSize = Number.parseFloat(getComputedStyle(document.documentElement).fontSize) || 16;
    document.documentElement.style.setProperty(
      "--dock-reserve",
      `${Math.ceil(barHeight + tabHeight + rootFontSize)}px`,
    );
  }

  function observeDockReserve() {
    if (!dockReserveObserver && typeof ResizeObserver !== "undefined") {
      dockReserveObserver = new ResizeObserver(measureDockReserve);
    }
    const dock = document.querySelector(".ui-pick-dock");
    const bar = dock ? dock.querySelector(".ui-dock-bar") || dock : null;
    const tabBar = document.querySelector("nav.ui-tab-bar");
    if (dockReserveObserver && bar !== observedDockBar) {
      if (observedDockBar) {
        dockReserveObserver.unobserve(observedDockBar);
      }
      observedDockBar = bar;
      if (bar) {
        dockReserveObserver.observe(bar);
      }
    }
    if (dockReserveObserver && tabBar !== observedDockTabBar) {
      if (observedDockTabBar) {
        dockReserveObserver.unobserve(observedDockTabBar);
      }
      observedDockTabBar = tabBar;
      if (tabBar) {
        dockReserveObserver.observe(tabBar);
      }
    }
    measureDockReserve();
  }

  window.addEventListener("resize", () => {
    syncStripOverflow(document);
    clampOpenTermTips();
    observeDockReserve();
  });

  // Interaction feedback state lives above the ready-state bootstrap so the
  // initial syncPickDockPulse(document) call can read it without hitting the
  // temporal dead zone.
  const confirmPulseClass = "ui-confirm-pulse";
  const confirmPulseClearMs = 600;
  const confirmPulseTimers = new WeakMap<Element, ReturnType<typeof setTimeout>>();
  let lastDockPickedCount: number | null = null;
  const tapPendingClass = "ui-tap-pending";
  const pendingTapRequests = new WeakMap<object, PendingTapEntry>();

  if (document.readyState === "loading") {
    document.addEventListener("DOMContentLoaded", () => {
      formatTimes(document);
      restoreTrayPayoutStake(document);
      initResearchCharts(document);
      applyLiveFilterAlive(document.getElementById("live-panel"));
      syncStripOverflow(document);
      syncPickDockPulse(document);
      observeDockReserve();
    });
  } else {
    formatTimes(document);
    restoreTrayPayoutStake(document);
    initResearchCharts(document);
    applyLiveFilterAlive(document.getElementById("live-panel"));
    syncStripOverflow(document);
    syncPickDockPulse(document);
    observeDockReserve();
  }

  // The service worker carries install support and push notifications. It has no
  // fetch handler, so page loads still come straight from the server. A browser
  // without workers, or one that refuses registration, leaves the app working.
  if ("serviceWorker" in navigator) {
    window.addEventListener("load", () => {
      navigator.serviceWorker.register("/sw.js").catch(() => {});
    });
  }

  // Push notifications. The profile card reads the browser's own state, because a
  // subscription belongs to one device, not to the account. The server only
  // stores endpoints and sends to them.
  const pushSupported =
    window.isSecureContext && "serviceWorker" in navigator && "Notification" in window && "PushManager" in window;
  const pushIsIOS =
    /iPad|iPhone|iPod/.test(navigator.userAgent) || (navigator.platform === "MacIntel" && navigator.maxTouchPoints > 1);

  function pushIsStandalone() {
    return window.navigator.standalone === true || window.matchMedia("(display-mode: standalone)").matches;
  }

  // pushKeyBytes turns the base64url VAPID key into the byte array subscribe
  // wants.
  function pushKeyBytes(value: string): Uint8Array<ArrayBuffer> {
    const padding = "=".repeat((4 - (value.length % 4)) % 4);
    const base64 = (value + padding).replace(/-/g, "+").replace(/_/g, "/");
    const raw = atob(base64);
    return Uint8Array.from(raw, (character) => character.charCodeAt(0));
  }

  // pushFetch calls a push route with the header CSRF needs. An expired session
  // comes back as HX-Redirect, so the card sends the browser to sign-in instead
  // of showing a state the server never accepted.
  async function pushFetch(method: string, path: string, payload?: unknown): Promise<Response> {
    const response = await fetch(path, {
      method,
      credentials: "same-origin",
      headers: { "HX-Request": "true", "Content-Type": "application/json" },
      body: payload === undefined ? undefined : JSON.stringify(payload),
    });

    const redirect = response.headers.get("HX-Redirect");
    if (redirect) {
      window.location.assign(redirect);
      throw new Error("redirected to sign-in");
    }
    if (!response.ok) {
      const message = (await response.text()).trim();
      throw new Error(message || "That didn't work.");
    }
    return response;
  }

  function errorMessage(error: unknown): string {
    return error instanceof Error ? error.message : String(error);
  }

  function pushRedirected(error: unknown): boolean {
    return (
      String(error && typeof error === "object" && "message" in error ? error.message : undefined) ===
      "redirected to sign-in"
    );
  }

  // pushRegistration waits for the worker this page registered on load, with a
  // timeout so a browser that refuses workers does not leave the card checking
  // forever.
  function pushRegistration(): Promise<ServiceWorkerRegistration> {
    return Promise.race([
      navigator.serviceWorker.ready,
      new Promise<ServiceWorkerRegistration>((_, reject) => {
        setTimeout(() => reject(new Error("The service worker did not start.")), 5000);
      }),
    ]);
  }

  function bindPushCard(card: HTMLElement): void {
    const publicKey = card.dataset.publicKey || "";
    const stateText = card.querySelector("[data-push-state]");
    const installHint = card.querySelector<HTMLElement>("[data-push-install-hint]");
    const deniedHint = card.querySelector<HTMLElement>("[data-push-denied-hint]");
    const onButton = card.querySelector<HTMLButtonElement>("[data-push-on]");
    const offButton = card.querySelector<HTMLButtonElement>("[data-push-off]");
    const testButton = card.querySelector<HTMLButtonElement>("[data-push-test]");

    const show = (element: HTMLElement | null, visible: boolean) => {
      if (element) {
        element.hidden = !visible;
      }
    };
    const setState = (text: string) => {
      if (stateText) {
        stateText.textContent = text;
      }
    };
    const setBusy = (busy: boolean) => {
      for (const button of [onButton, offButton, testButton]) {
        if (button) {
          button.disabled = busy;
        }
      }
    };

    card.hidden = false;

    if (!pushSupported) {
      const needsInstall = pushIsIOS && !pushIsStandalone();
      setState(
        needsInstall ? "Install the app to turn on notifications." : "This browser doesn't support notifications.",
      );
      show(installHint, needsInstall);
      show(deniedHint, false);
      show(onButton, false);
      show(offButton, false);
      show(testButton, false);
      return;
    }

    async function refresh() {
      try {
        const registration = await pushRegistration();
        const subscription = await registration.pushManager.getSubscription();
        const denied = Notification.permission === "denied";
        const on = subscription !== null;

        // Denied hides the switch that would ask again, but a subscription made
        // before the block can still be turned off.
        show(deniedHint, denied);
        show(installHint, false);
        show(onButton, !on && !denied);
        show(offButton, on);
        show(testButton, on);

        if (denied) {
          setState("Blocked for this device.");
        } else if (on) {
          setState("On for this device.");
        } else {
          setState("Off for this device.");
        }
      } catch {
        setState("Couldn't check this device. Reload and try again.");
        show(onButton, false);
        show(offButton, false);
        show(testButton, false);
      }
    }

    if (onButton) {
      // eslint-disable-next-line @typescript-eslint/no-misused-promises -- async handler catches its own errors
      onButton.addEventListener("click", async () => {
        setBusy(true);
        try {
          // The permission prompt only works inside the tap, so it comes before
          // any other await.
          const permission = await Notification.requestPermission();
          if (permission !== "granted") {
            await refresh();
            return;
          }

          const registration = await pushRegistration();
          let subscription = await registration.pushManager.getSubscription();
          let created = false;
          if (!subscription) {
            subscription = await registration.pushManager.subscribe({
              userVisibleOnly: true,
              applicationServerKey: pushKeyBytes(publicKey),
            });
            created = true;
          }

          try {
            await pushFetch("POST", "/push/subscription", subscription.toJSON());
          } catch (error) {
            // The server never stored this device, so drop the browser's copy
            // rather than let the card show On with nothing behind it.
            if (created) {
              await subscription.unsubscribe().catch(() => {});
            }
            throw error;
          }

          await refresh();
          showToast("Notifications are on for this device.", "success");
        } catch (error) {
          if (!pushRedirected(error)) {
            showToast(errorMessage(error));
          }
          await refresh();
        } finally {
          setBusy(false);
        }
      });
    }

    if (offButton) {
      // eslint-disable-next-line @typescript-eslint/no-misused-promises -- async handler catches its own errors
      offButton.addEventListener("click", async () => {
        setBusy(true);
        try {
          const registration = await pushRegistration();
          const subscription = await registration.pushManager.getSubscription();
          if (subscription) {
            const endpoint = subscription.endpoint;
            await subscription.unsubscribe();
            await pushFetch("DELETE", "/push/subscription", { endpoint });
          }
          await refresh();
          showToast("Notifications are off for this device.", "success");
        } catch (error) {
          if (!pushRedirected(error)) {
            showToast(errorMessage(error));
          }
          await refresh();
        } finally {
          setBusy(false);
        }
      });
    }

    if (testButton) {
      // eslint-disable-next-line @typescript-eslint/no-misused-promises -- async handler catches its own errors
      testButton.addEventListener("click", async () => {
        setBusy(true);
        try {
          await pushFetch("POST", "/push/test");
          showToast("Sent. Check this device.", "success");
        } catch (error) {
          if (!pushRedirected(error)) {
            showToast(errorMessage(error));
          }
        } finally {
          setBusy(false);
        }
      });
    }

    void refresh();
  }

  // Signing out on a shared phone must stop the next person's slips from landing
  // on it. The browser drops its subscription first, then the plain form posts.
  function bindLogoutForm(form: HTMLFormElement): void {
    // eslint-disable-next-line @typescript-eslint/no-misused-promises -- async handler catches its own errors
    form.addEventListener("submit", async (event) => {
      if (form.dataset.signingOut === "true") {
        return;
      }
      event.preventDefault();
      form.dataset.signingOut = "true";

      try {
        if (pushSupported) {
          const registration = await navigator.serviceWorker.getRegistration();
          const subscription = registration ? await registration.pushManager.getSubscription() : null;
          if (subscription) {
            const endpoint = subscription.endpoint;
            await subscription.unsubscribe();
            await pushFetch("DELETE", "/push/subscription", { endpoint });
          }
        }
        try {
          sessionStorage.removeItem(pushSyncedSessionKey);
        } catch {
          // Ignore storage errors on sign-out.
        }
      } catch {
        // Sign-out never waits on the push service or the network.
      }

      // The response to this post clears the session before pagehide fires, so
      // send the sign-out tap and this screen's time while still signed in.
      flushEngagement();
      form.submit();
    });
  }

  const pushPromptDismissKey = "pc_push_prompt_dismissed_until";
  const pushPromptDismissWindowMs = 7 * 24 * 60 * 60 * 1000;
  const pushSyncedSessionKey = "pc_push_synced";

  function isPushPromptDismissed() {
    try {
      const raw = localStorage.getItem(pushPromptDismissKey);
      if (!raw) {
        return false;
      }
      const until = Number(raw);
      return Number.isFinite(until) && Date.now() < until;
    } catch {
      return false;
    }
  }

  function dismissPushPrompt() {
    try {
      localStorage.setItem(pushPromptDismissKey, String(Date.now() + pushPromptDismissWindowMs));
    } catch {
      // Ignore storage errors in restricted contexts.
    }
  }

  async function resyncPushSubscription(subscription: PushSubscription): Promise<void> {
    try {
      if (sessionStorage.getItem(pushSyncedSessionKey) === "1") {
        return;
      }
    } catch {
      return;
    }

    try {
      await pushFetch("POST", "/push/subscription", subscription.toJSON());
      try {
        sessionStorage.setItem(pushSyncedSessionKey, "1");
      } catch {
        // Ignore storage errors.
      }
    } catch {
      // Silent background resync; the next session will retry.
    }
  }

  function bindPushPrompt(prompt: PushPromptElement): void {
    const publicKey = prompt.dataset.publicKey || "";
    const copy = prompt.querySelector<HTMLElement>("[data-push-prompt-copy]");
    const iosHint = prompt.querySelector<HTMLElement>("[data-push-prompt-ios]");
    const onButton = prompt.querySelector<HTMLButtonElement>("[data-push-prompt-on]");
    const dismissButton = prompt.querySelector<HTMLButtonElement>("[data-push-prompt-dismiss]");

    const setBusy = (busy: boolean) => {
      for (const button of [onButton, dismissButton]) {
        if (button) {
          button.disabled = busy;
        }
      }
    };

    if (dismissButton) {
      dismissButton.addEventListener("click", () => {
        dismissPushPrompt();
        prompt.hidden = true;
      });
    }

    if (onButton) {
      // eslint-disable-next-line @typescript-eslint/no-misused-promises -- async handler catches its own errors
      onButton.addEventListener("click", async () => {
        setBusy(true);
        try {
          // The permission prompt only works inside the tap, so it comes before
          // any other await.
          const permission = await Notification.requestPermission();
          if (permission !== "granted") {
            prompt.hidden = true;
            return;
          }

          const registration = await pushRegistration();
          let subscription = await registration.pushManager.getSubscription();
          let created = false;
          if (!subscription) {
            subscription = await registration.pushManager.subscribe({
              userVisibleOnly: true,
              applicationServerKey: pushKeyBytes(publicKey),
            });
            created = true;
          }

          try {
            await pushFetch("POST", "/push/subscription", subscription.toJSON());
          } catch (error) {
            if (created) {
              await subscription.unsubscribe().catch(() => {});
            }
            throw error;
          }

          try {
            sessionStorage.setItem(pushSyncedSessionKey, "1");
          } catch {
            // Ignore storage errors.
          }
          prompt.hidden = true;
          showToast("Notifications are on for this device.", "success");
        } catch (error) {
          if (!pushRedirected(error)) {
            showToast(errorMessage(error));
          }
        } finally {
          setBusy(false);
        }
      });
    }

    async function refreshPrompt() {
      const suppressPrompt = Boolean(document.querySelector("[data-push-card]") || isPushPromptDismissed());
      if (!publicKey) {
        prompt.hidden = true;
        return;
      }

      if (!pushSupported) {
        if (!suppressPrompt && pushIsIOS && !pushIsStandalone()) {
          if (copy) {
            copy.hidden = true;
          }
          if (iosHint) {
            iosHint.hidden = false;
          }
          if (onButton) {
            onButton.hidden = true;
          }
          prompt.hidden = false;
        } else {
          prompt.hidden = true;
        }
        return;
      }

      if (Notification.permission === "denied") {
        prompt.hidden = true;
        return;
      }

      try {
        const registration = await pushRegistration();
        const subscription = await registration.pushManager.getSubscription();
        if (subscription && Notification.permission === "granted") {
          prompt.hidden = true;
          await resyncPushSubscription(subscription);
          return;
        }
        if (suppressPrompt || subscription) {
          prompt.hidden = true;
          return;
        }
        if (copy) {
          copy.hidden = false;
        }
        if (iosHint) {
          iosHint.hidden = true;
        }
        if (onButton) {
          onButton.hidden = false;
        }
        prompt.hidden = false;
      } catch {
        prompt.hidden = true;
      }
    }

    prompt._refreshPushPrompt = refreshPrompt;
  }

  function initPushPrompt() {
    const prompt = document.querySelector<PushPromptElement>("[data-push-prompt]");
    if (!prompt) {
      return;
    }
    if (prompt.dataset.pushReady !== "true") {
      prompt.dataset.pushReady = "true";
      bindPushPrompt(prompt);
    }
    if (typeof prompt._refreshPushPrompt === "function") {
      void prompt._refreshPushPrompt();
    }
  }

  function initPush(root: Element | Document | null): void {
    if (!root) {
      return;
    }

    const cards: HTMLElement[] = [];
    if (root instanceof Element && root.matches("[data-push-card]")) {
      cards.push(root as HTMLElement);
    }
    if (root.querySelectorAll) {
      cards.push(...root.querySelectorAll<HTMLElement>("[data-push-card]"));
    }
    for (const card of cards) {
      if (card.dataset.pushReady === "true") {
        continue;
      }
      card.dataset.pushReady = "true";
      bindPushCard(card);
    }

    initPushPrompt();

    const forms: HTMLFormElement[] = [];
    if (root instanceof Element && root.matches("[data-logout-form]")) {
      forms.push(root as HTMLFormElement);
    }
    if (root.querySelectorAll) {
      forms.push(...root.querySelectorAll<HTMLFormElement>("[data-logout-form]"));
    }
    for (const form of forms) {
      if (form.dataset.pushReady === "true") {
        continue;
      }
      form.dataset.pushReady = "true";
      bindLogoutForm(form);
    }
  }

  if (document.readyState === "loading") {
    document.addEventListener("DOMContentLoaded", () => initPush(document));
  } else {
    initPush(document);
  }

  document.addEventListener("htmx:afterSwap", (event: HtmxEvent) => {
    initPush((event.detail && event.detail.target) || document);
  });

  // Image load errors do not bubble, so listen in capture phase to hide any
  // failed team logo or player portrait and reveal its sibling fallback badge.
  document.addEventListener(
    "error",
    (event) => {
      const img = event.target;
      if (!(img instanceof HTMLImageElement) || !img.matches("img[data-fallback-img]")) {
        return;
      }
      img.classList.add("hidden");
      const wrapper = img.closest("[data-media]");
      if (!wrapper) {
        return;
      }
      const badge = wrapper.querySelector("[data-fallback-badge]");
      if (badge) {
        badge.classList.remove("hidden");
        badge.classList.add("flex");
      }
    },
    true,
  );

  // Copies text with the clipboard API, falling back to a hidden textarea for
  // browsers that refuse it.
  async function copyText(text: string): Promise<boolean> {
    try {
      await navigator.clipboard.writeText(text);
      return true;
    } catch {
      const area = document.createElement("textarea");
      area.value = text;
      area.setAttribute("readonly", "");
      area.className = "sr-only";
      document.body.append(area);
      area.select();
      let copied: boolean;
      try {
        copied = document.execCommand("copy");
      } catch {
        copied = false;
      }
      area.remove();
      return copied;
    }
  }

  // Copies an invite link from its read-only input, then briefly says so.
  async function copyInvite(button: Element): Promise<void> {
    const selector = button.getAttribute("data-copy-target");
    const source = selector ? document.querySelector<HTMLInputElement>(selector) : null;
    if (!source) {
      return;
    }

    if (!(await copyText(source.value))) {
      return;
    }

    sayCopied(button);
  }

  // Flips a button's label to "Copied" for a moment, then puts it back.
  function sayCopied(button: Element, label = "Copied"): void {
    const original = button.textContent;
    button.textContent = label;
    setTimeout(() => {
      button.textContent = original;
    }, 1500);
  }

  // A nudge shares a short message with the person the slip waits on. The message
  // reads in the sender's zone and carries an absolute link, so the server sends
  // only its parts.
  function nudgeMessage(button: Element): string {
    const slip = button.getAttribute("data-nudge-slip") || "our slip";
    let message = `Waiting on you for ${slip}.`;

    const close = button.getAttribute("data-nudge-close");
    if (close) {
      const when = new Date(close);
      if (!Number.isNaN(when.getTime())) {
        message += ` Picks close ${localTimeFormat.format(when)}.`;
      }
    }

    const path = button.getAttribute("data-nudge-path") || "";
    return `${message} ${new URL(path, window.location.origin).href}`;
  }

  // Opens the share sheet when the browser has one, otherwise copies the nudge.
  async function shareNudge(button: Element): Promise<void> {
    const message = nudgeMessage(button);

    if (navigator.share) {
      try {
        await navigator.share({ text: message });
      } catch {
        // Dismissing the share sheet is not a failure worth a second prompt.
      }
      return;
    }

    if (await copyText(message)) {
      sayCopied(button, "Nudge copied");
    }
  }

  // Closes the top bar's group sheet when a tap lands outside it.
  function closeGroupSwitcher(event: Event): void {
    for (const switcher of document.querySelectorAll<HTMLDetailsElement>("details[data-group-switcher][open]")) {
      if (!switcher.contains(event.target as Node | null)) {
        switcher.open = false;
      }
    }
  }

  // Closes an open help popover when a tap lands outside it, so two popovers
  // never stack awkwardly on a phone. Term tips close in their own document
  // listener so early-return controls cannot leave one open.
  function closeHelpPopovers(event: Event): void {
    for (const popover of document.querySelectorAll<HTMLDetailsElement>("details[data-help-popover][open]")) {
      if (!popover.contains(event.target as Node | null)) {
        popover.open = false;
      }
    }
  }

  // Theme selection and pc_theme cookie persistence.
  const themeCatalog = [
    { id: "paper-turf", label: "Paper & Turf", shortLabel: "Paper", colorScheme: "dark", themeColor: "#0f1e16" },
    { id: "redzone", label: "RedZone", shortLabel: "RedZone", colorScheme: "dark", themeColor: "#090a0c" },
    { id: "almanac", label: "90s Almanac", shortLabel: "Almanac", colorScheme: "light", themeColor: "#fff8e7" },
  ];

  // Holiday themes are shown only while their window is open. The profile page
  // puts the active holiday's key and theme ID on the theme picker.
  const holidayThemeCatalog = [
    {
      id: "thanksgiving",
      label: "Thanksgiving",
      shortLabel: "Thanksgiving",
      colorScheme: "dark",
      themeColor: "#2a150c",
    },
    { id: "christmas", label: "Christmas", shortLabel: "Christmas", colorScheme: "dark", themeColor: "#7f1d1d" },
  ];

  const themeCookie = "pc_theme";
  const themeCookieMaxAgeSeconds = 31536000;
  const holidayOffCookie = "pc_holiday_off";
  const holidayOffMaxAgeSeconds = 30 * 24 * 60 * 60;

  function cookieFlags(maxAgeSeconds: number): string {
    let flags = `; Path=/; Max-Age=${maxAgeSeconds}; SameSite=Lax`;
    if (window.location.protocol === "https:") {
      flags += "; Secure";
    }
    return flags;
  }

  function setCookie(name: string, value: string, maxAgeSeconds: number): void {
    document.cookie = `${name}=${encodeURIComponent(value)}${cookieFlags(maxAgeSeconds)}`;
  }

  function clearCookie(name: string): void {
    document.cookie = `${name}=${cookieFlags(0)}`;
  }

  function applyTheme(theme: ThemeEntry): void {
    document.documentElement.dataset.theme = theme.id;

    const schemeMeta = document.querySelector('meta[name="color-scheme"]');
    if (schemeMeta) {
      schemeMeta.setAttribute("content", theme.colorScheme);
    }
    const colorMeta = document.querySelector('meta[name="theme-color"]');
    if (colorMeta) {
      colorMeta.setAttribute("content", theme.themeColor);
    }
  }

  function selectTheme(input: Element): void {
    const picker = input.closest("[data-theme-picker]");
    const themeID = input.getAttribute("data-theme-option") || "";
    const holidayKey = input.getAttribute("data-holiday-option") || "";
    const activeHolidayKey = picker ? picker.getAttribute("data-holiday-key") || "" : "";

    if (holidayKey) {
      const holiday = holidayThemeCatalog.find((theme) => theme.id === themeID);
      if (!holiday) {
        return;
      }
      applyTheme(holiday);
      clearCookie(holidayOffCookie);
      return;
    }

    const permanent = themeCatalog.find((theme) => theme.id === themeID);
    if (!permanent) {
      return;
    }
    applyTheme(permanent);
    setCookie(themeCookie, permanent.id, themeCookieMaxAgeSeconds);
    if (activeHolidayKey) {
      setCookie(holidayOffCookie, activeHolidayKey, holidayOffMaxAgeSeconds);
    }
  }

  document.addEventListener("change", (event) => {
    const target = event.target instanceof Element ? event.target : null;
    const themeOption = target ? target.closest("[data-theme-option]") : null;
    if (themeOption) {
      selectTheme(themeOption);
    }
  });

  document.addEventListener("click", (event) => {
    const target = event.target instanceof Element ? event.target : null;
    if (!target) {
      return;
    }
    if (target.closest("[data-live-resume]")) {
      resumeLive();
      return;
    }
    const copyButton = target.closest("[data-copy-target]");
    if (copyButton) {
      void copyInvite(copyButton);
      return;
    }
    const nudgeButton = target.closest("[data-nudge]");
    if (nudgeButton) {
      void shareNudge(nudgeButton);
      return;
    }
    if (target.closest("[data-close-leg-sheet]")) {
      closeLegSheet();
      return;
    }
    if (target.closest("[data-close-swap-sheet]")) {
      closeSwapSheet();
      return;
    }
    if (target.closest("[data-close-dock]")) {
      closeDockSheet();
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
    if (target.closest("[data-close-bet-add-dialog]")) {
      closeBetAddDialog();
      return;
    }
    if (target.closest("[data-close-wager-dialog]")) {
      closeWagerDialog();
      return;
    }
    if (target.closest("[data-close-sandbox-drawer]")) {
      closeSandboxDrawer();
      return;
    }
    const tagExplainButton = target.closest("[data-tag-explain]");
    if (tagExplainButton) {
      openTagExplainDialog(tagExplainButton);
      return;
    }
    if (target.closest("[data-close-tag-explain]")) {
      closeTagExplainDialog();
      return;
    }
    if (target.closest("[data-open-pickem-slip]")) {
      openModalSheet(document.getElementById("pickem-to-slip-dialog"), target.closest("[data-open-pickem-slip]"));
      return;
    }
    if (target.closest("[data-close-pickem-slip]")) {
      closeModalSheet(document.getElementById("pickem-to-slip-dialog"));
      return;
    }
    const gradeDrawerTrigger = target.closest("[data-grade-drawer-trigger]");
    if (gradeDrawerTrigger) {
      openGradeDrawer(gradeDrawerTrigger);
      return;
    }
    if (target.closest("[data-close-grade-drawer]")) {
      closeGradeDrawer(target.closest<HTMLElement>("dialog[data-grade-drawer]"));
      return;
    }
    const openDrawerBackdrop = target instanceof HTMLDialogElement && target.matches("dialog[data-grade-drawer]");
    if (openDrawerBackdrop) {
      closeGradeDrawer(target);
      return;
    }
    const shareOpenButton = target.closest("[data-share-open]");
    if (shareOpenButton) {
      openShareSheet(shareOpenButton);
      return;
    }
    if (target.closest("[data-close-share-sheet]")) {
      closeShareSheet();
      return;
    }
    const shareCopyButton = target.closest("[data-share-copy-link]");
    if (shareCopyButton) {
      void shareSlipLink(shareCopyButton);
      return;
    }
    const shareImageButton = target.closest("[data-share-card-image]");
    if (shareImageButton) {
      void shareSlipCardImage(shareImageButton as HTMLElement & { disabled: boolean });
      return;
    }
    if (target instanceof HTMLDialogElement && target.id === "slip-share-dialog") {
      closeShareSheet();
      return;
    }
    if (target instanceof HTMLDialogElement && target.id === "wager-dialog") {
      closeWagerDialog();
      return;
    }
    closeGroupSwitcher(event);
    closeHelpPopovers(event);
  });

  // The leg form opens in a bottom sheet. The sheet shell lives on the slip page
  // and HTMX fills its body, so open it only after the fetched form lands.
  const legSheet = document.getElementById("leg-sheet");
  const legSheetBody = document.getElementById("leg-sheet-body");

  function openLegSheet(trigger: Element | null): void {
    openModalSheet(legSheet, trigger);
  }

  function closeLegSheet() {
    closeModalSheet(legSheet);
  }

  function clearLegSheet() {
    if (legSheetBody) {
      legSheetBody.replaceChildren();
    }
  }

  if (legSheet) {
    clearSheetBodyAfterClose(legSheet, clearLegSheet);
    document.body.addEventListener("leg-saved", closeLegSheet);
  }

  function reasoningFormFor(element: Element | null): HTMLFormElement | null {
    return element && element.closest ? element.closest("[data-leg-reasoning-form]") : null;
  }

  function reasoningSelectedTier(form: HTMLFormElement): string {
    const checked = form.querySelector<HTMLInputElement>('input[name="conviction_tier"]:checked');
    return checked ? checked.value : "";
  }

  function syncReasoningChipStyles(form: HTMLFormElement): void {
    for (const label of form.querySelectorAll<HTMLElement>("[data-reasoning-chip-label]")) {
      const input = label.querySelector<HTMLInputElement>("[data-reasoning-chip]");
      const active = Boolean(input && input.checked);
      label.classList.toggle("border-accent", active);
      label.classList.toggle("bg-accent-soft", active);
      label.classList.toggle("text-ink", active);
      label.classList.toggle("border-line-strong", !active);
      label.classList.toggle("bg-surface-2", !active);
      label.classList.toggle("text-ink-muted", !active);
    }
  }

  function syncReasoningTagLimit(form: HTMLFormElement): void {
    const boxes = Array.from(form.querySelectorAll<HTMLInputElement>('input[name="reason_tags"]'));
    const limit = Number(form.dataset.reasoningMaxTags || "3");
    const checked = boxes.filter((box) => box.checked).length;
    for (const box of boxes) {
      box.disabled = !box.checked && checked >= limit;
    }
  }

  function syncReasoningCustom(form: HTMLFormElement): void {
    const custom = form.querySelector("[data-reasoning-custom]");
    if (!custom) {
      return;
    }
    const isCustom = reasoningSelectedTier(form) === "custom";
    custom.classList.toggle("hidden", !isCustom);
    const input = form.querySelector<HTMLInputElement>("[data-reasoning-est]");
    const slider = form.querySelector<HTMLInputElement>("[data-reasoning-slider]");
    const value = form.querySelector("[data-reasoning-custom-value]");
    if (!input || !slider) {
      return;
    }
    slider.value = input.value;
    if (value) {
      value.textContent = `${input.value || "0"}%`;
    }
  }

  function updateReasoningEstForTier(form: HTMLFormElement, tier: string, chip: HTMLElement): void {
    const input = form.querySelector<HTMLInputElement>("[data-reasoning-est]");
    if (!input) {
      return;
    }
    if (tier === "custom") {
      const previous = form.dataset.reasoningTier || "";
      const anchor = Number(form.dataset.reasoningAnchor || "");
      if (previous !== "custom" && Number.isFinite(anchor) && anchor >= 1 && anchor <= 99) {
        input.value = String(Math.round(anchor));
      }
    } else if (tier === "vibes") {
      input.value = "";
    } else if (chip && chip.dataset.percent) {
      input.value = chip.dataset.percent;
    }
    form.dataset.reasoningTier = tier;
  }

  function updateReasoningWarning(form: HTMLFormElement): void {
    const warning = form.querySelector("[data-reasoning-warning]");
    if (!warning) {
      return;
    }
    const anchor = Number(form.dataset.reasoningAnchor || "");
    if (!Number.isFinite(anchor) || anchor <= 0) {
      warning.classList.add("hidden");
      return;
    }
    const tier = reasoningSelectedTier(form);
    let estimate = NaN;
    if (tier === "custom") {
      const input = form.querySelector<HTMLInputElement>("[data-reasoning-est]");
      estimate = input ? Number(input.value) : NaN;
    } else if (tier && tier !== "vibes") {
      const chip = form.querySelector<HTMLInputElement>('input[name="conviction_tier"]:checked');
      estimate = chip && chip.dataset.percent ? Number(chip.dataset.percent) : NaN;
    }
    const show = Number.isFinite(estimate) && estimate > 0 && estimate < anchor;
    if (show) {
      const text = warning.querySelector("[data-reasoning-warning-text]");
      if (text) {
        text.textContent = `Heads up: you give this ${Math.round(estimate)}%. Vegas says ${Math.round(anchor)}%. You're betting against yourself.`;
      }
      warning.classList.remove("hidden");
    } else {
      warning.classList.add("hidden");
    }
  }

  function initReasoningForm(form: HTMLFormElement | null): void {
    if (!form) {
      return;
    }
    syncReasoningChipStyles(form);
    syncReasoningTagLimit(form);
    syncReasoningCustom(form);
    updateReasoningWarning(form);
  }

  function initReasoningForms(root: Element | null): void {
    if (!root) {
      return;
    }
    if (root instanceof HTMLFormElement && root.matches("[data-leg-reasoning-form]")) {
      initReasoningForm(root);
    }
    if (root.querySelectorAll) {
      for (const form of root.querySelectorAll<HTMLFormElement>("[data-leg-reasoning-form]")) {
        initReasoningForm(form);
      }
    }
  }

  document.addEventListener("change", (event) => {
    const target = event.target instanceof Element ? event.target : null;
    if (!target) {
      return;
    }
    const form = reasoningFormFor(target);
    if (!form) {
      return;
    }
    if (target.matches("[data-reasoning-chip]")) {
      updateReasoningEstForTier(form, (target as HTMLInputElement).value, target as HTMLElement);
      syncReasoningChipStyles(form);
      syncReasoningCustom(form);
      updateReasoningWarning(form);
      return;
    }
    if (target.matches("[data-reasoning-tag]")) {
      syncReasoningTagLimit(form);
    }
  });

  document.addEventListener("input", (event) => {
    const target = event.target instanceof Element ? event.target : null;
    if (!target || !target.matches("[data-reasoning-slider], [data-reasoning-est]")) {
      return;
    }
    const form = reasoningFormFor(target);
    if (!form) {
      return;
    }
    const input = form.querySelector<HTMLInputElement>("[data-reasoning-est]");
    const slider = form.querySelector<HTMLInputElement>("[data-reasoning-slider]");
    const value = form.querySelector("[data-reasoning-custom-value]");
    const targetInput = target as HTMLInputElement;
    if (target.matches("[data-reasoning-slider]") && input) {
      input.value = targetInput.value;
    } else if (target.matches("[data-reasoning-est]") && slider) {
      slider.value = targetInput.value;
    }
    if (value) {
      value.textContent = `${targetInput.value || "0"}%`;
    }
    updateReasoningWarning(form);
  });

  document.body.addEventListener("htmx:afterRequest", (event: HtmxEvent) => {
    const detail = event.detail || {};
    if (!detail.successful) {
      return;
    }
    const source = detail.elt instanceof Element ? detail.elt : event.target instanceof Element ? event.target : null;
    if (!source) {
      return;
    }
    if (source.matches("[data-leg-reasoning-form]") || source.closest("[data-leg-reasoning-form]")) {
      closeLegSheet();
    }
  });

  const swapSheet = document.getElementById("pick-swap");
  const swapSheetBody = document.getElementById("pick-swap-body");

  function openSwapSheet(trigger: Element | null): void {
    openModalSheet(swapSheet, trigger);
  }

  function closeSwapSheet() {
    closeModalSheet(swapSheet);
  }

  if (swapSheet) {
    clearSheetBodyAfterClose(swapSheet, () => {
      if (swapSheetBody) {
        swapSheetBody.replaceChildren();
      }
    });
    document.body.addEventListener("tray-updated", closeSwapSheet);
  }

  // The pick dock opens the viewer's picks in a sheet. Its body is fetched from
  // /slips/{id}/tray, and the tray inside keeps itself fresh on the same signals
  // as the dock, so a leg can be removed right there.
  const dockSheet = document.getElementById("pick-tray-sheet");
  const dockSheetBody = document.getElementById("pick-tray-body");

  function openDockSheet(trigger: Element | null): void {
    openModalSheet(dockSheet, trigger);
  }

  function closeDockSheet() {
    closeModalSheet(dockSheet);
  }

  if (dockSheet) {
    clearSheetBodyAfterClose(dockSheet, () => {
      if (dockSheetBody) {
        dockSheetBody.replaceChildren();
      }
    });
  }

  const betAddDialog = document.getElementById("bet-add-dialog");
  const betAddDialogBody = document.getElementById("bet-add-dialog-body");

  function openBetAddDialog(trigger: Element | null): void {
    openModalSheet(betAddDialog, trigger);
  }

  function closeBetAddDialog() {
    closeModalSheet(betAddDialog);
  }

  if (betAddDialog) {
    clearSheetBodyAfterClose(betAddDialog, () => {
      if (betAddDialogBody) {
        betAddDialogBody.replaceChildren();
      }
    });
    document.body.addEventListener("slip-updated", closeBetAddDialog);
  }

  // Header search. The trigger and dialog only render for signed-in people, so
  // every helper is a no-op on public pages. Opening stays behind the shared
  // modal-sheet lifecycle so focus returns to the opener and the single
  // showModal guard holds.
  const universalSearchDialog = document.getElementById("universal-search-dialog") as HTMLDialogElement | null;
  const universalSearchTrigger = document.getElementById("universal-search-trigger");
  const universalSearchInput = document.getElementById("universal-search-q") as HTMLInputElement | null;
  const universalSearchResults = document.getElementById("universal-search-results");
  const universalSearchBoostParams = ["bb", "bp", "bt", "bl", "bo", "blo", "bg"];
  let activeSearchOption: HTMLElement | null = null;

  function anyOtherDialogOpen(dialog: Element): boolean {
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

  function modalTriggerOutsideSearch(trigger: Element | null): Element | null {
    if (universalSearchDialog && trigger instanceof Node && universalSearchDialog.contains(trigger)) {
      return universalSearchTrigger || trigger;
    }
    return trigger;
  }

  // Pick-board boost changes swap #pick-body without re-rendering the header, so
  // the search endpoint URL must pick up the live boost fields from #pick-state
  // at request time. The rendered slip, build, and return path stay intact.
  function universalSearchURLWithLiveBoost(rawURL: string): string {
    if (!rawURL) {
      return rawURL;
    }
    const pickState = document.getElementById("pick-state");
    if (!pickState) {
      return rawURL;
    }
    const origin = window.location && window.location.origin ? window.location.origin : "http://localhost";
    let parsed;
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

  function openUniversalSearch(trigger: Element | null | undefined): void {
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
        const liveURL = universalSearchURLWithLiveBoost(baseURL);
        if (liveURL) {
          universalSearchResults.setAttribute("data-search-results-url", liveURL);
        }
      }
    }
    setActiveSearchOption(universalSearchDialog, null);
    if (window.htmx && document.body) {
      window.htmx.trigger(document.body, "search-open");
    }
  }

  function closeUniversalSearch() {
    if (!universalSearchDialog) {
      return;
    }
    setActiveSearchOption(universalSearchDialog, null);
    closeModalSheet(universalSearchDialog);
  }

  function isEditableShortcutTarget(target: unknown): boolean {
    if (!(target instanceof Element)) {
      return false;
    }
    return Boolean(target.closest("input, textarea, select, [contenteditable]"));
  }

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
      if (option && universalSearchDialog.contains(option)) {
        setActiveSearchOption(universalSearchDialog, option as HTMLElement);
      }
    });
    document.body.addEventListener("search-leg-added", () => {
      closeUniversalSearch();
      showToast("Added to your slip.", "success");
    });
    document.addEventListener("htmx:afterSwap", (event: HtmxEvent) => {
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
      const liveURL = universalSearchURLWithLiveBoost(event.detail.path || "");
      if (liveURL) {
        event.detail.path = liveURL;
        if (universalSearchResults) {
          universalSearchResults.setAttribute("data-search-results-url", liveURL);
        }
      }
    });
    universalSearchInput.addEventListener("input", () => {
      setActiveSearchOption(universalSearchDialog, null);
    });
  }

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

  const wagerDialog = document.getElementById("wager-dialog");
  const wagerDialogBody = document.getElementById("wager-dialog-body");

  function openWagerDialog(trigger: Element | null): void {
    openModalSheet(wagerDialog, trigger);
  }

  function closeWagerDialog() {
    closeModalSheet(wagerDialog);
  }

  if (wagerDialog) {
    clearSheetBodyAfterClose(wagerDialog, () => {
      if (wagerDialogBody) {
        wagerDialogBody.replaceChildren();
      }
    });
    document.body.addEventListener("wager-saved", closeWagerDialog);
    document.body.addEventListener("wager-prompt", (event: HtmxEvent) => {
      const rawSlipId = event.detail && event.detail.slipId;
      const slipId = typeof rawSlipId === "number" || typeof rawSlipId === "string" ? rawSlipId : "";
      if (!slipId || !wagerDialogBody || typeof htmx === "undefined") {
        return;
      }
      htmx.ajax("GET", `/slips/${slipId}/wagers/me?prompt=1`, {
        target: wagerDialogBody,
        swap: "innerHTML",
      });
    });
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

  function closeTagExplainDialog() {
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
      const focusRow = drawer.querySelector(`[data-diag-row="${target}"]`);
      if (focusRow) {
        focusRow.classList.add("ring-2", "ring-accent");
        focusRow.scrollIntoView({ block: "nearest", behavior: "smooth" });
      }
    }
  }

  function closeGradeDrawer(drawer: Element | null): void {
    closeModalSheet(drawer as HTMLElement | null);
  }

  function resolveShareFeedback(button: Element | null | undefined): Element | null {
    const selector = button?.getAttribute("data-share-feedback");
    if (selector) {
      return document.querySelector(selector);
    }
    return (
      document.getElementById("slip-share-feedback") ||
      document.getElementById("slip-share-dialog")?.querySelector("[data-share-feedback]") ||
      null
    );
  }

  function setShareFeedback(message: string, feedbackElement?: Element | null): void {
    const dialog = document.getElementById("slip-share-dialog");
    const feedback =
      feedbackElement ||
      document.getElementById("slip-share-feedback") ||
      dialog?.querySelector("[data-share-feedback]");
    if (!feedback) {
      return;
    }
    feedback.textContent = message || "";
    feedback.classList.toggle("hidden", !message);
  }

  function openShareSheet(trigger: Element): void {
    const dialog = document.getElementById("slip-share-dialog");
    if (!dialog) {
      return;
    }
    const title = trigger.getAttribute("data-share-title") || "";
    if (title) {
      dialog.dataset.shareTitle = title;
    }
    setShareFeedback("");
    openModalSheet(dialog, trigger);
    void loadHtml2Canvas();
  }

  function closeShareSheet() {
    closeModalSheet(document.getElementById("slip-share-dialog"));
  }

  function resolveShareURL(button: Element | null | undefined): string {
    const dialog = document.getElementById("slip-share-dialog");
    const raw = button?.getAttribute("data-share-url") || dialog?.getAttribute("data-share-url") || "";
    if (!raw) {
      return "";
    }
    return new URL(raw, window.location.origin).href;
  }

  async function shareSlipLink(button: Element): Promise<void> {
    const url = resolveShareURL(button);
    if (!url) {
      return;
    }
    const dialog = document.getElementById("slip-share-dialog");
    const title = dialog?.dataset.shareTitle || "Sunday Parlay Club";

    if (typeof navigator.share === "function") {
      try {
        await navigator.share({ title, url });
        setShareFeedback("Shared link.");
        return;
      } catch (err) {
        if (err instanceof Error && err.name === "AbortError") {
          return;
        }
      }
    }

    if (await copyText(url)) {
      sayCopied(button, "Link copied");
      setShareFeedback("Link copied to clipboard.");
      return;
    }

    setShareFeedback("Could not copy link.");
  }

  function downloadBlob(blob: Blob, filename: string): void {
    const objectURL = URL.createObjectURL(blob);
    const link = document.createElement("a");
    link.href = objectURL;
    link.download = filename;
    document.body.append(link);
    link.click();
    link.remove();
    setTimeout(() => URL.revokeObjectURL(objectURL), 1000);
  }

  async function shareSlipCardImage(button: HTMLElement & { disabled: boolean }): Promise<void> {
    const targetSelector = button.getAttribute("data-share-target");
    const card = targetSelector ? document.querySelector(targetSelector) : document.getElementById("slip-share-card");
    if (!card || button.disabled) {
      return;
    }

    const feedback = resolveShareFeedback(button);
    button.disabled = true;
    setShareFeedback("Rendering card…", feedback);

    try {
      const capture = await loadHtml2Canvas();
      if (typeof capture !== "function") {
        setShareFeedback("Screenshot tool unavailable. Copy the link instead.", feedback);
        return;
      }

      const backgroundColor = getComputedStyle(card).backgroundColor || null;
      const canvas = await capture(card, {
        useCORS: true,
        logging: false,
        scale: 2,
        backgroundColor,
        onclone: hideClosedDetailsInClone,
      });
      const blob = await new Promise<Blob | null>((resolve) => canvas.toBlob(resolve, "image/png"));
      if (!blob) {
        setShareFeedback("Could not render card image.", feedback);
        return;
      }

      const filename = button.getAttribute("data-share-filename") || "slip.png";
      const dialog = document.getElementById("slip-share-dialog");
      const title = button.getAttribute("data-share-title") || dialog?.dataset.shareTitle || "Sunday Parlay Club";
      const url = resolveShareURL(button);

      if (
        typeof File === "function" &&
        typeof navigator.canShare === "function" &&
        typeof navigator.share === "function"
      ) {
        const file = new File([blob], filename, { type: "image/png" });
        const richPayload = url ? { files: [file], title, url } : { files: [file], title };
        const payload = navigator.canShare(richPayload)
          ? richPayload
          : navigator.canShare({ files: [file] })
            ? { files: [file] }
            : null;

        if (payload) {
          try {
            await navigator.share(payload);
            setShareFeedback("Shared card image.", feedback);
            return;
          } catch (err) {
            if (err instanceof Error && err.name === "AbortError") {
              setShareFeedback("", feedback);
              return;
            }
          }
        }
      }

      downloadBlob(blob, filename);
      setShareFeedback("Downloaded card PNG.", feedback);
    } catch {
      setShareFeedback("Could not render card image.", feedback);
    } finally {
      button.disabled = false;
    }
  }

  document.addEventListener("click", (event) => {
    if (event.target instanceof HTMLDialogElement && event.target.id === "tag-explain-dialog") {
      closeTagExplainDialog();
    }
    if (event.target instanceof HTMLDialogElement && event.target.id === "pickem-to-slip-dialog") {
      closeModalSheet(event.target);
    }
  });

  // HTMX leaves a 4xx response in place by default. Rule refusals answer 422
  // with a short message, so put that message in the form that sent the request.

  function showFormError(form: HTMLFormElement | null, message: string): boolean {
    const error = form && form.querySelector("[data-form-error]");
    if (!error) {
      return false;
    }

    error.textContent = message;
    error.classList.remove("hidden");
    return true;
  }

  document.body.addEventListener("htmx:beforeRequest", (event: HtmxEvent) => {
    const error = formForEvent(event)?.querySelector("[data-form-error]");
    if (error) {
      error.textContent = "";
      error.classList.add("hidden");
    }
  });

  let pageClosing = false;
  window.addEventListener("pagehide", () => {
    pageClosing = true;
  });
  window.addEventListener("pageshow", () => {
    pageClosing = false;
  });

  function hasOwnError(event: HtmxEvent): boolean {
    const source = event.detail && event.detail.elt;
    return Boolean(source && source.closest && source.closest("[data-own-error]"));
  }

  function failedTapMessage(kind: string): string {
    if (kind === "sendError") {
      return "No connection. Check your signal and try again.";
    }
    if (kind === "timeout") {
      return "That took too long. Check your picks before trying again.";
    }
    return "That didn't go through. Try again.";
  }

  function handleFailedTap(event: HtmxEvent, kind: string): void {
    if (pageClosing) {
      return;
    }
    const detail = (event && event.detail) || {};
    if (!isUserTapOrWrite(detail)) {
      return;
    }
    if (hasOwnError(event)) {
      return;
    }

    const xhr = detail.xhr;
    if (kind === "responseError" && xhr && (xhr.status === 422 || xhr.status === 409)) {
      const message = (xhr.responseText || "").trim() || "That didn't go through. Try again.";
      if (!showFormError(formForEvent(event), message)) {
        showToast(message);
      }
      return;
    }

    showToast(failedTapMessage(kind));
  }

  document.body.addEventListener("htmx:responseError", (event: HtmxEvent) => {
    const xhr = event.detail && event.detail.xhr;
    if (!xhr) {
      return;
    }
    handleFailedTap(event, "responseError");
  });

  document.body.addEventListener("htmx:sendError", (event: HtmxEvent) => {
    handleFailedTap(event, "sendError");
  });

  document.body.addEventListener("htmx:timeout", (event: HtmxEvent) => {
    handleFailedTap(event, "timeout");
  });

  // Tap-to-open Record Book sections keep what they have and show a short retry
  // line when their follow-up fragment fails to load.
  function recordLazySection(event: HtmxEvent): Element | null {
    const source = event.detail && event.detail.elt;
    return source && source.closest ? source.closest("[data-record-lazy]") : null;
  }

  function showRecordSectionRetry(event: HtmxEvent): void {
    const section = recordLazySection(event);
    if (!section) {
      return;
    }
    const loading = section.querySelector("[data-record-loading]");
    const retry = section.querySelector("[data-record-retry]");
    if (loading) {
      loading.classList.add("hidden");
    }
    if (retry) {
      retry.classList.remove("hidden");
    }
  }

  function resetRecordSectionRetry(event: HtmxEvent): void {
    const section = recordLazySection(event);
    if (!section) {
      return;
    }
    const retry = section.querySelector("[data-record-retry]");
    if (!retry || retry.classList.contains("hidden")) {
      return;
    }
    const loading = section.querySelector("[data-record-loading]");
    retry.classList.add("hidden");
    if (loading) {
      loading.classList.remove("hidden");
    }
  }

  document.body.addEventListener("htmx:beforeRequest", resetRecordSectionRetry);
  document.body.addEventListener("htmx:responseError", showRecordSectionRetry);
  document.body.addEventListener("htmx:sendError", showRecordSectionRetry);
  document.body.addEventListener("htmx:timeout", showRecordSectionRetry);

  // Disclosures marked data-load-once keep retrying on the next tap until a
  // request succeeds, then stop sending requests for subsequent toggles.
  function loadOnceTarget(event: HtmxEvent): HTMLElement | null {
    const source = event.detail && event.detail.elt;
    return source && source.hasAttribute && source.hasAttribute("data-load-once") ? source : null;
  }

  document.body.addEventListener("htmx:beforeRequest", (event: HtmxEvent) => {
    const target = loadOnceTarget(event);
    if (target && target.dataset.loaded === "1") {
      event.preventDefault();
    }
  });

  document.body.addEventListener("htmx:afterRequest", (event: HtmxEvent) => {
    const target = loadOnceTarget(event);
    if (target && event.detail && event.detail.successful) {
      target.dataset.loaded = "1";
    }
  });

  function resetFailedDisclosure(event: HtmxEvent): void {
    const target = loadOnceTarget(event);
    if (!target || target.dataset.loaded === "1") {
      return;
    }
    const details = target.closest("details");
    if (details && details.open && target.tagName === "SUMMARY") {
      details.open = false;
    }
    if (target.hasAttribute("data-ticket-research-toggle")) {
      target.setAttribute("aria-expanded", "false");
      const row = target.closest(".pick-line-group, .ui-ticket-row");
      const drawer = row ? row.querySelector<HTMLElement>("[data-bet-preview-drawer]") : null;
      if (drawer) {
        drawer.hidden = true;
      }
    }
  }

  document.body.addEventListener("htmx:responseError", resetFailedDisclosure);
  document.body.addEventListener("htmx:sendError", resetFailedDisclosure);
  document.body.addEventListener("htmx:timeout", resetFailedDisclosure);

  // A small toast covers refusals that do not happen inside a form with an
  // error slot, like lock in or unlock.
  let toastTimer: ReturnType<typeof setTimeout> | null = null;

  function showToast(message: string, tone = "error"): void {
    const existing = document.getElementById("app-toast");
    if (existing) {
      existing.remove();
    }

    const openDialogs = document.querySelectorAll("dialog[open]");
    const container = openDialogs.length > 0 ? openDialogs[openDialogs.length - 1] : document.body;
    const success = tone === "success";

    const toast = document.createElement("p");
    toast.id = "app-toast";
    toast.setAttribute("role", success ? "status" : "alert");
    const toneClasses = success
      ? "border-positive bg-positive-soft px-3 py-2 text-sm text-positive-ink"
      : "border-danger bg-danger-soft px-3 py-2 text-sm text-danger-ink";
    toast.className = `fixed inset-x-3 bottom-20 z-40 mx-auto max-w-sm rounded-lg border ${toneClasses} shadow-xl`;
    toast.textContent = message;
    container.append(toast);

    if (toastTimer !== null) clearTimeout(toastTimer);
    toastTimer = setTimeout(() => toast.remove(), 4000);
  }

  // Live updates. The slip page marks its body with data-live-url. One
  // EventSource per page carries only signals, so the page refetches the
  // partials it shows. The server opens every stream with a live-state frame so
  // the client knows which deadline the server chose, says bye at that deadline,
  // and the client closes the stream when hidden, unloaded, or idle on a page the
  // server does not consider live. It reopens and refreshes on interaction,
  // focus, or return to visibility.
  let liveURL = "";
  let liveSource: EventSource | null = null;
  let boardUpdateTimer: ReturnType<typeof setTimeout> | null = null;
  let liveIdleTimer: ReturnType<typeof setTimeout> | null = null;
  let liveIdlePaused = false;
  let liveServerLive = false;
  let liveStatus = "connecting";
  let kickoffTimer: ReturnType<typeof setTimeout> | null = null;
  const boardUpdateDebounceMs = 150;
  const liveIdleTimeoutMs = 3 * 60 * 1000;
  // Wake the stream just after kickoff so the server starts its live window and
  // 25s tick. A far-off kickoff stays on the normal page-level stream.
  const kickoffWakeWindowMs = 6 * 60 * 60 * 1000;
  const kickoffWakeDelayMs = 2000;
  const liveActivityEvents = ["pointerdown", "keydown", "scroll", "touchstart", "htmx:beforeRequest"];

  // renderLiveStatus puts the current connection state on the status control the
  // slip header and pick board render. A paused stream swaps its badge for the
  // resume button. Swapped partials arrive in their default state, so this runs
  // again after every swap to keep the badge honest.
  function renderLiveStatus() {
    const paused = liveStatus === "paused";
    for (const status of document.querySelectorAll<HTMLElement>("[data-live-status]")) {
      status.hidden = paused;
      status.classList.toggle("hidden", paused);
      if (!paused) {
        status.textContent =
          liveStatus === "reconnecting" ? "Reconnecting…" : status.getAttribute("data-live-label") || "LIVE";
        status.setAttribute("data-live-state", liveStatus);
      }
    }
    for (const button of document.querySelectorAll<HTMLElement>("[data-live-resume]")) {
      button.hidden = !paused;
      button.classList.toggle("hidden", !paused);
    }
  }

  function setLiveStatus(status: string): void {
    liveStatus = status;
    renderLiveStatus();
  }

  function triggerBoardUpdated() {
    if (!window.htmx || !document.body) {
      return;
    }

    if (boardUpdateTimer !== null) clearTimeout(boardUpdateTimer);
    boardUpdateTimer = setTimeout(() => {
      boardUpdateTimer = null;
      window.htmx?.trigger(document.body, "board-updated");
    }, boardUpdateDebounceMs);
  }

  function clearLiveIdleTimer() {
    if (liveIdleTimer !== null) clearTimeout(liveIdleTimer);
    liveIdleTimer = null;
  }

  function resetLiveIdleTimer() {
    clearLiveIdleTimer();
    // A live window belongs to the server's 15-minute deadline. Arming a 3-minute
    // client timer here would freeze a game that is still on.
    if (!liveURL || document.hidden || liveIdlePaused || liveServerLive) {
      return;
    }

    liveIdleTimer = setTimeout(pauseLive, liveIdleTimeoutMs);
  }

  function clearKickoffTimer() {
    if (kickoffTimer !== null) clearTimeout(kickoffTimer);
    kickoffTimer = null;
  }

  // scheduleKickoffWake arms one wake-up for the slip's next kickoff. The server
  // decides the stream's live window when it connects, so a locked slip must
  // reconnect at kickoff; a panel-only refresh would leave the stream on its idle
  // deadline.
  function scheduleKickoffWake() {
    clearKickoffTimer();
    const root = document.querySelector("section[data-live-url]");
    const iso = root ? root.getAttribute("data-next-kickoff") : "";
    if (!iso) {
      return;
    }

    const when = new Date(iso);
    if (Number.isNaN(when.getTime())) {
      return;
    }
    const delay = when.getTime() + kickoffWakeDelayMs - Date.now();
    if (delay <= 0 || delay > kickoffWakeWindowMs) {
      return;
    }

    kickoffTimer = setTimeout(() => {
      kickoffTimer = null;
      if (!liveURL || document.hidden) {
        return;
      }
      // The idle stream's live window was chosen before kickoff, so close and
      // reopen it. The server then turns on KickLive's 25s tick.
      closeLive();
      liveIdlePaused = false;
      openLive();
      refreshLive();
      resetLiveIdleTimer();
    }, delay);
  }

  // swapSlipShell replaces the slip body in place when a panel swap reports a new
  // live mode. Keeping the page alive keeps the EventSource and its cadence
  // connected, unlike a full reload.
  function swapSlipShell(root: Element | null, mode: string): void {
    if (!root || !window.htmx) {
      return;
    }
    root.setAttribute("data-live-mode", mode);
    if (mode === "true") {
      root.removeAttribute("data-next-kickoff");
      clearKickoffTimer();
    }
    window.htmx.ajax("GET", window.location.pathname + window.location.search, {
      target: "#slip-shell",
      select: "#slip-shell",
      swap: "outerHTML",
    });
  }

  // Suppress the redundant GET /slips/{id}/panel triggered by our own SSE
  // slip-updated echo while a #slip-panel mutation (like deleting a leg) is in
  // flight or just finished swapping. Other partials (export, payout, activity)
  // still receive slip-updated normally.
  let slipPanelMutationsInFlight = 0;
  let slipPanelSelfUpdatedUntil = 0;

  document.body.addEventListener("htmx:beforeRequest", (event: HtmxEvent) => {
    const detail = event.detail || {};
    const verb = String(detail.requestConfig?.verb || "").toLowerCase();
    const target = detail.target;
    const elt = detail.elt;
    if (target && target.id === "slip-panel" && verb && verb !== "get") {
      slipPanelMutationsInFlight += 1;
      return;
    }
    if (
      elt &&
      elt.id === "slip-panel" &&
      verb === "get" &&
      detail.requestConfig?.triggeringEvent?.type === "slip-updated" &&
      (slipPanelMutationsInFlight > 0 || Date.now() < slipPanelSelfUpdatedUntil)
    ) {
      event.preventDefault();
    }
  });

  document.body.addEventListener("htmx:afterRequest", (event: HtmxEvent) => {
    const detail = event.detail || {};
    const verb = String(detail.requestConfig?.verb || "").toLowerCase();
    const target = detail.target;
    if (target && target.id === "slip-panel" && verb && verb !== "get") {
      slipPanelMutationsInFlight = Math.max(0, slipPanelMutationsInFlight - 1);
      if (detail.successful) {
        slipPanelSelfUpdatedUntil = Date.now() + 1500;
      }
    }
  });

  function openLive() {
    if (!liveURL || document.hidden || liveSource) {
      return;
    }

    liveIdlePaused = false;
    setLiveStatus("connecting");
    liveSource = new EventSource(liveURL);

    liveSource.addEventListener("live-state", (event) => {
      let state: { live?: unknown };
      try {
        const data = (event as MessageEvent<string>).data || "{}";
        const parsed = parseJSON(data);
        state = isRecord(parsed) ? { live: parsed.live } : {};
      } catch {
        state = {};
      }
      liveServerLive = state.live === true;
      if (liveServerLive) {
        clearLiveIdleTimer();
      } else {
        resetLiveIdleTimer();
        // Recheck on every handshake so a page opened hours early still arms the
        // wake-up once kickoff is close.
        scheduleKickoffWake();
      }
      const reconnected = liveStatus === "reconnecting";
      setLiveStatus("live");
      if (reconnected) {
        refreshLive();
      }
    });

    liveSource.addEventListener("slip-updated", () => {
      window.htmx?.trigger(document.body, "slip-updated");
    });

    liveSource.addEventListener("board-updated", triggerBoardUpdated);

    liveSource.addEventListener("error", () => {
      // EventSource retries on its own. Show the wait and let the next live-state
      // frame settle the badge.
      setLiveStatus("reconnecting");
    });

    liveSource.addEventListener("bye", pauseLive);
  }

  function closeLive() {
    if (!liveSource) {
      return;
    }

    liveSource.close();
    liveSource = null;
  }

  function pauseLive() {
    clearLiveIdleTimer();
    closeLive();
    if (!liveURL) {
      return;
    }
    // A visible tab stays paused until resume. A hidden tab resumes by itself
    // when it becomes visible again, so the paused badge never shows there.
    liveIdlePaused = !document.hidden;
    setLiveStatus("paused");
  }

  // A reopen may have missed events while the tab was hidden, idle-paused, or
  // past its server deadline, so refetch both partials.
  function refreshLive() {
    if (!liveURL || !window.htmx || !document.body) {
      return;
    }

    window.htmx?.trigger(document.body, "slip-updated");
    triggerBoardUpdated();
  }

  function resumeLive() {
    if (!liveURL || document.hidden) {
      return;
    }

    liveIdlePaused = false;
    openLive();
    refreshLive();
    resetLiveIdleTimer();
  }

  function handleLiveActivity() {
    if (!liveURL || document.hidden) {
      return;
    }

    if (liveIdlePaused) {
      resumeLive();
      return;
    }

    resetLiveIdleTimer();
  }

  const liveRoot = document.querySelector("[data-live-url]");
  if (liveRoot) {
    liveURL = liveRoot.getAttribute("data-live-url") || "";
    if (liveURL) {
      openLive();
      resetLiveIdleTimer();
      for (const eventName of liveActivityEvents) {
        document.addEventListener(eventName, handleLiveActivity, { capture: true, passive: true });
      }
    }
  }
  scheduleKickoffWake();

  // A glance page like the group list carries data-refresh-on-visible instead of
  // a live stream, so it costs nothing while hidden. Refetch it when the tab
  // comes back into view.
  function refreshOnVisible() {
    if (document.hidden) {
      return;
    }

    for (const element of document.querySelectorAll<HTMLElement>("[data-refresh-on-visible]")) {
      if (window.htmx) {
        window.htmx.trigger(element, "refresh-on-visible");
      }
    }
  }

  function teardownLive() {
    if (boardUpdateTimer !== null) clearTimeout(boardUpdateTimer);
    boardUpdateTimer = null;
    clearLiveIdleTimer();
    liveIdlePaused = false;
    closeLive();
    if (liveURL) {
      setLiveStatus("paused");
    }
  }

  document.addEventListener("visibilitychange", () => {
    if (document.hidden) {
      teardownLive();
      return;
    }

    resumeLive();
    refreshOnVisible();
  });

  window.addEventListener("focus", () => {
    resumeLive();
    refreshOnVisible();
  });

  window.addEventListener("pagehide", teardownLive);

  let html2canvasPromise: Promise<
    ((element: Element, options?: Record<string, unknown>) => Promise<HTMLCanvasElement>) | null
  > | null = null;

  // loadHtml2Canvas lazily loads the vendored html2canvas-pro script named on
  // <body>, so share cards render without paying for the script on every page.
  function loadHtml2Canvas() {
    if (typeof window.html2canvas === "function") {
      return Promise.resolve(window.html2canvas);
    }
    if (html2canvasPromise) {
      return html2canvasPromise;
    }

    const src = document.body?.getAttribute("data-html2canvas-src");
    if (!src) {
      return Promise.resolve(null);
    }

    html2canvasPromise = new Promise((resolve) => {
      const script = document.createElement("script");
      script.src = src;
      script.async = true;
      script.onload = () => resolve(typeof window.html2canvas === "function" ? window.html2canvas : null);
      script.onerror = () => {
        html2canvasPromise = null;
        resolve(null);
      };
      document.head.append(script);
    });
    return html2canvasPromise;
  }

  function hideClosedDetailsInClone(clonedDoc: Document): void {
    for (const child of clonedDoc.querySelectorAll<HTMLElement>("details:not([open]) > :not(summary)")) {
      child.style.display = "none";
    }
  }

  // Sandbox control drawer: opens the bottom-sheet dialog when the header pill
  // is tapped and clears its body on close so the next open fetches fresh state.
  const sandboxDrawerTrigger = document.getElementById("sandbox-drawer-trigger");
  const sandboxDrawerDialog = document.getElementById("sandbox-drawer-dialog");
  const sandboxDrawerBody = document.getElementById("sandbox-drawer-body");

  function openSandboxDrawer(trigger?: Element | null): void {
    openModalSheet(sandboxDrawerDialog, trigger || sandboxDrawerTrigger);
  }

  function closeSandboxDrawer() {
    closeModalSheet(sandboxDrawerDialog);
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

  // The sandbox phone view toggle lives in the drawer partial, which HTMX swaps
  // in after load. Inside the phone frame it leaves the frame for the same path
  // in the normal browser layout; outside it opens the frame at the current path.
  function sandboxInPhoneFrame() {
    try {
      return window.self !== window.top;
    } catch {
      return true;
    }
  }

  function syncSandboxPhoneToggles() {
    const inFrame = sandboxInPhoneFrame();
    document.querySelectorAll("[data-sandbox-phone-toggle]").forEach((toggle) => {
      const label = toggle.querySelector("[data-sandbox-phone-toggle-label]");
      if (label) {
        label.textContent = inFrame ? "Web view" : "Phone view";
      }
    });
  }

  function handleSandboxPhoneToggle(event: Event): void {
    event.preventDefault();
    const path = window.location.pathname + window.location.search;
    if (sandboxInPhoneFrame()) {
      try {
        window.top?.location.assign(path);
        return;
      } catch {
        // Cross-origin embeds cannot navigate the top page; open the path in a top-level tab instead.
      }
      window.open(path, "_top");
      return;
    }
    window.location.assign("/dev/sandbox/phone?to=" + encodeURIComponent(path));
  }

  document.addEventListener("click", (event) => {
    const toggle = event.target instanceof Element ? event.target.closest("[data-sandbox-phone-toggle]") : null;
    if (toggle) {
      handleSandboxPhoneToggle(event);
    }
  });
  document.addEventListener("htmx:afterSwap", syncSandboxPhoneToggles);
  syncSandboxPhoneToggles();

  // Slip creation form: mode toggle (one-off vs recurring), weekday shortcut
  // chips, and live selected-game count.
  function updateSelectedGamesCount(form: HTMLFormElement): void {
    const counter = form.querySelector("[data-selected-games-count]");
    if (!counter) {
      return;
    }
    const checked = form.querySelectorAll('input[type="checkbox"][data-game-day]:checked').length;
    counter.textContent = `${checked} ${checked === 1 ? "game" : "games"} selected`;
  }

  document.addEventListener("click", (event) => {
    const target = event.target instanceof Element ? event.target : null;
    if (!target) {
      return;
    }

    const playModeBtn = target.closest("[data-slip-play-mode-btn]");
    if (playModeBtn) {
      const form = playModeBtn.closest<HTMLFormElement>("[data-slip-create-form]");
      if (!form) {
        return;
      }
      const slipMode = playModeBtn.getAttribute("data-slip-play-mode-btn");
      const input = form.querySelector<HTMLInputElement>("[data-slip-play-mode-input]");
      if (input && slipMode) {
        input.value = slipMode;
      }
      for (const btn of form.querySelectorAll<HTMLElement>("[data-slip-play-mode-btn]")) {
        const active = btn.getAttribute("data-slip-play-mode-btn") === slipMode;
        btn.setAttribute("aria-pressed", active ? "true" : "false");
      }
      const versusPanel = form.querySelector<HTMLElement>("[data-slip-versus-panel]");
      if (versusPanel) {
        versusPanel.hidden = slipMode !== "versus";
      }
      return;
    }

    const presetBtn = target.closest("[data-versus-preset-btn]");
    if (presetBtn) {
      const form = presetBtn.closest<HTMLFormElement>("[data-slip-create-form]");
      if (!form) {
        return;
      }
      const rule = presetBtn.getAttribute("data-chance-rule") || "none";
      const minVal = presetBtn.getAttribute("data-chance-min") || "";
      const maxVal = presetBtn.getAttribute("data-chance-max") || "";
      const ruleSelect = form.querySelector<HTMLSelectElement>("[data-versus-rule-select]");
      const minInput = form.querySelector<HTMLInputElement>("[data-versus-min-input]");
      const maxInput = form.querySelector<HTMLInputElement>("[data-versus-max-input]");
      const bounds = form.querySelector<HTMLElement>("[data-versus-bounds]");
      if (ruleSelect) {
        ruleSelect.value = rule;
      }
      if (minInput) {
        minInput.value = minVal;
      }
      if (maxInput) {
        maxInput.value = maxVal;
      }
      if (bounds) {
        bounds.hidden = rule === "none";
      }
      for (const btn of form.querySelectorAll<HTMLElement>("[data-versus-preset-btn]")) {
        const active = btn === presetBtn;
        btn.setAttribute("aria-pressed", active ? "true" : "false");
        btn.classList.toggle("border-accent", active);
        btn.classList.toggle("bg-accent-soft", active);
        btn.classList.toggle("text-ink", active);
        btn.classList.toggle("border-line-strong", !active);
        btn.classList.toggle("bg-surface", !active);
        btn.classList.toggle("text-ink-muted", !active);
      }
      return;
    }

    const modeBtn = target.closest("[data-slip-mode-btn]");
    if (modeBtn) {
      const form = modeBtn.closest<HTMLFormElement>("[data-slip-create-form]");
      if (!form) {
        return;
      }
      const mode = modeBtn.getAttribute("data-slip-mode-btn");
      const input = form.querySelector<HTMLInputElement>("[data-slip-mode-input]");
      if (input && mode) {
        input.value = mode;
      }
      for (const btn of form.querySelectorAll<HTMLElement>("[data-slip-mode-btn]")) {
        const active = btn.getAttribute("data-slip-mode-btn") === mode;
        btn.setAttribute("aria-pressed", active ? "true" : "false");
        btn.classList.toggle("bg-accent", active);
        btn.classList.toggle("text-accent-ink", active);
        btn.classList.toggle("text-ink-muted", !active);
      }
      for (const panel of form.querySelectorAll<HTMLElement>("[data-slip-mode-panel]")) {
        panel.hidden = panel.getAttribute("data-slip-mode-panel") !== mode;
      }
      return;
    }

    const shortcutBtn = target.closest("[data-slate-shortcut]");
    if (shortcutBtn) {
      const form = shortcutBtn.closest<HTMLFormElement>("[data-slip-create-form], [data-slip-manage-form]");
      if (!form) {
        return;
      }
      const key = shortcutBtn.getAttribute("data-slate-shortcut");
      const boxes = form.querySelectorAll<HTMLInputElement>('input[type="checkbox"][data-game-day]');
      for (const box of boxes) {
        if (box.disabled) {
          continue;
        }
        if (key === "all") {
          box.checked = true;
        } else if (key === "clear") {
          box.checked = false;
        } else {
          box.checked = box.getAttribute("data-game-day") === key;
        }
      }
      updateSelectedGamesCount(form);
      return;
    }

    const stakePresetBtn = target.closest("[data-stake-preset]");
    if (stakePresetBtn) {
      const form = stakePresetBtn.closest("#slip-wager");
      const input = form && form.querySelector<HTMLInputElement>('input[name="stake"]');
      if (input) {
        input.value = stakePresetBtn.getAttribute("data-stake-preset") || "";
        input.dispatchEvent(new Event("input", { bubbles: true }));
      }
      return;
    }

    const bookPresetBtn = target.closest("[data-book-preset]");
    if (bookPresetBtn) {
      const form = bookPresetBtn.closest("#slip-wager");
      const input = form && form.querySelector<HTMLInputElement>('input[name="book"]');
      if (input) {
        input.value = bookPresetBtn.getAttribute("data-book-preset") || "";
        input.dispatchEvent(new Event("input", { bubbles: true }));
      }
      return;
    }

    const boostPresetBtn = target.closest("[data-boost-preset]");
    if (boostPresetBtn) {
      const form = boostPresetBtn.closest("#slip-wager");
      const input = form && form.querySelector<HTMLInputElement>('input[name="boost"]');
      if (input) {
        input.value = boostPresetBtn.getAttribute("data-boost-preset") || "0";
        input.dispatchEvent(new Event("input", { bubbles: true }));
      }
      return;
    }

    const payoutStakeBtn = target.closest("[data-payout-stake]");
    if (payoutStakeBtn) {
      const container = payoutStakeBtn.closest("[data-payout]");
      const stake = Number.parseFloat(payoutStakeBtn.getAttribute("data-payout-stake") || "");
      if (container && Number.isFinite(stake) && stake > 0) {
        savePreviewStake(stake);
        applyPreviewStake(container, stake);
      }
    }
  });

  const PREVIEW_STAKE_STORAGE_KEY = "pc_preview_stake";
  const PAYOUT_CHIP_ACTIVE = ["border-accent", "bg-accent", "text-accent-ink"];
  const PAYOUT_CHIP_IDLE = [
    "border-line-strong",
    "bg-surface",
    "text-ink-muted",
    "hover:border-ink-muted",
    "hover:text-ink",
  ];

  function formatPreviewDollars(amount: number): string {
    if (!Number.isFinite(amount) || amount < 0) {
      return "";
    }
    const cents = Math.round(amount * 100);
    if (cents % 100 === 0) {
      return `$${Math.trunc(cents / 100)}`;
    }
    return `$${(cents / 100).toFixed(2)}`;
  }

  function readSavedPreviewStake() {
    try {
      const raw = window.sessionStorage.getItem(PREVIEW_STAKE_STORAGE_KEY);
      if (!raw) {
        return null;
      }
      const parsed = Number.parseFloat(raw);
      return Number.isFinite(parsed) && parsed > 0 ? parsed : null;
    } catch {
      return null;
    }
  }

  function savePreviewStake(stake: number): void {
    try {
      window.sessionStorage.setItem(PREVIEW_STAKE_STORAGE_KEY, String(stake));
    } catch {
      // Storage may be blocked in private browsing; ignore.
    }
  }

  function setPayoutChipState(container: Element, activeStake: number): void {
    const activeLabel = formatPreviewDollars(activeStake);
    container.querySelectorAll("[data-payout-stake]").forEach((btn) => {
      const btnStake = Number.parseFloat(btn.getAttribute("data-payout-stake") || "");
      const isActive = Number.isFinite(btnStake) && formatPreviewDollars(btnStake) === activeLabel;
      btn.setAttribute("aria-pressed", isActive ? "true" : "false");
      if (isActive) {
        btn.classList.remove(...PAYOUT_CHIP_IDLE);
        btn.classList.add(...PAYOUT_CHIP_ACTIVE);
      } else {
        btn.classList.remove(...PAYOUT_CHIP_ACTIVE);
        btn.classList.add(...PAYOUT_CHIP_IDLE);
      }
    });
  }

  function updatePayoutContainer(container: Element, stake: number): void {
    const decimalOdds = Number.parseFloat(container.getAttribute("data-decimal-odds") || "");
    if (!Number.isFinite(stake) || stake <= 0 || !Number.isFinite(decimalOdds) || decimalOdds <= 1) {
      return;
    }
    const profit = stake * decimalOdds - stake;
    const label = container.querySelector("[data-payout-label]");
    if (label) {
      label.textContent = formatPreviewDollars(stake);
    }
    const profitEl = container.querySelector("[data-payout-profit]");
    if (profitEl) {
      profitEl.textContent = formatPreviewDollars(profit);
    }
    setPayoutChipState(container, stake);
    syncTrayBankroll(container, stake);
  }

  // One ticket has two faces: the bar's stub and the sheet's hero. A stake chip
  // tapped in the sheet updates every payout container in the document so both
  // faces always print the same stake and profit.
  function applyPreviewStake(container: Element | null, stake: number): void {
    const containers: Element[] = [];
    if (container instanceof Element) {
      containers.push(container);
    }
    document.querySelectorAll<HTMLElement>("[data-payout]").forEach((el) => {
      if (!containers.includes(el)) {
        containers.push(el);
      }
    });
    containers.forEach((el) => updatePayoutContainer(el, stake));
  }

  function restoreTrayPayoutStake(root: Element | Document | null): void {
    const stake = readSavedPreviewStake();
    if (!stake) {
      return;
    }
    const scope: ParentNode = root instanceof Element || root instanceof Document ? root : document;
    const containers: Element[] = [];
    if (root instanceof Element && root.matches("[data-payout]")) {
      containers.push(root);
    }
    scope.querySelectorAll<HTMLElement>("[data-payout]").forEach((container) => {
      if (!containers.includes(container)) {
        containers.push(container);
      }
    });
    containers.forEach((container) => updatePayoutContainer(container, stake));
  }

  document.addEventListener("change", (event) => {
    const target = event.target instanceof Element ? event.target : null;
    if (!target || !target.matches("[data-versus-rule-select]")) {
      return;
    }
    const form = target.closest("[data-slip-create-form]");
    const bounds = form && form.querySelector<HTMLElement>("[data-versus-bounds]");
    if (bounds) {
      bounds.hidden = (target as HTMLSelectElement).value === "none";
    }
  });

  function syncManageSubmitState(form: HTMLFormElement): void {
    const ack = form.querySelector<HTMLInputElement>("[data-ack-recurring]");
    const submit = form.querySelector<HTMLButtonElement>("[data-manage-settings-submit]");
    if (ack && submit) {
      submit.disabled = !ack.checked;
    }
  }

  function syncManageDeleteState(form: HTMLFormElement): void {
    const expected = (form.getAttribute("data-slip-name") || "").trim().toLowerCase();
    const input = form.querySelector<HTMLInputElement>("[data-delete-confirm-input]");
    const submit = form.querySelector<HTMLButtonElement>("[data-delete-submit]");
    if (!input || !submit) {
      return;
    }
    submit.disabled = input.value.trim().toLowerCase() !== expected;
  }

  function initManageForms(root: Element | Document = document): void {
    const manageForm = root.querySelector<HTMLFormElement>("[data-slip-manage-form]");
    if (manageForm) {
      syncManageSubmitState(manageForm);
    }
    const deleteForm = root.querySelector<HTMLFormElement>("[data-slip-delete-form]");
    if (deleteForm) {
      syncManageDeleteState(deleteForm);
    }
  }

  document.addEventListener("DOMContentLoaded", () => initManageForms());
  document.addEventListener("htmx:afterSwap", (event: HtmxEvent) =>
    initManageForms(event.target instanceof Element || event.target instanceof Document ? event.target : document),
  );

  document.addEventListener("input", (event) => {
    const target = event.target;
    if (!(target instanceof HTMLInputElement) || !target.matches("[data-delete-confirm-input]")) {
      return;
    }
    const form = target.closest<HTMLFormElement>("[data-slip-delete-form]");
    if (form) {
      syncManageDeleteState(form);
    }
  });

  document.addEventListener("change", (event) => {
    const target = event.target;
    if (target instanceof HTMLSelectElement && target.matches("[data-manage-scope-select]")) {
      const form = target.closest("[data-slip-manage-form]");
      const panel = form && form.querySelector<HTMLElement>("[data-manage-custom-games]");
      if (panel) {
        panel.hidden = target.value !== "custom";
      }
      return;
    }
    const input = target instanceof HTMLInputElement ? target : null;
    if (!input) {
      return;
    }
    if (input.matches("[data-ack-recurring]")) {
      const form = input.closest<HTMLFormElement>("[data-slip-manage-form]");
      if (form) {
        syncManageSubmitState(form);
      }
      return;
    }
    if (!input.matches('input[type="checkbox"][data-game-day]')) {
      return;
    }
    const form = input.closest<HTMLFormElement>("[data-slip-create-form], [data-slip-manage-form]");
    if (form) {
      updateSelectedGamesCount(form);
    }
  });

  document.addEventListener("click", (event) => {
    const toggle = event.target instanceof Element ? event.target.closest("[data-ticket-research-toggle]") : null;
    if (!toggle) {
      return;
    }
    const row = toggle.closest(".pick-line-group, .ui-ticket-row");
    const drawer = row ? row.querySelector<HTMLElement>("[data-bet-preview-drawer]") : null;
    if (!drawer) {
      return;
    }
    const isOpen = toggle.getAttribute("aria-expanded") === "true";
    toggle.setAttribute("aria-expanded", isOpen ? "false" : "true");
    drawer.hidden = isOpen;
  });

  // Interactive timeline play marker popovers on live and settled game cards.
  // Uses delegated listeners so HTMX slip-updated / board-updated swaps keep
  // working without re-binding.
  let activePlayPopoverWrap: Element | null = null;
  let activePlayPopoverPinned = false;

  function playPopoverParts(wrap: Element | null): PlayPopoverParts | null {
    if (!wrap) {
      return null;
    }
    const marker = wrap.querySelector<HTMLElement>("[data-play-marker]");
    const popover = wrap.querySelector<HTMLElement>("[data-play-popover]");
    if (!marker || !popover) {
      return null;
    }
    return { wrap, marker, popover };
  }

  function clampPlayPopover(wrap: Element, popover: HTMLElement): void {
    popover.style.marginLeft = "";
    const rect = popover.getBoundingClientRect();
    if (!rect.width) {
      return;
    }

    const margin = 12;
    const boundsEl = wrap.closest("[data-game-progress]") || wrap.closest("article, section");
    const boundsRect = boundsEl ? boundsEl.getBoundingClientRect() : null;
    let minLeft = margin;
    let maxRight = window.innerWidth - margin;
    if (boundsRect && boundsRect.width >= rect.width) {
      minLeft = Math.max(minLeft, boundsRect.left);
      maxRight = Math.min(maxRight, boundsRect.right);
    }

    let shift = 0;
    if (rect.left < minLeft) {
      shift = minLeft - rect.left;
    } else if (rect.right > maxRight) {
      shift = maxRight - rect.right;
    }
    if (shift !== 0) {
      popover.style.marginLeft = `${Math.round(shift)}px`;
    }
  }

  function closePlayPopover(wrap: Element | null = activePlayPopoverWrap): void {
    if (!wrap) {
      activePlayPopoverWrap = null;
      activePlayPopoverPinned = false;
      return;
    }
    const parts = playPopoverParts(wrap);
    if (parts) {
      parts.popover.classList.add("hidden");
      parts.popover.style.marginLeft = "";
      parts.marker.setAttribute("aria-expanded", "false");
      parts.wrap.removeAttribute("data-play-open");
    }
    if (activePlayPopoverWrap === wrap) {
      activePlayPopoverWrap = null;
      activePlayPopoverPinned = false;
    }
  }

  function openPlayPopover(wrap: Element | null, { pinned = false }: { pinned?: boolean } = {}): void {
    const parts = playPopoverParts(wrap);
    if (!parts) {
      return;
    }
    if (activePlayPopoverWrap && activePlayPopoverWrap !== wrap) {
      closePlayPopover(activePlayPopoverWrap);
    }
    activePlayPopoverWrap = wrap;
    activePlayPopoverPinned = pinned;
    parts.wrap.setAttribute("data-play-open", "true");
    parts.marker.setAttribute("aria-expanded", "true");
    parts.popover.classList.remove("hidden");
    clampPlayPopover(parts.wrap, parts.popover);
  }

  document.addEventListener("pointerover", (event) => {
    if (event.pointerType !== "mouse") {
      return;
    }
    const target = event.target instanceof Element ? event.target : null;
    const wrap = target ? target.closest("[data-play-marker-wrap]") : null;
    if (!wrap) {
      return;
    }
    const related = event.relatedTarget instanceof Node ? event.relatedTarget : null;
    if (related && wrap.contains(related)) {
      return;
    }
    if (activePlayPopoverWrap === wrap && activePlayPopoverPinned) {
      return;
    }
    openPlayPopover(wrap, { pinned: false });
  });

  document.addEventListener("pointerout", (event) => {
    if (event.pointerType !== "mouse") {
      return;
    }
    const target = event.target instanceof Element ? event.target : null;
    const wrap = target ? target.closest("[data-play-marker-wrap]") : null;
    if (!wrap || activePlayPopoverWrap !== wrap || activePlayPopoverPinned) {
      return;
    }
    const related = event.relatedTarget instanceof Node ? event.relatedTarget : null;
    if (related && wrap.contains(related)) {
      return;
    }
    closePlayPopover(wrap);
  });

  document.addEventListener("focusin", (event) => {
    const target = event.target instanceof Element ? event.target : null;
    const marker = target ? target.closest("[data-play-marker]") : null;
    const wrap = marker ? marker.closest("[data-play-marker-wrap]") : null;
    if (!wrap) {
      return;
    }
    if (activePlayPopoverWrap === wrap && activePlayPopoverPinned) {
      return;
    }
    openPlayPopover(wrap, { pinned: false });
  });

  document.addEventListener("focusout", (event) => {
    const target = event.target instanceof Element ? event.target : null;
    const wrap = target ? target.closest("[data-play-marker-wrap]") : null;
    if (!wrap || activePlayPopoverWrap !== wrap || activePlayPopoverPinned) {
      return;
    }
    const related = event.relatedTarget instanceof Node ? event.relatedTarget : null;
    if (related && wrap.contains(related)) {
      return;
    }
    closePlayPopover(wrap);
  });

  document.addEventListener("click", (event) => {
    const target = event.target instanceof Element ? event.target : null;
    const marker = target ? target.closest("[data-play-marker]") : null;
    if (!marker) {
      return;
    }
    const wrap = marker.closest("[data-play-marker-wrap]");
    if (!wrap) {
      return;
    }
    if (activePlayPopoverWrap === wrap && activePlayPopoverPinned) {
      closePlayPopover(wrap);
    } else {
      openPlayPopover(wrap, { pinned: true });
    }
  });

  document.addEventListener("pointerdown", (event) => {
    if (!activePlayPopoverWrap) {
      return;
    }
    const target = event.target instanceof Node ? event.target : null;
    if (!target || !activePlayPopoverWrap.contains(target)) {
      closePlayPopover(activePlayPopoverWrap);
    }
  });

  document.addEventListener("keydown", (event) => {
    if (event.key !== "Escape" || !activePlayPopoverWrap) {
      return;
    }
    const wrap = activePlayPopoverWrap;
    closePlayPopover(wrap);
    const parts = playPopoverParts(wrap);
    if (parts && document.activeElement && wrap.contains(document.activeElement)) {
      parts.marker.focus();
    }
  });

  document.addEventListener("htmx:beforeSwap", () => {
    if (activePlayPopoverWrap) {
      closePlayPopover(activePlayPopoverWrap);
    }
  });

  window.addEventListener("resize", () => {
    if (!activePlayPopoverWrap || !activePlayPopoverWrap.isConnected) {
      closePlayPopover();
      return;
    }
    const parts = playPopoverParts(activePlayPopoverWrap);
    if (parts && !parts.popover.classList.contains("hidden")) {
      clampPlayPopover(parts.wrap, parts.popover);
    }
  });

  // Optimistic UI for pick-board / game-detail leg selection. Immediately marks a
  // tapped leg cell as selected (or unselected on remove/switch) while the HTMX
  // request is in flight, preserves pending selections across concurrent swaps,
  // and reverts cleanly if the server rejects the mutation.
  const pendingOptimisticPicks = new Map<object, PendingPickEntry>();
  const optimisticLegFieldNames = ["game_id", "market_type", "team", "side", "player_name", "line"];
  const pickCellSelector = "button.ui-ticket-cell, button.ui-market-btn";
  const pickCellPickedSelector = "button.ui-ticket-cell--picked, button.ui-market-btn--picked";

  // Pick cells come in two surface shapes: game-line ticket cells and market
  // table buttons. Both use the same state suffixes, so keep the class prefix
  // tied to whichever surface the tapped button renders.
  function pickCellVariantClass(cell: Element, variant: string): string {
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

  function pickFormAction(form: HTMLFormElement | null): PickAction | null {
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

  function pickFormSignature(form: HTMLFormElement, action: PickAction): string {
    const fields = optimisticLegFieldNames
      .map((name) => {
        const input = form.elements.namedItem(name);
        return input && "value" in input ? input.value : "";
      })
      .join("|");
    return `${action.kind}:${action.url}:${fields}`;
  }

  function findMatchingPickForm(entry: PendingPickEntry): HTMLFormElement | null {
    for (const form of document.querySelectorAll<HTMLFormElement>(`form[${entry.action.attr}]`)) {
      const action = pickFormAction(form);
      if (action && pickFormSignature(form, action) === entry.signature) {
        return form;
      }
    }
    return null;
  }

  function setOptimisticCellState(cell: Element | null | undefined, picked: boolean): void {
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
          const check = document.createElement("span");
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

  function revertOptimisticCellState(cell: Element | null | undefined): void {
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

  function findSwitchSiblingCell(form: Element, cell: Element, putURL: string): HTMLElement | null {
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
      const deleteForm = document.querySelector(`form[hx-delete^="/legs/${match[1]}"]`);
      const candidate = deleteForm ? deleteForm.querySelector<HTMLElement>(pickCellPickedSelector) : null;
      if (candidate && candidate !== cell) {
        return candidate;
      }
    }
    return null;
  }

  function applyOptimisticLegButton(form: HTMLFormElement, button: HTMLElement): HTMLElement | null {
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

  function revertOptimisticLegButton(button: HTMLElement | null | undefined): void {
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

  document.body.addEventListener("htmx:beforeRequest", (event: HtmxEvent) => {
    const detail = event.detail || {};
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
      pendingOptimisticPicks.set(xhr, {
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
        applyOptimisticLegButton(form, button);
        pendingOptimisticPicks.set(xhr, {
          action,
          signature: pickFormSignature(form, action),
          button,
          isCell: false,
        });
      }
    }
  });

  document.addEventListener("htmx:beforeSwap", (event: HtmxEvent) => {
    const detail = event.detail;
    if (!detail || !detail.target || detail.target.isConnected || !detail.target.id) {
      return;
    }
    const liveTarget = document.getElementById(detail.target.id);
    if (liveTarget) {
      detail.target = liveTarget;
    }
  });

  document.body.addEventListener("htmx:afterRequest", (event: HtmxEvent) => {
    const detail = event.detail || {};
    const xhr = detail.xhr;
    if (!xhr || !pendingOptimisticPicks.has(xhr)) {
      return;
    }
    const entry = pendingOptimisticPicks.get(xhr);
    pendingOptimisticPicks.delete(xhr);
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
  });

  document.addEventListener("htmx:afterSwap", () => {
    if (pendingOptimisticPicks.size === 0) {
      return;
    }
    for (const entry of pendingOptimisticPicks.values()) {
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
  });

  // Interaction feedback: confirm mutations with a short pulse and give every
  // user-initiated HTMX tap an immediate pending state so feedback lands well
  // inside the Doherty threshold instead of waiting on the response.
  function triggerConfirmPulse(element: Element): void {
    if (!(element instanceof HTMLElement) || !element.isConnected) {
      return;
    }
    const previousTimer = confirmPulseTimers.get(element);
    if (previousTimer) {
      clearTimeout(previousTimer);
    }
    element.classList.remove(confirmPulseClass);
    // Reflow between removal and re-adding restarts the animation for repeat
    // confirmations on the same element.
    void element.offsetWidth;
    element.classList.add(confirmPulseClass);

    let timer: ReturnType<typeof setTimeout> | null = null;
    const clear = () => {
      element.classList.remove(confirmPulseClass);
      if (timer !== null) clearTimeout(timer);
      confirmPulseTimers.delete(element);
    };
    timer = setTimeout(clear, confirmPulseClearMs);
    confirmPulseTimers.set(element, timer);
    element.addEventListener("animationend", clear, { once: true });
    element.addEventListener("animationcancel", clear, { once: true });
  }

  function confirmPulseElements(root: Element | Document): HTMLElement[] {
    const elements: HTMLElement[] = [];
    if (!(root instanceof Element) || root === document.body || root === document.documentElement) {
      return elements;
    }
    if (root.matches("[data-confirm-pulse]")) {
      elements.push(root as HTMLElement);
    }
    if (root.querySelectorAll) {
      for (const element of root.querySelectorAll<HTMLElement>("[data-confirm-pulse]")) {
        if (!elements.includes(element)) {
          elements.push(element);
        }
      }
    }
    return elements;
  }

  function syncPickDockPulse(root: Element | Document): void {
    const dock = root instanceof Element && root.id === "pick-dock" ? root : document.getElementById("pick-dock");
    if (!dock) {
      lastDockPickedCount = null;
      return;
    }
    const raw = dock.getAttribute("data-dock-picked");
    const picked = raw === null ? NaN : Number.parseInt(raw, 10);
    if (!Number.isFinite(picked)) {
      lastDockPickedCount = null;
      return;
    }
    if (lastDockPickedCount !== null && picked !== lastDockPickedCount) {
      triggerConfirmPulse(dock);
    }
    lastDockPickedCount = picked;
  }

  function tapPendingTargets(detail: HtmxEventDetail): HTMLElement[] {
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

  function clearTapPending(entry: PendingTapEntry): void {
    for (const element of entry.targets) {
      element.classList.remove(tapPendingClass);
      element.removeAttribute("aria-busy");
    }
  }

  function handleConfirmPulseSwap(event: HtmxEvent): void {
    const detail = (event && event.detail) || {};
    const xhr = detail.xhr;
    const entry = xhr && typeof xhr === "object" ? pendingTapRequests.get(xhr) : null;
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

  document.body.addEventListener("htmx:beforeRequest", (event: HtmxEvent) => {
    if (event.defaultPrevented) {
      return;
    }
    const detail = (event && event.detail) || {};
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
      pendingTapRequests.set(xhr, { targets, pulsed: false });
    }
  });

  document.body.addEventListener("htmx:afterRequest", (event: HtmxEvent) => {
    const detail = (event && event.detail) || {};
    const xhr = detail.xhr;
    const entry = xhr && typeof xhr === "object" ? pendingTapRequests.get(xhr) : null;
    if (!entry) {
      return;
    }
    if (xhr) pendingTapRequests.delete(xhr);
    clearTapPending(entry);
    if (!detail.successful || entry.pulsed) {
      return;
    }
    // hx-swap="none" mutations have no swapped target, so pulse the control's
    // nearest marked ancestor once the response lands.
    const sources = [detail.elt, detail.target].filter((candidate) => candidate instanceof Element);
    for (const source of sources) {
      const marked = source.closest("[data-confirm-pulse]");
      if (marked) {
        triggerConfirmPulse(marked);
        break;
      }
    }
  });

  // Live hit chance chart leg overlay toggles. Tracks the active leg per slip
  // in memory so 25-second HTMX live swaps keep the selected comparison intact.
  const activeSlipChartOverlays = new Map<string, string>();

  function setToggleButtonClasses(button: Element, pressed: boolean, isChip: boolean): void {
    if (isChip) {
      button.classList.toggle("border-accent", pressed);
      button.classList.toggle("bg-accent-soft", pressed);
      button.classList.toggle("text-ink", pressed);
      button.classList.toggle("border-line-strong", !pressed);
      button.classList.toggle("bg-surface", !pressed);
      button.classList.toggle("text-ink-muted", !pressed);
      return;
    }
    button.classList.toggle("border-accent", pressed);
    button.classList.toggle("bg-accent-soft", pressed);
    button.classList.toggle("border-line", !pressed);
    button.classList.toggle("bg-surface-2", !pressed);
  }

  function applySlipChartOverlay(chart: Element | null): void {
    if (!chart) {
      return;
    }
    const slipID = chart.getAttribute("data-slip-chart");
    if (!slipID) {
      return;
    }

    let selectedLegID = activeSlipChartOverlays.get(slipID) || "";
    if (selectedLegID !== "") {
      const legMatch = chart.querySelector(`[data-overlay-leg="${escapeAttrValue(selectedLegID)}"]`);
      if (!legMatch) {
        selectedLegID = "";
        activeSlipChartOverlays.delete(slipID);
      }
    }

    const autoGroup = chart.querySelector('[data-chart-mode="auto"]');
    const overlayGroup = chart.querySelector('[data-chart-mode="overlay"]');
    if (autoGroup) {
      autoGroup.toggleAttribute("hidden", selectedLegID !== "");
    }
    if (overlayGroup) {
      overlayGroup.toggleAttribute("hidden", selectedLegID === "");
    }

    for (const legGroup of chart.querySelectorAll<HTMLElement>("[data-overlay-leg]")) {
      legGroup.toggleAttribute("hidden", legGroup.getAttribute("data-overlay-leg") !== selectedLegID);
    }

    const yMax = chart.querySelector("[data-chart-ymax]");
    if (yMax) {
      const autoMax = chart.getAttribute("data-auto-max") || "100";
      yMax.textContent = selectedLegID !== "" ? "0\u2013100%" : `0\u2013${autoMax}%`;
    }

    const legend = chart.querySelector("[data-chart-legend]");
    if (legend) {
      const activeLeg = selectedLegID
        ? chart.querySelector(`[data-overlay-leg="${escapeAttrValue(selectedLegID)}"]`)
        : null;
      if (activeLeg) {
        const labelEl = legend.querySelector("[data-chart-legend-label]");
        const swatchEl = legend.querySelector("[data-chart-legend-swatch]");
        const legLabel = activeLeg.getAttribute("data-leg-label") || "";
        const legChance = activeLeg.getAttribute("data-leg-chance") || "";
        const legStroke = activeLeg.getAttribute("data-leg-stroke") || "";
        if (labelEl) {
          labelEl.textContent = legChance ? `${legLabel} ${legChance}` : legLabel;
        }
        if (swatchEl) {
          swatchEl.className = `inline-block w-3 shrink-0 border-t-2 border-dashed border-current ${legStroke}`;
        }
        legend.classList.remove("hidden");
        legend.classList.add("inline-flex");
      } else {
        legend.classList.add("hidden");
        legend.classList.remove("inline-flex");
      }
    }

    hideChartScrub(chart);

    const buttons = document.querySelectorAll(`[data-chart-toggle-leg][data-chart-slip="${escapeAttrValue(slipID)}"]`);
    for (const button of buttons) {
      const buttonLegID = button.getAttribute("data-chart-toggle-leg") || "";
      const pressed = buttonLegID === selectedLegID;
      button.setAttribute("aria-pressed", pressed ? "true" : "false");
      setToggleButtonClasses(button, pressed, chart.contains(button));
    }
  }

  let activeScrubChart: Element | null = null;
  let activeScrubPointerId: number | null = null;

  function parseScrubPoints(raw: string | null): ScrubPoint[] {
    if (!raw) {
      return [];
    }
    try {
      const parsed = parseJSON(raw);
      return Array.isArray(parsed) ? (parsed as ScrubPoint[]) : [];
    } catch {
      return [];
    }
  }

  function getChartScrubPoints(chart: Element): ScrubData {
    const slipID = chart.getAttribute("data-slip-chart") || "";
    const selectedLegID = activeSlipChartOverlays.get(slipID) || "";
    if (selectedLegID !== "") {
      const legGroup = chart.querySelector(`[data-overlay-leg="${escapeAttrValue(selectedLegID)}"]`);
      if (legGroup) {
        const legPoints = parseScrubPoints(legGroup.getAttribute("data-leg-points"));
        if (legPoints.length > 0) {
          return { points: legPoints, useFullY: true, strokeClass: legGroup.getAttribute("data-leg-stroke") || "" };
        }
      }
    }
    return {
      points: parseScrubPoints(chart.getAttribute("data-chart-points")),
      useFullY: selectedLegID !== "",
      strokeClass: "",
    };
  }

  function findNearestScrubPoint(points: ScrubPoint[], targetX: number): ScrubPoint {
    let lo = 0;
    let hi = points.length - 1;
    while (lo < hi) {
      const mid = (lo + hi) >> 1;
      if (points[mid].x < targetX) {
        lo = mid + 1;
      } else {
        hi = mid;
      }
    }
    if (lo > 0 && Math.abs(points[lo - 1].x - targetX) <= Math.abs(points[lo].x - targetX)) {
      return points[lo - 1];
    }
    return points[lo];
  }

  function clientXToChartX(svg: Element, clientX: number): number {
    const rect = svg.getBoundingClientRect();
    if (!rect || rect.width <= 0) {
      return 0;
    }
    const ratio = Math.max(0, Math.min(1, (clientX - rect.left) / rect.width));
    return ratio * 320;
  }

  function formatScrubReadout(pt: ScrubPoint): string {
    const timeOrClock = pt.clockLabel || pt.timeLabel || "";
    let chance = `${pt.probPct}%`;
    if (pt.deltaPct) {
      chance += ` (${pt.deltaPct})`;
    }
    const parts = [];
    if (timeOrClock) {
      parts.push(timeOrClock);
    }
    parts.push(chance);
    if (pt.eventNote) {
      parts.push(pt.eventNote);
    }
    return parts.join(" \u00b7 ");
  }

  function showChartScrub(chart: Element | null, clientX: number): void {
    if (!chart) {
      return;
    }
    const svg = chart.querySelector("svg");
    const scrubGroup = chart.querySelector("[data-chart-scrub]");
    const scrubLine = chart.querySelector("[data-chart-scrub-line]");
    const scrubDot = chart.querySelector("[data-chart-scrub-dot]");
    const readout = chart.querySelector("[data-chart-readout]");
    if (!svg || !scrubGroup || !scrubLine || !scrubDot) {
      return;
    }

    const { points, useFullY, strokeClass } = getChartScrubPoints(chart);
    if (!points || points.length === 0) {
      return;
    }

    const x = clientXToChartX(svg, clientX);
    const pt = findNearestScrubPoint(points, x);
    if (!pt) {
      return;
    }

    if (!scrubDot.hasAttribute("data-default-class")) {
      scrubDot.setAttribute("data-default-class", scrubDot.getAttribute("class") || "");
    }
    const defaultClass = scrubDot.getAttribute("data-default-class") || "";
    scrubDot.setAttribute("class", strokeClass || defaultClass);

    const y = useFullY ? pt.fullY : typeof pt.autoY === "number" ? pt.autoY : pt.fullY;

    const px = pt.x.toFixed(1);
    const py = y.toFixed(1);
    scrubLine.setAttribute("x1", px);
    scrubLine.setAttribute("x2", px);
    scrubDot.setAttribute("cx", px);
    scrubDot.setAttribute("cy", py);
    scrubGroup.removeAttribute("hidden");

    if (readout) {
      readout.textContent = formatScrubReadout(pt);
    }
  }

  function hideChartScrub(chart: Element | null): void {
    if (!chart) {
      return;
    }
    const scrubGroup = chart.querySelector("[data-chart-scrub]");
    if (scrubGroup) {
      scrubGroup.setAttribute("hidden", "");
    }
    const readout = chart.querySelector("[data-chart-readout]");
    if (readout) {
      readout.textContent = "";
    }
  }

  function restoreSlipChartOverlays(root: Element | Document | null): void {
    activeScrubChart = null;
    activeScrubPointerId = null;
    const scope: ParentNode = root instanceof Element || root instanceof Document ? root : document;
    if (scope instanceof Element && scope.matches("[data-slip-chart]")) {
      applySlipChartOverlay(scope);
    }
    for (const chart of scope.querySelectorAll<HTMLElement>("[data-slip-chart]")) {
      applySlipChartOverlay(chart);
    }
  }

  document.addEventListener("pointerdown", (event) => {
    const pointerTarget = event.target instanceof Element ? event.target : null;
    const svg = pointerTarget ? pointerTarget.closest("[data-slip-chart] svg") : null;
    if (!svg) {
      return;
    }
    const chart = svg.closest("[data-slip-chart]");
    if (!chart) {
      return;
    }
    activeScrubChart = chart;
    activeScrubPointerId = event.pointerId;
    showChartScrub(chart, event.clientX);
  });

  document.addEventListener("pointermove", (event) => {
    if (activeScrubChart && event.pointerId === activeScrubPointerId) {
      showChartScrub(activeScrubChart, event.clientX);
      return;
    }
    if (event.pointerType === "mouse" && !activeScrubChart) {
      const pointerTarget = event.target instanceof Element ? event.target : null;
      const svg = pointerTarget ? pointerTarget.closest("[data-slip-chart] svg") : null;
      if (svg) {
        const chart = svg.closest("[data-slip-chart]");
        if (chart) {
          showChartScrub(chart, event.clientX);
        }
      }
    }
  });

  function clearActiveScrub(event: PointerEvent): void {
    if (!activeScrubChart || event.pointerId !== activeScrubPointerId) {
      return;
    }
    hideChartScrub(activeScrubChart);
    activeScrubChart = null;
    activeScrubPointerId = null;
  }

  document.addEventListener("pointerup", clearActiveScrub);
  document.addEventListener("pointercancel", clearActiveScrub);

  document.addEventListener("pointerout", (event) => {
    if (event.pointerType !== "mouse" || activeScrubChart) {
      return;
    }
    const pointerTarget = event.target instanceof Element ? event.target : null;
    const svg = pointerTarget ? pointerTarget.closest("[data-slip-chart] svg") : null;
    if (!svg) {
      return;
    }
    if (event.relatedTarget instanceof Node && svg.contains(event.relatedTarget)) {
      return;
    }
    const chart = svg.closest("[data-slip-chart]");
    if (chart) {
      hideChartScrub(chart);
    }
  });

  document.addEventListener("click", (event) => {
    const chartTarget = event.target instanceof Element ? event.target : null;
    const toggle = chartTarget ? chartTarget.closest("[data-chart-toggle-leg][data-chart-slip]") : null;
    if (!toggle) {
      return;
    }

    const slipID = toggle.getAttribute("data-chart-slip");
    if (!slipID) {
      return;
    }
    const legID = toggle.getAttribute("data-chart-toggle-leg") || "";
    const current = activeSlipChartOverlays.get(slipID) || "";
    const next = legID === "" || current === legID ? "" : legID;
    if (next === "") {
      activeSlipChartOverlays.delete(slipID);
    } else {
      activeSlipChartOverlays.set(slipID, next);
    }

    for (const chart of document.querySelectorAll(`[data-slip-chart="${escapeAttrValue(slipID)}"]`)) {
      applySlipChartOverlay(chart);
    }
  });

  // Record Book inline SVG chart point inspector. One delegated handler serves
  // every [data-record-chart] card on /record and /record/members/{id} so
  // full-page loads and HTMX swaps work without per-chart init hooks.
  let activeRecordChart: Element | null = null;
  let activeRecordChartPoint: Element | null = null;
  let activeRecordChartPinned = false;

  function recordChartPopover(chart: Element | null): HTMLElement | null {
    return chart ? chart.querySelector<HTMLElement>("[data-chart-popover]") : null;
  }

  function recordChartFinePointer(event: PointerEvent): boolean {
    if (event.pointerType !== "mouse") {
      return false;
    }
    if (typeof window.matchMedia !== "function") {
      return true;
    }
    return window.matchMedia("(hover: hover) and (pointer: fine)").matches;
  }

  function renderRecordChartPopover(popover: Element, point: Element): void {
    const title = (point.getAttribute("data-title") || "").trim();
    const subtitle = (point.getAttribute("data-subtitle") || "").trim();
    const href = (point.getAttribute("data-href") || "").trim();

    popover.replaceChildren();

    if (title) {
      const heading = document.createElement("p");
      heading.className = "font-semibold text-ink leading-snug";
      heading.textContent = title;
      popover.appendChild(heading);
    }

    if (subtitle) {
      const detail = document.createElement("p");
      detail.className = title ? "mt-0.5 text-ink-muted leading-snug" : "text-ink-muted leading-snug";
      detail.textContent = subtitle;
      popover.appendChild(detail);
    }

    if (href && href.startsWith("/")) {
      const link = document.createElement("a");
      link.href = href;
      link.className =
        "mt-1.5 inline-flex items-center font-medium text-ink underline decoration-accent decoration-2 underline-offset-2 hover:text-ink-muted";
      link.textContent = "View \u2192";
      popover.appendChild(link);
    }
  }

  function positionRecordChartPopover(chart: Element, popover: HTMLElement, point: Element): void {
    const chartRect = chart.getBoundingClientRect();
    const target = point.querySelector("circle:nth-of-type(2)") || point;
    const dotRect = target.getBoundingClientRect();
    if (!chartRect.width || !chartRect.height) {
      return;
    }

    popover.style.left = "0px";
    popover.style.top = "0px";
    const popWidth = popover.offsetWidth || 0;
    const popHeight = popover.offsetHeight || 0;
    const pad = 8;
    const gap = 10;

    const dotCenterX = dotRect.left - chartRect.left + dotRect.width / 2;
    const dotTop = dotRect.top - chartRect.top;
    const dotBottom = dotRect.bottom - chartRect.top;

    let left = dotCenterX - popWidth / 2;
    const maxLeft = Math.max(pad, chartRect.width - popWidth - pad);
    left = Math.max(pad, Math.min(left, maxLeft));

    let top = dotTop - popHeight - gap;
    if (top < pad) {
      top = dotBottom + gap;
    }
    const maxTop = Math.max(pad, chartRect.height - popHeight - pad);
    top = Math.max(pad, Math.min(top, maxTop));

    popover.style.left = `${Math.round(left)}px`;
    popover.style.top = `${Math.round(top)}px`;
  }

  function closeRecordChartPopover(chart: Element | null | undefined = activeRecordChart): void {
    if (activeRecordChartPoint && (!chart || chart === activeRecordChart)) {
      activeRecordChartPoint.classList.remove("is-active");
      activeRecordChartPoint.setAttribute("aria-expanded", "false");
    }
    const popover = recordChartPopover(chart);
    if (popover) {
      popover.hidden = true;
      popover.style.left = "";
      popover.style.top = "";
    }
    if (!chart || chart === activeRecordChart) {
      activeRecordChart = null;
      activeRecordChartPoint = null;
      activeRecordChartPinned = false;
    }
  }

  function openRecordChartPoint(chart: Element, point: Element, { pinned = false }: { pinned?: boolean } = {}): void {
    const popover = recordChartPopover(chart);
    if (!popover || !point) {
      return;
    }
    if (activeRecordChartPoint && activeRecordChartPoint !== point) {
      activeRecordChartPoint.classList.remove("is-active");
      activeRecordChartPoint.setAttribute("aria-expanded", "false");
    }
    if (activeRecordChart && activeRecordChart !== chart) {
      closeRecordChartPopover(activeRecordChart);
    }

    activeRecordChart = chart;
    activeRecordChartPoint = point;
    activeRecordChartPinned = pinned;
    point.classList.add("is-active");
    point.setAttribute("aria-expanded", "true");

    renderRecordChartPopover(popover, point);
    popover.hidden = false;
    positionRecordChartPopover(chart, popover, point);
  }

  document.addEventListener("click", (event) => {
    const target = event.target instanceof Element ? event.target : null;
    if (target && target.closest("[data-chart-popover]")) {
      return;
    }

    const point = target ? target.closest("[data-chart-point]") : null;
    const chart = point ? point.closest("[data-record-chart]") : null;
    if (chart && point) {
      if (activeRecordChartPoint === point && activeRecordChartPinned) {
        closeRecordChartPopover(chart);
      } else {
        openRecordChartPoint(chart, point, { pinned: true });
      }
      return;
    }

    if (activeRecordChart) {
      closeRecordChartPopover(activeRecordChart);
    }
  });

  document.addEventListener(
    "pointerenter",
    (event) => {
      if (!recordChartFinePointer(event)) {
        return;
      }
      const target = event.target instanceof Element ? event.target : null;
      const point = target ? target.closest("[data-chart-point]") : null;
      const chart = point ? point.closest("[data-record-chart]") : null;
      if (!chart || !point) {
        return;
      }
      if (activeRecordChartPoint === point && activeRecordChartPinned) {
        return;
      }
      openRecordChartPoint(chart, point, { pinned: false });
    },
    { capture: true },
  );

  document.addEventListener(
    "pointerleave",
    (event) => {
      if (!recordChartFinePointer(event) || !activeRecordChart || activeRecordChartPinned) {
        return;
      }
      const target = event.target instanceof Element ? event.target : null;
      if (target !== activeRecordChart) {
        return;
      }
      const related = event.relatedTarget instanceof Node ? event.relatedTarget : null;
      if (related && activeRecordChart.contains(related)) {
        return;
      }
      closeRecordChartPopover(activeRecordChart);
    },
    { capture: true },
  );

  document.addEventListener("focusin", (event) => {
    const target = event.target instanceof Element ? event.target : null;
    const point = target ? target.closest("[data-chart-point]") : null;
    const chart = point ? point.closest("[data-record-chart]") : null;
    if (!chart || !point) {
      return;
    }
    const keepPinned = activeRecordChartPoint === point && activeRecordChartPinned;
    openRecordChartPoint(chart, point, { pinned: keepPinned });
  });

  document.addEventListener("focusout", (event) => {
    if (!activeRecordChart || activeRecordChartPinned) {
      return;
    }
    const related = event.relatedTarget instanceof Node ? event.relatedTarget : null;
    if (related && activeRecordChart.contains(related)) {
      return;
    }
    closeRecordChartPopover(activeRecordChart);
  });

  document.addEventListener("keydown", (event) => {
    const target = event.target instanceof Element ? event.target : null;
    if (event.key === "Escape" && activeRecordChart) {
      const point = activeRecordChartPoint;
      const chart = activeRecordChart;
      closeRecordChartPopover(chart);
      if (point && document.activeElement && chart.contains(document.activeElement)) {
        (point as HTMLElement).focus();
      }
      return;
    }

    if (event.key === "Enter" || event.key === " ") {
      const point = target ? target.closest("[data-chart-point]") : null;
      const chart = point ? point.closest("[data-record-chart]") : null;
      if (!chart || !point) {
        return;
      }
      event.preventDefault();
      if (activeRecordChartPoint === point && activeRecordChartPinned) {
        closeRecordChartPopover(chart);
      } else {
        openRecordChartPoint(chart, point, { pinned: true });
      }
    }
  });

  document.addEventListener("htmx:beforeSwap", () => {
    if (activeRecordChart) {
      closeRecordChartPopover(activeRecordChart);
    }
  });

  window.addEventListener("resize", () => {
    if (!activeRecordChart || !activeRecordChart.isConnected || !activeRecordChartPoint) {
      if (activeRecordChart) {
        closeRecordChartPopover();
      }
      return;
    }
    const popover = recordChartPopover(activeRecordChart);
    if (popover && !popover.hidden) {
      positionRecordChartPopover(activeRecordChart, popover, activeRecordChartPoint);
    }
  });

  // Research chart interactions: bar tap/hover column highlights, team form
  // detail strips, correlated-stat SVG overlays on the player Game Log, and the
  // team page Margin/Total and EPA Matchup/Overall switches. Delegated listeners
  // keep HTMX market/window swaps interactive without per-chart init hooks.
  let activeResearchBar: Element | null = null;
  let activeResearchBarPinned = false;

  function researchBarFinePointer(event: PointerEvent): boolean {
    if (event.pointerType !== "mouse") {
      return false;
    }
    if (typeof window.matchMedia !== "function") {
      return true;
    }
    return window.matchMedia("(hover: hover) and (pointer: fine)").matches;
  }

  function researchBarChips(bar: Element): string[] {
    const chips: string[] = [];
    const add = (text: string | null | undefined) => {
      const trimmed = (text || "").trim();
      if (trimmed && !chips.includes(trimmed)) {
        chips.push(trimmed);
      }
    };
    add(bar.getAttribute("data-bar-opponent"));
    add(bar.getAttribute("data-bar-def-overall"));
    add(bar.getAttribute("data-bar-def-pos"));
    add(bar.getAttribute("data-bar-weather"));
    add(bar.getAttribute("data-bar-meta"));
    add(bar.getAttribute("data-bar-own-line"));
    for (const value of bar.querySelectorAll<HTMLElement>("[data-bar-correlated]")) {
      const label = value.getAttribute("data-bar-correlated-label") || "";
      const display = (value.textContent || "").trim();
      if (display) {
        add(label ? `${label} ${display}` : display);
      }
    }
    return chips;
  }

  function resetResearchBarStrip(strip: HTMLElement | null): void {
    if (!strip) {
      return;
    }
    strip.replaceChildren();
    const emptyAttr = strip.getAttribute("data-bar-detail-empty");
    const emptyText = emptyAttr === null ? "Hover or tap a game bar to inspect" : emptyAttr;
    strip.classList.remove("border-accent/50", "bg-accent-soft", "text-ink");
    strip.classList.add("border-line", "bg-surface", "text-ink-subtle");
    if (!emptyText) {
      strip.hidden = true;
      return;
    }
    strip.hidden = false;
    const placeholder = document.createElement("span");
    placeholder.textContent = emptyText;
    strip.appendChild(placeholder);
  }

  function renderResearchBarStrip(scope: Element | null, bar: Element | null): void {
    const strip = scope ? scope.querySelector<HTMLElement>("[data-bar-detail-strip]") : null;
    if (!strip || !bar) {
      return;
    }
    const title = (bar.getAttribute("data-bar-title") || "").trim();
    const chips = researchBarChips(bar).filter((chip) => !title.includes(chip));
    if (!title && chips.length === 0) {
      resetResearchBarStrip(strip);
      return;
    }
    strip.hidden = false;
    strip.replaceChildren();
    if (title) {
      const heading = document.createElement("span");
      heading.className = "w-full font-semibold text-ink";
      heading.textContent = title;
      strip.appendChild(heading);
    }
    for (const chip of chips) {
      const item = document.createElement("span");
      item.className = "rounded border border-line bg-surface px-1.5 py-0.5";
      item.textContent = chip;
      strip.appendChild(item);
    }
    strip.classList.remove("border-line", "bg-surface", "text-ink-subtle");
    strip.classList.add("border-accent/50", "bg-accent-soft", "text-ink");
  }

  function setResearchBarActive(bar: Element | null, active: boolean): void {
    if (!bar) {
      return;
    }
    bar.classList.toggle("is-active", active);
    bar.setAttribute("aria-expanded", active ? "true" : "false");
    const scope = bar.closest("[data-bar-group]") || bar.closest("[data-bar-detail-scope]");
    if (!scope) {
      return;
    }
    const bars = Array.from(scope.querySelectorAll("[data-bar-inspect]"));
    const index = bars.indexOf(bar);
    if (index < 0) {
      return;
    }
    for (const row of scope.querySelectorAll<HTMLElement>("[data-chart-cols]")) {
      if (row.hasAttribute("data-player-chart-plot")) {
        continue;
      }
      const cell = row.children[index];
      if (cell) {
        cell.classList.toggle("is-bar-highlight", active);
      }
    }
  }

  let researchBarLeaveTimer: number | null = null;

  function cancelResearchBarLeave() {
    if (researchBarLeaveTimer !== null) {
      window.clearTimeout(researchBarLeaveTimer);
      researchBarLeaveTimer = null;
    }
  }

  function closeResearchBar(bar: Element | null | undefined = activeResearchBar): void {
    cancelResearchBarLeave();
    if (!bar) {
      activeResearchBar = null;
      activeResearchBarPinned = false;
      return;
    }
    const scope = bar.closest("[data-bar-detail-scope]");
    setResearchBarActive(bar, false);
    if (scope) {
      resetResearchBarStrip(scope.querySelector("[data-bar-detail-strip]"));
    }
    if (activeResearchBar === bar) {
      activeResearchBar = null;
      activeResearchBarPinned = false;
    }
  }

  function openResearchBar(bar: Element | null, { pinned = false }: { pinned?: boolean } = {}): void {
    cancelResearchBarLeave();
    const scope = bar ? bar.closest("[data-bar-detail-scope]") : null;
    if (!scope) {
      return;
    }
    if (activeResearchBar && activeResearchBar !== bar) {
      const prevScope = activeResearchBar.closest("[data-bar-detail-scope]");
      setResearchBarActive(activeResearchBar, false);
      if (prevScope && prevScope !== scope) {
        resetResearchBarStrip(prevScope.querySelector("[data-bar-detail-strip]"));
      }
    }
    activeResearchBar = bar;
    activeResearchBarPinned = pinned;
    setResearchBarActive(bar, true);
    renderResearchBarStrip(scope, bar);
  }

  function applyResearchOverlay(chart: Element | null, key: string): void {
    if (!chart) {
      return;
    }
    for (const group of chart.querySelectorAll<HTMLElement>("[data-overlay-series]")) {
      const show = key !== "" && group.getAttribute("data-overlay-series") === key;
      group.toggleAttribute("hidden", !show);
    }
    for (const toggle of chart.querySelectorAll<HTMLElement>("[data-overlay-toggle]")) {
      const pressed = key !== "" && toggle.getAttribute("data-overlay-toggle") === key;
      toggle.setAttribute("aria-pressed", pressed ? "true" : "false");
    }
    chart.setAttribute("data-active-overlay", key);
  }

  function applyTeamFormMode(chart: Element | null, mode: string): void {
    if (!chart) {
      return;
    }
    const panels = Array.from(chart.querySelectorAll<HTMLElement>("[data-team-form-panel]"));
    if (panels.length === 0) {
      return;
    }
    let active = mode;
    if (!panels.some((panel) => panel.getAttribute("data-team-form-panel") === active)) {
      active = panels[0].getAttribute("data-team-form-panel") || "margin";
    }
    for (const panel of panels) {
      const show = panel.getAttribute("data-team-form-panel") === active;
      panel.hidden = !show;
      panel.classList.toggle("hidden", !show);
    }
    for (const toggle of chart.querySelectorAll<HTMLElement>("[data-team-form-toggle]")) {
      const pressed = toggle.getAttribute("data-team-form-toggle") === active;
      toggle.setAttribute("aria-pressed", pressed ? "true" : "false");
    }
    chart.setAttribute("data-active-mode", active);
  }

  function applyEPAView(card: Element | null, view: string): void {
    if (!card) {
      return;
    }
    const panels = Array.from(card.querySelectorAll<HTMLElement>("[data-epa-view-panel]"));
    if (panels.length === 0) {
      return;
    }
    let active = view;
    if (!panels.some((panel) => panel.getAttribute("data-epa-view-panel") === active)) {
      active = panels[0].getAttribute("data-epa-view-panel") || "matchup";
    }
    for (const panel of panels) {
      const show = panel.getAttribute("data-epa-view-panel") === active;
      panel.hidden = !show;
      panel.classList.toggle("hidden", !show);
    }
    for (const toggle of card.querySelectorAll<HTMLElement>("[data-epa-view-toggle]")) {
      const pressed = toggle.getAttribute("data-epa-view-toggle") === active;
      toggle.setAttribute("aria-pressed", pressed ? "true" : "false");
    }
    card.setAttribute("data-epa-view", active);
  }

  function initPlayerChartScroll(root: ParentNode | null): void {
    const scope: ParentNode = root instanceof Element || root instanceof Document ? root : document;
    const charts: HTMLElement[] = [];
    if (scope instanceof HTMLElement && scope.matches("[data-player-chart-scroll]")) {
      charts.push(scope);
    }
    if (scope.querySelectorAll) {
      charts.push(...scope.querySelectorAll<HTMLElement>("[data-player-chart-scroll]"));
    }
    for (const chart of charts) {
      if (!chart || chart.dataset.scrollReady === "true") {
        continue;
      }
      chart.dataset.scrollReady = "true";
      // Open on the most recent games so L5/L10/Season line up on the right
      // when a narrow screen still needs horizontal scrolling.
      chart.scrollLeft = chart.scrollWidth;
    }
  }

  function initResearchCharts(root: Element | Document | null): void {
    const scope: ParentNode = root instanceof Element || root instanceof Document ? root : document;
    initPlayerChartScroll(scope);
    const teamCharts: HTMLElement[] = [];
    if (scope instanceof HTMLElement && scope.matches("[data-team-form-chart]")) {
      teamCharts.push(scope);
    }
    if (scope.querySelectorAll) {
      teamCharts.push(...scope.querySelectorAll<HTMLElement>("[data-team-form-chart]"));
    }
    for (const chart of teamCharts) {
      if (chart.dataset.researchReady === "true") {
        continue;
      }
      chart.dataset.researchReady = "true";
      applyTeamFormMode(chart, chart.getAttribute("data-default-mode") || "margin");
    }

    const epaCards: HTMLElement[] = [];
    if (scope instanceof HTMLElement && scope.matches("[data-epa-card]")) {
      epaCards.push(scope);
    }
    if (scope.querySelectorAll) {
      epaCards.push(...scope.querySelectorAll<HTMLElement>("[data-epa-card]"));
    }
    for (const card of epaCards) {
      if (card.dataset.researchReady === "true") {
        continue;
      }
      card.dataset.researchReady = "true";
      applyEPAView(card, "matchup");
    }

    const overlayCharts: HTMLElement[] = [];
    if (scope instanceof HTMLElement && scope.matches("[data-player-chart-card]")) {
      overlayCharts.push(scope);
    }
    if (scope.querySelectorAll) {
      overlayCharts.push(...scope.querySelectorAll<HTMLElement>("[data-player-chart-card]"));
    }
    const seen = new Set<Element>();
    for (const chart of overlayCharts) {
      if (!chart || seen.has(chart) || !chart.querySelector("[data-overlay-series]")) {
        continue;
      }
      seen.add(chart);
      applyResearchOverlay(chart, chart.getAttribute("data-active-overlay") || "");
    }
  }

  document.addEventListener("click", (event) => {
    const target = event.target instanceof Element ? event.target : null;
    if (!target) {
      return;
    }

    const bar = target.closest("[data-bar-inspect]");
    if (bar) {
      if (activeResearchBar === bar && activeResearchBarPinned) {
        closeResearchBar(bar);
      } else {
        openResearchBar(bar, { pinned: true });
      }
      return;
    }

    const overlayToggle = target.closest<HTMLElement>("[data-overlay-toggle]");
    if (overlayToggle && !(overlayToggle as HTMLButtonElement).disabled) {
      const chart = overlayToggle.closest("[data-player-chart-card]");
      if (chart) {
        const key = overlayToggle.getAttribute("data-overlay-toggle") || "";
        const current = chart.getAttribute("data-active-overlay") || "";
        applyResearchOverlay(chart, current === key ? "" : key);
      }
      if (activeResearchBar) {
        closeResearchBar(activeResearchBar);
      }
      return;
    }

    const teamToggle = target.closest("[data-team-form-toggle]");
    if (teamToggle) {
      const chart = teamToggle.closest("[data-team-form-chart]");
      const mode = teamToggle.getAttribute("data-team-form-toggle") || "";
      if (chart) {
        applyTeamFormMode(chart, mode);
      }
      if (activeResearchBar) {
        closeResearchBar(activeResearchBar);
      }
      return;
    }

    const epaToggle = target.closest("[data-epa-view-toggle]");
    if (epaToggle) {
      const card = epaToggle.closest("[data-epa-card]");
      const view = epaToggle.getAttribute("data-epa-view-toggle") || "";
      if (card) {
        applyEPAView(card, view);
      }
      return;
    }

    if (activeResearchBar && !target.closest("[data-bar-detail-strip]")) {
      closeResearchBar(activeResearchBar);
    }
  });

  document.addEventListener(
    "pointerenter",
    (event) => {
      if (!researchBarFinePointer(event)) {
        return;
      }
      const target = event.target instanceof Element ? event.target : null;
      if (target && target.closest("[data-bar-detail-strip]")) {
        cancelResearchBarLeave();
        return;
      }
      const bar = target ? target.closest("[data-bar-inspect]") : null;
      if (!bar) {
        return;
      }
      if (activeResearchBar === bar && activeResearchBarPinned) {
        return;
      }
      openResearchBar(bar, { pinned: false });
    },
    { capture: true },
  );

  document.addEventListener(
    "pointerleave",
    (event) => {
      if (!researchBarFinePointer(event) || !activeResearchBar || activeResearchBarPinned) {
        return;
      }
      const target = event.target instanceof Element ? event.target : null;
      const scope = target ? target.closest("[data-bar-detail-scope]") : null;
      if (!scope || !scope.contains(activeResearchBar)) {
        return;
      }
      const related = event.relatedTarget instanceof Node ? event.relatedTarget : null;
      if (related && scope.contains(related)) {
        return;
      }
      cancelResearchBarLeave();
      const barToClose = activeResearchBar;
      researchBarLeaveTimer = window.setTimeout(() => {
        researchBarLeaveTimer = null;
        if (activeResearchBar === barToClose && !activeResearchBarPinned) {
          closeResearchBar(barToClose);
        }
      }, 150);
    },
    { capture: true },
  );

  document.addEventListener("focusin", (event) => {
    const target = event.target instanceof Element ? event.target : null;
    const bar = target ? target.closest("[data-bar-inspect]") : null;
    if (!bar) {
      return;
    }
    if (activeResearchBar === bar && activeResearchBarPinned) {
      return;
    }
    openResearchBar(bar, { pinned: false });
  });

  document.addEventListener("focusout", (event) => {
    if (!activeResearchBar || activeResearchBarPinned) {
      return;
    }
    const related = event.relatedTarget instanceof Node ? event.relatedTarget : null;
    const scope = activeResearchBar.closest("[data-bar-detail-scope]");
    if (related && scope && scope.contains(related)) {
      return;
    }
    closeResearchBar(activeResearchBar);
  });

  document.addEventListener("keydown", (event) => {
    if (event.key !== "Escape" || !activeResearchBar) {
      return;
    }
    const bar = activeResearchBar;
    (bar as HTMLElement).focus();
    closeResearchBar(bar);
  });

  document.addEventListener("htmx:beforeSwap", () => {
    if (activeResearchBar) {
      closeResearchBar(activeResearchBar);
    }
  });

  // Navigation trail. The header renders either a home button on a main screen or
  // a back arrow on an inner screen. The server sets the arrow's parent link as a
  // plain href, so it works without this script. This module keeps a short trail
  // of screens for the tab so the arrow returns to the screen the person came
  // from, and remembers filters added by in-place HTMX navigation.
  const navigationTrailKey = "pc_trail";
  const navigationTrailLimit = 20;

  // trailURL keeps only same-site paths. A stored value must begin with one slash,
  // never two or a backslash, and contain no control characters.
  function trailURL(value: unknown): string {
    if (typeof value !== "string" || !value.startsWith("/")) {
      return "";
    }
    if (value.includes("\\")) {
      return "";
    }
    if (value.charAt(1) === "/") {
      return "";
    }
    for (let i = 0; i < value.length; i += 1) {
      const code = value.charCodeAt(i);
      if (code < 0x20 || code === 0x7f) {
        return "";
      }
    }
    return value;
  }

  function readNavigationTrail(): TrailEntry[] | null {
    try {
      const raw = sessionStorage.getItem(navigationTrailKey);
      if (!raw) {
        return [];
      }
      const parsed = parseJSON(raw);
      if (!Array.isArray(parsed)) {
        return null;
      }
      const trail: TrailEntry[] = [];
      for (const entry of parsed) {
        if (!isRecord(entry) || typeof entry.path !== "string" || typeof entry.url !== "string") {
          continue;
        }
        const url = trailURL(entry.url);
        if (!url || !entry.path.startsWith("/")) {
          continue;
        }
        trail.push({ path: entry.path, url });
      }
      return trail;
    } catch {
      return null;
    }
  }

  function writeNavigationTrail(trail: TrailEntry[]): void {
    try {
      sessionStorage.setItem(navigationTrailKey, JSON.stringify(trail));
    } catch {
      // A browser that blocks storage keeps the server's parent link.
    }
  }

  function clearNavigationTrail() {
    try {
      sessionStorage.removeItem(navigationTrailKey);
    } catch {
      // Ignore storage errors.
    }
  }

  function currentTrailScreen() {
    const pathname = window.location.pathname;
    const url = pathname + window.location.search;
    // Every bet shares /build/bet and differs only by query, so two bets are
    // two screens. Screens that change filters in place stay keyed by pathname.
    const path = pathname === "/build/bet" ? url : pathname;
    return { path, url };
  }

  function setBackHref(link: Element | null, value: string): boolean {
    const url = trailURL(value);
    if (!link || !url) {
      return false;
    }
    link.setAttribute("href", url);
    return true;
  }

  function initNavigationTrail() {
    const header = document.querySelector("[data-app-header]");
    if (!header) {
      clearNavigationTrail();
      return;
    }

    const back = header.querySelector("[data-back]");
    const current = currentTrailScreen();
    if (!back) {
      writeNavigationTrail([current]);
      return;
    }

    const trail = readNavigationTrail();
    if (trail === null) {
      return;
    }

    if (document.querySelector("[data-trail-skip]")) {
      const previous = trail[trail.length - 1];
      if (previous && previous.path !== current.path) {
        setBackHref(back, previous.url);
      }
      return;
    }

    const existing = trail.findIndex((entry) => entry.path === current.path);
    let previous: TrailEntry | null;
    if (existing >= 0) {
      trail.length = existing + 1;
      trail[existing] = current;
      previous = existing > 0 ? trail[existing - 1] : null;
    } else {
      trail.push(current);
      if (trail.length > navigationTrailLimit) {
        trail.splice(0, trail.length - navigationTrailLimit);
      }
      previous = trail.length > 1 ? trail[trail.length - 2] : null;
    }

    writeNavigationTrail(trail);
    if (previous) {
      setBackHref(back, previous.url);
    }
  }

  // A screen whose URL changes in place (pick board or Research filters) should
  // come back with the filters last used. Update its saved URL when HTMX pushes
  // history and again as the page leaves.
  function updateNavigationTrailURL() {
    if (!document.querySelector("[data-app-header]") || document.querySelector("[data-trail-skip]")) {
      return;
    }
    const trail = readNavigationTrail();
    if (!trail || trail.length === 0) {
      return;
    }
    const current = currentTrailScreen();
    const index = trail.findIndex((entry) => entry.path === current.path);
    if (index === -1 || trail[index].url === current.url) {
      return;
    }
    trail[index].url = current.url;
    writeNavigationTrail(trail);
  }

  // Following the server parent from a screen with no earlier trail entry must
  // not leave the child behind as the parent's previous screen, or Back would
  // bounce between the two. Drop the current screen first so the parent starts a
  // fresh entry and keeps its own parent link.
  document.addEventListener("click", (event) => {
    if (
      event.defaultPrevented ||
      event.button !== 0 ||
      event.metaKey ||
      event.ctrlKey ||
      event.shiftKey ||
      event.altKey
    ) {
      return;
    }
    const back = event.target instanceof Element ? event.target.closest("[data-back]") : null;
    if (!back || ((back as HTMLAnchorElement).target && (back as HTMLAnchorElement).target !== "_self")) {
      return;
    }
    const trail = readNavigationTrail();
    if (!trail) {
      return;
    }
    const current = currentTrailScreen();
    const index = trail.findIndex((entry) => entry.path === current.path);
    if (index === -1) {
      return;
    }
    trail.length = index;
    writeNavigationTrail(trail);
  });

  document.body.addEventListener("htmx:pushedIntoHistory", updateNavigationTrailURL);
  window.addEventListener("pagehide", updateNavigationTrailURL);

  if (document.readyState === "loading") {
    document.addEventListener("DOMContentLoaded", initNavigationTrail, { once: true });
  } else {
    initNavigationTrail();
  }

  // Bankroll previews. The /bankroll page renders the saved Kelly ladder,
  // horizon budget, and limit bar server-side; these helpers redraw the same
  // math locally as the person edits a form or a stake so no request is needed.
  // Every number matches internal/bankroll.
  function bankrollFormatDollars(amount: number): string {
    if (!Number.isFinite(amount)) {
      return "";
    }
    const negative = amount < 0;
    const cents = Math.round(Math.abs(amount) * 100);
    const value = cents % 100 === 0 ? `$${Math.trunc(cents / 100)}` : `$${(cents / 100).toFixed(2)}`;
    return negative ? `-${value}` : value;
  }

  function bankrollRoundFriendly(amount: number, available: number): number {
    if (!(available > 0) || !Number.isFinite(available)) {
      return 0;
    }
    if (!(amount > 0) || !Number.isFinite(amount)) {
      amount = 0;
    }
    const capped = Math.min(amount, available);
    let step = 0.5;
    if (capped >= 5 && capped <= 50) {
      step = 1;
    } else if (capped > 50) {
      step = 5;
    }
    let rounded = Math.round(capped / step) * step;
    const floor = Math.min(1, available);
    if (rounded < floor) {
      rounded = floor;
    }
    if (rounded > available) {
      rounded = available;
    }
    return Math.round(rounded * 100) / 100;
  }

  function bankrollFormatUnits(units: number): string {
    if (!(units > 0) || !Number.isFinite(units)) {
      return "";
    }
    const rounded = Math.round(units * 100) / 100;
    if (Math.abs(rounded * 10 - Math.round(rounded * 10)) < 1e-9) {
      return `${rounded.toFixed(1)}u`;
    }
    return `${rounded.toFixed(2)}u`;
  }

  function bankrollPeriodTitle(period: string): string {
    return period ? period.charAt(0).toUpperCase() + period.slice(1) : "";
  }

  function bankrollKellyScale(probability: number, boost: number): number {
    const qOverP = (1 - probability) / probability;
    let scale = Math.min(Math.max(1 / Math.sqrt(Math.max(qOverP, 1)), 0.15), 1);
    if (boost > 0) {
      scale = Math.min(scale * (1 + Math.min(boost, 100) / 250), 1.25);
    }
    return scale;
  }

  function bankrollConviction(value: ConvictionInput | null | undefined): ResolvedConviction {
    if (!value) {
      return { rated: 0, vibes: 0, playerProb: 0 };
    }
    return {
      rated: Math.max(0, typeof value.rated === "number" && Number.isFinite(value.rated) ? Math.trunc(value.rated) : 0),
      vibes: Math.max(0, typeof value.vibes === "number" && Number.isFinite(value.vibes) ? Math.trunc(value.vibes) : 0),
      playerProb: typeof value.playerProb === "number" && Number.isFinite(value.playerProb) ? value.playerProb : 0,
    };
  }

  function bankrollKelly(
    available: number,
    baseUnitPct: number,
    odds: number,
    fairProb: number,
    boost: number,
    convictionInput?: ConvictionInput | null,
  ): KellyResult {
    if (!(available > 0) || !Number.isFinite(available)) {
      return { amount: 0, label: bankrollFormatDollars(0), note: "" };
    }
    const basePct = Number.isFinite(baseUnitPct) && baseUnitPct > 0 ? baseUnitPct : 5;
    const baseUnit = available * (basePct / 100);
    const decimal = odds > 0 ? 1 + odds / 100 : odds < 0 ? 1 + 100 / -odds : 0;
    let probability = fairProb;
    if (!(probability > 0 && probability < 1)) {
      probability = decimal > 1 ? 1 / decimal : 0.5;
    }
    const conviction = bankrollConviction(convictionInput);
    const marketScale = bankrollKellyScale(probability, boost);
    let scale = marketScale;
    if (conviction.playerProb > 0 && conviction.rated > 0 && marketScale > 0) {
      const blendedProb = Math.min(Math.max(0.75 * probability + 0.25 * conviction.playerProb, 0.01), 0.99);
      const blendedScale = bankrollKellyScale(blendedProb, boost);
      const ratio = Math.min(Math.max(blendedScale / marketScale, 0.75), 1.25);
      scale = marketScale * ratio;
    } else if (conviction.vibes > 0 && conviction.rated === 0) {
      scale = Math.max(marketScale * 0.75, 0.15);
    }
    const marketAmount = bankrollRoundFriendly(Math.min(baseUnit * marketScale, available), available);
    const amount = bankrollRoundFriendly(Math.min(baseUnit * scale, available), available);
    const units = baseUnit > 0 ? bankrollFormatUnits(amount / baseUnit) : "";
    let label = units ? `${bankrollFormatDollars(amount)} · ${units}` : bankrollFormatDollars(amount);
    let note = "";
    const pureVibes = conviction.vibes > 0 && conviction.rated === 0;
    if (pureVibes) {
      if (amount !== marketAmount) {
        note = `Vibes pick — kept light at ${bankrollFormatDollars(amount)} (market-scaled ${bankrollFormatDollars(marketAmount)}).`;
      }
    } else if (amount !== marketAmount) {
      label = `${bankrollFormatDollars(amount)} · market ${bankrollFormatDollars(marketAmount)}, nudged for your read`;
    }
    return { amount, baseUnit, scale, units, label, note };
  }

  function bankrollHorizon(
    available: number,
    weeksLeft: number,
    betsPerWeek: number,
    placed: number,
    convictionInput?: ConvictionInput | null,
  ): HorizonResult {
    const weeks = Math.max(1, Number.isFinite(weeksLeft) ? Math.trunc(weeksLeft) : 1);
    const perWeek = Math.max(1, Number.isFinite(betsPerWeek) ? Math.trunc(betsPerWeek) : 2);
    const already = Math.max(0, Number.isFinite(placed) ? Math.trunc(placed) : 0);
    const safeAvailable = available > 0 && Number.isFinite(available) ? available : 0;
    const remainingBets = Math.max((weeks - 1) * perWeek + Math.max(perWeek - already, 1), 1);
    const weeklyBudget = safeAvailable / weeks;
    const marketAmount = bankrollRoundFriendly(Math.min(safeAvailable / remainingBets, safeAvailable), safeAvailable);
    const conviction = bankrollConviction(convictionInput);
    let amount = marketAmount;
    let note = "";
    if (conviction.vibes > 0 && conviction.rated === 0) {
      amount = bankrollRoundFriendly(Math.min((safeAvailable / remainingBets) * 0.75, safeAvailable), safeAvailable);
      if (amount !== marketAmount) {
        note = `Vibes pick — kept light at ${bankrollFormatDollars(amount)} (market-scaled ${bankrollFormatDollars(marketAmount)}).`;
      }
    }
    const label = `${bankrollFormatDollars(amount)}/bet · ${bankrollFormatDollars(weeklyBudget)}/wk to last ${weeks} ${weeks === 1 ? "wk" : "wks"}`;
    return { amount, weeklyBudget, weeksLeft: weeks, remainingBets, label, note };
  }

  function bankrollLimit(
    used: number,
    limitAmount: number,
    period: string,
    kind: string,
    candidate: number,
    includeHeadroom: boolean,
  ): LimitState {
    const active = period !== "none" && Number.isFinite(limitAmount) && limitAmount > 0 && Number.isFinite(used);
    if (!active) {
      return {
        active: false,
        status: "ok",
        ratio: 0,
        percent: 0,
        width: 0,
        barClass: "bg-positive",
        name: "",
        summary: "No soft limit set.",
        headline: "",
        copy: "",
      };
    }
    const safeCandidate = Number.isFinite(candidate) && candidate > 0 ? candidate : 0;
    const projected = used + safeCandidate;
    const ratio = projected / limitAmount;
    const percent = ratio * 100;
    const status = ratio > 1 ? "over" : ratio >= 0.8 ? "near" : "ok";
    const width = Math.min(Math.max(percent, 0), 100);
    const barClass = status === "over" ? "bg-danger" : status === "near" ? "bg-warning" : "bg-positive";
    const periodLabel = { week: "weekly", month: "monthly", season: "season" }[period] || "";
    const kindLabel = kind === "loss" ? "loss" : "spend";
    const name = `${periodLabel} ${kindLabel} limit`;
    const summary = `${bankrollFormatDollars(projected)} of ${bankrollFormatDollars(limitAmount)} ${name}`;
    let headline = "";
    let copy = "";
    if (ratio > 1) {
      headline = `Heads up: that's ${bankrollFormatDollars(projected - limitAmount)} past your ${name} (${bankrollFormatDollars(projected)} of ${bankrollFormatDollars(limitAmount)}).`;
      copy = headline;
    } else if (ratio >= 0.8) {
      headline = `Heads up: that's ${Math.round(percent)}% of your ${name} (${bankrollFormatDollars(projected)} of ${bankrollFormatDollars(limitAmount)}).`;
      copy = headline;
    } else if (includeHeadroom) {
      copy = `${bankrollFormatDollars(Math.max(limitAmount - projected, 0))} left in your ${name}.`;
    }
    return { active, status, ratio, percent, width, barClass, name, summary, headline, copy };
  }

  function bankrollLimitCopyFor(container: Element | null, candidate: number, includeHeadroom: boolean): string {
    if (!(container instanceof HTMLElement) || container.dataset.limitActive !== "true") {
      return "";
    }
    return bankrollLimit(
      Number.parseFloat(container.dataset.limitUsed || "0"),
      Number.parseFloat(container.dataset.limitAmount || "0"),
      container.dataset.limitPeriod || "",
      container.dataset.limitKind || "spend",
      candidate,
      includeHeadroom,
    ).copy;
  }

  function bankrollInputNumber(amount: number): string {
    if (!Number.isFinite(amount)) {
      return "";
    }
    return String(Math.round(amount * 100) / 100);
  }

  function syncBankrollSettings(form: HTMLFormElement | null): void {
    if (!form) {
      return;
    }
    const available = Number.parseFloat(form.dataset.available || "0");
    const placed = Number.parseInt(form.dataset.placedThisWeek || "0", 10) || 0;

    const modeEl = form.querySelector<HTMLInputElement>('input[name="sizing_mode"]:checked');
    const mode = modeEl ? modeEl.value : "kelly";
    form.querySelectorAll<HTMLElement>("[data-sizing-panel]").forEach((panel) => {
      panel.hidden = panel.getAttribute("data-sizing-panel") !== mode;
    });

    const baseInput = form.querySelector<HTMLInputElement>('input[name="base_unit_pct"]');
    const parsedBase = Number.parseFloat(baseInput?.value || "5");
    const basePct = Number.isFinite(parsedBase) && parsedBase > 0 ? parsedBase : 5;
    form.querySelectorAll<HTMLElement>("[data-base-unit-preset]").forEach((button) => {
      const preset = Number.parseFloat(button.getAttribute("data-base-unit-preset") || "");
      button.setAttribute("aria-pressed", preset === basePct ? "true" : "false");
    });
    form.querySelectorAll<HTMLElement>("[data-kelly-sample]").forEach((row) => {
      const odds = Number.parseInt(row.getAttribute("data-odds") || "", 10);
      const output = row.querySelector("[data-kelly-sample-amount]");
      if (output && Number.isFinite(odds)) {
        output.textContent = bankrollKelly(available, basePct, odds, 0, 0).label;
      }
    });

    const periodEl = form.querySelector<HTMLInputElement>('input[name="horizon_period"]:checked');
    const period = periodEl ? periodEl.value : "week";
    const weeksLeft = Number.parseInt(form.dataset[`weeksLeft${bankrollPeriodTitle(period)}`] || "1", 10) || 1;
    const betsInput = form.querySelector<HTMLInputElement>('input[name="bets_per_week"]');
    const betsPerWeek = Math.max(1, Number.parseInt(betsInput?.value || "2", 10) || 2);
    const horizonPreview = form.querySelector("[data-horizon-preview]");
    if (horizonPreview) {
      horizonPreview.textContent = bankrollHorizon(available, weeksLeft, betsPerWeek, placed).label;
    }

    const limitPeriodEl = form.querySelector<HTMLInputElement>('input[name="limit_period"]:checked');
    const limitPeriod = limitPeriodEl ? limitPeriodEl.value : "none";
    const limitKindEl = form.querySelector<HTMLInputElement>('input[name="limit_kind"]:checked');
    const limitKind = limitKindEl ? limitKindEl.value : "spend";
    const limitInput = form.querySelector<HTMLInputElement>('input[name="limit_amount"]');
    const limitAmount = Number.parseFloat(limitInput?.value || "");
    const used =
      Number.parseFloat(
        form.dataset[`limitUsed${bankrollPeriodTitle(limitPeriod)}${bankrollPeriodTitle(limitKind)}`] || "0",
      ) || 0;
    const limitState = bankrollLimit(used, limitAmount, limitPeriod, limitKind, 0, false);
    const bar = form.querySelector<HTMLElement>("[data-limit-bar]");
    const track = form.querySelector("[data-limit-bar-track]");
    const summary = form.querySelector("[data-limit-summary]");
    const headline = form.querySelector<HTMLElement>("[data-limit-headline]");
    if (bar) {
      bar.style.width = `${limitState.width.toFixed(1)}%`;
      bar.className = `h-full rounded-full transition-colors ${limitState.barClass}`;
    }
    if (track) {
      track.setAttribute("aria-valuenow", String(Math.round(limitState.width)));
    }
    if (summary) {
      summary.textContent = limitState.summary;
    }
    if (headline) {
      headline.textContent = limitState.headline;
      headline.classList.toggle("hidden", !limitState.headline);
    }
  }

  function bankrollWagerConviction(container: HTMLElement): ConvictionInput {
    return {
      rated: Number.parseInt(container.dataset.convictionRated || "0", 10) || 0,
      vibes: Number.parseInt(container.dataset.convictionVibes || "0", 10) || 0,
      playerProb: Number.parseFloat(container.dataset.convictionPlayerProb || "0") || 0,
    };
  }

  function bankrollWagerSuggestion(container: HTMLElement, odds: number, boost: number): KellyResult | HorizonResult {
    const available = Number.parseFloat(container.dataset.available || "0");
    const mode = container.dataset.sizingMode || "kelly";
    const conviction = bankrollWagerConviction(container);
    if (mode === "horizon") {
      const betsPerWeek = Math.max(1, Number.parseInt(container.dataset.betsPerWeek || "2", 10) || 2);
      const placed = Math.max(0, Number.parseInt(container.dataset.betsPlacedThisWeek || "0", 10) || 0);
      const weeksLeft = Math.max(1, Number.parseInt(container.dataset.weeksLeft || "1", 10) || 1);
      return bankrollHorizon(available, weeksLeft, betsPerWeek, placed, conviction);
    }
    const parsedBase = Number.parseFloat(container.dataset.baseUnitPct || "5");
    const basePct = Number.isFinite(parsedBase) && parsedBase > 0 ? parsedBase : 5;
    const fairProb = Number.parseFloat(container.dataset.fairProb || "0");
    return bankrollKelly(available, basePct, odds, fairProb, boost, conviction);
  }

  function syncTrayBankroll(container: Element, stake: number): void {
    if (!(container instanceof Element)) {
      return;
    }
    const note = container.querySelector("[data-tray-bankroll]");
    if (!note) {
      return;
    }
    const copy = bankrollLimitCopyFor(note, stake, true);
    note.textContent = copy;
    note.classList.toggle("hidden", !copy);
  }

  function syncWagerBankroll(form: Element | null): void {
    if (!(form instanceof Element)) {
      return;
    }
    const container = form.querySelector<HTMLElement>("[data-wager-bankroll]");
    if (!container) {
      return;
    }
    const stakeInput = form.querySelector<HTMLInputElement>('input[name="stake"]');
    const oddsInput = form.querySelector<HTMLInputElement>('input[name="odds"]');
    const boostInput = form.querySelector<HTMLInputElement>('input[name="boost"]');
    const feeInput = form.querySelector<HTMLInputElement>('input[name="protection_fee"]');
    const parsedStake = Number.parseFloat(stakeInput?.value || "");
    const stake = Number.isFinite(parsedStake) && parsedStake > 0 ? parsedStake : 0;
    const odds = Number.parseInt(oddsInput?.value || "", 10);
    const parsedBoost = Number.parseFloat(boostInput?.value || "");
    const boost = Number.isFinite(parsedBoost) && parsedBoost > 0 ? parsedBoost : 0;
    const feePct = feeInput && feeInput.checked ? Number.parseFloat(feeInput.value || "0") || 0 : 0;
    const candidate = stake > 0 ? stake + (stake * feePct) / 100 : 0;

    const suggestion = bankrollWagerSuggestion(container, Number.isFinite(odds) ? odds : 0, boost);
    const suggestionEl = container.querySelector("[data-wager-suggestion]");
    if (suggestionEl) {
      suggestionEl.textContent = `Suggested: ${suggestion.label}`;
    }
    const suggestionNoteEl = container.querySelector("[data-wager-suggestion-note]");
    if (suggestionNoteEl) {
      const note = suggestion.note || "";
      suggestionNoteEl.textContent = note;
      suggestionNoteEl.classList.toggle("hidden", !note);
    }
    const useButton = container.querySelector<HTMLElement>("[data-stake-preset]");
    if (useButton) {
      if (suggestion.amount > 0) {
        useButton.hidden = false;
        useButton.textContent = `Use ${bankrollFormatDollars(suggestion.amount)}`;
        useButton.setAttribute("data-stake-preset", bankrollInputNumber(suggestion.amount));
      } else {
        useButton.hidden = true;
      }
    }

    const limitCopy = bankrollLimitCopyFor(container, candidate, false);

    let balanceCopy = "";
    if (container.hasAttribute("data-balance-headroom")) {
      const headroom = Number.parseFloat(container.dataset.balanceHeadroom || "0");
      if (candidate > 0 && Number.isFinite(headroom) && candidate > headroom + 0.005) {
        balanceCopy = `Heads up: that's ${bankrollFormatDollars(candidate - headroom)} over your ${bankrollFormatDollars(headroom)} available balance.`;
      }
    }

    const limitEl = container.querySelector<HTMLElement>("[data-wager-limit-heads-up]");
    const balanceEl = container.querySelector<HTMLElement>("[data-wager-balance-heads-up]");
    const headsUpWrapper = container.querySelector<HTMLElement>("[data-wager-heads-up]");
    if (limitEl) {
      limitEl.textContent = limitCopy;
      limitEl.classList.toggle("hidden", !limitCopy);
    }
    if (balanceEl) {
      balanceEl.textContent = balanceCopy;
      balanceEl.classList.toggle("hidden", !balanceCopy);
    }
    if (headsUpWrapper) {
      headsUpWrapper.classList.toggle("hidden", !limitCopy && !balanceCopy);
    }
  }

  function syncBankrollForms(root: Element | Document | null): void {
    const scope: ParentNode = root instanceof Element || root instanceof Document ? root : document;
    scope.querySelectorAll<HTMLFormElement>("[data-bankroll-settings-form]").forEach(syncBankrollSettings);
    scope.querySelectorAll<HTMLElement>("#slip-wager").forEach(syncWagerBankroll);
    if (root instanceof Element && root.matches("#slip-wager")) {
      syncWagerBankroll(root);
    }
  }

  function syncBankrollSettingsFromEvent(event: Event): void {
    const target = event.target instanceof Element ? event.target : null;
    const form = target && target.closest<HTMLFormElement>("[data-bankroll-settings-form]");
    if (form) {
      syncBankrollSettings(form);
    }
  }

  function syncWagerBankrollFromEvent(event: Event): void {
    const target = event.target instanceof Element ? event.target : null;
    const form = target && target.closest("#slip-wager");
    if (form) {
      syncWagerBankroll(form);
    }
  }

  document.addEventListener("input", syncBankrollSettingsFromEvent);
  document.addEventListener("change", syncBankrollSettingsFromEvent);
  document.addEventListener("input", syncWagerBankrollFromEvent);
  document.addEventListener("change", syncWagerBankrollFromEvent);
  document.addEventListener("click", (event) => {
    const target = event.target instanceof Element ? event.target : null;
    const preset = target && target.closest("[data-base-unit-preset]");
    if (!preset) {
      return;
    }
    const form = preset.closest("[data-bankroll-settings-form]");
    const input = form && form.querySelector<HTMLInputElement>('input[name="base_unit_pct"]');
    if (!input || !form) {
      return;
    }
    input.value = preset.getAttribute("data-base-unit-preset") || "";
    syncBankrollSettings(form as HTMLFormElement);
  });
  document.addEventListener("htmx:afterSwap", (event: HtmxEvent) => syncBankrollForms(swappedRoot(event)));
  if (document.readyState === "loading") {
    document.addEventListener("DOMContentLoaded", () => syncBankrollForms(document), { once: true });
  } else {
    syncBankrollForms(document);
  }

  // Engagement tracking. While the app is visible and the person is active, this
  // module counts time on the current screen and named taps, then sends a small
  // beacon that carries only the pathname and counts. The server adds the account
  // from the session. Tracking fails soft and never blocks a page.
  const engagementEndpoint = "/engagement";
  const engagementVersion = 1;
  const engagementIdleTimeoutMs = 3 * 60 * 1000;
  const engagementFlushIntervalMs = 5 * 60 * 1000;
  const engagementMaxBeaconActiveMs = 10 * 60 * 1000;
  const engagementMaxPayloadBytes = 4000;
  const engagementMaxDistinctTaps = 40;
  const engagementMaxTapCount = 200;
  const engagementActivityEvents = ["pointerdown", "touchstart", "scroll", "keydown"];

  let engagementPath = window.location.pathname;
  let engagementActiveMs = 0;
  let engagementActiveSince: number | null = null;
  let engagementLastActivityAt = 0;
  let engagementIdleTimer: ReturnType<typeof setTimeout> | null = null;
  let engagementFlushTimer: ReturnType<typeof setTimeout> | null = null;
  let engagementTaps = new Map<string, number>();

  function engagementNow() {
    return typeof performance !== "undefined" && typeof performance.now === "function" ? performance.now() : Date.now();
  }

  function clearEngagementIdleTimer() {
    if (engagementIdleTimer !== null) clearTimeout(engagementIdleTimer);
    engagementIdleTimer = null;
  }

  function clearEngagementFlushTimer() {
    if (engagementFlushTimer !== null) clearTimeout(engagementFlushTimer);
    engagementFlushTimer = null;
  }

  // recordEngagementTap counts one named control tap. The name comes from the
  // template's fixed data-track allowlist, and the caps match the server's.
  function recordEngagementTap(name: unknown): void {
    if (typeof name !== "string" || !/^[a-z]+(?:-[a-z]+)*$/.test(name)) {
      return;
    }
    const current = engagementTaps.get(name) || 0;
    if (current >= engagementMaxTapCount) {
      return;
    }
    if (!engagementTaps.has(name) && engagementTaps.size >= engagementMaxDistinctTaps) {
      return;
    }
    engagementTaps.set(name, current + 1);
  }

  function sendEngagement(path: string, activeMS: number, taps: Record<string, number>): void {
    try {
      if (typeof path !== "string" || !path.startsWith("/")) {
        return;
      }
      if (typeof navigator.sendBeacon !== "function") {
        return;
      }
      const body = JSON.stringify({
        v: engagementVersion,
        path,
        active_ms: Math.max(0, Math.round(Number(activeMS) || 0)),
        taps,
      });
      if (body.length > engagementMaxPayloadBytes) {
        return;
      }
      navigator.sendBeacon(engagementEndpoint, new Blob([body], { type: "application/json" }));
    } catch {
      // Telemetry never blocks the page.
    }
  }

  function flushEngagement() {
    if (engagementActiveSince !== null) {
      const now = engagementNow();
      engagementActiveMs += Math.max(0, now - engagementActiveSince);
      engagementActiveSince = now;
    }

    const activeMs = engagementActiveMs;
    engagementActiveMs = 0;
    const taps: Record<string, number> = {};
    for (const [name, count] of engagementTaps) {
      taps[name] = count;
    }
    engagementTaps = new Map<string, number>();

    if (activeMs <= 0 && Object.keys(taps).length === 0) {
      return;
    }

    let remaining = activeMs;
    let first = true;
    do {
      const chunk = Math.min(remaining, engagementMaxBeaconActiveMs);
      remaining -= chunk;
      sendEngagement(engagementPath, chunk, first ? taps : {});
      first = false;
    } while (remaining > 0);
  }

  function stopEngagementActive(at: number): void {
    if (engagementActiveSince === null) {
      return;
    }
    engagementActiveMs += Math.max(0, at - engagementActiveSince);
    engagementActiveSince = null;
  }

  function scheduleEngagementIdle() {
    clearEngagementIdleTimer();
    if (engagementActiveSince === null) {
      return;
    }
    const remaining = Math.max(0, engagementLastActivityAt + engagementIdleTimeoutMs - engagementNow());
    engagementIdleTimer = setTimeout(() => {
      engagementIdleTimer = null;
      if (engagementActiveSince === null) {
        return;
      }
      // Stop at the cutoff, not whenever a throttled timer finally runs, so time
      // after the idle window never counts.
      stopEngagementActive(engagementLastActivityAt + engagementIdleTimeoutMs);
      clearEngagementFlushTimer();
      flushEngagement();
    }, remaining);
  }

  function scheduleEngagementFlush() {
    clearEngagementFlushTimer();
    if (engagementActiveSince === null) {
      return;
    }
    const elapsed = engagementActiveMs + Math.max(0, engagementNow() - engagementActiveSince);
    const remaining = Math.max(0, engagementFlushIntervalMs - elapsed);
    engagementFlushTimer = setTimeout(() => {
      engagementFlushTimer = null;
      if (engagementActiveSince === null) {
        return;
      }
      flushEngagement();
      scheduleEngagementFlush();
    }, remaining);
  }

  function startEngagementActive(now: number): void {
    if (engagementActiveSince !== null) {
      return;
    }
    engagementActiveSince = now;
    engagementLastActivityAt = now;
    scheduleEngagementIdle();
    scheduleEngagementFlush();
  }

  function stopEngagementForHidden() {
    clearEngagementIdleTimer();
    clearEngagementFlushTimer();
    stopEngagementActive(engagementNow());
    flushEngagement();
  }

  function handleEngagementActivity() {
    if (document.hidden) {
      return;
    }
    const now = engagementNow();
    if (engagementActiveSince === null) {
      startEngagementActive(now);
      return;
    }
    engagementLastActivityAt = now;
    scheduleEngagementIdle();
  }

  // An in-place screen change keeps the same document, so flush the old path
  // before moving the clock to the new one.
  function syncEngagementPath() {
    const next = window.location.pathname;
    if (next === engagementPath) {
      return;
    }
    const now = engagementNow();
    const wasActive = engagementActiveSince !== null;
    clearEngagementIdleTimer();
    clearEngagementFlushTimer();
    if (wasActive) {
      stopEngagementActive(now);
    }
    flushEngagement();
    engagementPath = next;
    if (wasActive && !document.hidden) {
      startEngagementActive(now);
    }
  }

  function startEngagementTracking() {
    engagementPath = window.location.pathname;
    if (!document.hidden) {
      startEngagementActive(engagementNow());
    }

    for (const eventName of engagementActivityEvents) {
      document.addEventListener(eventName, handleEngagementActivity, { capture: true, passive: true });
    }
    // A select is clicked to open it, so it counts only when its value changes.
    // Capture runs this before an inline onchange submits the form.
    for (const eventName of ["click", "change"]) {
      document.addEventListener(
        eventName,
        (event) => {
          const target = event.target instanceof Element ? event.target : null;
          const control = target ? target.closest("[data-track]") : null;
          if (!control || control instanceof HTMLSelectElement !== (event.type === "change")) {
            return;
          }
          recordEngagementTap(control.getAttribute("data-track") || "");
        },
        { capture: true, passive: true },
      );
    }
    document.addEventListener("visibilitychange", () => {
      if (document.hidden) {
        stopEngagementForHidden();
        return;
      }
      startEngagementActive(engagementNow());
    });
    window.addEventListener("pagehide", stopEngagementForHidden);
    window.addEventListener("pageshow", (event) => {
      if (event.persisted && !document.hidden) {
        engagementPath = window.location.pathname;
        startEngagementActive(engagementNow());
      }
    });
    window.addEventListener("popstate", syncEngagementPath);
    document.addEventListener("htmx:afterSwap", syncEngagementPath);
    document.addEventListener("htmx:afterSettle", syncEngagementPath);
  }

  if (document.readyState === "loading") {
    document.addEventListener("DOMContentLoaded", startEngagementTracking, { once: true });
  } else {
    startEngagementTracking();
  }

  // Client timing telemetry. A tap on a phone is measured here and reported in
  // one small beacon so the server can log where the wait went. This module owns
  // nothing in the app: it reads timestamps, sends numbers, and fails soft. A
  // beacon never blocks navigation or an HTMX swap, and a payload carries only a
  // canonical route label plus durations, never a raw URL, ID, or user detail.
  const clientTimingEndpoint = "/client-timing";
  const clientTimingVersion = 1;
  const clientTimingMaxDurationMs = 120 * 1000;
  const clientTimingMaxPayloadBytes = 4000;
  const clientTimingMaxTapAgeMs = 30 * 1000;
  const clientTimingNavigationKey = "pc_tap_start";
  const clientTimingInteractiveSelector = "[hx-get], a[href]";

  // Canonical route labels shared with the beacon handler. Anything that matches
  // no pattern is dropped rather than logged, so a stray page never creates an
  // unbounded label or leaks an ID.
  const clientTimingRoutePatterns: Array<[RegExp, string]> = [
    [/^\/$/, "/"],
    [/^\/groups\/\d+\/week$/, "/groups/{id}/week"],
    [/^\/record$/, "/record"],
    [/^\/record\/parts\/(?:graded|closest|report|history)$/, "/record/parts/{part}"],
    [/^\/record\/members\/\d+$/, "/record/members/{id}"],
    [/^\/record\/members\/\d+\/parts\/(?:graded|closest|report|history)$/, "/record/members/{id}/parts/{part}"],
    [/^\/build$/, "/build"],
    [/^\/games$/, "/games"],
    [/^\/games\/\d+\/props$/, "/games/{id}/props"],
    [/^\/players\/\d+$/, "/players/{id}"],
    [/^\/slips\/draft$/, "/slips/draft"],
    [/^\/slips\/new$/, "/slips/new"],
    [/^\/slips\/new\/games$/, "/slips/new/games"],
    [/^\/slips\/\d+$/, "/slips/{id}"],
    [/^\/slips\/\d+\/pick$/, "/slips/{id}/pick"],
    [/^\/slips\/\d+\/pick\/results$/, "/slips/{id}/pick/results"],
    [/^\/slips\/\d+\/pick\/slate$/, "/slips/{id}/pick/slate"],
    [/^\/slips\/\d+\/pick\/detail$/, "/slips/{id}/pick/detail"],
    [/^\/slips\/\d+\/pick\/signals$/, "/slips/{id}/pick/signals"],
    [/^\/slips\/\d+\/pick\/signals\/list$/, "/slips/{id}/pick/signals/list"],
    [/^\/slips\/\d+\/pick\/swap$/, "/slips/{id}/pick/swap"],
    [/^\/slips\/\d+\/pick\/dock$/, "/slips/{id}/pick/dock"],
    [/^\/slips\/\d+\/pick\/players\/\d+$/, "/slips/{id}/pick/players/{id}"],
    [/^\/slips\/\d+\/tray$/, "/slips/{id}/tray"],
    [/^\/slips\/\d+\/panel$/, "/slips/{id}/panel"],
    [/^\/slips\/\d+\/pairs$/, "/slips/{id}/pairs"],
    [/^\/slips\/\d+\/highlights$/, "/slips/{id}/highlights"],
    [/^\/slips\/\d+\/export$/, "/slips/{id}/export"],
    [/^\/slips\/\d+\/activity$/, "/slips/{id}/activity"],
    [/^\/slips\/\d+\/share-card$/, "/slips/{id}/share-card"],
    [/^\/slips\/\d+\/wagers\/me$/, "/slips/{id}/wagers/me"],
  ];
  const clientTimingRoutes = new Set(clientTimingRoutePatterns.map(([, route]) => route));

  // clientTimingPath reduces a link or request URL to its same-origin pathname.
  // A cross-origin destination answers empty, so it is never reported.
  function clientTimingPath(value: string): string {
    if (!value) {
      return "";
    }
    try {
      const url = new URL(value, window.location.href);
      if (url.origin !== window.location.origin) {
        return "";
      }
      return url.pathname;
    } catch {
      return "";
    }
  }

  // clientTimingRoute maps a pathname onto its canonical label, or empty when the
  // path is not one this change measures.
  function clientTimingRoute(value: string): string {
    const path = clientTimingPath(value);
    if (!path) {
      return "";
    }
    for (const [pattern, route] of clientTimingRoutePatterns) {
      if (pattern.test(path)) {
        return route;
      }
    }
    return "";
  }

  // clientTimingDuration keeps every measurement a bounded, finite millisecond
  // count. Absent, negative, and absurd values become undefined and drop out of
  // the payload instead of logging a misleading number.
  function clientTimingDuration(value: number): number | undefined {
    const ms = Math.round(Number(value));
    if (!Number.isFinite(ms) || ms < 0 || ms > clientTimingMaxDurationMs) {
      return undefined;
    }
    return ms;
  }

  // sendClientTiming makes one nonblocking attempt. There is no retry and no
  // fetch fallback: a duplicate sample is worse than a missing one, and either
  // would add Cloud Run work during a page change.
  function sendClientTiming(payload: ClientTimingSample | null | undefined): void {
    try {
      if (!payload || payload.v !== clientTimingVersion) {
        return;
      }
      if (typeof payload.route !== "string" || !clientTimingRoutes.has(payload.route)) {
        return;
      }
      if (payload.duration_ms === undefined) {
        return;
      }
      if (typeof navigator.sendBeacon !== "function") {
        return;
      }
      const body = JSON.stringify(payload);
      if (body.length > clientTimingMaxPayloadBytes) {
        return;
      }
      navigator.sendBeacon(clientTimingEndpoint, new Blob([body], { type: "application/json" }));
    } catch {
      // Telemetry never blocks the page.
    }
  }

  // Two frames put the report after the swapped content has had a chance to
  // paint, which is the moment a tap feels finished.
  function afterNextPaint(callback: () => void): void {
    if (typeof requestAnimationFrame !== "function") {
      setTimeout(callback, 0);
      return;
    }
    requestAnimationFrame(() => {
      requestAnimationFrame(() => {
        callback();
      });
    });
  }

  // A tap start is the pointer or key press that began the interaction. It is
  // held until the request it belongs to claims it, so a concurrent background
  // refresh cannot use it.
  let clientTimingPendingTap: ClientTimingTap | null = null;
  const clientTimingRequests = new WeakMap<object, ClientTimingRequest>();

  function rememberClientTimingTap(node: EventTarget | null): void {
    if (!(node instanceof Element)) {
      return;
    }
    const element = node.closest(clientTimingInteractiveSelector);
    if (!element) {
      return;
    }
    clientTimingPendingTap = { element, at: performance.now(), wall: Date.now() };
  }

  function takeClientTimingTap(owner: unknown): ClientTimingTap | null {
    const tap = clientTimingPendingTap;
    if (!tap) {
      return null;
    }
    if (Date.now() - tap.wall > clientTimingMaxTapAgeMs) {
      clientTimingPendingTap = null;
      return null;
    }
    // htmx reports the element that owns the request, which may be a form or a
    // target around the tapped control.
    const same =
      tap.element === owner ||
      (owner instanceof Element && (owner.contains(tap.element) || tap.element.contains(owner)));
    if (!same) {
      return null;
    }
    clientTimingPendingTap = null;
    return tap;
  }

  function clientTimingIsUserRequest(detail: HtmxEventDetail): boolean {
    return isUserGetRequest(detail);
  }

  document.addEventListener(
    "pointerdown",
    (event) => {
      if (typeof event.button === "number" && event.button !== 0) {
        return;
      }
      rememberClientTimingTap(event.target);
    },
    { capture: true, passive: true },
  );

  // Typing a search is an interaction too, so a plain character counts as the
  // start of the request it eventually sends.
  document.addEventListener(
    "keydown",
    (event) => {
      if (event.metaKey || event.ctrlKey || event.altKey) {
        return;
      }
      const key = typeof event.key === "string" ? event.key : "";
      if (key.length !== 1 && key !== "Enter" && key !== " ") {
        return;
      }
      rememberClientTimingTap(event.target);
    },
    { capture: true },
  );

  document.body.addEventListener("htmx:beforeRequest", (event: HtmxEvent) => {
    const detail = (event && event.detail) || {};
    if (!clientTimingIsUserRequest(detail)) {
      return;
    }
    const xhr = detail.xhr;
    if (!xhr) {
      return;
    }
    const requestAt = performance.now();
    const tap = takeClientTimingTap(detail.elt);
    if (!tap) {
      return;
    }
    const route = clientTimingRoute((detail.requestConfig || {}).path || "");
    if (!route) {
      return;
    }
    clientTimingRequests.set(xhr, { at: tap.at, requestAt, route });
  });

  document.addEventListener("htmx:afterSwap", (event: HtmxEvent) => {
    const detail = (event && event.detail) || {};
    const xhr = detail.xhr;
    const pending = xhr ? clientTimingRequests.get(xhr) : null;
    if (!pending) {
      return;
    }
    if (xhr && typeof xhr === "object") {
      clientTimingRequests.delete(xhr);
    }

    // htmx dispatches this on each settled element, which is connected even when
    // an outerHTML swap replaced detail.target with the new node. The request
    // target itself is usually detached by now, so it cannot decide liveness.
    const settled = event.target;
    if (!(settled instanceof Element) || !settled.isConnected) {
      return;
    }

    afterNextPaint(() => {
      sendClientTiming({
        v: clientTimingVersion,
        kind: "htmx",
        route: pending.route,
        basis: "swap-paint",
        duration_ms: clientTimingDuration(performance.now() - pending.at),
        request_ms: clientTimingDuration(performance.now() - pending.requestAt),
      });
    });
  });

  // A request that never swapped — an error, a 204, or an aborted swap — leaves
  // no sample behind.
  document.body.addEventListener("htmx:afterRequest", (event: HtmxEvent) => {
    const xhr = event.detail && event.detail.xhr;
    if (xhr && typeof xhr === "object") {
      clientTimingRequests.delete(xhr);
    }
  });

  // A full-page tap starts here and finishes on the next page, so the start is
  // stored as an absolute timestamp. The next page consumes it once.
  function clientTimingNavigationStart(anchor: Element): number {
    const tap = clientTimingPendingTap;
    if (tap && tap.element === anchor && Date.now() - tap.wall <= 1500) {
      clientTimingPendingTap = null;
      return tap.at;
    }
    return performance.now();
  }

  document.addEventListener("click", (event) => {
    // Bubble phase, after the app's own handlers, so a handled control that
    // cancelled its default is never mistaken for a page load.
    if (event.defaultPrevented) {
      return;
    }
    if (event.button !== 0 || event.metaKey || event.ctrlKey || event.shiftKey || event.altKey) {
      return;
    }
    const target = event.target instanceof Element ? event.target : null;
    const anchor = target ? target.closest("a[href]") : null;
    if (!anchor || anchor.hasAttribute("download")) {
      return;
    }
    const anchorTarget = anchor.getAttribute("target") || "";
    if (anchorTarget && anchorTarget !== "_self") {
      return;
    }
    if (anchor.closest("[hx-get], [hx-post], [hx-put], [hx-patch], [hx-delete], [hx-boost]")) {
      return;
    }

    const href = anchor.getAttribute("href") || "";
    const path = clientTimingPath(href);
    if (!path || path === window.location.pathname) {
      return;
    }
    const route = clientTimingRoute(path);
    if (!route) {
      return;
    }

    const at = clientTimingNavigationStart(anchor);
    try {
      sessionStorage.setItem(
        clientTimingNavigationKey,
        JSON.stringify({
          at: performance.timeOrigin + at,
          wall: Date.now(),
          path,
          route,
        }),
      );
    } catch {
      // A browser that refuses storage simply reports no navigation sample.
    }
  });

  // readClientTimingNavigation takes the stored start exactly once, and only
  // when this page is the destination the tap named.
  function readClientTimingNavigation(): ClientTimingNavigationStart | null {
    let stored: unknown;
    try {
      const raw = sessionStorage.getItem(clientTimingNavigationKey);
      if (!raw) {
        return null;
      }
      sessionStorage.removeItem(clientTimingNavigationKey);
      stored = parseJSON(raw);
    } catch {
      return null;
    }
    if (
      !isRecord(stored) ||
      typeof stored.at !== "number" ||
      typeof stored.wall !== "number" ||
      typeof stored.path !== "string" ||
      typeof stored.route !== "string" ||
      !Number.isFinite(stored.at) ||
      !Number.isFinite(stored.wall)
    ) {
      return null;
    }
    if (stored.path !== window.location.pathname) {
      return null;
    }
    if (stored.route !== clientTimingRoute(window.location.pathname)) {
      return null;
    }
    const age = Date.now() - stored.wall;
    if (!(age >= 0 && age <= clientTimingMaxTapAgeMs)) {
      return null;
    }
    // The tap happened on the previous page, so its absolute start must sit at
    // or before this page's time origin, and not so far back that the sample is
    // really about something else.
    const sinceTap = performance.timeOrigin - stored.at;
    if (!(sinceTap >= 0 && sinceTap <= clientTimingMaxDurationMs)) {
      return null;
    }
    return { tap: stored.at, route: stored.route };
  }

  function clientTimingPaintEntry(): PerformanceEntry | null {
    if (typeof performance.getEntriesByType !== "function") {
      return null;
    }
    for (const entry of performance.getEntriesByType("paint")) {
      if (entry && entry.name === "first-contentful-paint") {
        return entry;
      }
    }
    return null;
  }

  function clientTimingNavigationEntry(): PerformanceNavigationTiming | null {
    if (typeof performance.getEntriesByType !== "function") {
      return null;
    }
    const entries = performance.getEntriesByType("navigation");
    return entries && entries.length > 0 ? (entries[0] as PerformanceNavigationTiming) : null;
  }

  // reportClientTimingNavigation turns navigation timing plus a buffered paint
  // entry into tap-relative numbers. A browser without FCP reports DOM content
  // loaded instead and says so in the basis, so the two are never mixed silently.
  function reportClientTimingNavigation(stored: ClientTimingNavigationStart, loaded: boolean): void {
    const origin = performance.timeOrigin;
    const nav = clientTimingNavigationEntry();
    const paint = clientTimingPaintEntry();
    // Every number is measured from the tap, which happened before this page
    // began, so phase timestamps add back to the absolute clock.
    const tapTo = (time: number) => clientTimingDuration(origin + Number(time) - stored.tap);
    const fcpMs = paint ? tapTo(paint.startTime) : undefined;
    const dclMs = nav ? tapTo(nav.domContentLoadedEventEnd) : undefined;
    const duration = fcpMs === undefined ? dclMs : fcpMs;
    if (duration === undefined) {
      return;
    }

    const sample: ClientTimingSample = {
      v: clientTimingVersion,
      kind: "navigation",
      route: stored.route,
      basis: fcpMs === undefined ? "dcl" : "fcp",
      duration_ms: duration,
    };
    if (fcpMs !== undefined) {
      sample.fcp_ms = fcpMs;
    }
    if (nav) {
      if (nav.responseStart > 0) {
        sample.response_start_ms = tapTo(nav.responseStart);
        sample.response_download_ms = clientTimingDuration(nav.responseEnd - nav.responseStart);
      }
      if (nav.domContentLoadedEventEnd > 0) {
        sample.dom_content_loaded_ms = tapTo(nav.domContentLoadedEventEnd);
      }
      if (loaded && nav.loadEventEnd > 0) {
        sample.load_ms = tapTo(nav.loadEventEnd);
      }
    }
    sendClientTiming(sample);
  }

  function startClientTimingNavigation() {
    const stored = readClientTimingNavigation();
    if (!stored) {
      return;
    }

    let reported = false;
    const report = () => {
      if (reported) {
        return;
      }
      reported = true;
      reportClientTimingNavigation(stored, document.readyState === "complete");
    };

    if (document.readyState === "complete") {
      report();
      return;
    }
    window.addEventListener("load", report, { once: true });
    // A slow image or an open stream can push load out past the moment the person
    // cares about, so report what has painted after a few seconds either way.
    setTimeout(report, 5000);
  }

  if (document.readyState === "loading") {
    document.addEventListener("DOMContentLoaded", startClientTimingNavigation, { once: true });
  } else {
    startClientTimingNavigation();
  }

  // Profit-boost wager prefill handoff. The pick board tracks the active Boost
  // goal in sessionStorage keyed by slip ID, preserves it when a Draft slip is
  // committed, and passes ?book=&boost= when opening My wager.
  const boostGoalStoragePrefix = "pc_boost_goal_";

  function boostGoalStorageKey(slipId: string): string {
    return `${boostGoalStoragePrefix}${slipId}`;
  }

  function readBoostGoalPrefill(slipId: string): BoostPrefill | null {
    if (!slipId) {
      return null;
    }
    try {
      const raw = sessionStorage.getItem(boostGoalStorageKey(slipId));
      if (!raw) {
        return null;
      }
      const parsed = parseJSON(raw);
      if (!isRecord(parsed) || !parsed.book) {
        return null;
      }
      const book =
        typeof parsed.book === "string"
          ? parsed.book
          : typeof parsed.book === "number" || typeof parsed.book === "boolean"
            ? String(parsed.book)
            : "";
      const boostPct =
        typeof parsed.boostPct === "string"
          ? parsed.boostPct
          : typeof parsed.boostPct === "number" || typeof parsed.boostPct === "boolean"
            ? String(parsed.boostPct)
            : "";
      return { book, boostPct };
    } catch {
      return null;
    }
  }

  function writeBoostGoalPrefill(slipId: string, prefill: BoostPrefill | null): void {
    if (!slipId) {
      return;
    }
    try {
      if (!prefill || !prefill.book) {
        sessionStorage.removeItem(boostGoalStorageKey(slipId));
        return;
      }
      sessionStorage.setItem(
        boostGoalStorageKey(slipId),
        JSON.stringify({ book: prefill.book, boostPct: prefill.boostPct || "" }),
      );
    } catch {
      // Ignore storage errors in restricted contexts.
    }
  }

  function syncBoostGoalPrefillFromDOM() {
    const dock = document.getElementById("pick-dock");
    const bar = document.getElementById("pick-boost-bar");
    if (!dock || !bar) {
      return;
    }
    const slipId = dock.getAttribute("data-slip-id") || "";
    if (!slipId) {
      return;
    }
    const book = dock.getAttribute("data-boost-book") || "";
    const boostPct = dock.getAttribute("data-boost-pct") || "";
    if (book) {
      writeBoostGoalPrefill(slipId, { book, boostPct });
    } else if (!bar.hasAttribute("data-boost-active")) {
      writeBoostGoalPrefill(slipId, null);
    }
  }

  document.addEventListener("DOMContentLoaded", syncBoostGoalPrefillFromDOM);
  document.addEventListener("htmx:afterSwap", syncBoostGoalPrefillFromDOM);
  document.addEventListener("htmx:oobAfterSwap", syncBoostGoalPrefillFromDOM);

  document.addEventListener("htmx:configRequest", (event: HtmxEvent) => {
    const detail = event && event.detail;
    if (!detail || !detail.path || String(detail.verb || "").toLowerCase() !== "get") {
      return;
    }
    const match = /^\/slips\/(\d+)\/wagers\/me(?:\?.*)?$/.exec(detail.path);
    if (!match) {
      return;
    }
    const prefill = readBoostGoalPrefill(match[1]);
    if (!prefill) {
      return;
    }
    detail.parameters = detail.parameters || {};
    if (!detail.parameters.book && !/[?&]book=/.test(detail.path)) {
      detail.parameters.book = prefill.book;
    }
    if (prefill.boostPct && !detail.parameters.boost && !/[?&]boost=/.test(detail.path)) {
      detail.parameters.boost = prefill.boostPct;
    }
  });

  document.addEventListener("htmx:beforeOnLoad", (event: HtmxEvent) => {
    const detail = event && event.detail;
    const elt = detail && detail.elt;
    const xhr = detail && detail.xhr;
    if (!elt || !xhr || !elt.matches || !elt.matches("[data-draft-commit-form]")) {
      return;
    }
    const action = elt.getAttribute("hx-post") || "";
    const draftMatch = /^\/slips\/(\d+)\/commit$/.exec(action);
    const redirect = xhr.getResponseHeader && xhr.getResponseHeader("Hx-Redirect");
    const targetMatch = redirect && /^\/slips\/(\d+)$/.exec(redirect.trim());
    if (!draftMatch || !targetMatch) {
      return;
    }
    const prefill = readBoostGoalPrefill(draftMatch[1]);
    if (prefill) {
      writeBoostGoalPrefill(targetMatch[1], prefill);
      if (draftMatch[1] !== targetMatch[1]) {
        writeBoostGoalPrefill(draftMatch[1], null);
      }
    }
  });

  document.addEventListener("DOMContentLoaded", () => {
    if (document.querySelector("#pick-tray-sheet #pick-boost-bar details[open]")) {
      const trigger = document.querySelector<HTMLElement>('#pick-dock [data-track="open-tray"]');
      if (trigger) {
        trigger.click();
      }
    }
  });
}
