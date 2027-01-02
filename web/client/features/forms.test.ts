import assert from "node:assert/strict";
import { test } from "node:test";

import { FakeDocument, FakeElement } from "../core/fake-dom.ts";
import type { HtmxEventDetail } from "../core/htmx.ts";
import { withGlobals } from "../core/test-globals.ts";
import {
  createFormsState,
  failedTapMessage,
  handleFailedTap,
  hasOwnError,
  showFormError,
  syncReasoningChipStyles,
  syncReasoningImpact,
  syncReasoningTagLimit,
  syncReasoningTakeCount,
  updateReasoningEstForTier,
  updateReasoningWarning,
} from "./forms.ts";

function element(tag: string, attrs: Record<string, string> = {}): FakeElement {
  const el = new FakeElement(tag);
  for (const [name, value] of Object.entries(attrs)) {
    el.setAttribute(name, value);
  }
  return el;
}

function userWriteDetail(overrides: Partial<HtmxEventDetail> = {}): HtmxEventDetail {
  return {
    requestConfig: { verb: "post", triggeringEvent: { type: "click" } },
    ...overrides,
  };
}

void test("failedTapMessage covers connection, timeout, and generic refusals", () => {
  assert.equal(failedTapMessage("sendError"), "No connection. Check your signal and try again.");
  assert.equal(failedTapMessage("timeout"), "That took too long. Check your picks before trying again.");
  assert.equal(failedTapMessage("responseError"), "That didn't go through. Try again.");
});

void test("showFormError writes the message and reveals the slot", () => {
  const form = element("FORM");
  const error = element("P", { "data-form-error": "" });
  error.classList.add("hidden");
  form.appendChild(error);
  assert.equal(showFormError(form as unknown as HTMLFormElement, "Name exists"), true);
  assert.equal(error.textContent, "Name exists");
  assert.equal(error.classList.contains("hidden"), false);
  assert.equal(showFormError(element("FORM") as unknown as HTMLFormElement, "x"), false);
});

void test("handleFailedTap puts 422 refusals in the form or toasts inside the top dialog", () => {
  const form = element("FORM");
  const error = element("P", { "data-form-error": "" });
  error.classList.add("hidden");
  const input = element("INPUT");
  form.append(error, input);
  const event = { detail: { elt: input } } as unknown as Event;
  const state = createFormsState();

  handleFailedTap(
    state,
    event,
    userWriteDetail({ elt: input as unknown as Element, xhr: { status: 422, responseText: " Name exists " } }),
    "responseError",
  );
  assert.equal(error.textContent, "Name exists");
  assert.equal(error.classList.contains("hidden"), false);

  const doc = new FakeDocument();
  const dialog = element("DIALOG");
  dialog.setAttribute("open", "");
  doc.body.appendChild(dialog);
  withGlobals({ document: doc, setTimeout: () => 1, clearTimeout: () => {} }, () => {
    handleFailedTap(
      state,
      { detail: { elt: input } } as unknown as Event,
      userWriteDetail({ elt: input as unknown as Element, xhr: { status: 500, responseText: "boom" } }),
      "responseError",
    );
  });
  assert.equal(form.querySelector("[data-form-error]")?.textContent, "Name exists");
  assert.equal(dialog.children.length, 1);
  assert.equal(dialog.children[0].id, "app-toast");
  assert.equal(dialog.children[0].textContent, "That didn't go through. Try again.");
});

void test("handleFailedTap skips page-closing, background, and own-error requests", () => {
  const state = createFormsState();
  const event = { detail: {} } as unknown as Event;
  let calls = 0;
  withGlobals(
    {
      document: {
        getElementById: () => {
          calls += 1;
          return null;
        },
        querySelectorAll: () => [],
        body: { append: () => {} },
      },
      setTimeout: () => 1,
      clearTimeout: () => {},
    },
    () => {
      state.pageClosing = true;
      handleFailedTap(state, event, userWriteDetail({ elt: element("DIV") as unknown as Element }), "sendError");
      state.pageClosing = false;
      handleFailedTap(state, event, { requestConfig: { verb: "get", triggeringEvent: { type: "load" } } }, "sendError");
      const own = element("DIV", { "data-own-error": "" });
      handleFailedTap(state, event, userWriteDetail({ elt: own as unknown as Element }), "sendError");
    },
  );
  assert.equal(calls, 0);
});

void test("hasOwnError checks the source element ancestry", () => {
  const own = element("DIV", { "data-own-error": "" });
  const child = element("SPAN");
  own.appendChild(child);
  assert.equal(hasOwnError({ elt: child as unknown as Element }), true);
  assert.equal(hasOwnError({ elt: element("SPAN") as unknown as Element }), false);
  assert.equal(hasOwnError({}), false);
});

