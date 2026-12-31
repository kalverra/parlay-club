# Phase 2: Phase 2: Pick board game view and slate density

## Done

### Task 3: Rebuild phone pick rows in `web/tailwind/input.css`, `web/templates/partials.html`…

- Rebuilt phone pick row geometry in `web/tailwind/input.css`: `minmax(0, 1fr) 6rem 6rem` / `6rem` grids, `96×48px` two-line pick cells with `2.75rem` minimum height, compact row padding, tighter in-cell odds padding, and regenerated `web/static/app.css`.
- Reworked `pick-line-group` in `web/templates/partials.html` so portraits hide below `640px`, names and market labels use `.ui-identity-wrap` instead of `truncate`, and position/team, shared lines, split lines, and movement pills sit on the wrapping metadata subline.
- Added `split-line-inline` in `web/templates/media.html` to render home-book-first, text-labeled `DK 232.5 · FD 234.5` with `data-split-line` / `data-split-line-book`, keeping shared-line `data-live-key="pick-line:{{.ID}}"` on the metadata line.
- Updated `pick-ou-cell-body`, `pick-market-btn-body`, and `pick-cell-body` to keep side/line on line one and a `flex-nowrap` compact Hit chance pill beside the price on line two, preserving chance pills, predictive pick classes, and locked/graded row parity.
- Updated `internal/web/pick_test.go`, added phone row and CSS geometry tests in `internal/web/template_components_test.go`, and verified via headless Chrome against the Sunday sandbox that rows stay `57–59px` (`<=79px` with a wrapped long name and split line at 360px) with zero horizontal overflow across all five themes at `360`, `412`, and `448px`.

### Task 4: Compress `pick-detail` sticky chrome (`top-12 sm:top-14`, single-row header…

- Rebuilt `pick-detail` sticky chrome with `top-12 sm:top-14`, a single-row header (icon back link, matchup, kickoff/venue, `Filters`/`Refresh`/`Research` compact triggers), compact market tabs, and an overlaid filter panel integrated into the header. Sticky chrome drops from `176px` to `95px` at `412px`.
- Kept the filter disclosure contract intact inside the header: `data-keep-open="detail-filters"` and `data-detail-filters` stay on the `<details>`, with the same team/group/sort controls and push URLs.
- Tightened `pick-slate` cards to `.ui-card-pad`, wrapped the matchup with `.ui-identity-wrap`, and replaced the stacked `<dl>` line rows with one compact inline Spread/Total/Moneyline strip plus compact grade/top-props row.
- Switched signal chips, window chips, slate refresh, and detail tabs/filter actions to `.ui-chip--compact` with expanded hit areas; updated `TestPickControlsMeetTheTouchTarget` and the market-strip assertion in `static_test.go`, and regenerated `web/static/app.css`.
- Verified in headless Chrome against the Sunday sandbox at `360 × 800`, `412 × 915`, and `448 × 997`: no document horizontal overflow, `44px` detail header row at `412`/`448` (`66px` wrapped at `360`), filter panel fits within the viewport, and pick-board/Research HTML budgets stay green.

### Phase review fix

- Changed the `pick-detail` `Filters` disclosure wrapper and active `<summary>` from page-background tokens to `text-ink` / `text-chrome-muted` so the chip and panel stay readable on `bg-accent-soft` and `bg-surface` in the dark-page/light-card themes.
- Branched the disclosure chevron on `.FiltersActive` (`text-ink-muted` on the light active chip, `text-chrome-muted` on the dark inactive chrome chip) so both states keep contrast.
- Replaced `text-page-ink`, `text-page-muted`, and `hover:text-page-ink` with `text-ink`, `text-ink-muted`, and `hover:text-ink` on every label, filter link, summary, and color-key row inside the disclosure panel.
- Widened the `pick-slate` Signals/Windows chip wrapper from `space-y-1` to `space-y-2` so the compact chips' expanded `44px` hit areas meet in the gap instead of overlapping the visible chips above.

## Deviations

### Task 3

- The design's `96px` cells could not fit the visible phrase `52% implied` beside a price at `12px`; the compact pick-cell pill now shows the percent visually while keeping `implied` in `title` and `aria-label`, and the full wording remains everywhere else. Each cell also uses tighter horizontal odds padding (`0.125rem`) to keep three/four-character chances inside `96px`.
- To keep a long wrapped name plus `POS · TEAM · DK … · FD …` within the `64px` row budget at `412px` and the `80px` budget at `360px`, the pick identity column dropped its trailing `pr-1` and name/meta gaps, and the metadata line uses `gap-x-0.5` with no vertical gap when split-line metadata wraps.

