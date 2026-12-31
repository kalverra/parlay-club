// Shared classification for HTMX requests. Only a request the person started
// counts as a tap; background refreshes (live signals, reveals, history
// restores, and page loads) are dropped before they can borrow a nearby
// pointer start or show a failed-tap message.

import type { HtmxEventDetail } from "./htmx.ts";

export const userRequestTriggers: ReadonlySet<string> = new Set([
  "click",
  "change",
  "input",
  "keydown",
  "keyup",
  "search",
  "submit",
]);

export function isUserGetRequest(detail: HtmxEventDetail | null | undefined): boolean {
  const config = detail?.requestConfig ?? {};
  const verb = String(config.verb || "").toLowerCase();
  if (verb && verb !== "get") {
    return false;
  }
  const trigger = config.triggeringEvent;
  const type = trigger && trigger.type ? String(trigger.type).toLowerCase() : "";
  return userRequestTriggers.has(type);
}

export function isUserTapOrWrite(detail: HtmxEventDetail | null | undefined): boolean {
  const config = detail?.requestConfig ?? {};
  const verb = String(config.verb || "").toLowerCase();
  if (verb && verb !== "get" && verb !== "head") {
    return true;
  }
  return isUserGetRequest(detail);
}
