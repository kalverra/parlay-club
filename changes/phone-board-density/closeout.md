# Close-out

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
