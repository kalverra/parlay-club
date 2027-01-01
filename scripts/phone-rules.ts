// Pure layout rules and allowance matching for the phone review harness.
//
// The page collector returns raw geometry and color facts. This module judges
// those facts without a browser: squeeze and clip geometry, WCAG contrast,
// named allowances, and deterministic finding formatting.

import { readFile } from "node:fs/promises";
import path from "node:path";
import { fileURLToPath } from "node:url";
import type { LayoutMeasurement, LayoutText } from "./phone-harness.ts";

export const RULE_NAMES = ["squeezed", "clipped", "low-contrast", "extra-primary"] as const;

export type RuleName = (typeof RULE_NAMES)[number];

const SQUEEZE_MIN_LENGTH = 8;
const SQUEEZE_MIN_LINES = 3;
const SQUEEZE_LINE_WIDTH_RATIO = 2.5;
const SQUEEZE_CLIENT_WIDTH_RATIO = 1.2;
const SQUEEZE_MIN_WORDS_PER_LINE = 3;
const CLIP_EPSILON = 1;
const LARGE_TEXT_PX = 24;
const BOLD_LARGE_TEXT_PX = 18.66;
const BOLD_WEIGHT = 700;
const NORMAL_CONTRAST = 4.5;
const LARGE_CONTRAST = 3;
const CONTRAST_EPSILON = 1e-9;

export interface FindingContext {
  scenario: string;
  stage: string;
  persona: string;
  group: string;
  viewport: string;
  theme: string;
}

export interface FindingNumbers {
  fontSize?: number;
  fontWeight?: number;
  lineCount?: number;
  maxLineWidth?: number;
  clientWidth?: number;
  scrollWidth?: number;
  childCount?: number;
  contrastRatio?: number;
  requiredRatio?: number;
  count?: number;
}

export interface Finding {
  rule: RuleName;
  selector: string;
  text: string;
  scenario: string;
  stage: string;
  persona: string;
  group: string;
  viewport: string;
  theme: string;
  numbers: FindingNumbers;
  color?: string;
  background?: string;
}

export interface UnmeasuredContrast {
  sample: string;
  color: string;
  background: string | null;
  fontSize: number;
  fontWeight: number;
  count: number;
  reason: "unmeasured-background" | "invalid-color";
}

export interface ContrastRuleResult {
  findings: Finding[];
  unmeasured: UnmeasuredContrast[];
}

export interface LayoutRuleResult {
  findings: Finding[];
  unmeasuredContrast: UnmeasuredContrast[];
  counts: Record<RuleName, number>;
}

export interface RgbColor {
  r: number;
  g: number;
  b: number;
  a: number;
}

export function isClippingOverflow(overflowX: string): boolean {
  const value = overflowX.trim().toLowerCase();
  return value === "hidden" || value === "clip";
}

export function isIntentionalTruncation(text: LayoutText): boolean {
  if (text.lineClamp !== null && text.lineClamp > 0) {
    return true;
  }
  return text.textOverflow.trim().toLowerCase() === "ellipsis" && (text.hasTitle || text.hasAriaLabel);
}

export function isSqueezed(text: LayoutText): boolean {
  if (text.srOnly || isIntentionalTruncation(text)) {
    return false;
  }
  const trimmed = text.text.trim();
  const length = trimmed.length;
  if (length === 0) {
    return false;
  }
  // Compact numeric tokens like "6%", "$0", or "-6" are normally narrow
  // beside their font size; the narrow-column rule only judges text with words.
  if (length > 1 && /\p{L}/u.test(trimmed) && text.clientWidth <= SQUEEZE_CLIENT_WIDTH_RATIO * text.fontSize) {
    return true;
  }
  if (length < SQUEEZE_MIN_LENGTH || text.lineCount < SQUEEZE_MIN_LINES) {
    return false;
  }
  if (text.maxLineWidth <= SQUEEZE_LINE_WIDTH_RATIO * text.fontSize) {
    return true;
  }
  return text.wordCount >= text.lineCount && text.wordCount < SQUEEZE_MIN_WORDS_PER_LINE * text.lineCount;
}

