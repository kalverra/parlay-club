// Bankroll previews. The /bankroll page renders the saved Kelly ladder,
// horizon budget, and limit bar server-side; these helpers redraw the same
// math locally as the person edits a form or a stake so no request is needed.
// Every number matches internal/bankroll.

import type { ClientContext } from "../core/context.ts";
import { swappedRoot } from "../core/dom.ts";

export interface ConvictionInput {
  rated?: number;
  vibes?: number;
  playerProb?: number;
}

export interface ResolvedConviction {
  rated: number;
  vibes: number;
  playerProb: number;
}

export interface KellyResult {
  amount: number;
  unit?: number;
  baseUnit?: number;
  scale?: number;
  units?: string;
  label: string;
  note: string;
}

export interface HorizonResult {
  amount: number;
  weeklyBudget: number;
  weeksLeft: number;
  remainingBets: number;
  label: string;
  note: string;
}

export interface LimitState {
  active: boolean;
  status: string;
  ratio: number;
  percent: number;
  width: number;
  barClass: string;
  name: string;
  summary: string;
  headline: string;
  copy: string;
}

export function bankrollFormatDollars(amount: number): string {
  if (!Number.isFinite(amount)) {
    return "";
  }
  const negative = amount < 0;
  const cents = Math.round(Math.abs(amount) * 100);
  const value = cents % 100 === 0 ? `$${Math.trunc(cents / 100)}` : `$${(cents / 100).toFixed(2)}`;
  return negative ? `-${value}` : value;
}

export function bankrollRoundFriendly(amount: number, available: number): number {
  if (!(available > 0) || !Number.isFinite(available)) {
    return 0;
  }
  if (!(amount > 0) || !Number.isFinite(amount)) {
    amount = 0;
  }
  const capped = Math.min(amount, available);
  let step = 0.5;
  if (capped >= 5 && capped <= 50) {
    step = 1;
  } else if (capped > 50) {
    step = 5;
  }
  let rounded = Math.round(capped / step) * step;
  const floor = Math.min(1, available);
  if (rounded < floor) {
    rounded = floor;
  }
  if (rounded > available) {
    rounded = available;
  }
  return Math.round(rounded * 100) / 100;
}

export function bankrollFormatUnits(units: number): string {
  if (!(units > 0) || !Number.isFinite(units)) {
    return "";
  }
  const rounded = Math.round(units * 100) / 100;
  if (Math.abs(rounded * 10 - Math.round(rounded * 10)) < 1e-9) {
    return `${rounded.toFixed(1)}u`;
  }
  return `${rounded.toFixed(2)}u`;
}

export function bankrollPeriodTitle(period: string): string {
  return period ? period.charAt(0).toUpperCase() + period.slice(1) : "";
}

export function bankrollKellyScale(probability: number, boost: number): number {
  const qOverP = (1 - probability) / probability;
  let scale = Math.min(Math.max(1 / Math.sqrt(Math.max(qOverP, 1)), 0.15), 1);
  if (boost > 0) {
    scale = Math.min(scale * (1 + Math.min(boost, 100) / 250), 1.25);
  }
  return scale;
}

export function bankrollConviction(value: ConvictionInput | null | undefined): ResolvedConviction {
  if (!value) {
    return { rated: 0, vibes: 0, playerProb: 0 };
  }
  return {
    rated: Math.max(0, typeof value.rated === "number" && Number.isFinite(value.rated) ? Math.trunc(value.rated) : 0),
    vibes: Math.max(0, typeof value.vibes === "number" && Number.isFinite(value.vibes) ? Math.trunc(value.vibes) : 0),
    playerProb: typeof value.playerProb === "number" && Number.isFinite(value.playerProb) ? value.playerProb : 0,
  };
}