### Task 4

- The design's `~120px` first-market-card target cannot be met from the viewport top as written. `pick.html` renders the slip title (`28px`, or `80px` on `/build` with the switcher) and the `44px` boost bar above `#pick-detail`, plus layout padding, so `#pick-detail` itself starts at `155px` at `412 × 915`. The pick-detail chrome is now `95px` (`176px` before), putting the first market card `103px` below the detail top and `258px` from the viewport top. Hitting a literal `128px` viewport offset requires hiding/collapsing the pick-page slip header and boost bar on phones, which is outside this task.
- The filter summary (`Market · Popular` / active filters) now lives at the top of the opened filter panel rather than in the collapsed trigger; the trigger stays a compact `Filters` chip with an active dot so the header row fits at phone width. `data-detail-filters-summary` remains inside the disclosure for state/tests.

## Open issues

### Task 3

- `pick-detail` sticky chrome still uses `top-14`, and its header filters row is not yet collapsed; that belongs to the next Phase 2 task.
- Split-line metadata wrapping on `360px` long-name rows is close to the `80px` ceiling; future pick-detail chrome changes should not add extra vertical padding to these rows.
- `.ui-ticket-cell .ui-odds` / `.ui-market-btn .ui-odds` now override horizontal badge padding inside cells only; other odds badges keep their original padding.

### Task 4

- `pick-slate` cards with split lines still grow taller (`~193px` at `360`/`412`) because `split-line-badge` keeps its logo/chance markup; single-line cards are now `118–136px`. A follow-up could give slate split lines the same lean labeled text treatment.
- At `360px`, a four-character matchup like `CIN @ ATL` still wraps to three lines inside the single flex header row (`66px` tall). It does not overflow horizontally, but a later pass could shrink or icon-only the header actions below `sm` to keep the row at one line.
- The game shelf still mounts above the sticky header inside `#pick-detail` on the default `All` tab, so its height pushes the sticky header down before scrolling.

## Next-phase notes

### Task 3

- The next task should switch `pick-detail` sticky chrome to `top-12 sm:top-14`, compact the header/tabs, and integrate the `Filters` disclosure while preserving `data-keep-open="detail-filters"` and `data-detail-filters`.
- `pick-slate` still uses stacked `<dl>` line rows and full-height signal/window chips; tighten those in the next task while preserving the `150 KB` HTML ceiling.
- Pick rows are now on the shared density primitives; use `.ui-card-pad`, `.ui-chip--compact`, and `.ui-identity-wrap` for the remaining screen sweeps.

### Task 4

- Core screen sweeps can reuse the compact chip, card-pad, identity-wrap, and overlaid disclosure patterns from this header; check `@layer components` ordering still holds.
- The future `phone-audit` should account for the pick-page title/boost bar and the featured shelf when measuring the first market card, or measure the offset from `#pick-detail` to the first `[data-section]`; a viewport-absolute `<= 128px` assertion will fail until the pick shell itself is compacted.
- Compact controls have a `32px` visual box with a `::after` hit area; audit touch targets by accounting for the `.ui-chip--compact::after` and `.ui-segmented > *::after` expansion rather than raw `getBoundingClientRect()` height.

### Phase review fix

- Compact `.ui-chip--compact` chips inside `.ui-strip` rows still need at least `8px` (`space-y-2`) vertical separation when stacked, because their `::after` hit areas extend `8px` above and below the visual chip.
- Other screens adopting the compact disclosure pattern should use ink tokens (`text-ink`, `text-ink-muted`) inside cards/panels and branch on active state to chrome tokens (`text-chrome-ink`, `text-chrome-muted`) on chrome backgrounds, not `text-page-*`.

## Files touched

- `internal/web/pick_test.go`
- `internal/web/static_test.go`
- `internal/web/template_components_test.go`
- `web/static/app.css`
- `web/tailwind/input.css`
- `web/templates/media.html`
- `web/templates/partials.html`

## Run log

- Mode: 
- Checkpoints: task-3, task-4, phase-2-review-2, phase-2-review-3
- Verify: verify passed: gv-fix reused, generate 400ms, mod reused, lint reused, changed: internal/web/pick_test.go, test 7.6s, betterleaks 0s; skipped: actionlint (no matching files), shellcheck (no matching files), hadolint (no matching files), weekly-stats-test (no matching files)
- Rounds used: 3 of 3; verify failures: 0
