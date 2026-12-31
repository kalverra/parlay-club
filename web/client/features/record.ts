// Record Book lazy sections keep what they have and show a short retry line
// when a fragment fails to load. Disclosures marked data-load-once keep
// retrying on the next tap until a request succeeds, then stop sending
// requests for subsequent toggles.

import type { ClientContext } from "../core/context.ts";
import type { HtmxEventDetail as CoreHtmxEventDetail } from "../core/htmx.ts";

type HtmxEvent = Event & { detail?: HtmxEventDetail };

interface HtmxEventDetail extends CoreHtmxEventDetail {
  elt?: HTMLElement | null;
  target?: HTMLElement | null;
}

export function initRecord(ctx: ClientContext): void {
  // Tap-to-open Record Book sections keep what they have and show a short retry
  // line when their follow-up fragment fails to load.
  function recordLazySection(event: HtmxEvent): Element | null {
    const source = event.detail && event.detail.elt;
    return source && source.closest ? source.closest("[data-record-lazy]") : null;
  }

  function showRecordSectionRetry(event: HtmxEvent): void {
    const section = recordLazySection(event);
    if (!section) {
      return;
    }
    const loading = section.querySelector("[data-record-loading]");
    const retry = section.querySelector("[data-record-retry]");
    if (loading) {
      loading.classList.add("hidden");
    }
    if (retry) {
      retry.classList.remove("hidden");
    }
  }

  function resetRecordSectionRetry(event: HtmxEvent): void {
    const section = recordLazySection(event);
    if (!section) {
      return;
    }
    const retry = section.querySelector("[data-record-retry]");
    if (!retry || retry.classList.contains("hidden")) {
      return;
    }
    const loading = section.querySelector("[data-record-loading]");
    retry.classList.add("hidden");
    if (loading) {
      loading.classList.remove("hidden");
    }
  }

  ctx.bus.on("htmx:beforeRequest", (event) => resetRecordSectionRetry(event), { target: "body" });
  ctx.bus.on("htmx:responseError", (event) => showRecordSectionRetry(event), { target: "body" });
  ctx.bus.on("htmx:sendError", (event) => showRecordSectionRetry(event), { target: "body" });
  ctx.bus.on("htmx:timeout", (event) => showRecordSectionRetry(event), { target: "body" });

  // Disclosures marked data-load-once keep retrying on the next tap until a
  // request succeeds, then stop sending requests for subsequent toggles.
  function loadOnceTarget(event: HtmxEvent): HTMLElement | null {
    const source = event.detail && event.detail.elt;
    return source && source.hasAttribute && source.hasAttribute("data-load-once") ? source : null;
  }

  ctx.bus.on(
    "htmx:beforeRequest",
    (event) => {
      const target = loadOnceTarget(event);
      if (target && target.dataset.loaded === "1") {
        event.preventDefault();
      }
    },
    { target: "body" },
  );

  ctx.bus.on(
    "htmx:afterRequest",
    (event, detail) => {
      const target = loadOnceTarget(event);
      if (target && detail.successful) {
        target.dataset.loaded = "1";
      }
    },
    { target: "body" },
  );

  function resetFailedDisclosure(event: HtmxEvent): void {
    const target = loadOnceTarget(event);
    if (!target || target.dataset.loaded === "1") {
      return;
    }
    const details = target.closest("details");
    if (details && details.open && target.tagName === "SUMMARY") {
      details.open = false;
    }
    if (target.hasAttribute("data-ticket-research-toggle")) {
      target.setAttribute("aria-expanded", "false");
      const row = target.closest(".pick-line-group, .ui-ticket-row");
      const drawer = row ? row.querySelector<HTMLElement>("[data-bet-preview-drawer]") : null;
      if (drawer) {
        drawer.hidden = true;
      }
    }
  }

  ctx.bus.on("htmx:responseError", (event) => resetFailedDisclosure(event), { target: "body" });
  ctx.bus.on("htmx:sendError", (event) => resetFailedDisclosure(event), { target: "body" });
  ctx.bus.on("htmx:timeout", (event) => resetFailedDisclosure(event), { target: "body" });
}
