// Unit tests for the pure phone layout rules: squeeze and clip geometry,
// WCAG contrast math, recorded broken-screen numbers, and allowances.

import assert from "node:assert/strict";
import { mkdtemp, rm, writeFile } from "node:fs/promises";
import { tmpdir } from "node:os";
import path from "node:path";
import { test } from "node:test";
import {
  DEFAULT_ALLOWANCES_PATH,
  RULE_NAMES,
  allowanceMatches,
  applyAllowances,
  contrastRatio,
  contrastThreshold,
  formatAllowance,
  formatFinding,
  isClippingOverflow,
  isIntentionalTruncation,
  isSqueezed,
  judgeClipped,
  judgeContrast,
  judgeLayout,
  judgePrimaryActions,
  judgeSqueezed,
  loadAllowances,
  parseAllowances,
  parseRgbColor,
  relativeLuminance,
  type Allowance,
  type Finding,
  type FindingContext,
} from "./phone-rules.ts";
import { type LayoutBox, type LayoutContrast, type LayoutMeasurement, type LayoutText } from "./phone-harness.ts";

function makeContext(overrides: Partial<FindingContext> = {}): FindingContext {
  return {
    scenario: "week-shared",
    stage: "morning",
    persona: "ada",
    group: "sunday-sandbox",
    viewport: "reference",
    theme: "paper-turf",
    ...overrides,
  };
}

function makeText(overrides: Partial<LayoutText> = {}): LayoutText {
  const text = overrides.text ?? "Readable label";
  const wordCount = text.trim().length === 0 ? 0 : text.trim().split(/\s+/).length;
  return {
    selector: "#text",
    text,
    fontSize: 14,
    fontWeight: 400,
    lineCount: 1,
    maxLineWidth: 100,
    wordCount,
    clientWidth: 100,
    scrollWidth: 100,
    overflowX: "visible",
    inScrollContainer: false,
    textOverflow: "clip",
    whiteSpace: "normal",
    lineClamp: null,
    hasTitle: false,
    hasAriaLabel: false,
    ancestorHasTitle: false,
    ancestorHasAriaLabel: false,
    srOnly: false,
    color: "rgb(28, 25, 23)",
    background: "rgb(250, 246, 238)",
    backgroundUnmeasured: false,
    ...overrides,
  };
}

function makeBox(overrides: Partial<LayoutBox> = {}): LayoutBox {
  return {
    selector: "#box",
    clientWidth: 100,
    scrollWidth: 100,
    overflowX: "visible",
    inScrollContainer: false,
    childCount: 1,
    ...overrides,
  };
}

function makeContrast(overrides: Partial<LayoutContrast> = {}): LayoutContrast {
  return {
    color: "rgb(28, 25, 23)",
    background: "rgb(250, 246, 238)",
    fontSize: 14,
    fontWeight: 400,
    sample: "#text",
    count: 1,
    ...overrides,
  };
}

function makeLayout(
  overrides: Partial<Pick<LayoutMeasurement, "pageHeight" | "texts" | "boxes" | "contrast" | "primaryActions">> = {},
): LayoutMeasurement {
  return {
    pageHeight: 1800,
    texts: [],
    boxes: [],
    contrast: [],
    primaryActions: [],
    ...overrides,
  };
}

function makeFinding(overrides: Partial<Finding> = {}): Finding {
  return {
    rule: "squeezed",
    selector: "#badge",
    text: "Narrow label",
    ...makeContext(),
    numbers: { fontSize: 12, fontWeight: 500, lineCount: 3, maxLineWidth: 25.5, clientWidth: 26 },
    ...overrides,
  };
}

function assertRatioClose(actual: number, expected: number, tolerance = 1e-6): void {
  assert.ok(
    Math.abs(actual - expected) <= tolerance,
    `expected contrast ratio ${expected}, got ${actual} (tolerance ${tolerance})`,
  );
}

void test("RULE_NAMES lists every rule", () => {
  assert.deepEqual(RULE_NAMES, ["squeezed", "clipped", "low-contrast", "extra-primary"]);
});

void test("isClippingOverflow matches hidden and clip only", () => {
  assert.equal(isClippingOverflow("hidden"), true);
  assert.equal(isClippingOverflow("clip"), true);
  assert.equal(isClippingOverflow(" HIDDEN "), true);
  assert.equal(isClippingOverflow("Clip"), true);
  assert.equal(isClippingOverflow("visible"), false);
  assert.equal(isClippingOverflow("auto"), false);
  assert.equal(isClippingOverflow("scroll"), false);
  assert.equal(isClippingOverflow(""), false);
});

void test("isIntentionalTruncation accepts line clamps and titled ellipsis", () => {
  assert.equal(isIntentionalTruncation(makeText({ lineClamp: 2 })), true);
  assert.equal(isIntentionalTruncation(makeText({ textOverflow: "ellipsis", hasTitle: true })), true);
  assert.equal(isIntentionalTruncation(makeText({ textOverflow: "ellipsis", hasAriaLabel: true })), true);
  assert.equal(isIntentionalTruncation(makeText({ textOverflow: "ellipsis" })), false);
  assert.equal(isIntentionalTruncation(makeText({ textOverflow: "clip", hasTitle: true })), false);
  assert.equal(isIntentionalTruncation(makeText({ lineClamp: 0 })), false);
  assert.equal(isIntentionalTruncation(makeText({ lineClamp: null })), false);
  // A title or aria-label on a wrapping ancestor is not truncation on this element.
  assert.equal(
    isIntentionalTruncation(
      makeText({
        textOverflow: "ellipsis",
        hasTitle: false,
        hasAriaLabel: false,
        ancestorHasTitle: true,
        ancestorHasAriaLabel: true,
      }),
    ),
    false,
  );
});