export function judgeSqueezed(layout: LayoutMeasurement, context: FindingContext): Finding[] {
  const findings: Finding[] = [];
  for (const text of layout.texts) {
    if (!isSqueezed(text)) {
      continue;
    }
    findings.push({
      rule: "squeezed",
      selector: text.selector,
      text: text.text,
      ...context,
      numbers: {
        fontSize: text.fontSize,
        fontWeight: text.fontWeight,
        lineCount: text.lineCount,
        maxLineWidth: text.maxLineWidth,
        clientWidth: text.clientWidth,
      },
    });
  }
  return findings;
}

function textBySelector(layout: LayoutMeasurement): Map<string, LayoutText> {
  const texts = new Map<string, LayoutText>();
  for (const text of layout.texts) {
    if (!texts.has(text.selector)) {
      texts.set(text.selector, text);
    }
  }
  return texts;
}

export function judgeClipped(layout: LayoutMeasurement, context: FindingContext): Finding[] {
  const findings: Finding[] = [];
  const texts = textBySelector(layout);
  const reported = new Set<string>();

  for (const text of layout.texts) {
    if (text.srOnly || isIntentionalTruncation(text)) {
      continue;
    }
    if (!isClippingOverflow(text.overflowX)) {
      continue;
    }
    if (text.scrollWidth <= text.clientWidth + CLIP_EPSILON) {
      continue;
    }
    if (text.inScrollContainer) {
      continue;
    }
    reported.add(text.selector);
    findings.push({
      rule: "clipped",
      selector: text.selector,
      text: text.text,
      ...context,
      numbers: {
        clientWidth: text.clientWidth,
        scrollWidth: text.scrollWidth,
      },
    });
  }

  for (const box of layout.boxes) {
    if (!isClippingOverflow(box.overflowX)) {
      continue;
    }
    if (box.scrollWidth <= box.clientWidth + CLIP_EPSILON) {
      continue;
    }
    if (reported.has(box.selector)) {
      continue;
    }
    const text = texts.get(box.selector);
    if (text && (text.srOnly || isIntentionalTruncation(text))) {
      continue;
    }
    if (box.inScrollContainer) {
      continue;
    }
    reported.add(box.selector);
    findings.push({
      rule: "clipped",
      selector: box.selector,
      text: text?.text ?? "",
      ...context,
      numbers: {
        clientWidth: box.clientWidth,
        scrollWidth: box.scrollWidth,
        childCount: box.childCount,
      },
    });
  }

  return findings;
}

function clampChannel(value: number): number {
  return Math.max(0, Math.min(255, value));
}

function parseChannel(part: string, scale: number): number {
  const parsed = Number.parseFloat(part);
  if (!Number.isFinite(parsed)) {
    return Number.NaN;
  }
  return part.endsWith("%") ? (parsed / 100) * scale : parsed;
}

function parseAlpha(part: string): number {
  if (!part) {
    return 1;
  }
  const parsed = Number.parseFloat(part);
  if (!Number.isFinite(parsed)) {
    return Number.NaN;
  }
  return part.endsWith("%") ? parsed / 100 : parsed;
}

function parseHexColor(text: string): RgbColor | null {
  const hex = text.slice(1);
  if (!/^[0-9a-f]+$/.test(hex)) {
    return null;
  }
  if (hex.length === 3 || hex.length === 4) {
    const r = Number.parseInt(hex[0] + hex[0], 16);
    const g = Number.parseInt(hex[1] + hex[1], 16);
    const b = Number.parseInt(hex[2] + hex[2], 16);
    const a = hex.length === 4 ? Number.parseInt(hex[3] + hex[3], 16) / 255 : 1;
    return { r, g, b, a };
  }
  if (hex.length === 6 || hex.length === 8) {
    const r = Number.parseInt(hex.slice(0, 2), 16);
    const g = Number.parseInt(hex.slice(2, 4), 16);
    const b = Number.parseInt(hex.slice(4, 6), 16);
    const a = hex.length === 8 ? Number.parseInt(hex.slice(6, 8), 16) / 255 : 1;
    return { r, g, b, a };
  }
  return null;
}

