---
id: phone-ui
title: Phone-first UI
type: concept
summary: How the shared phone-first density system keeps every screen inside the 360, 412, 448, and 640px viewport ladder with compact primitives, 44px touch targets, wrapped identities, and ordered CSS layers.
tags: [phone, layout, density, css, tailwind, touch-targets, responsive, themes, templates, design-system, accessibility]
budget:
  max_spans_per_100_lines: 130
  reason: Lists the shared density tokens, CSS primitives, pick-row grids, touch hit-area rules, and layer-order expectations with their exact selectors and values.
---

# Phone-first UI

## Overview

Every screen is designed first for a Pixel 8 at `412 × 915`, then checked smaller and wider:

```mermaid
flowchart LR
  FLOOR["360 × 800 floor<br/>no sideways scroll · rows <= 80px wrapped"]
  REF["412 × 915 reference<br/>rows <= 64px · first item <= 120px"]
  XL["448 × 997 check<br/>rows <= 64px · not empty"]
  WIDE["640px+ widen<br/>16px gutters · portraits · wider cells"]
  FLOOR --> REF --> XL --> WIDE
```

Server-rendered templates keep the page's main actions, first item, and next pick within reach on a phone, while desktop
keeps its wider spacing and two-pane pick board. The rules below cover the shared shell, density primitives, touch
floor, identity wrapping, pick-board geometry, and CSS layer order. They apply to all five site themes (`paper-turf`,
`redzone`, `almanac`, `thanksgiving`, and `christmas`) without changing their color palettes.

## Viewport ladder

| Viewport | Role | What it holds |
| --- | --- | --- |
| `360 × 800` | Compact floor | No sideways scroll, rows `<= 80px` when a name wraps, targets `>= 44px`. |
| `412 × 915` | Reference | Pixel 8; rows `<= 64px`, first item within about `120px` of the top. |
| `448 × 997` | Large phone check | Rows stay `<= 64px`, and content fills the taller screen. |
| `640px+` | Widen | Gutters, card padding, cell widths, and portraits reopen; `lg` splits the pick board. |

The sandbox phone view (`web/templates/sandbox_phone.html`) defaults to `412 × 915` and includes a `360 × 800` compact
floor preset beside the wider phones.

## Vertical and horizontal budgets

- **First item:** on the game pick view, the first market card starts within about `120px` of the top of `#pick-detail`
  (the phone audit allows minor font and subpixel variance up to `128px`). Core screens start their first primary item
  within about `120px` of the top of the viewport.
- **Repeated rows:** a pick-board row or repeated list row stays `<= 64px` tall at `412 × 915` and `448 × 997`, and
  `<= 80px` when a long player or team name wraps at `360 × 800`.
- **Pick cells:** every pick cell stays at least `44px` tall, typically `48px` for the two-line phone cell.
- **No sideways scroll:** `scrollWidth <= clientWidth` holds at all three phone sizes. Wide tables and charts scroll
  inside their own `overflow-x-auto` wrapper.
- **Legibility floor:** no text below `11px` (`text-2xs`), and lines, prices, and Hit chance stay at `>= 12px`. Every
  price still shows its Hit chance beside it as a percent.

## App shell

`web/templates/layout.html` spends as little top and side chrome as it can on phones:

- The sticky `<header>` is `h-12 sm:h-14` (`48px` on phones, `56px` from `640px`) while holding `h-11` (`44px`) header
  buttons with `2px` of vertical breathing room.
- `<main id="content">` uses `px-2.5 pt-2.5 sm:px-4 sm:pt-4` (`10px` gutters on phones, `16px` from `640px`), giving
  every screen `12px` more width and `14px` less top chrome than the old `px-4 pt-4` shell.
- The pick-detail sticky game header uses `top-12 sm:top-14` so it docks flush under the phone header.
- Pages with both the bottom tab bar and the pick dock keep their stacking offsets and bottom clearance so the two never
  cover each other or the last row.
- The sandbox phone shell defaults to `412 × 915` and offers `360 × 800` as the compact floor.

## Shared density primitives

`web/tailwind/density.css`, imported by the `web/tailwind/input.css` entry file, defines the density tokens on `:root`
and widens them from `640px`:

| Token | Phone | `640px+` | Use |
| --- | --- | --- | --- |
| `--page-gutter-x` | `0.625rem` (`10px`) | `1rem` | Page side gutters. |
| `--page-gutter-t` | `0.625rem` (`10px`) | `1rem` | Page top gutter. |
| `--card-pad-x` | `0.625rem` (`10px`) | `1rem` | Card horizontal padding. |
| `--card-pad-y` | `0.5rem` (`8px`) | `0.875rem` | Card vertical padding. |
| `--stack-gap` | `0.625rem` (`10px`) | `1rem` | Section rhythm. |

