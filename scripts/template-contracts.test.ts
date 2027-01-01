// Fast static contract tests for Go HTML templates and client TS class strings.
// Replaces Go tests that read web/templates/*.html and internal/web/*.go as raw text.

import assert from "node:assert/strict";
import { readdirSync, readFileSync } from "node:fs";
import path from "node:path";
import { describe, test } from "node:test";

const REPO_ROOT = path.resolve(import.meta.dirname, "..");
const TEMPLATES_DIR = path.join(REPO_ROOT, "web", "templates");
const INTERNAL_WEB_DIR = path.join(REPO_ROOT, "internal", "web");
const CLIENT_DIR = path.join(REPO_ROOT, "web", "client");

function readTemplate(name: string): string {
  return readFileSync(path.join(TEMPLATES_DIR, name), "utf8");
}

function listFiles(dir: string, predicate: (name: string) => boolean): string[] {
  return readdirSync(dir, { withFileTypes: true })
    .filter((entry) => !entry.isDirectory() && predicate(entry.name))
    .map((entry) => path.join(dir, entry.name))
    .sort();
}

function walkFiles(dir: string, predicate: (name: string) => boolean): string[] {
  const results: string[] = [];
  for (const entry of readdirSync(dir, { withFileTypes: true })) {
    const full = path.join(dir, entry.name);
    if (entry.isDirectory()) {
      results.push(...walkFiles(full, predicate));
    } else if (predicate(entry.name)) {
      results.push(full);
    }
  }
  return results.sort();
}

function templateSection(source: string, start: string, end: string): string {
  const from = source.indexOf(start);
  assert.notEqual(from, -1, `missing template section ${start}`);
  const to = source.indexOf(end, from + start.length);
  assert.notEqual(to, -1, `missing template boundary ${end}`);
  return source.slice(from, to);
}

function escapeRegex(value: string): string {
  return value.replace(/[.*+?^${}()|[\]\\]/g, "\\$&");
}