void test("isSqueezed fires on narrow client widths and thin three-line wraps", () => {
  // Two or more characters in a box at most 1.2x the font size.
  assert.equal(isSqueezed(makeText({ text: "AB", fontSize: 12, clientWidth: 14.39 })), true);
  assert.equal(isSqueezed(makeText({ text: "AB", fontSize: 12, clientWidth: 14.5 })), false);
  assert.equal(isSqueezed(makeText({ text: "AB", fontSize: 12, clientWidth: 16 })), false);
  // Compact numeric tokens have narrow natural widths and are not squeezed columns.
  assert.equal(isSqueezed(makeText({ text: "6%", fontSize: 12, clientWidth: 14 })), false);
  assert.equal(isSqueezed(makeText({ text: "$0", fontSize: 12, clientWidth: 13 })), false);
  assert.equal(isSqueezed(makeText({ text: "-6", fontSize: 11, clientWidth: 13 })), false);
  assert.equal(isSqueezed(makeText({ text: "#1", fontSize: 11, clientWidth: 13 })), false);

  // Eight or more characters over three or more lines at most 2.5x the font size.
  const eightLetters = "ABCDEFGH";
  assert.equal(
    isSqueezed(makeText({ text: eightLetters, fontSize: 12, lineCount: 3, maxLineWidth: 30, clientWidth: 40 })),
    true,
  );
  assert.equal(
    isSqueezed(makeText({ text: eightLetters, fontSize: 12, lineCount: 3, maxLineWidth: 30.01, clientWidth: 40 })),
    false,
  );
  assert.equal(
    isSqueezed(makeText({ text: eightLetters, fontSize: 12, lineCount: 2, maxLineWidth: 20, clientWidth: 40 })),
    false,
  );
  assert.equal(
    isSqueezed(makeText({ text: "ABCDEFG", fontSize: 12, lineCount: 3, maxLineWidth: 20, clientWidth: 40 })),
    false,
  );
  assert.equal(
    isSqueezed(makeText({ text: "Readable label", fontSize: 14, lineCount: 4, maxLineWidth: 120, clientWidth: 130 })),
    false,
  );

  // One-word-per-line columns: many words spread over too many lines.
  assert.equal(
    isSqueezed(
      makeText({
        text: "Automatically create slips each week for recurring game slates.",
        fontSize: 12,
        lineCount: 5,
        maxLineWidth: 76.46875,
        clientWidth: 77,
      }),
    ),
    true,
  );
  assert.equal(
    isSqueezed(
      makeText({
        text: "Automatically create slips each week for",
        fontSize: 12,
        lineCount: 2,
        maxLineWidth: 76.46875,
        clientWidth: 77,
      }),
    ),
    false,
  );

  // A paragraph longer than the 120-character sample cap must use the full
  // word count, not the truncated sample's count. About five words per line
  // over nine lines is ordinary body copy.
  const longParagraph =
    "The quick brown fox jumps over the lazy dog while " +
    "friends compare picks and build a Sunday parlay together " +
    "with plenty of room for every leg to breathe across the card. " +
    "This paragraph keeps going past the sample cap so the real word count matters.";
  assert.equal(
    isSqueezed(
      makeText({
        text: longParagraph,
        fontSize: 14,
        lineCount: 9,
        maxLineWidth: 300,
        clientWidth: 320,
      }),
    ),
    false,
  );

  // An inline link reports CSSOM clientWidth 0; the collector falls back to
  // the rendered rect width, which is wide enough to stay readable.
  assert.equal(
    isSqueezed(
      makeText({
        text: "Read the guide",
        fontSize: 14,
        lineCount: 1,
        maxLineWidth: 82,
        clientWidth: 82,
        scrollWidth: 82,
      }),
    ),
    false,
  );
});

void test("isSqueezed skips empty, sr-only, single-character, and truncated text", () => {
  assert.equal(isSqueezed(makeText({ text: "   ", clientWidth: 0 })), false);
  assert.equal(isSqueezed(makeText({ text: "Wide", srOnly: true, clientWidth: 0 })), false);
  assert.equal(isSqueezed(makeText({ text: "W", clientWidth: 0 })), false);
  assert.equal(
    isSqueezed(makeText({ text: "ABCDEFGH", lineCount: 3, maxLineWidth: 10, clientWidth: 10, lineClamp: 2 })),
    false,
  );
  assert.equal(
    isSqueezed(
      makeText({
        text: "ABCDEFGH",
        lineCount: 3,
        maxLineWidth: 10,
        clientWidth: 10,
        textOverflow: "ellipsis",
        hasTitle: true,
      }),
    ),
    false,
  );
});

void test("judgeSqueezed reports context, selector, text, and measured numbers", () => {
  const squeezed = makeText({
    selector: "#slip-title",
    text: "Sunday six-leg parlay",
    fontSize: 18,
    fontWeight: 600,
    lineCount: 12,
    maxLineWidth: 10.5,
    clientWidth: 6,
    scrollWidth: 6,
  });
  const normal = makeText({ selector: "#body-copy", text: "A readable paragraph on one line" });
  const context = makeContext({ scenario: "slip-settled-win", stage: "all-clear" });
  const findings = judgeSqueezed(makeLayout({ texts: [squeezed, normal] }), context);

  assert.equal(findings.length, 1);
  assert.deepEqual(findings[0], {
    rule: "squeezed",
    selector: "#slip-title",
    text: "Sunday six-leg parlay",
    ...context,
    numbers: {
      fontSize: 18,
      fontWeight: 600,
      lineCount: 12,
      maxLineWidth: 10.5,
      clientWidth: 6,
    },
  });
});