The shared `@layer components` primitives are:

- **`.ui-card-pad`** applies `padding: var(--card-pad-y) var(--card-pad-x)`, so standard cards tighten on phones and
  reopen from `640px` without per-screen padding overrides. Sections stack with `space-y-2.5 sm:space-y-4`.
- **`.ui-row-list` / `.ui-row-item`** replace nested rounded cards for repeated items such as slips, games, legs,
  standings, and Pick-Em rows. The list is a flex column; every direct row child carries `.ui-row-item`, and consecutive
  items get a `1px solid var(--line)` top hairline. Row padding is `0.375rem 0.625rem`. Variable-height lists stay
  inside `.ui-card` so dark-canvas themes keep readable text contrast.
- **`.ui-chip--compact`** is a `32px` (`min-height: 2rem`) pill with tighter padding for chip strips and filter bars.
- **`.ui-segmented`** is a compact segmented control whose buttons, links, and `.ui-segmented-item` children are `32px`
  tall with `0.125rem` gaps and padding.
- **`.ui-identity-wrap`** sets `min-width: 0`, `overflow-wrap: break-word`, `white-space: normal`, and
  `line-height: 1.2` for primary player, team, matchup, and leg names.
- **`.ui-strip:has(.ui-chip--compact)`** adds `padding-block: 0.5rem` with a matching `margin-block: -0.5rem` so the
  strip's horizontal overflow clip does not trim the compact chips' expanded hit boxes.
- **Pick-row grids:** phone `.ui-market-ou-grid` / `.ui-ticket-ou-grid` use `minmax(0, 1fr) 6rem 6rem`, and
  `.ui-market-single-grid` / `.ui-ticket-single-grid` use `minmax(0, 1fr) 6rem`, with `gap: 0.25rem` and
  `padding: 0.25rem 0.5rem`. At `640px+` the pick cells widen to `6.5rem` with `gap: 0.5rem`.
- **`.ui-ticket-cell` / `.ui-market-btn`** keep `min-height: 2.75rem` (`44px`) and tighten to `padding: 0.25rem` for
  two-line pick content.
- **`.ui-leg-link`** is the construction finding disclosure: its summary is a single `min-height: 2.75rem` line of up to
  three overlapping `20px` compact `leg-visual` pictures (no jersey number), a kind symbol, and a short label; opening
  it reveals the sentence, named-leg chips, and guide link. Only three rows show at once, with the rest behind
  `+N more`.
- **`.ui-leg-symbol`** is the tiny plain-span kind symbol beside a named leg row; it stays inline so the row keeps its
  `64px` budget.

## Touch floor and expanded hit areas

Every control keeps a `>= 44px` (`2.75rem`) touch target on phones. Standard controls carry it in their own box:
`.ui-btn` and `.ui-chip` use `min-height: 2.75rem`, and headers and inline rows use `min-h-11` or `h-11`.

Sleek visual controls stay compact while keeping the same tap floor through the invisible `::after` hit-area pattern:

- `.ui-chip--compact` is `32px` tall with `position: relative` and `.ui-chip--compact::after { inset: -0.5rem 0; }`,
  expanding the target to `48px` vertically.
- `.ui-segmented > button`, `> a`, and `> .ui-segmented-item` each add their own `::after { inset: -0.5rem 0; }`.
- `.ui-help-bubble::after` expands `-0.875rem` on every side, and `.ui-switch::after` expands `-0.625rem -0.375rem`
  around the compact toggle track.
- `.ui-strip:has(.ui-chip--compact)` pads the scrolling strip so those vertical hit boxes are not clipped by
  `overflow-x: auto`.

Keep at least `4px` of vertical separation between interactive strips so expanded hit boxes do not overlap, and do not
put `pointer-events` on decorative pseudo-elements. Compact chips keep `32px` visuals inside headers and strips while
their tap area still meets the `44px` floor.

## Wrap, never truncate

Primary identities wrap instead of ending in an ellipsis. Player names, team names, matchups, slip titles, and leg
selections use `.ui-identity-wrap` so they wrap to two lines on narrow phones rather than clipping to near zero width.
Secondary chrome (for example the group switcher label in the app header) may still truncate to protect the layout.

On the pick board:

- The identity column gets `minmax(0, 1fr)` of the row. Every leg row carries a small identity picture from the
  `leg-visual` partial in `web/templates/media.html`: a prop row shows the player's portrait in a ring of their team
  color with the jersey number on it, a game-line row shows the team's logo (a total shows both), and the picture
  replaces the text it stands for instead of adding width. Its compact size drops the jersey badge and shrinks to `20px`
  for finding-row stacks. The team logo takes the abbreviation's place in the metadata subline and inside a spread or
  moneyline cell, with the text it replaced kept for assistive tech. A missing or failed image falls back to initials or
  the team abbreviation.
