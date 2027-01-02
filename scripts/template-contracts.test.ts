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

function readPartials(): string {
  return listFiles(TEMPLATES_DIR, (name) => name.startsWith("partials_") && name.endsWith(".html"))
    .map((file) => readFileSync(file, "utf8"))
    .join("\n");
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
    const partials = readPartials();
    for (const want of [
      "data-featured-shelf-strip",
      'aria-label="Markets"',
      'aria-label="Signals" data-signal-filters',
      'aria-label="Compare leg hit chance"',
      "data-book-cut-receipt",
      "ui-disclosure-chevron",
      "ui-strip",
    ]) {
      assert.ok(partials.includes(want), `partials_*.html missing ${want}`);
    }
    assert.ok(!partials.includes("group-open:rotate-180"));
    assert.ok(readTemplate("pickem.html").includes("ui-strip"));
    assert.ok(readTemplate("layout.html").includes("ui-disclosure-chevron"));
  });

  void test("confirm pulse targets carry data-confirm-pulse", () => {
    const checks: Array<[string, string[]]> = [
      ["partials_shared.html", ['data-notification-switch="{{.Kind}}"']],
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
    assert.ok(readTemplate("partials_pick.html").includes('data-dock-picked="{{.Picked}}"'));
  });

  void test("error handling hooks and lazy disclosures are pinned", () => {
    const layout = readTemplate("layout.html");
    assert.ok(layout.includes('<meta name="htmx-config" content=\'{"timeout":30000}\'>'));
    assert.ok(!layout.includes('id="bug-report-trigger"'));
    assert.ok(!layout.includes('{{template "bug-report-dialog" .}}'));

    const partials = readPartials();
    assert.ok(!partials.includes('id="bug-report-dialog"'));
    assert.ok(!partials.includes('id="bug-report-form"'));
    assert.ok(readTemplate("partials_shared.html").includes('id="header-bankroll-link"'));
    assert.ok(!partials.includes('hx-trigger="click once"'));
    assert.equal(partials.split("data-load-once").length - 1, 8);

    const recordParts = readTemplate("record_parts.html");
    assert.ok(recordParts.includes("data-record-lazy data-own-error data-record-section="));
    assert.ok(recordParts.includes('hx-trigger="click once"'));
  });

  void test("pick board primary identities wrap instead of truncating", () => {
    const partials = readTemplate("partials_pick.html");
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
      ["partials_shared.html", ["ui-help-bubble", "ui-switch"]],
      ["partials_pick.html", ["ui-pick-dock"]],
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

    const dockMatch = /<div\s+id="pick-dock"[^>]*>/.exec(readTemplate("partials_pick.html"));
    assert.ok(dockMatch, "missing #pick-dock");
    assert.ok(dockMatch[0].includes("ui-pick-dock"));
    assert.ok(dockMatch[0].includes("fixed inset-x-0 z-20"));
    assert.ok(!dockMatch[0].includes("bottom-0"));
  });

  void test("layout shell keeps compact header, touch floor, search fit, two-pane widen, and tab stacking", () => {
    const layout = readTemplate("layout.html");

    // Compact header shell and shared phone gutters.
    for (const want of [
      '<header data-app-header class="ui-site-header sticky top-0',
      "h-12 w-full",
      "sm:h-14",
      'id="content"',
      "px-2.5 pt-2.5 sm:px-4 sm:pt-4",
      "pt-[env(safe-area-inset-top)]",
      "pb-[env(safe-area-inset-bottom)]",
      "pb-[calc(8.5rem+env(safe-area-inset-bottom))]",
    ]) {
      assert.ok(layout.includes(want), `layout.html missing ${want}`);
    }

    // Touch-target floor on header links and controls.
    for (const [label, pattern, token] of [
      ["Back link", /<a\s+[^>]*aria-label="Back"[^>]*>/s, "h-11 w-11"],
      ["Home link", /<a\s+[^>]*aria-label="Home"[^>]*>/s, "h-11 w-11"],
      ["search trigger", /<button\s+[^>]*id="universal-search-trigger"[^>]*>/s, "h-11 w-11"],
      ["profile link", /<a\s+href="\/me"[^>]*>/s, "min-h-11 min-w-11"],
    ] as const) {
      const match = pattern.exec(layout);
      assert.ok(match, `layout.html missing ${label}`);
      assert.ok(match[0].includes(token), `layout.html ${label} missing ${token}`);
    }
    const groupSummaryMatch = /data-group-switcher[\s\S]*?<summary\s+([^>]*)>/.exec(layout);
    assert.ok(groupSummaryMatch, "layout.html missing group switcher summary");
    assert.ok(groupSummaryMatch[1].includes("min-h-11"), "group switcher summary missing min-h-11");
    assert.ok(groupSummaryMatch[1].includes("max-w-36"), "group switcher summary missing max-w-36");

    // Universal search fits phone width and preserves right-rail ordering.
    assert.ok(layout.includes("gap-1.5 px-2.5 sm:h-14 sm:gap-2 sm:px-3"));
    assert.ok(!layout.includes('<span class="flex-1"></span>'));
    assert.ok(layout.includes('class="ml-auto flex shrink-0 items-center gap-1.5 sm:gap-2"'));
    assert.ok(layout.includes("md:w-56"));
    const weekSpan = /<span[^>]*>\{\{\.WeekLabel\}\}<\/span>/.exec(layout);
    assert.ok(weekSpan, "layout.html missing WeekLabel span");
    assert.ok(weekSpan[0].includes("hidden") && weekSpan[0].includes("sm:inline-block"));

    const header = templateSection(layout, "<header", "</header>");
    const searchIdx = header.indexOf('id="universal-search-trigger"');
    const bankrollIdx = header.indexOf('template "header-bankroll-link"');
    const avatarIdx = header.indexOf('href="/me"');
    assert.ok(searchIdx >= 0 && bankrollIdx > searchIdx && avatarIdx > bankrollIdx, "header right-rail order drifted");

    // Two-pane widen support on desktop.
    const mainMatch = /<main\s+id="content"[^>]*>/s.exec(layout);
    assert.ok(mainMatch, "layout.html missing #content main");
    const mainTag = mainMatch[0];
    for (const want of [
      "{{if .Wide}}max-w-6xl{{else}}max-w-3xl{{end}}",
      "lg:h-[calc(100dvh-3.5rem)]",
      "lg:pb-4",
      "lg:pb-[calc(var(--tab-bar-h)+1rem)]",
    ]) {
      assert.ok(mainTag.includes(want), `layout.html <main> missing ${want}`);
    }

    // Bottom tab bar stacking and touch floor.
    const navMatch = /<nav\s+[^>]*aria-label="Main"[^>]*>[\s\S]*?<\/nav>/.exec(layout);
    assert.ok(navMatch, "layout.html missing Main nav");
    const nav = navMatch[0];
    assert.ok(nav.includes("ui-tab-bar"));
    assert.ok(nav.includes("grid-flow-col auto-cols-fr"));
    assert.ok(nav.includes("pb-[env(safe-area-inset-bottom)]"));
    assert.ok(!nav.includes("max-w-3xl grid-cols-3"));
    const tabLinkMatch = /<a\s+href="\{\{\.Href\}\}"[^>]*>/s.exec(nav);
    assert.ok(tabLinkMatch, "layout.html Main nav missing tab link");
    assert.ok(tabLinkMatch[0].includes("min-h-11") && tabLinkMatch[0].includes("justify-center"));
  });

  void test("page-canvas chrome uses page ink tokens across pickem, recap, live, and research bet", () => {
    const pickem = readTemplate("pickem.html");
    assert.ok(pickem.includes('class="text-xs text-page-muted sm:text-sm"'));
    assert.ok(pickem.includes('class="text-xs font-medium text-page-muted">{{.GroupName}}</span>'));
    assert.ok(pickem.includes('class="ui-card ui-card-pad flex items-center justify-between gap-2 sm:gap-3"'));

    const recap = readTemplate("recap.html");
    assert.ok(
      recap.includes(
        'id="recap-share-card" class="space-y-2.5 rounded-xl bg-page p-2.5 text-page-ink sm:space-y-4 sm:p-3"',
      ),
    );
    assert.ok(recap.includes('class="font-display text-sm font-semibold text-page-ink"'));
    assert.ok(recap.includes('class="text-2xs font-medium text-page-muted">Sunday Parlay Club</p>'));
    assert.ok(recap.includes('class="hidden text-xs text-page-muted" data-share-feedback'));
    assert.ok(recap.includes("ui-section-label text-page-muted"));

    const livePartials = readTemplate("partials_live.html");
    const liveIdx = livePartials.indexOf('{{define "live-panel"}}');
    assert.notEqual(liveIdx, -1, "partials_live.html missing live-panel");
    const livePanel = livePartials.slice(liveIdx);
    assert.ok(livePanel.includes('class="ui-page-title text-page-ink">Live</h1>'));
    assert.ok(livePanel.includes('class="text-xs font-medium text-page-muted">{{.LiveCountLabel}}</span>'));
    assert.ok(livePanel.includes('class="ui-section-label text-page-muted">Upcoming</h2>'));
    assert.ok(livePanel.includes('class="text-xs font-medium text-page-muted" data-live-summary-counts'));

    const researchBet = readTemplate("research_bet.html");
    assert.ok(researchBet.includes('class="ui-section-label px-1 text-page-muted">Player research</h2>'));
    assert.ok(researchBet.includes('class="shrink-0 text-xs font-medium text-page-muted">{{.WeekLabel}}</span>'));
    assert.ok(!researchBet.includes("More in this game"));
  });

  void test("ad-hoc pick cards use ui-card without redundant shadow", () => {
    const partials = readTemplate("partials_pick.html");
    const empty = templateSection(partials, '{{define "pick-detail-empty"}}', "{{end}}");
    assert.ok(empty.includes('class="ui-card min-w-0 border-dashed p-4 text-sm text-surface-ink-muted"'));

    const boost = templateSection(partials, '{{define "pick-boost-bar"}}', '{{define "pick-state-fields"}}');
    assert.ok(boost.includes('class="ui-card mt-2 space-y-3 p-3"'));
    assert.ok(!boost.includes('class="ui-card mt-2 space-y-3 p-3 shadow-sm"'));
  });

  void test("shared phone gutters and destructive action separation stay pinned", () => {
    const checks: Array<[string, string[]]> = [
      ["partials_pick.html", ['class="ui-badge shrink-0 uppercase tracking-wide"', 'class="inline-flex min-h-11']],
      [
        "partials_shared.html",
        ['class="ui-btn ui-btn--secondary ui-btn--sm shrink-0"', 'class="ui-btn ui-btn--danger ui-btn--sm"'],
      ],
      ["groups.html", ['class="flex flex-wrap items-center justify-between gap-2 sm:gap-3"']],
      [
        "week.html",
        [
          'class="flex min-w-0 flex-wrap items-center justify-end gap-2"',
          'class="flex flex-wrap items-center justify-between gap-3 pt-1"',
        ],
      ],
    ];
    for (const [file, wants] of checks) {
      const source = readTemplate(file);
      for (const want of wants) {
        assert.ok(source.includes(want), `${file} missing ${want}`);
      }
    }
  });
});
