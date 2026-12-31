---
id: adr-phone-board-density
title: Make the whole app phone-first and sportsbook-dense
type: decision
summary: Adopt sportsbook-grade phone density across every screen—tighter shell gutters, compact headers, wrapped names, and two-line pick cells—and enshrine the budgets in primitives, docs, sandbox presets, and checks.
area: ui-and-notifications
touched:
    - ARCHITECTURE.md
    - cmd/server
    - internal/web
    - mise.toml
    - scripts
    - web/static
    - web/tailwind
    - web/templates
related:
    - architecture
    - local-dev
    - phone-ui
    - prod-clone
    - routes
    - sandbox-replay
closed: "2026-12-31"
---

# Make the whole app phone-first and sportsbook-dense

## Context

People use Sunday Parlay Club on phones, mostly on Sunday, often in a bar or on a couch with one thumb. Shared styling
made the app look consistent across its five themes, but it kept desktop-sized padding, tall stacked headers, and
truncation habits that waste vertical space and clip text on real phone widths.

The app's phone contract names **412 × 915** (Pixel 8) as the reference viewport, **360 × 800** as the narrow floor, and
**448 × 997** (Pixel Pro XL) as the wide-phone check, widening at **640px** and up. An audit of the current templates
and live measurements in headless Chrome shows the problem starts in the shared shell and repeats on every screen:

- **The shared shell taxes every screen before content begins.** The top bar (56px) plus top content padding (16px)
  spends 72px before a page title, tab strip, or filter bar even renders. Side page gutters (16px each) plus card
  padding (16px each) eat 64px horizontally—nearly 18% of a 360px screen—before a row gets a single pixel.
- **Pick-board rows are 89 to 91px tall and always clip player names.** On the game view, each pick cell stacks three
  layers (side, Hit chance pill, price pill) inside a fixed 88px width, leaving the identity column 110px at 360px,
  162px at 412px, and 198px at 448px. A player name needs about 90px; it gets 0px at 360px, 25px at 412px, and 61px at
  448px, so it always ends in an ellipsis (`Spencer ...`) in all five themes. When DraftKings and FanDuel disagree on a
  line, the split-line badge takes 80px and stacks bare numbers over tiny logos that cannot be told apart without hover.
- **Chrome above the first item crowds out the slate.** On the game pick view, the sticky header (176px) and collapsed
  filters row (46px) push the first market card 238px down at 360 and 412px (186px at 448px)—double the 120px budget.
  The same stacking repeats across the game slate, Week, Live, Slips, Pick-Em, Record Book, Research, Bankroll, Recap,
  and Groups, where tall titles, subtitles, full-height chip strips, and padded card stacks leave only one or two items
  visible above the fold.
- **Truncation is the default everywhere.** Across the templates, single-line clipping appears more than 150 times,
  cutting off player names, matchups, and slip labels on narrow phones instead of letting primary text wrap cleanly.
- **The local phone preview misses the floor.** The sandbox phone shell defaults to 393 × 852 and omits the 360px floor
  entirely, so narrow-screen regressions go unnoticed until someone opens browser DevTools.

Sportsbooks solve this with much tighter vertical rhythm. In FanDuel's app on a Pixel 10 Pro XL, the NFL games view fits
four and a half full games on one screen, and a game's player-props view fits six full player rows plus three collapsed
market headers at once. They get there through near-edge-to-edge gutters, compact headers, hairline dividers instead of
nested padded boxes, and two-line market buttons. Where FanDuel drops button heights below 44px, this app keeps its 44px
touch floor—winning density from fewer stacked layers and tighter chrome rather than smaller tap targets.

An earlier decision let names truncate first at phone width so price and chance stayed on one line. That trade aged
badly as rows grew richer, and leaving density rules informal let every new screen drift back toward desktop spacing.

## Goals and non-goals

**Why now:** The pick board is the core loop, and the same shell and spacing habits affect every screen a group visits
on Sunday. Fixing only one row leaves the rest of the app feeling cramped and tall, and without shared primitives and
automated checks, the next feature will reintroduce the same bloat.

