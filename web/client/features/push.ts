// Push notifications. The profile card reads the browser's own state, because a
// subscription belongs to one device, not to the account. The server only
// stores endpoints and sends to them.

import type { ClientContext } from "../core/context.ts";
import {
  readLocalString,
  readSessionString,
  removeSessionString,
  writeLocalString,
  writeSessionString,
} from "../core/storage.ts";
import type { StorageLike } from "../core/storage.ts";
import { showToast } from "../core/toast.ts";

export interface PushHooks {
  flushEngagement(): void;
}

export interface PushPromptElement extends HTMLElement {
  _refreshPushPrompt?: () => Promise<void>;
}

export const pushPromptDismissKey = "pc_push_prompt_dismissed_until";
export const pushPromptDismissWindowMs = 7 * 24 * 60 * 60 * 1000;
export const pushSyncedSessionKey = "pc_push_synced";

export function pushSupported(win: Window = window, nav: Navigator = navigator): boolean {
  return win.isSecureContext && "serviceWorker" in nav && "Notification" in win && "PushManager" in win;
}

export function pushIsIOS(nav: Navigator = navigator): boolean {
  return /iPad|iPhone|iPod/.test(nav.userAgent) || (nav.platform === "MacIntel" && nav.maxTouchPoints > 1);
}

export function pushIsStandalone(win: Window = window): boolean {
  return win.navigator.standalone === true || win.matchMedia("(display-mode: standalone)").matches;
}

// pushKeyBytes turns the base64url VAPID key into the byte array subscribe
// wants.
export function pushKeyBytes(value: string): Uint8Array<ArrayBuffer> {
  const padding = "=".repeat((4 - (value.length % 4)) % 4);
  const base64 = (value + padding).replace(/-/g, "+").replace(/_/g, "/");
  const raw = atob(base64);
  return Uint8Array.from(raw, (character) => character.charCodeAt(0));
}