void test("reasoning controls update tags, custom estimate, and under-Vegas warning", () => {
  const form = element("FORM");
  form.dataset.reasoningMaxTags = "2";
  form.dataset.reasoningAnchor = "60";
  const tag1 = element("INPUT", { name: "reason_tags" });
  const tag2 = element("INPUT", { name: "reason_tags" });
  const tag3 = element("INPUT", { name: "reason_tags" });
  tag1.checked = true;
  tag2.checked = true;
  form.append(tag1, tag2, tag3);
  syncReasoningTagLimit(form as unknown as HTMLFormElement);
  assert.equal(tag3.disabled, true);
  assert.equal(tag1.disabled, false);

  const est = element("INPUT", { "data-reasoning-est": "" });
  const chip = element("INPUT", { "data-reasoning-chip": "" });
  chip.dataset.percent = "40";
  form.append(est, chip);
  form.dataset.reasoningTier = "chips";
  updateReasoningEstForTier(form as unknown as HTMLFormElement, "custom", chip as unknown as HTMLElement);
  assert.equal(est.value, "60");
  assert.equal(form.dataset.reasoningTier, "custom");
  updateReasoningEstForTier(form as unknown as HTMLFormElement, "chips", chip as unknown as HTMLElement);
  assert.equal(est.value, "40");
  updateReasoningEstForTier(form as unknown as HTMLFormElement, "vibes", chip as unknown as HTMLElement);
  assert.equal(est.value, "");

  const warning = element("DIV", { "data-reasoning-warning": "" });
  const warningText = element("P", { "data-reasoning-warning-text": "" });
  warning.appendChild(warningText);
  const custom = element("DIV", { "data-reasoning-custom": "" });
  form.append(warning, custom);
  // The warning reads the checked tier input, so set it to the custom estimate.
  const checked = element("INPUT", { name: "conviction_tier" });
  checked.checked = true;
  checked.value = "custom";
  form.appendChild(checked);
  est.value = "40";
  withGlobals({ Element: FakeElement }, () => {
    updateReasoningWarning(form as unknown as HTMLFormElement);
  });
  assert.equal(warning.classList.contains("hidden"), false);
  assert.match(warningText.textContent, /you give this 40%.*Vegas says 60%/);
});

void test("reasoning chip styles use surface-2-ink tokens, take count, tag count, and live impact", () => {
  const form = element("FORM");
  form.dataset.reasoningMaxTags = "3";
  form.dataset.reasoningAnchor = "52";
  form.dataset.reasoningTicketProb = "0.26";
  form.dataset.reasoningLegProb = "0.52";

  const labelActive = element("LABEL", { "data-reasoning-chip-label": "" });
  const radioActive = element("INPUT", { name: "conviction_tier", "data-reasoning-chip": "" });
  radioActive.checked = true;
  radioActive.value = "slight";
  radioActive.dataset.percent = "57";
  labelActive.appendChild(radioActive);

  const labelIdle = element("LABEL", { "data-reasoning-chip-label": "" });
  const radioIdle = element("INPUT", { name: "conviction_tier", "data-reasoning-chip": "" });
  radioIdle.checked = false;
  radioIdle.value = "vibes";
  labelIdle.appendChild(radioIdle);

  const tag1 = element("INPUT", { name: "reason_tags" });
  tag1.checked = true;
  const tagCount = element("SPAN", { "data-reasoning-tag-count": "" });

  const takeInput = element("INPUT", { name: "take", "data-reasoning-take": "" });
  takeInput.value = "Bills by a million";
  const takeCount = element("SPAN", { "data-reasoning-take-count": "" });

  const impact = element("P", { "data-reasoning-impact": "" });

  form.append(labelActive, labelIdle, tag1, tagCount, takeInput, takeCount, impact);

  syncReasoningChipStyles(form as unknown as HTMLFormElement);
  assert.equal(labelActive.classList.contains("text-surface-2-ink"), true);
  assert.equal(labelActive.classList.contains("text-ink"), false);
  assert.equal(labelIdle.classList.contains("text-surface-2-ink-muted"), true);
  assert.equal(labelIdle.classList.contains("text-ink-muted"), false);

  syncReasoningTagLimit(form as unknown as HTMLFormElement);
  assert.equal(tagCount.textContent, "1/3");

  syncReasoningTakeCount(form as unknown as HTMLFormElement);
  assert.equal(takeCount.textContent, "18/140");

  syncReasoningImpact(form as unknown as HTMLFormElement);
  assert.match(impact.textContent, /57% \(\+5 pts vs Vegas\)/);
  assert.match(impact.textContent, /Ticket: 26% → 28%/);
});