**Goals:**

- **Universal phone-first geometry:** Shape every screen for the 412 × 915 reference, hold zero horizontal overflow and
  clean wrapping down to the 360 × 800 floor, and keep 448 × 997 balanced across all five themes. Desktop and tablet
  layouts widen cleanly from 640px up.
- **Sportsbook-level vertical density:**
  - The first meaningful item (first market card, game card, slip, or list row) starts within about **120px** of the top
    of the viewport on primary screens at 412px.
  - Repeated list and pick rows stay at or under **64px** tall at 412 and 448px (under about **80px** when a long name
    wraps at 360px), with hairline dividers replacing nested padded boxes wherever lists repeat.
  - Secondary screens (Week, Slips, Live, Pick-Em, Research, Record Book, Bankroll, Recap, Groups, Profile, Share) adopt
    the same tighter phone gutters, compact page headers, compact card padding, and single-row control strips.
- **Readable names and clear split lines:** At 360, 412, and 448px, no player name, team name, or line value is cut off
  with an ellipsis. Long names wrap to a second line. Split-book lines read as labeled text (such as `DK 232.5`) without
  requiring hover or a tap.
- **44px touch floor preserved everywhere:** Every interactive button, pick cell, tab, and chip keeps at least a 44px
  touch target. Filter chips and segmented controls may look visually sleeker (~32px) while extending their tap area to
  44px, matching how small inline controls already work.
- **Every price keeps its chance:** Pick cells and all other price displays continue to show Hit chance as a percent
  beside every price, visible without a tap, including on locked and graded views.
- **Page-size budget intact:** The pick board and Research stay within their 150 KB HTML budgets.
- **Principles enshrined for future work:**
  - Shared density tokens and layout primitives make compact phone spacing the default for any new screen.
  - The sandbox phone preview defaults to 412 × 915 and includes the 360 × 800 floor alongside 393 × 852 and 448 × 997.
  - A living phone-UI contract doc and a cross-cutting section in Architecture record the viewport ladder, height
    budgets, wrapping rules, and touch-floor rules.
  - Automated checks fail when primary identities truncate, when phone rows or top chrome blow their height budgets, or
    when any core screen scrolls sideways at 360px.

**Non-goals:**

- Changing analyzer rules, Hit chance math, Price tag thresholds, Parlay grade, split-line pricing, or which book a row
  prices from.
- Hiding Hit chance behind a tap, dropping the 44px touch floor, or adding a user-facing compact-mode toggle.
- Rebuilding game lines or the game slate into a team-by-three-markets grid (a different data shape that belongs in its
  own follow-up change).
- Changing which markets, tabs, filters, sort orders, signal chips, alt-line drawers, line-movement pills, or research
  toggles exist.
- Adding new data sources, paid odds API calls, themes, or a client-side JavaScript framework.

**Philosophy check:** This makes the app better understood and more fun to use on a phone: a friend can scan a full
slate or a player's props in five seconds without squinting at cut-off names or scrolling past walls of chrome. It adds
no nudges to bet more or bigger, makes no claim about beating Vegas, keeps every price paired with its Hit chance as a
percent, introduces no unexplained gambling terms, and keeps every pick allowed.

## Decision

Adopt one phone-first density system across the shared shell, component primitives, and every screen, and lock its
budgets into living docs, the sandbox preview, and automated checks.

### Before

```mermaid
flowchart TD
  SHELL["Shared shell: 56px bar + 16px top + 16px side gutters"]
  CARDS["Desktop-sized cards: 16px padding, 16-24px gaps, nested boxes"]
  ROWS["Pick rows: 90px tall, 3 stacked cell layers,<br/>0-61px for names (always ellipsis), hover-only split books"]
  CHROME["Tall page chrome: 186-238px above first card,<br/>44px-tall visual chip strips"]
  GUARD["No shared density contract,<br/>sandbox misses 360px floor, no layout audit"]

  SHELL --> CARDS --> ROWS
  SHELL --> CHROME
  GUARD -.->|"lets new screens drift"| CARDS
```

### After

