// Form feedback and leg reasoning controls. HTMX leaves a 4xx response in
// place by default; rule refusals answer 422 with a short message, so failed
// taps either put that message in the form that sent the request or show the
// shared toast. The leg reasoning sheet redraws its chips, tag limit, custom
// estimate, and under-Vegas warning locally as the person edits it.

import type { ClientContext } from "../core/context.ts";
import { formForEvent } from "../core/htmx.ts";
import type { HtmxEventDetail } from "../core/htmx.ts";
import { isUserTapOrWrite } from "../core/request-kind.ts";
import { showToast } from "../core/toast.ts";

export interface FormsState {
  pageClosing: boolean;
}

export function createFormsState(): FormsState {
  return { pageClosing: false };
}

export function showFormError(form: HTMLFormElement | null, message: string): boolean {
  const error = form && form.querySelector("[data-form-error]");
  if (!error) {
    return false;
  }

  error.textContent = message;
  error.classList.remove("hidden");
  return true;
}

export function hasOwnError(detail: HtmxEventDetail): boolean {
  const source = detail.elt;
  return Boolean(source && source.closest && source.closest("[data-own-error]"));
}

export function failedTapMessage(kind: string): string {
  if (kind === "sendError") {
    return "No connection. Check your signal and try again.";
  }
  if (kind === "timeout") {
    return "That took too long. Check your picks before trying again.";
  }
  return "That didn't go through. Try again.";
}

export function handleFailedTap(state: FormsState, event: Event, detail: HtmxEventDetail, kind: string): void {
  if (state.pageClosing) {
    return;
  }
  if (!isUserTapOrWrite(detail)) {
    return;
  }
  if (hasOwnError(detail)) {
    return;
  }

  const xhr = detail.xhr;
  if (kind === "responseError" && xhr && (xhr.status === 422 || xhr.status === 409)) {
    const message = (xhr.responseText || "").trim() || "That didn't go through. Try again.";
    if (!showFormError(formForEvent(event), message)) {
      showToast(message);
    }
    return;
  }

  showToast(failedTapMessage(kind));
}

export function reasoningFormFor(element: Element | null): HTMLFormElement | null {
  return element && element.closest ? element.closest("[data-leg-reasoning-form]") : null;
}

export function reasoningSelectedTier(form: HTMLFormElement): string {
  const checked = form.querySelector<HTMLInputElement>('input[name="conviction_tier"]:checked');
  return checked ? checked.value : "";
}

export function syncReasoningChipStyles(form: HTMLFormElement): void {
  for (const label of form.querySelectorAll<HTMLElement>("[data-reasoning-chip-label]")) {
    const input = label.querySelector<HTMLInputElement>("[data-reasoning-chip]");
    const active = Boolean(input && input.checked);
    label.classList.toggle("border-accent", active);
    label.classList.toggle("bg-accent-soft", active);
    label.classList.toggle("text-surface-2-ink", active);
    label.classList.toggle("border-line-strong", !active);
    label.classList.toggle("bg-surface-2", !active);
    label.classList.toggle("text-surface-2-ink-muted", !active);
  }
}

export function syncReasoningTagLimit(form: HTMLFormElement): void {
  const boxes = Array.from(form.querySelectorAll<HTMLInputElement>('input[name="reason_tags"]'));
  const limit = Number(form.dataset.reasoningMaxTags || "3");
  const checked = boxes.filter((box) => box.checked).length;
  for (const box of boxes) {
    box.disabled = !box.checked && checked >= limit;
  }
  const count = form.querySelector("[data-reasoning-tag-count]");
  if (count) {
    count.textContent = `${checked}/${limit}`;
  }
}

export function syncReasoningTakeCount(form: HTMLFormElement): void {
  const input = form.querySelector<HTMLInputElement>("[data-reasoning-take]");
  const count = form.querySelector("[data-reasoning-take-count]");
  if (!input || !count) {
    return;
  }
  const max = Number(form.dataset.reasoningMaxTake || "140");
  const length = Array.from(input.value || "").length;
  count.textContent = `${length}/${max}`;
}

