// Stake preview: one ticket has two faces, the dock's stub and the sheet's
// hero. A stake chip tapped in the sheet updates every payout container in the
// document so both faces always print the same stake and profit.

import type { ClientContext } from "../core/context.ts";
import { swappedRoot } from "../core/dom.ts";
import { readSessionNumber, writeSessionNumber } from "../core/storage.ts";
import type { StorageLike } from "../core/storage.ts";

export const PREVIEW_STAKE_STORAGE_KEY = "pc_preview_stake";
const PAYOUT_CHIP_ACTIVE = ["border-accent", "bg-accent", "text-accent-ink"];
const PAYOUT_CHIP_IDLE = [
  "border-line-strong",
  "bg-surface",
  "text-ink-muted",
  "hover:border-ink-muted",
  "hover:text-ink",
];

export type PreviewBankrollSync = (container: Element, stake: number) => void;

export function formatPreviewDollars(amount: number): string {
  if (!Number.isFinite(amount) || amount < 0) {
    return "";
  }
  const cents = Math.round(amount * 100);
  if (cents % 100 === 0) {
    return `$${Math.trunc(cents / 100)}`;
  }
  return `$${(cents / 100).toFixed(2)}`;
}

export function readSavedPreviewStake(storage?: StorageLike | null): number | null {
  const parsed = readSessionNumber(PREVIEW_STAKE_STORAGE_KEY, null, storage);
  return parsed !== null && parsed > 0 ? parsed : null;
}

export function savePreviewStake(stake: number, storage?: StorageLike | null): void {
  writeSessionNumber(PREVIEW_STAKE_STORAGE_KEY, stake, storage);
}

export function setPayoutChipState(container: Element, activeStake: number): void {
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

export function updatePayoutContainer(
  container: Element,
  stake: number,
  syncBankroll?: PreviewBankrollSync | null,
): void {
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

export function applyPreviewStake(
  container: Element | null,
  stake: number,
  syncBankroll?: PreviewBankrollSync | null,
  doc: Document = document,
): void {
  const containers: Element[] = [];
  if (container instanceof Element) {
    containers.push(container);
  }
  doc.querySelectorAll<HTMLElement>("[data-payout]").forEach((el) => {
    if (!containers.includes(el)) {
      containers.push(el);
    }
  });
  containers.forEach((el) => updatePayoutContainer(el, stake, syncBankroll));
}

export function restoreTrayPayoutStake(
  root: Element | Document | null,
  syncBankroll?: PreviewBankrollSync | null,
  doc: Document = document,
  storage?: StorageLike | null,
): void {
  const stake = readSavedPreviewStake(storage);
  if (!stake) {
    return;
  }
  const scope: ParentNode = root instanceof Element || root instanceof Document ? root : doc;
  const containers: Element[] = [];
  if (root instanceof Element && root.matches("[data-payout]")) {
    containers.push(root);
  }
  scope.querySelectorAll<HTMLElement>("[data-payout]").forEach((container) => {
    if (!containers.includes(container)) {
      containers.push(container);
    }
  });
  containers.forEach((container) => updatePayoutContainer(container, stake, syncBankroll));
}

export function initStakePreview(ctx: ClientContext, syncBankroll?: PreviewBankrollSync | null): void {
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

  ctx.bus.on("htmx:afterSwap", (event) => {
    restoreTrayPayoutStake(swappedRoot(event), syncBankroll);
  });
}