export function parseRgbColor(value: string): RgbColor | null {
  const text = value.trim().toLowerCase();
  if (!text) {
    return null;
  }
  if (text === "transparent") {
    return { r: 0, g: 0, b: 0, a: 0 };
  }
  if (text.startsWith("#")) {
    return parseHexColor(text);
  }
  const open = text.indexOf("(");
  const close = text.lastIndexOf(")");
  if (open <= 0 || close <= open) {
    return null;
  }
  const name = text.slice(0, open).trim();
  const body = text
    .slice(open + 1, close)
    .replaceAll("/", " ")
    .replaceAll(",", " ");
  const parts = body
    .trim()
    .split(/\s+/)
    .filter((part) => part.length > 0);
  let r: number;
  let g: number;
  let b: number;
  let a: number;
  if (name === "rgb" || name === "rgba") {
    if (parts.length < 3) {
      return null;
    }
    r = clampChannel(parseChannel(parts[0], 255));
    g = clampChannel(parseChannel(parts[1], 255));
    b = clampChannel(parseChannel(parts[2], 255));
    a = parseAlpha(parts[3] ?? "");
  } else if (name === "color" && parts[0] === "srgb") {
    if (parts.length < 4) {
      return null;
    }
    r = clampChannel(parseChannel(parts[1], 255));
    g = clampChannel(parseChannel(parts[2], 255));
    b = clampChannel(parseChannel(parts[3], 255));
    a = parseAlpha(parts[4] ?? "");
  } else {
    return null;
  }
  if (!Number.isFinite(r) || !Number.isFinite(g) || !Number.isFinite(b) || !Number.isFinite(a)) {
    return null;
  }
  return { r, g, b, a: Math.max(0, Math.min(1, a)) };
}

