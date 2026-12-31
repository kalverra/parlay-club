// The sandbox phone view toggle lives in the drawer partial, which HTMX swaps
// in after load. Inside the phone frame it leaves the frame for the same path
// in the normal browser layout; outside it opens the frame at the current path.

import type { ClientContext } from "../core/context.ts";

export function sandboxInPhoneFrame(win: Window = window): boolean {
  try {
    return win.self !== win.top;
  } catch {
    return true;
  }
}

export function syncSandboxPhoneToggles(doc: Document = document, win: Window = window): void {
  const inFrame = sandboxInPhoneFrame(win);
  doc.querySelectorAll("[data-sandbox-phone-toggle]").forEach((toggle) => {
    const label = toggle.querySelector("[data-sandbox-phone-toggle-label]");
    if (label) {
      label.textContent = inFrame ? "Web view" : "Phone view";
    }
  });
}

export function handleSandboxPhoneToggle(event: Event, win: Window = window): void {
  event.preventDefault();
  const path = win.location.pathname + win.location.search;
  if (sandboxInPhoneFrame(win)) {
    try {
      win.top?.location.assign(path);
      return;
    } catch {
      // Cross-origin embeds cannot navigate the top page; open the path in a top-level tab instead.
    }
    win.open(path, "_top");
    return;
  }
  win.location.assign("/dev/sandbox/phone?to=" + encodeURIComponent(path));
}

export function initSandboxPhone(ctx: ClientContext, doc: Document = document, win: Window = window): void {
  doc.addEventListener("click", (event) => {
    const toggle = event.target instanceof Element ? event.target.closest("[data-sandbox-phone-toggle]") : null;
    if (toggle) {
      handleSandboxPhoneToggle(event, win);
    }
  });
  ctx.bus.on("htmx:afterSwap", () => syncSandboxPhoneToggles(doc, win));
  syncSandboxPhoneToggles(doc, win);
}