void test("judgeClipped reports clipped text and boxes past the epsilon", () => {
  const hiddenText = makeText({
    selector: "#badge",
    text: "WON",
    overflowX: "hidden",
    clientWidth: 44,
    scrollWidth: 47,
  });
  const clipText = makeText({
    selector: "#stamp",
    text: "Clean Hit",
    overflowX: "clip",
    clientWidth: 58,
    scrollWidth: 73,
  });
  const withinEpsilon = makeText({
    selector: "#within",
    text: "Fits",
    overflowX: "hidden",
    clientWidth: 100,
    scrollWidth: 101,
  });
  const visibleOverflow = makeText({
    selector: "#visible",
    text: "Spills visibly",
    overflowX: "visible",
    clientWidth: 100,
    scrollWidth: 180,
  });
  const hiddenBox = makeBox({
    selector: "#action-group",
    overflowX: "hidden",
    clientWidth: 160,
    scrollWidth: 200,
    childCount: 3,
  });
  const withinEpsilonBox = makeBox({
    selector: "#within-box",
    overflowX: "clip",
    clientWidth: 100,
    scrollWidth: 101,
  });
  const context = makeContext();
  const findings = judgeClipped(
    makeLayout({
      texts: [hiddenText, clipText, withinEpsilon, visibleOverflow],
      boxes: [hiddenBox, withinEpsilonBox],
    }),
    context,
  );

  assert.equal(findings.length, 3);
  const bySelector = new Map(findings.map((finding) => [finding.selector, finding]));
  assert.deepEqual(bySelector.get("#badge")?.numbers, { clientWidth: 44, scrollWidth: 47 });
  assert.equal(bySelector.get("#badge")?.rule, "clipped");
  assert.equal(bySelector.get("#badge")?.text, "WON");
  assert.deepEqual(bySelector.get("#stamp")?.numbers, { clientWidth: 58, scrollWidth: 73 });
  assert.deepEqual(bySelector.get("#action-group")?.numbers, {
    clientWidth: 160,
    scrollWidth: 200,
    childCount: 3,
  });
  assert.equal(bySelector.get("#action-group")?.text, "");
  assert.equal(bySelector.has("#within"), false);
  assert.equal(bySelector.has("#visible"), false);
  assert.equal(bySelector.has("#within-box"), false);
});

void test("judgeClipped skips sr-only, intentional truncation, and scroll containers", () => {
  const hidden = makeText({
    selector: "#truncated",
    text: "A deliberately clipped label",
    overflowX: "hidden",
    clientWidth: 40,
    scrollWidth: 120,
    textOverflow: "ellipsis",
    hasTitle: true,
  });
  const clamped = makeText({
    selector: "#clamped",
    text: "Another clamped label",
    overflowX: "hidden",
    clientWidth: 40,
    scrollWidth: 120,
    lineClamp: 2,
  });
  const srOnly = makeText({
    selector: "#sr",
    text: "Screen reader hint",
    overflowX: "hidden",
    clientWidth: 1,
    scrollWidth: 80,
    srOnly: true,
  });
  const srOnlyBox = makeBox({
    selector: "#sr",
    overflowX: "hidden",
    clientWidth: 1,
    scrollWidth: 80,
  });
  const container = makeText({
    selector: "#strip",
    text: "Chips",
    overflowX: "auto",
    clientWidth: 120,
    scrollWidth: 300,
  });
  const insideContainer = makeText({
    selector: "a#chip",
    text: "A chip label",
    overflowX: "hidden",
    inScrollContainer: true,
    clientWidth: 30,
    scrollWidth: 70,
  });
  const deepInsideContainer = makeBox({
    selector: "span#deep",
    overflowX: "hidden",
    inScrollContainer: true,
    clientWidth: 30,
    scrollWidth: 70,
  });
  const similarlyNamed = makeText({
    selector: "#stripped > a",
    text: "A clipped chip",
    overflowX: "hidden",
    clientWidth: 30,
    scrollWidth: 70,
  });
  const findings = judgeClipped(
    makeLayout({
      texts: [hidden, clamped, srOnly, container, insideContainer, similarlyNamed],
      boxes: [srOnlyBox, deepInsideContainer],
    }),
    makeContext(),
  );

  assert.deepEqual(
    findings.map((finding) => finding.selector),
    ["#stripped > a"],
  );
});

void test("judgeClipped does not let an ancestor aria-label suppress clipping", () => {
  const text = makeText({
    selector: "#label",
    text: "A clipped label",
    overflowX: "hidden",
    textOverflow: "ellipsis",
    hasTitle: false,
    hasAriaLabel: false,
    ancestorHasTitle: false,
    ancestorHasAriaLabel: true,
    clientWidth: 40,
    scrollWidth: 120,
  });
  const findings = judgeClipped(makeLayout({ texts: [text] }), makeContext());
  assert.deepEqual(
    findings.map((finding) => finding.selector),
    ["#label"],
  );
});

void test("judgeClipped reports one finding per element when text and box overlap", () => {
  const text = makeText({
    selector: "#action-group",
    text: "Share and log",
    overflowX: "hidden",
    clientWidth: 100,
    scrollWidth: 140,
  });
  const box = makeBox({
    selector: "#action-group",
    overflowX: "hidden",
    clientWidth: 100,
    scrollWidth: 140,
    childCount: 2,
  });
  const findings = judgeClipped(makeLayout({ texts: [text], boxes: [box] }), makeContext());
  assert.equal(findings.length, 1);
  assert.equal(findings[0].text, "Share and log");
  assert.deepEqual(findings[0].numbers, { clientWidth: 100, scrollWidth: 140 });

  // A box whose matching text declares overflow visible still carries the
  // text sample into a finding when the box itself clips.
  const visibleText = makeText({
    selector: "#actions",
    text: "Share and log",
    overflowX: "visible",
    clientWidth: 100,
    scrollWidth: 100,
  });
  const clippingBox = makeBox({
    selector: "#actions",
    overflowX: "hidden",
    clientWidth: 100,
    scrollWidth: 140,
    childCount: 2,
  });
  const boxFindings = judgeClipped(makeLayout({ texts: [visibleText], boxes: [clippingBox] }), makeContext());
  assert.equal(boxFindings.length, 1);
  assert.equal(boxFindings[0].selector, "#actions");
  assert.equal(boxFindings[0].text, "Share and log");
  assert.deepEqual(boxFindings[0].numbers, { clientWidth: 100, scrollWidth: 140, childCount: 2 });
});

