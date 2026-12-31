// Formats <time datetime="..."> elements in the browser's local zone.
//
// Every page that shows a time renders it as a <time> element with a UTC ISO
// datetime, so the server never has to guess the reader's zone. This runs on
// first load and after every HTMX swap, which is what inserts new times.

import type { ClientContext } from "../core/context.ts";
import { swappedRoot } from "../core/dom.ts";
import { formatLocalDate, parseLocalDate } from "../core/time.ts";

export function formatTimeElement(element: Element): void {
  const iso = element.getAttribute("datetime");
  const when = parseLocalDate(iso);
  if (!when) {
    return;
  }

  element.textContent = formatLocalDate(when);
}

export function formatTimes(root: Element | Document | null | undefined): void {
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

export function initTime(ctx: ClientContext, doc: Document = document): void {
  // HTMX swaps in partials, so format whatever arrived and whatever was there
  // before the swap.
  ctx.bus.on("htmx:afterSwap", (event) => {
    const swapRoot = swappedRoot(event);
    formatTimes(swapRoot);
  });

  ctx.bus.on("htmx:oobAfterSwap", (event) => {
    formatTimes(swappedRoot(event));
  });

  if (doc.readyState === "loading") {
    doc.addEventListener("DOMContentLoaded", () => {
      formatTimes(doc);
    });
  } else {
    formatTimes(doc);
  }
}
