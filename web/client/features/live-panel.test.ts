import assert from "node:assert/strict";
import { test } from "node:test";

import { withGlobals } from "../core/test-globals.ts";
import {
  applyLiveFilterAlive,
  createLivePanelState,
  readLiveFilterAlive,
  restoreLivePanelState,
  snapshotLivePanelState,
  toggleLiveFilterAlive,
  writeLiveFilterAlive,
} from "./live-panel.ts";

class FakeStorage {
  values = new Map<string, string>();
  getItem(key: string): string | null {
    return this.values.get(key) ?? null;
  }
  setItem(key: string, value: string): void {
    this.values.set(key, value);
  }
  removeItem(key: string): void {
    this.values.delete(key);
  }
}

class FakeClassList {
  classes = new Set<string>();
  toggle(name: string, force?: boolean): boolean {
    const on = force === undefined ? !this.classes.has(name) : force;
    if (on) {
      this.classes.add(name);
    } else {
      this.classes.delete(name);
    }
    return on;
  }
  contains(name: string): boolean {
    return this.classes.has(name);
  }
}

class FakeControl {
  attrs = new Map<string, string>();
  classes = new FakeClassList();
  hidden = false;
  get classList() {
    return this.classes;
  }
  setAttribute(name: string, value: string): void {
    this.attrs.set(name, value);
  }
  getAttribute(name: string): string | null {
    return this.attrs.get(name) ?? null;
  }
  removeAttribute(name: string): void {
    this.attrs.delete(name);
  }
  hasAttribute(name: string): boolean {
    return this.attrs.has(name);
  }
}

class FakePanel extends FakeControl {
  id = "";
  button = new FakeControl();
  cards: FakeControl[] = [];
  boardSlips: FakeControl[] = [];
  research: FakeControl[] = [];
  querySelector(selector: string): FakeControl | null {
    return selector === "[data-live-filter-alive]" ? this.button : null;
  }
  querySelectorAll(selector: string): FakeControl[] {
    if (selector === "[data-live-slip-card]") {
      return this.cards;
    }
    if (selector === "details[data-live-board-slip]") {
      return this.boardSlips;
    }
    if (selector === "details[data-live-leg-research][open]") {
      return this.research.filter((details) => details.hasAttribute("open"));
    }
    if (selector === "details[data-live-leg-research]") {
      return this.research;
    }
    return [];
  }
  contains(node: unknown): boolean {
    return node === this;
  }
}

function card(slipID: string, state: string, open = false): FakeControl {
  const element = new FakeControl();
  element.setAttribute("data-live-slip-card", slipID);
  element.setAttribute("data-live-slip-state", state);
  if (open) {
    element.setAttribute("open", "");
  }
  return element;
}

function boardSlip(key: string, state: string, open = false): FakeControl {
  const element = new FakeControl();
  element.setAttribute("data-live-board-slip", key);
  element.setAttribute("data-live-slip-state", state);
  if (open) {
    element.setAttribute("open", "");
  }
  return element;
}

function research(legID: string, open = false): FakeControl {
  const element = new FakeControl();
  element.setAttribute("data-live-leg-research", legID);
  if (open) {
    element.setAttribute("open", "");
  }
  return element;
}

void test("live filter state reads, writes, and toggles session storage", () => {
  const storage = new FakeStorage();
  assert.equal(readLiveFilterAlive(storage), false);
  assert.equal(readLiveFilterAlive(null), false);

  writeLiveFilterAlive(true, storage);
  assert.equal(storage.getItem("pc_live_filter_alive"), "1");
  assert.equal(readLiveFilterAlive(storage), true);

  writeLiveFilterAlive(false, storage);
  assert.equal(storage.getItem("pc_live_filter_alive"), "0");
  assert.equal(readLiveFilterAlive(storage), false);

  const state = createLivePanelState(readLiveFilterAlive(storage));
  assert.equal(toggleLiveFilterAlive(state, storage), true);
  assert.equal(state.filterAlive, true);
  assert.equal(storage.getItem("pc_live_filter_alive"), "1");
  assert.equal(toggleLiveFilterAlive(state, storage), false);
  assert.equal(storage.getItem("pc_live_filter_alive"), "0");
});