export function bankrollKelly(
  available: number,
  baseUnitPct: number,
  odds: number,
  fairProb: number,
  boost: number,
  convictionInput?: ConvictionInput | null,
): KellyResult {
  if (!(available > 0) || !Number.isFinite(available)) {
    return { amount: 0, label: bankrollFormatDollars(0), note: "" };
  }
  const basePct = Number.isFinite(baseUnitPct) && baseUnitPct > 0 ? baseUnitPct : 5;
  const baseUnit = available * (basePct / 100);
  const decimal = odds > 0 ? 1 + odds / 100 : odds < 0 ? 1 + 100 / -odds : 0;
  let probability = fairProb;
  if (!(probability > 0 && probability < 1)) {
    probability = decimal > 1 ? 1 / decimal : 0.5;
  }
  const conviction = bankrollConviction(convictionInput);
  const marketScale = bankrollKellyScale(probability, boost);
  let scale = marketScale;
  if (conviction.playerProb > 0 && conviction.rated > 0 && marketScale > 0) {
    const blendedProb = Math.min(Math.max(0.75 * probability + 0.25 * conviction.playerProb, 0.01), 0.99);
    const blendedScale = bankrollKellyScale(blendedProb, boost);
    const ratio = Math.min(Math.max(blendedScale / marketScale, 0.75), 1.25);
    scale = marketScale * ratio;
  } else if (conviction.vibes > 0 && conviction.rated === 0) {
    scale = Math.max(marketScale * 0.75, 0.15);
  }
  const marketAmount = bankrollRoundFriendly(Math.min(baseUnit * marketScale, available), available);
  const amount = bankrollRoundFriendly(Math.min(baseUnit * scale, available), available);
  const units = baseUnit > 0 ? bankrollFormatUnits(amount / baseUnit) : "";
  let label = units ? `${bankrollFormatDollars(amount)} · ${units}` : bankrollFormatDollars(amount);
  let note = "";
  const pureVibes = conviction.vibes > 0 && conviction.rated === 0;
  if (pureVibes) {
    if (amount !== marketAmount) {
      note = `Vibes pick — kept light at ${bankrollFormatDollars(amount)} (market-scaled ${bankrollFormatDollars(marketAmount)}).`;
    }
  } else if (amount !== marketAmount) {
    label = `${bankrollFormatDollars(amount)} · market ${bankrollFormatDollars(marketAmount)}, nudged for your read`;
  }
  return { amount, baseUnit, scale, units, label, note };
}

export function bankrollHorizon(
  available: number,
  weeksLeft: number,
  betsPerWeek: number,
  placed: number,
  convictionInput?: ConvictionInput | null,
): HorizonResult {
  const weeks = Math.max(1, Number.isFinite(weeksLeft) ? Math.trunc(weeksLeft) : 1);
  const perWeek = Math.max(1, Number.isFinite(betsPerWeek) ? Math.trunc(betsPerWeek) : 2);
  const already = Math.max(0, Number.isFinite(placed) ? Math.trunc(placed) : 0);
  const safeAvailable = available > 0 && Number.isFinite(available) ? available : 0;
  const remainingBets = Math.max((weeks - 1) * perWeek + Math.max(perWeek - already, 1), 1);
  const weeklyBudget = safeAvailable / weeks;
  const marketAmount = bankrollRoundFriendly(Math.min(safeAvailable / remainingBets, safeAvailable), safeAvailable);
  const conviction = bankrollConviction(convictionInput);
  let amount = marketAmount;
  let note = "";
  if (conviction.vibes > 0 && conviction.rated === 0) {
    amount = bankrollRoundFriendly(Math.min((safeAvailable / remainingBets) * 0.75, safeAvailable), safeAvailable);
    if (amount !== marketAmount) {
      note = `Vibes pick — kept light at ${bankrollFormatDollars(amount)} (market-scaled ${bankrollFormatDollars(marketAmount)}).`;
    }
  }
  const label = `${bankrollFormatDollars(amount)}/bet · ${bankrollFormatDollars(weeklyBudget)}/wk to last ${weeks} ${weeks === 1 ? "wk" : "wks"}`;
  return { amount, weeklyBudget, weeksLeft: weeks, remainingBets, label, note };
}