void describe("template typography and color guardrails", () => {
  const htmlFiles = listFiles(TEMPLATES_DIR, (name) => name.endsWith(".html"));
  const webGoFiles = listFiles(INTERNAL_WEB_DIR, (name) => name.endsWith(".go") && !name.endsWith("_test.go"));

  void test("no retired background-less ink classes or standalone text-accent", () => {
    const retired = /\b(?:text|fill|bg|border|ring|stroke|decoration)-ink(?:-(?:muted|subtle))?\b/;
    const standaloneAccent = /\btext-accent\b(?:[^-]|$)/;

    for (const file of [...htmlFiles, ...webGoFiles]) {
      const content = readFileSync(file, "utf8");
      const rel = path.relative(REPO_ROOT, file);
      assert.ok(
        !retired.test(content),
        `${rel} uses retired background-less ink class (${retired.exec(content)?.[0] ?? ""})`,
      );
      assert.ok(
        !standaloneAccent.test(content),
        `${rel} uses standalone text-accent instead of text-accent-text or text-accent-ink`,
      );
    }
  });

  void test("arbitrary text sizes stay at or above the 11px floor", () => {
    const sizeRe = /text-\[([0-9]+(?:\.[0-9]+)?)(px|rem|em)\]/g;
    const clientFiles = walkFiles(CLIENT_DIR, (name) => name.endsWith(".ts"));

    for (const file of [...htmlFiles, ...webGoFiles, ...clientFiles]) {
      const content = readFileSync(file, "utf8");
      const rel = path.relative(REPO_ROOT, file);
      for (const match of content.matchAll(sizeRe)) {
        const rawVal = Number.parseFloat(match[1]);
        const px = match[2] === "px" ? rawVal : rawVal * 16;
        assert.ok(px >= 11, `${rel} uses ${match[0]} below the 11px floor`);
      }
    }
  });

  void test("templates do not reference Google Fonts", () => {
    for (const file of htmlFiles) {
      const content = readFileSync(file, "utf8");
      const rel = path.relative(REPO_ROOT, file);
      assert.ok(!content.includes("fonts.googleapis.com"), rel);
      assert.ok(!content.includes("fonts.gstatic.com"), rel);
    }
  });

  void test("every heading carries one type-scale role and section labels declare text color", () => {
    const headingRe = /<h[1-4]\b([^>]*)>/g;
    const classRe = /class="([^"]*)"/;
    const roles = ["ui-page-title", "ui-section-label", "ui-card-title"];
    const nonColorText = new Set([
      "text-2xs",
      "text-xs",
      "text-sm",
      "text-base",
      "text-lg",
      "text-xl",
      "text-2xl",
      "text-3xl",
      "text-left",
      "text-center",
      "text-right",
      "text-justify",
      "text-wrap",
      "text-nowrap",
      "text-balance",
      "text-pretty",
      "text-ellipsis",
      "text-clip",
    ]);

    const allSource = htmlFiles.map((file) => readFileSync(file, "utf8")).join("\n");
    for (const role of roles) {
      assert.ok(allSource.includes(role), `templates must use ${role}`);
    }

    for (const file of htmlFiles) {
      const source = readFileSync(file, "utf8");
      const rel = path.relative(REPO_ROOT, file);

      for (const match of source.matchAll(headingRe)) {
        const cm = classRe.exec(match[1]);
        assert.ok(cm, `${rel}: heading missing class: ${match[0].trim()}`);
        const tokens = cm[1].split(/\s+/).filter(Boolean);
        const isSrOnly = tokens.includes("sr-only");
        const roleCount = tokens.filter((tok) => roles.includes(tok)).length;

        if (isSrOnly) {
          assert.equal(roleCount, 0, `${rel}: sr-only heading has visual role: ${match[0]}`);
        } else {
          assert.equal(roleCount, 1, `${rel}: heading must carry exactly one role: ${match[0]}`);
        }
      }

      for (const cm of source.matchAll(/class="([^"]*)"/g)) {
        const tokens = cm[1].split(/\s+/).filter(Boolean);
        if (!tokens.includes("ui-section-label")) continue;
        const hasTextColor = tokens.some((tok) => tok.startsWith("text-") && !nonColorText.has(tok));
        assert.ok(hasTextColor, `${rel}: ui-section-label missing text-* color: "${cm[1]}"`);
      }
    }
  });

  void test("no unmarked bg-accent actions without ui-btn--primary or selection marker", () => {
    const tagRe = /<(button|a|summary|[a-z0-9-]+)\b([^>]*)>/g;
    const classRe = /class="([^"]*)"/;
    const tmplActionRe = /\{\{[^}]*\}\}/g;
    const roleButtonRe = /\brole="button"/;
    const selectionMarkers = [
      "aria-current",
      "aria-pressed",
      "aria-checked",
      "peer-checked:",
      "has-[:checked]:",
      "is-active",
    ];

    for (const file of htmlFiles) {
      const source = readFileSync(file, "utf8");
      const rel = path.relative(REPO_ROOT, file);
      for (const match of source.matchAll(tagRe)) {
        const tagName = match[1].toLowerCase();
        const attrs = match[2];
        const isAction = tagName === "button" || tagName === "a" || tagName === "summary" || roleButtonRe.test(attrs);
        if (!isAction) continue;

        const cm = classRe.exec(attrs);
        if (!cm) continue;
        const tokens = cm[1].replace(tmplActionRe, " ").split(/\s+/).filter(Boolean);
        if (!tokens.includes("bg-accent") || tokens.includes("ui-btn--primary")) continue;

        const marked = selectionMarkers.some((marker) => attrs.includes(marker));
        assert.ok(
          marked,
          `${rel}: <${tagName}> paints bg-accent without ui-btn--primary or selection marker: ${match[0].trim()}`,
        );
      }
    }
  });
});

