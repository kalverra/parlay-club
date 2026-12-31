import assert from "node:assert/strict";
import { test } from "node:test";

import { withGlobals } from "../core/test-globals.ts";
import { anyOtherDialogOpen, isEditableShortcutTarget, universalSearchURLWithLiveBoost } from "./search.ts";

interface FakePickState {
  querySelector(selector: string): { value: string } | null;
}

function fakePickState(values: Record<string, string>): FakePickState {
  return {
    querySelector(selector: string) {
      const match = /^input\[name="([^"]+)"\]$/.exec(selector);
      if (!match) {
        return null;
      }
      const value = values[match[1]];
      return value === undefined ? null : { value };
    },
  };
}

function withSearchGlobals<T>(pickState: FakePickState | null, run: () => T): T {
  return withGlobals(
    {
      document: {
        getElementById(id: string) {
          return id === "pick-state" ? pickState : null;
        },
      },
      window: { location: { origin: "https://app.test" } },
    },
    run,
  );
}

void test("universalSearchURLWithLiveBoost leaves empty and pick-less URLs alone", () => {
  withSearchGlobals(fakePickState({ bb: "draftkings" }), () => {
    assert.equal(universalSearchURLWithLiveBoost(""), "");
    assert.equal(universalSearchURLWithLiveBoost("http://[::1"), "http://[::1");
  });
  withSearchGlobals(null, () => {
    assert.equal(universalSearchURLWithLiveBoost("/search?q=Chiefs&bb=old"), "/search?q=Chiefs&bb=old");
  });
});

void test("universalSearchURLWithLiveBoost updates the query and the return path", () => {
  const from = "/slips/7?tab=legs&bb=old&bp=10&q=x";
  const raw = `/search?q=Chiefs&from=${encodeURIComponent(from)}&bb=old&bp=10&bt=9`;
  const pickState = fakePickState({
    bb: "  draftkings  ",
    bp: "25",
    bt: "",
    bl: "",
    bo: "",
    blo: "",
    bg: "",
  });

  withSearchGlobals(pickState, () => {
    const result = universalSearchURLWithLiveBoost(raw);
    const parsed = new URL(result, "https://app.test");
    assert.equal(parsed.pathname, "/search");
    assert.equal(parsed.searchParams.get("q"), "Chiefs");
    assert.equal(parsed.searchParams.get("bb"), "draftkings");
    assert.equal(parsed.searchParams.get("bp"), "25");
    assert.equal(parsed.searchParams.get("bt"), null);
    assert.deepEqual(parsed.searchParams.getAll("bb"), ["draftkings"]);

    const returned = new URL(parsed.searchParams.get("from") || "", "https://app.test");
    assert.equal(returned.pathname, "/slips/7");
    assert.equal(returned.searchParams.get("tab"), "legs");
    assert.equal(returned.searchParams.get("q"), "x");
    assert.equal(returned.searchParams.get("bb"), "draftkings");
    assert.equal(returned.searchParams.get("bp"), "25");
    assert.equal(returned.searchParams.get("bt"), null);
    assert.deepEqual(returned.searchParams.getAll("bb"), ["draftkings"]);
  });
});

void test("universalSearchURLWithLiveBoost removes boost fields when the pick state clears them", () => {
  const raw = "/search?q=Chiefs&bb=old&bp=10&from=%2Fgroups%2F1%2Fweek%3Fbb%3Dold%26tab%3Dweek";
  const pickState = fakePickState({ bb: "", bp: "" });

  withSearchGlobals(pickState, () => {
    const parsed = new URL(universalSearchURLWithLiveBoost(raw), "https://app.test");
    assert.equal(parsed.searchParams.get("q"), "Chiefs");
    assert.equal(parsed.searchParams.has("bb"), false);
    assert.equal(parsed.searchParams.has("bp"), false);
    const returned = new URL(parsed.searchParams.get("from") || "", "https://app.test");
    assert.equal(returned.searchParams.get("tab"), "week");
    assert.equal(returned.searchParams.has("bb"), false);
  });
});

void test("universalSearchURLWithLiveBoost keeps an unparseable return path", () => {
  const raw = "/search?q=Chiefs&bb=old&from=http%3A%2F%2F%5Bbad";
  withSearchGlobals(fakePickState({ bb: "draftkings" }), () => {
    const parsed = new URL(universalSearchURLWithLiveBoost(raw), "https://app.test");
    assert.equal(parsed.searchParams.get("bb"), "draftkings");
    assert.equal(parsed.searchParams.get("from"), "http://[bad");
  });
});

void test("isEditableShortcutTarget only guards editable controls", () => {
  class FakeTarget {
    editable: boolean;
    constructor(editable: boolean) {
      this.editable = editable;
    }
    closest(selector: string): Element | null {
      assert.equal(selector, "input, textarea, select, [contenteditable]");
      return this.editable ? (this as unknown as Element) : null;
    }
  }

  withGlobals({ Element: FakeTarget }, () => {
    assert.equal(isEditableShortcutTarget(new FakeTarget(true)), true);
    assert.equal(isEditableShortcutTarget(new FakeTarget(false)), false);
    assert.equal(isEditableShortcutTarget({ closest: () => null }), false);
    assert.equal(isEditableShortcutTarget(null), false);
    assert.equal(isEditableShortcutTarget("input"), false);
  });
});

void test("anyOtherDialogOpen reports an open dialog besides the search dialog", () => {
  const search = { id: "search" };
  const other = { id: "other" };
  const fakeDocument = (dialogs: object[]) => ({
    querySelectorAll(selector: string) {
      assert.equal(selector, "dialog[open]");
      return dialogs;
    },
  });

  withGlobals({ document: fakeDocument([search, other]) }, () => {
    assert.equal(anyOtherDialogOpen(search as unknown as Element), true);
  });
  withGlobals({ document: fakeDocument([other]) }, () => {
    assert.equal(anyOtherDialogOpen(search as unknown as Element), true);
  });
  withGlobals({ document: fakeDocument([search]) }, () => {
    assert.equal(anyOtherDialogOpen(search as unknown as Element), false);
  });
  withGlobals({ document: fakeDocument([]) }, () => {
    assert.equal(anyOtherDialogOpen(search as unknown as Element), false);
  });
});
