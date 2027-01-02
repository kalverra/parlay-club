import assert from "node:assert/strict";
import { test } from "node:test";

import { FakeElement } from "../core/fake-dom.ts";
import { withGlobals } from "../core/test-globals.ts";
import {
  bankrollConviction,
  bankrollFormatDollars,
  bankrollFormatUnits,
  bankrollHorizon,
  bankrollInputNumber,
  bankrollKelly,
  bankrollKellyScale,
  bankrollLimit,
  bankrollLimitCopyFor,
  bankrollPeriodTitle,
  bankrollRoundFriendly,
  syncTrayBankroll,
  syncWagerBankroll,
} from "./bankroll.ts";

function element(tag: string, attrs: Record<string, string> = {}): FakeElement {
  const el = new FakeElement(tag);
  for (const [name, value] of Object.entries(attrs)) {
    el.setAttribute(name, value);
  }
  return el;
}

void test("bankrollFormatDollars and bankrollFormatUnits format cents and units", () => {
  assert.equal(bankrollFormatDollars(0), "$0");
  assert.equal(bankrollFormatDollars(12.5), "$12.50");
  assert.equal(bankrollFormatDollars(100), "$100");
  assert.equal(bankrollFormatDollars(-3.25), "-$3.25");
  assert.equal(bankrollFormatDollars(Number.NaN), "");
  assert.equal(bankrollFormatUnits(1), "1.0u");
  assert.equal(bankrollFormatUnits(1.25), "1.25u");
  assert.equal(bankrollFormatUnits(0), "");
  assert.equal(bankrollPeriodTitle("week"), "Week");
  assert.equal(bankrollPeriodTitle(""), "");
  assert.equal(bankrollInputNumber(12.345), "12.35");
  assert.equal(bankrollInputNumber(Number.POSITIVE_INFINITY), "");
});

void test("bankrollRoundFriendly steps by half dollars, dollars, and fives", () => {
  assert.equal(bankrollRoundFriendly(0, 100), 1);
  assert.equal(bankrollRoundFriendly(2.3, 100), 2.5);
  assert.equal(bankrollRoundFriendly(12.4, 100), 12);
  assert.equal(bankrollRoundFriendly(52, 100), 50);
  assert.equal(bankrollRoundFriendly(500, 20), 20);
  assert.equal(bankrollRoundFriendly(5, 0), 0);
});

void test("bankrollKelly and bankrollHorizon apply boosts, conviction, and limits", () => {
  assert.deepEqual(bankrollConviction({ rated: 2.9, vibes: -1, playerProb: 0.6 }), {
    rated: 2,
    vibes: 0,
    playerProb: 0.6,
  });
  assert.deepEqual(bankrollConviction(null), { rated: 0, vibes: 0, playerProb: 0 });
  assert.equal(bankrollKellyScale(0.5, 0), 1);
  assert.equal(bankrollKellyScale(0.2, 0), 0.5);
  assert.equal(bankrollKellyScale(0.2, 100), 0.7);

  const base = bankrollKelly(100, 5, 100, 0.5, 0);
  assert.equal(base.amount, 5);
  assert.equal(base.label, "$5 · 1.0u");
  assert.equal(bankrollKelly(0, 5, 100, 0.5, 0).amount, 0);

  const boosted = bankrollKelly(100, 5, 100, 0.5, 50);
  assert.equal(boosted.amount, 6, "boost lifts the suggestion and rounds friendly");

  const vibes = bankrollKelly(100, 5, 100, 0.5, 0, { vibes: 1 });
  assert.equal(vibes.amount, base.amount);
  assert.equal(vibes.note, "");

  const horizon = bankrollHorizon(100, 4, 2, 0);
  assert.equal(horizon.remainingBets, 8);
  assert.equal(horizon.weeklyBudget, 25);
  assert.match(horizon.label, /\$13\/bet/);
  const horizonVibes = bankrollHorizon(100, 4, 2, 0, { vibes: 1 });
  assert.equal(horizonVibes.amount, horizon.amount);
  assert.equal(horizonVibes.note, "");
});

void test("bankrollLimit computes status, width, and copy", () => {
  const inactive = bankrollLimit(0, 0, "none", "spend", 0, false);
  assert.equal(inactive.active, false);
  assert.equal(inactive.summary, "No soft limit set.");

  const ok = bankrollLimit(40, 100, "week", "spend", 10, true);
  assert.equal(ok.status, "ok");
  assert.equal(ok.width, 50);
  assert.equal(ok.copy, "$50 left in your weekly spend limit.");

  const near = bankrollLimit(85, 100, "week", "loss", 0, false);
  assert.equal(near.status, "near");
  assert.match(near.headline, /85% of your weekly loss limit/);

  const over = bankrollLimit(120, 100, "month", "spend", 0, false);
  assert.equal(over.status, "over");
  assert.match(over.headline, /\$20 past your monthly spend limit/);
});

