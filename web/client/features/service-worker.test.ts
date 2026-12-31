import assert from "node:assert/strict";
import { test } from "node:test";

import { initServiceWorker } from "./service-worker.ts";

void test("initServiceWorker skips browsers without a service worker", () => {
  const listeners: string[] = [];
  const win = {
    navigator: {},
    addEventListener(type: string) {
      listeners.push(type);
    },
  };
  initServiceWorker(win as unknown as Window);
  assert.deepEqual(listeners, []);
});

void test("initServiceWorker registers /sw.js on load and swallows registration errors", async () => {
  const listeners = new Map<string, () => void>();
  const registered: string[] = [];
  let rejected = false;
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
  const win = {
    navigator: nav,
    addEventListener(type: string, listener: () => void) {
      listeners.set(type, listener);
    },
  };
  initServiceWorker(win as unknown as Window);
  assert.ok(listeners.has("load"));
  listeners.get("load")?.();
  await Promise.resolve();
  assert.deepEqual(registered, ["/sw.js"]);
  assert.equal(rejected, true);
});
