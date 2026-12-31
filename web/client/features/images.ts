// Image load errors do not bubble, so listen in capture phase to hide any
// failed team logo or player portrait and reveal its sibling fallback badge.

import type { ClientContext } from "../core/context.ts";

export function handleImageError(event: Event): void {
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
}

export function initImages(_ctx: ClientContext, doc: Document = document): void {
  doc.addEventListener("error", handleImageError, true);
}