export function syncReasoningImpact(form: HTMLFormElement): void {
  const impact = form.querySelector("[data-reasoning-impact]");
  if (!impact) {
    return;
  }
  const anchor = Number(form.dataset.reasoningAnchor || "");
  if (!Number.isFinite(anchor) || anchor <= 0) {
    return;
  }
  const tier = reasoningSelectedTier(form);
  let estimate = NaN;
  if (tier === "custom") {
    const input = form.querySelector<HTMLInputElement>("[data-reasoning-est]");
    estimate = input ? Number(input.value) : NaN;
  } else if (tier && tier !== "vibes") {
    const chip = form.querySelector<HTMLInputElement>('input[name="conviction_tier"]:checked');
    estimate = chip && chip.dataset.percent ? Number(chip.dataset.percent) : NaN;
  }

  const ticketProb = Number(form.dataset.reasoningTicketProb || "");
  const legProb = Number(form.dataset.reasoningLegProb || "");
  const hasTicket =
    Number.isFinite(ticketProb) &&
    ticketProb > 0 &&
    ticketProb < 1 &&
    Number.isFinite(legProb) &&
    legProb > 0 &&
    legProb < 1;

  if (!Number.isFinite(estimate) || estimate <= 0 || tier === "vibes" || tier === "") {
    let text = `Matches Vegas (${Math.round(anchor)}%)`;
    if (hasTicket) {
      text += ` · Ticket: ${Math.round(ticketProb * 100)}%`;
    }
    impact.textContent = text;
    return;
  }

  const rounded = Math.round(estimate);
  const delta = rounded - Math.round(anchor);
  const deltaStr = delta > 0 ? `+${delta} pts vs Vegas` : delta < 0 ? `${delta} pts vs Vegas` : "same as Vegas";
  let text = `Your read: ${rounded}% (${deltaStr})`;
  if (hasTicket) {
    const basePct = Math.round(ticketProb * 100);
    const nextProb = Math.min(Math.max((ticketProb / legProb) * (rounded / 100), 0.01), 0.99);
    const nextPct = Math.round(nextProb * 100);
    text += ` · Ticket: ${basePct}% → ${nextPct}%`;
  }
  impact.textContent = text;
}

export function syncReasoningCustom(form: HTMLFormElement): void {
  const custom = form.querySelector("[data-reasoning-custom]");
  if (!custom) {
    return;
  }
  const isCustom = reasoningSelectedTier(form) === "custom";
  custom.classList.toggle("hidden", !isCustom);
  const input = form.querySelector<HTMLInputElement>("[data-reasoning-est]");
  const slider = form.querySelector<HTMLInputElement>("[data-reasoning-slider]");
  const value = form.querySelector("[data-reasoning-custom-value]");
  if (!input || !slider) {
    return;
  }
  slider.value = input.value;
  if (value) {
    value.textContent = `${input.value || "0"}%`;
  }
}

export function updateReasoningEstForTier(form: HTMLFormElement, tier: string, chip: HTMLElement): void {
  const input = form.querySelector<HTMLInputElement>("[data-reasoning-est]");
  if (!input) {
    return;
  }
  if (tier === "custom") {
    const previous = form.dataset.reasoningTier || "";
    const anchor = Number(form.dataset.reasoningAnchor || "");
    if (previous !== "custom" && Number.isFinite(anchor) && anchor >= 1 && anchor <= 99) {
      input.value = String(Math.round(anchor));
    }
  } else if (tier === "vibes") {
    input.value = "";
  } else if (chip && chip.dataset.percent) {
    input.value = chip.dataset.percent;
  }
  form.dataset.reasoningTier = tier;
}

export function updateReasoningWarning(form: HTMLFormElement): void {
  const warning = form.querySelector("[data-reasoning-warning]");
  if (!warning) {
    return;
  }
  const anchor = Number(form.dataset.reasoningAnchor || "");
  if (!Number.isFinite(anchor) || anchor <= 0) {
    warning.classList.add("hidden");
    return;
  }
  const tier = reasoningSelectedTier(form);
  let estimate = NaN;
  if (tier === "custom") {
    const input = form.querySelector<HTMLInputElement>("[data-reasoning-est]");
    estimate = input ? Number(input.value) : NaN;
  } else if (tier && tier !== "vibes") {
    const chip = form.querySelector<HTMLInputElement>('input[name="conviction_tier"]:checked');
    estimate = chip && chip.dataset.percent ? Number(chip.dataset.percent) : NaN;
  }
  const show = Number.isFinite(estimate) && estimate > 0 && estimate < anchor;
  if (show) {
    const text = warning.querySelector("[data-reasoning-warning-text]");
    if (text) {
      text.textContent = `Heads up: you give this ${Math.round(estimate)}%. Vegas says ${Math.round(anchor)}%. You're betting against yourself.`;
    }
    warning.classList.remove("hidden");
  } else {
    warning.classList.add("hidden");
  }
}

export function initReasoningForm(form: HTMLFormElement | null): void {
  if (!form) {
    return;
  }
  syncReasoningChipStyles(form);
  syncReasoningTagLimit(form);
  syncReasoningTakeCount(form);
  syncReasoningCustom(form);
  syncReasoningImpact(form);
  updateReasoningWarning(form);
}

export function initReasoningForms(root: Element | null): void {
  if (!root) {
    return;
  }
  if (root instanceof HTMLFormElement && root.matches("[data-leg-reasoning-form]")) {
    initReasoningForm(root);
  }
  if (root.querySelectorAll) {
    for (const form of root.querySelectorAll<HTMLFormElement>("[data-leg-reasoning-form]")) {
      initReasoningForm(form);
    }
  }
}

