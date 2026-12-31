import assert from "node:assert/strict";
import { test } from "node:test";

import { FakeDocument, FakeElement } from "../../core/fake-dom.ts";
import { withGlobals } from "../../core/test-globals.ts";
import {
  applyEPAView,
  applyResearchOverlay,
  applyTeamFormMode,
  closeResearchBar,
  createResearchChartState,
  initResearchCharts,
  initPlayerChartScroll,
  openResearchBar,
  researchBarChips,
} from "./research.ts";

function makeElement(tag: string, attrs: Record<string, string> = {}): FakeElement {
  const element = new FakeElement(tag);
  for (const [name, value] of Object.entries(attrs)) {
    element.setAttribute(name, value);
  }
  return element;
}

void test("researchBarChips collects unique trimmed attributes and correlated values", () => {
  const bar = makeElement("BUTTON", {
    "data-bar-opponent": " Chiefs ",
    "data-bar-def-overall": "Chiefs",
    "data-bar-def-pos": "8th",
    "data-bar-weather": "   ",
    "data-bar-meta": "",
    "data-bar-own-line": "-2.5",
  });
  const labeled = makeElement("SPAN", { "data-bar-correlated": "", "data-bar-correlated-label": "Snap" });
  labeled.textContent = " 65% ";
  const plain = makeElement("SPAN", { "data-bar-correlated": "" });
  plain.textContent = "2";
  const duplicate = makeElement("SPAN", { "data-bar-correlated": "" });
  duplicate.textContent = "65%";
  const empty = makeElement("SPAN", { "data-bar-correlated": "" });
  empty.textContent = " ";
  bar.appendChild(labeled);
  bar.appendChild(plain);
  bar.appendChild(duplicate);
  bar.appendChild(empty);

  assert.deepEqual(researchBarChips(bar as unknown as Element), ["Chiefs", "8th", "-2.5", "Snap 65%", "2", "65%"]);
});

void test("openResearchBar and closeResearchBar drive explicit state and the detail strip", () => {
  const doc = new FakeDocument();
  const state = createResearchChartState();
  const scope = makeElement("DIV", { "data-bar-detail-scope": "" });
  const bar = makeElement("BUTTON", {
    "data-bar-inspect": "",
    "data-bar-title": "Chiefs vs Bills",
    "data-bar-opponent": "Bills",
  });
  const other = makeElement("BUTTON", { "data-bar-inspect": "", "data-bar-title": "Ravens" });
  const strip = makeElement("DIV", { "data-bar-detail-strip": "" });
  scope.appendChild(bar);
  scope.appendChild(other);
  scope.appendChild(strip);

  withGlobals({ document: doc, Element: FakeElement }, () => {
    openResearchBar(state, bar as unknown as Element, { pinned: true });
    assert.equal(state.activeResearchBar, bar as unknown as Element);
    assert.equal(state.activeResearchBarPinned, true);
    assert.equal(bar.classList.contains("is-active"), true);
    assert.equal(bar.getAttribute("aria-expanded"), "true");
    assert.equal(strip.hidden, false);
    assert.equal(strip.children[0].textContent, "Chiefs vs Bills");

    openResearchBar(state, other as unknown as Element);
    assert.equal(state.activeResearchBar, other as unknown as Element);
    assert.equal(state.activeResearchBarPinned, false);
    assert.equal(bar.classList.contains("is-active"), false);
    assert.equal(bar.getAttribute("aria-expanded"), "false");
    assert.equal(other.classList.contains("is-active"), true);

    closeResearchBar(state, other as unknown as Element);
    assert.equal(state.activeResearchBar, null);
    assert.equal(state.activeResearchBarPinned, false);
    assert.equal(other.classList.contains("is-active"), false);
    assert.equal(other.getAttribute("aria-expanded"), "false");
    assert.equal(strip.hidden, false);
    assert.equal(strip.children[0].textContent, "Hover or tap a game bar to inspect");
  });
});

