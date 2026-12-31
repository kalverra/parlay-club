import assert from "node:assert/strict";
import { test } from "node:test";

import { withGlobals } from "../core/test-globals.ts";
import { createLiveFlashState, rememberLiveValues, snapshotLiveValues, takeLiveValues } from "./live-flash.ts";

class FakeElement {
  id = "";
  isConnected = true;
  nodeType = 1;
  values: Array<{ key: string | null; text: string }>;

  constructor(values: Array<{ key: string | null; text: string }> = []) {
    this.values = values;
  }

  querySelectorAll(selector: string) {
    if (selector !== "[data-live-key]") {
      return [];
    }
    return this.values.map((value) => ({
      getAttribute(name: string) {
        return name === "data-live-key" ? value.key : null;
      },
      textContent: value.text,
    }));
  }
}

void test("snapshotLiveValues keeps the first value for each trimmed key", () => {
  const root = new FakeElement([
    { key: "score", text: " 14-7 " },
    { key: "score", text: "21-7" },
    { key: "clock", text: " 4:12 " },
    { key: null, text: "ignored" },
    { key: "", text: "ignored" },
  ]);
  assert.deepEqual(
    [...(snapshotLiveValues(root as unknown as Element) ?? [])],
    [
      ["score", "14-7"],
      ["clock", "4:12"],
    ],
  );
  assert.deepEqual(snapshotLiveValues(null), new Map());
});

void test("rememberLiveValues and takeLiveValues pair by id and honor the TTL", () => {
  const target = new FakeElement([{ key: "score", text: "14-7" }]);
  target.id = "slip-panel";
  const state = createLiveFlashState();
  withGlobals({ Element: FakeElement }, () => {
    rememberLiveValues(state, target as unknown as Element, 1000);
    assert.equal(state.snapshots.length, 1);
    assert.equal(takeLiveValues(state, target as unknown as Element, 2000)?.get("score"), "14-7");
    assert.equal(state.snapshots.length, 0);
    assert.equal(takeLiveValues(state, target as unknown as Element, 2000), null);

    rememberLiveValues(state, target as unknown as Element, 1000);
    assert.equal(takeLiveValues(state, target as unknown as Element, 11_000), null);
    assert.equal(state.snapshots.length, 0, "expired snapshots are dropped");

    rememberLiveValues(state, null, 1000);
    assert.equal(state.snapshots.length, 0, "missing targets are not remembered");
  });
});
