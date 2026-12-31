// Profit-boost wager prefill handoff. The pick board tracks the active Boost
// goal in sessionStorage keyed by slip ID, preserves it when a Draft slip is
// committed, and passes ?book=&boost= when opening My wager.

import type { ClientContext } from "../core/context.ts";
import type { HtmxEventDetail } from "../core/htmx.ts";
import { isRecord, parseJSON, readSessionString, removeSessionString, writeSessionString } from "../core/storage.ts";
import type { StorageLike } from "../core/storage.ts";

export interface BoostPrefill {
  book: string;
  boostPct: string;
}

const boostGoalStoragePrefix = "pc_boost_goal_";

export function boostGoalStorageKey(slipId: string): string {
  return `${boostGoalStoragePrefix}${slipId}`;
}

function prefillText(value: unknown): string {
  if (typeof value === "string") {
    return value;
  }
  if (typeof value === "number" || typeof value === "boolean") {
    return String(value);
  }
  return "";
}

export function parseBoostGoalPrefill(raw: string | null | undefined): BoostPrefill | null {
  if (!raw) {
    return null;
  }
  const parsed = parseJSON(raw);
  if (!isRecord(parsed) || !parsed.book) {
    return null;
  }
  return { book: prefillText(parsed.book), boostPct: prefillText(parsed.boostPct) };
}

export function readBoostGoalPrefill(slipId: string, storage?: StorageLike | null): BoostPrefill | null {
  if (!slipId) {
    return null;
  }
  const raw = readSessionString(boostGoalStorageKey(slipId), null, storage);
  return parseBoostGoalPrefill(raw);
}

export function writeBoostGoalPrefill(
  slipId: string,
  prefill: BoostPrefill | null,
  storage?: StorageLike | null,
): void {
  if (!slipId) {
    return;
  }
  if (!prefill || !prefill.book) {
    removeSessionString(boostGoalStorageKey(slipId), storage);
    return;
  }
  writeSessionString(
    boostGoalStorageKey(slipId),
    JSON.stringify({ book: prefill.book, boostPct: prefill.boostPct || "" }),
    storage,
  );
}

export function syncBoostGoalPrefillFromDOM(doc: Document = document, storage?: StorageLike | null): void {
  const dock = doc.getElementById("pick-dock");
  const bar = doc.getElementById("pick-boost-bar");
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
    writeBoostGoalPrefill(slipId, { book, boostPct }, storage);
  } else if (!bar.hasAttribute("data-boost-active")) {
    writeBoostGoalPrefill(slipId, null, storage);
  }
}

export function applyBoostPrefillToRequest(detail: HtmxEventDetail | null, storage?: StorageLike | null): void {
  if (!detail || !detail.path || String(detail.verb || "").toLowerCase() !== "get") {
    return;
  }
  const match = /^\/slips\/(\d+)\/wagers\/me(?:\?.*)?$/.exec(detail.path);
  if (!match) {
    return;
  }
  const prefill = readBoostGoalPrefill(match[1], storage);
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
}

export function transferBoostPrefillOnCommit(detail: HtmxEventDetail | null, storage?: StorageLike | null): void {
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
  const prefill = readBoostGoalPrefill(draftMatch[1], storage);
  if (prefill) {
    writeBoostGoalPrefill(targetMatch[1], prefill, storage);
    if (draftMatch[1] !== targetMatch[1]) {
      writeBoostGoalPrefill(draftMatch[1], null, storage);
    }
  }
}

export function initBoost(ctx: ClientContext, doc: Document = document, storage?: StorageLike | null): void {
  doc.addEventListener("DOMContentLoaded", () => syncBoostGoalPrefillFromDOM(doc, storage));
  ctx.bus.on("htmx:afterSwap", () => syncBoostGoalPrefillFromDOM(doc, storage));
  ctx.bus.on("htmx:oobAfterSwap", () => syncBoostGoalPrefillFromDOM(doc, storage));

  ctx.bus.on("htmx:configRequest", (_event, detail) => applyBoostPrefillToRequest(detail, storage));
  ctx.bus.on("htmx:beforeOnLoad", (_event, detail) => transferBoostPrefillOnCommit(detail, storage));

  doc.addEventListener("DOMContentLoaded", () => {
    if (doc.querySelector("#pick-tray-sheet #pick-boost-bar details[open]")) {
      const trigger = doc.querySelector<HTMLElement>('#pick-dock [data-track="open-tray"]');
      if (trigger) {
        trigger.click();
      }
    }
  });
}
