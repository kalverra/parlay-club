# Phase 2: Phase 2: Unify price + Hit chance and pick surfaces

## Done

### Task 3: Unify price + Hit chance rendering across `pick-ou-cell-body`, `pick-cell-body`…

- Added a shared `hit-chance-pill` partial (`ui-badge ui-badge--pill chance-*`) and routed `leg-review-inline`, `leg-review-pills`, pick cells, Market Table prop buttons, BestFits cards, and secondary-book prop rows through it.
- Updated `pick-market-btn-body` to render the band-tinted chance pill beside the shared `.ui-odds` badge, while `BestFitCardView`/`FeaturedFitCardView` now carry `Review` and render the same pill + `.ui-odds` pair.
- Updated split-line secondary-book rows (`split-line-subtle`) to echo the primary button with chance pill then mono `.ui-odds` price, while keeping the compact `split-line-badge` markup intact for the page-size budget.
- Kept the 12px mono chance floor by moving `font-mono`/`tabular-nums` typography onto the shared `.chance-*` rules.
- Updated pick, featured-shelf, and price-guard tests to assert the unified pill and odds markup and to allowlist the new hidden-chance view builders.

### Task 4: Align `.ui-ticket-cell` and `.ui-market-btn` surface grammar and migrate `BestFits` and…

- Aligned `.ui-ticket-cell` and `.ui-market-btn` on one surface grammar: shared 44px minimum height, fill/rail states (`fair`, `good`, `ripoff`, `picked`), and the existing bottom 2px chance meter; extended `web/embed_test.go` coverage for the compiled classes and shared selectors.
- Migrated BestFits cards and the highlights strip onto `.ui-ticket-card` header/row structure with `.ui-btn--primary` / `.ui-btn--secondary` actions, and switched shelf risk and highlight risk/target controls to `.ui-segmented`.
- Standardized Draft/status badges and primary, secondary, and destructive buttons across `pick.html`, `week.html`, `groups.html`, `bankroll.html`, `profile.html`, `pickem.html`, and `layout.html`.
- Added `internal/web/template_components_test.go` and updated the shelf, highlights, and CSS tests to lock in the shared components; regenerated `web/static/app.css`.

### Phase review fix

- Renamed the CSS test helper `sharedCSSTRule` to `sharedCSSRule` at its definition and call site in `web/embed_test.go`.

## Deviations

### Task 4

The design described QuickPicks, Finish, and Stack as already using `.ui-btn--primary`; they still had ad-hoc accent buttons, so I migrated those shelf and Starter Bases actions to `.ui-btn ui-btn--primary ui-btn--sm` as well so the whole shelf speaks one grammar.

## Open issues

### Task 4

`.ui-ticket-card` clips overflow, so popover or disclosure content added inside the BestFits or highlights cards later must render outside the card or relax that overflow.

## Next-phase notes

### Task 3

- `SplitLineItem` now carries `RowPriceChance` (price-only `.ui-odds`) and `Review` in addition to the full `PriceChance` used by `split-line-badge`; keep both fields when touching split-line rendering.
- BestFits cards still use `.ui-card`; migrate them onto `.ui-ticket-card` in the next task, preserving the `Review`-driven chance pill and `.ui-odds` price.
- The pick-board game-shelf page-size test is close to its 150 KB ceiling, so avoid expanding repeated per-row markup without trimming elsewhere.

### Task 4

- Draft uses `.ui-badge`; status pills (`Auto-updating`, `Live`, `Active`, `Always on`) use `.ui-badge--pill`; bankroll preset chips use `.ui-chip` with `aria-pressed`.
- Highlights risk and target controls plus the Finish risk chips are now `.ui-segmented > button` controls using `aria-pressed`; touch-floor work can target them like other segmented controls.
- The highlights strip outer panel is now `.ui-ticket-card p-4`; `TestHighlightsStripTicketCardAndParlayLayout` pins that class and the new `ui-btn` action classes.
- If more templates adopt `.ui-badge`/`.ui-btn`/`.ui-chip`, extend `TestTemplatesUseSharedStatusBadgesAndButtons` rather than adding one-off assertions.

### Phase review fix

The phase 2 review fixes stand as described in the prior fix note: chance pills wrap in narrow pick surfaces, price builders use `withoutChance()`, and shared pick-surface rules are matched by selector set with the 44px floor scoped to their body.

## Files touched

- `internal/web/build_fits.go`
- `internal/web/featured_shelf.go`
- `internal/web/featured_shelf_handler_test.go`
- `internal/web/pick.go`
- `internal/web/pick_test.go`
- `internal/web/render.go`
- `internal/web/slip_price_chance_test.go`
- `internal/web/template_components_test.go`
- `web/embed_test.go`
- `web/static/app.css`
- `web/tailwind/input.css`
- `web/templates/bankroll.html`
- `web/templates/groups.html`
- `web/templates/layout.html`
- `web/templates/media.html`
- `web/templates/partials.html`
- `web/templates/pick.html`
- `web/templates/pickem.html`
- `web/templates/profile.html`
- `web/templates/week.html`

## Run log

- Mode: 
- Checkpoints: task-3, task-4, phase-2-review-2, phase-2-review-3
- Verify: verify passed: gv-fix reused, generate reused, mod 0s, lint 1.9s, test 4.1s, betterleaks 0s; skipped: actionlint (no matching files), shellcheck (no matching files), hadolint (no matching files), weekly-stats-test (no matching files)
- Rounds used: 3 of 3; verify failures: 0