export function initForms(ctx: ClientContext, doc: Document = document, win: Window = window): void {
  const state = createFormsState();

  ctx.bus.on(
    "htmx:beforeRequest",
    (event, detail) => {
      const error = formForEvent(event)?.querySelector("[data-form-error]");
      if (error) {
        error.textContent = "";
        error.classList.add("hidden");
      }
      void detail;
    },
    { target: "body" },
  );

  win.addEventListener("pagehide", () => {
    state.pageClosing = true;
  });
  win.addEventListener("pageshow", () => {
    state.pageClosing = false;
  });

  ctx.bus.on(
    "htmx:responseError",
    (event, detail) => {
      if (!detail.xhr) {
        return;
      }
      handleFailedTap(state, event, detail, "responseError");
    },
    { target: "body" },
  );
  ctx.bus.on("htmx:sendError", (event, detail) => handleFailedTap(state, event, detail, "sendError"), {
    target: "body",
  });
  ctx.bus.on("htmx:timeout", (event, detail) => handleFailedTap(state, event, detail, "timeout"), {
    target: "body",
  });

  doc.addEventListener("change", (event) => {
    const target = event.target instanceof Element ? event.target : null;
    if (!target) {
      return;
    }
    const form = reasoningFormFor(target);
    if (!form) {
      return;
    }
    if (target.matches("[data-reasoning-chip]")) {
      updateReasoningEstForTier(form, (target as HTMLInputElement).value, target as HTMLElement);
      syncReasoningChipStyles(form);
      syncReasoningCustom(form);
      syncReasoningImpact(form);
      updateReasoningWarning(form);
      return;
    }
    if (target.matches("[data-reasoning-tag]")) {
      syncReasoningTagLimit(form);
    }
  });

  doc.addEventListener("click", (event) => {
    const target = event.target instanceof Element ? event.target : null;
    if (!target) {
      return;
    }
    const form = reasoningFormFor(target);
    if (!form) {
      return;
    }
    const stepBtn = target.closest<HTMLElement>("[data-reasoning-step]");
    if (stepBtn) {
      const delta = Number(stepBtn.dataset.reasoningStep || "0");
      const input = form.querySelector<HTMLInputElement>("[data-reasoning-est]");
      const slider = form.querySelector<HTMLInputElement>("[data-reasoning-slider]");
      if (input && Number.isFinite(delta) && delta !== 0) {
        const cur = Number(input.value || form.dataset.reasoningAnchor || "50");
        const next = Math.min(99, Math.max(1, (Number.isFinite(cur) ? Math.round(cur) : 50) + delta));
        input.value = String(next);
        if (slider) {
          slider.value = String(next);
        }
        syncReasoningImpact(form);
        updateReasoningWarning(form);
      }
      return;
    }
    const saveNextBtn = target.closest<HTMLElement>("[data-reasoning-save-next]");
    if (saveNextBtn) {
      form.dataset.reasoningAdvanceNext = "1";
      return;
    }
    const submitBtn = target.closest<HTMLButtonElement>('button[type="submit"]');
    if (submitBtn) {
      delete form.dataset.reasoningAdvanceNext;
      if (submitBtn.value === "clear") {
        form.dataset.reasoningClearing = "1";
      } else {
        delete form.dataset.reasoningClearing;
      }
    }
  });

  // Tap-again-to-clear for Biggest risk? radio chips.
  doc.addEventListener("pointerdown", (event) => {
    const target = event.target instanceof Element ? event.target : null;
    const label = target?.closest("label");
    const risk = label?.querySelector<HTMLInputElement>("[data-reasoning-risk]");
    if (risk) {
      risk.dataset.wasChecked = risk.checked ? "1" : "";
    }
  });
  doc.addEventListener("click", (event) => {
    const target = event.target instanceof Element ? event.target : null;
    const label = target?.closest("label");
    const risk = label?.querySelector<HTMLInputElement>("[data-reasoning-risk]");
    if (risk && risk.dataset.wasChecked === "1") {
      event.preventDefault();
      risk.checked = false;
      delete risk.dataset.wasChecked;
    }
  });

  doc.addEventListener("input", (event) => {
    const target = event.target instanceof Element ? event.target : null;
    if (!target) {
      return;
    }
    const form = reasoningFormFor(target);
    if (!form) {
      return;
    }
    if (target.matches("[data-reasoning-take]")) {
      syncReasoningTakeCount(form);
      return;
    }
    if (!target.matches("[data-reasoning-slider], [data-reasoning-est]")) {
      return;
    }
    const input = form.querySelector<HTMLInputElement>("[data-reasoning-est]");
    const slider = form.querySelector<HTMLInputElement>("[data-reasoning-slider]");
    const value = form.querySelector("[data-reasoning-custom-value]");
    const targetInput = target as HTMLInputElement;
    if (target.matches("[data-reasoning-slider]") && input) {
      input.value = targetInput.value;
    } else if (target.matches("[data-reasoning-est]") && slider) {
      slider.value = targetInput.value;
    }
    if (value) {
      value.textContent = `${targetInput.value || "0"}%`;
    }
    syncReasoningImpact(form);
    updateReasoningWarning(form);
  });

  ctx.bus.on("htmx:afterSwap", (_event, detail) => {
    const target = detail.target || null;
    if (target instanceof Element && target.id === "leg-sheet-body") {
      initReasoningForms(target);
    }
  });
}
