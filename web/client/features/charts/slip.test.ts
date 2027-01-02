import assert from "node:assert/strict";
import { test } from "node:test";

import type { ClientContext } from "../../core/context.ts";
import { FakeDocument, FakeElement } from "../../core/fake-dom.ts";
import { withGlobals } from "../../core/test-globals.ts";
import {
  applySlipChartOverlay,
  clientXToChartX,
  createSlipChartState,
  findNearestScrubPoint,
  formatScrubReadout,
  hideChartScrub,
  initSlipCharts,
  parseScrubPoints,
  restoreSlipChartOverlays,
  showChartScrub,
  toggleSlipChartOverlay,
} from "./slip.ts";

function makeChart(slipID = "7") {
  const chart = new FakeElement("DIV");
  chart.setAttribute("data-slip-chart", slipID);
  chart.setAttribute("data-auto-max", "120");

  const autoGroup = new FakeElement("G");
  autoGroup.setAttribute("data-chart-mode", "auto");
  const overlayGroup = new FakeElement("G");
  overlayGroup.setAttribute("data-chart-mode", "overlay");

  const leg1 = new FakeElement("G");
  leg1.setAttribute("data-overlay-leg", "leg-1");
  leg1.setAttribute("data-leg-label", "Leg 1");
  leg1.setAttribute("data-leg-chance", "55%");
  leg1.setAttribute("data-leg-stroke", "stroke-red");
  const leg2 = new FakeElement("G");
  leg2.setAttribute("data-overlay-leg", "leg-2");
  leg2.setAttribute("data-leg-label", "Leg 2");
  leg2.setAttribute("data-leg-chance", "48%");
  leg2.setAttribute("data-leg-stroke", "stroke-blue");

  const yMax = new FakeElement("TEXT");
  yMax.setAttribute("data-chart-ymax", "");
  yMax.textContent = "0\u2013120%";

  const legend = new FakeElement("DIV");
  legend.setAttribute("data-chart-legend", "");
  legend.classList.add("hidden");
  const label = new FakeElement("SPAN");
  label.setAttribute("data-chart-legend-label", "");
  const swatch = new FakeElement("SPAN");
  swatch.setAttribute("data-chart-legend-swatch", "");
  legend.appendChild(label);
  legend.appendChild(swatch);

  const scrubGroup = new FakeElement("G");
  scrubGroup.setAttribute("data-chart-scrub", "");
  scrubGroup.setAttribute("hidden", "");
  const scrubLine = new FakeElement("LINE");
  scrubLine.setAttribute("data-chart-scrub-line", "");
  const scrubDot = new FakeElement("CIRCLE");
  scrubDot.setAttribute("data-chart-scrub-dot", "");
  scrubDot.setAttribute("class", "stroke-base");
  const readout = new FakeElement("DIV");
  readout.setAttribute("data-chart-readout", "");
  const svg = new FakeElement("SVG");
  svg.rect = { left: 0, right: 320, width: 320, top: 0, bottom: 200, height: 200 };
  svg.appendChild(scrubGroup);
  svg.appendChild(scrubLine);
  svg.appendChild(scrubDot);
  chart.appendChild(autoGroup);
  chart.appendChild(overlayGroup);
  chart.appendChild(leg1);
  chart.appendChild(leg2);
  chart.appendChild(yMax);
  chart.appendChild(legend);
  chart.appendChild(svg);
  chart.appendChild(readout);

  return {
    chart,
    autoGroup,
    overlayGroup,
    leg1,
    leg2,
    yMax,
    label,
    swatch,
    legend,
    scrubGroup,
    scrubLine,
    scrubDot,
    readout,
    svg,
  };
}