```mermaid
flowchart TD
  SHELL["Tighter phone shell: compact gutters & top rhythm<br/>(widens at 640px+)"]
  PRIMS["NEW: Shared density primitives<br/>compact tokens · hairline rows<br/>sleek 44px-hit chips · wrap-not-truncate"]
  BOARD["Pick board: <=64px two-line rows,<br/>full wrapped names, labeled split lines,<br/>first card <=120px down"]
  APP["All screens conformed<br/>Week · Slips · Live · Pick-Em · Research<br/>Record · Bankroll · Recap · Groups · Share"]
  ENSHRINE["NEW: Enshrined guardrails<br/>Living UI doc · Architecture contract<br/>Sandbox 360/412/448 · Phone audit"]

  SHELL --> PRIMS
  PRIMS --> BOARD
  PRIMS --> APP
  ENSHRINE -.->|"guards every future screen"| PRIMS
```

- **Shared phone shell and density tokens:** Narrow the phone page gutter and top padding below 640px, introduce shared
  compact card and hairline-row tokens so screens default to sportsbook rhythm instead of `16px` padded boxes, and give
  chips and segmented controls a sleeker visual height while keeping a 44px touch hit area.
- **Pick board rows and header (reference pattern):** On phones, a pick row becomes a full-name identity column beside
  two-line pick cells (side or line on top, Hit chance beside price below, inside the 44px floor). The player portrait
  steps aside on phones to give the name room to read and wrap instead of truncating, and split-book lines appear as
  labeled text (`DK 232.5`) beside position and team. Above the first card, the game header compresses to one row,
  market chips use the compact hit-area style, and filters do not add a separate row before the first card. A prototype
  of this row measured in headless Chrome in the Almanac theme confirms the shape:

| Width | Row today | Prototype row | Name |
| --- | --- | --- | --- |
| 360 (floor) | 91px | 57px | whole, wraps to two lines |
| 412 (reference) | 91px | 56px | whole, one line |
| 448 (check) | 91px | 56px | whole, one line |

Cells measure 96px wide by 48px tall at every width; a very long name such as `Marquise "Hollywood" Brown` wraps cleanly
(two lines at 412 and 448px, three lines / 74px at 360px) without losing letters, and the other four themes measure 2px
shorter.

- **App-wide audit and conformance:** Sweep every remaining screen—game slate, Week, open/locked/shared Slips, Live,
  Pick-Em, Research, Record Book, Bankroll, Recap, Groups, and Profile—onto the same gutters, compact headers,
  hairline-divided lists, and wrap-not-truncate identity rules, shipping in clean phases (shared shell and primitives,
  pick board, remaining screens, enshrinement and audit).
- **Enshrinement for future development:** Update the sandbox phone view to default to 412 × 915 and add the 360 × 800
  floor; publish a living phone-UI contract doc; record the phone-first density and viewport contract as a cross-cutting
  concern in Architecture; and add automated template/CSS contract tests plus a repeatable headless-browser audit across
  core routes at 360, 412, and 448px.

Why this beats the obvious alternatives:

- **Fix only the pick-board row.** Rejected. Leaving desktop gutters, tall headers, and truncation habits on every other
  screen makes the app feel inconsistent and lets new features drift back to bloated layouts.
- **Copy FanDuel's smaller tap targets.** Rejected. Density comes from cutting redundant layers, nested borders, and
  oversized gutters—not from dropping below the 44px touch floor.
- **Add a "compact mode" setting.** Rejected. Every phone user benefits from readable, dense screens; a setting doubles
  layout maintenance and hides the fix behind a preference.
- **Hide Hit chance or secondary book lines behind a tap.** Rejected. Showing the chance beside every price is a core
  product rule, and split lines exist specifically so someone betting on the other book sees the difference immediately.
- **Rebuild game lines into a team-by-three-markets grid in the same change.** Deferred to a follow-up. That changes
  line-group data shapes, alt-line drawers, and movement pills, so it deserves its own focused proposal on top of this
  density foundation.

