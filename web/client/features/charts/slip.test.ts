import assert from "node:assert/strict";
import { test } from "node:test";

import { withGlobals } from "../../core/test-globals.ts";
import {
  applySlipChartOverlay,
  clientXToChartX,
  createSlipChartState,
  findNearestScrubPoint,
  formatScrubReadout,
  hideChartScrub,
  parseScrubPoints,
  restoreSlipChartOverlays,
  showChartScrub,
  toggleSlipChartOverlay,
} from "./slip.ts";

function selectorMatches(attrs: Map<string, string>, tagName: string, selector: string): boolean {
  let rest = selector.trim();
  const tag = rest.match(/^[a-zA-Z][\w-]*/);
  if (tag) {
    if (tagName.toUpperCase() !== tag[0].toUpperCase()) {
      return false;
    }
    rest = rest.slice(tag[0].length);
  }
  while (rest.length > 0) {
    const match = rest.match(/^\[([a-zA-Z0-9_-]+)(?:="((?:[^"\\]|\\.)*)")?\]/);
    if (!match) {
      return false;
    }
    const name = match[1];
    if (!attrs.has(name)) {
      return false;
    }
    if (match[2] !== undefined) {
      const expected = match[2].replace(/\\(["\\])/g, "$1");
      if (attrs.get(name) !== expected) {
        return false;
      }
    }
    rest = rest.slice(match[0].length);
  }
  return true;
}

class FakeElement {
  tagName: string;
  parent: FakeElement | null = null;
  children: FakeElement[] = [];
  attrs = new Map<string, string>();
  classes = new Set<string>();
  className = "";
  textContent = "";
  rect = { left: 0, right: 0, width: 0, top: 0, bottom: 0, height: 0 };

  constructor(tag = "DIV") {
    this.tagName = tag;
  }

  get classList() {
    return {
      add: (name: string) => this.classes.add(name),
      remove: (name: string) => this.classes.delete(name),
      contains: (name: string) => this.classes.has(name),
      toggle: (name: string, force?: boolean) => {
        const on = force === undefined ? !this.classes.has(name) : force;
        if (on) {
          this.classes.add(name);
        } else {
          this.classes.delete(name);
        }
        return on;
      },
    };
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

  toggleAttribute(name: string, force?: boolean): boolean {
    const on = force === undefined ? !this.attrs.has(name) : force;
    if (on) {
      this.attrs.set(name, "");
    } else {
      this.attrs.delete(name);
    }
    return on;
  }

  matches(selector: string): boolean {
    return selectorMatches(this.attrs, this.tagName, selector);
  }

  closest(selector: string): FakeElement | null {
    if (this.matches(selector)) {
      return this;
    }
    const parent: FakeElement | null = this.parent;
    return parent ? parent.closest(selector) : null;
  }

  contains(node: unknown): boolean {
    if (node === this) {
      return true;
    }
    return this.children.some((child) => child.contains(node));
  }

  appendChild(child: FakeElement): FakeElement {
    child.parent = this;
    this.children.push(child);
    return child;
  }

  querySelector(selector: string): FakeElement | null {
    return this.querySelectorAll(selector)[0] ?? null;
  }

  querySelectorAll(selector: string): FakeElement[] {
    const found: FakeElement[] = [];
    const visit = (node: FakeElement) => {
      for (const child of node.children) {
        if (child.matches(selector)) {
          found.push(child);
        }
        visit(child);
      }
    };
    visit(this);
    return found;
  }

  getBoundingClientRect() {
    return this.rect;
  }
}

class FakeDocument {
  elements: FakeElement[] = [];

  querySelectorAll(selector: string): FakeElement[] {
    return this.elements.filter((element) => element.matches(selector));
  }
}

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
    applySlipChartOverlay(state, fixture.chart as unknown as Element);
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
  });
});