- The metadata subline beside position and team marks only the book the row does not price, from the
  `split-line-other-book` partial in `web/templates/media.html`: on phones the book code reads as text, and from `640px`
  the book's `14px` logo (`book-logo-sm`) sits beside its line in `font-mono text-2xs tabular-nums`, with the book code
  kept for assistive tech and the full `DK 232.5 · FD 234.5` comparison in its tooltip. It reads without hover or a tap
  and never repeats the priced line.
- Each two-line pick cell shows the side and its line on line one (`O 232.5`, `U 232.5`, `Chiefs -3.5`, `Yes`) and the
  compact Hit chance pill beside the price on line two, with `>= 12px` text. Over/Under buttons always carry the priced
  book's line, so a shared line needs no place in the name column. Locked and graded rows keep the same shape.

The Signals screen (`GET /slips/{id}/pick/signals`) uses the same `.ui-chip--compact` tab and filter strip above a
`.ui-row-item` leg list. The tabs, filters disclosure, and one-line note keep the first signal row inside the same 120px
start budget; each row carries the leg, price-chance pair, and reason on three short lines, wraps the leg name with
`.ui-identity-wrap`, wraps the reason below `412px` and truncates it from `412px` up, and stays within 64px at
`412 × 915` and `448 × 997` (80px at `360 × 800`).

Pick-board interactivity stays unchanged: `.pick-line-group` (`closest .pick-line-group`), `data-live-key`,
`data-chance-pill`, `data-value-pill`, `data-split-line`, `data-split-line-book`, `data-keep-open="detail-filters"`, the
alt-line drawer, optimistic pick classes, and the research toggle all keep working across HTMX swaps. Analyzer math, Hit
chance and Price tag scoring, split-line pricing, and Versus privacy rules are never changed to fit a layout.

## Pick-detail chrome

Within `#pick-detail`, the first market card starts within about `120px` of the detail top at `412 × 915`:

- The sticky game header is one compact row (`40–44px`) at `top-12 sm:top-14`: a `Games` chip back to the slate (not a
  second arrow under the app header), logos and matchup, kickoff time, and a `Filters` trigger with `Refresh odds`.
- The slip title, draft badge, and profit boost controls live inside the bottom slip tray (`#pick-tray-sheet`), and the
  live-stream control only appears when paused (`Paused · Resume`), keeping the top of Build view clear.
- The collapsed `Filters` disclosure trigger lives in the header and tabs bar (keeping `data-keep-open="detail-filters"`
  and `data-detail-filters`), instead of spending a separate `46px` row above the board.
- The category tab strip uses `.ui-chip--compact`, keeping `44px` hit areas while trimming visual height.
- The featured game shelf stays desktop-only (`hidden sm:block`) on pick detail so its cards do not push the market
  board down on phones.
- Pick-slate game cards use `.ui-card-pad`, a compact matchup and kickoff header, venue and weather, a lines row with
  spread, total, and prop count and no prices, and a sibling footer of `.ui-chip--compact` signal links.

## CSS layer-ordering invariants

`web/static/app.css` compiles through `go generate ./...` from `web/tailwind/input.css`, a small entry file whose
imports point at the focused stylesheets (fonts, tokens, themes, density, `components/`, motion, and overrides) under
`web/tailwind/`; edit those sources, never the generated stylesheet. The import order in `input.css` is load-bearing
because layer order carries meaning and is pinned by tests in `internal/web/`:

- **Components before utilities:** `@layer components` holds the shared primitives and semantic rules, and
  `@layer utilities` follows it so Tailwind utilities can override component defaults.
- **Semantic colors win:** `.ui-badge` stays ahead of the semantic `.chance-*`, `.badge-*`, `.grade-*`, and `.price-*`
  rules in `@layer components`, and the phone density primitives also stay ahead of those semantic color rules.
- **Unlayered rules win over utilities:** rules that must beat utility classes stay unlayered, including
  `body:has(.ui-tab-bar) .ui-pick-dock` (dock stacking above the tab bar), `#content:has(.ui-pick-dock)` (bottom
  clearance above the home indicator), and the `prefers-reduced-motion` blocks that disable transitions and animations.
- **Theme tokens stay theme-owned:** primitives bind `var(--surface)`, `var(--ink)`, `var(--line)`, `var(--accent)`, and
  the other semantic tokens; Almanac's `2px` borders and hard shadows and RedZone's tight radii come from theme rules,
  not one-off templates.