void test("applyLiveFilterAlive reflects the filter on the button and slip cards", () => {
  const panel = new FakePanel();
  const alive = card("1", "alive");
  const upcoming = card("2", "upcoming");
  const busted = card("3", "busted");
  const cashed = card("4", "cashed");
  panel.cards = [alive, upcoming, busted, cashed];
  const state = createLivePanelState(false);

  applyLiveFilterAlive(state, panel as unknown as HTMLElement);
  assert.equal(panel.button.getAttribute("aria-pressed"), "false");
  assert.equal(panel.button.classes.contains("border-line-strong"), true);
  assert.equal(panel.button.classes.contains("border-accent"), false);
  assert.deepEqual(
    panel.cards.map((item) => item.hidden),
    [false, false, false, false],
  );

  toggleLiveFilterAlive(state);
  applyLiveFilterAlive(state, panel as unknown as HTMLElement);
  assert.equal(panel.button.getAttribute("aria-pressed"), "true");
  assert.equal(panel.button.classes.contains("border-accent"), true);
  assert.equal(panel.button.classes.contains("border-line-strong"), false);
  assert.deepEqual(
    panel.cards.map((item) => item.hidden),
    [false, false, true, true],
  );
});

void test("snapshot and restore live panel state keep filter and open research", () => {
  const oldPanel = new FakePanel();
  const openResearch = research("10", true);
  const closedResearch = research("20", false);
  oldPanel.research = [openResearch, closedResearch];
  const state = createLivePanelState(true);
  const target = { id: "live-panel", contains: () => true } as unknown as Element;

  snapshotLivePanelState(state, target, oldPanel as unknown as HTMLElement);
  assert.deepEqual([...state.keptLiveLegResearchIDs], ["10"]);

  const newPanel = new FakePanel();
  newPanel.id = "live-panel";
  const aliveCard = card("1", "alive");
  const bustedCard = card("2", "busted");
  newPanel.cards = [aliveCard, bustedCard];
  const aliveBoardSlip = boardSlip("g1:1", "alive", true);
  const bustedBoardSlip = boardSlip("g1:2", "busted", false);
  newPanel.boardSlips = [aliveBoardSlip, bustedBoardSlip];
  const restoredResearch = research("10", false);
  const otherResearch = research("11", false);
  newPanel.research = [restoredResearch, otherResearch];

  withGlobals({ Element: FakePanel, HTMLElement: FakePanel }, () => {
    restoreLivePanelState(state, target, newPanel as unknown as Element, newPanel as unknown as HTMLElement);
  });

  assert.equal(aliveCard.hidden, false);
  assert.equal(bustedCard.hidden, true);
  assert.equal(aliveBoardSlip.hidden, false);
  assert.equal(bustedBoardSlip.hidden, true);
  assert.equal(restoredResearch.hasAttribute("open"), true);
  assert.equal(otherResearch.hasAttribute("open"), false);
  assert.equal(state.keptLiveLegResearchIDs.size, 0);
});

void test("snapshot and restore live panel state preserve board slip open and closed choices", () => {
  const oldPanel = new FakePanel();
  const userClosed = boardSlip("g1:1", "alive", false);
  const userOpened = boardSlip("g1:2", "alive", true);
  oldPanel.boardSlips = [userClosed, userOpened];
  const state = createLivePanelState(false);
  const target = { id: "live-panel", contains: () => true } as unknown as Element;

  snapshotLivePanelState(state, target, oldPanel as unknown as HTMLElement);
  assert.equal(state.keptBoardSlipOpen.get("g1:1"), false);
  assert.equal(state.keptBoardSlipOpen.get("g1:2"), true);

  const newPanel = new FakePanel();
  newPanel.id = "live-panel";
  const swappedFirst = boardSlip("g1:1", "alive", true);
  const swappedSecond = boardSlip("g1:2", "alive", false);
  const newSlip = boardSlip("g2:3", "alive", true);
  newPanel.boardSlips = [swappedFirst, swappedSecond, newSlip];

  withGlobals({ Element: FakePanel, HTMLElement: FakePanel }, () => {
    restoreLivePanelState(state, target, newPanel as unknown as Element, newPanel as unknown as HTMLElement);
  });

  assert.equal(swappedFirst.hasAttribute("open"), false);
  assert.equal(swappedSecond.hasAttribute("open"), true);
  assert.equal(newSlip.hasAttribute("open"), true);
  assert.equal(state.keptBoardSlipOpen.size, 0);
});

void test("snapshotLivePanelState clears kept research when the swap misses the live panel", () => {
  const state = createLivePanelState(false);
  state.keptLiveLegResearchIDs = new Set(["10"]);
  const panel = new FakePanel();
  snapshotLivePanelState(
    state,
    { id: "other", contains: () => false } as unknown as Element,
    panel as unknown as HTMLElement,
  );
  assert.equal(state.keptLiveLegResearchIDs.size, 0);
});