`complexity: high` because conforming the shared shell, density primitives, pick board, and every remaining screen
across all five themes requires coordinating CSS layer order, HTMX swap targets, live-update keys, and the 150 KB
page-size ceiling without drifting from existing contracts.

`risk: high` because the blast radius is every user-facing screen on mobile and desktop, and layout issues such as
wrapping, overflow, or overlapping tap targets are only partly caught by server unit tests until the browser audit runs;
mistakes cannot corrupt bets, odds math, or API budgets, and each phase reverts cleanly.

This amends `architecture` to record the phone-first viewport ladder, density budgets, and automated phone-audit
contract as a cross-cutting concern alongside the app's other global invariants.

It does not collide with the in-flight price-tag explainer, real-wager odds, or leg-correlation changes: those adjust
explainer taps, wager fields, and correlation badges, while this change governs shell geometry, row density, and
wrapping.

## Overview

### Before

```mermaid
flowchart TD
  SHELL["Shared shell: 56px bar + 16px gutters"]
  CARDS["Desktop-sized cards: 16px padding, nested boxes, 44px visual chips"]
  ROWS["Pick rows: 89-91px tall, 3 stacked cell layers, truncated names, hover-only split logos"]
  CHROME["Pick detail: 176px sticky header + 46px filter row + mobile game shelf"]
  GUARD["No density contract, sandbox misses 360px floor, no phone audit"]

  SHELL --> CARDS --> ROWS
  SHELL --> CHROME
  GUARD -.->|"lets screens drift"| CARDS
```

### After

```mermaid
flowchart TD
  SHELL["Phone-first shell: 48px bar + 10px gutters, widens at 640px+"]
  PRIMS["Shared density primitives: compact tokens, hairline rows, 44px-hit chips, wrapped names"]
  BOARD["Pick board: <=64px two-line 96x48px rows, wrapped names, labeled DK/FD split lines, desktop-only game shelf"]
  APP["All screens conformed: Week, Slips, Live, Pick-Em, Research, Record, Bankroll, Recap, Groups, Profile, Share"]
  GUARD["Enshrined guardrails: phone-ui.md, ARCHITECTURE.md, sandbox 360/412/448, Go guards, phone-audit"]

  SHELL --> PRIMS
  PRIMS --> BOARD
  PRIMS --> APP
  GUARD -.->|"verifies 360/412/448 across 5 themes"| PRIMS
```

## Consequences

- **Easier:** Scanning the pick board and secondary screens on a phone—names wrap instead of truncating, split-book lines read inline (`DK` / `FD`), and repeated rows stay within `64px` at `412` and `448px` across all five themes.
- **Easier:** Holding future screens to the phone density contract through shared CSS primitives, the `360` / `412` / `448` sandbox presets, Go template and CSS guards, and `mise run phone-audit`.
- **Harder:** Placing compact-chip strips or wrapped chip groups close together—`.ui-chip--compact` and `.ui-segmented` extend invisible `::after` hit boxes `8px` (`-0.5rem`) vertically, so stacked or wrapped rows need at least `8px` (`space-y-2` / `gap-y-2`) separation to avoid overlapping tap targets.
- **Harder:** Keeping contrast and dividers intact across dark-canvas themes—every direct child of `.ui-row-list` must carry `.ui-row-item`, variable-height row lists must sit inside `.ui-card`, and text moved off a card onto the page canvas must switch from `text-ink-*` to `text-page-*`.
- **Harder:** Running the browser audit in CI—`scripts/phone-audit.mjs` depends on a local Chrome/Chromium binary (or `CHROME_BIN`) and builds an ephemeral sandbox server.
- **Revisit:** The pick-page slip title and `44px` boost bar still sit above `#pick-detail` (`258px` from the viewport top to the first market card at `412 × 915`), so the `~120px` first-card budget currently holds inside `#pick-detail` rather than from the viewport top.
- **Revisit:** `pick-slate` cards with split lines remain tall (`~193px`) because `split-line-badge` still renders its logo/chance markup, and `360px` pick-detail headers wrap to three lines (`66px`) when matchups sit beside text action buttons.

## Alternatives considered