export function bankrollLimit(
  used: number,
  limitAmount: number,
  period: string,
  kind: string,
  candidate: number,
  includeHeadroom: boolean,
): LimitState {
  const active = period !== "none" && Number.isFinite(limitAmount) && limitAmount > 0 && Number.isFinite(used);
  if (!active) {
    return {
      active: false,
      status: "ok",
      ratio: 0,
      percent: 0,
      width: 0,
      barClass: "bg-positive",
      name: "",
      summary: "No soft limit set.",
      headline: "",
      copy: "",
    };
  }
  const safeCandidate = Number.isFinite(candidate) && candidate > 0 ? candidate : 0;
  const projected = used + safeCandidate;
  const ratio = projected / limitAmount;
  const percent = ratio * 100;
  const status = ratio > 1 ? "over" : ratio >= 0.8 ? "near" : "ok";
  const width = Math.min(Math.max(percent, 0), 100);
  const barClass = status === "over" ? "bg-danger" : status === "near" ? "bg-warning" : "bg-positive";
  const periodLabel = { week: "weekly", month: "monthly", season: "season" }[period] || "";
  const kindLabel = kind === "loss" ? "loss" : "spend";
  const name = `${periodLabel} ${kindLabel} limit`;
  const summary = `${bankrollFormatDollars(projected)} of ${bankrollFormatDollars(limitAmount)} ${name}`;
  let headline = "";
  let copy = "";
  if (ratio > 1) {
    headline = `Heads up: that's ${bankrollFormatDollars(projected - limitAmount)} past your ${name} (${bankrollFormatDollars(projected)} of ${bankrollFormatDollars(limitAmount)}).`;
    copy = headline;
  } else if (ratio >= 0.8) {
    headline = `Heads up: that's ${Math.round(percent)}% of your ${name} (${bankrollFormatDollars(projected)} of ${bankrollFormatDollars(limitAmount)}).`;
    copy = headline;
  } else if (includeHeadroom) {
    copy = `${bankrollFormatDollars(Math.max(limitAmount - projected, 0))} left in your ${name}.`;
  }
  return { active, status, ratio, percent, width, barClass, name, summary, headline, copy };
}

export function bankrollLimitCopyFor(container: Element | null, candidate: number, includeHeadroom: boolean): string {
  if (!(container instanceof HTMLElement) || container.dataset.limitActive !== "true") {
    return "";
  }
  return bankrollLimit(
    Number.parseFloat(container.dataset.limitUsed || "0"),
    Number.parseFloat(container.dataset.limitAmount || "0"),
    container.dataset.limitPeriod || "",
    container.dataset.limitKind || "spend",
    candidate,
    includeHeadroom,
  ).copy;
}

export function bankrollInputNumber(amount: number): string {
  if (!Number.isFinite(amount)) {
    return "";
  }
  return String(Math.round(amount * 100) / 100);
}