void test("parseRgbColor parses rgb, rgba, hex, percentages, and transparent", () => {
  assert.deepEqual(parseRgbColor("rgb(28, 25, 23)"), { r: 28, g: 25, b: 23, a: 1 });
  assert.deepEqual(parseRgbColor("RGB(1, 2, 3)"), { r: 1, g: 2, b: 3, a: 1 });
  assert.deepEqual(parseRgbColor("rgba(255, 0, 0, 0.25)"), { r: 255, g: 0, b: 0, a: 0.25 });
  assert.deepEqual(parseRgbColor("rgb(100% 50% 0% / 50%)"), { r: 255, g: 127.5, b: 0, a: 0.5 });
  assert.deepEqual(parseRgbColor("rgb(300, -5, 0)"), { r: 255, g: 0, b: 0, a: 1 });
  assert.deepEqual(parseRgbColor("#fff"), { r: 255, g: 255, b: 255, a: 1 });
  assert.deepEqual(parseRgbColor("#ff0000"), { r: 255, g: 0, b: 0, a: 1 });
  assert.deepEqual(parseRgbColor("#f008"), { r: 255, g: 0, b: 0, a: 0x88 / 255 });
  assert.deepEqual(parseRgbColor("#ff0000cc"), { r: 255, g: 0, b: 0, a: 0xcc / 255 });
  assert.deepEqual(parseRgbColor("color(srgb 100% 0% 0%)"), { r: 255, g: 0, b: 0, a: 1 });
  assert.deepEqual(parseRgbColor("transparent"), { r: 0, g: 0, b: 0, a: 0 });
  assert.deepEqual(parseRgbColor("rgba(0, 0, 0, 0)"), { r: 0, g: 0, b: 0, a: 0 });
});

void test("parseRgbColor rejects unparseable colors", () => {
  for (const value of ["", "red", "#12", "#ggg", "rgb(1, 2)", "rgb(a, b, c)", "color(srgb 1 2)", "rgb(1 2 3"]) {
    assert.equal(parseRgbColor(value), null, `expected ${JSON.stringify(value)} to be rejected`);
  }
});

void test("relativeLuminance follows the WCAG linear channel curve", () => {
  assertRatioClose(relativeLuminance({ r: 0, g: 0, b: 0, a: 1 }), 0);
  assertRatioClose(relativeLuminance({ r: 255, g: 255, b: 255, a: 1 }), 1);
  assertRatioClose(relativeLuminance({ r: 255, g: 0, b: 0, a: 1 }), 0.2126);
  assertRatioClose(relativeLuminance({ r: 128, g: 128, b: 128, a: 1 }), 0.21586050011389926);
});

void test("contrastRatio matches known ratios and recorded app colors", () => {
  assertRatioClose(contrastRatio("rgb(0, 0, 0)", "rgb(255, 255, 255)"), 21);
  assertRatioClose(contrastRatio("rgb(255, 255, 255)", "rgb(0, 0, 0)"), 21);
  assertRatioClose(contrastRatio("rgb(0, 0, 0)", "rgb(0, 0, 0)"), 1);
  assertRatioClose(contrastRatio("#777777", "#ffffff"), 4.478089453577214, 1e-4);
  assertRatioClose(contrastRatio("#767676", "#ffffff"), 4.542225484971096, 1e-4);

  // Recorded dark-page link and muted card text from the phone layouts.
  assertRatioClose(contrastRatio("rgb(87, 83, 78)", "rgb(20, 38, 28)"), 2.0793543417318006);
  assertRatioClose(contrastRatio("rgb(120, 113, 108)", "rgb(241, 234, 220)"), 4.007748364908945);
  assertRatioClose(contrastRatio("rgb(120, 113, 108)", "rgb(250, 246, 238)"), 4.450718441680251);
});

void test("contrastRatio composites translucent foreground and background colors", () => {
  assertRatioClose(contrastRatio("rgba(0, 0, 0, 0)", "rgb(255, 255, 255)"), 1);
  assertRatioClose(contrastRatio("rgba(0, 0, 0, 0.5)", "rgb(255, 255, 255)"), 3.976653024912438);
  assertRatioClose(contrastRatio("rgb(0, 0, 0)", "rgba(255, 255, 255, 0.5)"), 21);
  assertRatioClose(contrastRatio("rgba(0, 0, 0, 0.5)", "rgba(0, 0, 0, 0)"), 3.976653024912438);
});

void test("contrastRatio throws on invalid colors", () => {
  assert.throws(
    () => contrastRatio("not-a-color", "rgb(255, 255, 255)"),
    (error: unknown) => error instanceof Error && /invalid foreground color: not-a-color/.test(error.message),
  );
  assert.throws(
    () => contrastRatio("rgb(0, 0, 0)", "also-invalid"),
    (error: unknown) => error instanceof Error && /invalid background color: also-invalid/.test(error.message),
  );
});

void test("contrastThreshold applies the 24px and 18.66px bold large-text cutoffs", () => {
  assert.equal(contrastThreshold(14, 400), 4.5);
  assert.equal(contrastThreshold(18.65, 700), 4.5);
  assert.equal(contrastThreshold(18.66, 600), 4.5);
  assert.equal(contrastThreshold(18.66, 700), 3);
  assert.equal(contrastThreshold(23.99, 700), 3);
  assert.equal(contrastThreshold(24, 400), 3);
  assert.equal(contrastThreshold(32, 400), 3);
});