- **Fix only the pick-board row.** Rejected: leaving desktop gutters, tall headers, and truncation on every other screen would leave the app inconsistent and let new features drift back toward desktop spacing.
- **Shrink tap targets below `44px` to match sportsbook apps.** Rejected: cutting stacked layers, nested borders, and oversized gutters achieves sportsbook density while keeping the `44px` touch floor via `::after` hit areas.
- **Add a user-facing "compact mode" setting.** Rejected: every phone user benefits from denser, readable screens, and a preference doubles layout maintenance.
- **Hide Hit chance or split-book lines behind a tap.** Rejected: showing Hit chance beside every price is a core product rule, and split lines exist so friends on either book see the line gap immediately.
- **Rebuild game lines into a team-by-three-markets grid in this change.** Deferred: changing line-group data shapes, alt-line drawers, and movement pills belongs in a focused follow-up on top of this density foundation.

## Implementation notes

- **Hit-area expansion needed `-0.5rem`, not `-0.375rem`:** The design's `-0.375rem` example produced `40–42px` targets on `32px` controls once Almanac's `2px` borders were excluded from the padding box. Using `-0.5rem` holds `44px` in Almanac (`46–48px` elsewhere), which is why stacked or wrapped compact-chip groups need `8px` (`space-y-2` / `gap-y-2`) separation.
- **First-card offset is `#pick-detail`-relative, not viewport-relative:** On `/build` and pick detail, the `48px` app header, slip title, and `44px` boost bar push `#pick-detail` down to `155px` at `412 × 915`. Hiding the featured game shelf below `sm` brought the first market card to `103px` below `#pick-detail` (`125px` at `360px`), and `scripts/phone-audit.mjs` enforces `<= 128px` from `#pick-detail`'s top across all three phone widths.
- **Compact pick cells drop the visible word "implied":** A `96px` two-line cell cannot fit `52% implied` beside a price at `12px`. Pick cells show the percent visually with tighter `0.125rem` horizontal odds padding while keeping `implied` in `title` and `aria-label`; full wording stays everywhere else.
- **`360px` pick rows sit near the `80px` ceiling:** Long wrapped player names with split-line metadata measure up to `79px` at `360px`, so future pick-row changes cannot add vertical padding or gaps inside the identity column.
- **Theme-token boundary on overlaid chrome disclosures:** Disclosures anchored inside chrome headers (like `pick-detail`'s `Filters` panel) must use `text-ink` / `text-ink-muted` inside the card panel and branch active vs. inactive trigger text between ink and chrome tokens rather than using `text-page-*`.
- **Audit scope and intentionally compact targets:** `scripts/phone-audit.mjs` checks horizontal overflow, pick-row height, pick-cell height (`>= 44px`), clipped primary names, and first-card offset, but does not yet audit every interactive element's hit box. Inline text links (e.g., Recap's `Slip →`, Research injury/breakdown links, Week secondary links), SVG chart points, and `.ui-stamp` record tag chips stay compact by design, and adjacent Live play markers can have overlapping `after:-inset-2.5` hit areas.

## Follow-ups

- **Compact or collapse the pick-page slip title and boost bar on phones** so the first market card on `/build` and game pick detail starts within `~120px` of the viewport top, then move `scripts/phone-audit.mjs`'s first-card check from `#pick-detail`-relative to viewport-absolute.
- **Adopt `split-line-inline` on `pick-slate` cards and trim `360px` pick-detail header actions** (icon-only or shorter labels below `sm`) so split-line slate cards shrink from `~193px` toward `118–136px` and `360px` matchups stay on one line.
- **Expand `scripts/phone-audit.mjs` to audit all interactive touch targets and wire it into CI** with a provisioned Chromium binary, accounting for `::after` hit boxes (`.ui-chip--compact`, `.ui-segmented`, `.ui-help-bubble`, `.ui-switch`, overflow menus) and explicitly handling inline text links, SVG chart points, and `.ui-stamp` record tag chips.
- **Rebuild game lines into a team-by-three-markets grid** (Spread, Total, and Moneyline per team row), updating line-group data shapes, alt-line drawers, and movement pills.