void test("bankrollLimitCopyFor reads an active limit container", () => {
  const note = element("P", {
    "data-limit-active": "true",
    "data-limit-used": "40",
    "data-limit-amount": "100",
    "data-limit-period": "week",
    "data-limit-kind": "spend",
  });
  note.dataset.limitActive = "true";
  note.dataset.limitUsed = "40";
  note.dataset.limitAmount = "100";
  note.dataset.limitPeriod = "week";
  note.dataset.limitKind = "spend";
  withGlobals({ HTMLElement: FakeElement }, () => {
    assert.equal(bankrollLimitCopyFor(note as unknown as Element, 10, true), "$50 left in your weekly spend limit.");
    assert.equal(bankrollLimitCopyFor(element("P") as unknown as Element, 10, true), "");
  });
});

void test("syncWagerBankroll redraws the suggestion and heads-up copy", () => {
  const form = element("FORM");
  const container = element("DIV", { "data-wager-bankroll": "" });
  container.dataset.available = "100";
  container.dataset.sizingMode = "kelly";
  container.dataset.baseUnitPct = "5";
  container.dataset.fairProb = "0.5";
  container.dataset.limitActive = "true";
  container.dataset.limitUsed = "80";
  container.dataset.limitAmount = "100";
  container.dataset.limitPeriod = "week";
  container.dataset.limitKind = "spend";
  container.setAttribute("data-balance-headroom", "");
  container.dataset.balanceHeadroom = "5";

  const stake = element("INPUT", { name: "stake" });
  stake.value = "10";
  const odds = element("INPUT", { name: "odds" });
  odds.value = "+100";
  const boost = element("INPUT", { name: "boost" });
  boost.value = "";
  const fee = element("INPUT", { name: "protection_fee" });
  fee.value = "";
  const suggestion = element("SPAN", { "data-wager-suggestion": "" });
  const suggestionNote = element("P", { "data-wager-suggestion-note": "" });
  const useButton = element("BUTTON", { "data-stake-preset": "" });
  const limit = element("P", { "data-wager-limit-heads-up": "" });
  const balance = element("P", { "data-wager-balance-heads-up": "" });
  const wrapper = element("DIV", { "data-wager-heads-up": "" });
  container.append(suggestion, suggestionNote, useButton, limit, balance, wrapper);
  form.append(container, stake, odds, boost, fee);

  withGlobals({ Element: FakeElement, HTMLElement: FakeElement }, () => {
    syncWagerBankroll(form as unknown as Element);
  });
  assert.match(suggestion.textContent, /^Suggested: \$5/);
  assert.equal(useButton.textContent, "Use $5");
  assert.equal(useButton.getAttribute("data-stake-preset"), "5");
  assert.match(limit.textContent, /90% of your weekly spend limit/);
  assert.match(balance.textContent, /\$5 over your \$5 available balance/);
  assert.equal(limit.classList.contains("hidden"), false);
  assert.equal(wrapper.classList.contains("hidden"), false);
});

void test("syncWagerBankroll disables odds when price unknown, falls back to reference odds, and toggles boost hint", () => {
  const form = element("FORM");
  form.dataset.straightDecimal = "5";
  const container = element("DIV", { "data-wager-bankroll": "" });
  container.dataset.available = "100";
  container.dataset.sizingMode = "kelly";
  container.dataset.baseUnitPct = "5";
  container.dataset.fairProb = "0.25";
  const suggestion = element("SPAN", { "data-wager-suggestion": "" });
  container.append(suggestion);

  const odds = element("INPUT", { name: "odds" });
  odds.value = "";
  const boost = element("INPUT", { name: "boost" });
  boost.value = "25";
  const unknown = element("INPUT", { name: "price_unknown" });
  const hint = element("P", { "data-wager-boost-hint": "" });
  hint.classList.add("hidden");
  form.append(container, odds, boost, unknown, hint);

  withGlobals({ Element: FakeElement, HTMLElement: FakeElement }, () => {
    // Empty odds falls back to straightDecimal=5 (+400) for suggestion; hint stays hidden.
    syncWagerBankroll(form as unknown as Element);
    assert.match(suggestion.textContent, /^Suggested: \$/);
    assert.equal(hint.classList.contains("hidden"), true);

    // Typed odds beating straight math with boost > 0 shows hint.
    odds.value = "+500";
    syncWagerBankroll(form as unknown as Element);
    assert.equal(hint.classList.contains("hidden"), false);

    // Unknown checked disables odds and hides hint.
    (unknown as unknown as { checked: boolean }).checked = true;
    syncWagerBankroll(form as unknown as Element);
    assert.equal((odds as unknown as { disabled: boolean }).disabled, true);
    assert.equal((odds as unknown as { required: boolean }).required, false);
    assert.equal(hint.classList.contains("hidden"), true);
  });
});

void test("syncTrayBankroll prints the remaining headroom on the tray note", () => {
  const container = element("DIV");
  const note = element("P", { "data-tray-bankroll": "" });
  note.dataset.limitActive = "true";
  note.dataset.limitUsed = "40";
  note.dataset.limitAmount = "100";
  note.dataset.limitPeriod = "week";
  note.dataset.limitKind = "spend";
  container.append(note);
  withGlobals({ Element: FakeElement, HTMLElement: FakeElement }, () => {
    syncTrayBankroll(container as unknown as Element, 10);
  });
  assert.equal(note.textContent, "$50 left in your weekly spend limit.");
  assert.equal(note.classList.contains("hidden"), false);
});