void test("applySlipChartOverlay defaults to the auto chart and shows the selected leg", () => {
  const state = createSlipChartState();
  const fixture = makeChart();
  const buttonIn = new FakeElement("BUTTON");
  buttonIn.setAttribute("data-chart-toggle-leg", "leg-1");
  buttonIn.setAttribute("data-chart-slip", "7");
  fixture.chart.appendChild(buttonIn);
  const buttonOut = new FakeElement("BUTTON");
  buttonOut.setAttribute("data-chart-toggle-leg", "leg-1");
  buttonOut.setAttribute("data-chart-slip", "7");
  const fakeDocument = new FakeDocument();
  fakeDocument.elements = [fixture.chart, buttonIn, buttonOut];

  withGlobals({ document: fakeDocument, HTMLElement: FakeElement }, () => {
    applySlipChartOverlay(state, fixture.chart as unknown as Element, fakeDocument as unknown as Document);
    assert.equal(fixture.autoGroup.hasAttribute("hidden"), false);
    assert.equal(fixture.overlayGroup.hasAttribute("hidden"), true);
    assert.equal(fixture.leg1.hasAttribute("hidden"), true);
    assert.equal(fixture.leg2.hasAttribute("hidden"), true);
    assert.equal(fixture.yMax.textContent, "0\u2013120%");
    assert.equal(fixture.legend.classList.contains("hidden"), true);
    assert.equal(buttonIn.getAttribute("aria-pressed"), "false");
    assert.equal(buttonIn.classList.contains("border-accent"), false);
    assert.equal(buttonIn.classList.contains("border-line-strong"), true);
    assert.equal(buttonOut.classList.contains("border-line"), true);

    toggleSlipChartOverlay(state, "7", "leg-1", fakeDocument as unknown as Document);
    assert.equal(state.activeSlipChartOverlays.get("7"), "leg-1");
    assert.equal(fixture.autoGroup.hasAttribute("hidden"), true);
    assert.equal(fixture.overlayGroup.hasAttribute("hidden"), false);
    assert.equal(fixture.leg1.hasAttribute("hidden"), false);
    assert.equal(fixture.leg2.hasAttribute("hidden"), true);
    assert.equal(fixture.yMax.textContent, "0\u2013100%");
    assert.equal(fixture.label.textContent, "Leg 1 55%");
    assert.match(fixture.swatch.className, /stroke-red$/);
    assert.equal(fixture.legend.classList.contains("hidden"), false);
    assert.equal(fixture.legend.classList.contains("inline-flex"), true);
    assert.equal(buttonIn.getAttribute("aria-pressed"), "true");
    assert.equal(buttonIn.classList.contains("border-accent"), true);
    assert.equal(buttonIn.classList.contains("bg-accent-soft"), true);
    assert.equal(buttonIn.classList.contains("border-line-strong"), false);
    assert.equal(buttonOut.classList.contains("border-accent"), true);
    assert.equal(buttonOut.classList.contains("border-line"), false);
    assert.equal(buttonOut.classList.contains("bg-surface-2"), false);

    toggleSlipChartOverlay(state, "7", "leg-1", fakeDocument as unknown as Document);
    assert.equal(state.activeSlipChartOverlays.has("7"), false);
    assert.equal(fixture.autoGroup.hasAttribute("hidden"), false);
    assert.equal(fixture.overlayGroup.hasAttribute("hidden"), true);
    assert.equal(buttonIn.getAttribute("aria-pressed"), "false");
  });
});

void test("a missing selected leg clears the stored overlay state", () => {
  const state = createSlipChartState();
  const fixture = makeChart("9");
  state.activeSlipChartOverlays.set("9", "missing-leg");

  withGlobals({ document: new FakeDocument(), HTMLElement: FakeElement }, () => {
    applySlipChartOverlay(state, fixture.chart as unknown as Element);
  });

  assert.equal(state.activeSlipChartOverlays.has("9"), false);
  assert.equal(fixture.autoGroup.hasAttribute("hidden"), false);
  assert.equal(fixture.overlayGroup.hasAttribute("hidden"), true);
});

void test("restoreSlipChartOverlays resets scrub state and reapplies every swapped chart", () => {
  const state = createSlipChartState();
  const fixture = makeChart("11");
  const root = new FakeElement("DIV");
  root.appendChild(fixture.chart);
  state.activeSlipChartOverlays.set("11", "leg-2");
  state.activeScrubChart = fixture.chart as unknown as Element;
  state.activeScrubPointerId = 3;
  const fakeDocument = new FakeDocument();

  withGlobals(
    {
      document: fakeDocument,
      Element: FakeElement,
      Document: FakeDocument,
      HTMLElement: FakeElement,
    },
    () => {
      restoreSlipChartOverlays(state, root as unknown as Element, fakeDocument as unknown as Document);
    },
  );

  assert.equal(state.activeScrubChart, null);
  assert.equal(state.activeScrubPointerId, null);
  assert.equal(fixture.overlayGroup.hasAttribute("hidden"), false);
  assert.equal(fixture.leg2.hasAttribute("hidden"), false);
});

void test("findNearestScrubPoint picks the closest point and breaks ties to the earlier one", () => {
  const points = [
    { x: 0, fullY: 100, autoY: 50, probPct: 10 },
    { x: 100, fullY: 80, autoY: 40, probPct: 40 },
    { x: 200, fullY: 40, autoY: 20, probPct: 80 },
  ];
  assert.equal(findNearestScrubPoint(points, 40).x, 0);
  assert.equal(findNearestScrubPoint(points, 80).x, 100);
  assert.equal(findNearestScrubPoint(points, 150).x, 100);
  assert.equal(findNearestScrubPoint(points, 999).x, 200);
});

