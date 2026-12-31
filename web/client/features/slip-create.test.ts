import assert from "node:assert/strict";
import { test } from "node:test";

import type { ClientContext } from "../core/context.ts";
import { FakeDocument, FakeElement } from "../core/fake-dom.ts";
import { withGlobals } from "../core/test-globals.ts";
import {
  initSlipCreate,
  syncManageDeleteState,
  syncManageSubmitState,
  updateSelectedGamesCount,
} from "./slip-create.ts";

function element(tag: string, attrs: Record<string, string> = {}): FakeElement {
  const el = new FakeElement(tag);
  for (const [name, value] of Object.entries(attrs)) {
    el.setAttribute(name, value);
  }
  return el;
}

function noopContext(): ClientContext {
  return { bus: { on: () => () => {} } };
}

void test("updateSelectedGamesCount counts checked games with singular and plural copy", () => {
  const form = element("FORM");
  const counter = element("SPAN", { "data-selected-games-count": "" });
  const first = element("INPUT", { type: "checkbox", "data-game-day": "" });
  first.checked = true;
  const second = element("INPUT", { type: "checkbox", "data-game-day": "" });
  const third = element("INPUT", { type: "checkbox", "data-game-day": "" });
  third.checked = true;
  form.append(counter, first, second, third);

  updateSelectedGamesCount(form as unknown as HTMLFormElement);
  assert.equal(counter.textContent, "2 games selected");

  second.checked = true;
  first.checked = false;
  third.checked = false;
  updateSelectedGamesCount(form as unknown as HTMLFormElement);
  assert.equal(counter.textContent, "1 game selected");
});

void test("manage form submit and delete states follow acknowledgement and name", () => {
  const form = element("FORM", { "data-slip-name": " Sunday Parlay " });
  const ack = element("INPUT", { "data-ack-recurring": "" });
  const submit = element("BUTTON", { "data-manage-settings-submit": "" });
  const confirm = element("INPUT", { "data-delete-confirm-input": "" });
  const deleteSubmit = element("BUTTON", { "data-delete-submit": "" });
  form.append(ack, submit, confirm, deleteSubmit);

  syncManageSubmitState(form as unknown as HTMLFormElement);
  assert.equal(submit.disabled, true);
  ack.checked = true;
  syncManageSubmitState(form as unknown as HTMLFormElement);
  assert.equal(submit.disabled, false);

  confirm.value = "sunday";
  syncManageDeleteState(form as unknown as HTMLFormElement);
  assert.equal(deleteSubmit.disabled, true);
  confirm.value = " sunday parlay ";
  syncManageDeleteState(form as unknown as HTMLFormElement);
  assert.equal(deleteSubmit.disabled, false);
});

void test("play mode tiles update the input, pressed state, and Versus panel only", () => {
  const doc = new FakeDocument();
  const form = element("FORM", { "data-slip-create-form": "" });
  const input = element("INPUT", { "data-slip-play-mode-input": "" });
  const coop = element("BUTTON", { "data-slip-play-mode-btn": "coop" });
  const versus = element("BUTTON", { "data-slip-play-mode-btn": "versus" });
  coop.setAttribute("aria-pressed", "true");
  versus.setAttribute("aria-pressed", "false");
  const panel = element("DIV", { "data-slip-versus-panel": "" });
  form.append(input, coop, versus, panel);

  withGlobals({ Element: FakeElement }, () => {
    initSlipCreate(noopContext(), doc as unknown as Document);
    doc.dispatch("click", { target: versus } as unknown as Event);
  });
  assert.equal(input.value, "versus");
  assert.equal(versus.getAttribute("aria-pressed"), "true");
  assert.equal(coop.getAttribute("aria-pressed"), "false");
  assert.equal(panel.hidden, false);
  assert.equal(versus.classes.size, 0, "tile styling comes from CSS [aria-pressed], not JS classes");
});

void test("shortcut buttons set matching game checkboxes and skip disabled boxes", () => {
  const doc = new FakeDocument();
  const form = element("FORM", { "data-slip-create-form": "" });
  const counter = element("SPAN", { "data-selected-games-count": "" });
  const all = element("BUTTON", { "data-slate-shortcut": "all" });
  const clear = element("BUTTON", { "data-slate-shortcut": "clear" });
  const sat = element("BUTTON", { "data-slate-shortcut": "sat" });
  const sunBox = element("INPUT", { type: "checkbox", "data-game-day": "sun" });
  const satBox = element("INPUT", { type: "checkbox", "data-game-day": "sat" });
  const locked = element("INPUT", { type: "checkbox", "data-game-day": "locked" });
  locked.disabled = true;
  form.append(counter, all, clear, sat, sunBox, satBox, locked);

  withGlobals({ Element: FakeElement }, () => {
    initSlipCreate(noopContext(), doc as unknown as Document);
    doc.dispatch("click", { target: all } as unknown as Event);
  });
  assert.equal(sunBox.checked, true);
  assert.equal(satBox.checked, true);
  assert.equal(locked.checked, false);
  assert.equal(counter.textContent, "2 games selected");

  withGlobals({ Element: FakeElement }, () => {
    doc.dispatch("click", { target: sat } as unknown as Event);
  });
  assert.equal(sunBox.checked, false);
  assert.equal(satBox.checked, true);

  withGlobals({ Element: FakeElement }, () => {
    doc.dispatch("click", { target: clear } as unknown as Event);
  });
  assert.equal(satBox.checked, false);
  assert.equal(counter.textContent, "0 games selected");
});

void test("versus preset buttons update the rule fields and pressed state", () => {
  const doc = new FakeDocument();
  const form = element("FORM", { "data-slip-create-form": "" });
  const preset = element("BUTTON", {
    "data-versus-preset-btn": "",
    "data-chance-rule": "per_leg",
    "data-chance-min": "40",
    "data-chance-max": "60",
  });
  const other = element("BUTTON", { "data-versus-preset-btn": "" });
  const select = element("SELECT", { "data-versus-rule-select": "" });
  const min = element("INPUT", { "data-versus-min-input": "" });
  const max = element("INPUT", { "data-versus-max-input": "" });
  const bounds = element("DIV", { "data-versus-bounds": "" });
  form.append(preset, other, select, min, max, bounds);

  withGlobals({ Element: FakeElement }, () => {
    initSlipCreate(noopContext(), doc as unknown as Document);
    doc.dispatch("click", { target: preset } as unknown as Event);
  });
  assert.equal(select.value, "per_leg");
  assert.equal(min.value, "40");
  assert.equal(max.value, "60");
  assert.equal(bounds.hidden, false);
  assert.equal(preset.getAttribute("aria-pressed"), "true");
  assert.equal(other.getAttribute("aria-pressed"), "false");
  assert.equal(preset.classList.contains("border-accent"), true);
});