void test("applyResearchOverlay toggles series and pressed state", () => {
  const chart = makeElement("DIV", { "data-active-overlay": "" });
  const snapGroup = makeElement("G", { "data-overlay-series": "snap" });
  const rushGroup = makeElement("G", { "data-overlay-series": "rush" });
  const snapToggle = makeElement("BUTTON", { "data-overlay-toggle": "snap" });
  const rushToggle = makeElement("BUTTON", { "data-overlay-toggle": "rush" });
  chart.appendChild(snapGroup);
  chart.appendChild(rushGroup);
  chart.appendChild(snapToggle);
  chart.appendChild(rushToggle);

  applyResearchOverlay(chart as unknown as Element, "snap");
  assert.equal(chart.getAttribute("data-active-overlay"), "snap");
  assert.equal(snapGroup.hasAttribute("hidden"), false);
  assert.equal(rushGroup.hasAttribute("hidden"), true);
  assert.equal(snapToggle.getAttribute("aria-pressed"), "true");
  assert.equal(rushToggle.getAttribute("aria-pressed"), "false");

  applyResearchOverlay(chart as unknown as Element, "");
  assert.equal(chart.getAttribute("data-active-overlay"), "");
  assert.equal(snapGroup.hasAttribute("hidden"), true);
  assert.equal(rushGroup.hasAttribute("hidden"), true);
  assert.equal(snapToggle.getAttribute("aria-pressed"), "false");
});

void test("applyTeamFormMode and applyEPAView fall back to the first panel for unknown modes", () => {
  const chart = makeElement("DIV", { "data-team-form-chart": "" });
  const marginPanel = makeElement("DIV", { "data-team-form-panel": "margin" });
  const totalPanel = makeElement("DIV", { "data-team-form-panel": "total" });
  marginPanel.hidden = true;
  totalPanel.hidden = true;
  const marginToggle = makeElement("BUTTON", { "data-team-form-toggle": "margin" });
  const totalToggle = makeElement("BUTTON", { "data-team-form-toggle": "total" });
  chart.appendChild(marginPanel);
  chart.appendChild(totalPanel);
  chart.appendChild(marginToggle);
  chart.appendChild(totalToggle);

  applyTeamFormMode(chart as unknown as Element, "total");
  assert.equal(chart.getAttribute("data-active-mode"), "total");
  assert.equal(marginPanel.hidden, true);
  assert.equal(totalPanel.hidden, false);
  assert.equal(totalPanel.classList.contains("hidden"), false);
  assert.equal(totalToggle.getAttribute("aria-pressed"), "true");
  assert.equal(marginToggle.getAttribute("aria-pressed"), "false");

  applyTeamFormMode(chart as unknown as Element, "unknown");
  assert.equal(chart.getAttribute("data-active-mode"), "margin");
  assert.equal(marginPanel.hidden, false);
  assert.equal(totalPanel.hidden, true);
  assert.equal(marginToggle.getAttribute("aria-pressed"), "true");

  const card = makeElement("DIV", { "data-epa-card": "" });
  const matchupPanel = makeElement("DIV", { "data-epa-view-panel": "matchup" });
  const overallPanel = makeElement("DIV", { "data-epa-view-panel": "overall" });
  const overallToggle = makeElement("BUTTON", { "data-epa-view-toggle": "overall" });
  card.appendChild(matchupPanel);
  card.appendChild(overallPanel);
  card.appendChild(overallToggle);

  applyEPAView(card as unknown as Element, "missing");
  assert.equal(card.getAttribute("data-epa-view"), "matchup");
  assert.equal(matchupPanel.hidden, false);
  assert.equal(overallPanel.hidden, true);
  assert.equal(overallToggle.getAttribute("aria-pressed"), "false");

  applyEPAView(card as unknown as Element, "overall");
  assert.equal(card.getAttribute("data-epa-view"), "overall");
  assert.equal(matchupPanel.hidden, true);
  assert.equal(overallPanel.hidden, false);
  assert.equal(overallToggle.getAttribute("aria-pressed"), "true");
});