void test("formatScrubReadout includes the clock, chance, delta, and event note", () => {
  assert.equal(formatScrubReadout({ x: 0, fullY: 0, probPct: 52 }), "52%");
  assert.equal(
    formatScrubReadout({
      x: 0,
      fullY: 0,
      probPct: 52,
      deltaPct: "+3%",
      clockLabel: "Q2 4:12",
      eventNote: "TD",
    }),
    "Q2 4:12 \u00b7 52% (+3%) \u00b7 TD",
  );
  assert.equal(formatScrubReadout({ x: 0, fullY: 0, probPct: "48", timeLabel: "Final" }), "Final \u00b7 48%");
});

void test("parseScrubPoints keeps arrays and falls back to empty for malformed data", () => {
  assert.deepEqual(parseScrubPoints(null), []);
  assert.deepEqual(parseScrubPoints(""), []);
  assert.deepEqual(parseScrubPoints("{not json"), []);
  assert.deepEqual(parseScrubPoints('{"x":1}'), []);
  assert.deepEqual(parseScrubPoints('[{"x":1,"fullY":2,"probPct":3}]'), [{ x: 1, fullY: 2, probPct: 3 }]);
});

void test("clientXToChartX maps and clamps pointer positions into the 320-unit chart", () => {
  const svg = makeChart().svg;
  assert.equal(clientXToChartX(svg as unknown as Element, 160), 160);
  assert.equal(clientXToChartX(svg as unknown as Element, -50), 0);
  assert.equal(clientXToChartX(svg as unknown as Element, 900), 320);
  svg.rect = { left: 0, right: 0, width: 0, top: 0, bottom: 0, height: 0 };
  assert.equal(clientXToChartX(svg as unknown as Element, 100), 0);
});

void test("showChartScrub positions the scrub line and dot and hideChartScrub clears it", () => {
  const state = createSlipChartState();
  const fixture = makeChart();
  fixture.chart.setAttribute(
    "data-chart-points",
    JSON.stringify([
      { x: 40, fullY: 100, autoY: 70, probPct: 35, clockLabel: "Q1", eventNote: "FG" },
      { x: 160, fullY: 80, autoY: 50, probPct: 52, deltaPct: "+2%" },
    ]),
  );

  withGlobals({ document: new FakeDocument(), HTMLElement: FakeElement }, () => {
    showChartScrub(state, fixture.chart as unknown as Element, 160);
    assert.equal(fixture.scrubGroup.hasAttribute("hidden"), false);
    assert.equal(fixture.scrubLine.getAttribute("x1"), "160.0");
    assert.equal(fixture.scrubLine.getAttribute("x2"), "160.0");
    assert.equal(fixture.scrubDot.getAttribute("cx"), "160.0");
    assert.equal(fixture.scrubDot.getAttribute("cy"), "50.0");
    assert.equal(fixture.scrubDot.getAttribute("data-default-class"), "stroke-base");
    assert.equal(fixture.readout.textContent, "52% (+2%)");

    hideChartScrub(fixture.chart as unknown as Element);
    assert.equal(fixture.scrubGroup.hasAttribute("hidden"), true);
    assert.equal(fixture.readout.textContent, "");
    assert.equal(fixture.readout.hasAttribute("data-scrub-empty"), true);
  });
});

void test("applySlipChartOverlay uses text-surface-ink classes and ignores share card previews", () => {
  const state = createSlipChartState();
  const main = makeChart("7");
  const chip = new FakeElement("BUTTON");
  chip.setAttribute("data-chart-toggle-leg", "leg-1");
  chip.setAttribute("data-chart-slip", "7");
  main.chart.appendChild(chip);

  const shareCard = new FakeElement("DIV");
  shareCard.setAttribute("data-share-card", "");
  const share = makeChart("7");
  const shareChip = new FakeElement("BUTTON");
  shareChip.setAttribute("data-chart-toggle-leg", "leg-1");
  shareChip.setAttribute("data-chart-slip", "7");
  share.chart.appendChild(shareChip);
  shareCard.appendChild(share.chart);

  const fakeDocument = new FakeDocument();
  fakeDocument.elements = [main.chart, shareCard];

  withGlobals({ document: fakeDocument, HTMLElement: FakeElement }, () => {
    toggleSlipChartOverlay(state, "7", "leg-1", fakeDocument as unknown as Document);
    assert.equal(chip.classList.contains("text-surface-ink"), true);
    assert.equal(chip.classList.contains("text-surface-ink-muted"), false);
    assert.equal(chip.classList.contains("text-ink"), false);

    assert.equal(share.autoGroup.hasAttribute("hidden"), false);
    assert.equal(share.overlayGroup.hasAttribute("hidden"), false);
    assert.equal(shareChip.getAttribute("aria-pressed"), null);

    toggleSlipChartOverlay(state, "7", "leg-1", fakeDocument as unknown as Document);
    assert.equal(chip.classList.contains("text-surface-ink-muted"), true);
    assert.equal(chip.classList.contains("text-surface-ink"), false);
    assert.equal(chip.classList.contains("text-ink-muted"), false);
  });
});

