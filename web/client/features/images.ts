// Image load errors do not bubble, so listen in capture phase to hide any
// failed team logo or player portrait and reveal its sibling fallback badge.
// Also sweep images that already failed before hydration or from cache on swap.

import type { ClientContext } from "../core/context.ts";

function markBrokenImage(img: Element): void {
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
}

export function handleImageError(event: Event): void {
  const img = event.target;
  if (!(img instanceof HTMLImageElement) || !img.matches("img[data-fallback-img]")) {
    return;
  }
  markBrokenImage(img);
}

export function sweepBrokenImages(root: ParentNode = document): void {
  if (root instanceof HTMLImageElement && root.matches("img[data-fallback-img]")) {
    if (root.complete && root.naturalWidth === 0) {
      markBrokenImage(root);
    }
    return;
  }
  for (const img of root.querySelectorAll<HTMLImageElement>("img[data-fallback-img]")) {
    if (img.complete && img.naturalWidth === 0) {
      markBrokenImage(img);
    }
  }
}

export function initImages(ctx: ClientContext, doc: Document = document): void {
  doc.addEventListener("error", handleImageError, true);
  if (doc.readyState !== "loading") {
    sweepBrokenImages(doc);
  }
  doc.addEventListener("DOMContentLoaded", () => {
    sweepBrokenImages(doc);
  });
  const win = doc.defaultView;
  if (win) {
    win.addEventListener("load", () => {
      sweepBrokenImages(doc);
    });
  }
  ctx.bus.on("htmx:afterSwap", (_event, detail) => {
    sweepBrokenImages(detail.target || doc);
  });
  ctx.bus.on("htmx:oobAfterSwap", (_event, detail) => {
    sweepBrokenImages(detail.target || doc);
  });
}
