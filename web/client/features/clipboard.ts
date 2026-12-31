// Clipboard helpers for invite links and nudges, plus the click wiring for
// their buttons. Copying text prefers the asynchronous clipboard API and falls
// back to a hidden textarea for browsers that refuse it.

import type { ClientContext } from "../core/context.ts";
import { formatLocalDate, parseLocalDate } from "../core/time.ts";

// Copies text with the clipboard API, falling back to a hidden textarea for
// browsers that refuse it.
export async function copyText(text: string, doc: Document = document): Promise<boolean> {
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
    let copied: boolean;
    try {
      copied = doc.execCommand("copy");
    } catch {
      copied = false;
    }
    area.remove();
    return copied;
  }
}

// Copies an invite link from its read-only input, then briefly says so.
export async function copyInvite(button: Element, doc: Document = document): Promise<void> {
  const selector = button.getAttribute("data-copy-target");
  const source = selector ? doc.querySelector<HTMLInputElement>(selector) : null;
  if (!source) {
    return;
  }

  if (!(await copyText(source.value, doc))) {
    return;
  }

  sayCopied(button);
}

// Flips a button's label to "Copied" for a moment, then puts it back.
export function sayCopied(button: Element, label = "Copied"): void {
  const original = button.textContent;
  button.textContent = label;
  setTimeout(() => {
    button.textContent = original;
  }, 1500);
}

// A nudge shares a short message with the person the slip waits on. The message
// reads in the sender's zone and carries an absolute link, so the server sends
// only its parts.
export function nudgeMessage(button: Element, origin: string = window.location.origin): string {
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

// Opens the share sheet when the browser has one, otherwise copies the nudge.
export async function shareNudge(button: Element): Promise<void> {
  const message = nudgeMessage(button);

  if (navigator.share) {
    try {
      await navigator.share({ text: message });
    } catch {
      // Dismissing the share sheet is not a failure worth a second prompt.
    }
    return;
  }

  if (await copyText(message)) {
    sayCopied(button, "Nudge copied");
  }
}

export function initClipboard(_ctx: ClientContext, doc: Document = document): void {
  doc.addEventListener("click", (event) => {
    const target = event.target instanceof Element ? event.target : null;
    if (!target) {
      return;
    }
    const copyButton = target.closest("[data-copy-target]");
    if (copyButton) {
      void copyInvite(copyButton, doc);
      return;
    }
    const nudgeButton = target.closest("[data-nudge]");
    if (nudgeButton) {
      void shareNudge(nudgeButton);
    }
  });
}