export function syncBankrollSettings(form: HTMLFormElement | null): void {
  if (!form) {
    return;
  }
  const available = Number.parseFloat(form.dataset.available || "0");
  const placed = Number.parseInt(form.dataset.placedThisWeek || "0", 10) || 0;

  const modeEl = form.querySelector<HTMLInputElement>('input[name="sizing_mode"]:checked');
  const mode = modeEl ? modeEl.value : "kelly";
  form.querySelectorAll<HTMLElement>("[data-sizing-panel]").forEach((panel) => {
    panel.hidden = panel.getAttribute("data-sizing-panel") !== mode;
  });

  const baseInput = form.querySelector<HTMLInputElement>('input[name="base_unit_pct"]');
  const parsedBase = Number.parseFloat(baseInput?.value || "5");
  const basePct = Number.isFinite(parsedBase) && parsedBase > 0 ? parsedBase : 5;
  form.querySelectorAll<HTMLElement>("[data-base-unit-preset]").forEach((button) => {
    const preset = Number.parseFloat(button.getAttribute("data-base-unit-preset") || "");
    button.setAttribute("aria-pressed", preset === basePct ? "true" : "false");
  });
  form.querySelectorAll<HTMLElement>("[data-kelly-sample]").forEach((row) => {
    const odds = Number.parseInt(row.getAttribute("data-odds") || "", 10);
    const output = row.querySelector("[data-kelly-sample-amount]");
    if (output && Number.isFinite(odds)) {
      output.textContent = bankrollKelly(available, basePct, odds, 0, 0).label;
    }
  });

  const periodEl = form.querySelector<HTMLInputElement>('input[name="horizon_period"]:checked');
  const period = periodEl ? periodEl.value : "week";
  const weeksLeft = Number.parseInt(form.dataset[`weeksLeft${bankrollPeriodTitle(period)}`] || "1", 10) || 1;
  const betsInput = form.querySelector<HTMLInputElement>('input[name="bets_per_week"]');
  const betsPerWeek = Math.max(1, Number.parseInt(betsInput?.value || "2", 10) || 2);
  const horizonPreview = form.querySelector("[data-horizon-preview]");
  if (horizonPreview) {
    horizonPreview.textContent = bankrollHorizon(available, weeksLeft, betsPerWeek, placed).label;
  }

  const limitPeriodEl = form.querySelector<HTMLInputElement>('input[name="limit_period"]:checked');
  const limitPeriod = limitPeriodEl ? limitPeriodEl.value : "none";
  const limitKindEl = form.querySelector<HTMLInputElement>('input[name="limit_kind"]:checked');
  const limitKind = limitKindEl ? limitKindEl.value : "spend";
  const limitInput = form.querySelector<HTMLInputElement>('input[name="limit_amount"]');
  const limitAmount = Number.parseFloat(limitInput?.value || "");
  const used =
    Number.parseFloat(
      form.dataset[`limitUsed${bankrollPeriodTitle(limitPeriod)}${bankrollPeriodTitle(limitKind)}`] || "0",
    ) || 0;
  const limitState = bankrollLimit(used, limitAmount, limitPeriod, limitKind, 0, false);
  const bar = form.querySelector<HTMLElement>("[data-limit-bar]");
  const track = form.querySelector("[data-limit-bar-track]");
  const summary = form.querySelector("[data-limit-summary]");
  const headline = form.querySelector<HTMLElement>("[data-limit-headline]");
  if (bar) {
    bar.style.width = `${limitState.width.toFixed(1)}%`;
    bar.className = `h-full rounded-full transition-colors ${limitState.barClass}`;
  }
  if (track) {
    track.setAttribute("aria-valuenow", String(Math.round(limitState.width)));
  }
  if (summary) {
    summary.textContent = limitState.summary;
  }
  if (headline) {
    headline.textContent = limitState.headline;
    headline.classList.toggle("hidden", !limitState.headline);
  }
}

export function bankrollWagerConviction(container: HTMLElement): ConvictionInput {
  return {
    rated: Number.parseInt(container.dataset.convictionRated || "0", 10) || 0,
    vibes: Number.parseInt(container.dataset.convictionVibes || "0", 10) || 0,
    playerProb: Number.parseFloat(container.dataset.convictionPlayerProb || "0") || 0,
  };
}

export function bankrollWagerSuggestion(
  container: HTMLElement,
  odds: number,
  boost: number,
): KellyResult | HorizonResult {
  const available = Number.parseFloat(container.dataset.available || "0");
  const mode = container.dataset.sizingMode || "kelly";
  const conviction = bankrollWagerConviction(container);
  if (mode === "horizon") {
    const betsPerWeek = Math.max(1, Number.parseInt(container.dataset.betsPerWeek || "2", 10) || 2);
    const placed = Math.max(0, Number.parseInt(container.dataset.betsPlacedThisWeek || "0", 10) || 0);
    const weeksLeft = Math.max(1, Number.parseInt(container.dataset.weeksLeft || "1", 10) || 1);
    return bankrollHorizon(available, weeksLeft, betsPerWeek, placed, conviction);
  }
  const parsedBase = Number.parseFloat(container.dataset.baseUnitPct || "5");
  const basePct = Number.isFinite(parsedBase) && parsedBase > 0 ? parsedBase : 5;
  const fairProb = Number.parseFloat(container.dataset.fairProb || "0");
  return bankrollKelly(available, basePct, odds, fairProb, boost, conviction);
}

export function syncTrayBankroll(container: Element, stake: number): void {
  if (!(container instanceof Element)) {
    return;
  }
  const note = container.querySelector("[data-tray-bankroll]");
  if (!note) {
    return;
  }
  const copy = bankrollLimitCopyFor(note, stake, true);
  note.textContent = copy;
  note.classList.toggle("hidden", !copy);
}

