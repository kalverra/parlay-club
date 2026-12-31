// Slip creation and management forms: mode toggle (one-off vs recurring),
// play mode and Versus presets, weekday shortcut chips, selected-game counts,
// delete confirmation, and the ticket research disclosure toggle.

import type { ClientContext } from "../core/context.ts";

export function updateSelectedGamesCount(form: HTMLFormElement): void {
  const counter = form.querySelector("[data-selected-games-count]");
  if (!counter) {
    return;
  }
  const checked = form.querySelectorAll('input[type="checkbox"][data-game-day]:checked').length;
  counter.textContent = `${checked} ${checked === 1 ? "game" : "games"} selected`;
}

export function syncManageSubmitState(form: HTMLFormElement): void {
  const ack = form.querySelector<HTMLInputElement>("[data-ack-recurring]");
  const submit = form.querySelector<HTMLButtonElement>("[data-manage-settings-submit]");
  if (ack && submit) {
    submit.disabled = !ack.checked;
  }
}

export function syncManageDeleteState(form: HTMLFormElement): void {
  const expected = (form.getAttribute("data-slip-name") || "").trim().toLowerCase();
  const input = form.querySelector<HTMLInputElement>("[data-delete-confirm-input]");
  const submit = form.querySelector<HTMLButtonElement>("[data-delete-submit]");
  if (!input || !submit) {
    return;
  }
  submit.disabled = input.value.trim().toLowerCase() !== expected;
}

export function initManageForms(root: Element | Document = document): void {
  const manageForm = root.querySelector<HTMLFormElement>("[data-slip-manage-form]");
  if (manageForm) {
    syncManageSubmitState(manageForm);
  }
  const deleteForm = root.querySelector<HTMLFormElement>("[data-slip-delete-form]");
  if (deleteForm) {
    syncManageDeleteState(deleteForm);
  }
}

