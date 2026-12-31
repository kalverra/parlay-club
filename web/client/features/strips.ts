// Horizontal strip overflow cues. Edge fades belong only on strips that
// actually overflow, so measure each strip and keep its active chip visible.

import type { ClientContext } from "../core/context.ts";
import { swappedRoot } from "../core/dom.ts";

export function stripIsScrollable(clientWidth: number, scrollWidth: number): boolean {
  return clientWidth > 0 && scrollWidth > clientWidth + 1;
}

// Edge-fade cues belong only on strips that actually overflow. Mark each strip
// when its content is wider than its box so non-scrolling strips stay crisp.
export function syncStripOverflow(root: Element | Document | null): void {
  const strips: HTMLElement[] = [];
  if (root instanceof Element && root.matches(".ui-strip")) {
    strips.push(root as HTMLElement);
  }
  if (root && typeof root.querySelectorAll === "function") {
    strips.push(...root.querySelectorAll<HTMLElement>(".ui-strip"));
  }
  for (const strip of strips) {
    if (stripIsScrollable(strip.clientWidth, strip.scrollWidth)) {
      strip.setAttribute("data-strip-scrollable", "");
      revealActiveStripItem(strip);
    } else {
      strip.removeAttribute("data-strip-scrollable");
    }
  }
}

// Keep the selected chip visible inside a horizontal strip without moving its
// first item out of view when it is already on screen.
export function revealActiveStripItem(strip: HTMLElement): void {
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

export function initStrips(ctx: ClientContext): void {
  if (document.readyState === "loading") {
    document.addEventListener("DOMContentLoaded", () => {
      syncStripOverflow(document);
    });
  } else {
    syncStripOverflow(document);
  }

  ctx.bus.on("htmx:afterSwap", (event) => {
    const swapRoot = swappedRoot(event);
    syncStripOverflow(swapRoot);
  });
  ctx.bus.on("htmx:oobAfterSwap", () => {
    syncStripOverflow(document);
  });
  ctx.bus.on("htmx:afterSettle", () => {
    syncStripOverflow(document);
  });

  // <details> toggle events do not bubble, so listen in capture phase and
  // re-measure any strip that just gained layout inside a disclosure.
  document.addEventListener(
    "toggle",
    (event) => {
      if (event.target instanceof HTMLDetailsElement) {
        syncStripOverflow(event.target);
      }
    },
    true,
  );

  window.addEventListener("resize", () => {
    syncStripOverflow(document);
  });
}
