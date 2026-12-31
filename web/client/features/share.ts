// Share sheet: copy a slip link, render the slip card with the lazy
// html2canvas loader, and hand either to the browser's native share sheet when
// one exists.

import type { ClientContext } from "../core/context.ts";
import type { Html2Canvas } from "../core/globals.ts";
import { closeModalSheet, openModalSheet } from "../core/modal.ts";
import { hideClosedDetailsInClone } from "./html2canvas.ts";

export interface ShareHooks {
  copyText(text: string): Promise<boolean>;
  sayCopied(button: Element, label?: string): void;
  loadHtml2Canvas(): Promise<Html2Canvas | null>;
}

let shareHooks: ShareHooks | null = null;

export function resolveShareFeedback(button: Element | null | undefined, doc: Document = document): Element | null {
  const selector = button?.getAttribute("data-share-feedback");
  if (selector) {
    return doc.querySelector(selector);
  }
  return (
    doc.getElementById("slip-share-feedback") ||
    doc.getElementById("slip-share-dialog")?.querySelector("[data-share-feedback]") ||
    null
  );
}

export function setShareFeedback(message: string, feedbackElement?: Element | null, doc: Document = document): void {
  const dialog = doc.getElementById("slip-share-dialog");
  const feedback =
    feedbackElement || doc.getElementById("slip-share-feedback") || dialog?.querySelector("[data-share-feedback]");
  if (!feedback) {
    return;
  }
  feedback.textContent = message || "";
  feedback.classList.toggle("hidden", !message);
}

export function openShareSheet(
  trigger: Element,
  hooks: ShareHooks | null = shareHooks,
  doc: Document = document,
): void {
  const dialog = doc.getElementById("slip-share-dialog");
  if (!dialog) {
    return;
  }
  const title = trigger.getAttribute("data-share-title") || "";
  if (title) {
    dialog.dataset.shareTitle = title;
  }
  setShareFeedback("", undefined, doc);
  openModalSheet(dialog, trigger);
  void hooks?.loadHtml2Canvas();
}

export function closeShareSheet(doc: Document = document): void {
  closeModalSheet(doc.getElementById("slip-share-dialog"));
}

export function resolveShareURL(
  button: Element | null | undefined,
  doc: Document = document,
  origin: string = window.location.origin,
): string {
  const dialog = doc.getElementById("slip-share-dialog");
  const raw = button?.getAttribute("data-share-url") || dialog?.getAttribute("data-share-url") || "";
  if (!raw) {
    return "";
  }
  return new URL(raw, origin).href;
}

export function resolveShareTarget(button: Element | null | undefined, doc: Document = document): Element | null {
  const targetSelector = button?.getAttribute("data-share-target");
  return targetSelector ? doc.querySelector(targetSelector) : doc.getElementById("slip-share-card");
}

export function resolveShareFilename(button: Element | null | undefined): string {
  return button?.getAttribute("data-share-filename") || "slip.png";
}

export function resolveShareTitle(button: Element | null | undefined, doc: Document = document): string {
  const dialog = doc.getElementById("slip-share-dialog");
  return button?.getAttribute("data-share-title") || dialog?.dataset.shareTitle || "Sunday Parlay Club";
}

export async function shareSlipLink(
  button: Element,
  hooks: ShareHooks | null = shareHooks,
  doc: Document = document,
): Promise<void> {
  const url = resolveShareURL(button, doc);
  if (!url || !hooks) {
    return;
  }
  const title = resolveShareTitle(button, doc);

  if (typeof navigator.share === "function") {
    try {
      await navigator.share({ title, url });
      setShareFeedback("Shared link.", undefined, doc);
      return;
    } catch (err) {
      if (err instanceof Error && err.name === "AbortError") {
        return;
      }
    }
  }

  if (await hooks.copyText(url)) {
    hooks.sayCopied(button, "Link copied");
    setShareFeedback("Link copied to clipboard.", undefined, doc);
    return;
  }

  setShareFeedback("Could not copy link.", undefined, doc);
}

export function downloadBlob(blob: Blob, filename: string, doc: Document = document): void {
  const objectURL = URL.createObjectURL(blob);
  const link = doc.createElement("a");
  link.href = objectURL;
  link.download = filename;
  doc.body.append(link);
  link.click();
  link.remove();
  setTimeout(() => URL.revokeObjectURL(objectURL), 1000);
}

export async function shareSlipCardImage(
  button: HTMLElement & { disabled: boolean },
  hooks: ShareHooks | null = shareHooks,
  doc: Document = document,
): Promise<void> {
  const card = resolveShareTarget(button, doc);
  if (!card || button.disabled || !hooks) {
    return;
  }

  const feedback = resolveShareFeedback(button);
  button.disabled = true;
  setShareFeedback("Rendering card…", feedback, doc);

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
      onclone: hideClosedDetailsInClone,
    });
    const blob = await new Promise<Blob | null>((resolve) => canvas.toBlob(resolve, "image/png"));
    if (!blob) {
      setShareFeedback("Could not render card image.", feedback, doc);
      return;
    }

    const filename = resolveShareFilename(button);
    const title = resolveShareTitle(button, doc);
    const url = resolveShareURL(button, doc);

    if (
      typeof File === "function" &&
      typeof navigator.canShare === "function" &&
      typeof navigator.share === "function"
    ) {
      const file = new File([blob], filename, { type: "image/png" });
      const richPayload = url ? { files: [file], title, url } : { files: [file], title };
      const payload = navigator.canShare(richPayload)
        ? richPayload
        : navigator.canShare({ files: [file] })
          ? { files: [file] }
          : null;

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

export function initShare(ctx: ClientContext, hooks: ShareHooks): void {
  shareHooks = hooks;

  document.addEventListener("click", (event) => {
    const target = event.target instanceof Element ? event.target : null;
    if (!target) {
      return;
    }
    const shareOpenButton = target.closest("[data-share-open]");
    if (shareOpenButton) {
      openShareSheet(shareOpenButton);
      return;
    }
    if (target.closest("[data-close-share-sheet]")) {
      closeShareSheet();
      return;
    }
    const shareCopyButton = target.closest("[data-share-copy-link]");
    if (shareCopyButton) {
      void shareSlipLink(shareCopyButton);
      return;
    }
    const shareImageButton = target.closest("[data-share-card-image]");
    if (shareImageButton) {
      void shareSlipCardImage(shareImageButton as HTMLElement & { disabled: boolean });
      return;
    }
    if (target instanceof HTMLDialogElement && target.id === "slip-share-dialog") {
      closeShareSheet();
    }
  });
}