void test("judgeContrast fails low-contrast text and passes large text at 3:1", () => {
  const context = makeContext();
  const lowNormal = makeLayout({
    texts: [makeText({ selector: "#link", text: "Invite friends", color: "rgb(119, 119, 119)" })],
    contrast: [
      makeContrast({
        sample: "#link",
        color: "rgb(119, 119, 119)",
        background: "rgb(255, 255, 255)",
        fontSize: 14,
        fontWeight: 400,
        count: 2,
      }),
    ],
  });
  const normalResult = judgeContrast(lowNormal, context);
  assert.equal(normalResult.findings.length, 1);
  assert.equal(normalResult.findings[0].rule, "low-contrast");
  assert.equal(normalResult.findings[0].selector, "#link");
  assert.equal(normalResult.findings[0].text, "Invite friends");
  assert.equal(normalResult.findings[0].color, "rgb(119, 119, 119)");
  assert.equal(normalResult.findings[0].background, "rgb(255, 255, 255)");
  assert.equal(normalResult.findings[0].numbers.requiredRatio, 4.5);
  assert.equal(normalResult.findings[0].numbers.count, 2);
  assertRatioClose(normalResult.findings[0].numbers.contrastRatio ?? 0, 4.478089453577214, 1e-4);
  assert.equal(normalResult.unmeasured.length, 0);

  const passingSizes = makeLayout({
    texts: [
      makeText({ selector: "#large", text: "Large heading", fontSize: 24, fontWeight: 400, color: "#777777" }),
      makeText({ selector: "#bold-large", text: "Bold label", fontSize: 18.66, fontWeight: 700, color: "#777777" }),
    ],
    contrast: [
      makeContrast({
        sample: "#large",
        color: "#777777",
        background: "#ffffff",
        fontSize: 24,
        fontWeight: 400,
      }),
      makeContrast({
        sample: "#bold-large",
        color: "#777777",
        background: "#ffffff",
        fontSize: 18.66,
        fontWeight: 700,
      }),
    ],
  });
  assert.equal(judgeContrast(passingSizes, context).findings.length, 0);

  const failingSmallBold = makeLayout({
    texts: [makeText({ selector: "#bold-small", text: "Bold label", fontSize: 18.65, fontWeight: 700 })],
    contrast: [
      makeContrast({
        sample: "#bold-small",
        color: "#777777",
        background: "#ffffff",
        fontSize: 18.65,
        fontWeight: 700,
      }),
    ],
  });
  const smallBold = judgeContrast(failingSmallBold, context);
  assert.equal(smallBold.findings.length, 1);
  assert.equal(smallBold.findings[0].numbers.requiredRatio, 4.5);
});

void test("judgeContrast skips sr-only samples and reports unmeasured backgrounds", () => {
  const context = makeContext();
  const layout = makeLayout({
    texts: [
      makeText({
        selector: "#sr",
        text: "Screen reader hint",
        srOnly: true,
        background: null,
        backgroundUnmeasured: true,
      }),
      makeText({ selector: "#image", text: "Over a photo", background: null, backgroundUnmeasured: true }),
      makeText({
        selector: "#gradient",
        text: "Over a gradient",
        background: "rgb(250, 246, 238)",
        backgroundUnmeasured: true,
      }),
      makeText({ selector: "#invalid", text: "Bad color" }),
    ],
    contrast: [
      makeContrast({
        sample: "#sr",
        color: "rgb(200, 200, 200)",
        background: "rgb(250, 246, 238)",
      }),
      makeContrast({
        sample: "#image",
        color: "rgb(200, 200, 200)",
        background: null,
        fontSize: 13,
        fontWeight: 500,
        count: 4,
      }),
      makeContrast({
        sample: "#gradient",
        color: "rgb(200, 200, 200)",
        background: "rgb(250, 246, 238)",
        count: 2,
      }),
      makeContrast({
        sample: "#invalid",
        color: "not-a-color",
        background: "rgb(250, 246, 238)",
      }),
      makeContrast({
        sample: "#missing",
        color: "rgb(200, 200, 200)",
        background: "not-a-color",
      }),
    ],
  });
  const result = judgeContrast(layout, context);
  assert.equal(result.findings.length, 0);
  assert.equal(result.unmeasured.length, 4);
  assert.deepEqual(
    result.unmeasured.map((entry) => [entry.sample, entry.reason]),
    [
      ["#image", "unmeasured-background"],
      ["#gradient", "unmeasured-background"],
      ["#invalid", "invalid-color"],
      ["#missing", "invalid-color"],
    ],
  );
  assert.equal(result.unmeasured[0].background, null);
  assert.equal(result.unmeasured[0].fontSize, 13);
  assert.equal(result.unmeasured[0].fontWeight, 500);
  assert.equal(result.unmeasured[0].count, 4);
});

void test("judgeContrast deduped entries keep counts without the text sample", () => {
  const result = judgeContrast(
    makeLayout({
      contrast: [
        makeContrast({
          sample: "#missing",
          color: "rgb(119, 119, 119)",
          background: "rgb(255, 255, 255)",
          count: 9,
        }),
      ],
    }),
    makeContext(),
  );
  assert.equal(result.findings.length, 1);
  assert.equal(result.findings[0].selector, "#missing");
  assert.equal(result.findings[0].text, "");
  assert.equal(result.findings[0].numbers.count, 9);
});

void test("judgeLayout combines findings and counts by rule", () => {
  const layout = makeLayout({
    texts: [
      makeText({
        selector: "#title",
        text: "Narrow title",
        fontSize: 18,
        fontWeight: 600,
        lineCount: 8,
        maxLineWidth: 12,
        clientWidth: 12,
      }),
      makeText({
        selector: "#badge",
        text: "Clipped",
        overflowX: "hidden",
        clientWidth: 30,
        scrollWidth: 60,
      }),
      makeText({ selector: "#link", text: "Dark link", color: "rgb(87, 83, 78)", background: "rgb(20, 38, 28)" }),
    ],
    boxes: [],
    contrast: [
      makeContrast({
        sample: "#link",
        color: "rgb(87, 83, 78)",
        background: "rgb(20, 38, 28)",
        count: 1,
      }),
      makeContrast({
        sample: "#unmeasured",
        color: "rgb(200, 200, 200)",
        background: null,
      }),
    ],
  });
  const result = judgeLayout(layout, makeContext());
  assert.deepEqual(result.counts, { squeezed: 1, clipped: 1, "low-contrast": 1, "extra-primary": 0 });
  assert.deepEqual(
    result.findings.map((finding) => [finding.rule, finding.selector]),
    [
      ["squeezed", "#title"],
      ["clipped", "#badge"],
      ["low-contrast", "#link"],
    ],
  );
  assert.equal(result.unmeasuredContrast.length, 1);
  assert.equal(result.unmeasuredContrast[0].sample, "#unmeasured");
});

