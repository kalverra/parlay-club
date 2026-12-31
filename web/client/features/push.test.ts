import assert from "node:assert/strict";
import { test } from "node:test";

import type { ClientContext } from "../core/context.ts";
import { FakeDocument, FakeElement } from "../core/fake-dom.ts";
import type { StorageLike } from "../core/storage.ts";
import { withGlobals } from "../core/test-globals.ts";
import {
  dismissPushPrompt,
  errorMessage,
  initPushFeature,
  isPushPromptDismissed,
  pushIsIOS,
  pushIsStandalone,
  pushKeyBytes,
  pushPromptDismissKey,
  pushPromptDismissWindowMs,
  pushRedirected,
  pushSupported,
} from "./push.ts";

function memoryStorage(): StorageLike & { data: Map<string, string> } {
  const data = new Map<string, string>();
  return {
    data,
    getItem: (key) => data.get(key) ?? null,
    setItem: (key, value) => {
      data.set(key, value);
    },
    removeItem: (key) => {
      data.delete(key);
    },
  };
}

void test("pushKeyBytes decodes base64url VAPID keys with padding", () => {
  assert.deepEqual([...pushKeyBytes("AQID")], [1, 2, 3]);
  assert.deepEqual([...pushKeyBytes("AQI")], [1, 2]);
  assert.deepEqual([...pushKeyBytes("-_8")], [251, 255]);
});

void test("isPushPromptDismissed honors the seven-day window and invalid storage", () => {
  const storage = memoryStorage();
  const now = 1_000_000;
  assert.equal(isPushPromptDismissed(now, storage), false);
  dismissPushPrompt(now, storage);
  assert.equal(storage.data.get(pushPromptDismissKey), String(now + pushPromptDismissWindowMs));
  assert.equal(isPushPromptDismissed(now + 1, storage), true);
  assert.equal(isPushPromptDismissed(now + pushPromptDismissWindowMs, storage), false);

  storage.setItem(pushPromptDismissKey, "not-a-number");
  assert.equal(isPushPromptDismissed(now, storage), false);
  assert.equal(isPushPromptDismissed(now, memoryStorage()), false);
});

void test("push capability guards cover support, iOS, and standalone", () => {
  const win = {
    isSecureContext: true,
    navigator: { standalone: true },
    matchMedia: () => ({ matches: false }),
  };
  const nav = {
    userAgent: "Mozilla/5.0 (iPhone)",
    platform: "iPhone",
    maxTouchPoints: 5,
  };
  const supportedWin = {
    ...win,
    Notification: function Notification() {},
    PushManager: function PushManager() {},
  };
  const supportedNav = { ...nav, serviceWorker: {} };
  assert.equal(pushSupported(supportedWin as unknown as Window, supportedNav as unknown as Navigator), true);
  assert.equal(pushSupported(win as unknown as Window, supportedNav as unknown as Navigator), false);
  assert.equal(pushIsIOS(nav as unknown as Navigator), true);
  assert.equal(
    pushIsIOS({ userAgent: "desktop", platform: "MacIntel", maxTouchPoints: 1 } as unknown as Navigator),
    false,
  );
  assert.equal(pushIsStandalone(win as unknown as Window), true);
  assert.equal(pushIsStandalone({ navigator: {}, matchMedia: () => ({ matches: false }) } as unknown as Window), false);
});

void test("pushRedirected recognizes only the sign-in redirect sentinel", () => {
  assert.equal(pushRedirected(new Error("redirected to sign-in")), true);
  assert.equal(pushRedirected({ message: "redirected to sign-in" }), true);
  assert.equal(pushRedirected(new Error("nope")), false);
  assert.equal(pushRedirected(undefined), false);
  assert.equal(errorMessage(new Error("bad")), "bad");
  assert.equal(errorMessage("bad"), "bad");
});

void test("logout flushes engagement before submitting the plain form", async () => {
  const doc = new FakeDocument();
  const form = new FakeElement("FORM");
  form.setAttribute("data-logout-form", "");
  doc.body.appendChild(form);
  const order: string[] = [];
  let prevented = false;
  const hooks = {
    flushEngagement() {
      order.push("flush");
    },
  };

  withGlobals(
    {
      document: doc,
      window: { isSecureContext: false },
      navigator: {},
      Element: FakeElement,
      sessionStorage: memoryStorage(),
    },
    () => {
      // Avoid the browser's navigation when the plain form submits.
      form.submit = () => {
        order.push("submit");
      };
      initPushFeature({ bus: { on: () => () => {} } }, hooks, doc as unknown as Document);
      const listener = form.listeners.get("submit")?.[0];
      assert.ok(listener);
      listener({
        preventDefault() {
          prevented = true;
        },
      } as unknown as Event);
    },
  );
  await Promise.resolve();
  await Promise.resolve();
  assert.equal(prevented, true);
  assert.deepEqual(order, ["flush", "submit"]);
});

void test("unsupported push cards explain the browser state", () => {
  const doc = new FakeDocument();
  const card = new FakeElement("DIV");
  card.setAttribute("data-push-card", "");
  const state = new FakeElement("P");
  state.setAttribute("data-push-state", "");
  card.append(state);
  doc.body.appendChild(card);
  const ctx: ClientContext = { bus: { on: () => () => {} } };
  withGlobals(
    {
      document: doc,
      window: { isSecureContext: false, matchMedia: () => ({ matches: false }), navigator: {} },
      navigator: { userAgent: "desktop", platform: "Linux", maxTouchPoints: 0 },
      Element: FakeElement,
    },
    () => {
      initPushFeature(ctx, { flushEngagement: () => {} }, doc as unknown as Document);
    },
  );
  assert.equal(card.hidden, false);
  assert.equal(card.dataset.pushReady, "true");
  assert.equal(state.textContent, "This browser doesn't support notifications.");
});