function americanToDecimalClient(american: number): number {
  if (!Number.isFinite(american) || american === 0 || (american > -100 && american < 100)) {
    return 0;
  }
  if (american > 0) {
    return 1 + american / 100;
  }
  return 1 + 100 / -american;
}

function decimalToAmericanClient(decimal: number): number {
  if (!Number.isFinite(decimal) || decimal <= 1) {
    return 0;
  }
  if (decimal >= 2) {
    return Math.round((decimal - 1) * 100);
  }
  return Math.round(-100 / (decimal - 1));
}

export function syncWagerPriceControls(form: Element | null): void {
  if (!(form instanceof Element)) {
    return;
  }
  const oddsInput = form.querySelector<HTMLInputElement>('input[name="odds"]');
  const unknownInput = form.querySelector<HTMLInputElement>('input[name="price_unknown"]');
  const boostInput = form.querySelector<HTMLInputElement>('input[name="boost"]');
  const hintEl = form.querySelector<HTMLElement>("[data-wager-boost-hint]");
  const unknown = Boolean(unknownInput?.checked);
  if (oddsInput) {
    oddsInput.disabled = unknown;
    oddsInput.required = !unknown;
  }
  if (!hintEl) {
    return;
  }
  const straightDecimal = Number.parseFloat((form as HTMLElement).dataset?.straightDecimal || "0");
  const parsedBoost = Number.parseFloat(boostInput?.value || "");
  const boost = Number.isFinite(parsedBoost) && parsedBoost > 0 ? parsedBoost : 0;
  const typedOdds = !unknown ? Number.parseInt(oddsInput?.value || "", 10) : Number.NaN;
  const typedDecimal = Number.isFinite(typedOdds) ? americanToDecimalClient(typedOdds) : 0;
  const showHint =
    !unknown &&
    boost > 0 &&
    Number.isFinite(straightDecimal) &&
    straightDecimal > 1 &&
    typedDecimal > straightDecimal + 1e-6;
  hintEl.classList.toggle("hidden", !showHint);
}

export function syncWagerBankroll(form: Element | null): void {
  if (!(form instanceof Element)) {
    return;
  }
  syncWagerPriceControls(form);
  const container = form.querySelector<HTMLElement>("[data-wager-bankroll]");
  if (!container) {
    return;
  }
  const stakeInput = form.querySelector<HTMLInputElement>('input[name="stake"]');
  const oddsInput = form.querySelector<HTMLInputElement>('input[name="odds"]');
  const unknownInput = form.querySelector<HTMLInputElement>('input[name="price_unknown"]');
  const boostInput = form.querySelector<HTMLInputElement>('input[name="boost"]');
  const feeInput = form.querySelector<HTMLInputElement>('input[name="protection_fee"]');
  const parsedStake = Number.parseFloat(stakeInput?.value || "");
  const stake = Number.isFinite(parsedStake) && parsedStake > 0 ? parsedStake : 0;
  const rawOdds = unknownInput?.checked || oddsInput?.disabled ? "" : oddsInput?.value || "";
  let odds = Number.parseInt(rawOdds, 10);
  if (!Number.isFinite(odds) || odds === 0) {
    const straightDecimal = Number.parseFloat((form as HTMLElement).dataset?.straightDecimal || "0");
    odds = decimalToAmericanClient(straightDecimal);
  }
  const parsedBoost = Number.parseFloat(boostInput?.value || "");
  const boost = Number.isFinite(parsedBoost) && parsedBoost > 0 ? parsedBoost : 0;
  const feePct = feeInput && feeInput.checked ? Number.parseFloat(feeInput.value || "0") || 0 : 0;
  const candidate = stake > 0 ? stake + (stake * feePct) / 100 : 0;

  const suggestion = bankrollWagerSuggestion(container, Number.isFinite(odds) ? odds : 0, boost);
  const suggestionEl = container.querySelector("[data-wager-suggestion]");
  if (suggestionEl) {
    suggestionEl.textContent = `Suggested: ${suggestion.label}`;
  }
  const suggestionNoteEl = container.querySelector("[data-wager-suggestion-note]");
  if (suggestionNoteEl) {
    const note = suggestion.note || "";
    suggestionNoteEl.textContent = note;
    suggestionNoteEl.classList.toggle("hidden", !note);
  }
  const useButton = container.querySelector<HTMLElement>("[data-stake-preset]");
  if (useButton) {
    if (suggestion.amount > 0) {
      useButton.hidden = false;
      useButton.textContent = `Use ${bankrollFormatDollars(suggestion.amount)}`;
      useButton.setAttribute("data-stake-preset", bankrollInputNumber(suggestion.amount));
    } else {
      useButton.hidden = true;
    }
  }

  const limitCopy = bankrollLimitCopyFor(container, candidate, false);

  let balanceCopy = "";
  if (container.hasAttribute("data-balance-headroom")) {
    const headroom = Number.parseFloat(container.dataset.balanceHeadroom || "0");
    if (candidate > 0 && Number.isFinite(headroom) && candidate > headroom + 0.005) {
      balanceCopy = `Heads up: that's ${bankrollFormatDollars(candidate - headroom)} over your ${bankrollFormatDollars(headroom)} available balance.`;
    }
  }

  const limitEl = container.querySelector<HTMLElement>("[data-wager-limit-heads-up]");
  const balanceEl = container.querySelector<HTMLElement>("[data-wager-balance-heads-up]");
  const headsUpWrapper = container.querySelector<HTMLElement>("[data-wager-heads-up]");
  if (limitEl) {
    limitEl.textContent = limitCopy;
    limitEl.classList.toggle("hidden", !limitCopy);
  }
  if (balanceEl) {
    balanceEl.textContent = balanceCopy;
    balanceEl.classList.toggle("hidden", !balanceCopy);
  }
  if (headsUpWrapper) {
    headsUpWrapper.classList.toggle("hidden", !limitCopy && !balanceCopy);
  }
}