void test("initPlayerChartScroll scrolls to the recent side once per chart", () => {
  const root = makeElement("DIV");
  const chart = makeElement("DIV", { "data-player-chart-scroll": "" });
  chart.scrollWidth = 640;
  root.appendChild(chart);

  withGlobals({ document: new FakeDocument(), Element: FakeElement, HTMLElement: FakeElement }, () => {
    initPlayerChartScroll(root as unknown as ParentNode);
    assert.equal(chart.dataset.scrollReady, "true");
    assert.equal(chart.scrollLeft, 640);

    chart.scrollLeft = 0;
    initPlayerChartScroll(root as unknown as ParentNode);
    assert.equal(chart.scrollLeft, 0, "already-initialized charts are left alone");
  });
});

void test("initResearchCharts initializes team form, EPA, and overlay state on a swapped root", () => {
  const root = makeElement("DIV");

  const teamChart = makeElement("DIV", { "data-team-form-chart": "", "data-default-mode": "total" });
  const coachPanel = makeElement("DIV", { "data-team-form-panel": "coach" });
  const totalPanel = makeElement("DIV", { "data-team-form-panel": "total" });
  const coachToggle = makeElement("BUTTON", { "data-team-form-toggle": "coach" });
  const totalToggle = makeElement("BUTTON", { "data-team-form-toggle": "total" });
  teamChart.appendChild(coachPanel);
  teamChart.appendChild(totalPanel);
  teamChart.appendChild(coachToggle);
  teamChart.appendChild(totalToggle);

  const epaCard = makeElement("DIV", { "data-epa-card": "" });
  const matchupPanel = makeElement("DIV", { "data-epa-view-panel": "matchup" });
  const overallPanel = makeElement("DIV", { "data-epa-view-panel": "overall" });
  epaCard.appendChild(matchupPanel);
  epaCard.appendChild(overallPanel);

  const overlayChart = makeElement("DIV", { "data-player-chart-card": "", "data-active-overlay": "snap" });
  const snapGroup = makeElement("G", { "data-overlay-series": "snap" });
  const rushGroup = makeElement("G", { "data-overlay-series": "rush" });
  const snapToggle = makeElement("BUTTON", { "data-overlay-toggle": "snap" });
  overlayChart.appendChild(snapGroup);
  overlayChart.appendChild(rushGroup);
  overlayChart.appendChild(snapToggle);

  root.appendChild(teamChart);
  root.appendChild(epaCard);
  root.appendChild(overlayChart);

  withGlobals({ document: new FakeDocument(), Element: FakeElement, HTMLElement: FakeElement }, () => {
    initResearchCharts(root as unknown as Element);

    assert.equal(teamChart.dataset.researchReady, "true");
    assert.equal(teamChart.getAttribute("data-active-mode"), "total");
    assert.equal(coachPanel.hidden, true);
    assert.equal(totalPanel.hidden, false);
    assert.equal(totalToggle.getAttribute("aria-pressed"), "true");

    assert.equal(epaCard.dataset.researchReady, "true");
    assert.equal(epaCard.getAttribute("data-epa-view"), "matchup");
    assert.equal(matchupPanel.hidden, false);
    assert.equal(overallPanel.hidden, true);

    assert.equal(overlayChart.getAttribute("data-active-overlay"), "snap");
    assert.equal(snapGroup.hasAttribute("hidden"), false);
    assert.equal(rushGroup.hasAttribute("hidden"), true);
    assert.equal(snapToggle.getAttribute("aria-pressed"), "true");

    teamChart.setAttribute("data-default-mode", "coach");
    initResearchCharts(root as unknown as Element);
    assert.equal(teamChart.getAttribute("data-active-mode"), "total", "initialized charts are left alone");
  });
});