void test("initSlipCharts pins touch scrubs until tap outside or tap again, ignores share cards, and scrolls out-of-view chart", () => {
  const fakeDocument = new FakeDocument();
  const main = makeChart("15");
  main.overlayGroup.setAttribute("hidden", "");
  main.chart.setAttribute(
    "data-chart-points",
    JSON.stringify([
      { x: 40, fullY: 100, autoY: 70, probPct: 35 },
      { x: 160, fullY: 80, autoY: 50, probPct: 52 },
    ]),
  );
  main.chart.rect = { left: 0, right: 320, width: 320, top: -200, bottom: 0, height: 200 };
  let scrolledArgs: ScrollIntoViewOptions | undefined;
  (main.chart as FakeElement & { scrollIntoView: (opts?: ScrollIntoViewOptions) => void }).scrollIntoView = (opts) => {
    scrolledArgs = opts;
  };

  const sparklineToggle = new FakeElement("BUTTON");
  sparklineToggle.setAttribute("data-chart-toggle-leg", "leg-1");
  sparklineToggle.setAttribute("data-chart-slip", "15");

  const shareCard = new FakeElement("DIV");
  shareCard.setAttribute("data-share-card", "");
  const shareChart = makeChart("15");
  const shareToggle = new FakeElement("BUTTON");
  shareToggle.setAttribute("data-chart-toggle-leg", "leg-2");
  shareToggle.setAttribute("data-chart-slip", "15");
  shareCard.append(shareChart.chart, shareToggle);

  const outside = new FakeElement("DIV");
  fakeDocument.elements = [main.chart, sparklineToggle, shareCard, outside];

  const ctx: ClientContext = { bus: { on: () => () => {} } };
  withGlobals(
    {
      document: fakeDocument,
      window: { innerHeight: 915 },
      Element: FakeElement,
      HTMLElement: FakeElement,
      Node: FakeElement,
    },
    () => {
      initSlipCharts(ctx);

      // Touch scrub pins on pointerup.
      fakeDocument.dispatch("pointerdown", {
        target: main.svg,
        pointerId: 1,
        pointerType: "touch",
        clientX: 160,
      } as unknown as Event);
      fakeDocument.dispatch("pointerup", {
        target: main.svg,
        pointerId: 1,
        pointerType: "touch",
        clientX: 160,
      } as unknown as Event);
      assert.equal(main.scrubGroup.hasAttribute("hidden"), false);
      assert.equal(main.readout.textContent, "52%");

      // Quick tap on the same pinned SVG unpins and clears.
      fakeDocument.dispatch("pointerdown", {
        target: main.svg,
        pointerId: 2,
        pointerType: "touch",
        clientX: 160,
      } as unknown as Event);
      fakeDocument.dispatch("pointerup", {
        target: main.svg,
        pointerId: 2,
        pointerType: "touch",
        clientX: 160,
      } as unknown as Event);
      assert.equal(main.scrubGroup.hasAttribute("hidden"), true);
      assert.equal(main.readout.hasAttribute("data-scrub-empty"), true);

      // Re-pin then tap outside clears.
      fakeDocument.dispatch("pointerdown", {
        target: main.svg,
        pointerId: 3,
        pointerType: "touch",
        clientX: 40,
      } as unknown as Event);
      fakeDocument.dispatch("pointerup", {
        target: main.svg,
        pointerId: 3,
        pointerType: "touch",
        clientX: 40,
      } as unknown as Event);
      assert.equal(main.scrubGroup.hasAttribute("hidden"), false);
      fakeDocument.dispatch("pointerdown", {
        target: outside,
        pointerId: 4,
        pointerType: "touch",
        clientX: 10,
      } as unknown as Event);
      assert.equal(main.scrubGroup.hasAttribute("hidden"), true);

      // Share card clicks never affect main chart.
      fakeDocument.dispatch("click", { target: shareToggle } as unknown as Event);
      assert.equal(main.overlayGroup.hasAttribute("hidden"), true);

      // Sparkline toggle scrolls out-of-view main chart smoothly into view.
      fakeDocument.dispatch("click", { target: sparklineToggle } as unknown as Event);
      assert.deepEqual(scrolledArgs, { behavior: "smooth", block: "nearest" });
      assert.equal(main.overlayGroup.hasAttribute("hidden"), false);
    },
  );
});
