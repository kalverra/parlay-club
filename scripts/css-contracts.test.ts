// Fast static contract tests for Tailwind theme sources and compiled app.css.
// Replaces Go tests that grepped minified CSS strings.

import assert from "node:assert/strict";
import { readdirSync, readFileSync } from "node:fs";
import path from "node:path";
import { describe, test } from "node:test";

const REPO_ROOT = path.resolve(import.meta.dirname, "..");
const TAILWIND_DIR = path.join(REPO_ROOT, "web", "tailwind");
const STATIC_DIR = path.join(REPO_ROOT, "web", "static");

const THEME_IDS = ["paper-turf", "redzone", "almanac", "thanksgiving", "christmas"] as const;

const FONT_FILES = [
  "barlow-condensed-v13-latin-600.woff2",
  "barlow-condensed-v13-latin-700.woff2",
  "ibm-plex-mono-v23-latin-400.woff2",
  "ibm-plex-mono-v23-latin-500.woff2",
  "ibm-plex-mono-v23-latin-600.woff2",
  "space-grotesk-v22-latin-500-700.woff2",
] as const;

interface ThemePair {
  name: string;
  bg: string;
  fg: string;
  base: string;
}

interface RgbaColor {
  r: number;
  g: number;
  b: number;
  a: number;
}

function walkCSSFiles(dir: string): string[] {
  const results: string[] = [];
  for (const entry of readdirSync(dir, { withFileTypes: true })) {
    const full = path.join(dir, entry.name);
    if (entry.isDirectory()) {
      results.push(...walkCSSFiles(full));
    } else if (entry.name.endsWith(".css")) {
      results.push(full);
    }
  }
  return results.sort();
}

function readTailwindSource(): string {
  return walkCSSFiles(TAILWIND_DIR)
    .map((file) => readFileSync(file, "utf8"))
    .join("\n");
}

function readCompiledCSS(): string {
  return readFileSync(path.join(STATIC_DIR, "app.css"), "utf8");
}

function escapeRegex(value: string): string {
  return value.replace(/[.*+?^${}()|[\]\\]/g, "\\$&");
}

function compactCSS(css: string): string {
  return css.replace(/\s+/g, "");
}