- **Canvas text uses page tokens:** text directly on the page canvas uses `text-page-ink` / `text-page-muted`, never the
  card tokens `text-ink` / `text-ink-muted`, which go unreadable on the dark-canvas themes.

## Enforcement

Two gates keep the contract from drifting:

- **Go contract tests** in `internal/web/template_components_test.go`, `layout_test.go`, and `static_test.go` pin the
  compact shell classes, sandbox phone presets, density tokens and primitives, pick-row geometry, touch floor, minimum
  text size, and page-size budgets.

- **Headless-Chrome phone audit** (`scripts/phone-audit.ts`, run as `mise run phone-audit`) walks the 27 named review
  scenarios published by `GET /dev/sandbox/info` (`internal/sandbox/review.go`) at `360 × 800`, `412 × 915`, and
  `448 × 997` in the default `paper-turf` and `almanac` themes (`--all-themes` adds the rest). The catalog covers the
  eighteen core screens plus the solo week, history and settled slips, the live game, and the signed-out share and login
  pages, with each state's stage, persona, group, path, measurement blocks, and actions resolved by the sandbox. The
  audit groups scenarios by stage, persona, and group so each stage rebuilds once, switches state through
  `/dev/sandbox/stage`, `/dev/sandbox/persona`, and `/groups/switch`, and fails when the active persona or group does
  not match the scenario. `--stage <id>` and `--scenarios <glob>` narrow a run; a full run takes about 20 seconds for
  162 checks.

  Existing measurements fail on horizontal overflow, pick rows `> 64px` (`> 80px` when wrapped at `360px`), pick cells
  under `44px`, clipped player names, and a first market card more than `128px` below the top of `#pick-detail`; on the
  research scenarios they fail when the sheet overflows, the player chart or market strip escapes its own horizontal
  scroll container, correlated rows or market chips exceed the same row budget, a primary identity clips, or visible
  text drops below `11px`. Every scenario also collects the `layout` block, and the pure rules in
  `scripts/phone-rules.ts` (unit tested under `node --test`) judge it without a browser:

  - **`squeezed`** catches text with more than one character including a letter whose client width is at most
    `1.2 × font-size`, and text of eight or more characters across three or more lines whose `maxLineWidth` is at most
    `2.5 × font-size` or whose `wordCount` is at least `lineCount` but under `3 × lineCount`. `sr-only` text and
    intentional truncation are excluded.
  - **`clipped`** catches horizontal overflow hidden or clipped outside an `overflow-x: auto` or `scroll` ancestor, with
    `scrollWidth > clientWidth + 1`. `sr-only` text, intentional ellipsis with a `title` or `aria-label`, and line
    clamps are excluded.
  - **`low-contrast`** composites each text color against its opaque ancestor background and requires WCAG `4.5:1`, or
    `3:1` for text at `24px` or `18.66px` bold. Contrast over an image or gradient is counted as unmeasured and never
    fails. Color pairs are deduped by color, background, size, and weight.

  Each finding names the scenario, stage, persona, group, viewport, theme, element selector, text sample, colors, and
  measured numbers, and the audit prints per-rule counts before the failure list. Known-open findings live in
  `scripts/phone-allow.json` as `{scenario, rule, selector, reason}` entries; an allowance matches every viewport and
  theme for that selector, every entry must carry a reason, the audit prints every allowance it uses, and a stale
  allowance whose scenario ran fails; `--stage` and `--scenarios` report out-of-selection allowances as not checked
  instead. The current baseline holds 92 entries, mostly existing theme contrast debt and two readonly invite-input
  scroll allowances, so a finding on an allowed scenario, rule, and selector stays masked in every viewport and theme
  until the allowance is removed, and any other new finding fails until it is fixed or consciously recorded.

  The default `paper-turf` and `almanac` baseline is green. `--all-themes` is not part of that baseline: the other three
  themes still surface unrecorded contrast debt and stay red until the palette pass records or fixes it.

  Its sibling review command (`scripts/phone-review.ts`, run as `mise run phone-review`) uses the same harness for one
  screen or a named scenario, viewport, theme, optional actions, optional clip, and `--full-page` capture, returning a
  PNG plus the raw JSON measurements without adding checks; see
  [Local development](../guides/local-dev.md#review-one-phone-screen).

## Related

- [Architecture](../../ARCHITECTURE.md#phone-first-layout-and-density): the cross-cutting view and enforcement gates.
- [Slips](slips.md#the-pick-board): the pick board, split lines, alternate-line drawers, and pick interactions.
- [Analyzer](analyzer.md): Hit chance and Price tag that every pick row displays beside its price, plus the slip's
  book's cut and callout.
- [Record Book](record-book.md): compact standings, closed slips, and profile screens using the shared row and chip
  primitives.
