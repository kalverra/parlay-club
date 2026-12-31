import assert from "node:assert/strict";
import { test } from "node:test";

import { withGlobals } from "../core/test-globals.ts";
import { initServiceWorker } from "./service-worker.ts";

void test("initServiceWorker skips browsers without a service worker", () => {
  const listeners: string[] = [];
  const win = {
    addEventListener(type: string) {
      listeners.push(type);
    },
  };
  withGlobals({ navigator: {} }, () => {
    initServiceWorker(win as unknown as Window);
  });
  assert.deepEqual(listeners, []);
});

void test("initServiceWorker registers /sw.js on load and swallows registration errors", async () => {
  const listeners = new Map<string, () => void>();
  const registered: string[] = [];
  let rejected = false;
  const win = {
    addEventListener(type: string, listener: () => void) {
      listeners.set(type, listener);
    },
  };
  const nav = {
    serviceWorker: {
      register(path: string) {
        registered.push(path);
        return Promise.reject(new Error("refused")).catch(() => {
          rejected = true;
        });
      },
    },
  };
  await withGlobals({ navigator: nav }, async () => {
    initServiceWorker(win as unknown as Window);
    assert.ok(listeners.has("load"));
    listeners.get("load")?.();
    await Promise.resolve();
  });
  assert.deepEqual(registered, ["/sw.js"]);
  assert.equal(rejected, true);
});
