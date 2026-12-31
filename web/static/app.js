(() => {
  // web/client/core/storage.ts
  function defaultStorage(kind) {
    try {
      if (kind === "session") {
        return typeof sessionStorage === "undefined" ? null : sessionStorage;
      }
      return typeof localStorage === "undefined" ? null : localStorage;
    } catch {
      return null;
    }
  }
  function isRecord(value) {
    return typeof value === "object" && value !== null && !Array.isArray(value);
  }
  function parseJSON(raw) {
    if (!raw) {
      return void 0;
    }
    try {
      return JSON.parse(raw);
    } catch {
      return void 0;
    }
  }
  function readSessionString(key, fallback = null, storage = defaultStorage("session")) {
    if (!storage) {
      return fallback;
    }
    try {
      const value = storage.getItem(key);
      return value === null ? fallback : value;
    } catch {
      return fallback;
    }
  }
  function writeSessionString(key, value, storage = defaultStorage("session")) {
    if (!storage) {
      return;
    }
    try {
      storage.setItem(key, value);
    } catch {
    }
  }
  function removeSessionString(key, storage = defaultStorage("session")) {
    if (!storage) {
      return;
    }
    try {
      storage.removeItem(key);
    } catch {
    }
  }
  function readSessionFlag(key, fallback = false, storage = defaultStorage("session")) {
    const raw = readSessionString(key, null, storage);
    return raw === null ? fallback : raw === "1";
  }
  function writeSessionFlag(key, value, storage = defaultStorage("session")) {
    writeSessionString(key, value ? "1" : "0", storage);
  }
  function readSessionNumber(key, fallback = null, storage = defaultStorage("session")) {
    const raw = readSessionString(key, null, storage);
    if (raw === null || raw === "") {
      return fallback;
    }
    const parsed = Number.parseFloat(raw);
    return Number.isFinite(parsed) ? parsed : fallback;
  }
  function writeSessionNumber(key, value, storage = defaultStorage("session")) {
    if (!Number.isFinite(value)) {
      return;
    }
    writeSessionString(key, String(value), storage);
  }
  function readLocalString(key, fallback = null, storage = defaultStorage("local")) {
    return readSessionString(key, fallback, storage);
  }
  function writeLocalString(key, value, storage = defaultStorage("local")) {
    writeSessionString(key, value, storage);
  }
  function defaultDocument() {
    return typeof document === "undefined" ? null : document;
  }
  function isSecureLocation() {
    return typeof window !== "undefined" && window.location.protocol === "https:";
  }
  function cookieFlags(maxAgeSeconds, secure) {
    let flags = `; Path=/; Max-Age=${maxAgeSeconds}; SameSite=Lax`;
    if (secure) {
      flags += "; Secure";
    }
    return flags;
  }
  function formatCookie(name, value, maxAgeSeconds, secure) {
    return `${name}=${encodeURIComponent(value)}${cookieFlags(maxAgeSeconds, secure)}`;
  }
  function setCookie(name, value, maxAgeSeconds, options = {}) {
    const doc = options.document !== void 0 ? options.document : defaultDocument();
    if (!doc) {
      return;
    }
    const secure = options.secure !== void 0 ? options.secure : isSecureLocation();
    doc.cookie = formatCookie(name, value, maxAgeSeconds, secure);
  }
  function clearCookie(name, options = {}) {
    setCookie(name, "", 0, options);
  }

  // web/client/core/htmx.ts
  function isHtmxEventDetail(value) {
    return isRecord(value);
  }
  function htmxEventDetail(event) {
    if (!isRecord(event)) {
      return {};
    }
    const detail = event.detail;
    return isHtmxEventDetail(detail) ? detail : {};
  }
  function formForEvent(event) {
    const source = htmxEventDetail(event).elt;
    if (!isRecord(source) || typeof source.closest !== "function") {
      return null;
    }
    const closest = source.closest;
    return closest.call(source, "form");
  }
  function resolveRoots(roots) {
    if (roots) {
      return { document: roots.document, body: roots.body ?? null };
    }
    if (typeof document === "undefined") {
      return { document: new EventTarget(), body: null };
    }
    return { document, body: document.body };
  }
  function createLifecycleBus(roots) {
    const resolved = resolveRoots(roots);
    return {
      on(name, handler, options = {}) {
        const root = options.target === "body" ? resolved.body : resolved.document;
        if (!root) {
          return () => {
          };
        }
        const listener = (event) => {
          handler(event, htmxEventDetail(event));
        };
        root.addEventListener(name, listener);
        return () => root.removeEventListener(name, listener);
      }
    };
  }
  function emitClientEvent(target, name, detail) {
    if (!target || typeof window === "undefined" || !window.htmx) {
      return false;
    }
    window.htmx.trigger(target, name, detail);
    return true;
  }

  // web/client/core/toast.ts
  var toastTimer = null;
  function toastToneClasses(tone) {
    const success = tone === "success";
    return success ? "border-positive bg-positive-soft px-3 py-2 text-sm text-positive-ink" : "border-danger bg-danger-soft px-3 py-2 text-sm text-danger-ink";
  }
  function showToast(message, tone = "error") {
    const existing = document.getElementById("app-toast");
    if (existing) {
      existing.remove();
    }
    const openDialogs = document.querySelectorAll("dialog[open]");
    const container = openDialogs.length > 0 ? openDialogs[openDialogs.length - 1] : document.body;
    const success = tone === "success";
    const toneClasses = toastToneClasses(tone);
    const toast = document.createElement("p");
    toast.id = "app-toast";
    toast.setAttribute("role", success ? "status" : "alert");
    toast.className = `fixed inset-x-3 bottom-20 z-40 mx-auto max-w-sm rounded-lg border ${toneClasses} shadow-xl`;
    toast.textContent = message;
    container.append(toast);
    if (toastTimer !== null) clearTimeout(toastTimer);
    toastTimer = setTimeout(() => toast.remove(), 4e3);
  }

  // web/client/core/dom.ts
  function isElement(value) {
    return typeof Element !== "undefined" && value instanceof Element;
  }
  function isConnectedElement(value) {
    return typeof value === "object" && value !== null && "nodeType" in value && value.nodeType === 1 && "isConnected" in value && value.isConnected === true;
  }
  function elementID(value) {
    if (typeof value !== "object" || value === null || !("id" in value)) {
      return "";
    }
    return typeof value.id === "string" ? value.id : "";
  }
  function swappedRoot(event, doc = document) {
    if (event && isConnectedElement(event.target)) {
      return event.target;
    }
    const target = event && event.detail ? event.detail.target : null;
    if (isConnectedElement(target)) {
      return target;
    }
    const id = elementID(target);
    if (id) {
      return doc.getElementById(id) || doc;
    }
    return doc;
  }
  function escapeAttrValue(value) {
    if (typeof CSS !== "undefined" && typeof CSS.escape === "function") {
      return CSS.escape(value);
    }
    return String(value).replace(/["\\]/g, "\\$&");
  }
  function datasetIs(element, key, expected) {
    return element.dataset[key] === expected;
  }
  function setDatasetString(element, key, value) {
    element.dataset[key] = value;
  }

  // web/client/features/bankroll.ts
  function bankrollFormatDollars(amount) {
    if (!Number.isFinite(amount)) {
      return "";
    }
    const negative = amount < 0;
    const cents = Math.round(Math.abs(amount) * 100);
    const value = cents % 100 === 0 ? `$${Math.trunc(cents / 100)}` : `$${(cents / 100).toFixed(2)}`;
    return negative ? `-${value}` : value;
  }
  function bankrollRoundFriendly(amount, available) {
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
  function bankrollFormatUnits(units) {
    if (!(units > 0) || !Number.isFinite(units)) {
      return "";
    }
    const rounded = Math.round(units * 100) / 100;
    if (Math.abs(rounded * 10 - Math.round(rounded * 10)) < 1e-9) {
      return `${rounded.toFixed(1)}u`;
    }
    return `${rounded.toFixed(2)}u`;
  }
  function bankrollPeriodTitle(period) {
    return period ? period.charAt(0).toUpperCase() + period.slice(1) : "";
  }
  function bankrollKellyScale(probability, boost) {
    const qOverP = (1 - probability) / probability;
    let scale = Math.min(Math.max(1 / Math.sqrt(Math.max(qOverP, 1)), 0.15), 1);
    if (boost > 0) {
      scale = Math.min(scale * (1 + Math.min(boost, 100) / 250), 1.25);
    }
    return scale;
  }
  function bankrollConviction(value) {
    if (!value) {
      return { rated: 0, vibes: 0, playerProb: 0 };
    }
    return {
      rated: Math.max(0, typeof value.rated === "number" && Number.isFinite(value.rated) ? Math.trunc(value.rated) : 0),
      vibes: Math.max(0, typeof value.vibes === "number" && Number.isFinite(value.vibes) ? Math.trunc(value.vibes) : 0),
      playerProb: typeof value.playerProb === "number" && Number.isFinite(value.playerProb) ? value.playerProb : 0
    };
  }
  function bankrollKelly(available, baseUnitPct, odds, fairProb, boost, convictionInput) {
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
    let label = units ? `${bankrollFormatDollars(amount)} \xB7 ${units}` : bankrollFormatDollars(amount);
    let note = "";
    const pureVibes = conviction.vibes > 0 && conviction.rated === 0;
    if (pureVibes) {
      if (amount !== marketAmount) {
        note = `Vibes pick \u2014 kept light at ${bankrollFormatDollars(amount)} (market-scaled ${bankrollFormatDollars(marketAmount)}).`;
      }
    } else if (amount !== marketAmount) {
      label = `${bankrollFormatDollars(amount)} \xB7 market ${bankrollFormatDollars(marketAmount)}, nudged for your read`;
    }
    return { amount, baseUnit, scale, units, label, note };
  }
  function bankrollHorizon(available, weeksLeft, betsPerWeek, placed, convictionInput) {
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
      amount = bankrollRoundFriendly(Math.min(safeAvailable / remainingBets * 0.75, safeAvailable), safeAvailable);
      if (amount !== marketAmount) {
        note = `Vibes pick \u2014 kept light at ${bankrollFormatDollars(amount)} (market-scaled ${bankrollFormatDollars(marketAmount)}).`;
      }
    }
    const label = `${bankrollFormatDollars(amount)}/bet \xB7 ${bankrollFormatDollars(weeklyBudget)}/wk to last ${weeks} ${weeks === 1 ? "wk" : "wks"}`;
    return { amount, weeklyBudget, weeksLeft: weeks, remainingBets, label, note };
  }
  function bankrollLimit(used, limitAmount, period, kind, candidate, includeHeadroom) {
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
        copy: ""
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
  function bankrollLimitCopyFor(container, candidate, includeHeadroom) {
    if (!(container instanceof HTMLElement) || container.dataset.limitActive !== "true") {
      return "";
    }
    return bankrollLimit(
      Number.parseFloat(container.dataset.limitUsed || "0"),
      Number.parseFloat(container.dataset.limitAmount || "0"),
      container.dataset.limitPeriod || "",
      container.dataset.limitKind || "spend",
      candidate,
      includeHeadroom
    ).copy;
  }
  function bankrollInputNumber(amount) {
    if (!Number.isFinite(amount)) {
      return "";
    }
    return String(Math.round(amount * 100) / 100);
  }
  function syncBankrollSettings(form) {
    if (!form) {
      return;
    }
    const available = Number.parseFloat(form.dataset.available || "0");
    const placed = Number.parseInt(form.dataset.placedThisWeek || "0", 10) || 0;
    const modeEl = form.querySelector('input[name="sizing_mode"]:checked');
    const mode = modeEl ? modeEl.value : "kelly";
    form.querySelectorAll("[data-sizing-panel]").forEach((panel) => {
      panel.hidden = panel.getAttribute("data-sizing-panel") !== mode;
    });
    const baseInput = form.querySelector('input[name="base_unit_pct"]');
    const parsedBase = Number.parseFloat(baseInput?.value || "5");
    const basePct = Number.isFinite(parsedBase) && parsedBase > 0 ? parsedBase : 5;
    form.querySelectorAll("[data-base-unit-preset]").forEach((button) => {
      const preset = Number.parseFloat(button.getAttribute("data-base-unit-preset") || "");
      button.setAttribute("aria-pressed", preset === basePct ? "true" : "false");
    });
    form.querySelectorAll("[data-kelly-sample]").forEach((row) => {
      const odds = Number.parseInt(row.getAttribute("data-odds") || "", 10);
      const output = row.querySelector("[data-kelly-sample-amount]");
      if (output && Number.isFinite(odds)) {
        output.textContent = bankrollKelly(available, basePct, odds, 0, 0).label;
      }
    });
    const periodEl = form.querySelector('input[name="horizon_period"]:checked');
    const period = periodEl ? periodEl.value : "week";
    const weeksLeft = Number.parseInt(form.dataset[`weeksLeft${bankrollPeriodTitle(period)}`] || "1", 10) || 1;
    const betsInput = form.querySelector('input[name="bets_per_week"]');
    const betsPerWeek = Math.max(1, Number.parseInt(betsInput?.value || "2", 10) || 2);
    const horizonPreview = form.querySelector("[data-horizon-preview]");
    if (horizonPreview) {
      horizonPreview.textContent = bankrollHorizon(available, weeksLeft, betsPerWeek, placed).label;
    }
    const limitPeriodEl = form.querySelector('input[name="limit_period"]:checked');
    const limitPeriod = limitPeriodEl ? limitPeriodEl.value : "none";
    const limitKindEl = form.querySelector('input[name="limit_kind"]:checked');
    const limitKind = limitKindEl ? limitKindEl.value : "spend";
    const limitInput = form.querySelector('input[name="limit_amount"]');
    const limitAmount = Number.parseFloat(limitInput?.value || "");
    const used = Number.parseFloat(
      form.dataset[`limitUsed${bankrollPeriodTitle(limitPeriod)}${bankrollPeriodTitle(limitKind)}`] || "0"
    ) || 0;
    const limitState = bankrollLimit(used, limitAmount, limitPeriod, limitKind, 0, false);
    const bar = form.querySelector("[data-limit-bar]");
    const track = form.querySelector("[data-limit-bar-track]");
    const summary = form.querySelector("[data-limit-summary]");
    const headline = form.querySelector("[data-limit-headline]");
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
  function bankrollWagerConviction(container) {
    return {
      rated: Number.parseInt(container.dataset.convictionRated || "0", 10) || 0,
      vibes: Number.parseInt(container.dataset.convictionVibes || "0", 10) || 0,
      playerProb: Number.parseFloat(container.dataset.convictionPlayerProb || "0") || 0
    };
  }
  function bankrollWagerSuggestion(container, odds, boost) {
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
  function syncTrayBankroll(container, stake) {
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
  function syncWagerBankroll(form) {
    if (!(form instanceof Element)) {
      return;
    }
    const container = form.querySelector("[data-wager-bankroll]");
    if (!container) {
      return;
    }
    const stakeInput = form.querySelector('input[name="stake"]');
    const oddsInput = form.querySelector('input[name="odds"]');
    const boostInput = form.querySelector('input[name="boost"]');
    const feeInput = form.querySelector('input[name="protection_fee"]');
    const parsedStake = Number.parseFloat(stakeInput?.value || "");
    const stake = Number.isFinite(parsedStake) && parsedStake > 0 ? parsedStake : 0;
    const odds = Number.parseInt(oddsInput?.value || "", 10);
    const parsedBoost = Number.parseFloat(boostInput?.value || "");
    const boost = Number.isFinite(parsedBoost) && parsedBoost > 0 ? parsedBoost : 0;
    const feePct = feeInput && feeInput.checked ? Number.parseFloat(feeInput.value || "0") || 0 : 0;
    const candidate = stake > 0 ? stake + stake * feePct / 100 : 0;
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
    const useButton = container.querySelector("[data-stake-preset]");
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
      if (candidate > 0 && Number.isFinite(headroom) && candidate > headroom + 5e-3) {
        balanceCopy = `Heads up: that's ${bankrollFormatDollars(candidate - headroom)} over your ${bankrollFormatDollars(headroom)} available balance.`;
      }
    }
    const limitEl = container.querySelector("[data-wager-limit-heads-up]");
    const balanceEl = container.querySelector("[data-wager-balance-heads-up]");
    const headsUpWrapper = container.querySelector("[data-wager-heads-up]");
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
  function syncBankrollForms(root, doc = document) {
    const scope = root instanceof Element || root instanceof Document ? root : doc;
    scope.querySelectorAll("[data-bankroll-settings-form]").forEach(syncBankrollSettings);
    scope.querySelectorAll("#slip-wager").forEach(syncWagerBankroll);
    if (root instanceof Element && root.matches("#slip-wager")) {
      syncWagerBankroll(root);
    }
  }
  function syncBankrollSettingsFromEvent(event) {
    const target = event.target instanceof Element ? event.target : null;
    const form = target && target.closest("[data-bankroll-settings-form]");
    if (form) {
      syncBankrollSettings(form);
    }
  }
  function syncWagerBankrollFromEvent(event) {
    const target = event.target instanceof Element ? event.target : null;
    const form = target && target.closest("#slip-wager");
    if (form) {
      syncWagerBankroll(form);
    }
  }
  function initBankroll(ctx2, doc = document) {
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
      const input = form && form.querySelector('input[name="base_unit_pct"]');
      if (!input || !form) {
        return;
      }
      input.value = preset.getAttribute("data-base-unit-preset") || "";
      syncBankrollSettings(form);
    });
    ctx2.bus.on("htmx:afterSwap", (event) => syncBankrollForms(swappedRoot(event), doc));
    if (doc.readyState === "loading") {
      doc.addEventListener("DOMContentLoaded", () => syncBankrollForms(doc, doc), { once: true });
    } else {
      syncBankrollForms(doc, doc);
    }
  }

  // web/client/features/boost.ts
  var boostGoalStoragePrefix = "pc_boost_goal_";
  function boostGoalStorageKey(slipId) {
    return `${boostGoalStoragePrefix}${slipId}`;
  }
  function prefillText(value) {
    if (typeof value === "string") {
      return value;
    }
    if (typeof value === "number" || typeof value === "boolean") {
      return String(value);
    }
    return "";
  }
  function parseBoostGoalPrefill(raw) {
    if (!raw) {
      return null;
    }
    const parsed = parseJSON(raw);
    if (!isRecord(parsed) || !parsed.book) {
      return null;
    }
    return { book: prefillText(parsed.book), boostPct: prefillText(parsed.boostPct) };
  }
  function readBoostGoalPrefill(slipId, storage) {
    if (!slipId) {
      return null;
    }
    const raw = readSessionString(boostGoalStorageKey(slipId), null, storage);
    return parseBoostGoalPrefill(raw);
  }
  function writeBoostGoalPrefill(slipId, prefill, storage) {
    if (!slipId) {
      return;
    }
    if (!prefill || !prefill.book) {
      removeSessionString(boostGoalStorageKey(slipId), storage);
      return;
    }
    writeSessionString(
      boostGoalStorageKey(slipId),
      JSON.stringify({ book: prefill.book, boostPct: prefill.boostPct || "" }),
      storage
    );
  }
  function syncBoostGoalPrefillFromDOM(doc = document, storage) {
    const dock = doc.getElementById("pick-dock");
    const bar = doc.getElementById("pick-boost-bar");
    if (!dock || !bar) {
      return;
    }
    const slipId = dock.getAttribute("data-slip-id") || "";
    if (!slipId) {
      return;
    }
    const book = dock.getAttribute("data-boost-book") || "";
    const boostPct = dock.getAttribute("data-boost-pct") || "";
    if (book) {
      writeBoostGoalPrefill(slipId, { book, boostPct }, storage);
    } else if (!bar.hasAttribute("data-boost-active")) {
      writeBoostGoalPrefill(slipId, null, storage);
    }
  }
  function applyBoostPrefillToRequest(detail, storage) {
    if (!detail || !detail.path || String(detail.verb || "").toLowerCase() !== "get") {
      return;
    }
    const match = /^\/slips\/(\d+)\/wagers\/me(?:\?.*)?$/.exec(detail.path);
    if (!match) {
      return;
    }
    const prefill = readBoostGoalPrefill(match[1], storage);
    if (!prefill) {
      return;
    }
    detail.parameters = detail.parameters || {};
    if (!detail.parameters.book && !/[?&]book=/.test(detail.path)) {
      detail.parameters.book = prefill.book;
    }
    if (prefill.boostPct && !detail.parameters.boost && !/[?&]boost=/.test(detail.path)) {
      detail.parameters.boost = prefill.boostPct;
    }
  }
  function transferBoostPrefillOnCommit(detail, storage) {
    const elt = detail && detail.elt;
    const xhr = detail && detail.xhr;
    if (!elt || !xhr || !elt.matches || !elt.matches("[data-draft-commit-form]")) {
      return;
    }
    const action = elt.getAttribute("hx-post") || "";
    const draftMatch = /^\/slips\/(\d+)\/commit$/.exec(action);
    const redirect = xhr.getResponseHeader && xhr.getResponseHeader("Hx-Redirect");
    const targetMatch = redirect && /^\/slips\/(\d+)$/.exec(redirect.trim());
    if (!draftMatch || !targetMatch) {
      return;
    }
    const prefill = readBoostGoalPrefill(draftMatch[1], storage);
    if (prefill) {
      writeBoostGoalPrefill(targetMatch[1], prefill, storage);
      if (draftMatch[1] !== targetMatch[1]) {
        writeBoostGoalPrefill(draftMatch[1], null, storage);
      }
    }
  }
  function initBoost(ctx2, doc = document, storage) {
    doc.addEventListener("DOMContentLoaded", () => syncBoostGoalPrefillFromDOM(doc, storage));
    ctx2.bus.on("htmx:afterSwap", () => syncBoostGoalPrefillFromDOM(doc, storage));
    ctx2.bus.on("htmx:oobAfterSwap", () => syncBoostGoalPrefillFromDOM(doc, storage));
    ctx2.bus.on("htmx:configRequest", (_event, detail) => applyBoostPrefillToRequest(detail, storage));
    ctx2.bus.on("htmx:beforeOnLoad", (_event, detail) => transferBoostPrefillOnCommit(detail, storage));
    doc.addEventListener("DOMContentLoaded", () => {
      if (doc.querySelector("#pick-tray-sheet #pick-boost-bar details[open]")) {
        const trigger = doc.querySelector('#pick-dock [data-track="open-tray"]');
        if (trigger) {
          trigger.click();
        }
      }
    });
  }

  // web/client/features/charts/record.ts
  function createRecordChartState() {
    return {
      activeChart: null,
      activePoint: null,
      activePinned: false
    };
  }
  function recordChartPopover(chart) {
    return chart ? chart.querySelector("[data-chart-popover]") : null;
  }
  function recordChartFinePointer(event) {
    if (event.pointerType !== "mouse") {
      return false;
    }
    if (typeof window.matchMedia !== "function") {
      return true;
    }
    return window.matchMedia("(hover: hover) and (pointer: fine)").matches;
  }
  function renderRecordChartPopover(popover, point) {
    const title = (point.getAttribute("data-title") || "").trim();
    const subtitle = (point.getAttribute("data-subtitle") || "").trim();
    const href = (point.getAttribute("data-href") || "").trim();
    popover.replaceChildren();
    if (title) {
      const heading = document.createElement("p");
      heading.className = "font-semibold text-ink leading-snug";
      heading.textContent = title;
      popover.appendChild(heading);
    }
    if (subtitle) {
      const detail = document.createElement("p");
      detail.className = title ? "mt-0.5 text-ink-muted leading-snug" : "text-ink-muted leading-snug";
      detail.textContent = subtitle;
      popover.appendChild(detail);
    }
    if (href && href.startsWith("/")) {
      const link = document.createElement("a");
      link.href = href;
      link.className = "mt-1.5 inline-flex items-center font-medium text-ink underline decoration-accent decoration-2 underline-offset-2 hover:text-ink-muted";
      link.textContent = "View \u2192";
      popover.appendChild(link);
    }
  }
  function recordChartPopoverPlacement(chartRect, dotRect, popWidth, popHeight) {
    const pad = 8;
    const gap = 10;
    const dotCenterX = dotRect.left - chartRect.left + dotRect.width / 2;
    const dotTop = dotRect.top - chartRect.top;
    const dotBottom = dotRect.bottom - chartRect.top;
    let left = dotCenterX - popWidth / 2;
    const maxLeft = Math.max(pad, chartRect.width - popWidth - pad);
    left = Math.max(pad, Math.min(left, maxLeft));
    let top = dotTop - popHeight - gap;
    if (top < pad) {
      top = dotBottom + gap;
    }
    const maxTop = Math.max(pad, chartRect.height - popHeight - pad);
    top = Math.max(pad, Math.min(top, maxTop));
    return { left: Math.round(left), top: Math.round(top) };
  }
  function positionRecordChartPopover(chart, popover, point) {
    const chartRect = chart.getBoundingClientRect();
    const target = point.querySelector("circle:nth-of-type(2)") || point;
    const dotRect = target.getBoundingClientRect();
    if (!chartRect.width || !chartRect.height) {
      return;
    }
    popover.style.left = "0px";
    popover.style.top = "0px";
    const popWidth = popover.offsetWidth || 0;
    const popHeight = popover.offsetHeight || 0;
    const placement = recordChartPopoverPlacement(chartRect, dotRect, popWidth, popHeight);
    popover.style.left = `${placement.left}px`;
    popover.style.top = `${placement.top}px`;
  }
  function closeRecordChartPopover(state, chart = state.activeChart) {
    if (state.activePoint && (!chart || chart === state.activeChart)) {
      state.activePoint.classList.remove("is-active");
      state.activePoint.setAttribute("aria-expanded", "false");
    }
    const popover = recordChartPopover(chart);
    if (popover) {
      popover.hidden = true;
      popover.style.left = "";
      popover.style.top = "";
    }
    if (!chart || chart === state.activeChart) {
      state.activeChart = null;
      state.activePoint = null;
      state.activePinned = false;
    }
  }
  function openRecordChartPoint(state, chart, point, { pinned = false } = {}) {
    const popover = recordChartPopover(chart);
    if (!popover || !point) {
      return;
    }
    if (state.activePoint && state.activePoint !== point) {
      state.activePoint.classList.remove("is-active");
      state.activePoint.setAttribute("aria-expanded", "false");
    }
    if (state.activeChart && state.activeChart !== chart) {
      closeRecordChartPopover(state, state.activeChart);
    }
    state.activeChart = chart;
    state.activePoint = point;
    state.activePinned = pinned;
    point.classList.add("is-active");
    point.setAttribute("aria-expanded", "true");
    renderRecordChartPopover(popover, point);
    popover.hidden = false;
    positionRecordChartPopover(chart, popover, point);
  }
  function initRecordCharts(ctx2) {
    const state = createRecordChartState();
    document.addEventListener("click", (event) => {
      const target = event.target instanceof Element ? event.target : null;
      if (target && target.closest("[data-chart-popover]")) {
        return;
      }
      const point = target ? target.closest("[data-chart-point]") : null;
      const chart = point ? point.closest("[data-record-chart]") : null;
      if (chart && point) {
        if (state.activePoint === point && state.activePinned) {
          closeRecordChartPopover(state, chart);
        } else {
          openRecordChartPoint(state, chart, point, { pinned: true });
        }
        return;
      }
      if (state.activeChart) {
        closeRecordChartPopover(state, state.activeChart);
      }
    });
    document.addEventListener(
      "pointerenter",
      (event) => {
        if (!recordChartFinePointer(event)) {
          return;
        }
        const target = event.target instanceof Element ? event.target : null;
        const point = target ? target.closest("[data-chart-point]") : null;
        const chart = point ? point.closest("[data-record-chart]") : null;
        if (!chart || !point) {
          return;
        }
        if (state.activePoint === point && state.activePinned) {
          return;
        }
        openRecordChartPoint(state, chart, point, { pinned: false });
      },
      { capture: true }
    );
    document.addEventListener(
      "pointerleave",
      (event) => {
        if (!recordChartFinePointer(event) || !state.activeChart || state.activePinned) {
          return;
        }
        const target = event.target instanceof Element ? event.target : null;
        if (target !== state.activeChart) {
          return;
        }
        const related = event.relatedTarget instanceof Node ? event.relatedTarget : null;
        if (related && state.activeChart.contains(related)) {
          return;
        }
        closeRecordChartPopover(state, state.activeChart);
      },
      { capture: true }
    );
    document.addEventListener("focusin", (event) => {
      const target = event.target instanceof Element ? event.target : null;
      const point = target ? target.closest("[data-chart-point]") : null;
      const chart = point ? point.closest("[data-record-chart]") : null;
      if (!chart || !point) {
        return;
      }
      const keepPinned = state.activePoint === point && state.activePinned;
      openRecordChartPoint(state, chart, point, { pinned: keepPinned });
    });
    document.addEventListener("focusout", (event) => {
      if (!state.activeChart || state.activePinned) {
        return;
      }
      const related = event.relatedTarget instanceof Node ? event.relatedTarget : null;
      if (related && state.activeChart.contains(related)) {
        return;
      }
      closeRecordChartPopover(state, state.activeChart);
    });
    document.addEventListener("keydown", (event) => {
      const target = event.target instanceof Element ? event.target : null;
      if (event.key === "Escape" && state.activeChart) {
        const point = state.activePoint;
        const chart = state.activeChart;
        closeRecordChartPopover(state, chart);
        if (point && document.activeElement && chart.contains(document.activeElement)) {
          point.focus();
        }
        return;
      }
      if (event.key === "Enter" || event.key === " ") {
        const point = target ? target.closest("[data-chart-point]") : null;
        const chart = point ? point.closest("[data-record-chart]") : null;
        if (!chart || !point) {
          return;
        }
        event.preventDefault();
        if (state.activePoint === point && state.activePinned) {
          closeRecordChartPopover(state, chart);
        } else {
          openRecordChartPoint(state, chart, point, { pinned: true });
        }
      }
    });
    ctx2.bus.on("htmx:beforeSwap", () => {
      if (state.activeChart) {
        closeRecordChartPopover(state, state.activeChart);
      }
    });
    window.addEventListener("resize", () => {
      if (!state.activeChart || !state.activeChart.isConnected || !state.activePoint) {
        if (state.activeChart) {
          closeRecordChartPopover(state);
        }
        return;
      }
      const popover = recordChartPopover(state.activeChart);
      if (popover && !popover.hidden) {
        positionRecordChartPopover(state.activeChart, popover, state.activePoint);
      }
    });
  }

  // web/client/features/charts/research.ts
  function createResearchChartState() {
    return {
      activeResearchBar: null,
      activeResearchBarPinned: false,
      researchBarLeaveTimer: null
    };
  }
  function researchBarFinePointer(event) {
    if (event.pointerType !== "mouse") {
      return false;
    }
    if (typeof window.matchMedia !== "function") {
      return true;
    }
    return window.matchMedia("(hover: hover) and (pointer: fine)").matches;
  }
  function researchBarChips(bar) {
    const chips = [];
    const add = (text) => {
      const trimmed = (text || "").trim();
      if (trimmed && !chips.includes(trimmed)) {
        chips.push(trimmed);
      }
    };
    add(bar.getAttribute("data-bar-opponent"));
    add(bar.getAttribute("data-bar-def-overall"));
    add(bar.getAttribute("data-bar-def-pos"));
    add(bar.getAttribute("data-bar-weather"));
    add(bar.getAttribute("data-bar-meta"));
    add(bar.getAttribute("data-bar-own-line"));
    for (const value of bar.querySelectorAll("[data-bar-correlated]")) {
      const label = value.getAttribute("data-bar-correlated-label") || "";
      const display = (value.textContent || "").trim();
      if (display) {
        add(label ? `${label} ${display}` : display);
      }
    }
    return chips;
  }
  function resetResearchBarStrip(strip) {
    if (!strip) {
      return;
    }
    strip.replaceChildren();
    const emptyAttr = strip.getAttribute("data-bar-detail-empty");
    const emptyText = emptyAttr === null ? "Hover or tap a game bar to inspect" : emptyAttr;
    strip.classList.remove("border-accent/50", "bg-accent-soft", "text-ink");
    strip.classList.add("border-line", "bg-surface", "text-ink-subtle");
    if (!emptyText) {
      strip.hidden = true;
      return;
    }
    strip.hidden = false;
    const placeholder = document.createElement("span");
    placeholder.textContent = emptyText;
    strip.appendChild(placeholder);
  }
  function renderResearchBarStrip(scope, bar) {
    const strip = scope ? scope.querySelector("[data-bar-detail-strip]") : null;
    if (!strip || !bar) {
      return;
    }
    const title = (bar.getAttribute("data-bar-title") || "").trim();
    const chips = researchBarChips(bar).filter((chip) => !title.includes(chip));
    if (!title && chips.length === 0) {
      resetResearchBarStrip(strip);
      return;
    }
    strip.hidden = false;
    strip.replaceChildren();
    if (title) {
      const heading = document.createElement("span");
      heading.className = "w-full font-semibold text-ink";
      heading.textContent = title;
      strip.appendChild(heading);
    }
    for (const chip of chips) {
      const item = document.createElement("span");
      item.className = "rounded border border-line bg-surface px-1.5 py-0.5";
      item.textContent = chip;
      strip.appendChild(item);
    }
    strip.classList.remove("border-line", "bg-surface", "text-ink-subtle");
    strip.classList.add("border-accent/50", "bg-accent-soft", "text-ink");
  }
  function setResearchBarActive(bar, active) {
    if (!bar) {
      return;
    }
    bar.classList.toggle("is-active", active);
    bar.setAttribute("aria-expanded", active ? "true" : "false");
    const scope = bar.closest("[data-bar-group]") || bar.closest("[data-bar-detail-scope]");
    if (!scope) {
      return;
    }
    const bars = Array.from(scope.querySelectorAll("[data-bar-inspect]"));
    const index = bars.indexOf(bar);
    if (index < 0) {
      return;
    }
    for (const row of scope.querySelectorAll("[data-chart-cols]")) {
      if (row.hasAttribute("data-player-chart-plot")) {
        continue;
      }
      const cell = row.children[index];
      if (cell) {
        cell.classList.toggle("is-bar-highlight", active);
      }
    }
  }
  function cancelResearchBarLeave(state) {
    if (state.researchBarLeaveTimer !== null) {
      window.clearTimeout(state.researchBarLeaveTimer);
      state.researchBarLeaveTimer = null;
    }
  }
  function closeResearchBar(state, bar = state.activeResearchBar) {
    cancelResearchBarLeave(state);
    if (!bar) {
      state.activeResearchBar = null;
      state.activeResearchBarPinned = false;
      return;
    }
    const scope = bar.closest("[data-bar-detail-scope]");
    setResearchBarActive(bar, false);
    if (scope) {
      resetResearchBarStrip(scope.querySelector("[data-bar-detail-strip]"));
    }
    if (state.activeResearchBar === bar) {
      state.activeResearchBar = null;
      state.activeResearchBarPinned = false;
    }
  }
  function openResearchBar(state, bar, { pinned = false } = {}) {
    cancelResearchBarLeave(state);
    const scope = bar ? bar.closest("[data-bar-detail-scope]") : null;
    if (!scope) {
      return;
    }
    if (state.activeResearchBar && state.activeResearchBar !== bar) {
      const prevScope = state.activeResearchBar.closest("[data-bar-detail-scope]");
      setResearchBarActive(state.activeResearchBar, false);
      if (prevScope && prevScope !== scope) {
        resetResearchBarStrip(prevScope.querySelector("[data-bar-detail-strip]"));
      }
    }
    state.activeResearchBar = bar;
    state.activeResearchBarPinned = pinned;
    setResearchBarActive(bar, true);
    renderResearchBarStrip(scope, bar);
  }
  function applyResearchOverlay(chart, key) {
    if (!chart) {
      return;
    }
    for (const group of chart.querySelectorAll("[data-overlay-series]")) {
      const show = key !== "" && group.getAttribute("data-overlay-series") === key;
      group.toggleAttribute("hidden", !show);
    }
    for (const toggle of chart.querySelectorAll("[data-overlay-toggle]")) {
      const pressed = key !== "" && toggle.getAttribute("data-overlay-toggle") === key;
      toggle.setAttribute("aria-pressed", pressed ? "true" : "false");
    }
    chart.setAttribute("data-active-overlay", key);
  }
  function applyTeamFormMode(chart, mode) {
    if (!chart) {
      return;
    }
    const panels = Array.from(chart.querySelectorAll("[data-team-form-panel]"));
    if (panels.length === 0) {
      return;
    }
    let active = mode;
    if (!panels.some((panel) => panel.getAttribute("data-team-form-panel") === active)) {
      active = panels[0].getAttribute("data-team-form-panel") || "margin";
    }
    for (const panel of panels) {
      const show = panel.getAttribute("data-team-form-panel") === active;
      panel.hidden = !show;
      panel.classList.toggle("hidden", !show);
    }
    for (const toggle of chart.querySelectorAll("[data-team-form-toggle]")) {
      const pressed = toggle.getAttribute("data-team-form-toggle") === active;
      toggle.setAttribute("aria-pressed", pressed ? "true" : "false");
    }
    chart.setAttribute("data-active-mode", active);
  }
  function applyEPAView(card, view) {
    if (!card) {
      return;
    }
    const panels = Array.from(card.querySelectorAll("[data-epa-view-panel]"));
    if (panels.length === 0) {
      return;
    }
    let active = view;
    if (!panels.some((panel) => panel.getAttribute("data-epa-view-panel") === active)) {
      active = panels[0].getAttribute("data-epa-view-panel") || "matchup";
    }
    for (const panel of panels) {
      const show = panel.getAttribute("data-epa-view-panel") === active;
      panel.hidden = !show;
      panel.classList.toggle("hidden", !show);
    }
    for (const toggle of card.querySelectorAll("[data-epa-view-toggle]")) {
      const pressed = toggle.getAttribute("data-epa-view-toggle") === active;
      toggle.setAttribute("aria-pressed", pressed ? "true" : "false");
    }
    card.setAttribute("data-epa-view", active);
  }
  function initPlayerChartScroll(root) {
    const scope = root instanceof Element || root instanceof Document ? root : document;
    const charts = [];
    if (scope instanceof HTMLElement && scope.matches("[data-player-chart-scroll]")) {
      charts.push(scope);
    }
    if (scope.querySelectorAll) {
      charts.push(...scope.querySelectorAll("[data-player-chart-scroll]"));
    }
    for (const chart of charts) {
      if (!chart || datasetIs(chart, "scrollReady", "true")) {
        continue;
      }
      setDatasetString(chart, "scrollReady", "true");
      chart.scrollLeft = chart.scrollWidth;
    }
  }
  function initResearchCharts(root) {
    const scope = root instanceof Element || root instanceof Document ? root : document;
    initPlayerChartScroll(scope);
    const teamCharts = [];
    if (scope instanceof HTMLElement && scope.matches("[data-team-form-chart]")) {
      teamCharts.push(scope);
    }
    if (scope.querySelectorAll) {
      teamCharts.push(...scope.querySelectorAll("[data-team-form-chart]"));
    }
    for (const chart of teamCharts) {
      if (datasetIs(chart, "researchReady", "true")) {
        continue;
      }
      setDatasetString(chart, "researchReady", "true");
      applyTeamFormMode(chart, chart.getAttribute("data-default-mode") || "margin");
    }
    const epaCards = [];
    if (scope instanceof HTMLElement && scope.matches("[data-epa-card]")) {
      epaCards.push(scope);
    }
    if (scope.querySelectorAll) {
      epaCards.push(...scope.querySelectorAll("[data-epa-card]"));
    }
    for (const card of epaCards) {
      if (datasetIs(card, "researchReady", "true")) {
        continue;
      }
      setDatasetString(card, "researchReady", "true");
      applyEPAView(card, "matchup");
    }
    const overlayCharts = [];
    if (scope instanceof HTMLElement && scope.matches("[data-player-chart-card]")) {
      overlayCharts.push(scope);
    }
    if (scope.querySelectorAll) {
      overlayCharts.push(...scope.querySelectorAll("[data-player-chart-card]"));
    }
    const seen = /* @__PURE__ */ new Set();
    for (const chart of overlayCharts) {
      if (!chart || seen.has(chart) || !chart.querySelector("[data-overlay-series]")) {
        continue;
      }
      seen.add(chart);
      applyResearchOverlay(chart, chart.getAttribute("data-active-overlay") || "");
    }
  }
  function initResearch(ctx2) {
    const state = createResearchChartState();
    if (document.readyState === "loading") {
      document.addEventListener("DOMContentLoaded", () => {
        initResearchCharts(document);
      });
    } else {
      initResearchCharts(document);
    }
    document.addEventListener("click", (event) => {
      const target = event.target instanceof Element ? event.target : null;
      if (!target) {
        return;
      }
      const bar = target.closest("[data-bar-inspect]");
      if (bar) {
        if (state.activeResearchBar === bar && state.activeResearchBarPinned) {
          closeResearchBar(state, bar);
        } else {
          openResearchBar(state, bar, { pinned: true });
        }
        return;
      }
      const overlayToggle = target.closest("[data-overlay-toggle]");
      if (overlayToggle && !overlayToggle.disabled) {
        const chart = overlayToggle.closest("[data-player-chart-card]");
        if (chart) {
          const key = overlayToggle.getAttribute("data-overlay-toggle") || "";
          const current = chart.getAttribute("data-active-overlay") || "";
          applyResearchOverlay(chart, current === key ? "" : key);
        }
        if (state.activeResearchBar) {
          closeResearchBar(state, state.activeResearchBar);
        }
        return;
      }
      const teamToggle = target.closest("[data-team-form-toggle]");
      if (teamToggle) {
        const chart = teamToggle.closest("[data-team-form-chart]");
        const mode = teamToggle.getAttribute("data-team-form-toggle") || "";
        if (chart) {
          applyTeamFormMode(chart, mode);
        }
        if (state.activeResearchBar) {
          closeResearchBar(state, state.activeResearchBar);
        }
        return;
      }
      const epaToggle = target.closest("[data-epa-view-toggle]");
      if (epaToggle) {
        const card = epaToggle.closest("[data-epa-card]");
        const view = epaToggle.getAttribute("data-epa-view-toggle") || "";
        if (card) {
          applyEPAView(card, view);
        }
        return;
      }
      if (state.activeResearchBar && !target.closest("[data-bar-detail-strip]")) {
        closeResearchBar(state, state.activeResearchBar);
      }
    });
    document.addEventListener(
      "pointerenter",
      (event) => {
        if (!researchBarFinePointer(event)) {
          return;
        }
        const target = event.target instanceof Element ? event.target : null;
        if (target && target.closest("[data-bar-detail-strip]")) {
          cancelResearchBarLeave(state);
          return;
        }
        const bar = target ? target.closest("[data-bar-inspect]") : null;
        if (!bar) {
          return;
        }
        if (state.activeResearchBar === bar && state.activeResearchBarPinned) {
          return;
        }
        openResearchBar(state, bar, { pinned: false });
      },
      { capture: true }
    );
    document.addEventListener(
      "pointerleave",
      (event) => {
        if (!researchBarFinePointer(event) || !state.activeResearchBar || state.activeResearchBarPinned) {
          return;
        }
        const target = event.target instanceof Element ? event.target : null;
        const scope = target ? target.closest("[data-bar-detail-scope]") : null;
        if (!scope || !scope.contains(state.activeResearchBar)) {
          return;
        }
        const related = event.relatedTarget instanceof Node ? event.relatedTarget : null;
        if (related && scope.contains(related)) {
          return;
        }
        cancelResearchBarLeave(state);
        const barToClose = state.activeResearchBar;
        state.researchBarLeaveTimer = window.setTimeout(() => {
          state.researchBarLeaveTimer = null;
          if (state.activeResearchBar === barToClose && !state.activeResearchBarPinned) {
            closeResearchBar(state, barToClose);
          }
        }, 150);
      },
      { capture: true }
    );
    document.addEventListener("focusin", (event) => {
      const target = event.target instanceof Element ? event.target : null;
      const bar = target ? target.closest("[data-bar-inspect]") : null;
      if (!bar) {
        return;
      }
      if (state.activeResearchBar === bar && state.activeResearchBarPinned) {
        return;
      }
      openResearchBar(state, bar, { pinned: false });
    });
    document.addEventListener("focusout", (event) => {
      if (!state.activeResearchBar || state.activeResearchBarPinned) {
        return;
      }
      const related = event.relatedTarget instanceof Node ? event.relatedTarget : null;
      const scope = state.activeResearchBar.closest("[data-bar-detail-scope]");
      if (related && scope && scope.contains(related)) {
        return;
      }
      closeResearchBar(state, state.activeResearchBar);
    });
    document.addEventListener("keydown", (event) => {
      if (event.key !== "Escape" || !state.activeResearchBar) {
        return;
      }
      const bar = state.activeResearchBar;
      bar.focus();
      closeResearchBar(state, bar);
    });
    ctx2.bus.on("htmx:beforeSwap", () => {
      if (state.activeResearchBar) {
        closeResearchBar(state, state.activeResearchBar);
      }
    });
    ctx2.bus.on("htmx:afterSwap", (event) => {
      initResearchCharts(swappedRoot(event));
    });
  }

  // web/client/features/charts/slip.ts
  function createSlipChartState() {
    return {
      activeSlipChartOverlays: /* @__PURE__ */ new Map(),
      activeScrubChart: null,
      activeScrubPointerId: null
    };
  }
  function setToggleButtonClasses(button, pressed, isChip) {
    if (isChip) {
      button.classList.toggle("border-accent", pressed);
      button.classList.toggle("bg-accent-soft", pressed);
      button.classList.toggle("text-ink", pressed);
      button.classList.toggle("border-line-strong", !pressed);
      button.classList.toggle("bg-surface", !pressed);
      button.classList.toggle("text-ink-muted", !pressed);
      return;
    }
    button.classList.toggle("border-accent", pressed);
    button.classList.toggle("bg-accent-soft", pressed);
    button.classList.toggle("border-line", !pressed);
    button.classList.toggle("bg-surface-2", !pressed);
  }
  function applySlipChartOverlay(state, chart, doc = document) {
    if (!chart) {
      return;
    }
    const slipID = chart.getAttribute("data-slip-chart");
    if (!slipID) {
      return;
    }
    let selectedLegID = state.activeSlipChartOverlays.get(slipID) || "";
    if (selectedLegID !== "") {
      const legMatch = chart.querySelector(`[data-overlay-leg="${escapeAttrValue(selectedLegID)}"]`);
      if (!legMatch) {
        selectedLegID = "";
        state.activeSlipChartOverlays.delete(slipID);
      }
    }
    const autoGroup = chart.querySelector('[data-chart-mode="auto"]');
    const overlayGroup = chart.querySelector('[data-chart-mode="overlay"]');
    if (autoGroup) {
      autoGroup.toggleAttribute("hidden", selectedLegID !== "");
    }
    if (overlayGroup) {
      overlayGroup.toggleAttribute("hidden", selectedLegID === "");
    }
    for (const legGroup of chart.querySelectorAll("[data-overlay-leg]")) {
      legGroup.toggleAttribute("hidden", legGroup.getAttribute("data-overlay-leg") !== selectedLegID);
    }
    const yMax = chart.querySelector("[data-chart-ymax]");
    if (yMax) {
      const autoMax = chart.getAttribute("data-auto-max") || "100";
      yMax.textContent = selectedLegID !== "" ? "0\u2013100%" : `0\u2013${autoMax}%`;
    }
    const legend = chart.querySelector("[data-chart-legend]");
    if (legend) {
      const activeLeg = selectedLegID ? chart.querySelector(`[data-overlay-leg="${escapeAttrValue(selectedLegID)}"]`) : null;
      if (activeLeg) {
        const labelEl = legend.querySelector("[data-chart-legend-label]");
        const swatchEl = legend.querySelector("[data-chart-legend-swatch]");
        const legLabel = activeLeg.getAttribute("data-leg-label") || "";
        const legChance = activeLeg.getAttribute("data-leg-chance") || "";
        const legStroke = activeLeg.getAttribute("data-leg-stroke") || "";
        if (labelEl) {
          labelEl.textContent = legChance ? `${legLabel} ${legChance}` : legLabel;
        }
        if (swatchEl) {
          swatchEl.className = `inline-block w-3 shrink-0 border-t-2 border-dashed border-current ${legStroke}`;
        }
        legend.classList.remove("hidden");
        legend.classList.add("inline-flex");
      } else {
        legend.classList.add("hidden");
        legend.classList.remove("inline-flex");
      }
    }
    hideChartScrub(chart);
    const buttons = doc.querySelectorAll(`[data-chart-toggle-leg][data-chart-slip="${escapeAttrValue(slipID)}"]`);
    for (const button of buttons) {
      const buttonLegID = button.getAttribute("data-chart-toggle-leg") || "";
      const pressed = buttonLegID === selectedLegID;
      button.setAttribute("aria-pressed", pressed ? "true" : "false");
      setToggleButtonClasses(button, pressed, chart.contains(button));
    }
  }
  function parseScrubPoints(raw) {
    if (!raw) {
      return [];
    }
    try {
      const parsed = parseJSON(raw);
      return Array.isArray(parsed) ? parsed : [];
    } catch {
      return [];
    }
  }
  function getChartScrubPoints(state, chart) {
    const slipID = chart.getAttribute("data-slip-chart") || "";
    const selectedLegID = state.activeSlipChartOverlays.get(slipID) || "";
    if (selectedLegID !== "") {
      const legGroup = chart.querySelector(`[data-overlay-leg="${escapeAttrValue(selectedLegID)}"]`);
      if (legGroup) {
        const legPoints = parseScrubPoints(legGroup.getAttribute("data-leg-points"));
        if (legPoints.length > 0) {
          return { points: legPoints, useFullY: true, strokeClass: legGroup.getAttribute("data-leg-stroke") || "" };
        }
      }
    }
    return {
      points: parseScrubPoints(chart.getAttribute("data-chart-points")),
      useFullY: selectedLegID !== "",
      strokeClass: ""
    };
  }
  function findNearestScrubPoint(points, targetX) {
    let lo = 0;
    let hi = points.length - 1;
    while (lo < hi) {
      const mid = lo + hi >> 1;
      if (points[mid].x < targetX) {
        lo = mid + 1;
      } else {
        hi = mid;
      }
    }
    if (lo > 0 && Math.abs(points[lo - 1].x - targetX) <= Math.abs(points[lo].x - targetX)) {
      return points[lo - 1];
    }
    return points[lo];
  }
  function clientXToChartX(svg, clientX) {
    const rect = svg.getBoundingClientRect();
    if (!rect || rect.width <= 0) {
      return 0;
    }
    const ratio = Math.max(0, Math.min(1, (clientX - rect.left) / rect.width));
    return ratio * 320;
  }
  function formatScrubReadout(pt) {
    const timeOrClock = pt.clockLabel || pt.timeLabel || "";
    let chance = `${pt.probPct}%`;
    if (pt.deltaPct) {
      chance += ` (${pt.deltaPct})`;
    }
    const parts = [];
    if (timeOrClock) {
      parts.push(timeOrClock);
    }
    parts.push(chance);
    if (pt.eventNote) {
      parts.push(pt.eventNote);
    }
    return parts.join(" \xB7 ");
  }
  function showChartScrub(state, chart, clientX) {
    if (!chart) {
      return;
    }
    const svg = chart.querySelector("svg");
    const scrubGroup = chart.querySelector("[data-chart-scrub]");
    const scrubLine = chart.querySelector("[data-chart-scrub-line]");
    const scrubDot = chart.querySelector("[data-chart-scrub-dot]");
    const readout = chart.querySelector("[data-chart-readout]");
    if (!svg || !scrubGroup || !scrubLine || !scrubDot) {
      return;
    }
    const { points, useFullY, strokeClass } = getChartScrubPoints(state, chart);
    if (!points || points.length === 0) {
      return;
    }
    const x = clientXToChartX(svg, clientX);
    const pt = findNearestScrubPoint(points, x);
    if (!pt) {
      return;
    }
    if (!scrubDot.hasAttribute("data-default-class")) {
      scrubDot.setAttribute("data-default-class", scrubDot.getAttribute("class") || "");
    }
    const defaultClass = scrubDot.getAttribute("data-default-class") || "";
    scrubDot.setAttribute("class", strokeClass || defaultClass);
    const y = useFullY ? pt.fullY : typeof pt.autoY === "number" ? pt.autoY : pt.fullY;
    const px = pt.x.toFixed(1);
    const py = y.toFixed(1);
    scrubLine.setAttribute("x1", px);
    scrubLine.setAttribute("x2", px);
    scrubDot.setAttribute("cx", px);
    scrubDot.setAttribute("cy", py);
    scrubGroup.removeAttribute("hidden");
    if (readout) {
      readout.textContent = formatScrubReadout(pt);
    }
  }
  function hideChartScrub(chart) {
    if (!chart) {
      return;
    }
    const scrubGroup = chart.querySelector("[data-chart-scrub]");
    if (scrubGroup) {
      scrubGroup.setAttribute("hidden", "");
    }
    const readout = chart.querySelector("[data-chart-readout]");
    if (readout) {
      readout.textContent = "";
    }
  }
  function restoreSlipChartOverlays(state, root, doc = document) {
    state.activeScrubChart = null;
    state.activeScrubPointerId = null;
    const scope = root instanceof Element || root instanceof Document ? root : doc;
    if (scope instanceof Element && scope.matches("[data-slip-chart]")) {
      applySlipChartOverlay(state, scope, doc);
    }
    for (const chart of scope.querySelectorAll("[data-slip-chart]")) {
      applySlipChartOverlay(state, chart, doc);
    }
  }
  function toggleSlipChartOverlay(state, slipID, legID, doc = document) {
    const current = state.activeSlipChartOverlays.get(slipID) || "";
    const next = legID === "" || current === legID ? "" : legID;
    if (next === "") {
      state.activeSlipChartOverlays.delete(slipID);
    } else {
      state.activeSlipChartOverlays.set(slipID, next);
    }
    for (const chart of doc.querySelectorAll(`[data-slip-chart="${escapeAttrValue(slipID)}"]`)) {
      applySlipChartOverlay(state, chart, doc);
    }
  }
  function clearActiveScrub(state, event) {
    if (!state.activeScrubChart || event.pointerId !== state.activeScrubPointerId) {
      return;
    }
    hideChartScrub(state.activeScrubChart);
    state.activeScrubChart = null;
    state.activeScrubPointerId = null;
  }
  function initSlipCharts(ctx2) {
    const state = createSlipChartState();
    document.addEventListener("pointerdown", (event) => {
      const pointerTarget = event.target instanceof Element ? event.target : null;
      const svg = pointerTarget ? pointerTarget.closest("[data-slip-chart] svg") : null;
      if (!svg) {
        return;
      }
      const chart = svg.closest("[data-slip-chart]");
      if (!chart) {
        return;
      }
      state.activeScrubChart = chart;
      state.activeScrubPointerId = event.pointerId;
      showChartScrub(state, chart, event.clientX);
    });
    document.addEventListener("pointermove", (event) => {
      if (state.activeScrubChart && event.pointerId === state.activeScrubPointerId) {
        showChartScrub(state, state.activeScrubChart, event.clientX);
        return;
      }
      if (event.pointerType === "mouse" && !state.activeScrubChart) {
        const pointerTarget = event.target instanceof Element ? event.target : null;
        const svg = pointerTarget ? pointerTarget.closest("[data-slip-chart] svg") : null;
        if (svg) {
          const chart = svg.closest("[data-slip-chart]");
          if (chart) {
            showChartScrub(state, chart, event.clientX);
          }
        }
      }
    });
    document.addEventListener("pointerup", (event) => clearActiveScrub(state, event));
    document.addEventListener("pointercancel", (event) => clearActiveScrub(state, event));
    document.addEventListener("pointerout", (event) => {
      if (event.pointerType !== "mouse" || state.activeScrubChart) {
        return;
      }
      const pointerTarget = event.target instanceof Element ? event.target : null;
      const svg = pointerTarget ? pointerTarget.closest("[data-slip-chart] svg") : null;
      if (!svg) {
        return;
      }
      if (event.relatedTarget instanceof Node && svg.contains(event.relatedTarget)) {
        return;
      }
      const chart = svg.closest("[data-slip-chart]");
      if (chart) {
        hideChartScrub(chart);
      }
    });
    document.addEventListener("click", (event) => {
      const chartTarget = event.target instanceof Element ? event.target : null;
      const toggle = chartTarget ? chartTarget.closest("[data-chart-toggle-leg][data-chart-slip]") : null;
      if (!toggle) {
        return;
      }
      const slipID = toggle.getAttribute("data-chart-slip");
      if (!slipID) {
        return;
      }
      const legID = toggle.getAttribute("data-chart-toggle-leg") || "";
      toggleSlipChartOverlay(state, slipID, legID);
    });
    ctx2.bus.on("htmx:afterSwap", () => {
      restoreSlipChartOverlays(state, document);
    });
  }

  // web/client/core/time.ts
  var localTimeFormat = new Intl.DateTimeFormat(void 0, {
    weekday: "short",
    hour: "numeric",
    minute: "2-digit"
  });
  function parseLocalDate(iso) {
    if (!iso) {
      return null;
    }
    const when = new Date(iso);
    return Number.isNaN(when.getTime()) ? null : when;
  }
  function formatLocalDate(when) {
    return localTimeFormat.format(when);
  }

  // web/client/features/clipboard.ts
  async function copyText(text, doc = document) {
    try {
      await navigator.clipboard.writeText(text);
      return true;
    } catch {
      const area = doc.createElement("textarea");
      area.value = text;
      area.setAttribute("readonly", "");
      area.className = "sr-only";
      doc.body.append(area);
      area.select();
      let copied;
      try {
        copied = doc.execCommand("copy");
      } catch {
        copied = false;
      }
      area.remove();
      return copied;
    }
  }
  async function copyInvite(button, doc = document) {
    const selector = button.getAttribute("data-copy-target");
    const source = selector ? doc.querySelector(selector) : null;
    if (!source) {
      return;
    }
    if (!await copyText(source.value, doc)) {
      return;
    }
    sayCopied(button);
  }
  function sayCopied(button, label = "Copied") {
    const original = button.textContent;
    button.textContent = label;
    setTimeout(() => {
      button.textContent = original;
    }, 1500);
  }
  function nudgeMessage(button, origin = window.location.origin) {
    const slip = button.getAttribute("data-nudge-slip") || "our slip";
    let message = `Waiting on you for ${slip}.`;
    const close = button.getAttribute("data-nudge-close");
    if (close) {
      const when = parseLocalDate(close);
      if (when) {
        message += ` Picks close ${formatLocalDate(when)}.`;
      }
    }
    const path = button.getAttribute("data-nudge-path") || "";
    return `${message} ${new URL(path, origin).href}`;
  }
  async function shareNudge(button) {
    const message = nudgeMessage(button);
    if (navigator.share) {
      try {
        await navigator.share({ text: message });
      } catch {
      }
      return;
    }
    if (await copyText(message)) {
      sayCopied(button, "Nudge copied");
    }
  }
  function handleClipboardClick(target, doc = document) {
    const copyButton = target.closest("[data-copy-target]");
    if (copyButton) {
      void copyInvite(copyButton, doc);
      return true;
    }
    const nudgeButton = target.closest("[data-nudge]");
    if (nudgeButton) {
      void shareNudge(nudgeButton);
      return true;
    }
    return false;
  }

  // web/client/core/pulse.ts
  var confirmPulseClass = "ui-confirm-pulse";
  var confirmPulseClearMs = 600;
  var confirmPulseTimers = /* @__PURE__ */ new WeakMap();
  function triggerConfirmPulse(element) {
    if (!(element instanceof HTMLElement) || !element.isConnected) {
      return;
    }
    const previousTimer = confirmPulseTimers.get(element);
    if (previousTimer) {
      clearTimeout(previousTimer);
    }
    element.classList.remove(confirmPulseClass);
    void element.offsetWidth;
    element.classList.add(confirmPulseClass);
    let timer = null;
    const clear = () => {
      element.classList.remove(confirmPulseClass);
      if (timer !== null) clearTimeout(timer);
      confirmPulseTimers.delete(element);
    };
    timer = setTimeout(clear, confirmPulseClearMs);
    confirmPulseTimers.set(element, timer);
    element.addEventListener("animationend", clear, { once: true });
    element.addEventListener("animationcancel", clear, { once: true });
  }
  function confirmPulseElements(root) {
    const elements = [];
    if (!(root instanceof Element) || root === document.body || root === document.documentElement) {
      return elements;
    }
    if (root.matches("[data-confirm-pulse]")) {
      elements.push(root);
    }
    if (root.querySelectorAll) {
      for (const element of root.querySelectorAll("[data-confirm-pulse]")) {
        if (!elements.includes(element)) {
          elements.push(element);
        }
      }
    }
    return elements;
  }

  // web/client/features/dock.ts
  function createDockState() {
    return {
      observer: null,
      observedBar: null,
      observedTabBar: null,
      lastPickedCount: null
    };
  }
  function dockReservePixels(barHeight, tabHeight, rootFontSize) {
    return Math.ceil(barHeight + tabHeight + rootFontSize);
  }
  function measureDockReserve(doc = document, readRootFontSize = (element) => getComputedStyle(element).fontSize) {
    const dock = doc.querySelector(".ui-pick-dock");
    if (!dock) {
      doc.documentElement.style.removeProperty("--dock-reserve");
      return;
    }
    const bar = dock.querySelector(".ui-dock-bar") || dock;
    const barHeight = bar.getBoundingClientRect().height;
    if (!(barHeight > 0)) {
      return;
    }
    const tabBar = doc.querySelector("nav.ui-tab-bar");
    const tabHeight = tabBar ? tabBar.getBoundingClientRect().height : 0;
    const rootFontSize = Number.parseFloat(readRootFontSize(doc.documentElement)) || 16;
    doc.documentElement.style.setProperty("--dock-reserve", `${dockReservePixels(barHeight, tabHeight, rootFontSize)}px`);
  }
  function observeDockReserve(state, doc = document) {
    if (!state.observer && typeof ResizeObserver !== "undefined") {
      state.observer = new ResizeObserver(() => measureDockReserve(doc));
    }
    const dock = doc.querySelector(".ui-pick-dock");
    const bar = dock ? dock.querySelector(".ui-dock-bar") || dock : null;
    const tabBar = doc.querySelector("nav.ui-tab-bar");
    if (state.observer && bar !== state.observedBar) {
      if (state.observedBar) {
        state.observer.unobserve(state.observedBar);
      }
      state.observedBar = bar;
      if (bar) {
        state.observer.observe(bar);
      }
    }
    if (state.observer && tabBar !== state.observedTabBar) {
      if (state.observedTabBar) {
        state.observer.unobserve(state.observedTabBar);
      }
      state.observedTabBar = tabBar;
      if (tabBar) {
        state.observer.observe(tabBar);
      }
    }
    measureDockReserve(doc);
  }
  function syncPickDockPulse(state, root, doc = document) {
    const dock = root instanceof Element && root.id === "pick-dock" ? root : doc.getElementById("pick-dock");
    if (!dock) {
      state.lastPickedCount = null;
      return;
    }
    const raw = dock.getAttribute("data-dock-picked");
    const picked = raw === null ? Number.NaN : Number.parseInt(raw, 10);
    if (!Number.isFinite(picked)) {
      state.lastPickedCount = null;
      return;
    }
    if (state.lastPickedCount !== null && picked !== state.lastPickedCount) {
      triggerConfirmPulse(dock);
    }
    state.lastPickedCount = picked;
  }
  function initDock(ctx2) {
    const state = createDockState();
    window.addEventListener("resize", () => {
      observeDockReserve(state);
    });
    const start = () => {
      syncPickDockPulse(state, document);
      observeDockReserve(state);
    };
    if (document.readyState === "loading") {
      document.addEventListener("DOMContentLoaded", start);
    } else {
      start();
    }
    ctx2.bus.on("htmx:afterSwap", (event) => {
      syncPickDockPulse(state, swappedRoot(event));
      observeDockReserve(state);
    });
    ctx2.bus.on("htmx:oobAfterSwap", (event) => {
      syncPickDockPulse(state, swappedRoot(event));
      observeDockReserve(state);
    });
  }

  // web/client/core/request-kind.ts
  var userRequestTriggers = /* @__PURE__ */ new Set([
    "click",
    "change",
    "input",
    "keydown",
    "keyup",
    "search",
    "submit"
  ]);
  function isUserGetRequest(detail) {
    const config = detail?.requestConfig ?? {};
    const verb = String(config.verb || "").toLowerCase();
    if (verb && verb !== "get") {
      return false;
    }
    const trigger = config.triggeringEvent;
    const type = trigger && trigger.type ? String(trigger.type).toLowerCase() : "";
    return userRequestTriggers.has(type);
  }
  function isUserTapOrWrite(detail) {
    const config = detail?.requestConfig ?? {};
    const verb = String(config.verb || "").toLowerCase();
    if (verb && verb !== "get" && verb !== "head") {
      return true;
    }
    return isUserGetRequest(detail);
  }

  // web/client/features/feedback.ts
  var tapPendingClass = "ui-tap-pending";
  function createFeedbackState() {
    return { pendingTapRequests: /* @__PURE__ */ new WeakMap() };
  }
  function tapPendingTargets(detail) {
    const elt = detail && detail.elt instanceof HTMLElement ? detail.elt : null;
    const targets = [];
    if (!elt) {
      return targets;
    }
    const add = (element) => {
      if (element instanceof HTMLElement && !targets.includes(element)) {
        targets.push(element);
      }
    };
    if (elt.matches("form")) {
      add(elt);
      for (const submit of elt.querySelectorAll(
        'button[type="submit"], button:not([type]), input[type="submit"]'
      )) {
        add(submit);
      }
      return targets;
    }
    if (elt.matches('button, a[href], [role="button"]')) {
      add(elt);
      const form = elt.closest("form");
      if (form) {
        add(form);
      }
    }
    return targets;
  }
  function clearTapPending(entry) {
    for (const element of entry.targets) {
      element.classList.remove(tapPendingClass);
      element.removeAttribute("aria-busy");
    }
  }
  function handleConfirmPulseSwap(event, detail, state) {
    const xhr = detail.xhr;
    const entry = xhr && typeof xhr === "object" ? state.pendingTapRequests.get(xhr) : null;
    if (!entry || entry.pulsed) {
      return;
    }
    if (xhr && typeof xhr.status === "number" && xhr.status >= 400) {
      return;
    }
    const elements = confirmPulseElements(swappedRoot(event));
    if (elements.length === 0) {
      return;
    }
    entry.pulsed = true;
    for (const element of elements) {
      triggerConfirmPulse(element);
    }
  }
  function handlePendingBeforeRequest(event, detail, state) {
    if (event.defaultPrevented) {
      return;
    }
    if (!isUserTapOrWrite(detail)) {
      return;
    }
    const triggeringEvent = detail.requestConfig && detail.requestConfig.triggeringEvent;
    const triggerType = String(triggeringEvent && triggeringEvent.type || "").toLowerCase();
    if (triggerType === "input" || triggerType === "keyup" || triggerType === "keydown" || triggerType === "search") {
      return;
    }
    const targets = tapPendingTargets(detail);
    if (targets.length === 0) {
      return;
    }
    if (targets.some((element) => element.classList.contains(tapPendingClass))) {
      event.preventDefault();
      return;
    }
    for (const element of targets) {
      element.classList.add(tapPendingClass);
      element.setAttribute("aria-busy", "true");
    }
    const xhr = detail.xhr;
    if (xhr && typeof xhr === "object") {
      state.pendingTapRequests.set(xhr, { targets, pulsed: false });
    }
  }
  function handlePendingAfterRequest(detail, state) {
    const xhr = detail.xhr;
    const entry = xhr && typeof xhr === "object" ? state.pendingTapRequests.get(xhr) : null;
    if (!entry) {
      return;
    }
    if (xhr) state.pendingTapRequests.delete(xhr);
    clearTapPending(entry);
    if (!detail.successful || entry.pulsed) {
      return;
    }
    const sources = [];
    for (const candidate of [detail.elt, detail.target]) {
      if (candidate instanceof Element) {
        sources.push(candidate);
      }
    }
    for (const source of sources) {
      const marked = source.closest("[data-confirm-pulse]");
      if (marked) {
        triggerConfirmPulse(marked);
        break;
      }
    }
  }
  function initFeedback(ctx2) {
    const state = createFeedbackState();
    ctx2.bus.on("htmx:beforeRequest", (event, detail) => handlePendingBeforeRequest(event, detail, state), {
      target: "body"
    });
    ctx2.bus.on(
      "htmx:afterRequest",
      (_event, detail) => {
        handlePendingAfterRequest(detail, state);
      },
      { target: "body" }
    );
    ctx2.bus.on("htmx:afterSwap", (event, detail) => {
      handleConfirmPulseSwap(event, detail, state);
    });
    ctx2.bus.on("htmx:oobAfterSwap", (event, detail) => {
      handleConfirmPulseSwap(event, detail, state);
    });
  }

  // web/client/features/forms.ts
  function createFormsState() {
    return { pageClosing: false };
  }
  function showFormError(form, message) {
    const error = form && form.querySelector("[data-form-error]");
    if (!error) {
      return false;
    }
    error.textContent = message;
    error.classList.remove("hidden");
    return true;
  }
  function hasOwnError(detail) {
    const source = detail.elt;
    return Boolean(source && source.closest && source.closest("[data-own-error]"));
  }
  function failedTapMessage(kind) {
    if (kind === "sendError") {
      return "No connection. Check your signal and try again.";
    }
    if (kind === "timeout") {
      return "That took too long. Check your picks before trying again.";
    }
    return "That didn't go through. Try again.";
  }
  function handleFailedTap(state, event, detail, kind) {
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
  function reasoningFormFor(element) {
    return element && element.closest ? element.closest("[data-leg-reasoning-form]") : null;
  }
  function reasoningSelectedTier(form) {
    const checked = form.querySelector('input[name="conviction_tier"]:checked');
    return checked ? checked.value : "";
  }
  function syncReasoningChipStyles(form) {
    for (const label of form.querySelectorAll("[data-reasoning-chip-label]")) {
      const input = label.querySelector("[data-reasoning-chip]");
      const active = Boolean(input && input.checked);
      label.classList.toggle("border-accent", active);
      label.classList.toggle("bg-accent-soft", active);
      label.classList.toggle("text-ink", active);
      label.classList.toggle("border-line-strong", !active);
      label.classList.toggle("bg-surface-2", !active);
      label.classList.toggle("text-ink-muted", !active);
    }
  }
  function syncReasoningTagLimit(form) {
    const boxes = Array.from(form.querySelectorAll('input[name="reason_tags"]'));
    const limit = Number(form.dataset.reasoningMaxTags || "3");
    const checked = boxes.filter((box) => box.checked).length;
    for (const box of boxes) {
      box.disabled = !box.checked && checked >= limit;
    }
  }
  function syncReasoningCustom(form) {
    const custom = form.querySelector("[data-reasoning-custom]");
    if (!custom) {
      return;
    }
    const isCustom = reasoningSelectedTier(form) === "custom";
    custom.classList.toggle("hidden", !isCustom);
    const input = form.querySelector("[data-reasoning-est]");
    const slider = form.querySelector("[data-reasoning-slider]");
    const value = form.querySelector("[data-reasoning-custom-value]");
    if (!input || !slider) {
      return;
    }
    slider.value = input.value;
    if (value) {
      value.textContent = `${input.value || "0"}%`;
    }
  }
  function updateReasoningEstForTier(form, tier, chip) {
    const input = form.querySelector("[data-reasoning-est]");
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
  function updateReasoningWarning(form) {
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
      const input = form.querySelector("[data-reasoning-est]");
      estimate = input ? Number(input.value) : NaN;
    } else if (tier && tier !== "vibes") {
      const chip = form.querySelector('input[name="conviction_tier"]:checked');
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
  function initReasoningForm(form) {
    if (!form) {
      return;
    }
    syncReasoningChipStyles(form);
    syncReasoningTagLimit(form);
    syncReasoningCustom(form);
    updateReasoningWarning(form);
  }
  function initReasoningForms(root) {
    if (!root) {
      return;
    }
    if (root instanceof HTMLFormElement && root.matches("[data-leg-reasoning-form]")) {
      initReasoningForm(root);
    }
    if (root.querySelectorAll) {
      for (const form of root.querySelectorAll("[data-leg-reasoning-form]")) {
        initReasoningForm(form);
      }
    }
  }
  function initForms(ctx2, doc = document, win = window) {
    const state = createFormsState();
    ctx2.bus.on(
      "htmx:beforeRequest",
      (event, detail) => {
        const error = formForEvent(event)?.querySelector("[data-form-error]");
        if (error) {
          error.textContent = "";
          error.classList.add("hidden");
        }
        void detail;
      },
      { target: "body" }
    );
    win.addEventListener("pagehide", () => {
      state.pageClosing = true;
    });
    win.addEventListener("pageshow", () => {
      state.pageClosing = false;
    });
    ctx2.bus.on(
      "htmx:responseError",
      (event, detail) => {
        if (!detail.xhr) {
          return;
        }
        handleFailedTap(state, event, detail, "responseError");
      },
      { target: "body" }
    );
    ctx2.bus.on("htmx:sendError", (event, detail) => handleFailedTap(state, event, detail, "sendError"), {
      target: "body"
    });
    ctx2.bus.on("htmx:timeout", (event, detail) => handleFailedTap(state, event, detail, "timeout"), {
      target: "body"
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
        updateReasoningEstForTier(form, target.value, target);
        syncReasoningChipStyles(form);
        syncReasoningCustom(form);
        updateReasoningWarning(form);
        return;
      }
      if (target.matches("[data-reasoning-tag]")) {
        syncReasoningTagLimit(form);
      }
    });
    doc.addEventListener("input", (event) => {
      const target = event.target instanceof Element ? event.target : null;
      if (!target || !target.matches("[data-reasoning-slider], [data-reasoning-est]")) {
        return;
      }
      const form = reasoningFormFor(target);
      if (!form) {
        return;
      }
      const input = form.querySelector("[data-reasoning-est]");
      const slider = form.querySelector("[data-reasoning-slider]");
      const value = form.querySelector("[data-reasoning-custom-value]");
      const targetInput = target;
      if (target.matches("[data-reasoning-slider]") && input) {
        input.value = targetInput.value;
      } else if (target.matches("[data-reasoning-est]") && slider) {
        slider.value = targetInput.value;
      }
      if (value) {
        value.textContent = `${targetInput.value || "0"}%`;
      }
      updateReasoningWarning(form);
    });
    ctx2.bus.on("htmx:afterSwap", (_event, detail) => {
      const target = detail.target || null;
      if (target instanceof Element && target.id === "leg-sheet-body") {
        initReasoningForms(target);
      }
    });
  }

  // web/client/features/html2canvas.ts
  function createHtml2CanvasLoaderState() {
    return { promise: null };
  }
  var html2canvasState = createHtml2CanvasLoaderState();
  function loadHtml2Canvas(state = html2canvasState) {
    if (typeof window.html2canvas === "function") {
      return Promise.resolve(window.html2canvas);
    }
    if (state.promise) {
      return state.promise;
    }
    const src = document.body?.getAttribute("data-html2canvas-src");
    if (!src) {
      return Promise.resolve(null);
    }
    state.promise = new Promise((resolve) => {
      const script = document.createElement("script");
      script.src = src;
      script.async = true;
      script.onload = () => resolve(typeof window.html2canvas === "function" ? window.html2canvas : null);
      script.onerror = () => {
        state.promise = null;
        resolve(null);
      };
      document.head.append(script);
    });
    return state.promise;
  }
  function hideClosedDetailsInClone(clonedDoc) {
    for (const child of clonedDoc.querySelectorAll("details:not([open]) > :not(summary)")) {
      child.style.display = "none";
    }
  }

  // web/client/features/images.ts
  function handleImageError(event) {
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
  function initImages(_ctx, doc = document) {
    doc.addEventListener("error", handleImageError, true);
  }

  // web/client/features/live-flash.ts
  function createLiveFlashState() {
    return { snapshots: [] };
  }
  var liveFlashClass = "live-flash";
  var liveSnapshotTTLMs = 10 * 1e3;
  function snapshotLiveValues(root) {
    const values = /* @__PURE__ */ new Map();
    if (!root || !root.querySelectorAll) {
      return values;
    }
    for (const element of root.querySelectorAll("[data-live-key]")) {
      const key = element.getAttribute("data-live-key");
      if (key && !values.has(key)) {
        values.set(key, element.textContent.trim());
      }
    }
    return values;
  }
  function rememberLiveValues(state, target, now = Date.now()) {
    if (!target || !target.querySelectorAll) {
      return;
    }
    state.snapshots.push({
      id: target.id || "",
      at: now,
      values: snapshotLiveValues(target)
    });
  }
  function takeLiveValues(state, root, now = Date.now()) {
    state.snapshots = state.snapshots.filter((snapshot) => now - snapshot.at < liveSnapshotTTLMs);
    const id = root instanceof Element && root.id ? root.id : "";
    for (let i = state.snapshots.length - 1; i >= 0; i -= 1) {
      if (state.snapshots[i].id === id) {
        return state.snapshots.splice(i, 1)[0].values;
      }
    }
    return null;
  }
  function liveSwapRoot(detail) {
    const elt = detail.elt;
    if (elt && elt.nodeType === 1 && elt.isConnected) {
      return elt;
    }
    const target = detail.target;
    if (target && target.id) {
      return document.getElementById(target.id) || target;
    }
    return target || document;
  }
  function flashLiveChanges(root, before) {
    if (!before || !root || !root.querySelectorAll) {
      return;
    }
    for (const element of root.querySelectorAll("[data-live-key]")) {
      const key = element.getAttribute("data-live-key");
      if (!key || !before.has(key) || before.get(key) === element.textContent.trim()) {
        continue;
      }
      element.classList.add(liveFlashClass);
      const clear = () => element.classList.remove(liveFlashClass);
      element.addEventListener("animationend", clear, { once: true });
      element.addEventListener("animationcancel", clear, { once: true });
      setTimeout(clear, 1e3);
    }
  }
  function initLiveFlash(ctx2) {
    const state = createLiveFlashState();
    ctx2.bus.on("htmx:beforeSwap", (_event, detail) => {
      if (detail.shouldSwap !== false) {
        rememberLiveValues(state, detail.target || null);
      }
    });
    ctx2.bus.on("htmx:afterSwap", (_event, detail) => {
      const flashRoot = liveSwapRoot(detail);
      const liveValues = takeLiveValues(state, flashRoot);
      flashLiveChanges(flashRoot, liveValues);
    });
  }

  // web/client/features/live-panel.ts
  var liveFilterAliveStorageKey = "pc_live_filter_alive";
  function readLiveFilterAlive(storage) {
    return readSessionFlag(liveFilterAliveStorageKey, false, storage);
  }
  function writeLiveFilterAlive(value, storage) {
    writeSessionFlag(liveFilterAliveStorageKey, value, storage);
  }
  function createLivePanelState(filterAlive) {
    const liveSlipOpenOverrides = /* @__PURE__ */ new Map();
    return {
      filterAlive,
      liveSlipOpenOverrides,
      keptLiveLegResearchIDs: /* @__PURE__ */ new Set()
    };
  }
  function toggleLiveFilterAlive(state, storage) {
    state.filterAlive = !state.filterAlive;
    writeLiveFilterAlive(state.filterAlive, storage);
    return state.filterAlive;
  }
  function snapshotLivePanelState(state, target, panel = document.getElementById("live-panel")) {
    if (!panel || !target || target.id !== "live-panel" && !target.contains(panel)) {
      state.keptLiveLegResearchIDs = /* @__PURE__ */ new Set();
      return;
    }
    state.keptLiveLegResearchIDs = new Set(
      Array.from(panel.querySelectorAll("details[data-live-leg-research][open]")).map((details) => details.getAttribute("data-live-leg-research")).filter((id) => Boolean(id))
    );
  }
  function applyLiveFilterAlive(panelState, panel) {
    if (!panel) {
      return;
    }
    const liveFilterAlive = panelState.filterAlive;
    const button = panel.querySelector("[data-live-filter-alive]");
    if (button) {
      button.setAttribute("aria-pressed", liveFilterAlive ? "true" : "false");
      button.classList.toggle("border-accent", liveFilterAlive);
      button.classList.toggle("bg-accent", liveFilterAlive);
      button.classList.toggle("text-accent-ink", liveFilterAlive);
      button.classList.toggle("border-line-strong", !liveFilterAlive);
      button.classList.toggle("bg-surface-2", !liveFilterAlive);
      button.classList.toggle("text-ink-muted", !liveFilterAlive);
    }
    for (const card of panel.querySelectorAll("details[data-live-slip-card]")) {
      const state = card.getAttribute("data-live-slip-state") || "";
      const isAlive = state === "alive" || state === "upcoming";
      card.hidden = liveFilterAlive && !isAlive;
    }
  }
  function restoreLivePanelState(panelState, target, swapRoot, documentPanel = document.getElementById("live-panel")) {
    const swapPanel = swapRoot instanceof HTMLElement && swapRoot.id === "live-panel" ? swapRoot : null;
    const panel = swapPanel || documentPanel;
    const isLivePanelSwap = panel && (target && (target.id === "live-panel" || target.contains && target.contains(panel)) || swapRoot && (swapRoot instanceof Element && swapRoot.id === "live-panel" || swapRoot.contains && swapRoot.contains(panel)));
    if (!isLivePanelSwap) {
      return;
    }
    const liveSlipOpenOverrides = panelState.liveSlipOpenOverrides;
    for (const card of panel.querySelectorAll("details[data-live-slip-card]")) {
      const slipID = card.getAttribute("data-live-slip-card");
      if (!slipID || !liveSlipOpenOverrides.has(slipID)) {
        continue;
      }
      if (liveSlipOpenOverrides.get(slipID)) {
        card.setAttribute("open", "");
      } else {
        card.removeAttribute("open");
      }
    }
    applyLiveFilterAlive(panelState, panel);
    const keptLiveLegResearchIDs = panelState.keptLiveLegResearchIDs;
    if (keptLiveLegResearchIDs.size > 0) {
      for (const details of panel.querySelectorAll("details[data-live-leg-research]")) {
        const legID = details.getAttribute("data-live-leg-research");
        if (legID && keptLiveLegResearchIDs.has(legID)) {
          details.setAttribute("open", "");
        }
      }
    }
    panelState.keptLiveLegResearchIDs.clear();
  }
  function initLivePanel(ctx2) {
    const state = createLivePanelState(readLiveFilterAlive());
    const liveSlipOpenOverrides = state.liveSlipOpenOverrides;
    document.addEventListener("click", (event) => {
      const target = event.target instanceof Element ? event.target : null;
      if (!target) {
        return;
      }
      const filterButton = target.closest("[data-live-filter-alive]");
      if (filterButton) {
        toggleLiveFilterAlive(state);
        applyLiveFilterAlive(state, filterButton.closest("#live-panel") || document.getElementById("live-panel"));
        return;
      }
      const summary = target.closest("details[data-live-slip-card] > summary");
      if (!summary || target.closest("a")) {
        return;
      }
      const card = summary.parentElement;
      const slipID = card ? card.getAttribute("data-live-slip-card") : "";
      if (slipID && card) {
        liveSlipOpenOverrides.set(slipID, !card.hasAttribute("open"));
      }
    });
    const applyFilterOnLoad = () => applyLiveFilterAlive(state, document.getElementById("live-panel"));
    if (document.readyState === "loading") {
      document.addEventListener("DOMContentLoaded", applyFilterOnLoad);
    } else {
      applyFilterOnLoad();
    }
    ctx2.bus.on("htmx:beforeSwap", (_event, detail) => {
      snapshotLivePanelState(state, detail.target || null);
    });
    ctx2.bus.on("htmx:afterSwap", (event, detail) => {
      restoreLivePanelState(state, detail.target instanceof Element ? detail.target : null, swappedRoot(event));
    });
  }

  // web/client/features/live-stream.ts
  function parseLiveFrame(eventName, rawData) {
    switch (eventName) {
      case "live-state": {
        const parsed = typeof rawData === "string" ? parseJSON(rawData || "{}") : rawData;
        const record = isRecord(parsed) ? parsed : {};
        const deadlineSec = typeof record.deadlineSec === "number" && Number.isFinite(record.deadlineSec) ? record.deadlineSec : null;
        return {
          type: "live-state",
          live: record.live === true,
          deadlineSec
        };
      }
      case "slip-updated":
        return { type: "slip-updated" };
      case "board-updated":
        return { type: "board-updated" };
      case "bye":
        return { type: "bye" };
      case "ping":
        return { type: "ping" };
      default:
        return null;
    }
  }
  function liveStatusText(status, label) {
    return status === "reconnecting" ? "Reconnecting\u2026" : label || "LIVE";
  }
  function shouldArmLiveIdleTimer(liveURL, hidden, idlePaused, serverLive) {
    return Boolean(liveURL) && !hidden && !idlePaused && !serverLive;
  }
  function kickoffWakeDelay(iso, now = Date.now()) {
    if (!iso) {
      return null;
    }
    const when = new Date(iso);
    if (Number.isNaN(when.getTime())) {
      return null;
    }
    const delay = when.getTime() + kickoffWakeDelayMs - now;
    if (delay <= 0 || delay > kickoffWakeWindowMs) {
      return null;
    }
    return delay;
  }
  var boardUpdateDebounceMs = 150;
  var liveIdleTimeoutMs = 3 * 60 * 1e3;
  var kickoffWakeWindowMs = 6 * 60 * 60 * 1e3;
  var kickoffWakeDelayMs = 2e3;
  var liveActivityEvents = ["pointerdown", "keydown", "scroll", "touchstart", "htmx:beforeRequest"];
  function initLiveStream(ctx2) {
    let liveURL = "";
    let liveSource = null;
    let boardUpdateTimer = null;
    let liveIdleTimer = null;
    let liveIdlePaused = false;
    let liveServerLive = false;
    let liveStatus = "connecting";
    let kickoffTimer = null;
    function renderLiveStatus() {
      const paused = liveStatus === "paused";
      for (const status of document.querySelectorAll("[data-live-status]")) {
        status.hidden = paused;
        status.classList.toggle("hidden", paused);
        if (!paused) {
          status.textContent = liveStatusText(liveStatus, status.getAttribute("data-live-label"));
          status.setAttribute("data-live-state", liveStatus);
        }
      }
      for (const button of document.querySelectorAll("[data-live-resume]")) {
        button.hidden = !paused;
        button.classList.toggle("hidden", !paused);
      }
    }
    function setLiveStatus(status) {
      liveStatus = status;
      renderLiveStatus();
    }
    function triggerBoardUpdated() {
      if (!window.htmx || !document.body) {
        return;
      }
      if (boardUpdateTimer !== null) clearTimeout(boardUpdateTimer);
      boardUpdateTimer = setTimeout(() => {
        boardUpdateTimer = null;
        emitClientEvent(document.body, "board-updated");
      }, boardUpdateDebounceMs);
    }
    function clearLiveIdleTimer() {
      if (liveIdleTimer !== null) clearTimeout(liveIdleTimer);
      liveIdleTimer = null;
    }
    function resetLiveIdleTimer() {
      clearLiveIdleTimer();
      if (!shouldArmLiveIdleTimer(liveURL, document.hidden, liveIdlePaused, liveServerLive)) {
        return;
      }
      liveIdleTimer = setTimeout(pauseLive, liveIdleTimeoutMs);
    }
    function clearKickoffTimer() {
      if (kickoffTimer !== null) clearTimeout(kickoffTimer);
      kickoffTimer = null;
    }
    function scheduleKickoffWake() {
      clearKickoffTimer();
      const root = document.querySelector("section[data-live-url]");
      const delay = kickoffWakeDelay(root ? root.getAttribute("data-next-kickoff") : null);
      if (delay === null) {
        return;
      }
      kickoffTimer = setTimeout(() => {
        kickoffTimer = null;
        if (!liveURL || document.hidden) {
          return;
        }
        closeLive();
        liveIdlePaused = false;
        openLive();
        refreshLive();
        resetLiveIdleTimer();
      }, delay);
    }
    function swapSlipShell(root, mode) {
      const htmx = window.htmx;
      if (!root || !htmx) {
        return;
      }
      root.setAttribute("data-live-mode", mode);
      if (mode === "true") {
        root.removeAttribute("data-next-kickoff");
        clearKickoffTimer();
      }
      htmx.ajax("GET", window.location.pathname + window.location.search, {
        target: "#slip-shell",
        select: "#slip-shell",
        swap: "outerHTML"
      });
    }
    let slipPanelMutationsInFlight = 0;
    let slipPanelSelfUpdatedUntil = 0;
    ctx2.bus.on(
      "htmx:beforeRequest",
      (event, detail) => {
        const verb = String(detail.requestConfig?.verb || "").toLowerCase();
        const target = detail.target;
        const elt = detail.elt;
        if (target && target.id === "slip-panel" && verb && verb !== "get") {
          slipPanelMutationsInFlight += 1;
          return;
        }
        if (elt && elt.id === "slip-panel" && verb === "get" && detail.requestConfig?.triggeringEvent?.type === "slip-updated" && (slipPanelMutationsInFlight > 0 || Date.now() < slipPanelSelfUpdatedUntil)) {
          event.preventDefault();
        }
      },
      { target: "body" }
    );
    ctx2.bus.on(
      "htmx:afterRequest",
      (_event, detail) => {
        const verb = String(detail.requestConfig?.verb || "").toLowerCase();
        const target = detail.target;
        if (target && target.id === "slip-panel" && verb && verb !== "get") {
          slipPanelMutationsInFlight = Math.max(0, slipPanelMutationsInFlight - 1);
          if (detail.successful) {
            slipPanelSelfUpdatedUntil = Date.now() + 1500;
          }
        }
      },
      { target: "body" }
    );
    function openLive() {
      if (!liveURL || document.hidden || liveSource) {
        return;
      }
      liveIdlePaused = false;
      setLiveStatus("connecting");
      liveSource = new EventSource(liveURL);
      liveSource.addEventListener("live-state", (event) => {
        const frame = parseLiveFrame("live-state", event.data || "{}");
        liveServerLive = frame?.type === "live-state" && frame.live;
        if (liveServerLive) {
          clearLiveIdleTimer();
        } else {
          resetLiveIdleTimer();
          scheduleKickoffWake();
        }
        const reconnected = liveStatus === "reconnecting";
        setLiveStatus("live");
        if (reconnected) {
          refreshLive();
        }
      });
      liveSource.addEventListener("slip-updated", () => {
        emitClientEvent(document.body, "slip-updated");
      });
      liveSource.addEventListener("board-updated", triggerBoardUpdated);
      liveSource.addEventListener("error", () => {
        setLiveStatus("reconnecting");
      });
      liveSource.addEventListener("bye", pauseLive);
    }
    function closeLive() {
      if (!liveSource) {
        return;
      }
      liveSource.close();
      liveSource = null;
    }
    function pauseLive() {
      clearLiveIdleTimer();
      closeLive();
      if (!liveURL) {
        return;
      }
      liveIdlePaused = !document.hidden;
      setLiveStatus("paused");
    }
    function refreshLive() {
      if (!liveURL || !window.htmx || !document.body) {
        return;
      }
      emitClientEvent(document.body, "slip-updated");
      triggerBoardUpdated();
    }
    function resumeLive() {
      if (!liveURL || document.hidden) {
        return;
      }
      liveIdlePaused = false;
      openLive();
      refreshLive();
      resetLiveIdleTimer();
    }
    function handleLiveActivity() {
      if (!liveURL || document.hidden) {
        return;
      }
      if (liveIdlePaused) {
        resumeLive();
        return;
      }
      resetLiveIdleTimer();
    }
    const liveRoot = document.querySelector("[data-live-url]");
    if (liveRoot) {
      liveURL = liveRoot.getAttribute("data-live-url") || "";
      if (liveURL) {
        openLive();
        resetLiveIdleTimer();
        for (const eventName of liveActivityEvents) {
          document.addEventListener(eventName, handleLiveActivity, { capture: true, passive: true });
        }
      }
    }
    scheduleKickoffWake();
    function refreshOnVisible() {
      if (document.hidden) {
        return;
      }
      for (const element of document.querySelectorAll("[data-refresh-on-visible]")) {
        emitClientEvent(element, "refresh-on-visible");
      }
    }
    function teardownLive() {
      if (boardUpdateTimer !== null) clearTimeout(boardUpdateTimer);
      boardUpdateTimer = null;
      clearLiveIdleTimer();
      liveIdlePaused = false;
      closeLive();
      if (liveURL) {
        setLiveStatus("paused");
      }
    }
    document.addEventListener("click", (event) => {
      const target = event.target instanceof Element ? event.target : null;
      if (target && target.closest("[data-live-resume]")) {
        resumeLive();
      }
    });
    document.addEventListener("visibilitychange", () => {
      if (document.hidden) {
        teardownLive();
        return;
      }
      resumeLive();
      refreshOnVisible();
    });
    window.addEventListener("focus", () => {
      resumeLive();
      refreshOnVisible();
    });
    window.addEventListener("pagehide", teardownLive);
    ctx2.bus.on("htmx:afterSwap", () => {
      renderLiveStatus();
      const livePageRoot = document.querySelector("section[data-live-mode]");
      const livePanel = document.getElementById("slip-panel");
      if (livePageRoot && livePanel) {
        const pageMode = livePageRoot.getAttribute("data-live-mode");
        const panelMode = livePanel.getAttribute("data-live-mode");
        if (pageMode !== null && panelMode !== null && pageMode !== panelMode) {
          swapSlipShell(livePageRoot, panelMode);
        }
      }
    });
    ctx2.bus.on("htmx:oobAfterSwap", () => {
      renderLiveStatus();
    });
  }

  // web/client/features/optimistic-picks.ts
  var optimisticLegFieldNames = ["game_id", "market_type", "team", "side", "player_name", "line"];
  var pickCellSelector = "button.ui-ticket-cell, button.ui-market-btn";
  var pickCellPickedSelector = "button.ui-ticket-cell--picked, button.ui-market-btn--picked";
  function createOptimisticPicksState() {
    return { pending: /* @__PURE__ */ new Map() };
  }
  function pickCellVariantClass(cell, variant) {
    const market = cell.classList.contains("ui-market-btn");
    if (variant === "picked") {
      return market ? "ui-market-btn--picked" : "ui-ticket-cell--picked";
    }
    if (variant === "good") {
      return market ? "ui-market-btn--good" : "ui-ticket-cell--good";
    }
    if (variant === "ripoff") {
      return market ? "ui-market-btn--ripoff" : "ui-ticket-cell--ripoff";
    }
    return market ? "ui-market-btn--fair" : "ui-ticket-cell--fair";
  }
  function pickFormAction(form) {
    if (!form || !form.matches("form")) {
      return null;
    }
    const hxPost = form.getAttribute("hx-post") || "";
    if (/^\/slips\/\d+\/legs$/.test(hxPost)) {
      return { kind: "pick", attr: "hx-post", url: hxPost };
    }
    const hxPut = form.getAttribute("hx-put") || "";
    if (/^\/legs\/\d+/.test(hxPut)) {
      return { kind: "switch", attr: "hx-put", url: hxPut };
    }
    const hxDelete = form.getAttribute("hx-delete") || "";
    if (/^\/legs\/\d+/.test(hxDelete)) {
      return { kind: "unpick", attr: "hx-delete", url: hxDelete };
    }
    return null;
  }
  function pickFormSignature(form, action) {
    const fields = optimisticLegFieldNames.map((name) => {
      const input = form.elements.namedItem(name);
      return input && "value" in input ? String(input.value) : "";
    }).join("|");
    return `${action.kind}:${action.url}:${fields}`;
  }
  function findMatchingPickForm(entry, doc = document) {
    for (const form of doc.querySelectorAll(`form[${entry.action.attr}]`)) {
      const action = pickFormAction(form);
      if (action && pickFormSignature(form, action) === entry.signature) {
        return form;
      }
    }
    return null;
  }
  function setOptimisticCellState(cell, picked, doc = document) {
    if (!cell) {
      return;
    }
    const cellEl = cell;
    if (cellEl.dataset.optimisticPrevClass === void 0) {
      cellEl.dataset.optimisticPrevClass = cellEl.className;
      cellEl.dataset.optimisticPrevPressed = cellEl.getAttribute("aria-pressed") ?? "";
    }
    const headerRow = cellEl.firstElementChild;
    if (picked) {
      cellEl.classList.remove(
        pickCellVariantClass(cell, "good"),
        pickCellVariantClass(cell, "fair"),
        pickCellVariantClass(cell, "ripoff")
      );
      cellEl.classList.add(pickCellVariantClass(cell, "picked"));
      cellEl.setAttribute("aria-pressed", "true");
      if (headerRow) {
        const hiddenCheck = headerRow.querySelector("[data-optimistic-hidden-check]");
        if (hiddenCheck) {
          hiddenCheck.hidden = false;
          hiddenCheck.removeAttribute("data-optimistic-hidden-check");
        } else if (!headerRow.querySelector("[data-optimistic-check]") && headerRow.children.length < 2) {
          const check = doc.createElement("span");
          check.className = "shrink-0 text-xs font-semibold";
          check.setAttribute("aria-hidden", "true");
          check.setAttribute("data-optimistic-check", "true");
          check.textContent = "\u2713";
          headerRow.appendChild(check);
        }
      }
    } else {
      cellEl.classList.remove(pickCellVariantClass(cell, "picked"));
      cellEl.classList.add(pickCellVariantClass(cell, "fair"));
      cellEl.setAttribute("aria-pressed", "false");
      if (headerRow && headerRow.children.length > 1) {
        const check = headerRow.lastElementChild;
        if (check) {
          check.hidden = true;
          check.setAttribute("data-optimistic-hidden-check", "true");
        }
      }
    }
    cellEl.setAttribute("aria-busy", "true");
    cellEl.disabled = true;
  }
  function revertOptimisticCellState(cell) {
    if (!cell || !cell.isConnected) {
      return;
    }
    const cellEl = cell;
    if (cellEl.dataset.optimisticPrevClass !== void 0) {
      cellEl.className = cellEl.dataset.optimisticPrevClass;
      delete cellEl.dataset.optimisticPrevClass;
    }
    if (cellEl.dataset.optimisticPrevPressed !== void 0) {
      if (cellEl.dataset.optimisticPrevPressed === "") {
        cell.removeAttribute("aria-pressed");
      } else {
        cellEl.setAttribute("aria-pressed", cellEl.dataset.optimisticPrevPressed);
      }
      delete cellEl.dataset.optimisticPrevPressed;
    }
    cell.removeAttribute("aria-busy");
    cellEl.disabled = false;
    for (const check of cellEl.querySelectorAll("[data-optimistic-check]")) {
      check.remove();
    }
    for (const check of cellEl.querySelectorAll("[data-optimistic-hidden-check]")) {
      check.hidden = false;
      check.removeAttribute("data-optimistic-hidden-check");
    }
  }
  function findSwitchSiblingCell(form, cell, putURL, doc = document) {
    const group = form.closest(".pick-line-group");
    if (group) {
      for (const candidate of group.querySelectorAll(pickCellPickedSelector)) {
        if (candidate !== cell) {
          return candidate;
        }
      }
    }
    const match = putURL.match(/^\/legs\/(\d+)/);
    if (match) {
      const deleteForm = doc.querySelector(`form[hx-delete^="/legs/${match[1]}"]`);
      const candidate = deleteForm ? deleteForm.querySelector(pickCellPickedSelector) : null;
      if (candidate && candidate !== cell) {
        return candidate;
      }
    }
    return null;
  }
  function applyOptimisticLegButton(button) {
    if (!button) {
      return null;
    }
    button.dataset.optimisticPrevText = button.textContent;
    button.dataset.optimisticPrevClass = button.className;
    if (button.textContent.trim() === "+ Add") {
      button.textContent = "\u2713 Added";
    }
    button.classList.add("opacity-75");
    button.setAttribute("aria-busy", "true");
    button.disabled = true;
    return button;
  }
  function revertOptimisticLegButton(button) {
    if (!button || !button.isConnected) {
      return;
    }
    if (button.dataset.optimisticPrevText !== void 0) {
      button.textContent = button.dataset.optimisticPrevText;
      delete button.dataset.optimisticPrevText;
    }
    if (button.dataset.optimisticPrevClass !== void 0) {
      button.className = button.dataset.optimisticPrevClass;
      delete button.dataset.optimisticPrevClass;
    }
    button.removeAttribute("aria-busy");
    button.disabled = false;
  }
  function beginOptimisticPick(state, event, detail) {
    const xhr = detail.xhr;
    const form = formForEvent(event);
    const action = pickFormAction(form);
    if (!xhr || !form || !action) {
      return;
    }
    const cell = form.querySelector(pickCellSelector);
    if (cell) {
      const picked = action.kind !== "unpick";
      setOptimisticCellState(cell, picked);
      const siblingCell = action.kind === "switch" ? findSwitchSiblingCell(form, cell, action.url) : null;
      if (siblingCell) {
        setOptimisticCellState(siblingCell, false);
      }
      state.pending.set(xhr, {
        action,
        signature: pickFormSignature(form, action),
        cell,
        siblingCell,
        isCell: true
      });
      return;
    }
    if (action.kind === "pick") {
      const button = form.querySelector('button[type="submit"]');
      if (button) {
        applyOptimisticLegButton(button);
        state.pending.set(xhr, {
          action,
          signature: pickFormSignature(form, action),
          button,
          isCell: false
        });
      }
    }
  }
  function settleOptimisticPick(state, detail) {
    const xhr = detail.xhr;
    if (!xhr || !state.pending.has(xhr)) {
      return;
    }
    const entry = state.pending.get(xhr);
    state.pending.delete(xhr);
    if (!entry) {
      return;
    }
    if (!detail.successful) {
      if (entry.isCell) {
        revertOptimisticCellState(entry.cell);
        revertOptimisticCellState(entry.siblingCell);
      } else {
        revertOptimisticLegButton(entry.button);
      }
    }
  }
  function reapplyOptimisticPicks(state) {
    if (state.pending.size === 0) {
      return;
    }
    for (const entry of state.pending.values()) {
      if (!entry.isCell || entry.cell && entry.cell.isConnected) {
        continue;
      }
      const form = findMatchingPickForm(entry);
      if (!form) {
        continue;
      }
      const cell = form.querySelector(pickCellSelector);
      if (!cell) {
        continue;
      }
      entry.cell = cell;
      setOptimisticCellState(cell, entry.action.kind !== "unpick");
      if (entry.action.kind === "switch") {
        entry.siblingCell = findSwitchSiblingCell(form, cell, entry.action.url);
        if (entry.siblingCell) {
          setOptimisticCellState(entry.siblingCell, false);
        }
      }
    }
  }
  function initOptimisticPicks(ctx2) {
    const state = createOptimisticPicksState();
    ctx2.bus.on("htmx:beforeRequest", (event, detail) => beginOptimisticPick(state, event, detail), {
      target: "body"
    });
    ctx2.bus.on("htmx:beforeSwap", (_event, detail) => {
      if (!detail || !detail.target || detail.target.isConnected || !detail.target.id) {
        return;
      }
      const liveTarget = document.getElementById(detail.target.id);
      if (liveTarget) {
        detail.target = liveTarget;
      }
    });
    ctx2.bus.on(
      "htmx:afterRequest",
      (_event, detail) => {
        settleOptimisticPick(state, detail);
      },
      { target: "body" }
    );
    ctx2.bus.on("htmx:afterSwap", () => {
      reapplyOptimisticPicks(state);
    });
  }

  // web/client/features/play-popovers.ts
  var playPopoverMargin = 12;
  function playPopoverShift(input) {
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
  var activePlayPopoverWrap = null;
  var activePlayPopoverPinned = false;
  function playPopoverParts(wrap) {
    if (!wrap) {
      return null;
    }
    const marker = wrap.querySelector("[data-play-marker]");
    const popover = wrap.querySelector("[data-play-popover]");
    if (!marker || !popover) {
      return null;
    }
    return { wrap, marker, popover };
  }
  function clampPlayPopover(wrap, popover) {
    popover.style.marginLeft = "";
    const rect = popover.getBoundingClientRect();
    if (!rect.width) {
      return;
    }
    const boundsEl = wrap.closest("[data-game-progress]") || wrap.closest("article, section");
    const boundsRect = boundsEl ? boundsEl.getBoundingClientRect() : null;
    const bounds = boundsRect && boundsRect.width >= rect.width ? { left: boundsRect.left, right: boundsRect.right, width: boundsRect.width } : null;
    const shift = playPopoverShift({
      rect: { left: rect.left, right: rect.right, width: rect.width },
      bounds,
      viewportWidth: window.innerWidth
    });
    if (shift !== 0) {
      popover.style.marginLeft = `${Math.round(shift)}px`;
    }
  }
  function closePlayPopover(wrap = activePlayPopoverWrap) {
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
  function openPlayPopover(wrap, { pinned = false } = {}) {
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
  function initPlayPopovers(ctx2) {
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
    ctx2.bus.on("htmx:beforeSwap", () => {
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

  // web/client/features/push.ts
  var pushPromptDismissKey = "pc_push_prompt_dismissed_until";
  var pushPromptDismissWindowMs = 7 * 24 * 60 * 60 * 1e3;
  var pushSyncedSessionKey = "pc_push_synced";
  function pushSupported(win = window, nav = navigator) {
    return win.isSecureContext && "serviceWorker" in nav && "Notification" in win && "PushManager" in win;
  }
  function pushIsIOS(nav = navigator) {
    return /iPad|iPhone|iPod/.test(nav.userAgent) || nav.platform === "MacIntel" && nav.maxTouchPoints > 1;
  }
  function pushIsStandalone(win = window) {
    return win.navigator.standalone === true || win.matchMedia("(display-mode: standalone)").matches;
  }
  function pushKeyBytes(value) {
    const padding = "=".repeat((4 - value.length % 4) % 4);
    const base64 = (value + padding).replace(/-/g, "+").replace(/_/g, "/");
    const raw = atob(base64);
    return Uint8Array.from(raw, (character) => character.charCodeAt(0));
  }
  async function pushFetch(method, path, payload) {
    const response = await fetch(path, {
      method,
      credentials: "same-origin",
      headers: { "HX-Request": "true", "Content-Type": "application/json" },
      body: payload === void 0 ? void 0 : JSON.stringify(payload)
    });
    const redirect = response.headers.get("HX-Redirect");
    if (redirect) {
      window.location.assign(redirect);
      throw new Error("redirected to sign-in");
    }
    if (!response.ok) {
      const message = (await response.text()).trim();
      throw new Error(message || "That didn't work.");
    }
    return response;
  }
  function errorMessage(error) {
    return error instanceof Error ? error.message : String(error);
  }
  function pushRedirected(error) {
    return String(error && typeof error === "object" && "message" in error ? error.message : void 0) === "redirected to sign-in";
  }
  function pushRegistration() {
    return Promise.race([
      navigator.serviceWorker.ready,
      new Promise((_, reject) => {
        setTimeout(() => reject(new Error("The service worker did not start.")), 5e3);
      })
    ]);
  }
  function bindPushCard(card) {
    const publicKey = card.dataset.publicKey || "";
    const stateText = card.querySelector("[data-push-state]");
    const installHint = card.querySelector("[data-push-install-hint]");
    const deniedHint = card.querySelector("[data-push-denied-hint]");
    const onButton = card.querySelector("[data-push-on]");
    const offButton = card.querySelector("[data-push-off]");
    const testButton = card.querySelector("[data-push-test]");
    const show = (element, visible) => {
      if (element) {
        element.hidden = !visible;
      }
    };
    const setState = (text) => {
      if (stateText) {
        stateText.textContent = text;
      }
    };
    const setBusy = (busy) => {
      for (const button of [onButton, offButton, testButton]) {
        if (button) {
          button.disabled = busy;
        }
      }
    };
    card.hidden = false;
    if (!pushSupported()) {
      const needsInstall = pushIsIOS() && !pushIsStandalone();
      setState(
        needsInstall ? "Install the app to turn on notifications." : "This browser doesn't support notifications."
      );
      show(installHint, needsInstall);
      show(deniedHint, false);
      show(onButton, false);
      show(offButton, false);
      show(testButton, false);
      return;
    }
    async function refresh() {
      try {
        const registration = await pushRegistration();
        const subscription = await registration.pushManager.getSubscription();
        const denied = Notification.permission === "denied";
        const on = subscription !== null;
        show(deniedHint, denied);
        show(installHint, false);
        show(onButton, !on && !denied);
        show(offButton, on);
        show(testButton, on);
        if (denied) {
          setState("Blocked for this device.");
        } else if (on) {
          setState("On for this device.");
        } else {
          setState("Off for this device.");
        }
      } catch {
        setState("Couldn't check this device. Reload and try again.");
        show(onButton, false);
        show(offButton, false);
        show(testButton, false);
      }
    }
    if (onButton) {
      onButton.addEventListener("click", async () => {
        setBusy(true);
        try {
          const permission = await Notification.requestPermission();
          if (permission !== "granted") {
            await refresh();
            return;
          }
          const registration = await pushRegistration();
          let subscription = await registration.pushManager.getSubscription();
          let created = false;
          if (!subscription) {
            subscription = await registration.pushManager.subscribe({
              userVisibleOnly: true,
              applicationServerKey: pushKeyBytes(publicKey)
            });
            created = true;
          }
          try {
            await pushFetch("POST", "/push/subscription", subscription.toJSON());
          } catch (error) {
            if (created) {
              await subscription.unsubscribe().catch(() => {
              });
            }
            throw error;
          }
          await refresh();
          showToast("Notifications are on for this device.", "success");
        } catch (error) {
          if (!pushRedirected(error)) {
            showToast(errorMessage(error));
          }
          await refresh();
        } finally {
          setBusy(false);
        }
      });
    }
    if (offButton) {
      offButton.addEventListener("click", async () => {
        setBusy(true);
        try {
          const registration = await pushRegistration();
          const subscription = await registration.pushManager.getSubscription();
          if (subscription) {
            const endpoint = subscription.endpoint;
            await subscription.unsubscribe();
            await pushFetch("DELETE", "/push/subscription", { endpoint });
          }
          await refresh();
          showToast("Notifications are off for this device.", "success");
        } catch (error) {
          if (!pushRedirected(error)) {
            showToast(errorMessage(error));
          }
          await refresh();
        } finally {
          setBusy(false);
        }
      });
    }
    if (testButton) {
      testButton.addEventListener("click", async () => {
        setBusy(true);
        try {
          await pushFetch("POST", "/push/test");
          showToast("Sent. Check this device.", "success");
        } catch (error) {
          if (!pushRedirected(error)) {
            showToast(errorMessage(error));
          }
        } finally {
          setBusy(false);
        }
      });
    }
    void refresh();
  }
  function bindLogoutForm(form, hooks) {
    form.addEventListener("submit", async (event) => {
      if (form.dataset.signingOut === "true") {
        return;
      }
      event.preventDefault();
      form.dataset.signingOut = "true";
      try {
        if (pushSupported()) {
          const registration = await navigator.serviceWorker.getRegistration();
          const subscription = registration ? await registration.pushManager.getSubscription() : null;
          if (subscription) {
            const endpoint = subscription.endpoint;
            await subscription.unsubscribe();
            await pushFetch("DELETE", "/push/subscription", { endpoint });
          }
        }
        removeSessionString(pushSyncedSessionKey);
      } catch {
      }
      hooks.flushEngagement();
      form.submit();
    });
  }
  function isPushPromptDismissed(now = Date.now(), storage) {
    const raw = readLocalString(pushPromptDismissKey, null, storage);
    if (!raw) {
      return false;
    }
    const until = Number(raw);
    return Number.isFinite(until) && now < until;
  }
  function dismissPushPrompt(now = Date.now(), storage) {
    writeLocalString(pushPromptDismissKey, String(now + pushPromptDismissWindowMs), storage);
  }
  async function resyncPushSubscription(subscription) {
    if (readSessionString(pushSyncedSessionKey, null) !== "1") {
      try {
        await pushFetch("POST", "/push/subscription", subscription.toJSON());
        writeSessionString(pushSyncedSessionKey, "1");
      } catch {
      }
    }
  }
  function bindPushPrompt(prompt) {
    const publicKey = prompt.dataset.publicKey || "";
    const copy = prompt.querySelector("[data-push-prompt-copy]");
    const iosHint = prompt.querySelector("[data-push-prompt-ios]");
    const onButton = prompt.querySelector("[data-push-prompt-on]");
    const dismissButton = prompt.querySelector("[data-push-prompt-dismiss]");
    const setBusy = (busy) => {
      for (const button of [onButton, dismissButton]) {
        if (button) {
          button.disabled = busy;
        }
      }
    };
    if (dismissButton) {
      dismissButton.addEventListener("click", () => {
        dismissPushPrompt();
        prompt.hidden = true;
      });
    }
    if (onButton) {
      onButton.addEventListener("click", async () => {
        setBusy(true);
        try {
          const permission = await Notification.requestPermission();
          if (permission !== "granted") {
            prompt.hidden = true;
            return;
          }
          const registration = await pushRegistration();
          let subscription = await registration.pushManager.getSubscription();
          let created = false;
          if (!subscription) {
            subscription = await registration.pushManager.subscribe({
              userVisibleOnly: true,
              applicationServerKey: pushKeyBytes(publicKey)
            });
            created = true;
          }
          try {
            await pushFetch("POST", "/push/subscription", subscription.toJSON());
          } catch (error) {
            if (created) {
              await subscription.unsubscribe().catch(() => {
              });
            }
            throw error;
          }
          writeSessionString(pushSyncedSessionKey, "1");
          prompt.hidden = true;
          showToast("Notifications are on for this device.", "success");
        } catch (error) {
          if (!pushRedirected(error)) {
            showToast(errorMessage(error));
          }
        } finally {
          setBusy(false);
        }
      });
    }
    async function refreshPrompt() {
      const suppressPrompt = Boolean(document.querySelector("[data-push-card]") || isPushPromptDismissed());
      if (!publicKey) {
        prompt.hidden = true;
        return;
      }
      if (!pushSupported()) {
        if (!suppressPrompt && pushIsIOS() && !pushIsStandalone()) {
          if (copy) {
            copy.hidden = true;
          }
          if (iosHint) {
            iosHint.hidden = false;
          }
          if (onButton) {
            onButton.hidden = true;
          }
          prompt.hidden = false;
        } else {
          prompt.hidden = true;
        }
        return;
      }
      if (Notification.permission === "denied") {
        prompt.hidden = true;
        return;
      }
      try {
        const registration = await pushRegistration();
        const subscription = await registration.pushManager.getSubscription();
        if (subscription && Notification.permission === "granted") {
          prompt.hidden = true;
          await resyncPushSubscription(subscription);
          return;
        }
        if (suppressPrompt || subscription) {
          prompt.hidden = true;
          return;
        }
        if (copy) {
          copy.hidden = false;
        }
        if (iosHint) {
          iosHint.hidden = true;
        }
        if (onButton) {
          onButton.hidden = false;
        }
        prompt.hidden = false;
      } catch {
        prompt.hidden = true;
      }
    }
    prompt._refreshPushPrompt = refreshPrompt;
  }
  function initPushPrompt() {
    const prompt = document.querySelector("[data-push-prompt]");
    if (!prompt) {
      return;
    }
    if (prompt.dataset.pushReady !== "true") {
      prompt.dataset.pushReady = "true";
      bindPushPrompt(prompt);
    }
    if (typeof prompt._refreshPushPrompt === "function") {
      void prompt._refreshPushPrompt();
    }
  }
  function initPush(root, hooks) {
    if (!root) {
      return;
    }
    const cards = [];
    if (root instanceof Element && root.matches("[data-push-card]")) {
      cards.push(root);
    }
    if (root.querySelectorAll) {
      cards.push(...root.querySelectorAll("[data-push-card]"));
    }
    for (const card of cards) {
      if (card.dataset.pushReady === "true") {
        continue;
      }
      card.dataset.pushReady = "true";
      bindPushCard(card);
    }
    initPushPrompt();
    const forms = [];
    if (root instanceof Element && root.matches("[data-logout-form]")) {
      forms.push(root);
    }
    if (root.querySelectorAll) {
      forms.push(...root.querySelectorAll("[data-logout-form]"));
    }
    for (const form of forms) {
      if (form.dataset.pushReady === "true") {
        continue;
      }
      form.dataset.pushReady = "true";
      bindLogoutForm(form, hooks);
    }
  }
  function initPushFeature(ctx2, hooks, doc = document) {
    if (doc.readyState === "loading") {
      doc.addEventListener("DOMContentLoaded", () => initPush(doc, hooks));
    } else {
      initPush(doc, hooks);
    }
    ctx2.bus.on("htmx:afterSwap", (_event, detail) => {
      initPush(detail.target || doc, hooks);
    });
  }

  // web/client/features/record.ts
  function initRecord(ctx2) {
    function recordLazySection(event) {
      const source = event.detail && event.detail.elt;
      return source && source.closest ? source.closest("[data-record-lazy]") : null;
    }
    function showRecordSectionRetry(event) {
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
    function resetRecordSectionRetry(event) {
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
    ctx2.bus.on("htmx:beforeRequest", (event) => resetRecordSectionRetry(event), { target: "body" });
    ctx2.bus.on("htmx:responseError", (event) => showRecordSectionRetry(event), { target: "body" });
    ctx2.bus.on("htmx:sendError", (event) => showRecordSectionRetry(event), { target: "body" });
    ctx2.bus.on("htmx:timeout", (event) => showRecordSectionRetry(event), { target: "body" });
    function loadOnceTarget(event) {
      const source = event.detail && event.detail.elt;
      return source && source.hasAttribute && source.hasAttribute("data-load-once") ? source : null;
    }
    ctx2.bus.on(
      "htmx:beforeRequest",
      (event) => {
        const target = loadOnceTarget(event);
        if (target && target.dataset.loaded === "1") {
          event.preventDefault();
        }
      },
      { target: "body" }
    );
    ctx2.bus.on(
      "htmx:afterRequest",
      (event, detail) => {
        const target = loadOnceTarget(event);
        if (target && detail.successful) {
          target.dataset.loaded = "1";
        }
      },
      { target: "body" }
    );
    function resetFailedDisclosure(event) {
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
        const drawer = row ? row.querySelector("[data-bet-preview-drawer]") : null;
        if (drawer) {
          drawer.hidden = true;
        }
      }
    }
    ctx2.bus.on("htmx:responseError", (event) => resetFailedDisclosure(event), { target: "body" });
    ctx2.bus.on("htmx:sendError", (event) => resetFailedDisclosure(event), { target: "body" });
    ctx2.bus.on("htmx:timeout", (event) => resetFailedDisclosure(event), { target: "body" });
  }

  // web/client/features/sandbox-phone.ts
  function sandboxInPhoneFrame(win = window) {
    try {
      return win.self !== win.top;
    } catch {
      return true;
    }
  }
  function syncSandboxPhoneToggles(doc = document, win = window) {
    const inFrame = sandboxInPhoneFrame(win);
    doc.querySelectorAll("[data-sandbox-phone-toggle]").forEach((toggle) => {
      const label = toggle.querySelector("[data-sandbox-phone-toggle-label]");
      if (label) {
        label.textContent = inFrame ? "Web view" : "Phone view";
      }
    });
  }
  function handleSandboxPhoneToggle(event, win = window) {
    event.preventDefault();
    const path = win.location.pathname + win.location.search;
    if (sandboxInPhoneFrame(win)) {
      try {
        win.top?.location.assign(path);
        return;
      } catch {
      }
      win.open(path, "_top");
      return;
    }
    win.location.assign("/dev/sandbox/phone?to=" + encodeURIComponent(path));
  }
  function initSandboxPhone(ctx2, doc = document, win = window) {
    doc.addEventListener("click", (event) => {
      const toggle = event.target instanceof Element ? event.target.closest("[data-sandbox-phone-toggle]") : null;
      if (toggle) {
        handleSandboxPhoneToggle(event, win);
      }
    });
    ctx2.bus.on("htmx:afterSwap", () => syncSandboxPhoneToggles(doc, win));
    syncSandboxPhoneToggles(doc, win);
  }

  // web/client/features/scroll-state.ts
  function createScrollState() {
    return {
      panes: /* @__PURE__ */ new Map(),
      windowScroll: null,
      detailGame: null,
      detailOpenKeys: /* @__PURE__ */ new Set()
    };
  }
  function snapshotScrollState(state, target, doc = document, win = window) {
    state.panes = /* @__PURE__ */ new Map();
    for (const pane of doc.querySelectorAll("[data-keep-scroll]")) {
      if (pane.id) {
        state.panes.set(pane.id, {
          top: pane.scrollTop,
          game: pane.getAttribute("data-game") || ""
        });
      }
    }
    if (target && (target.id === "pick-slate" || target.id === "pick-detail")) {
      state.windowScroll = { x: win.scrollX, y: win.scrollY };
    } else {
      state.windowScroll = null;
    }
  }
  function restoreScrollState(state, target, doc = document, win = window) {
    for (const pane of doc.querySelectorAll("[data-keep-scroll]")) {
      const saved = pane.id ? state.panes.get(pane.id) : null;
      if (!saved) {
        continue;
      }
      if (pane.id === "pick-detail") {
        const gameID = pane.getAttribute("data-game") || "";
        if (gameID === "" || gameID !== saved.game) {
          continue;
        }
      }
      pane.scrollTop = saved.top;
    }
    state.panes.clear();
    if (state.windowScroll !== null && target && (target.id === "pick-slate" || target.id === "pick-detail")) {
      win.scrollTo(state.windowScroll.x, state.windowScroll.y);
    }
    state.windowScroll = null;
  }
  function snapshotPickDetailOpenState(state, target, doc = document) {
    const detail = doc.getElementById("pick-detail");
    if (!detail || !target || target.id !== "pick-detail" && !target.contains(detail)) {
      state.detailGame = null;
      state.detailOpenKeys = /* @__PURE__ */ new Set();
      return;
    }
    state.detailGame = detail.getAttribute("data-game") || "";
    state.detailOpenKeys = new Set(
      Array.from(detail.querySelectorAll("details[data-keep-open][open]")).map((section) => section.getAttribute("data-keep-open")).filter((key) => Boolean(key))
    );
  }
  function restorePickDetailOpenState(state, doc = document) {
    const detail = doc.getElementById("pick-detail");
    if (detail && state.detailOpenKeys.size > 0) {
      const gameID = detail.getAttribute("data-game") || "";
      if (gameID !== "" && gameID === state.detailGame) {
        for (const section of detail.querySelectorAll("details[data-keep-open]")) {
          const key = section.getAttribute("data-keep-open");
          if (key && state.detailOpenKeys.has(key)) {
            section.setAttribute("open", "");
          }
        }
      }
    }
    state.detailGame = null;
    state.detailOpenKeys = /* @__PURE__ */ new Set();
  }
  function initScrollState(ctx2) {
    const state = createScrollState();
    ctx2.bus.on("htmx:beforeSwap", (_event, detail) => {
      const target = detail.target || null;
      snapshotScrollState(state, target);
      snapshotPickDetailOpenState(state, target);
    });
    ctx2.bus.on("htmx:afterSwap", (_event, detail) => {
      const target = detail.target || null;
      restoreScrollState(state, target);
      restorePickDetailOpenState(state);
    });
  }

  // web/client/core/modal.ts
  var modalReturnFocus = /* @__PURE__ */ new WeakMap();
  var modalFallbackSelectors = /* @__PURE__ */ new WeakMap();
  var modalRequestTriggers = /* @__PURE__ */ new WeakMap();
  function modalTriggerFallbackSelector(trigger) {
    if (!(trigger instanceof Element)) {
      return "";
    }
    const explicit = trigger.getAttribute("data-modal-return") || "";
    if (explicit) {
      return explicit;
    }
    if (trigger.id) {
      return `#${escapeAttrValue(trigger.id)}`;
    }
    for (const attr of ["hx-get", "hx-post", "hx-put", "hx-delete"]) {
      const value = trigger.getAttribute(attr);
      if (value) {
        return `${trigger.tagName.toLowerCase()}[${attr}="${escapeAttrValue(value)}"]`;
      }
    }
    const track = trigger.getAttribute("data-track") || "";
    if (track) {
      return `[data-track="${escapeAttrValue(track)}"]`;
    }
    return "";
  }
  function modalFocusTarget(dialog) {
    if (!dialog) {
      return null;
    }
    const preferred = dialog.querySelector("[data-modal-focus]");
    if (preferred && !preferred.disabled) {
      return preferred;
    }
    const autofocus = dialog.querySelector("[autofocus]");
    if (autofocus && !autofocus.disabled) {
      return autofocus;
    }
    const fields = dialog.querySelectorAll(
      'input:not([type="hidden"]):not([disabled]), select:not([disabled]), textarea:not([disabled])'
    );
    for (const field of fields) {
      if (field.classList.contains("sr-only") || field.closest(".hidden, [hidden]")) {
        continue;
      }
      return field;
    }
    const heading = dialog.querySelector('h1, h2, [role="heading"]');
    if (heading) {
      if (!heading.hasAttribute("tabindex")) {
        heading.setAttribute("tabindex", "-1");
      }
      return heading;
    }
    return null;
  }
  function restoreModalFocus(dialog) {
    if (!dialog) {
      return;
    }
    const direct = modalReturnFocus.get(dialog);
    const fallbackSelector = modalFallbackSelectors.get(dialog) || dialog.dataset.modalFallbackSelector || "";
    modalReturnFocus.delete(dialog);
    modalFallbackSelectors.delete(dialog);
    delete dialog.dataset.modalFallbackSelector;
    const candidates = [];
    if (direct && direct.isConnected && !direct.disabled) {
      candidates.push(direct);
    }
    if (fallbackSelector) {
      try {
        const fallback = document.querySelector(fallbackSelector);
        if (fallback && fallback !== direct && fallback.isConnected && !fallback.disabled) {
          candidates.push(fallback);
        }
      } catch {
      }
    }
    for (const target of candidates) {
      if (typeof target.focus !== "function") {
        continue;
      }
      target.focus({ preventScroll: true });
      if (document.activeElement === target) {
        return;
      }
    }
  }
  function wireModalSheetClose(dialog) {
    if (dialog.dataset.modalSheetWired === "true") {
      return;
    }
    dialog.dataset.modalSheetWired = "true";
    dialog.addEventListener("close", () => restoreModalFocus(dialog));
  }
  function openModalSheet(dialog, trigger) {
    if (!dialog) {
      return;
    }
    const dialogEl = dialog;
    if (typeof dialogEl.showModal !== "function") {
      return;
    }
    wireModalSheetClose(dialog);
    if (!dialogEl.open) {
      let opener = trigger instanceof Element ? trigger : null;
      if (!opener && document.activeElement instanceof Element) {
        const active = document.activeElement;
        if (active !== document.body && !dialog.contains(active)) {
          opener = active;
        }
      }
      if (opener) {
        modalReturnFocus.set(dialog, opener);
        const selector = modalTriggerFallbackSelector(opener);
        if (selector) {
          modalFallbackSelectors.set(dialog, selector);
          dialog.dataset.modalFallbackSelector = selector;
        }
      }
      dialogEl.showModal();
    }
    const focusTarget = modalFocusTarget(dialog);
    if (focusTarget && typeof focusTarget.focus === "function") {
      focusTarget.focus({ preventScroll: true });
      if (document.activeElement !== focusTarget) {
        const heading = dialog.querySelector('h1, h2, [role="heading"]');
        if (heading && heading !== focusTarget && typeof heading.focus === "function") {
          if (!heading.hasAttribute("tabindex")) {
            heading.setAttribute("tabindex", "-1");
          }
          heading.focus({ preventScroll: true });
        }
      }
    }
  }
  function closeModalSheet(dialog) {
    if (dialog && dialog.open) {
      dialog.close();
    }
  }
  var sheetCloseCleanups = /* @__PURE__ */ new WeakMap();
  var sheetCloseFallbackMs = 220;
  function clearSheetBodyAfterClose(dialog, clearBody) {
    if (!dialog || typeof clearBody !== "function") {
      return;
    }
    const sheet = dialog;
    const clear = clearBody;
    sheet.addEventListener("close", () => {
      const cancelPrior = sheetCloseCleanups.get(sheet);
      if (cancelPrior) {
        cancelPrior();
      }
      let settled = false;
      let timer = null;
      function stopWaiting() {
        if (settled) {
          return;
        }
        settled = true;
        sheet.removeEventListener("transitionend", onTransitionEnd);
        if (timer !== null) {
          clearTimeout(timer);
        }
      }
      function finish() {
        if (settled) {
          return;
        }
        stopWaiting();
        if (sheetCloseCleanups.get(sheet) === stopWaiting) {
          sheetCloseCleanups.delete(sheet);
        }
        if (!sheet.open) {
          clear();
        }
      }
      function onTransitionEnd(event) {
        if (event.target === sheet) {
          finish();
        }
      }
      sheet.addEventListener("transitionend", onTransitionEnd);
      timer = setTimeout(finish, sheetCloseFallbackMs);
      sheetCloseCleanups.set(sheet, stopWaiting);
    });
  }
  function rememberModalRequestTrigger(event, detail = htmxEventDetail(event)) {
    const xhr = detail.xhr;
    const elt = detail.elt instanceof Element ? detail.elt : null;
    if (xhr && typeof xhr === "object" && elt) {
      modalRequestTriggers.set(xhr, elt);
    }
  }
  function modalRequestTrigger(event) {
    const detail = htmxEventDetail(event);
    const xhr = detail.xhr;
    if (xhr && typeof xhr === "object" && modalRequestTriggers.has(xhr)) {
      return modalRequestTriggers.get(xhr) ?? null;
    }
    return detail.elt instanceof Element ? detail.elt : null;
  }

  // web/client/features/search.ts
  var universalSearchDialog = null;
  var universalSearchTrigger = null;
  var universalSearchInput = null;
  var universalSearchResults = null;
  var universalSearchBoostParams = ["bb", "bp", "bt", "bl", "bo", "blo", "bg"];
  var activeSearchOption = null;
  function anyOtherDialogOpen(dialog) {
    for (const openDialog of document.querySelectorAll("dialog[open]")) {
      if (openDialog !== dialog) {
        return true;
      }
    }
    return false;
  }
  function searchOptionElements(dialog) {
    if (!dialog) {
      return [];
    }
    return Array.from(dialog.querySelectorAll("[data-search-option]")).filter(
      (option) => option instanceof HTMLElement && !option.disabled && !option.closest(".hidden, [hidden]") && option.getAttribute("aria-disabled") !== "true"
    );
  }
  function setActiveSearchOption(dialog, option) {
    for (const candidate of searchOptionElements(dialog)) {
      const active = candidate === option;
      candidate.classList.toggle("bg-surface-2", active);
      if (active) {
        candidate.setAttribute("data-search-active", "true");
        candidate.scrollIntoView({ block: "nearest" });
      } else {
        candidate.removeAttribute("data-search-active");
      }
    }
    activeSearchOption = option || null;
  }
  function modalTriggerOutsideSearch(trigger) {
    if (universalSearchDialog && trigger instanceof Node && universalSearchDialog.contains(trigger)) {
      return universalSearchTrigger || trigger;
    }
    return trigger;
  }
  function universalSearchURLWithLiveBoost(rawURL) {
    if (!rawURL) {
      return rawURL;
    }
    const pickState = document.getElementById("pick-state");
    if (!pickState) {
      return rawURL;
    }
    const origin = window.location && window.location.origin ? window.location.origin : "http://localhost";
    let parsed;
    try {
      parsed = new URL(rawURL, origin);
    } catch {
      return rawURL;
    }
    const liveBoost = {};
    for (const param of universalSearchBoostParams) {
      const field = pickState.querySelector(`input[name="${param}"]`);
      const value = field && typeof field.value === "string" ? field.value.trim() : "";
      if (value) {
        liveBoost[param] = value;
        parsed.searchParams.set(param, value);
      } else {
        parsed.searchParams.delete(param);
      }
    }
    const from = parsed.searchParams.get("from");
    if (from) {
      try {
        const fromURL = new URL(from, origin);
        for (const param of universalSearchBoostParams) {
          fromURL.searchParams.delete(param);
        }
        for (const param of universalSearchBoostParams) {
          if (liveBoost[param]) {
            fromURL.searchParams.append(param, liveBoost[param]);
          }
        }
        parsed.searchParams.set("from", fromURL.pathname + fromURL.search);
      } catch {
      }
    }
    return parsed.pathname + parsed.search;
  }
  function openUniversalSearch(trigger) {
    if (!universalSearchDialog) {
      return;
    }
    if (universalSearchDialog.open) {
      if (universalSearchInput) {
        universalSearchInput.focus({ preventScroll: true });
      }
      return;
    }
    openModalSheet(universalSearchDialog, trigger || universalSearchTrigger);
    if (universalSearchInput) {
      universalSearchInput.value = "";
      if (universalSearchResults) {
        const baseURL = universalSearchInput.getAttribute("hx-get") || universalSearchResults.getAttribute("data-search-results-url") || "";
        const boostURL = universalSearchURLWithLiveBoost(baseURL);
        if (boostURL) {
          universalSearchResults.setAttribute("data-search-results-url", boostURL);
        }
      }
    }
    setActiveSearchOption(universalSearchDialog, null);
    if (window.htmx && document.body) {
      window.htmx.trigger(document.body, "search-open");
    }
  }
  function closeUniversalSearch() {
    if (!universalSearchDialog) {
      return;
    }
    setActiveSearchOption(universalSearchDialog, null);
    closeModalSheet(universalSearchDialog);
  }
  function isEditableShortcutTarget(target) {
    if (!(target instanceof Element)) {
      return false;
    }
    return Boolean(target.closest("input, textarea, select, [contenteditable]"));
  }
  function initSearch(ctx2, showToast2) {
    universalSearchDialog = document.getElementById("universal-search-dialog");
    universalSearchTrigger = document.getElementById("universal-search-trigger");
    universalSearchInput = document.getElementById("universal-search-q");
    universalSearchResults = document.getElementById("universal-search-results");
    activeSearchOption = null;
    if (universalSearchDialog) {
      universalSearchDialog.addEventListener("click", (event) => {
        if (event.target === universalSearchDialog) {
          closeUniversalSearch();
        }
      });
      universalSearchDialog.addEventListener("cancel", (event) => {
        event.preventDefault();
        closeUniversalSearch();
      });
      universalSearchDialog.addEventListener("focusin", (event) => {
        if (!(event.target instanceof Element)) {
          return;
        }
        const option = event.target.closest("[data-search-option]");
        if (option && universalSearchDialog && universalSearchDialog.contains(option)) {
          setActiveSearchOption(universalSearchDialog, option);
        }
      });
      document.body.addEventListener("search-leg-added", () => {
        closeUniversalSearch();
        showToast2("Added to your slip.", "success");
      });
      ctx2.bus.on("htmx:afterSwap", (event) => {
        const root = swappedRoot(event);
        if (root instanceof Element && root.id === "universal-search-results") {
          setActiveSearchOption(universalSearchDialog, null);
        }
      });
    }
    if (universalSearchTrigger && universalSearchDialog) {
      universalSearchTrigger.addEventListener("click", () => openUniversalSearch(universalSearchTrigger));
    }
    if (universalSearchInput) {
      universalSearchInput.addEventListener("htmx:configRequest", (event) => {
        if (!event.detail) {
          return;
        }
        const boostURL = universalSearchURLWithLiveBoost(event.detail.path || "");
        if (boostURL) {
          event.detail.path = boostURL;
          if (universalSearchResults) {
            universalSearchResults.setAttribute("data-search-results-url", boostURL);
          }
        }
      });
      universalSearchInput.addEventListener("input", () => {
        setActiveSearchOption(universalSearchDialog, null);
      });
    }
    document.addEventListener("click", (event) => {
      const target = event.target instanceof Element ? event.target : null;
      if (!target) {
        return;
      }
      if (target.closest("[data-close-search-dialog]")) {
        closeUniversalSearch();
        return;
      }
      if (target.closest("[data-close-search-on-add]")) {
        closeUniversalSearch();
        return;
      }
    });
    document.addEventListener("keydown", (event) => {
      if (!universalSearchDialog) {
        return;
      }
      const shortcut = (event.metaKey || event.ctrlKey) && !event.altKey && event.key.toLowerCase() === "k";
      if (!universalSearchDialog.open) {
        if (anyOtherDialogOpen(universalSearchDialog)) {
          return;
        }
        if (shortcut) {
          event.preventDefault();
          openUniversalSearch(universalSearchTrigger);
          return;
        }
        if (event.key === "/" && !event.metaKey && !event.ctrlKey && !event.altKey && !isEditableShortcutTarget(event.target)) {
          event.preventDefault();
          openUniversalSearch(universalSearchTrigger);
        }
        return;
      }
      if (shortcut) {
        event.preventDefault();
        if (universalSearchInput) {
          universalSearchInput.focus({ preventScroll: true });
        }
        return;
      }
      if (event.key === "Escape") {
        event.preventDefault();
        closeUniversalSearch();
        return;
      }
      const options = searchOptionElements(universalSearchDialog);
      const focusedOption = event.target instanceof Element ? event.target.closest("[data-search-option]") : null;
      const onSearchInput = event.target === universalSearchInput;
      const onSearchOption = focusedOption !== null && options.includes(focusedOption);
      if ((event.key === "ArrowDown" || event.key === "ArrowUp") && (onSearchInput || onSearchOption)) {
        if (options.length === 0) {
          return;
        }
        event.preventDefault();
        const current = activeSearchOption ? options.indexOf(activeSearchOption) : -1;
        let next;
        if (event.key === "ArrowDown") {
          next = current >= 0 ? (current + 1) % options.length : 0;
        } else {
          next = current >= 0 ? (current - 1 + options.length) % options.length : options.length - 1;
        }
        setActiveSearchOption(universalSearchDialog, options[next]);
        options[next].focus({ preventScroll: true });
        return;
      }
      if (onSearchInput && event.key === "Enter" && activeSearchOption && activeSearchOption.isConnected && options.includes(activeSearchOption)) {
        event.preventDefault();
        activeSearchOption.click();
      }
    });
  }

  // web/client/features/service-worker.ts
  function initServiceWorker(win = window) {
    if ("serviceWorker" in win.navigator) {
      win.addEventListener("load", () => {
        win.navigator.serviceWorker.register("/sw.js").catch(() => {
        });
      });
    }
  }

  // web/client/features/share.ts
  var shareHooks = null;
  function resolveShareFeedback(button, doc = document) {
    const selector = button?.getAttribute("data-share-feedback");
    if (selector) {
      return doc.querySelector(selector);
    }
    return doc.getElementById("slip-share-feedback") || doc.getElementById("slip-share-dialog")?.querySelector("[data-share-feedback]") || null;
  }
  function setShareFeedback(message, feedbackElement, doc = document) {
    const dialog = doc.getElementById("slip-share-dialog");
    const feedback = feedbackElement || doc.getElementById("slip-share-feedback") || dialog?.querySelector("[data-share-feedback]");
    if (!feedback) {
      return;
    }
    feedback.textContent = message || "";
    feedback.classList.toggle("hidden", !message);
  }
  function openShareSheet(trigger, hooks = shareHooks, doc = document) {
    const dialog = doc.getElementById("slip-share-dialog");
    if (!dialog) {
      return;
    }
    const title = trigger.getAttribute("data-share-title") || "";
    if (title) {
      dialog.dataset.shareTitle = title;
    }
    setShareFeedback("", void 0, doc);
    openModalSheet(dialog, trigger);
    void hooks?.loadHtml2Canvas();
  }
  function closeShareSheet(doc = document) {
    closeModalSheet(doc.getElementById("slip-share-dialog"));
  }
  function resolveShareURL(button, doc = document, origin = window.location.origin) {
    const dialog = doc.getElementById("slip-share-dialog");
    const raw = button?.getAttribute("data-share-url") || dialog?.getAttribute("data-share-url") || "";
    if (!raw) {
      return "";
    }
    return new URL(raw, origin).href;
  }
  function resolveShareTarget(button, doc = document) {
    const targetSelector = button?.getAttribute("data-share-target");
    return targetSelector ? doc.querySelector(targetSelector) : doc.getElementById("slip-share-card");
  }
  function resolveShareFilename(button) {
    return button?.getAttribute("data-share-filename") || "slip.png";
  }
  function resolveShareTitle(button, doc = document) {
    const dialog = doc.getElementById("slip-share-dialog");
    return button?.getAttribute("data-share-title") || dialog?.dataset.shareTitle || "Sunday Parlay Club";
  }
  async function shareSlipLink(button, hooks = shareHooks, doc = document) {
    const url = resolveShareURL(button, doc);
    if (!url || !hooks) {
      return;
    }
    const title = resolveShareTitle(button, doc);
    if (typeof navigator.share === "function") {
      try {
        await navigator.share({ title, url });
        setShareFeedback("Shared link.", void 0, doc);
        return;
      } catch (err) {
        if (err instanceof Error && err.name === "AbortError") {
          return;
        }
      }
    }
    if (await hooks.copyText(url)) {
      hooks.sayCopied(button, "Link copied");
      setShareFeedback("Link copied to clipboard.", void 0, doc);
      return;
    }
    setShareFeedback("Could not copy link.", void 0, doc);
  }
  function downloadBlob(blob, filename, doc = document) {
    const objectURL = URL.createObjectURL(blob);
    const link = doc.createElement("a");
    link.href = objectURL;
    link.download = filename;
    doc.body.append(link);
    link.click();
    link.remove();
    setTimeout(() => URL.revokeObjectURL(objectURL), 1e3);
  }
  async function shareSlipCardImage(button, hooks = shareHooks, doc = document) {
    const card = resolveShareTarget(button, doc);
    if (!card || button.disabled || !hooks) {
      return;
    }
    const feedback = resolveShareFeedback(button, doc);
    button.disabled = true;
    setShareFeedback("Rendering card\u2026", feedback, doc);
    try {
      const capture = await hooks.loadHtml2Canvas();
      if (typeof capture !== "function") {
        setShareFeedback("Screenshot tool unavailable. Copy the link instead.", feedback, doc);
        return;
      }
      const backgroundColor = getComputedStyle(card).backgroundColor || null;
      const canvas = await capture(card, {
        useCORS: true,
        logging: false,
        scale: 2,
        backgroundColor,
        onclone: hideClosedDetailsInClone
      });
      const blob = await new Promise((resolve) => canvas.toBlob(resolve, "image/png"));
      if (!blob) {
        setShareFeedback("Could not render card image.", feedback, doc);
        return;
      }
      const filename = resolveShareFilename(button);
      const title = resolveShareTitle(button, doc);
      const url = resolveShareURL(button, doc);
      if (typeof File === "function" && typeof navigator.canShare === "function" && typeof navigator.share === "function") {
        const file = new File([blob], filename, { type: "image/png" });
        const richPayload = url ? { files: [file], title, url } : { files: [file], title };
        const payload = navigator.canShare(richPayload) ? richPayload : navigator.canShare({ files: [file] }) ? { files: [file] } : null;
        if (payload) {
          try {
            await navigator.share(payload);
            setShareFeedback("Shared card image.", feedback, doc);
            return;
          } catch (err) {
            if (err instanceof Error && err.name === "AbortError") {
              setShareFeedback("", feedback, doc);
              return;
            }
          }
        }
      }
      downloadBlob(blob, filename);
      setShareFeedback("Downloaded card PNG.", feedback, doc);
    } catch {
      setShareFeedback("Could not render card image.", feedback, doc);
    } finally {
      button.disabled = false;
    }
  }
  function handleShareClick(target, doc = document) {
    const shareOpenButton = target.closest("[data-share-open]");
    if (shareOpenButton) {
      openShareSheet(shareOpenButton, shareHooks, doc);
      return true;
    }
    if (target.closest("[data-close-share-sheet]")) {
      closeShareSheet(doc);
      return true;
    }
    const shareCopyButton = target.closest("[data-share-copy-link]");
    if (shareCopyButton) {
      void shareSlipLink(shareCopyButton, shareHooks, doc);
      return true;
    }
    const shareImageButton = target.closest("[data-share-card-image]");
    if (shareImageButton) {
      void shareSlipCardImage(shareImageButton, shareHooks, doc);
      return true;
    }
    if (target instanceof HTMLDialogElement && target.id === "slip-share-dialog") {
      closeShareSheet(doc);
      return true;
    }
    return false;
  }
  function initShare(_ctx, hooks) {
    shareHooks = hooks;
  }

  // web/client/features/sheets.ts
  var legSheet = null;
  var legSheetBody = null;
  var swapSheet = null;
  var swapSheetBody = null;
  var dockSheet = null;
  var dockSheetBody = null;
  var betAddDialog = null;
  var betAddDialogBody = null;
  var wagerDialog = null;
  var wagerDialogBody = null;
  var sandboxDrawerTrigger = null;
  var sandboxDrawerDialog = null;
  var sandboxDrawerBody = null;
  function openLegSheet(trigger) {
    openModalSheet(legSheet, trigger);
  }
  function closeLegSheet() {
    closeModalSheet(legSheet);
  }
  function clearLegSheet() {
    if (legSheetBody) {
      legSheetBody.replaceChildren();
    }
  }
  function openSwapSheet(trigger) {
    openModalSheet(swapSheet, trigger);
  }
  function closeSwapSheet() {
    closeModalSheet(swapSheet);
  }
  function openDockSheet(trigger) {
    openModalSheet(dockSheet, trigger);
  }
  function closeDockSheet() {
    closeModalSheet(dockSheet);
  }
  function openBetAddDialog(trigger) {
    openModalSheet(betAddDialog, trigger);
  }
  function closeBetAddDialog() {
    closeModalSheet(betAddDialog);
  }
  function openWagerDialog(trigger) {
    openModalSheet(wagerDialog, trigger);
  }
  function closeWagerDialog() {
    closeModalSheet(wagerDialog);
  }
  function openTagExplainDialog(button) {
    const dialog = document.getElementById("tag-explain-dialog");
    if (!dialog) {
      return;
    }
    const label = button.getAttribute("data-tag-label") || "";
    const tone = button.getAttribute("data-tag-tone") || "praise";
    const explanation = button.getAttribute("data-tag-explanation") || "";
    const rule = button.getAttribute("data-tag-rule") || "";
    const toneSlot = document.getElementById("tag-explain-tone");
    const titleSlot = document.getElementById("tag-explain-title");
    const bodySlot = document.getElementById("tag-explain-body");
    const ruleSlot = document.getElementById("tag-explain-rule");
    if (toneSlot) {
      toneSlot.textContent = tone === "insult" ? "Insult" : "Praise";
      toneSlot.className = "ui-stamp inline-block text-2xs " + (tone === "insult" ? "bg-danger-soft text-danger-ink" : "bg-positive-soft text-positive-ink");
    }
    if (titleSlot) {
      titleSlot.textContent = label;
    }
    if (bodySlot) {
      bodySlot.textContent = explanation;
    }
    if (ruleSlot) {
      ruleSlot.textContent = rule;
    }
    openModalSheet(dialog, button);
  }
  function closeTagExplainDialog() {
    closeModalSheet(document.getElementById("tag-explain-dialog"));
  }
  function openGradeDrawer(trigger) {
    const scope = trigger.closest("[data-grade-scope]");
    const drawer = scope ? scope.querySelector("dialog[data-grade-drawer]") : null;
    if (!drawer) {
      return;
    }
    openModalSheet(drawer, trigger);
    const target = trigger.getAttribute("data-focus-diag");
    for (const row of drawer.querySelectorAll("[data-diag-row]")) {
      row.classList.remove("ring-2", "ring-accent");
    }
    if (target) {
      const focusRow = drawer.querySelector(`[data-diag-row="${escapeAttrValue(target)}"]`);
      if (focusRow) {
        focusRow.classList.add("ring-2", "ring-accent");
        focusRow.scrollIntoView({ block: "nearest", behavior: "smooth" });
      }
    }
  }
  function closeGradeDrawer(drawer) {
    closeModalSheet(drawer);
  }
  function openSandboxDrawer(trigger) {
    openModalSheet(sandboxDrawerDialog, trigger || sandboxDrawerTrigger);
  }
  function closeSandboxDrawer() {
    closeModalSheet(sandboxDrawerDialog);
  }
  function handleSheetClick(target) {
    if (target.closest("[data-close-leg-sheet]")) {
      closeLegSheet();
      return true;
    }
    if (target.closest("[data-close-swap-sheet]")) {
      closeSwapSheet();
      return true;
    }
    if (target.closest("[data-close-dock]")) {
      closeDockSheet();
      return true;
    }
    if (target.closest("[data-close-bet-add-dialog]")) {
      closeBetAddDialog();
      return true;
    }
    if (target.closest("[data-close-wager-dialog]")) {
      closeWagerDialog();
      return true;
    }
    if (target.closest("[data-close-sandbox-drawer]")) {
      closeSandboxDrawer();
      return true;
    }
    const tagExplainButton = target.closest("[data-tag-explain]");
    if (tagExplainButton) {
      openTagExplainDialog(tagExplainButton);
      return true;
    }
    if (target.closest("[data-close-tag-explain]")) {
      closeTagExplainDialog();
      return true;
    }
    if (target.closest("[data-open-pickem-slip]")) {
      openModalSheet(document.getElementById("pickem-to-slip-dialog"), target.closest("[data-open-pickem-slip]"));
      return true;
    }
    if (target.closest("[data-close-pickem-slip]")) {
      closeModalSheet(document.getElementById("pickem-to-slip-dialog"));
      return true;
    }
    const gradeDrawerTrigger = target.closest("[data-grade-drawer-trigger]");
    if (gradeDrawerTrigger) {
      openGradeDrawer(gradeDrawerTrigger);
      return true;
    }
    if (target.closest("[data-close-grade-drawer]")) {
      closeGradeDrawer(target.closest("dialog[data-grade-drawer]"));
      return true;
    }
    const openDrawerBackdrop = target instanceof HTMLDialogElement && target.matches("dialog[data-grade-drawer]");
    if (openDrawerBackdrop) {
      closeGradeDrawer(target);
      return true;
    }
    if (target instanceof HTMLDialogElement && target.id === "wager-dialog") {
      closeWagerDialog();
      return true;
    }
    if (target instanceof HTMLDialogElement && target.id === "tag-explain-dialog") {
      closeTagExplainDialog();
      return false;
    }
    if (target instanceof HTMLDialogElement && target.id === "pickem-to-slip-dialog") {
      closeModalSheet(target);
      return false;
    }
    return false;
  }
  function closeGroupSwitcher(event) {
    for (const switcher of document.querySelectorAll("details[data-group-switcher][open]")) {
      if (!switcher.contains(event.target)) {
        switcher.open = false;
      }
    }
  }
  function closeHelpPopovers(event) {
    for (const popover of document.querySelectorAll("details[data-help-popover][open]")) {
      if (!popover.contains(event.target)) {
        popover.open = false;
      }
    }
  }
  function initSheets(ctx2, options = {}) {
    const resolveSheetTrigger = options.resolveSheetTrigger || ((trigger) => trigger);
    const closeUniversalSearch2 = options.closeUniversalSearch || (() => {
    });
    legSheet = document.getElementById("leg-sheet");
    legSheetBody = document.getElementById("leg-sheet-body");
    swapSheet = document.getElementById("pick-swap");
    swapSheetBody = document.getElementById("pick-swap-body");
    dockSheet = document.getElementById("pick-tray-sheet");
    dockSheetBody = document.getElementById("pick-tray-body");
    betAddDialog = document.getElementById("bet-add-dialog");
    betAddDialogBody = document.getElementById("bet-add-dialog-body");
    wagerDialog = document.getElementById("wager-dialog");
    wagerDialogBody = document.getElementById("wager-dialog-body");
    sandboxDrawerTrigger = document.getElementById("sandbox-drawer-trigger");
    sandboxDrawerDialog = document.getElementById("sandbox-drawer-dialog");
    sandboxDrawerBody = document.getElementById("sandbox-drawer-body");
    if (legSheet) {
      clearSheetBodyAfterClose(legSheet, clearLegSheet);
      document.body.addEventListener("leg-saved", closeLegSheet);
    }
    if (swapSheet) {
      clearSheetBodyAfterClose(swapSheet, () => {
        if (swapSheetBody) {
          swapSheetBody.replaceChildren();
        }
      });
      document.body.addEventListener("tray-updated", closeSwapSheet);
    }
    if (dockSheet) {
      clearSheetBodyAfterClose(dockSheet, () => {
        if (dockSheetBody) {
          dockSheetBody.replaceChildren();
        }
      });
    }
    if (betAddDialog) {
      clearSheetBodyAfterClose(betAddDialog, () => {
        if (betAddDialogBody) {
          betAddDialogBody.replaceChildren();
        }
      });
      document.body.addEventListener("slip-updated", closeBetAddDialog);
    }
    if (wagerDialog) {
      clearSheetBodyAfterClose(wagerDialog, () => {
        if (wagerDialogBody) {
          wagerDialogBody.replaceChildren();
        }
      });
      document.body.addEventListener("wager-saved", closeWagerDialog);
      document.body.addEventListener("wager-prompt", (event) => {
        const detail = htmxEventDetail(event);
        const rawSlipId = detail.slipId;
        const slipId = typeof rawSlipId === "number" || typeof rawSlipId === "string" ? rawSlipId : "";
        if (!slipId || !wagerDialogBody || !window.htmx) {
          return;
        }
        window.htmx.ajax("GET", `/slips/${slipId}/wagers/me?prompt=1`, {
          target: wagerDialogBody,
          swap: "innerHTML"
        });
      });
    }
    if (sandboxDrawerTrigger && sandboxDrawerDialog) {
      sandboxDrawerTrigger.addEventListener("click", () => openSandboxDrawer(sandboxDrawerTrigger));
      sandboxDrawerDialog.addEventListener("click", (event) => {
        if (event.target === sandboxDrawerDialog) {
          closeSandboxDrawer();
        }
      });
      clearSheetBodyAfterClose(sandboxDrawerDialog, () => {
        if (sandboxDrawerBody) {
          sandboxDrawerBody.replaceChildren();
        }
      });
    }
    ctx2.bus.on(
      "htmx:beforeRequest",
      (event, detail) => {
        rememberModalRequestTrigger(event, detail);
      },
      { target: "body" }
    );
    ctx2.bus.on("htmx:beforeSwap", (_event, detail) => {
      if (detail.xhr?.status === 422 && detail.target?.id === "pick-tray") {
        detail.shouldSwap = true;
        detail.isError = false;
      }
    });
    ctx2.bus.on("htmx:afterSwap", (event, detail) => {
      const target = detail.target || document;
      const sheetTrigger = resolveSheetTrigger(modalRequestTrigger(event));
      const targetID = target instanceof Element ? target.id : "";
      if (targetID === "leg-sheet-body") {
        openLegSheet(sheetTrigger);
      }
      if (targetID === "pick-swap-body") {
        closeUniversalSearch2();
        openSwapSheet(sheetTrigger);
      }
      if (targetID === "pick-tray-body") {
        openDockSheet(sheetTrigger);
      }
      if (targetID === "bet-add-dialog-body") {
        closeUniversalSearch2();
        openBetAddDialog(sheetTrigger);
      }
      if (targetID === "wager-dialog-body") {
        openWagerDialog(sheetTrigger);
      }
    });
    ctx2.bus.on(
      "htmx:afterRequest",
      (event, detail) => {
        if (!detail.successful) {
          return;
        }
        const source = detail.elt instanceof Element ? detail.elt : event.target instanceof Element ? event.target : null;
        if (!source) {
          return;
        }
        if (source.matches("[data-leg-reasoning-form]") || source.closest("[data-leg-reasoning-form]")) {
          closeLegSheet();
        }
      },
      { target: "body" }
    );
  }

  // web/client/features/slip-create.ts
  function updateSelectedGamesCount(form) {
    const counter = form.querySelector("[data-selected-games-count]");
    if (!counter) {
      return;
    }
    const checked = form.querySelectorAll('input[type="checkbox"][data-game-day]:checked').length;
    counter.textContent = `${checked} ${checked === 1 ? "game" : "games"} selected`;
  }
  function syncManageSubmitState(form) {
    const ack = form.querySelector("[data-ack-recurring]");
    const submit = form.querySelector("[data-manage-settings-submit]");
    if (ack && submit) {
      submit.disabled = !ack.checked;
    }
  }
  function syncManageDeleteState(form) {
    const expected = (form.getAttribute("data-slip-name") || "").trim().toLowerCase();
    const input = form.querySelector("[data-delete-confirm-input]");
    const submit = form.querySelector("[data-delete-submit]");
    if (!input || !submit) {
      return;
    }
    submit.disabled = input.value.trim().toLowerCase() !== expected;
  }
  function initManageForms(root = document) {
    const manageForm = root.querySelector("[data-slip-manage-form]");
    if (manageForm) {
      syncManageSubmitState(manageForm);
    }
    const deleteForm = root.querySelector("[data-slip-delete-form]");
    if (deleteForm) {
      syncManageDeleteState(deleteForm);
    }
  }
  function initSlipCreate(ctx2, doc = document) {
    doc.addEventListener("click", (event) => {
      const target = event.target instanceof Element ? event.target : null;
      if (!target) {
        return;
      }
      const playModeBtn = target.closest("[data-slip-play-mode-btn]");
      if (playModeBtn) {
        const form = playModeBtn.closest("[data-slip-create-form]");
        if (!form) {
          return;
        }
        const slipMode = playModeBtn.getAttribute("data-slip-play-mode-btn");
        const input = form.querySelector("[data-slip-play-mode-input]");
        if (input && slipMode) {
          input.value = slipMode;
        }
        for (const btn of form.querySelectorAll("[data-slip-play-mode-btn]")) {
          const active = btn.getAttribute("data-slip-play-mode-btn") === slipMode;
          btn.setAttribute("aria-pressed", active ? "true" : "false");
        }
        const versusPanel = form.querySelector("[data-slip-versus-panel]");
        if (versusPanel) {
          versusPanel.hidden = slipMode !== "versus";
        }
        return;
      }
      const presetBtn = target.closest("[data-versus-preset-btn]");
      if (presetBtn) {
        const form = presetBtn.closest("[data-slip-create-form]");
        if (!form) {
          return;
        }
        const rule = presetBtn.getAttribute("data-chance-rule") || "none";
        const minVal = presetBtn.getAttribute("data-chance-min") || "";
        const maxVal = presetBtn.getAttribute("data-chance-max") || "";
        const ruleSelect = form.querySelector("[data-versus-rule-select]");
        const minInput = form.querySelector("[data-versus-min-input]");
        const maxInput = form.querySelector("[data-versus-max-input]");
        const bounds = form.querySelector("[data-versus-bounds]");
        if (ruleSelect) {
          ruleSelect.value = rule;
        }
        if (minInput) {
          minInput.value = minVal;
        }
        if (maxInput) {
          maxInput.value = maxVal;
        }
        if (bounds) {
          bounds.hidden = rule === "none";
        }
        for (const btn of form.querySelectorAll("[data-versus-preset-btn]")) {
          const active = btn === presetBtn;
          btn.setAttribute("aria-pressed", active ? "true" : "false");
          btn.classList.toggle("border-accent", active);
          btn.classList.toggle("bg-accent-soft", active);
          btn.classList.toggle("text-ink", active);
          btn.classList.toggle("border-line-strong", !active);
          btn.classList.toggle("bg-surface", !active);
          btn.classList.toggle("text-ink-muted", !active);
        }
        return;
      }
      const modeBtn = target.closest("[data-slip-mode-btn]");
      if (modeBtn) {
        const form = modeBtn.closest("[data-slip-create-form]");
        if (!form) {
          return;
        }
        const mode = modeBtn.getAttribute("data-slip-mode-btn");
        const input = form.querySelector("[data-slip-mode-input]");
        if (input && mode) {
          input.value = mode;
        }
        for (const btn of form.querySelectorAll("[data-slip-mode-btn]")) {
          const active = btn.getAttribute("data-slip-mode-btn") === mode;
          btn.setAttribute("aria-pressed", active ? "true" : "false");
          btn.classList.toggle("bg-accent", active);
          btn.classList.toggle("text-accent-ink", active);
          btn.classList.toggle("text-ink-muted", !active);
        }
        for (const panel of form.querySelectorAll("[data-slip-mode-panel]")) {
          panel.hidden = panel.getAttribute("data-slip-mode-panel") !== mode;
        }
        return;
      }
      const shortcutBtn = target.closest("[data-slate-shortcut]");
      if (shortcutBtn) {
        const form = shortcutBtn.closest("[data-slip-create-form], [data-slip-manage-form]");
        if (!form) {
          return;
        }
        const key = shortcutBtn.getAttribute("data-slate-shortcut");
        const boxes = form.querySelectorAll('input[type="checkbox"][data-game-day]');
        for (const box of boxes) {
          if (box.disabled) {
            continue;
          }
          if (key === "all") {
            box.checked = true;
          } else if (key === "clear") {
            box.checked = false;
          } else {
            box.checked = box.getAttribute("data-game-day") === key;
          }
        }
        updateSelectedGamesCount(form);
        return;
      }
      const stakePresetBtn = target.closest("[data-stake-preset]");
      if (stakePresetBtn) {
        const form = stakePresetBtn.closest("#slip-wager");
        const input = form && form.querySelector('input[name="stake"]');
        if (input) {
          input.value = stakePresetBtn.getAttribute("data-stake-preset") || "";
          input.dispatchEvent(new Event("input", { bubbles: true }));
        }
        return;
      }
      const bookPresetBtn = target.closest("[data-book-preset]");
      if (bookPresetBtn) {
        const form = bookPresetBtn.closest("#slip-wager");
        const input = form && form.querySelector('input[name="book"]');
        if (input) {
          input.value = bookPresetBtn.getAttribute("data-book-preset") || "";
          input.dispatchEvent(new Event("input", { bubbles: true }));
        }
        return;
      }
      const boostPresetBtn = target.closest("[data-boost-preset]");
      if (boostPresetBtn) {
        const form = boostPresetBtn.closest("#slip-wager");
        const input = form && form.querySelector('input[name="boost"]');
        if (input) {
          input.value = boostPresetBtn.getAttribute("data-boost-preset") || "0";
          input.dispatchEvent(new Event("input", { bubbles: true }));
        }
        return;
      }
    });
    doc.addEventListener("change", (event) => {
      const target = event.target instanceof Element ? event.target : null;
      if (!target || !target.matches("[data-versus-rule-select]")) {
        return;
      }
      const form = target.closest("[data-slip-create-form]");
      const bounds = form && form.querySelector("[data-versus-bounds]");
      if (bounds) {
        bounds.hidden = target.value === "none";
      }
    });
    doc.addEventListener("DOMContentLoaded", () => initManageForms(doc));
    ctx2.bus.on(
      "htmx:afterSwap",
      (event) => initManageForms(event.target instanceof Element || event.target instanceof Document ? event.target : doc)
    );
    doc.addEventListener("input", (event) => {
      const target = event.target;
      if (!(target instanceof HTMLInputElement) || !target.matches("[data-delete-confirm-input]")) {
        return;
      }
      const form = target.closest("[data-slip-delete-form]");
      if (form) {
        syncManageDeleteState(form);
      }
    });
    doc.addEventListener("change", (event) => {
      const target = event.target;
      if (target instanceof HTMLSelectElement && target.matches("[data-manage-scope-select]")) {
        const form2 = target.closest("[data-slip-manage-form]");
        const panel = form2 && form2.querySelector("[data-manage-custom-games]");
        if (panel) {
          panel.hidden = target.value !== "custom";
        }
        return;
      }
      const input = target instanceof HTMLInputElement ? target : null;
      if (!input) {
        return;
      }
      if (input.matches("[data-ack-recurring]")) {
        const form2 = input.closest("[data-slip-manage-form]");
        if (form2) {
          syncManageSubmitState(form2);
        }
        return;
      }
      if (!input.matches('input[type="checkbox"][data-game-day]')) {
        return;
      }
      const form = input.closest("[data-slip-create-form], [data-slip-manage-form]");
      if (form) {
        updateSelectedGamesCount(form);
      }
    });
    doc.addEventListener("click", (event) => {
      const toggle = event.target instanceof Element ? event.target.closest("[data-ticket-research-toggle]") : null;
      if (!toggle) {
        return;
      }
      const row = toggle.closest(".pick-line-group, .ui-ticket-row");
      const drawer = row ? row.querySelector("[data-bet-preview-drawer]") : null;
      if (!drawer) {
        return;
      }
      const isOpen = toggle.getAttribute("aria-expanded") === "true";
      toggle.setAttribute("aria-expanded", isOpen ? "false" : "true");
      drawer.hidden = isOpen;
    });
  }

  // web/client/features/stake-preview.ts
  var PREVIEW_STAKE_STORAGE_KEY = "pc_preview_stake";
  var PAYOUT_CHIP_ACTIVE = ["border-accent", "bg-accent", "text-accent-ink"];
  var PAYOUT_CHIP_IDLE = [
    "border-line-strong",
    "bg-surface",
    "text-ink-muted",
    "hover:border-ink-muted",
    "hover:text-ink"
  ];
  function formatPreviewDollars(amount) {
    if (!Number.isFinite(amount) || amount < 0) {
      return "";
    }
    const cents = Math.round(amount * 100);
    if (cents % 100 === 0) {
      return `$${Math.trunc(cents / 100)}`;
    }
    return `$${(cents / 100).toFixed(2)}`;
  }
  function readSavedPreviewStake(storage) {
    const parsed = readSessionNumber(PREVIEW_STAKE_STORAGE_KEY, null, storage);
    return parsed !== null && parsed > 0 ? parsed : null;
  }
  function savePreviewStake(stake, storage) {
    writeSessionNumber(PREVIEW_STAKE_STORAGE_KEY, stake, storage);
  }
  function setPayoutChipState(container, activeStake) {
    const activeLabel = formatPreviewDollars(activeStake);
    container.querySelectorAll("[data-payout-stake]").forEach((btn) => {
      const btnStake = Number.parseFloat(btn.getAttribute("data-payout-stake") || "");
      const isActive = Number.isFinite(btnStake) && formatPreviewDollars(btnStake) === activeLabel;
      btn.setAttribute("aria-pressed", isActive ? "true" : "false");
      if (isActive) {
        btn.classList.remove(...PAYOUT_CHIP_IDLE);
        btn.classList.add(...PAYOUT_CHIP_ACTIVE);
      } else {
        btn.classList.remove(...PAYOUT_CHIP_ACTIVE);
        btn.classList.add(...PAYOUT_CHIP_IDLE);
      }
    });
  }
  function updatePayoutContainer(container, stake, syncBankroll) {
    const decimalOdds = Number.parseFloat(container.getAttribute("data-decimal-odds") || "");
    if (!Number.isFinite(stake) || stake <= 0 || !Number.isFinite(decimalOdds) || decimalOdds <= 1) {
      return;
    }
    const profit = stake * decimalOdds - stake;
    const label = container.querySelector("[data-payout-label]");
    if (label) {
      label.textContent = formatPreviewDollars(stake);
    }
    const profitEl = container.querySelector("[data-payout-profit]");
    if (profitEl) {
      profitEl.textContent = formatPreviewDollars(profit);
    }
    setPayoutChipState(container, stake);
    syncBankroll?.(container, stake);
  }
  function applyPreviewStake(container, stake, syncBankroll, doc = document) {
    const containers = [];
    if (container instanceof Element) {
      containers.push(container);
    }
    doc.querySelectorAll("[data-payout]").forEach((el) => {
      if (!containers.includes(el)) {
        containers.push(el);
      }
    });
    containers.forEach((el) => updatePayoutContainer(el, stake, syncBankroll));
  }
  function restoreTrayPayoutStake(root, syncBankroll, doc = document, storage) {
    const stake = readSavedPreviewStake(storage);
    if (!stake) {
      return;
    }
    const scope = root instanceof Element || root instanceof Document ? root : doc;
    const containers = [];
    if (root instanceof Element && root.matches("[data-payout]")) {
      containers.push(root);
    }
    scope.querySelectorAll("[data-payout]").forEach((container) => {
      if (!containers.includes(container)) {
        containers.push(container);
      }
    });
    containers.forEach((container) => updatePayoutContainer(container, stake, syncBankroll));
  }
  function initStakePreview(ctx2, syncBankroll) {
    document.addEventListener("click", (event) => {
      const target = event.target instanceof Element ? event.target : null;
      if (!target) {
        return;
      }
      const payoutStakeBtn = target.closest("[data-payout-stake]");
      if (!payoutStakeBtn) {
        return;
      }
      const container = payoutStakeBtn.closest("[data-payout]");
      const stake = Number.parseFloat(payoutStakeBtn.getAttribute("data-payout-stake") || "");
      if (container && Number.isFinite(stake) && stake > 0) {
        savePreviewStake(stake);
        applyPreviewStake(container, stake, syncBankroll);
      }
    });
    const restoreInitial = () => restoreTrayPayoutStake(document, syncBankroll);
    if (document.readyState === "loading") {
      document.addEventListener("DOMContentLoaded", restoreInitial);
    } else {
      restoreInitial();
    }
    ctx2.bus.on("htmx:afterSwap", (event) => {
      restoreTrayPayoutStake(swappedRoot(event), syncBankroll);
    });
  }

  // web/client/features/strips.ts
  function stripIsScrollable(clientWidth, scrollWidth) {
    return clientWidth > 0 && scrollWidth > clientWidth + 1;
  }
  function syncStripOverflow(root) {
    const strips = [];
    if (root instanceof Element && root.matches(".ui-strip")) {
      strips.push(root);
    }
    if (root && typeof root.querySelectorAll === "function") {
      strips.push(...root.querySelectorAll(".ui-strip"));
    }
    for (const strip of strips) {
      if (stripIsScrollable(strip.clientWidth, strip.scrollWidth)) {
        strip.setAttribute("data-strip-scrollable", "");
        revealActiveStripItem(strip);
      } else {
        strip.removeAttribute("data-strip-scrollable");
      }
    }
  }
  function revealActiveStripItem(strip) {
    const active = strip.querySelector('[aria-current="true"], [aria-selected="true"], .is-active');
    if (!active) {
      return;
    }
    const stripRect = strip.getBoundingClientRect();
    const activeRect = active.getBoundingClientRect();
    if (activeRect.left >= stripRect.left && activeRect.right <= stripRect.right) {
      return;
    }
    const delta = activeRect.left + activeRect.width / 2 - (stripRect.left + stripRect.width / 2);
    strip.scrollLeft += delta;
  }
  function initStrips(ctx2) {
    if (document.readyState === "loading") {
      document.addEventListener("DOMContentLoaded", () => {
        syncStripOverflow(document);
      });
    } else {
      syncStripOverflow(document);
    }
    ctx2.bus.on("htmx:afterSwap", (event) => {
      const swapRoot = swappedRoot(event);
      syncStripOverflow(swapRoot);
    });
    ctx2.bus.on("htmx:oobAfterSwap", () => {
      syncStripOverflow(document);
    });
    ctx2.bus.on("htmx:afterSettle", () => {
      syncStripOverflow(document);
    });
    document.addEventListener(
      "toggle",
      (event) => {
        if (event.target instanceof HTMLDetailsElement) {
          syncStripOverflow(event.target);
        }
      },
      true
    );
    window.addEventListener("resize", () => {
      syncStripOverflow(document);
    });
  }

  // web/client/features/terms.ts
  var termTipViewportMargin = 8;
  var termTipGap = 6;
  var termRegistryURL = "/docs/terms.json";
  var termRegistryPromise = null;
  var termTipStacks = /* @__PURE__ */ new WeakMap();
  var termTipAnchors = /* @__PURE__ */ new WeakMap();
  function isStringRecord(value) {
    return isRecord(value) && Object.values(value).every((entry) => typeof entry === "string");
  }
  function isTermRegistryEntry(value) {
    if (!isRecord(value)) {
      return false;
    }
    if (value.term !== void 0 && typeof value.term !== "string") {
      return false;
    }
    if (value.summaryHtml !== void 0 && typeof value.summaryHtml !== "string") {
      return false;
    }
    if (value.exampleHtml !== void 0 && typeof value.exampleHtml !== "string") {
      return false;
    }
    if (value.href !== void 0 && typeof value.href !== "string") {
      return false;
    }
    if (value.contexts !== void 0 && !isStringRecord(value.contexts)) {
      return false;
    }
    return true;
  }
  function isTermRegistry(value) {
    return isRecord(value) && Object.values(value).every((entry) => isTermRegistryEntry(entry));
  }
  function loadTermRegistry() {
    if (!termRegistryPromise) {
      termRegistryPromise = fetch(termRegistryURL, { credentials: "same-origin" }).then((response) => {
        if (!response.ok) {
          throw new Error(`Could not load term explainers (${response.status}).`);
        }
        return response.json().then((data) => {
          if (!isTermRegistry(data)) {
            throw new Error("Could not load term explainers (invalid registry).");
          }
          return data;
        });
      }).catch((error) => {
        termRegistryPromise = null;
        throw error;
      });
    }
    return termRegistryPromise;
  }
  function termTipBodyFor(details) {
    return details ? details.querySelector("[data-term-tip-body]") : null;
  }
  function showTermTipBody(details) {
    const body = termTipBodyFor(details);
    if (!body || typeof body.showPopover !== "function") {
      return;
    }
    try {
      if (!body.matches(":popover-open")) {
        body.showPopover();
      }
    } catch {
    }
  }
  function hideTermTipBody(details) {
    const body = termTipBodyFor(details);
    if (!body || typeof body.hidePopover !== "function") {
      return;
    }
    try {
      if (body.matches(":popover-open")) {
        body.hidePopover();
      }
    } catch {
    }
  }
  function termTipGlossaryLink(body) {
    if (!body) {
      return null;
    }
    for (const child of body.children) {
      if (child instanceof HTMLAnchorElement && !child.hasAttribute("data-term-drill") && !child.hasAttribute("data-term-tip-link")) {
        return child;
      }
    }
    return null;
  }
  function termCurrentPath() {
    return window.location.pathname + window.location.search;
  }
  function termHrefWithFrom(href) {
    if (!href) {
      return href;
    }
    let url;
    try {
      url = new URL(href, window.location.origin);
    } catch {
      return href;
    }
    if (url.origin !== window.location.origin || url.pathname !== "/docs" && !url.pathname.startsWith("/docs/")) {
      return href;
    }
    if (!url.searchParams.has("from")) {
      const from = termCurrentPath();
      if (from) {
        url.searchParams.set("from", from);
      }
    }
    return `${url.pathname}${url.search}${url.hash}`;
  }
  function rewriteTermHrefs(root) {
    if (!root) {
      return;
    }
    for (const link of root.querySelectorAll("a[href]")) {
      const href = link.getAttribute("href") || "";
      const next = termHrefWithFrom(href);
      if (next && next !== href) {
        link.setAttribute("href", next);
      }
    }
  }
  function snapshotTermTip(details) {
    const body = termTipBodyFor(details);
    if (!body) {
      return null;
    }
    const title = body.querySelector("[data-term-tip-title]");
    const context = body.querySelector("[data-term-tip-context]");
    const summary = body.querySelector("[data-term-tip-summary]");
    const example = body.querySelector("[data-term-tip-example]");
    const glossary = termTipGlossaryLink(body);
    const links = Array.from(body.querySelectorAll("[data-term-tip-link]")).map((link) => ({
      label: link.textContent || "",
      href: link.getAttribute("href") || ""
    })).filter((link) => link.label && link.href);
    return {
      slug: details.getAttribute("data-term-tip") || "",
      title: title ? title.textContent : "",
      contextHtml: context ? context.innerHTML : null,
      summaryHtml: summary ? summary.innerHTML : "",
      exampleHtml: example ? example.innerHTML : null,
      href: glossary ? glossary.getAttribute("href") || "" : "",
      links
    };
  }
  function termTipContextHtml(entry, contextKey) {
    if (!entry || !contextKey || !entry.contexts || !Object.prototype.hasOwnProperty.call(entry.contexts, contextKey)) {
      return null;
    }
    const value = entry.contexts[contextKey];
    return value || null;
  }
  function termTipStateFromEntry(slug, entry, contextKey = "") {
    return {
      slug,
      title: entry.term || slug,
      contextHtml: termTipContextHtml(entry, contextKey),
      summaryHtml: entry.summaryHtml || "",
      exampleHtml: entry.exampleHtml || "",
      href: entry.href || `/docs/glossary#term-${slug}`,
      links: []
    };
  }
  function ensureTermTipCard(details) {
    let stack = termTipStacks.get(details);
    if (!stack) {
      const root = snapshotTermTip(details);
      if (!root) {
        return null;
      }
      stack = [root];
      termTipStacks.set(details, stack);
    }
    return stack;
  }
  function renderTermTipState(details, state, stack) {
    const body = termTipBodyFor(details);
    if (!body || !state) {
      return;
    }
    const title = body.querySelector("[data-term-tip-title]");
    if (title) {
      title.textContent = state.title;
    }
    const back = body.querySelector("[data-term-tip-back]");
    if (back) {
      const parent = stack.length > 1 ? stack[stack.length - 2] : null;
      back.hidden = !parent;
      back.textContent = parent ? `\u2190 ${parent.title}` : "\u2190";
      back.setAttribute("aria-label", parent ? `Back to ${parent.title}` : "Back");
    }
    let summary = body.querySelector("[data-term-tip-summary]");
    if (!summary) {
      summary = document.createElement("span");
      summary.setAttribute("data-term-tip-summary", "");
      body.insertBefore(summary, termTipGlossaryLink(body));
    }
    let context = body.querySelector("[data-term-tip-context]");
    if (state.contextHtml) {
      if (!context) {
        context = document.createElement("span");
        context.setAttribute("data-term-tip-context", "");
        body.insertBefore(context, summary);
      }
      context.innerHTML = state.contextHtml;
      rewriteTermHrefs(context);
    } else if (context) {
      context.remove();
    }
    summary.innerHTML = state.summaryHtml;
    rewriteTermHrefs(summary);
    let example = body.querySelector("[data-term-tip-example]");
    if (state.exampleHtml) {
      if (!example) {
        example = document.createElement("span");
        example.setAttribute("data-term-tip-example", "");
        body.insertBefore(example, termTipGlossaryLink(body));
      }
      example.innerHTML = state.exampleHtml;
      rewriteTermHrefs(example);
    } else if (example) {
      example.remove();
    }
    for (const oldLink of body.querySelectorAll("[data-term-tip-link]")) {
      oldLink.remove();
    }
    const glossary = termTipGlossaryLink(body);
    if (state.links) {
      for (const item of state.links) {
        if (!item || !item.label || !item.href) {
          continue;
        }
        const link = document.createElement("a");
        link.setAttribute("data-term-tip-link", "");
        link.textContent = item.label;
        link.setAttribute("href", item.href);
        body.insertBefore(link, glossary);
      }
    }
    if (glossary && state.href) {
      glossary.setAttribute("href", termHrefWithFrom(state.href));
    }
    rewriteTermHrefs(body);
  }
  function applyTermTipVisitedGuard(details, stack) {
    const body = termTipBodyFor(details);
    if (!body) {
      return;
    }
    const visited = new Set(stack.map((item) => item.slug));
    for (const link of body.querySelectorAll("[data-term-drill]")) {
      const slug = link.getAttribute("data-term-drill") || "";
      if (!visited.has(slug)) {
        continue;
      }
      const span = document.createElement("span");
      span.textContent = link.textContent;
      link.replaceWith(span);
    }
  }
  function resetTermTipCard(details) {
    if (!details) {
      return;
    }
    const stack = termTipStacks.get(details);
    if (stack && stack.length > 0) {
      const root = stack[0];
      renderTermTipState(details, root, [root]);
      applyTermTipVisitedGuard(details, [root]);
    }
    termTipStacks.delete(details);
  }
  function closeTermTip(details) {
    if (!details) {
      return;
    }
    const hadFocus = details.contains(document.activeElement);
    const floating = details.hasAttribute("data-term-tip-floating");
    const anchor = floating ? termTipAnchors.get(details) : null;
    const detailsEl = details;
    if (detailsEl.open) {
      detailsEl.open = false;
    }
    resetTermTipCard(details);
    resetTermTipBody(details);
    if (floating) {
      termTipAnchors.delete(details);
      details.remove();
    }
    if (hadFocus) {
      if (floating && anchor instanceof HTMLElement) {
        anchor.focus({ preventScroll: true });
        return;
      }
      const summary = details.querySelector("summary");
      if (summary) {
        summary.focus({ preventScroll: true });
      }
    }
  }
  function pushTermTipState(stack, state) {
    if (stack.some((item) => item.slug === state.slug)) {
      return false;
    }
    stack.push(state);
    return true;
  }
  function popTermTipState(stack) {
    if (stack.length <= 1) {
      return null;
    }
    stack.pop();
    return stack[stack.length - 1] ?? null;
  }
  function backTermTip(details) {
    const stack = termTipStacks.get(details);
    if (!stack) {
      return;
    }
    const state = popTermTipState(stack);
    if (!state) {
      return;
    }
    const active = document.activeElement;
    const focusWasInCard = active instanceof Element && details.contains(active);
    renderTermTipState(details, state, stack);
    applyTermTipVisitedGuard(details, stack);
    positionTermTipBody(details);
    if (focusWasInCard) {
      const current = document.activeElement;
      const focusLost = !(current instanceof Element) || !details.contains(current) || current instanceof HTMLElement && current.hidden;
      if (focusLost) {
        const title = details.querySelector("[data-term-tip-title]");
        if (title instanceof HTMLElement) {
          title.setAttribute("tabindex", "-1");
          title.focus();
        }
      }
    }
  }
  async function drillTermTip(details, link) {
    const slug = link.getAttribute("data-term-drill") || "";
    if (!slug || slug === details.getAttribute("data-term-tip")) {
      return;
    }
    const stack = ensureTermTipCard(details);
    if (!stack || stack.some((item) => item.slug === slug)) {
      return;
    }
    const href = termHrefWithFrom(link.getAttribute("href") || "");
    let registry;
    try {
      registry = await loadTermRegistry();
    } catch {
      if (href) {
        window.location.assign(href);
      }
      return;
    }
    const entry = registry ? registry[slug] : null;
    if (!entry) {
      if (href) {
        window.location.assign(href);
      }
      return;
    }
    const currentStack = termTipStacks.get(details);
    if (!details.isConnected || !details.open || currentStack !== stack) {
      return;
    }
    if (currentStack.some((item) => item.slug === slug)) {
      return;
    }
    const state = termTipStateFromEntry(slug, entry);
    if (!pushTermTipState(currentStack, state)) {
      return;
    }
    const active = document.activeElement;
    const focusWasInCard = active instanceof Element && details.contains(active);
    renderTermTipState(details, state, currentStack);
    applyTermTipVisitedGuard(details, currentStack);
    positionTermTipBody(details);
    if (focusWasInCard && !details.contains(document.activeElement)) {
      const backButton = details.querySelector("[data-term-tip-back]");
      if (backButton instanceof HTMLElement && !backButton.hidden) {
        backButton.focus();
      } else {
        const title = details.querySelector("[data-term-tip-title]");
        if (title instanceof HTMLElement) {
          title.setAttribute("tabindex", "-1");
          title.focus();
        }
      }
    }
  }
  function createStandaloneTermTip(slug, entry, anchor) {
    const details = document.createElement("details");
    details.setAttribute("data-term-tip", slug);
    details.setAttribute("data-term-tip-floating", "");
    details.innerHTML = `<summary hidden></summary><span data-term-tip-body popover="manual"><span data-term-tip-header><button type="button" data-term-tip-back data-track="term-back" aria-label="Back" hidden>&larr;</button><span data-term-tip-title></span><button type="button" data-term-tip-close data-track="term-close" aria-label="Close">&times;</button></span><span data-term-tip-summary></span><span data-term-tip-example></span><a href="">Full glossary &rarr;</a></span>`;
    const body = termTipBodyFor(details);
    const title = details.querySelector("[data-term-tip-title]");
    if (title) {
      title.textContent = entry.term || slug;
    }
    const summary = details.querySelector("[data-term-tip-summary]");
    if (summary) {
      summary.innerHTML = entry.summaryHtml || "";
    }
    const example = details.querySelector("[data-term-tip-example]");
    if (example) {
      if (entry.exampleHtml) {
        example.innerHTML = entry.exampleHtml;
      } else {
        example.remove();
      }
    }
    const glossary = termTipGlossaryLink(body);
    if (glossary) {
      glossary.setAttribute("href", entry.href || `/docs/glossary#term-${slug}`);
    }
    termTipAnchors.set(details, anchor);
    return details;
  }
  async function openStandaloneTermTip(link) {
    const slug = link.getAttribute("data-term-drill") || "";
    const href = termHrefWithFrom(link.getAttribute("href") || "");
    const contextKey = link.getAttribute("data-term-drill-context") || "";
    const extraLabel = link.getAttribute("data-term-drill-link") || "";
    const extraHref = link.getAttribute("data-term-drill-href") || "";
    if (!slug) {
      if (href) {
        window.location.assign(href);
      }
      return;
    }
    let registry;
    try {
      registry = await loadTermRegistry();
    } catch {
      if (href) {
        window.location.assign(href);
      }
      return;
    }
    const entry = registry ? registry[slug] : null;
    if (!entry) {
      if (href) {
        window.location.assign(href);
      }
      return;
    }
    if (!link.isConnected) {
      return;
    }
    for (const other of document.querySelectorAll("details[data-term-tip][open]")) {
      closeTermTip(other);
    }
    const details = createStandaloneTermTip(slug, entry, link);
    const root = termTipStateFromEntry(slug, entry, contextKey);
    if (extraLabel && extraHref) {
      root.links = [{ label: extraLabel, href: extraHref }];
    }
    const stack = [root];
    termTipStacks.set(details, stack);
    document.body.appendChild(details);
    details.open = true;
    renderTermTipState(details, root, stack);
    applyTermTipVisitedGuard(details, stack);
    showTermTipBody(details);
    positionTermTipBody(details);
  }
  function clampTermTipPosition(input) {
    const margin = input.margin ?? termTipViewportMargin;
    const gap = input.gap ?? termTipGap;
    if (!input.popWidth) {
      return null;
    }
    const minLeft = margin;
    const maxLeft = Math.max(minLeft, input.viewportWidth - input.popWidth - margin);
    const left = Math.min(Math.max(input.trigger.left, minLeft), maxLeft);
    const spaceBelow = input.viewportHeight - input.trigger.bottom - gap - margin;
    const spaceAbove = input.trigger.top - gap - margin;
    let top = input.trigger.bottom + gap;
    if (input.popHeight > spaceBelow && spaceAbove > spaceBelow) {
      top = Math.max(margin, input.trigger.top - input.popHeight - gap);
    } else {
      top = Math.min(top, Math.max(margin, input.viewportHeight - input.popHeight - margin));
    }
    return { left, top };
  }
  function positionTermTipBody(details) {
    const summary = details ? details.querySelector("summary") : null;
    const body = details ? details.querySelector("[data-term-tip-body]") : null;
    const anchor = details ? termTipAnchors.get(details) || summary : null;
    if (!anchor || !body) {
      return;
    }
    const triggerRect = anchor.getBoundingClientRect();
    const position = clampTermTipPosition({
      trigger: { left: triggerRect.left, top: triggerRect.top, bottom: triggerRect.bottom },
      popWidth: body.offsetWidth,
      popHeight: body.offsetHeight,
      viewportWidth: window.innerWidth,
      viewportHeight: window.innerHeight
    });
    if (!position) {
      return;
    }
    const left = position.left;
    const top = position.top;
    body.style.left = `${Math.round(left)}px`;
    body.style.top = `${Math.round(top)}px`;
  }
  function resetTermTipBody(details) {
    hideTermTipBody(details);
    const body = details ? details.querySelector("[data-term-tip-body]") : null;
    if (body) {
      body.style.left = "";
      body.style.top = "";
    }
  }
  function clampOpenTermTips() {
    for (const details of document.querySelectorAll("details[data-term-tip][open]")) {
      positionTermTipBody(details);
    }
  }
  function closeOffscreenTermTips() {
    for (const details of document.querySelectorAll("details[data-term-tip][open]")) {
      const anchor = termTipAnchors.get(details) || details.querySelector("summary");
      if (!anchor) {
        continue;
      }
      const rect = anchor.getBoundingClientRect();
      if (rect.bottom < 0 || rect.top > window.innerHeight) {
        closeTermTip(details);
      }
    }
  }
  function initTerms(ctx2) {
    document.addEventListener(
      "toggle",
      (event) => {
        if (event.target instanceof HTMLDetailsElement) {
          if (event.target.matches("details[data-term-tip]")) {
            if (event.target.open) {
              for (const other of document.querySelectorAll("details[data-term-tip][open]")) {
                if (other !== event.target) {
                  closeTermTip(other);
                }
              }
              const stack = ensureTermTipCard(event.target);
              if (stack) {
                renderTermTipState(event.target, stack[0], stack);
                applyTermTipVisitedGuard(event.target, stack);
              }
              showTermTipBody(event.target);
              positionTermTipBody(event.target);
            } else {
              resetTermTipCard(event.target);
              resetTermTipBody(event.target);
              if (event.target.matches("[data-term-tip-floating]")) {
                termTipAnchors.delete(event.target);
                event.target.remove();
              }
            }
          }
        }
      },
      true
    );
    document.addEventListener("click", (event) => {
      const target = event.target;
      if (!(target instanceof Element)) {
        return;
      }
      for (const tip of document.querySelectorAll("details[data-term-tip][open]")) {
        if (!tip.contains(target)) {
          closeTermTip(tip);
        }
      }
      const details = target.closest("details[data-term-tip]");
      const drill = target.closest("[data-term-drill]");
      if (!details) {
        if (!drill) {
          return;
        }
        if (drill.parentElement && drill.parentElement.closest("button, a[href], summary, label, input, select, textarea, details[data-term-tip]")) {
          event.preventDefault();
          return;
        }
        if (event.metaKey || event.ctrlKey || event.shiftKey || event.altKey || event.button !== 0) {
          return;
        }
        event.preventDefault();
        void openStandaloneTermTip(drill);
        return;
      }
      if (target.closest("[data-term-tip-close]")) {
        event.preventDefault();
        closeTermTip(details);
        return;
      }
      const back = target.closest("[data-term-tip-back]");
      if (back) {
        event.preventDefault();
        backTermTip(details);
        return;
      }
      if (!drill || !details.contains(drill)) {
        return;
      }
      if (event.metaKey || event.ctrlKey || event.shiftKey || event.altKey || event.button !== 0) {
        return;
      }
      event.preventDefault();
      void drillTermTip(details, drill);
    });
    ctx2.bus.on("htmx:beforeSwap", () => {
      for (const tip of document.querySelectorAll("details[data-term-tip][data-term-tip-floating]")) {
        closeTermTip(tip);
      }
    });
    window.addEventListener(
      "scroll",
      () => {
        clampOpenTermTips();
        closeOffscreenTermTips();
      },
      { passive: true, capture: true }
    );
    window.addEventListener("resize", () => {
      clampOpenTermTips();
    });
    document.addEventListener("keydown", (event) => {
      if (event.key === "Escape") {
        for (const popover of document.querySelectorAll("details[data-help-popover][open]")) {
          popover.open = false;
        }
        for (const tip of document.querySelectorAll("details[data-term-tip][open]")) {
          closeTermTip(tip);
        }
      }
    });
  }

  // web/client/features/telemetry/client-timing.ts
  var clientTimingEndpoint = "/client-timing";
  var clientTimingVersion = 1;
  var clientTimingMaxDurationMs = 120 * 1e3;
  var clientTimingMaxPayloadBytes = 4e3;
  var clientTimingMaxTapAgeMs = 30 * 1e3;
  var clientTimingNavigationKey = "pc_tap_start";
  var clientTimingInteractiveSelector = "[hx-get], a[href]";
  var clientTimingRoutePatterns = [
    [/^\/$/, "/"],
    [/^\/groups\/\d+\/week$/, "/groups/{id}/week"],
    [/^\/record$/, "/record"],
    [/^\/record\/parts\/(?:graded|closest|report|history)$/, "/record/parts/{part}"],
    [/^\/record\/members\/\d+$/, "/record/members/{id}"],
    [/^\/record\/members\/\d+\/parts\/(?:graded|closest|report|history)$/, "/record/members/{id}/parts/{part}"],
    [/^\/build$/, "/build"],
    [/^\/games$/, "/games"],
    [/^\/games\/\d+\/props$/, "/games/{id}/props"],
    [/^\/players\/\d+$/, "/players/{id}"],
    [/^\/slips\/draft$/, "/slips/draft"],
    [/^\/slips\/new$/, "/slips/new"],
    [/^\/slips\/new\/games$/, "/slips/new/games"],
    [/^\/slips\/\d+$/, "/slips/{id}"],
    [/^\/slips\/\d+\/pick$/, "/slips/{id}/pick"],
    [/^\/slips\/\d+\/pick\/results$/, "/slips/{id}/pick/results"],
    [/^\/slips\/\d+\/pick\/slate$/, "/slips/{id}/pick/slate"],
    [/^\/slips\/\d+\/pick\/detail$/, "/slips/{id}/pick/detail"],
    [/^\/slips\/\d+\/pick\/signals$/, "/slips/{id}/pick/signals"],
    [/^\/slips\/\d+\/pick\/signals\/list$/, "/slips/{id}/pick/signals/list"],
    [/^\/slips\/\d+\/pick\/swap$/, "/slips/{id}/pick/swap"],
    [/^\/slips\/\d+\/pick\/dock$/, "/slips/{id}/pick/dock"],
    [/^\/slips\/\d+\/pick\/players\/\d+$/, "/slips/{id}/pick/players/{id}"],
    [/^\/slips\/\d+\/tray$/, "/slips/{id}/tray"],
    [/^\/slips\/\d+\/panel$/, "/slips/{id}/panel"],
    [/^\/slips\/\d+\/pairs$/, "/slips/{id}/pairs"],
    [/^\/slips\/\d+\/highlights$/, "/slips/{id}/highlights"],
    [/^\/slips\/\d+\/export$/, "/slips/{id}/export"],
    [/^\/slips\/\d+\/activity$/, "/slips/{id}/activity"],
    [/^\/slips\/\d+\/share-card$/, "/slips/{id}/share-card"],
    [/^\/slips\/\d+\/wagers\/me$/, "/slips/{id}/wagers/me"]
  ];
  var clientTimingRouteLabels = clientTimingRoutePatterns.map(([, route]) => route);
  var clientTimingRoutes = new Set(clientTimingRouteLabels);
  function clientTimingPath(value, locationLike = window.location) {
    if (!value) {
      return "";
    }
    try {
      const url = new URL(value, locationLike.href);
      if (url.origin !== locationLike.origin) {
        return "";
      }
      return url.pathname;
    } catch {
      return "";
    }
  }
  function clientTimingRoute(value, locationLike = window.location) {
    const path = clientTimingPath(value, locationLike);
    if (!path) {
      return "";
    }
    for (const [pattern, route] of clientTimingRoutePatterns) {
      if (pattern.test(path)) {
        return route;
      }
    }
    return "";
  }
  function clientTimingNavigationDestination(href, currentPathname, locationLike = window.location) {
    const path = clientTimingPath(href, locationLike);
    if (!path || path === currentPathname) {
      return null;
    }
    const route = clientTimingRoute(path, locationLike);
    if (!route) {
      return null;
    }
    return { path, route };
  }
  function clientTimingDuration(value) {
    const ms = Math.round(Number(value));
    if (!Number.isFinite(ms) || ms < 0 || ms > clientTimingMaxDurationMs) {
      return void 0;
    }
    return ms;
  }
  function clientTimingBody(payload) {
    if (!payload || payload.v !== clientTimingVersion) {
      return null;
    }
    if (typeof payload.route !== "string" || !clientTimingRoutes.has(payload.route)) {
      return null;
    }
    if (payload.duration_ms === void 0) {
      return null;
    }
    try {
      const body = JSON.stringify(payload);
      if (body.length > clientTimingMaxPayloadBytes) {
        return null;
      }
      return body;
    } catch {
      return null;
    }
  }
  function sendClientTiming(payload, nav) {
    try {
      const body = clientTimingBody(payload);
      if (body === null) {
        return false;
      }
      if (!nav || typeof nav.sendBeacon !== "function") {
        return false;
      }
      nav.sendBeacon(clientTimingEndpoint, new Blob([body], { type: "application/json" }));
      return true;
    } catch {
      return false;
    }
  }
  function afterNextPaint(callback, requestFrame = typeof requestAnimationFrame === "function" ? (frameCallback) => requestAnimationFrame(frameCallback) : null, setTimer = (timerCallback, ms) => {
    setTimeout(timerCallback, ms);
  }) {
    if (!requestFrame) {
      setTimer(callback, 0);
      return;
    }
    requestFrame(() => {
      requestFrame(() => {
        callback();
      });
    });
  }
  function createClientTimingState() {
    return { pendingTap: null, requests: /* @__PURE__ */ new WeakMap() };
  }
  function rememberClientTimingTap(state, node, at = performance.now(), wall = Date.now()) {
    if (!isElement(node)) {
      return;
    }
    const element = node.closest(clientTimingInteractiveSelector);
    if (!element) {
      return;
    }
    state.pendingTap = { element, at, wall };
  }
  function takeClientTimingTap(state, owner, wall = Date.now()) {
    const tap = state.pendingTap;
    if (!tap) {
      return null;
    }
    if (wall - tap.wall > clientTimingMaxTapAgeMs) {
      state.pendingTap = null;
      return null;
    }
    const same = tap.element === owner || isElement(owner) && (owner.contains(tap.element) || tap.element.contains(owner));
    if (!same) {
      return null;
    }
    state.pendingTap = null;
    return tap;
  }
  function claimClientTimingRequest(state, detail, options) {
    if (!isUserGetRequest(detail)) {
      return null;
    }
    const xhr = detail.xhr;
    if (!xhr) {
      return null;
    }
    const tap = takeClientTimingTap(state, detail.elt, options.wall ?? Date.now());
    if (!tap) {
      return null;
    }
    const route = clientTimingRoute((detail.requestConfig || {}).path || "", options.location ?? window.location);
    if (!route) {
      return null;
    }
    const request = { at: tap.at, requestAt: options.requestAt, route };
    state.requests.set(xhr, request);
    return request;
  }
  function isSettledElementLive(target) {
    return isElement(target) && target.isConnected;
  }
  function takeClientTimingNavigationStart(state, anchor, at = performance.now(), wall = Date.now()) {
    const tap = state.pendingTap;
    if (tap && tap.element === anchor && wall - tap.wall <= 1500) {
      state.pendingTap = null;
      return tap.at;
    }
    return at;
  }
  function readClientTimingNavigation(env) {
    let raw;
    try {
      if (!env.storage) {
        return null;
      }
      raw = env.storage.getItem(clientTimingNavigationKey);
      if (!raw) {
        return null;
      }
      env.storage.removeItem(clientTimingNavigationKey);
    } catch {
      return null;
    }
    const stored = parseJSON(raw);
    if (!isRecord(stored) || typeof stored.at !== "number" || typeof stored.wall !== "number" || typeof stored.path !== "string" || typeof stored.route !== "string" || !Number.isFinite(stored.at) || !Number.isFinite(stored.wall)) {
      return null;
    }
    if (stored.path !== env.pathname) {
      return null;
    }
    if (stored.route !== env.route(env.pathname)) {
      return null;
    }
    const age = env.now - stored.wall;
    if (!(age >= 0 && age <= clientTimingMaxTapAgeMs)) {
      return null;
    }
    const sinceTap = env.timeOrigin - stored.at;
    if (!(sinceTap >= 0 && sinceTap <= clientTimingMaxDurationMs)) {
      return null;
    }
    return { tap: stored.at, route: stored.route };
  }
  function clientTimingNavigationSample(stored, loaded, env) {
    const origin = env.timeOrigin;
    const nav = env.nav;
    const paint = env.paint;
    const tapTo = (time) => clientTimingDuration(origin + Number(time) - stored.tap);
    const fcpMs = paint ? tapTo(paint.startTime) : void 0;
    const dclMs = nav ? tapTo(nav.domContentLoadedEventEnd) : void 0;
    const duration = fcpMs === void 0 ? dclMs : fcpMs;
    if (duration === void 0) {
      return null;
    }
    const sample = {
      v: clientTimingVersion,
      kind: "navigation",
      route: stored.route,
      basis: fcpMs === void 0 ? "dcl" : "fcp",
      duration_ms: duration
    };
    if (fcpMs !== void 0) {
      sample.fcp_ms = fcpMs;
    }
    if (nav) {
      if (nav.responseStart > 0) {
        sample.response_start_ms = tapTo(nav.responseStart);
        sample.response_download_ms = clientTimingDuration(nav.responseEnd - nav.responseStart);
      }
      if (nav.domContentLoadedEventEnd > 0) {
        sample.dom_content_loaded_ms = tapTo(nav.domContentLoadedEventEnd);
      }
      if (loaded && nav.loadEventEnd > 0) {
        sample.load_ms = tapTo(nav.loadEventEnd);
      }
    }
    return sample;
  }
  function clientTimingPaintEntry(perf) {
    if (typeof perf.getEntriesByType !== "function") {
      return null;
    }
    for (const entry of perf.getEntriesByType("paint")) {
      if (entry && entry.name === "first-contentful-paint") {
        return entry;
      }
    }
    return null;
  }
  function clientTimingNavigationEntry(perf) {
    if (typeof perf.getEntriesByType !== "function") {
      return null;
    }
    const entries = perf.getEntriesByType("navigation");
    return entries && entries.length > 0 ? entries[0] : null;
  }
  function initClientTiming(ctx2, options = {}) {
    const doc = options.doc ?? document;
    const win = options.win ?? window;
    const storage = options.storage !== void 0 ? options.storage : typeof sessionStorage === "undefined" ? null : sessionStorage;
    const perf = options.perf ?? performance;
    const nav = options.nav !== void 0 ? options.nav : typeof navigator === "undefined" || typeof navigator.sendBeacon !== "function" ? null : navigator;
    const state = createClientTimingState();
    const nowPerf = () => perf.now();
    const nowWall = () => Date.now();
    doc.addEventListener(
      "pointerdown",
      (event) => {
        if (typeof event.button === "number" && event.button !== 0) {
          return;
        }
        rememberClientTimingTap(state, event.target, nowPerf(), nowWall());
      },
      { capture: true, passive: true }
    );
    doc.addEventListener(
      "keydown",
      (event) => {
        if (event.metaKey || event.ctrlKey || event.altKey) {
          return;
        }
        const key = typeof event.key === "string" ? event.key : "";
        if (key.length !== 1 && key !== "Enter" && key !== " ") {
          return;
        }
        rememberClientTimingTap(state, event.target, nowPerf(), nowWall());
      },
      { capture: true }
    );
    ctx2.bus.on(
      "htmx:beforeRequest",
      (_event, detail) => {
        claimClientTimingRequest(state, detail, {
          requestAt: nowPerf(),
          wall: nowWall(),
          location: win.location
        });
      },
      { target: "body" }
    );
    ctx2.bus.on("htmx:afterSwap", (event, detail) => {
      const xhr = detail.xhr;
      const pending = xhr ? state.requests.get(xhr) : null;
      if (!pending) {
        return;
      }
      if (xhr && typeof xhr === "object") {
        state.requests.delete(xhr);
      }
      if (!isSettledElementLive(event.target)) {
        return;
      }
      afterNextPaint(() => {
        sendClientTiming(
          {
            v: clientTimingVersion,
            kind: "htmx",
            route: pending.route,
            basis: "swap-paint",
            duration_ms: clientTimingDuration(nowPerf() - pending.at),
            request_ms: clientTimingDuration(nowPerf() - pending.requestAt)
          },
          nav
        );
      });
    });
    ctx2.bus.on(
      "htmx:afterRequest",
      (_event, detail) => {
        const xhr = detail.xhr;
        if (xhr && typeof xhr === "object") {
          state.requests.delete(xhr);
        }
      },
      { target: "body" }
    );
    doc.addEventListener("click", (event) => {
      const clickEvent = event;
      if (clickEvent.defaultPrevented) {
        return;
      }
      if (clickEvent.button !== 0 || clickEvent.metaKey || clickEvent.ctrlKey || clickEvent.shiftKey || clickEvent.altKey) {
        return;
      }
      const target = isElement(clickEvent.target) ? clickEvent.target : null;
      const anchor = target ? target.closest("a[href]") : null;
      if (!anchor || anchor.hasAttribute("download")) {
        return;
      }
      const anchorTarget = anchor.getAttribute("target") || "";
      if (anchorTarget && anchorTarget !== "_self") {
        return;
      }
      if (anchor.closest("[hx-get], [hx-post], [hx-put], [hx-patch], [hx-delete], [hx-boost]")) {
        return;
      }
      const href = anchor.getAttribute("href") || "";
      const destination = clientTimingNavigationDestination(href, win.location.pathname, win.location);
      if (!destination) {
        return;
      }
      const at = takeClientTimingNavigationStart(state, anchor, nowPerf(), nowWall());
      try {
        storage?.setItem(
          clientTimingNavigationKey,
          JSON.stringify({
            at: perf.timeOrigin + at,
            wall: nowWall(),
            path: destination.path,
            route: destination.route
          })
        );
      } catch {
      }
    });
    const startNavigation = () => {
      const stored = readClientTimingNavigation({
        pathname: win.location.pathname,
        route: (pathname) => clientTimingRoute(pathname, win.location),
        now: nowWall(),
        timeOrigin: perf.timeOrigin,
        storage
      });
      if (!stored) {
        return;
      }
      let reported = false;
      const report = () => {
        if (reported) {
          return;
        }
        reported = true;
        const sample = clientTimingNavigationSample(stored, doc.readyState === "complete", {
          timeOrigin: perf.timeOrigin,
          nav: clientTimingNavigationEntry(perf),
          paint: clientTimingPaintEntry(perf)
        });
        if (sample) {
          sendClientTiming(sample, nav);
        }
      };
      if (doc.readyState === "complete") {
        report();
        return;
      }
      win.addEventListener("load", report, { once: true });
      setTimeout(report, 5e3);
    };
    if (doc.readyState === "loading") {
      doc.addEventListener("DOMContentLoaded", startNavigation, { once: true });
    } else {
      startNavigation();
    }
  }

  // web/client/features/telemetry/engagement.ts
  var engagementEndpoint = "/engagement";
  var engagementVersion = 1;
  var engagementIdleTimeoutMs = 3 * 60 * 1e3;
  var engagementFlushIntervalMs = 5 * 60 * 1e3;
  var engagementMaxBeaconActiveMs = 10 * 60 * 1e3;
  var engagementMaxPayloadBytes = 4e3;
  var engagementMaxDistinctTaps = 40;
  var engagementMaxTapCount = 200;
  var engagementActivityEvents = ["pointerdown", "touchstart", "scroll", "keydown"];
  function engagementBody(path, activeMS, taps) {
    if (typeof path !== "string" || !path.startsWith("/")) {
      return null;
    }
    const payload = {
      v: engagementVersion,
      path,
      active_ms: Math.max(0, Math.round(Number(activeMS) || 0)),
      taps
    };
    const body = JSON.stringify(payload);
    if (body.length > engagementMaxPayloadBytes) {
      return null;
    }
    return body;
  }
  function sendEngagement(path, activeMS, taps, nav) {
    try {
      const body = engagementBody(path, activeMS, taps);
      if (body === null) {
        return false;
      }
      if (!nav || typeof nav.sendBeacon !== "function") {
        return false;
      }
      nav.sendBeacon(engagementEndpoint, new Blob([body], { type: "application/json" }));
      return true;
    } catch {
      return false;
    }
  }
  function recordEngagementTap(taps, name) {
    if (typeof name !== "string" || !/^[a-z]+(?:-[a-z]+)*$/.test(name)) {
      return false;
    }
    const current = taps.get(name) || 0;
    if (current >= engagementMaxTapCount) {
      return false;
    }
    if (!taps.has(name) && taps.size >= engagementMaxDistinctTaps) {
      return false;
    }
    taps.set(name, current + 1);
    return true;
  }
  function isSelectElement(element) {
    return typeof HTMLSelectElement !== "undefined" ? element instanceof HTMLSelectElement : element.tagName === "SELECT";
  }
  function defaultEnvironment(overrides) {
    const doc = overrides.doc ?? document;
    const win = overrides.win ?? window;
    const nav = overrides.nav !== void 0 ? overrides.nav : typeof navigator === "undefined" || typeof navigator.sendBeacon !== "function" ? null : navigator;
    const now = overrides.now ?? (() => typeof performance !== "undefined" && typeof performance.now === "function" ? performance.now() : Date.now());
    const setTimer = overrides.setTimer ?? ((callback, ms) => setTimeout(callback, ms));
    const clearTimer = overrides.clearTimer ?? ((handle) => {
      clearTimeout(handle);
    });
    const location = overrides.location ?? win.location;
    const sendBeacon = overrides.sendBeacon ?? ((path, activeMS, taps) => void sendEngagement(path, activeMS, taps, nav));
    return { doc, win, nav, now, setTimer, clearTimer, location, sendBeacon };
  }
  function createEngagementTracker(overrides = {}) {
    const env = defaultEnvironment(overrides);
    let path = env.location.pathname;
    let activeMs = 0;
    let activeSince = null;
    let lastActivityAt = 0;
    let idleTimer = null;
    let flushTimer = null;
    let taps = /* @__PURE__ */ new Map();
    function clearIdleTimer() {
      if (idleTimer !== null) {
        env.clearTimer(idleTimer);
      }
      idleTimer = null;
    }
    function clearFlushTimer() {
      if (flushTimer !== null) {
        env.clearTimer(flushTimer);
      }
      flushTimer = null;
    }
    function recordTap(name) {
      recordEngagementTap(taps, name);
    }
    function flush() {
      if (activeSince !== null) {
        const now = env.now();
        activeMs += Math.max(0, now - activeSince);
        activeSince = now;
      }
      const currentActiveMs = activeMs;
      activeMs = 0;
      const tapCounts = {};
      for (const [name, count] of taps) {
        tapCounts[name] = count;
      }
      taps = /* @__PURE__ */ new Map();
      if (currentActiveMs <= 0 && Object.keys(tapCounts).length === 0) {
        return;
      }
      let remaining = currentActiveMs;
      let first = true;
      do {
        const chunk = Math.min(remaining, engagementMaxBeaconActiveMs);
        remaining -= chunk;
        env.sendBeacon(path, chunk, first ? tapCounts : {});
        first = false;
      } while (remaining > 0);
    }
    function stopActive(at) {
      if (activeSince === null) {
        return;
      }
      activeMs += Math.max(0, at - activeSince);
      activeSince = null;
    }
    function scheduleIdle() {
      clearIdleTimer();
      if (activeSince === null) {
        return;
      }
      const remaining = Math.max(0, lastActivityAt + engagementIdleTimeoutMs - env.now());
      idleTimer = env.setTimer(() => {
        idleTimer = null;
        if (activeSince === null) {
          return;
        }
        stopActive(lastActivityAt + engagementIdleTimeoutMs);
        clearFlushTimer();
        flush();
      }, remaining);
    }
    function scheduleFlush() {
      clearFlushTimer();
      if (activeSince === null) {
        return;
      }
      const elapsed = activeMs + Math.max(0, env.now() - activeSince);
      const remaining = Math.max(0, engagementFlushIntervalMs - elapsed);
      flushTimer = env.setTimer(() => {
        flushTimer = null;
        if (activeSince === null) {
          return;
        }
        flush();
        scheduleFlush();
      }, remaining);
    }
    function startActive(now) {
      if (activeSince !== null) {
        return;
      }
      activeSince = now;
      lastActivityAt = now;
      scheduleIdle();
      scheduleFlush();
    }
    function stopForHidden() {
      clearIdleTimer();
      clearFlushTimer();
      stopActive(env.now());
      flush();
    }
    function handleActivity() {
      if (env.doc.hidden) {
        return;
      }
      const now = env.now();
      if (activeSince === null) {
        startActive(now);
        return;
      }
      lastActivityAt = now;
      scheduleIdle();
    }
    function syncPath() {
      const next = env.location.pathname;
      if (next === path) {
        return;
      }
      const now = env.now();
      const wasActive = activeSince !== null;
      clearIdleTimer();
      clearFlushTimer();
      if (wasActive) {
        stopActive(now);
      }
      flush();
      path = next;
      if (wasActive && !env.doc.hidden) {
        startActive(now);
      }
    }
    function startTracking() {
      path = env.location.pathname;
      if (!env.doc.hidden) {
        startActive(env.now());
      }
      for (const eventName of engagementActivityEvents) {
        env.doc.addEventListener(eventName, handleActivity, { capture: true, passive: true });
      }
      for (const eventName of ["click", "change"]) {
        env.doc.addEventListener(
          eventName,
          (event) => {
            const target = isElement(event.target) ? event.target : null;
            const control = target ? target.closest("[data-track]") : null;
            if (!control || isSelectElement(control) !== (event.type === "change")) {
              return;
            }
            recordTap(control.getAttribute("data-track") || "");
          },
          { capture: true, passive: true }
        );
      }
      env.doc.addEventListener("visibilitychange", () => {
        if (env.doc.hidden) {
          stopForHidden();
          return;
        }
        startActive(env.now());
      });
      env.win.addEventListener("pagehide", stopForHidden);
      env.win.addEventListener("pageshow", (event) => {
        if (event.persisted && !env.doc.hidden) {
          path = env.location.pathname;
          startActive(env.now());
        }
      });
      env.win.addEventListener("popstate", syncPath);
    }
    return { startTracking, recordTap, handleActivity, flush, syncPath, stopForHidden };
  }
  function initEngagement(ctx2, overrides = {}) {
    const tracker = createEngagementTracker(overrides);
    const doc = overrides.doc ?? document;
    const start = () => {
      tracker.startTracking();
      ctx2.bus.on("htmx:afterSwap", () => {
        tracker.syncPath();
      });
      ctx2.bus.on("htmx:afterSettle", () => {
        tracker.syncPath();
      });
    };
    if (doc.readyState === "loading") {
      doc.addEventListener("DOMContentLoaded", start, { once: true });
    } else {
      start();
    }
    return {
      flushEngagement() {
        tracker.flush();
      }
    };
  }

  // web/client/features/theme.ts
  var themeCatalog = [
    { id: "paper-turf", label: "Paper & Turf", shortLabel: "Paper", colorScheme: "dark", themeColor: "#0f1e16" },
    { id: "redzone", label: "RedZone", shortLabel: "RedZone", colorScheme: "dark", themeColor: "#090a0c" },
    { id: "almanac", label: "90s Almanac", shortLabel: "Almanac", colorScheme: "light", themeColor: "#fff8e7" }
  ];
  var holidayThemeCatalog = [
    {
      id: "thanksgiving",
      label: "Thanksgiving",
      shortLabel: "Thanksgiving",
      colorScheme: "dark",
      themeColor: "#2a150c"
    },
    { id: "christmas", label: "Christmas", shortLabel: "Christmas", colorScheme: "dark", themeColor: "#7f1d1d" }
  ];
  var themeCookie = "pc_theme";
  var themeCookieMaxAgeSeconds = 31536e3;
  var holidayOffCookie = "pc_holiday_off";
  var holidayOffMaxAgeSeconds = 30 * 24 * 60 * 60;
  function applyTheme(theme, doc = document) {
    doc.documentElement.dataset.theme = theme.id;
    const schemeMeta = doc.querySelector('meta[name="color-scheme"]');
    if (schemeMeta) {
      schemeMeta.setAttribute("content", theme.colorScheme);
    }
    const colorMeta = doc.querySelector('meta[name="theme-color"]');
    if (colorMeta) {
      colorMeta.setAttribute("content", theme.themeColor);
    }
  }
  function selectTheme(input, doc = document) {
    const picker = input.closest("[data-theme-picker]");
    const themeID = input.getAttribute("data-theme-option") || "";
    const holidayKey = input.getAttribute("data-holiday-option") || "";
    const activeHolidayKey = picker ? picker.getAttribute("data-holiday-key") || "" : "";
    if (holidayKey) {
      const holiday = holidayThemeCatalog.find((theme) => theme.id === themeID);
      if (!holiday) {
        return;
      }
      applyTheme(holiday, doc);
      clearCookie(holidayOffCookie, { document: doc });
      return;
    }
    const permanent = themeCatalog.find((theme) => theme.id === themeID);
    if (!permanent) {
      return;
    }
    applyTheme(permanent, doc);
    setCookie(themeCookie, permanent.id, themeCookieMaxAgeSeconds, { document: doc });
    if (activeHolidayKey) {
      setCookie(holidayOffCookie, activeHolidayKey, holidayOffMaxAgeSeconds, { document: doc });
    }
  }
  function initTheme(_ctx, doc = document) {
    doc.addEventListener("change", (event) => {
      const target = event.target instanceof Element ? event.target : null;
      const themeOption = target ? target.closest("[data-theme-option]") : null;
      if (themeOption) {
        selectTheme(themeOption, doc);
      }
    });
  }

  // web/client/features/time.ts
  function formatTimeElement(element) {
    const iso = element.getAttribute("datetime");
    const when = parseLocalDate(iso);
    if (!when) {
      return;
    }
    element.textContent = formatLocalDate(when);
  }
  function formatTimes(root) {
    if (!root) {
      return;
    }
    if (root instanceof Element && root.matches("time[datetime]")) {
      formatTimeElement(root);
    }
    if (!root.querySelectorAll) {
      return;
    }
    for (const element of root.querySelectorAll("time[datetime]")) {
      formatTimeElement(element);
    }
  }
  function initTime(ctx2, doc = document) {
    ctx2.bus.on("htmx:afterSwap", (event) => {
      const swapRoot = swappedRoot(event);
      formatTimes(swapRoot);
    });
    ctx2.bus.on("htmx:oobAfterSwap", (event) => {
      formatTimes(swappedRoot(event));
    });
    if (doc.readyState === "loading") {
      doc.addEventListener("DOMContentLoaded", () => {
        formatTimes(doc);
      });
    } else {
      formatTimes(doc);
    }
  }

  // web/client/features/trail.ts
  var navigationTrailKey = "pc_trail";
  var navigationTrailLimit = 20;
  function trailURL(value) {
    if (typeof value !== "string" || !value.startsWith("/")) {
      return "";
    }
    if (value.includes("\\")) {
      return "";
    }
    if (value.charAt(1) === "/") {
      return "";
    }
    for (let i = 0; i < value.length; i += 1) {
      const code = value.charCodeAt(i);
      if (code < 32 || code === 127) {
        return "";
      }
    }
    return value;
  }
  function parseNavigationTrail(raw) {
    if (!raw) {
      return [];
    }
    const parsed = parseJSON(raw);
    if (!Array.isArray(parsed)) {
      return null;
    }
    const trail = [];
    for (const entry of parsed) {
      if (!isRecord(entry) || typeof entry.path !== "string" || typeof entry.url !== "string") {
        continue;
      }
      const url = trailURL(entry.url);
      if (!url || !entry.path.startsWith("/")) {
        continue;
      }
      trail.push({ path: entry.path, url });
    }
    return trail;
  }
  function readNavigationTrail(storage) {
    const raw = readSessionString(navigationTrailKey, null, storage);
    return parseNavigationTrail(raw);
  }
  function writeNavigationTrail(trail, storage) {
    writeSessionString(navigationTrailKey, JSON.stringify(trail), storage);
  }
  function clearNavigationTrail(storage) {
    removeSessionString(navigationTrailKey, storage);
  }
  function currentTrailScreen(location = window.location) {
    const pathname = location.pathname;
    const url = pathname + location.search;
    const path = pathname === "/build/bet" ? url : pathname;
    return { path, url };
  }
  function setBackHref(link, value) {
    const url = trailURL(value);
    if (!link || !url) {
      return false;
    }
    link.setAttribute("href", url);
    return true;
  }
  function initNavigationTrail(doc = document, location = window.location, storage) {
    const header = doc.querySelector("[data-app-header]");
    if (!header) {
      clearNavigationTrail(storage);
      return;
    }
    const back = header.querySelector("[data-back]");
    const current = currentTrailScreen(location);
    if (!back) {
      writeNavigationTrail([current], storage);
      return;
    }
    const trail = readNavigationTrail(storage);
    if (trail === null) {
      return;
    }
    if (doc.querySelector("[data-trail-skip]")) {
      const previous2 = trail[trail.length - 1];
      if (previous2 && previous2.path !== current.path) {
        setBackHref(back, previous2.url);
      }
      return;
    }
    const existing = trail.findIndex((entry) => entry.path === current.path);
    let previous;
    if (existing >= 0) {
      trail.length = existing + 1;
      trail[existing] = current;
      previous = existing > 0 ? trail[existing - 1] : null;
    } else {
      trail.push(current);
      if (trail.length > navigationTrailLimit) {
        trail.splice(0, trail.length - navigationTrailLimit);
      }
      previous = trail.length > 1 ? trail[trail.length - 2] : null;
    }
    writeNavigationTrail(trail, storage);
    if (previous) {
      setBackHref(back, previous.url);
    }
  }
  function updateNavigationTrailURL(doc = document, location = window.location, storage) {
    if (!doc.querySelector("[data-app-header]") || doc.querySelector("[data-trail-skip]")) {
      return;
    }
    const trail = readNavigationTrail(storage);
    if (!trail || trail.length === 0) {
      return;
    }
    const current = currentTrailScreen(location);
    const index = trail.findIndex((entry) => entry.path === current.path);
    if (index === -1 || trail[index].url === current.url) {
      return;
    }
    trail[index].url = current.url;
    writeNavigationTrail(trail, storage);
  }
  function initTrail(ctx2, doc = document, win = window, storage) {
    doc.addEventListener("click", (event) => {
      if (event.defaultPrevented || event.button !== 0 || event.metaKey || event.ctrlKey || event.shiftKey || event.altKey) {
        return;
      }
      const back = event.target instanceof Element ? event.target.closest("[data-back]") : null;
      if (!back || back.target && back.target !== "_self") {
        return;
      }
      const trail = readNavigationTrail(storage);
      if (!trail) {
        return;
      }
      const current = currentTrailScreen(win.location);
      const index = trail.findIndex((entry) => entry.path === current.path);
      if (index === -1) {
        return;
      }
      trail.length = index;
      writeNavigationTrail(trail, storage);
    });
    ctx2.bus.on("htmx:pushedIntoHistory", () => updateNavigationTrailURL(doc, win.location, storage), {
      target: "body"
    });
    win.addEventListener("pagehide", () => updateNavigationTrailURL(doc, win.location, storage));
    if (doc.readyState === "loading") {
      doc.addEventListener("DOMContentLoaded", () => initNavigationTrail(doc, win.location, storage), { once: true });
    } else {
      initNavigationTrail(doc, win.location, storage);
    }
  }

  // web/client/main.ts
  var ctx = { bus: createLifecycleBus() };
  var engagementHooks = null;
  initTime(ctx);
  initSheets(ctx, {
    resolveSheetTrigger: modalTriggerOutsideSearch,
    closeUniversalSearch
  });
  initServiceWorker();
  initPushFeature(ctx, {
    flushEngagement() {
      engagementHooks?.flushEngagement();
    }
  });
  initImages(ctx);
  initTheme(ctx);
  initShare(ctx, { copyText, sayCopied, loadHtml2Canvas });
  document.addEventListener("click", (event) => {
    const target = event.target instanceof Element ? event.target : null;
    if (!target) {
      return;
    }
    if (handleClipboardClick(target)) {
      return;
    }
    if (handleSheetClick(target)) {
      return;
    }
    if (handleShareClick(target)) {
      return;
    }
    closeGroupSwitcher(event);
    closeHelpPopovers(event);
  });
  initForms(ctx);
  initSandboxPhone(ctx);
  initSlipCreate(ctx);
  initBankroll(ctx);
  initBoost(ctx);
  engagementHooks = initEngagement(ctx);
  initClientTiming(ctx);
  initScrollState(ctx);
  initStakePreview(ctx, syncTrayBankroll);
  initOptimisticPicks(ctx);
  initRecord(ctx);
  initFeedback(ctx);
  initDock(ctx);
  initLivePanel(ctx);
  initLiveFlash(ctx);
  initLiveStream(ctx);
  initStrips(ctx);
  initTerms(ctx);
  initPlayPopovers(ctx);
  initSearch(ctx, showToast);
  initTrail(ctx);
  initSlipCharts(ctx);
  initRecordCharts(ctx);
  initResearch(ctx);
})();