void describe("template component and interaction contracts", () => {
  void test("shared strips, disclosure chevrons, and no group-open:rotate-180", () => {
    const partials = readTemplate("partials.html");
    for (const want of [
      "data-featured-shelf-strip",
      'aria-label="Markets"',
      'aria-label="Signals" data-signal-filters',
      'aria-label="Compare leg hit chance"',
      "data-book-cut-receipt",
      "ui-disclosure-chevron",
      "ui-strip",
    ]) {
      assert.ok(partials.includes(want), `partials.html missing ${want}`);
    }
    assert.ok(!partials.includes("group-open:rotate-180"));
    assert.ok(readTemplate("pickem.html").includes("ui-strip"));
    assert.ok(readTemplate("layout.html").includes("ui-disclosure-chevron"));
  });

  void test("confirm pulse targets carry data-confirm-pulse", () => {
    const checks: Array<[string, string[]]> = [
      ["partials.html", ['data-notification-switch="{{.Kind}}"']],
      ["profile.html", ['class="space-y-2.5 sm:space-y-4"']],
      ["bankroll.html", ['id="bankroll-content"']],
      ["pickem.html", ['data-pickem-game="{{.GameID}}"']],
      ["groups.html", ['class="ui-card ui-card-pad space-y-3 sm:space-y-4"', 'hx-post="/groups"']],
    ];
    for (const [file, anchors] of checks) {
      const source = readTemplate(file);
      for (const anchor of anchors) {
        const re = new RegExp(`<[a-zA-Z][^>]*${escapeRegex(anchor)}[^>]*>`);
        const match = re.exec(source);
        assert.ok(match, `${file}: missing tag carrying ${anchor}`);
        assert.match(match[0], /\bdata-confirm-pulse\b/, `${file}: ${anchor} needs confirm pulse`);
      }
    }
    assert.ok(readTemplate("partials.html").includes('data-dock-picked="{{.Picked}}"'));
  });

  void test("error handling hooks and lazy disclosures are pinned", () => {
    const layout = readTemplate("layout.html");
    assert.ok(layout.includes('<meta name="htmx-config" content=\'{"timeout":30000}\'>'));
    assert.ok(!layout.includes('id="bug-report-trigger"'));
    assert.ok(!layout.includes('{{template "bug-report-dialog" .}}'));

    const partials = readTemplate("partials.html");
    assert.ok(!partials.includes('id="bug-report-dialog"'));
    assert.ok(!partials.includes('id="bug-report-form"'));
    assert.ok(partials.includes('id="header-bankroll-link"'));
    assert.ok(!partials.includes('hx-trigger="click once"'));
    assert.equal(partials.split("data-load-once").length - 1, 6);

    const recordParts = readTemplate("record_parts.html");
    assert.ok(recordParts.includes("data-record-lazy data-own-error data-record-section="));
    assert.ok(recordParts.includes('hx-trigger="click once"'));
  });

  void test("pick board primary identities wrap instead of truncating", () => {
    const partials = readTemplate("partials.html");
    const lineGroup = templateSection(partials, '{{define "pick-line-group"}}', '{{define "pick-ou-cell-body"}}');
    assert.ok(lineGroup.includes("ui-identity-wrap"));
    assert.ok(lineGroup.includes('{{template "split-line-other-book" $splitLine}}'));
    assert.ok(!lineGroup.includes("truncate"));

    const detail = templateSection(partials, '{{define "pick-detail"}}', '{{define "pick-line-group"}}');
    assert.ok(!detail.includes('class="min-w-0 truncate text-xs font-semibold sm:text-sm"'));
    assert.equal(detail.split("ui-identity-wrap min-w-0 text-xs font-semibold sm:text-sm").length - 1, 2);

    const media = readTemplate("media.html");
    const idx = media.indexOf('{{- define "split-line-other-book" -}}');
    assert.notEqual(idx, -1);
    const inline = media.slice(idx);
    for (const want of [
      "data-split-line",
      "data-split-line-book",
      "{{.Code}}",
      "with .Alternate",
      '{{- template "book-logo-sm" .Book -}}',
      'class="sr-only"',
    ]) {
      assert.ok(inline.includes(want), `split-line-other-book missing ${want}`);
    }
  });

  void test("templates use shared control, badge, chip, segmented, and dock primitives", () => {
    const required: Array<[string, string[]]> = [
      ["partials.html", ["ui-help-bubble", "ui-switch", "ui-pick-dock"]],
      ["layout.html", ["ui-tab-bar", "h-11 w-11", "min-h-11"]],
      ["pickem.html", ["ui-strip", "ui-chip--compact", "ui-badge"]],
      ["slip.html", ["ui-segmented"]],
      ["record.html", ["ui-segmented"]],
      ["profile.html", ["ui-switch", "ui-badge", "ui-btn--primary", "ui-btn--secondary"]],
      ["groups.html", ["ui-badge--pill", "ui-btn--primary", "ui-btn--secondary", "ui-btn--danger"]],
      ["week.html", ["ui-badge", "ui-btn--primary", "ui-btn--secondary", "ui-btn--danger"]],
      ["bankroll.html", ["ui-badge", "ui-chip--compact", "ui-btn--primary", "ui-btn--danger"]],
      ["pick.html", ["ui-btn--secondary"]],
    ];
    for (const [file, tokens] of required) {
      const source = readTemplate(file);
      for (const tok of tokens) {
        assert.ok(source.includes(tok), `${file} missing ${tok}`);
      }
    }

    const dockMatch = /<div\s+id="pick-dock"[^>]*>/.exec(readTemplate("partials.html"));
    assert.ok(dockMatch, "missing #pick-dock");
    assert.ok(dockMatch[0].includes("ui-pick-dock"));
    assert.ok(!dockMatch[0].includes("bottom-0"));
  });
});
