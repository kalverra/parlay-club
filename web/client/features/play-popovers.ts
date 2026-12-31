// Interactive timeline play marker popovers on live and settled game cards.
// Uses delegated listeners so HTMX slip-updated / board-updated swaps keep
// working without re-binding.

import type { ClientContext } from "../core/context.ts";

export interface PlayPopoverParts {
  wrap: Element;
  marker: HTMLElement;
  popover: HTMLElement;
}

export interface PlayPopoverRect {
  left: number;
  right: number;
  width: number;
}

export interface PlayPopoverClampInput {
  rect: PlayPopoverRect;
  bounds: PlayPopoverRect | null;
  viewportWidth: number;
  margin?: number;
}

const playPopoverMargin = 12;

// playPopoverShift returns the horizontal offset (in pixels) that keeps the
// popover inside the viewport or its card bounds.
export function playPopoverShift(input: PlayPopoverClampInput): number {
  const margin = input.margin ?? playPopoverMargin;
  let minLeft = margin;
  let maxRight = input.viewportWidth - margin;
  if (input.bounds && input.bounds.width >= input.rect.width) {
    minLeft = Math.max(minLeft, input.bounds.left);
    maxRight = Math.min(maxRight, input.bounds.right);
  }
  if (input.rect.left < minLeft) {
    return minLeft - input.rect.left;
  }
  if (input.rect.right > maxRight) {
    return maxRight - input.rect.right;
  }
  return 0;
}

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

export function clampPlayPopover(wrap: Element, popover: HTMLElement): void {
  popover.style.marginLeft = "";
  const rect = popover.getBoundingClientRect();
  if (!rect.width) {
    return;
  }
  const boundsEl = wrap.closest("[data-game-progress]") || wrap.closest("article, section");
  const boundsRect = boundsEl ? boundsEl.getBoundingClientRect() : null;
  const bounds =
    boundsRect && boundsRect.width >= rect.width
      ? { left: boundsRect.left, right: boundsRect.right, width: boundsRect.width }
      : null;
  const shift = playPopoverShift({
    rect: { left: rect.left, right: rect.right, width: rect.width },
    bounds,
    viewportWidth: window.innerWidth,
  });
  if (shift !== 0) {
    popover.style.marginLeft = `${Math.round(shift)}px`;
  }
}

export function closePlayPopover(wrap: Element | null = activePlayPopoverWrap): void {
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

export function openPlayPopover(wrap: Element | null, { pinned = false }: { pinned?: boolean } = {}): void {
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

export function initPlayPopovers(ctx: ClientContext): void {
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

  ctx.bus.on("htmx:beforeSwap", () => {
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
}
