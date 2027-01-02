// Live updates. The slip page marks its body with data-live-url. One
// EventSource per page carries only signals, so the page refetches the
// partials it shows. The server opens every stream with a live-state frame so
// the client knows which deadline the server chose, says bye at that deadline,
// and the client closes the stream when hidden, unloaded, or idle on a page the
// server does not consider live. It reopens and refreshes on interaction,
// focus, or return to visibility.

import type { ClientContext } from "../core/context.ts";
import { emitClientEvent } from "../core/htmx.ts";
import { isRecord, parseJSON } from "../core/storage.ts";

export type LiveStatus = "connecting" | "live" | "reconnecting" | "paused";

export interface LiveStateFrame {
  type: "live-state";
  live: boolean;
  deadlineSec: number | null;
}

export interface SlipUpdatedFrame {
  type: "slip-updated";
}

export interface BoardUpdatedFrame {
  type: "board-updated";
}

export interface ByeFrame {
  type: "bye";
}

export interface PingFrame {
  type: "ping";
}

export type LiveFrame = LiveStateFrame | SlipUpdatedFrame | BoardUpdatedFrame | ByeFrame | PingFrame;

export function parseLiveFrame(eventName: string, rawData: unknown): LiveFrame | null {
  switch (eventName) {
    case "live-state": {
      const parsed = typeof rawData === "string" ? parseJSON(rawData || "{}") : rawData;
      const record = isRecord(parsed) ? parsed : {};
      const deadlineSec =
        typeof record.deadlineSec === "number" && Number.isFinite(record.deadlineSec) ? record.deadlineSec : null;
      return {
        type: "live-state",
        live: record.live === true,
        deadlineSec,
      };
    }
    case "slip-updated":
      return { type: "slip-updated" };
    case "board-updated":
      return { type: "board-updated" };
    case "bye":
      return { type: "bye" };
    case "ping":
      return { type: "ping" };
    default:
      return null;
  }
}

export function liveStatusText(status: LiveStatus, label: string | null): string {
  return status === "reconnecting" ? "Reconnecting…" : label || "LIVE";
}

export function shouldArmLiveIdleTimer(
  liveURL: string,
  hidden: boolean,
  idlePaused: boolean,
  serverLive: boolean,
): boolean {
  return Boolean(liveURL) && !hidden && !idlePaused && !serverLive;
}

export function shouldRefreshOnResume(hasOpenSource: boolean, idlePaused: boolean): boolean {
  return !hasOpenSource || idlePaused;
}

export function kickoffWakeDelay(iso: string | null, now: number = Date.now()): number | null {
  if (!iso) {
    return null;
  }
  const when = new Date(iso);
  if (Number.isNaN(when.getTime())) {
    return null;
  }
  const delay = when.getTime() + kickoffWakeDelayMs - now;
  if (delay <= 0 || delay > kickoffWakeWindowMs) {
    return null;
  }
  return delay;
}

const boardUpdateDebounceMs = 150;
const liveIdleTimeoutMs = 3 * 60 * 1000;
// Wake the stream just after kickoff so the server starts its live window and
// 25s tick. A far-off kickoff stays on the normal page-level stream.
const kickoffWakeWindowMs = 6 * 60 * 60 * 1000;
const kickoffWakeDelayMs = 2000;
const liveActivityEvents = ["pointerdown", "keydown", "scroll", "touchstart", "htmx:beforeRequest"];

export function initLiveStream(ctx: ClientContext): void {
  let liveURL = "";
  let liveSource: EventSource | null = null;
  let boardUpdateTimer: ReturnType<typeof setTimeout> | null = null;
  let liveIdleTimer: ReturnType<typeof setTimeout> | null = null;
  let liveIdlePaused = false;
  let liveServerLive = false;
  let liveStatus: LiveStatus = "connecting";
  let kickoffTimer: ReturnType<typeof setTimeout> | null = null;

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
        status.textContent = liveStatusText(liveStatus, status.getAttribute("data-live-label"));
        status.setAttribute("data-live-state", liveStatus);
      }
    }
    for (const button of document.querySelectorAll<HTMLElement>("[data-live-resume]")) {
      button.hidden = !paused;
      button.classList.toggle("hidden", !paused);
    }
  }

  function setLiveStatus(status: LiveStatus): void {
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
      emitClientEvent(document.body, "board-updated");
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
    if (!shouldArmLiveIdleTimer(liveURL, document.hidden, liveIdlePaused, liveServerLive)) {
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
    const delay = kickoffWakeDelay(root ? root.getAttribute("data-next-kickoff") : null);
    if (delay === null) {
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
    const htmx = window.htmx;
    if (!root || !htmx) {
      return;
    }
    root.setAttribute("data-live-mode", mode);
    if (mode === "true") {
      root.removeAttribute("data-next-kickoff");
      clearKickoffTimer();
    }
    htmx.ajax("GET", window.location.pathname + window.location.search, {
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

  ctx.bus.on(
    "htmx:beforeRequest",
    (event, detail) => {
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
    },
    { target: "body" },
  );

  ctx.bus.on(
    "htmx:afterRequest",
    (_event, detail) => {
      const verb = String(detail.requestConfig?.verb || "").toLowerCase();
      const target = detail.target;
      if (target && target.id === "slip-panel" && verb && verb !== "get") {
        slipPanelMutationsInFlight = Math.max(0, slipPanelMutationsInFlight - 1);
        if (detail.successful) {
          slipPanelSelfUpdatedUntil = Date.now() + 1500;
        }
      }
    },
    { target: "body" },
  );

  function openLive() {
    if (!liveURL || document.hidden || liveSource) {
      return;
    }

    liveIdlePaused = false;
    setLiveStatus("connecting");
    liveSource = new EventSource(liveURL);

    liveSource.addEventListener("live-state", (event) => {
      const frame = parseLiveFrame("live-state", (event as MessageEvent<string>).data || "{}");
      liveServerLive = frame?.type === "live-state" && frame.live;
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
      emitClientEvent(document.body, "slip-updated");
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

    emitClientEvent(document.body, "slip-updated");
    triggerBoardUpdated();
  }

  function resumeLive() {
    if (!liveURL || document.hidden) {
      return;
    }

    if (!shouldRefreshOnResume(liveSource !== null, liveIdlePaused)) {
      resetLiveIdleTimer();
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
      emitClientEvent(element, "refresh-on-visible");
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

  document.addEventListener("click", (event) => {
    const target = event.target instanceof Element ? event.target : null;
    if (target && target.closest("[data-live-resume]")) {
      resumeLive();
    }
  });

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

  ctx.bus.on("htmx:afterSwap", () => {
    renderLiveStatus();

    const livePageRoot = document.querySelector("section[data-live-mode]");
    const livePanel = document.getElementById("slip-panel");
    if (livePageRoot && livePanel) {
      const pageMode = livePageRoot.getAttribute("data-live-mode");
      const panelMode = livePanel.getAttribute("data-live-mode");
      if (pageMode !== null && panelMode !== null && pageMode !== panelMode) {
        swapSlipShell(livePageRoot, panelMode);
      }
    }
  });

  ctx.bus.on("htmx:oobAfterSwap", () => {
    renderLiveStatus();
  });
}
