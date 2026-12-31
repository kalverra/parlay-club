// Navigation trail. The header renders either a home button on a main screen or
// a back arrow on an inner screen. The server sets the arrow's parent link as a
// plain href, so it works without this script. This module keeps a short trail
// of screens for the tab so the arrow returns to the screen the person came
// from, and remembers filters added by in-place HTMX navigation.

import type { ClientContext } from "../core/context.ts";
import { isRecord, parseJSON, readSessionString, removeSessionString, writeSessionString } from "../core/storage.ts";
import type { StorageLike } from "../core/storage.ts";

export interface TrailEntry {
  path: string;
  url: string;
}

export type TrailLocation = Pick<Location, "pathname" | "search">;

const navigationTrailKey = "pc_trail";
const navigationTrailLimit = 20;

// trailURL keeps only same-site paths. A stored value must begin with one slash,
// never two or a backslash, and contain no control characters.
export function trailURL(value: unknown): string {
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

export function parseNavigationTrail(raw: string | null | undefined): TrailEntry[] | null {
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
}

export function readNavigationTrail(storage?: StorageLike | null): TrailEntry[] | null {
  const raw = readSessionString(navigationTrailKey, null, storage);
  return parseNavigationTrail(raw);
}

export function writeNavigationTrail(trail: TrailEntry[], storage?: StorageLike | null): void {
  writeSessionString(navigationTrailKey, JSON.stringify(trail), storage);
}

export function clearNavigationTrail(storage?: StorageLike | null): void {
  removeSessionString(navigationTrailKey, storage);
}

export function currentTrailScreen(location: TrailLocation = window.location): TrailEntry {
  const pathname = location.pathname;
  const url = pathname + location.search;
  // Every bet shares /build/bet and differs only by query, so two bets are
  // two screens. Screens that change filters in place stay keyed by pathname.
  const path = pathname === "/build/bet" ? url : pathname;
  return { path, url };
}

export function setBackHref(link: Element | null, value: string): boolean {
  const url = trailURL(value);
  if (!link || !url) {
    return false;
  }
  link.setAttribute("href", url);
  return true;
}

export function initNavigationTrail(
  doc: Document = document,
  location: TrailLocation = window.location,
  storage?: StorageLike | null,
): void {
  const header = doc.querySelector("[data-app-header]");
  if (!header) {
    clearNavigationTrail(storage);
    return;
  }

  const back = header.querySelector("[data-back]");
  const current = currentTrailScreen(location);
  if (!back) {
    writeNavigationTrail([current], storage);
    return;
  }

  const trail = readNavigationTrail(storage);
  if (trail === null) {
    return;
  }

  if (doc.querySelector("[data-trail-skip]")) {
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

  writeNavigationTrail(trail, storage);
  if (previous) {
    setBackHref(back, previous.url);
  }
}

// A screen whose URL changes in place (pick board or Research filters) should
// come back with the filters last used. Update its saved URL when HTMX pushes
// history and again as the page leaves.
export function updateNavigationTrailURL(
  doc: Document = document,
  location: TrailLocation = window.location,
  storage?: StorageLike | null,
): void {
  if (!doc.querySelector("[data-app-header]") || doc.querySelector("[data-trail-skip]")) {
    return;
  }
  const trail = readNavigationTrail(storage);
  if (!trail || trail.length === 0) {
    return;
  }
  const current = currentTrailScreen(location);
  const index = trail.findIndex((entry) => entry.path === current.path);
  if (index === -1 || trail[index].url === current.url) {
    return;
  }
  trail[index].url = current.url;
  writeNavigationTrail(trail, storage);
}

export function initTrail(
  ctx: ClientContext,
  doc: Document = document,
  win: Window = window,
  storage?: StorageLike | null,
): void {
  // Following the server parent from a screen with no earlier trail entry must
  // not leave the child behind as the parent's previous screen, or Back would
  // bounce between the two. Drop the current screen first so the parent starts a
  // fresh entry and keeps its own parent link.
  doc.addEventListener("click", (event) => {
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
    const trail = readNavigationTrail(storage);
    if (!trail) {
      return;
    }
    const current = currentTrailScreen(win.location);
    const index = trail.findIndex((entry) => entry.path === current.path);
    if (index === -1) {
      return;
    }
    trail.length = index;
    writeNavigationTrail(trail, storage);
  });

  ctx.bus.on("htmx:pushedIntoHistory", () => updateNavigationTrailURL(doc, win.location, storage), {
    target: "body",
  });
  win.addEventListener("pagehide", () => updateNavigationTrailURL(doc, win.location, storage));

  if (doc.readyState === "loading") {
    doc.addEventListener("DOMContentLoaded", () => initNavigationTrail(doc, win.location, storage), { once: true });
  } else {
    initNavigationTrail(doc, win.location, storage);
  }
}