export function initSlipCreate(ctx: ClientContext, doc: Document = document): void {
  doc.addEventListener("click", (event) => {
    const target = event.target instanceof Element ? event.target : null;
    if (!target) {
      return;
    }

    const playModeBtn = target.closest("[data-slip-play-mode-btn]");
    if (playModeBtn) {
      const form = playModeBtn.closest<HTMLFormElement>("[data-slip-create-form]");
      if (!form) {
        return;
      }
      const slipMode = playModeBtn.getAttribute("data-slip-play-mode-btn");
      const input = form.querySelector<HTMLInputElement>("[data-slip-play-mode-input]");
      if (input && slipMode) {
        input.value = slipMode;
      }
      for (const btn of form.querySelectorAll<HTMLElement>("[data-slip-play-mode-btn]")) {
        const active = btn.getAttribute("data-slip-play-mode-btn") === slipMode;
        btn.setAttribute("aria-pressed", active ? "true" : "false");
      }
      const versusPanel = form.querySelector<HTMLElement>("[data-slip-versus-panel]");
      if (versusPanel) {
        versusPanel.hidden = slipMode !== "versus";
      }
      return;
    }

    const presetBtn = target.closest("[data-versus-preset-btn]");
    if (presetBtn) {
      const form = presetBtn.closest<HTMLFormElement>("[data-slip-create-form]");
      if (!form) {
        return;
      }
      const rule = presetBtn.getAttribute("data-chance-rule") || "none";
      const minVal = presetBtn.getAttribute("data-chance-min") || "";
      const maxVal = presetBtn.getAttribute("data-chance-max") || "";
      const ruleSelect = form.querySelector<HTMLSelectElement>("[data-versus-rule-select]");
      const minInput = form.querySelector<HTMLInputElement>("[data-versus-min-input]");
      const maxInput = form.querySelector<HTMLInputElement>("[data-versus-max-input]");
      const bounds = form.querySelector<HTMLElement>("[data-versus-bounds]");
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
      for (const btn of form.querySelectorAll<HTMLElement>("[data-versus-preset-btn]")) {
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
      const form = modeBtn.closest<HTMLFormElement>("[data-slip-create-form]");
      if (!form) {
        return;
      }
      const mode = modeBtn.getAttribute("data-slip-mode-btn");
      const input = form.querySelector<HTMLInputElement>("[data-slip-mode-input]");
      if (input && mode) {
        input.value = mode;
      }
      for (const btn of form.querySelectorAll<HTMLElement>("[data-slip-mode-btn]")) {
        const active = btn.getAttribute("data-slip-mode-btn") === mode;
        btn.setAttribute("aria-pressed", active ? "true" : "false");
        btn.classList.toggle("bg-accent", active);
        btn.classList.toggle("text-accent-ink", active);
        btn.classList.toggle("text-ink-muted", !active);
      }
      for (const panel of form.querySelectorAll<HTMLElement>("[data-slip-mode-panel]")) {
        panel.hidden = panel.getAttribute("data-slip-mode-panel") !== mode;
      }
      return;
    }

    const shortcutBtn = target.closest("[data-slate-shortcut]");
    if (shortcutBtn) {
      const form = shortcutBtn.closest<HTMLFormElement>("[data-slip-create-form], [data-slip-manage-form]");
      if (!form) {
        return;
      }
      const key = shortcutBtn.getAttribute("data-slate-shortcut");
      const boxes = form.querySelectorAll<HTMLInputElement>('input[type="checkbox"][data-game-day]');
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
      const input = form && form.querySelector<HTMLInputElement>('input[name="stake"]');
      if (input) {
        input.value = stakePresetBtn.getAttribute("data-stake-preset") || "";
        input.dispatchEvent(new Event("input", { bubbles: true }));
      }
      return;
    }

    const bookPresetBtn = target.closest("[data-book-preset]");
    if (bookPresetBtn) {
      const form = bookPresetBtn.closest("#slip-wager");
      const input = form && form.querySelector<HTMLInputElement>('input[name="book"]');
      if (input) {
        input.value = bookPresetBtn.getAttribute("data-book-preset") || "";
        input.dispatchEvent(new Event("input", { bubbles: true }));
      }
      return;
    }

    const boostPresetBtn = target.closest("[data-boost-preset]");
    if (boostPresetBtn) {
      const form = boostPresetBtn.closest("#slip-wager");
      const input = form && form.querySelector<HTMLInputElement>('input[name="boost"]');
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
    const bounds = form && form.querySelector<HTMLElement>("[data-versus-bounds]");
    if (bounds) {
      bounds.hidden = (target as HTMLSelectElement).value === "none";
    }
  });

  doc.addEventListener("DOMContentLoaded", () => initManageForms(doc));
  ctx.bus.on("htmx:afterSwap", (event) =>
    initManageForms(event.target instanceof Element || event.target instanceof Document ? event.target : doc),
  );

  doc.addEventListener("input", (event) => {
    const target = event.target;
    if (!(target instanceof HTMLInputElement) || !target.matches("[data-delete-confirm-input]")) {
      return;
    }
    const form = target.closest<HTMLFormElement>("[data-slip-delete-form]");
    if (form) {
      syncManageDeleteState(form);
    }
  });

  doc.addEventListener("change", (event) => {
    const target = event.target;
    if (target instanceof HTMLSelectElement && target.matches("[data-manage-scope-select]")) {
      const form = target.closest("[data-slip-manage-form]");
      const panel = form && form.querySelector<HTMLElement>("[data-manage-custom-games]");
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
      const form = input.closest<HTMLFormElement>("[data-slip-manage-form]");
      if (form) {
        syncManageSubmitState(form);
      }
      return;
    }
    if (!input.matches('input[type="checkbox"][data-game-day]')) {
      return;
    }
    const form = input.closest<HTMLFormElement>("[data-slip-create-form], [data-slip-manage-form]");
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
    const drawer = row ? row.querySelector<HTMLElement>("[data-bet-preview-drawer]") : null;
    if (!drawer) {
      return;
    }
    const isOpen = toggle.getAttribute("aria-expanded") === "true";
    toggle.setAttribute("aria-expanded", isOpen ? "false" : "true");
    drawer.hidden = isOpen;
  });
}