// pushFetch calls a push route with the header CSRF needs. An expired session
// comes back as HX-Redirect, so the card sends the browser to sign-in instead
// of showing a state the server never accepted.
async function pushFetch(method: string, path: string, payload?: unknown): Promise<Response> {
  const response = await fetch(path, {
    method,
    credentials: "same-origin",
    headers: { "HX-Request": "true", "Content-Type": "application/json" },
    body: payload === undefined ? undefined : JSON.stringify(payload),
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

export function errorMessage(error: unknown): string {
  return error instanceof Error ? error.message : String(error);
}

export function pushRedirected(error: unknown): boolean {
  return (
    String(error && typeof error === "object" && "message" in error ? error.message : undefined) ===
    "redirected to sign-in"
  );
}

// pushRegistration waits for the worker this page registered on load, with a
// timeout so a browser that refuses workers does not leave the card checking
// forever.
function pushRegistration(): Promise<ServiceWorkerRegistration> {
  return Promise.race([
    navigator.serviceWorker.ready,
    new Promise<ServiceWorkerRegistration>((_, reject) => {
      setTimeout(() => reject(new Error("The service worker did not start.")), 5000);
    }),
  ]);
}

function bindPushCard(card: HTMLElement): void {
  const publicKey = card.dataset.publicKey || "";
  const stateText = card.querySelector("[data-push-state]");
  const installHint = card.querySelector<HTMLElement>("[data-push-install-hint]");
  const deniedHint = card.querySelector<HTMLElement>("[data-push-denied-hint]");
  const onButton = card.querySelector<HTMLButtonElement>("[data-push-on]");
  const offButton = card.querySelector<HTMLButtonElement>("[data-push-off]");
  const testButton = card.querySelector<HTMLButtonElement>("[data-push-test]");

  const show = (element: HTMLElement | null, visible: boolean) => {
    if (element) {
      element.hidden = !visible;
    }
  };
  const setState = (text: string) => {
    if (stateText) {
      stateText.textContent = text;
    }
  };
  const setBusy = (busy: boolean) => {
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
      needsInstall ? "Install the app to turn on notifications." : "This browser doesn't support notifications.",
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

      // Denied hides the switch that would ask again, but a subscription made
      // before the block can still be turned off.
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
    // eslint-disable-next-line @typescript-eslint/no-misused-promises -- async handler catches its own errors
    onButton.addEventListener("click", async () => {
      setBusy(true);
      try {
        // The permission prompt only works inside the tap, so it comes before
        // any other await.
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
            applicationServerKey: pushKeyBytes(publicKey),
          });
          created = true;
        }

        try {
          await pushFetch("POST", "/push/subscription", subscription.toJSON());
        } catch (error) {
          // The server never stored this device, so drop the browser's copy
          // rather than let the card show On with nothing behind it.
          if (created) {
            await subscription.unsubscribe().catch(() => {});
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
    // eslint-disable-next-line @typescript-eslint/no-misused-promises -- async handler catches its own errors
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
    // eslint-disable-next-line @typescript-eslint/no-misused-promises -- async handler catches its own errors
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

// Signing out on a shared phone must stop the next person's slips from landing
// on it. The browser drops its subscription first, then the plain form posts.
function bindLogoutForm(form: HTMLFormElement, hooks: PushHooks): void {
  // eslint-disable-next-line @typescript-eslint/no-misused-promises -- async handler catches its own errors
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
      // Sign-out never waits on the push service or the network.
    }

    // The response to this post clears the session before pagehide fires, so
    // send the sign-out tap and this screen's time while still signed in.
    hooks.flushEngagement();
    form.submit();
  });
}

export function isPushPromptDismissed(now: number = Date.now(), storage?: StorageLike | null): boolean {
  const raw = readLocalString(pushPromptDismissKey, null, storage);
  if (!raw) {
    return false;
  }
  const until = Number(raw);
  return Number.isFinite(until) && now < until;
}

export function dismissPushPrompt(now: number = Date.now(), storage?: StorageLike | null): void {
  writeLocalString(pushPromptDismissKey, String(now + pushPromptDismissWindowMs), storage);
}

async function resyncPushSubscription(subscription: PushSubscription): Promise<void> {
  if (readSessionString(pushSyncedSessionKey, null) !== "1") {
    try {
      await pushFetch("POST", "/push/subscription", subscription.toJSON());
      writeSessionString(pushSyncedSessionKey, "1");
    } catch {
      // Silent background resync; the next session will retry.
    }
  }
}

function bindPushPrompt(prompt: PushPromptElement): void {
  const publicKey = prompt.dataset.publicKey || "";
  const copy = prompt.querySelector<HTMLElement>("[data-push-prompt-copy]");
  const iosHint = prompt.querySelector<HTMLElement>("[data-push-prompt-ios]");
  const onButton = prompt.querySelector<HTMLButtonElement>("[data-push-prompt-on]");
  const dismissButton = prompt.querySelector<HTMLButtonElement>("[data-push-prompt-dismiss]");

  const setBusy = (busy: boolean) => {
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
    // eslint-disable-next-line @typescript-eslint/no-misused-promises -- async handler catches its own errors
    onButton.addEventListener("click", async () => {
      setBusy(true);
      try {
        // The permission prompt only works inside the tap, so it comes before
        // any other await.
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
            applicationServerKey: pushKeyBytes(publicKey),
          });
          created = true;
        }

        try {
          await pushFetch("POST", "/push/subscription", subscription.toJSON());
        } catch (error) {
          if (created) {
            await subscription.unsubscribe().catch(() => {});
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

function initPushPrompt(): void {
  const prompt = document.querySelector<PushPromptElement>("[data-push-prompt]");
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

function initPush(root: Element | Document | null, hooks: PushHooks): void {
  if (!root) {
    return;
  }

  const cards: HTMLElement[] = [];
  if (root instanceof Element && root.matches("[data-push-card]")) {
    cards.push(root as HTMLElement);
  }
  if (root.querySelectorAll) {
    cards.push(...root.querySelectorAll<HTMLElement>("[data-push-card]"));
  }
  for (const card of cards) {
    if (card.dataset.pushReady === "true") {
      continue;
    }
    card.dataset.pushReady = "true";
    bindPushCard(card);
  }

  initPushPrompt();

  const forms: HTMLFormElement[] = [];
  if (root instanceof Element && root.matches("[data-logout-form]")) {
    forms.push(root as HTMLFormElement);
  }
  if (root.querySelectorAll) {
    forms.push(...root.querySelectorAll<HTMLFormElement>("[data-logout-form]"));
  }
  for (const form of forms) {
    if (form.dataset.pushReady === "true") {
      continue;
    }
    form.dataset.pushReady = "true";
    bindLogoutForm(form, hooks);
  }
}

export function initPushFeature(ctx: ClientContext, hooks: PushHooks, doc: Document = document): void {
  if (doc.readyState === "loading") {
    doc.addEventListener("DOMContentLoaded", () => initPush(doc, hooks));
  } else {
    initPush(doc, hooks);
  }

  ctx.bus.on("htmx:afterSwap", (_event, detail) => {
    initPush(detail.target || doc, hooks);
  });
}