function stripComments(css: string): string {
  return css.replace(/\/\*[\s\S]*?\*\//g, "");
}

function themeBlockCSS(css: string, theme: string): string {
  const re = new RegExp(`\\[data-theme="${escapeRegex(theme)}"\\]\\s*\\{([^}]*)\\}`);
  const match = re.exec(css);
  assert.ok(match, `missing theme block for ${theme}`);
  return match[1];
}

function themeTokens(css: string, theme: string): Map<string, string> {
  const block = themeBlockCSS(css, theme);
  const tokens = new Map<string, string>();
  const tokenRe = /(--[a-z0-9-]+)\s*:\s*([^;]+);/g;
  for (const match of block.matchAll(tokenRe)) {
    tokens.set(match[1], match[2].trim());
  }
  return tokens;
}

function parseThemePairs(css: string): ThemePair[] {
  const stripped = stripComments(css);
  const declRe = /(--pair-[a-z0-9-]+)\s*:\s*([^;]+);/g;
  const varRe = /var\((--[a-z0-9-]+)\)/g;
  const pairs: ThemePair[] = [];
  for (const match of stripped.matchAll(declRe)) {
    const name = match[1];
    const vars = Array.from(match[2].matchAll(varRe), (m) => m[1]);
    assert.ok(
      vars.length === 2 || vars.length === 3,
      `pair ${name} must declare 2 or 3 var(--token) entries, got ${JSON.stringify(match[2])}`,
    );
    pairs.push({
      name,
      bg: vars[0],
      fg: vars[1],
      base: vars[2] ?? "",
    });
  }
  return pairs;
}

function parseCSSColor(raw: string): RgbaColor {
  const value = raw.trim();
  if (value.startsWith("#")) {
    const hex = value.slice(1);
    if (hex.length === 3) {
      return {
        r: Number.parseInt(hex[0] + hex[0], 16),
        g: Number.parseInt(hex[1] + hex[1], 16),
        b: Number.parseInt(hex[2] + hex[2], 16),
        a: 1,
      };
    }
    if (hex.length === 6) {
      return {
        r: Number.parseInt(hex.slice(0, 2), 16),
        g: Number.parseInt(hex.slice(2, 4), 16),
        b: Number.parseInt(hex.slice(4, 6), 16),
        a: 1,
      };
    }
    assert.fail(`unsupported hex color ${JSON.stringify(raw)}`);
  }

  const rgbRe = /^rgba?\(\s*([0-9.]+)\s*[,\s]\s*([0-9.]+)\s*[,\s]\s*([0-9.]+)(?:\s*[/,]\s*([0-9.]+%?))?\s*\)$/;
  const match = rgbRe.exec(value);
  assert.ok(match, `unsupported CSS color ${JSON.stringify(raw)}`);

  let a = 1;
  if (match[4]) {
    a = match[4].endsWith("%") ? Number.parseFloat(match[4].slice(0, -1)) / 100 : Number.parseFloat(match[4]);
  }
  return {
    r: Number.parseFloat(match[1]),
    g: Number.parseFloat(match[2]),
    b: Number.parseFloat(match[3]),
    a,
  };
}

function compositeRGBA(top: RgbaColor, bottom: RgbaColor): RgbaColor {
  const alpha = top.a + bottom.a * (1 - top.a);
  if (alpha <= 0) {
    return { r: 0, g: 0, b: 0, a: 0 };
  }
  return {
    r: (top.r * top.a + bottom.r * bottom.a * (1 - top.a)) / alpha,
    g: (top.g * top.a + bottom.g * bottom.a * (1 - top.a)) / alpha,
    b: (top.b * top.a + bottom.b * bottom.a * (1 - top.a)) / alpha,
    a: alpha,
  };
}

function relativeLuminance(r: number, g: number, b: number): number {
  const linear = (channel: number): number =>
    channel <= 0.04045 ? channel / 12.92 : Math.pow((channel + 0.055) / 1.055, 2.4);
  return 0.2126 * linear(r) + 0.7152 * linear(g) + 0.0722 * linear(b);
}

function contrastRatio(fg: RgbaColor, bg: RgbaColor): number {
  const l1 = relativeLuminance(fg.r / 255, fg.g / 255, fg.b / 255);
  const l2 = relativeLuminance(bg.r / 255, bg.g / 255, bg.b / 255);
  const lighter = Math.max(l1, l2);
  const darker = Math.min(l1, l2);
  return (lighter + 0.05) / (darker + 0.05);
}

function cssRuleBodies(css: string): Map<string, string[]> {
  const cleaned = stripComments(css);
  const bodies = new Map<string, string[]>();
  const ruleRe = /([^{}]+)\{([^{}]*)\}/g;
  for (const match of cleaned.matchAll(ruleRe)) {
    const body = match[2];
    for (const rawSelector of match[1].split(",")) {
      const selector = rawSelector.trim().replace(/\s+/g, " ");
      if (!selector) continue;
      const list = bodies.get(selector);
      if (list) {
        list.push(body);
      } else {
        bodies.set(selector, [body]);
      }
    }
  }
  return bodies;
}

function sharedRuleBody(bodies: Map<string, string[]>, selectors: string[]): string {
  const first = bodies.get(selectors[0]) ?? [];
  for (const candidate of first) {
    if (selectors.slice(1).every((sel) => (bodies.get(sel) ?? []).includes(candidate))) {
      return candidate;
    }
  }
  assert.fail(`no CSS rule shares a body across ${selectors.join(", ")}`);
}

function compiledRuleBody(css: string, selector: string): string {
  const re = new RegExp(`${escapeRegex(selector)}\\s*\\{([^}]*)\\}`);
  const match = re.exec(css);
  assert.ok(match, `missing compiled rule for ${selector}`);
  return match[1];
}

function reducedMotionCSS(css: string): string {
  const marker = /@media\s*\(prefers-reduced-motion:\s*reduce\)\s*\{/g;
  const blocks: string[] = [];
  for (const match of css.matchAll(marker)) {
    const start = match.index + match[0].length;
    let depth = 1;
    for (let i = start; i < css.length && depth > 0; i++) {
      if (css[i] === "{") depth++;
      else if (css[i] === "}") depth--;
      if (depth === 0) {
        blocks.push(css.slice(start, i));
        break;
      }
    }
  }
  assert.ok(blocks.length > 0, "compiled app.css missing prefers-reduced-motion block");
  return blocks.join("\n");
}

const inputCSS = readTailwindSource();
const compiledCSS = readCompiledCSS();
const compiledCompact = compactCSS(compiledCSS);

void describe("theme tokens and contrast pairs", () => {
  void test("every theme defines the same tokens as paper-turf", () => {
    const baseKeys = Array.from(themeTokens(inputCSS, "paper-turf").keys()).sort();
    assert.ok(baseKeys.length > 0);
    for (const theme of THEME_IDS) {
      const keys = Array.from(themeTokens(inputCSS, theme).keys()).sort();
      assert.deepEqual(keys, baseKeys, `theme ${theme} token keys diverge from paper-turf`);
    }
  });

  void test("declared theme pairs meet WCAG 4.5:1 AA in every theme", () => {
    const pairsCSS = readFileSync(path.join(TAILWIND_DIR, "pairs.css"), "utf8");
    const themesCSS = readFileSync(path.join(TAILWIND_DIR, "themes.css"), "utf8");
    const pairs = parseThemePairs(pairsCSS);
    assert.ok(pairs.length > 0);

    const referenced = new Set<string>();
    for (const pair of pairs) {
      referenced.add(pair.bg);
      referenced.add(pair.fg);
      if (pair.base) referenced.add(pair.base);
    }

    for (const theme of THEME_IDS) {
      const tokens = themeTokens(themesCSS, theme);
      for (const token of referenced) {
        assert.ok(tokens.has(token), `theme ${theme} missing token ${token} from pairs.css`);
      }

      for (const pair of pairs) {
        const bgRaw = tokens.get(pair.bg);
        const fgRaw = tokens.get(pair.fg);
        assert.ok(bgRaw, `theme ${theme} missing ${pair.bg} for ${pair.name}`);
        assert.ok(fgRaw, `theme ${theme} missing ${pair.fg} for ${pair.name}`);

        let bg = parseCSSColor(bgRaw);
        let fg = parseCSSColor(fgRaw);

        if (bg.a < 0.999) {
          assert.ok(pair.base, `theme ${theme} ${pair.name} has translucent bg ${pair.bg} without base`);
          const baseRaw = tokens.get(pair.base);
          assert.ok(baseRaw, `theme ${theme} missing base ${pair.base} for ${pair.name}`);
          const base = parseCSSColor(baseRaw);
          assert.ok(base.a >= 0.999, `theme ${theme} base ${pair.base} must be opaque`);
          bg = compositeRGBA(bg, base);
        }
        if (fg.a < 0.999) {
          fg = compositeRGBA(fg, bg);
        }

        const ratio = contrastRatio(fg, bg);
        assert.ok(
          ratio >= 4.5,
          `theme ${theme} ${pair.name}: ${pair.fg} (${fgRaw}) on ${pair.bg} (${bgRaw}) [base=${pair.base}] contrast is ${ratio.toFixed(2)}:1, want >= 4.50:1`,
        );
      }
    }

    for (const token of referenced) {
      assert.ok(compiledCSS.includes(`${token}:`), `compiled app.css missing token ${token}`);
    }
  });

  void test("chance spectrum tokens stay isolated from semantic palettes", () => {
    const chanceTokens = [
      "--chance-1",
      "--chance-1-border",
      "--chance-1-ink",
      "--chance-2",
      "--chance-2-border",
      "--chance-2-ink",
      "--chance-3",
      "--chance-3-border",
      "--chance-3-ink",
      "--chance-4",
      "--chance-4-border",
      "--chance-4-ink",
    ];
    for (const theme of THEME_IDS) {
      const tokens = themeTokens(inputCSS, theme);
      for (const token of chanceTokens) {
        const val = tokens.get(token);
        assert.ok(val, `missing ${token} in theme ${theme}`);
        for (const reserved of ["--positive", "--danger", "--warning", "--grade-"]) {
          assert.ok(!val.includes(reserved), `${token} in theme ${theme} must not reuse ${reserved}`);
        }
      }
    }
    assert.ok(compiledCSS.includes("--chance-1"));
    for (const cls of ["chance-1", "chance-2", "chance-3", "chance-4"]) {
      assert.ok(inputCSS.includes(`.${cls}`));
      assert.ok(compiledCSS.includes(`.${cls}`));
    }
  });

  void test("build grade tokens stay isolated from --positive", () => {
    const gradeTokens = [
      "--grade-clean",
      "--grade-clean-soft",
      "--grade-clean-ink",
      "--grade-solid",
      "--grade-solid-soft",
      "--grade-solid-ink",
    ];
    for (const theme of THEME_IDS) {
      const tokens = themeTokens(inputCSS, theme);
      for (const token of gradeTokens) {
        const val = tokens.get(token);
        assert.ok(val, `missing ${token} in theme ${theme}`);
        assert.ok(!val.includes("--positive"), `${token} in ${theme} must not reuse --positive`);
      }
      const compiledRe = new RegExp(
        `\\[data-theme=${escapeRegex(theme)}\\][^{]*\\{[^}]*--grade-clean:[^}]*--grade-solid:`,
      );
      assert.match(compiledCSS, compiledRe, `compiled app.css missing grade tokens for ${theme}`);
    }

    const ruleRe = /(\.(?:grade|price)-[a-z-]+(?:\s*,\s*\.(?:grade|price)-[a-z-]+)*)\s*\{([^}]*)\}/g;
    for (const [name, css] of [
      ["tailwind source", inputCSS],
      ["app.css", compiledCSS],
    ] as const) {
      const seen = new Map<string, string>();
      for (const match of css.matchAll(ruleRe)) {
        assert.ok(!match[2].includes("--positive"), `${name} rule ${match[1]} uses --positive`);
        seen.set(match[1], match[2]);
      }
      const checks: Array<[string, string]> = [
        [".grade-a", "--grade-clean"],
        [".grade-a", "--grade-clean-soft"],
        [".grade-a", "--grade-clean-ink"],
        [".grade-b", "--grade-solid"],
        [".grade-b", "--grade-solid-soft"],
        [".grade-b", "--grade-solid-ink"],
        [".price-good", "--grade-clean"],
        [".price-good", "--grade-clean-soft"],
        [".price-good", "--grade-clean-ink"],
        [".price-fair", "--grade-solid"],
        [".price-fair", "--grade-solid-soft"],
        [".price-fair", "--grade-solid-ink"],
        [".price-rip-off", "--danger"],
        [".price-rip-off", "--danger-soft"],
        [".price-rip-off", "--danger-ink"],
      ];
      for (const [selector, token] of checks) {
        assert.ok(seen.get(selector)?.includes(token), `${name} ${selector} should use ${token}`);
      }
    }
  });

  void test("shared-controls.css uses tokens and no hardcoded hex colors", () => {
    const css = readFileSync(path.join(TAILWIND_DIR, "components", "shared-controls.css"), "utf8");
    for (const want of [
      "primary",
      "secondary",
      "quiet",
      "danger",
      "var(--accent)",
      "var(--accent-ink)",
      "var(--surface)",
      "var(--surface-ink)",
      "var(--line-strong)",
    ]) {
      assert.ok(css.includes(want), `shared-controls.css missing ${want}`);
    }
    assert.doesNotMatch(css, /#[0-9a-fA-F]{3,8}\b/);
  });

  void test("holiday header decorations do not animate or intercept pointers", () => {
    for (const theme of ["thanksgiving", "christmas"] as const) {
      const re = new RegExp(`\\[data-theme="${theme}"\\]\\s*\\.ui-site-header::after\\s*\\{([^}]*)\\}`);
      const match = re.exec(inputCSS);
      assert.ok(match, `missing ${theme} header decoration rule`);
      assert.ok(match[1].includes("pointer-events: none"));
      assert.ok(match[1].includes("top: 100%"));
      assert.ok(match[1].includes('content: ""'));
      assert.ok(!match[1].includes("animation"));
      assert.ok(compiledCSS.includes(`[data-theme=${theme}] .ui-site-header:after`));
    }
  });
});

void describe("compiled app.css contracts", () => {
  void test("ticket card and market button classes share surface and state rules", () => {
    const classes = [
      "ui-ticket-card",
      "ui-ticket-header",
      "ui-ticket-rows",
      "ui-ticket-row",
      "ui-ticket-ou-grid",
      "ui-ticket-cell",
      "ui-ticket-cell--good",
      "ui-ticket-cell--fair",
      "ui-ticket-cell--ripoff",
      "ui-ticket-cell--picked",
      "ui-market-btn",
      "ui-market-btn--good",
      "ui-market-btn--fair",
      "ui-market-btn--ripoff",
      "ui-market-btn--picked",
    ];
    for (const cls of classes) {
      assert.ok(inputCSS.includes(`.${cls}`), `tailwind source missing .${cls}`);
      assert.ok(compiledCSS.includes(`.${cls}`), `app.css missing .${cls}`);
    }

    const bodies = cssRuleBodies(inputCSS);
    const surface = sharedRuleBody(bodies, [".ui-ticket-cell", ".ui-market-btn"]);
    assert.match(surface, /min-height\s*:\s*2\.75rem\s*;/);
    for (const state of ["good", "fair", "ripoff", "picked"]) {
      sharedRuleBody(bodies, [`.ui-ticket-cell--${state}`, `.ui-market-btn--${state}`]);
    }
    sharedRuleBody(bodies, [
      ".ui-ticket-cell--picked:hover:not(:disabled)",
      ".ui-market-btn--picked:hover:not(:disabled)",
    ]);

    assert.ok(compiledCSS.includes("[data-theme=redzone] .ui-ticket-card"));
    assert.ok(compiledCSS.includes("[data-theme=almanac] .ui-ticket-card"));
  });

  void test("shared UI primitives keep tokens, focus rings, theme overrides, and reduced motion", () => {
    const classes = [
      "ui-btn",
      "ui-btn--primary",
      "ui-btn--secondary",
      "ui-btn--ghost",
      "ui-btn--danger",
      "ui-btn--sm",
      "ui-badge",
      "ui-badge--pill",
      "ui-chip",
      "ui-segmented",
      "ui-disclosure-chevron",
      "ui-disclosure-body",
      "ui-strip",
      "ui-confirm-pulse",
      "ui-page-title",
      "ui-section-label",
      "ui-card-title",
    ];
    for (const cls of classes) {
      assert.ok(inputCSS.includes(`.${cls}`), `tailwind source missing .${cls}`);
      assert.ok(compiledCSS.includes(`.${cls}`), `app.css missing .${cls}`);
    }

    for (const want of [
      ".ui-btn:focus-visible",
      ".ui-chip:focus-visible",
      ".ui-segmented>:focus-visible",
      "details[open]>summary .ui-disclosure-chevron",
      ".ui-strip[data-strip-scrollable]",
      ".ui-chip[aria-pressed=true]",
      ".ui-chip.is-active",
      ".ui-chip[aria-current=true]",
      "@keyframes ui-disclosure-open",
      "@keyframes ui-confirm-pulse",
      "[data-theme=almanac].ui-btn:not(.ui-btn--ghost)",
      "[data-theme=almanac].ui-badge",
      "[data-theme=redzone].ui-btn",
    ]) {
      assert.ok(compiledCompact.includes(compactCSS(want)), `app.css missing ${want}`);
    }

    for (const [selector, tokens] of [
      [".ui-btn--primary", ["--accent", "--accent-ink"]],
      [".ui-btn--secondary", ["--surface", "--line-strong", "--surface-ink"]],
      [".ui-btn--danger", ["--danger", "--danger-soft", "--danger-ink"]],
      [".ui-badge", ["--surface-2", "--line-strong", "--surface-2-ink-muted"]],
      [".ui-chip", ["--surface", "--line-strong", "--surface-ink"]],
      [".ui-segmented", ["--surface-2", "--line"]],
    ] as const) {
      const rule = compiledRuleBody(compiledCSS, selector);
      for (const token of tokens) {
        assert.ok(rule.includes(token), `${selector} should use ${token}`);
      }
    }

    const reduced = compactCSS(reducedMotionCSS(compiledCSS));
    for (const want of [
      ".ui-confirm-pulse",
      ".ui-disclosure-body",
      ".ui-disclosure-chevron",
      ".ui-btn",
      ".ui-chip",
      ".ui-segmented>button",
      ".ui-btn:active:not(:disabled)",
      ".ui-chip:active:not(:disabled)",
      "dialog.leg-sheet",
      "dialog.leg-sheet::backdrop",
      "transition:none",
    ]) {
      assert.ok(reduced.includes(want), `reduced-motion CSS missing ${want}`);
    }
  });

  void test("type-scale roles keep declarations, >=12px size, no color, and layer order", () => {
    const roles: Array<[string, string[]]> = [
      [".ui-page-title", ["font-family:var(--font-head)", "font-size:1.125rem", "font-weight:600", "line-height:1.25"]],
      [
        ".ui-section-label",
        [
          "font-family:var(--font-code)",
          "font-size:.75rem",
          "font-weight:700",
          "line-height:1rem",
          "letter-spacing:.025em",
          "text-transform:uppercase",
        ],
      ],
      [".ui-card-title", ["font-size:.875rem", "font-weight:600", "line-height:1.25rem"]],
    ];

    const componentsIdx = compiledCSS.indexOf("@layer components{");
    const utilitiesIdx = compiledCSS.indexOf("@layer utilities{");
    const semanticIdx = compiledCSS.indexOf(".chance-1{");
    assert.ok(componentsIdx >= 0 && utilitiesIdx >= 0 && semanticIdx >= 0);

    for (const [selector, wants] of roles) {
      const re = new RegExp(`${escapeRegex(selector)}\\{([^}]*)\\}`);
      const match = re.exec(compiledCSS);
      assert.ok(match, `missing compiled rule for ${selector}`);
      for (const want of wants) {
        assert.ok(match[1].includes(want), `${selector} missing ${want}`);
      }
      assert.doesNotMatch(match[1], /(?:^|;)\s*color\s*:/, `${selector} must not set color`);

      const sizeMatch = /font-size\s*:\s*([0-9]*\.?[0-9]+)rem/.exec(match[1]);
      assert.ok(sizeMatch, `${selector} missing rem font-size`);
      assert.ok(Number.parseFloat(sizeMatch[1]) >= 0.75, `${selector} below 12px floor`);

      assert.ok(match.index > componentsIdx, `${selector} must be inside @layer components`);
      assert.ok(match.index < semanticIdx, `${selector} must precede semantic rules`);
      assert.ok(match.index < utilitiesIdx, `${selector} must precede @layer utilities`);
    }

    assert.ok(compiledCSS.includes(".ui-page-title{font-size:1.25rem}"));
  });

  void test("phone density tokens, compact hit expanders, and pick row geometry", () => {
    for (const want of [
      "--page-gutter-x:.625rem",
      "--page-gutter-t:.625rem",
      "--card-pad-x:.625rem",
      "--card-pad-y:.5rem",
      "--stack-gap:.625rem",
      "@media (min-width:640px){:root{--page-gutter-x:1rem;--page-gutter-t:1rem;--card-pad-x:1rem;--card-pad-y:.875rem;--stack-gap:1rem}}",
      ".ui-card-pad{padding:var(--card-pad-y) var(--card-pad-x)}",
      ".ui-row-list{",
      ".ui-row-item{",
      ".ui-identity-wrap{",
      ".ui-chip--compact{",
      '.ui-chip--compact:after{content:"";position:absolute;inset:-.5rem 0}',
      '.ui-help-bubble:after{content:"";position:absolute;inset:-.875rem}',
      '.ui-switch:after{content:"";position:absolute;inset:-.625rem -.375rem}',
      ".ui-strip:has(.ui-chip--compact){margin-block:-.5rem;padding-block:.5rem}",
      "grid-template-columns:minmax(0,1fr) 6rem 6rem",
      "grid-template-columns:minmax(0,1fr) 6rem;",
      "grid-template-columns:minmax(0,1fr) 6.5rem 6.5rem",
      "padding-inline:.125rem",
      "--text-2xs:.6875rem",
    ]) {
      assert.ok(compiledCSS.includes(want), `app.css missing ${want}`);
    }

    const chipIdx = compiledCSS.indexOf(".ui-chip{");
    const compactIdx = compiledCSS.indexOf(".ui-chip--compact{");
    assert.ok(chipIdx >= 0 && compactIdx > chipIdx);

    const cellRule = compiledRuleBody(compiledCSS, ".ui-ticket-cell,.ui-market-btn");
    assert.ok(cellRule.includes("min-height:2.75rem"));
    assert.ok(cellRule.includes("padding:.25rem"));
  });

  void test("tab bar and pick dock share --tab-bar-h and stacking rules", () => {
    for (const want of [
      ":root{--tab-bar-h:3.25rem;--dock-reserve:15rem}",
      ".ui-tab-bar{min-height:var(--tab-bar-h)}",
      ".ui-tab-bar [aria-current=page]:before",
      "body:has(.ui-tab-bar) .ui-pick-dock{bottom:calc(var(--tab-bar-h) + env(safe-area-inset-bottom));padding-bottom:0}",
      "#content:has(.ui-pick-dock){padding-bottom:calc(var(--dock-reserve) + env(safe-area-inset-bottom))}",
    ]) {
      assert.ok(compiledCompact.includes(compactCSS(want)), `app.css missing ${want}`);
    }
    assert.match(compiledCSS, /\.ui-tab-bar\{[^}]*height:calc\(var\(--tab-bar-h\)/);
    assert.match(compiledCSS, /\.ui-pick-dock\{[^}]*margin-bottom:0/);
    assert.match(compiledCSS, /\.ui-pick-page>\.ui-pick-dock\{[^}]*position:static/);
  });

  void test("motion, disclosures, popovers, charts, and scoped delete busy states", () => {
    for (const want of [
      "details:not([open])>:not(summary){display:none}",
      "[data-play-marker-wrap][data-play-open=true]{z-index:30}",
      "[data-chance-explain]",
      "@keyframes live-flash",
      ".live-flash",
      "@keyframes slip-chart-pulse",
      ".slip-chart-pulse",
      "@keyframes ui-confirm-pulse",
      ".ui-confirm-pulse",
      ".ui-tap-pending",
      "[data-record-chart]",
      "[data-chart-point]",
      ".is-active",
      ":focus-visible",
      "[data-chart-popover]",
      "dialog.leg-sheet[open]{opacity:1;transform:translateY(0)}",
      "dialog.leg-sheet[open]::backdrop{opacity:1}",
      "@starting-style{dialog.leg-sheet[open]{opacity:0;transform:translateY(.75rem)}}",
      "@starting-style{dialog.leg-sheet[open]::backdrop{opacity:0}}",
      "li.htmx-request .leg-delete-label",
      "li.htmx-request .leg-delete-busy",
    ]) {
      assert.ok(compiledCompact.includes(compactCSS(want)), `app.css missing ${want}`);
    }

    assert.ok(!compiledCSS.includes(",.htmx-request .leg-delete-label"));
    assert.ok(!compiledCSS.includes("}.htmx-request .leg-delete-busy"));

    const sheetRule = compiledRuleBody(compiledCSS, "dialog.leg-sheet");
    assert.ok(sheetRule.includes("overscroll-behavior:contain"));
    assert.ok(sheetRule.includes("allow-discrete"));
  });

  void test("self-hosted fonts only and no Google Fonts references", () => {
    assert.ok(!compiledCSS.includes("fonts.googleapis.com"));
    assert.ok(!compiledCSS.includes("fonts.gstatic.com"));
    assert.ok(compiledCSS.includes("font-display:swap"));
    for (const name of FONT_FILES) {
      assert.ok(compiledCSS.includes(`/static/${name}`), `app.css missing /static/${name}`);
    }
  });
});