void test("formatFinding names the scenario, state, element, and numbers", () => {
  const squeezed = formatFinding(
    makeFinding({
      scenario: "week-solo",
      stage: "morning",
      persona: "ada",
      group: "me",
      viewport: "compact",
      theme: "paper-turf",
      selector: "#slip-panel > header > div:nth-of-type(1) > div:nth-of-type(1) > div > a",
      text: "+ New slip",
      numbers: { fontSize: 12, fontWeight: 500, lineCount: 3, maxLineWidth: 25.53125, clientWidth: 26 },
    }),
  );
  assert.equal(
    squeezed,
    "week-solo [stage morning, persona ada, group me, viewport compact, theme paper-turf]: " +
      'squeezed #slip-panel > header > div:nth-of-type(1) > div:nth-of-type(1) > div > a "+ New slip" ' +
      "(fontSize 12px, lineCount 3, maxLineWidth 25.53px, clientWidth 26px)",
  );

  const clipped = formatFinding(
    makeFinding({
      rule: "clipped",
      selector: "#action-group",
      text: "Share and log",
      numbers: { clientWidth: 160, scrollWidth: 200 },
    }),
  );
  assert.match(clipped, /clipped #action-group "Share and log" \(scrollWidth 200 > clientWidth 160\)$/);

  const clippedBox = formatFinding(
    makeFinding({
      rule: "clipped",
      selector: "#action-group",
      text: "",
      numbers: { clientWidth: 160, scrollWidth: 200, childCount: 3 },
    }),
  );
  assert.match(clippedBox, /clipped #action-group \(scrollWidth 200 > clientWidth 160, childCount 3\)$/);

  const contrast = formatFinding(
    makeFinding({
      rule: "low-contrast",
      selector: "#content > section > section:nth-of-type(4) > div > div:nth-of-type(2) > a:nth-of-type(1)",
      text: "Custom / recurring",
      color: "rgb(87, 83, 78)",
      background: "rgb(20, 38, 28)",
      numbers: {
        fontSize: 12,
        fontWeight: 500,
        contrastRatio: 2.0793543417318006,
        requiredRatio: 4.5,
        count: 2,
      },
    }),
  );
  assert.ok(
    contrast.endsWith(
      '"Custom / recurring" (contrast 2.08:1 < 4.5:1, fontSize 12px, fontWeight 500, count 2, ' +
        "rgb(87, 83, 78) on rgb(20, 38, 28))",
    ),
  );
});

void test("formatFinding falls back to signed-out and none for missing persona and group", () => {
  const line = formatFinding(
    makeFinding({
      scenario: "share-signed-out",
      persona: "",
      group: "",
      rule: "clipped",
      selector: "#share-card",
      text: "Sunday Parlay Club",
      numbers: { clientWidth: 40, scrollWidth: 90 },
    }),
  );
  assert.ok(line.startsWith("share-signed-out [stage morning, persona signed-out, group none, "));
});

void test("parseAllowances validates every field and reason", () => {
  const valid = parseAllowances([
    { scenario: "slip-settled-win", rule: "squeezed", selector: "#slip-title", reason: "Known open header squeeze" },
    { scenario: "week-solo", rule: "low-contrast", selector: "#custom-link", reason: "Fixed in follow-up" },
  ]);
  assert.deepEqual(valid, [
    { scenario: "slip-settled-win", rule: "squeezed", selector: "#slip-title", reason: "Known open header squeeze" },
    { scenario: "week-solo", rule: "low-contrast", selector: "#custom-link", reason: "Fixed in follow-up" },
  ]);

  assert.throws(() => parseAllowances({}), /must be an array/);
  assert.throws(() => parseAllowances(["bad"]), /allowance\[0\] must be an object/);
  assert.throws(() => parseAllowances([{}]), /allowance\[0\] is missing scenario/);
  assert.throws(
    () => parseAllowances([{ scenario: "a", rule: "squeezed", selector: "#a", reason: 7 }]),
    /allowance\[0\]\.reason must be a string/,
  );
  assert.throws(
    () => parseAllowances([{ scenario: "a", rule: "bogus", selector: "#a", reason: "why" }]),
    /allowance\[0\]\.rule must be one of squeezed, clipped, low-contrast/,
  );
  assert.deepEqual(parseAllowances([{ scenario: "a", rule: "squeezed", selector: "#a", reason: "   " }]), [
    { scenario: "a", rule: "squeezed", selector: "#a", reason: "   " },
  ]);
});

void test("loadAllowances reads and validates JSON files", async () => {
  assert.ok(DEFAULT_ALLOWANCES_PATH.endsWith(`phone-allow.json`));
  const dir = await mkdtemp(path.join(tmpdir(), "phone-rules-"));
  try {
    const good = path.join(dir, "good.json");
    await writeFile(
      good,
      JSON.stringify([{ scenario: "week-solo", rule: "clipped", selector: "#actions", reason: "Known open clip" }]),
      "utf8",
    );
    assert.deepEqual(await loadAllowances(good), [
      { scenario: "week-solo", rule: "clipped", selector: "#actions", reason: "Known open clip" },
    ]);

    const badJson = path.join(dir, "bad.json");
    await writeFile(badJson, "{ not json", "utf8");
    await assert.rejects(loadAllowances(badJson), /invalid JSON in .*bad\.json/);

    const badShape = path.join(dir, "bad-shape.json");
    await writeFile(badShape, JSON.stringify([{ scenario: "x", rule: "squeezed", selector: "#x" }]), "utf8");
    await assert.rejects(loadAllowances(badShape), /allowance\[0\] is missing reason/);
  } finally {
    await rm(dir, { recursive: true, force: true });
  }
});

void test("allowanceMatches compares scenario, rule, and selector only", () => {
  const finding = makeFinding({
    scenario: "week-solo",
    rule: "clipped",
    selector: "#actions",
    viewport: "large",
    theme: "almanac",
  });
  const allowance: Allowance = {
    scenario: "week-solo",
    rule: "clipped",
    selector: "#actions",
    reason: "Known open clip",
  };
  assert.equal(allowanceMatches(finding, allowance), true);
  assert.equal(allowanceMatches(finding, { ...allowance, scenario: "week-shared" }), false);
  assert.equal(allowanceMatches(finding, { ...allowance, rule: "squeezed" }), false);
  assert.equal(allowanceMatches(finding, { ...allowance, selector: "#other" }), false);
});

void test("applyAllowances separates used, stale, invalid, and remaining findings", () => {
  const allowedFinding = makeFinding({
    scenario: "week-solo",
    rule: "squeezed",
    selector: "#title",
  });
  const reasonlessFinding = makeFinding({
    scenario: "week-solo",
    rule: "clipped",
    selector: "#actions",
  });
  const remainingFinding = makeFinding({
    scenario: "week-shared",
    rule: "low-contrast",
    selector: "#link",
  });
  const usedAllowance: Allowance = {
    scenario: "week-solo",
    rule: "squeezed",
    selector: "#title",
    reason: "Known open header squeeze",
  };
  const reasonlessAllowance: Allowance = {
    scenario: "week-solo",
    rule: "clipped",
    selector: "#actions",
    reason: "   ",
  };
  const staleAllowance: Allowance = {
    scenario: "week-shared",
    rule: "clipped",
    selector: "#gone",
    reason: "No longer fires",
  };

  const result = applyAllowances(
    [allowedFinding, reasonlessFinding, remainingFinding],
    [usedAllowance, reasonlessAllowance, staleAllowance],
  );
  assert.deepEqual(result.allowed, [allowedFinding]);
  assert.deepEqual(result.remaining, [reasonlessFinding, remainingFinding]);
  assert.deepEqual(result.matches, [{ allowance: usedAllowance, finding: allowedFinding }]);
  assert.deepEqual(result.used, [usedAllowance]);
  assert.deepEqual(result.stale, [staleAllowance]);
  assert.deepEqual(result.invalid, [reasonlessAllowance]);
  assert.deepEqual(result.notChecked, []);
});

void test("applyAllowances scopes staleness to selected scenarios and reports skipped allowances", () => {
  const finding = makeFinding({
    scenario: "week-shared",
    rule: "low-contrast",
    selector: "#link",
  });
  const usedAllowance: Allowance = {
    scenario: "week-shared",
    rule: "low-contrast",
    selector: "#link",
    reason: "Known open contrast debt",
  };
  const skippedAllowance: Allowance = {
    scenario: "week-solo",
    rule: "clipped",
    selector: "#actions",
    reason: "Known open clip",
  };
  const staleAllowance: Allowance = {
    scenario: "week-shared",
    rule: "clipped",
    selector: "#gone",
    reason: "No longer fires",
  };

  const narrowed = applyAllowances(
    [finding],
    [usedAllowance, skippedAllowance, staleAllowance],
    new Set(["week-shared"]),
  );
  assert.deepEqual(narrowed.allowed, [finding]);
  assert.deepEqual(narrowed.used, [usedAllowance]);
  assert.deepEqual(narrowed.stale, [staleAllowance]);
  assert.deepEqual(narrowed.notChecked, [skippedAllowance]);
  assert.deepEqual(narrowed.remaining, []);
});

void test("applyAllowances matches one allowance across viewports and themes", () => {
  const compact = makeFinding({
    scenario: "slip-settled-win",
    rule: "squeezed",
    selector: "#slip-title",
    viewport: "compact",
    theme: "paper-turf",
  });
  const large = makeFinding({
    scenario: "slip-settled-win",
    rule: "squeezed",
    selector: "#slip-title",
    viewport: "large",
    theme: "almanac",
  });
  const allowance: Allowance = {
    scenario: "slip-settled-win",
    rule: "squeezed",
    selector: "#slip-title",
    reason: "Known open settled header squeeze",
  };
  const duplicate: Allowance = { ...allowance, reason: "Duplicate entry" };
  const result = applyAllowances([compact, large], [allowance, duplicate]);

  assert.deepEqual(result.allowed, [compact, large]);
  assert.equal(result.remaining.length, 0);
  assert.equal(result.matches.length, 2);
  assert.deepEqual(result.used, [allowance]);
  assert.deepEqual(result.stale, [duplicate]);
});

void test("formatAllowance prints the scenario, rule, selector, and reason", () => {
  assert.equal(
    formatAllowance({
      scenario: "week-solo",
      rule: "low-contrast",
      selector: "#content > a",
      reason: "Fixed in follow-up",
    }),
    "week-solo low-contrast #content > a: Fixed in follow-up",
  );
});

void test("recorded broken screens produce the expected failures and numbers", () => {
  const context = makeContext();

  // Settled-slip header squeeze at 412px and 360px: the title wraps to one
  // letter per line in a 6px and then 0px column, and the action link folds
  // into three lines. These numbers come from the settled slip header.
  const headerLayout = makeLayout({
    texts: [
      makeText({
        selector: "#slip-panel > header > div:nth-of-type(1) > div:nth-of-type(1) > div > h1",
        text: "Week 9 Sandbox",
        fontSize: 18,
        fontWeight: 600,
        lineCount: 12,
        maxLineWidth: 10.5,
        clientWidth: 6,
        scrollWidth: 6,
      }),
      makeText({
        selector: "#slip-panel > header > div:nth-of-type(1) > div:nth-of-type(1) > div > h1",
        text: "Week 9 Sandbox",
        fontSize: 18,
        fontWeight: 600,
        lineCount: 12,
        maxLineWidth: 10.5,
        clientWidth: 0,
        scrollWidth: 0,
      }),
      makeText({
        selector: "#slip-panel > header > div:nth-of-type(1) > div:nth-of-type(1) > div > a",
        text: "+ New slip",
        fontSize: 12,
        fontWeight: 500,
        lineCount: 3,
        maxLineWidth: 25.53125,
        clientWidth: 26,
        scrollWidth: 26,
      }),
    ],
  });
  const headerFindings = judgeSqueezed(headerLayout, context);
  assert.equal(headerFindings.length, 3);
  assert.deepEqual(headerFindings[0].numbers, {
    fontSize: 18,
    fontWeight: 600,
    lineCount: 12,
    maxLineWidth: 10.5,
    clientWidth: 6,
  });
  assert.deepEqual(headerFindings[1].numbers, {
    fontSize: 18,
    fontWeight: 600,
    lineCount: 12,
    maxLineWidth: 10.5,
    clientWidth: 0,
  });
  assert.deepEqual(headerFindings[2].numbers, {
    fontSize: 12,
    fontWeight: 500,
    lineCount: 3,
    maxLineWidth: 25.53125,
    clientWidth: 26,
  });

  // Clipped outcome stamp in the settled-slip header: 58px box around a 73px
  // label with hidden overflow.
  const stampText = makeText({
    selector: "#slip-panel > header > div:nth-of-type(2) > span",
    text: "Clean Hit",
    fontSize: 11,
    fontWeight: 700,
    overflowX: "hidden",
    clientWidth: 58,
    scrollWidth: 73,
  });
  const stampFindings = judgeClipped(makeLayout({ texts: [stampText] }), context);
  assert.equal(stampFindings.length, 1);
  assert.equal(stampFindings[0].text, "Clean Hit");
  assert.deepEqual(stampFindings[0].numbers, { clientWidth: 58, scrollWidth: 73 });

  // Recorded solo-week schedule description: five lines of one word at 360px.
  // The column is only as wide as its longest word, so the one-word-per-line
  // squeeze branch fires even though maxLineWidth is 76.47px.
  const scheduleColumn = makeText({
    selector: "#content > section > section:nth-of-type(4) > div > div:nth-of-type(1) > p",
    text: "Automatically create slips each week for recurring game slates.",
    fontSize: 12,
    fontWeight: 400,
    lineCount: 5,
    maxLineWidth: 76.46875,
    clientWidth: 77,
    scrollWidth: 77,
  });
  const scheduleFindings = judgeSqueezed(makeLayout({ texts: [scheduleColumn] }), context);
  assert.equal(scheduleFindings.length, 1);
  assert.equal(scheduleFindings[0].rule, "squeezed");
  assert.equal(scheduleFindings[0].text, "Automatically create slips each week for recurring game slates.");
  assert.deepEqual(scheduleFindings[0].numbers, {
    fontSize: 12,
    fontWeight: 400,
    lineCount: 5,
    maxLineWidth: 76.46875,
    clientWidth: 77,
  });

  // Dark-page link using surface ink colors: 2.08:1 against the page.
  const darkLinkText = makeText({
    selector: "#content > section > section:nth-of-type(4) > div > div:nth-of-type(2) > a:nth-of-type(1)",
    text: "Custom / recurring",
    fontSize: 12,
    fontWeight: 500,
    color: "rgb(87, 83, 78)",
    background: "rgb(20, 38, 28)",
  });
  const darkLinkContrast = makeContrast({
    sample: darkLinkText.selector,
    color: darkLinkText.color,
    background: darkLinkText.background,
    fontSize: 12,
    fontWeight: 500,
    count: 2,
  });
  const contrastResult = judgeContrast(
    makeLayout({ texts: [darkLinkText], contrast: [darkLinkContrast] }),
    makeContext({ scenario: "week-solo", persona: "ada", group: "me", viewport: "compact" }),
  );
  assert.equal(contrastResult.findings.length, 1);
  const darkLinkFinding = contrastResult.findings[0];
  assert.equal(darkLinkFinding.rule, "low-contrast");
  assert.equal(darkLinkFinding.text, "Custom / recurring");
  assert.equal(darkLinkFinding.color, "rgb(87, 83, 78)");
  assert.equal(darkLinkFinding.background, "rgb(20, 38, 28)");
  assert.equal(darkLinkFinding.numbers.requiredRatio, 4.5);
  assert.equal(darkLinkFinding.numbers.count, 2);
  assertRatioClose(darkLinkFinding.numbers.contrastRatio ?? 0, 2.0793543417318006);
});

void test("judgePrimaryActions allows zero or one primary and reports each extra primary", () => {
  const context = makeContext({ scenario: "bankroll", viewport: "reference" });

  assert.deepEqual(judgePrimaryActions(makeLayout({ primaryActions: [] }), context), []);
  assert.deepEqual(
    judgePrimaryActions(makeLayout({ primaryActions: [{ selector: "#add-entry", text: "Add entry" }] }), context),
    [],
  );

  const twoFindings = judgePrimaryActions(
    makeLayout({
      primaryActions: [
        { selector: "#add-entry", text: "Add entry" },
        { selector: "#save-limits", text: "Save sizing & limits" },
      ],
    }),
    context,
  );
  assert.equal(twoFindings.length, 1);
  assert.equal(twoFindings[0].rule, "extra-primary");
  assert.equal(twoFindings[0].selector, "#save-limits");
  assert.equal(twoFindings[0].text, "Save sizing & limits");
  assert.equal(twoFindings[0].numbers.count, 2);

  const layoutResult = judgeLayout(
    makeLayout({
      primaryActions: [
        { selector: "#first", text: "First" },
        { selector: "#second", text: "Second" },
        { selector: "#third", text: "Third" },
      ],
    }),
    context,
  );
  assert.equal(layoutResult.counts["extra-primary"], 2);
  assert.equal(layoutResult.findings.length, 2);
  assert.equal(layoutResult.findings[0].selector, "#second");
  assert.equal(layoutResult.findings[0].numbers.count, 3);
  assert.equal(layoutResult.findings[1].selector, "#third");
  assert.equal(layoutResult.findings[1].numbers.count, 3);
});

void test("formatFinding and applyAllowances handle extra-primary", () => {
  const finding = makeFinding({
    rule: "extra-primary",
    selector: "#save-limits",
    text: "Save sizing & limits",
    numbers: { count: 2 },
  });
  const formatted = formatFinding(finding);
  assert.match(formatted, /extra-primary #save-limits "Save sizing & limits"/);
  assert.match(formatted, /2 primary actions/);

  const allowances = parseAllowances([
    {
      scenario: finding.scenario,
      rule: "extra-primary",
      selector: "#save-limits",
      reason: "Test allowance for extra primary",
    },
  ]);
  const applied = applyAllowances([finding], allowances);
  assert.equal(applied.allowed.length, 1);
  assert.equal(applied.remaining.length, 0);
  assert.equal(applied.stale.length, 0);
});