function compositeOver(top: RgbColor, bottom: RgbColor): RgbColor {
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

function opaqueColor(color: RgbColor): RgbColor {
  if (color.a >= 0.999) {
    return { r: color.r, g: color.g, b: color.b, a: 1 };
  }
  return compositeOver(color, { r: 255, g: 255, b: 255, a: 1 });
}

function linearChannel(value: number): number {
  const channel = clampChannel(value) / 255;
  return channel <= 0.04045 ? channel / 12.92 : ((channel + 0.055) / 1.055) ** 2.4;
}

export function relativeLuminance(color: RgbColor): number {
  return 0.2126 * linearChannel(color.r) + 0.7152 * linearChannel(color.g) + 0.0722 * linearChannel(color.b);
}

function contrastRatioForColors(foreground: RgbColor, background: RgbColor): number {
  const bg = opaqueColor(background);
  const fg =
    foreground.a >= 0.999 ? { r: foreground.r, g: foreground.g, b: foreground.b, a: 1 } : compositeOver(foreground, bg);
  const first = relativeLuminance(fg);
  const second = relativeLuminance(bg);
  const lighter = Math.max(first, second);
  const darker = Math.min(first, second);
  return (lighter + 0.05) / (darker + 0.05);
}

export function contrastRatio(foreground: string, background: string): number {
  const fg = parseRgbColor(foreground);
  if (!fg) {
    throw new Error(`invalid foreground color: ${foreground}`);
  }
  const bg = parseRgbColor(background);
  if (!bg) {
    throw new Error(`invalid background color: ${background}`);
  }
  return contrastRatioForColors(fg, bg);
}

export function contrastThreshold(fontSize: number, fontWeight: number): number {
  if (fontSize >= LARGE_TEXT_PX) {
    return LARGE_CONTRAST;
  }
  if (fontSize >= BOLD_LARGE_TEXT_PX && fontWeight >= BOLD_WEIGHT) {
    return LARGE_CONTRAST;
  }
  return NORMAL_CONTRAST;
}

export function judgeContrast(layout: LayoutMeasurement, context: FindingContext): ContrastRuleResult {
  const findings: Finding[] = [];
  const unmeasured: UnmeasuredContrast[] = [];
  const texts = textBySelector(layout);
  for (const entry of layout.contrast) {
    const text = texts.get(entry.sample);
    if (text?.srOnly) {
      continue;
    }
    const base = {
      sample: entry.sample,
      color: entry.color,
      background: entry.background,
      fontSize: entry.fontSize,
      fontWeight: entry.fontWeight,
      count: entry.count,
    };
    if (entry.background === null || text?.backgroundUnmeasured === true) {
      unmeasured.push({ ...base, reason: "unmeasured-background" });
      continue;
    }
    const fg = parseRgbColor(entry.color);
    const bg = parseRgbColor(entry.background);
    if (!fg || !bg) {
      unmeasured.push({ ...base, reason: "invalid-color" });
      continue;
    }
    const ratio = contrastRatioForColors(fg, bg);
    const required = contrastThreshold(entry.fontSize, entry.fontWeight);
    if (ratio + CONTRAST_EPSILON < required) {
      findings.push({
        rule: "low-contrast",
        selector: entry.sample,
        text: text?.text ?? "",
        ...context,
        color: entry.color,
        background: entry.background,
        numbers: {
          fontSize: entry.fontSize,
          fontWeight: entry.fontWeight,
          contrastRatio: ratio,
          requiredRatio: required,
          count: entry.count,
        },
      });
    }
  }
  return { findings, unmeasured };
}

export function judgePrimaryActions(layout: LayoutMeasurement, context: FindingContext): Finding[] {
  const actions = layout.primaryActions;
  if (actions.length <= 1) {
    return [];
  }
  const findings: Finding[] = [];
  for (let index = 1; index < actions.length; index++) {
    const action = actions[index];
    findings.push({
      rule: "extra-primary",
      selector: action.selector,
      text: action.text,
      ...context,
      numbers: {
        count: actions.length,
      },
    });
  }
  return findings;
}

export function judgeLayout(layout: LayoutMeasurement, context: FindingContext): LayoutRuleResult {
  const squeezed = judgeSqueezed(layout, context);
  const clipped = judgeClipped(layout, context);
  const contrast = judgeContrast(layout, context);
  const extraPrimary = judgePrimaryActions(layout, context);
  return {
    findings: [...squeezed, ...clipped, ...contrast.findings, ...extraPrimary],
    unmeasuredContrast: contrast.unmeasured,
    counts: {
      squeezed: squeezed.length,
      clipped: clipped.length,
      "low-contrast": contrast.findings.length,
      "extra-primary": extraPrimary.length,
    },
  };
}

function formatNumber(value: number, digits = 2): string {
  const fixed = value.toFixed(digits);
  return fixed.includes(".") ? fixed.replace(/0+$/, "").replace(/\.$/, "") : fixed;
}

export function formatFinding(finding: Finding): string {
  const persona = finding.persona || "signed-out";
  const group = finding.group || "none";
  const who =
    `${finding.scenario} [stage ${finding.stage}, persona ${persona}, group ${group}, ` +
    `viewport ${finding.viewport}, theme ${finding.theme}]`;
  const sample = finding.text ? ` "${finding.text}"` : "";
  const numbers = finding.numbers;
  let detail: string;
  if (finding.rule === "squeezed") {
    detail =
      `fontSize ${formatNumber(numbers.fontSize ?? 0)}px, lineCount ${formatNumber(numbers.lineCount ?? 0, 0)}, ` +
      `maxLineWidth ${formatNumber(numbers.maxLineWidth ?? 0)}px, clientWidth ${formatNumber(numbers.clientWidth ?? 0)}px`;
  } else if (finding.rule === "clipped") {
    detail = `scrollWidth ${formatNumber(numbers.scrollWidth ?? 0)} > clientWidth ${formatNumber(numbers.clientWidth ?? 0)}`;
    if (numbers.childCount !== undefined) {
      detail += `, childCount ${formatNumber(numbers.childCount, 0)}`;
    }
  } else if (finding.rule === "extra-primary") {
    detail = `${formatNumber(numbers.count ?? 0, 0)} primary actions on screen`;
  } else {
    detail =
      `contrast ${formatNumber(numbers.contrastRatio ?? 0)}:1 < ${formatNumber(numbers.requiredRatio ?? 0)}:1, ` +
      `fontSize ${formatNumber(numbers.fontSize ?? 0)}px, fontWeight ${formatNumber(numbers.fontWeight ?? 0, 0)}, ` +
      `count ${formatNumber(numbers.count ?? 0, 0)}, ${finding.color ?? "unknown"} on ${finding.background ?? "unknown"}`;
  }
  return `${who}: ${finding.rule} ${finding.selector}${sample} (${detail})`;
}

export interface Allowance {
  scenario: string;
  rule: RuleName;
  selector: string;
  reason: string;
}

export interface AllowanceMatch {
  allowance: Allowance;
  finding: Finding;
}

export interface AllowanceResult {
  allowed: Finding[];
  remaining: Finding[];
  matches: AllowanceMatch[];
  used: Allowance[];
  stale: Allowance[];
  invalid: Allowance[];
  notChecked: Allowance[];
}

function isRecord(value: unknown): value is Record<string, unknown> {
  return typeof value === "object" && value !== null && !Array.isArray(value);
}

function isRuleName(value: string): value is RuleName {
  return (RULE_NAMES as readonly string[]).includes(value);
}

function readAllowanceString(record: Record<string, unknown>, key: string, label: string): string {
  if (!(key in record)) {
    throw new Error(`${label} is missing ${key}`);
  }
  const value = record[key];
  if (typeof value !== "string") {
    throw new Error(`${label}.${key} must be a string`);
  }
  return value;
}

export function parseAllowances(value: unknown): Allowance[] {
  if (!Array.isArray(value)) {
    throw new Error("phone-allow.json must be an array");
  }
  return value.map((entry, index) => {
    const label = `allowance[${index}]`;
    if (!isRecord(entry)) {
      throw new Error(`${label} must be an object`);
    }
    const scenario = readAllowanceString(entry, "scenario", label);
    const rule = readAllowanceString(entry, "rule", label);
    if (!isRuleName(rule)) {
      throw new Error(`${label}.rule must be one of ${RULE_NAMES.join(", ")}`);
    }
    const selector = readAllowanceString(entry, "selector", label);
    const reason = readAllowanceString(entry, "reason", label);
    // A blank reason is reported by applyAllowances as a named invalid
    // allowance, so the audit can name its scenario, rule, and selector.
    return { scenario, rule, selector, reason };
  });
}

export const DEFAULT_ALLOWANCES_PATH = path.join(path.dirname(fileURLToPath(import.meta.url)), "phone-allow.json");

export async function loadAllowances(filePath: string = DEFAULT_ALLOWANCES_PATH): Promise<Allowance[]> {
  const raw = await readFile(filePath, "utf8");
  let parsed: unknown;
  try {
    parsed = JSON.parse(raw) as unknown;
  } catch (error) {
    const detail = error instanceof Error ? error.message : String(error);
    throw new Error(`invalid JSON in ${filePath}: ${detail}`, { cause: error });
  }
  return parseAllowances(parsed);
}

export function allowanceMatches(finding: Finding, allowance: Allowance): boolean {
  return (
    finding.scenario === allowance.scenario &&
    finding.rule === allowance.rule &&
    finding.selector === allowance.selector
  );
}

function hasReason(allowance: Allowance): boolean {
  return typeof allowance.reason === "string" && allowance.reason.trim().length > 0;
}

export function applyAllowances(
  findings: Finding[],
  allowances: Allowance[],
  selectedScenarios?: ReadonlySet<string>,
): AllowanceResult {
  const valid = allowances.filter(hasReason);
  const invalid = allowances.filter((allowance) => !hasReason(allowance));
  const inScope = selectedScenarios ? valid.filter((allowance) => selectedScenarios.has(allowance.scenario)) : valid;
  const notChecked = selectedScenarios ? valid.filter((allowance) => !selectedScenarios.has(allowance.scenario)) : [];
  const used = new Set<number>();
  const allowed: Finding[] = [];
  const remaining: Finding[] = [];
  const matches: AllowanceMatch[] = [];

  for (const finding of findings) {
    const index = inScope.findIndex((allowance) => allowanceMatches(finding, allowance));
    if (index === -1) {
      remaining.push(finding);
      continue;
    }
    used.add(index);
    allowed.push(finding);
    matches.push({ allowance: inScope[index], finding });
  }

  return {
    allowed,
    remaining,
    matches,
    used: inScope.filter((_, index) => used.has(index)),
    stale: inScope.filter((_, index) => !used.has(index)),
    invalid,
    notChecked,
  };
}

export function formatAllowance(allowance: Allowance): string {
  return `${allowance.scenario} ${allowance.rule} ${allowance.selector}: ${allowance.reason}`;
}