export function syncBankrollForms(root: Element | Document | null, doc: Document = document): void {
  const scope: ParentNode = root instanceof Element || root instanceof Document ? root : doc;
  scope.querySelectorAll<HTMLFormElement>("[data-bankroll-settings-form]").forEach(syncBankrollSettings);
  scope.querySelectorAll<HTMLElement>("#slip-wager").forEach(syncWagerBankroll);
  if (root instanceof Element && root.matches("#slip-wager")) {
    syncWagerBankroll(root);
  }
}

function syncBankrollSettingsFromEvent(event: Event): void {
  const target = event.target instanceof Element ? event.target : null;
  const form = target && target.closest<HTMLFormElement>("[data-bankroll-settings-form]");
  if (form) {
    syncBankrollSettings(form);
  }
}

function syncWagerBankrollFromEvent(event: Event): void {
  const target = event.target instanceof Element ? event.target : null;
  const form = target && target.closest("#slip-wager");
  if (form) {
    syncWagerBankroll(form);
  }
}

export function initBankroll(ctx: ClientContext, doc: Document = document): void {
  doc.addEventListener("input", syncBankrollSettingsFromEvent);
  doc.addEventListener("change", syncBankrollSettingsFromEvent);
  doc.addEventListener("input", syncWagerBankrollFromEvent);
  doc.addEventListener("change", syncWagerBankrollFromEvent);
  doc.addEventListener("click", (event) => {
    const target = event.target instanceof Element ? event.target : null;
    const preset = target && target.closest("[data-base-unit-preset]");
    if (!preset) {
      return;
    }
    const form = preset.closest("[data-bankroll-settings-form]");
    const input = form && form.querySelector<HTMLInputElement>('input[name="base_unit_pct"]');
    if (!input || !form) {
      return;
    }
    input.value = preset.getAttribute("data-base-unit-preset") || "";
    syncBankrollSettings(form as HTMLFormElement);
  });
  ctx.bus.on("htmx:afterSwap", (event) => syncBankrollForms(swappedRoot(event), doc));
  if (doc.readyState === "loading") {
    doc.addEventListener("DOMContentLoaded", () => syncBankrollForms(doc, doc), { once: true });
  } else {
    syncBankrollForms(doc, doc);
  }
}
