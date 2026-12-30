# Phase 2: Phase 2: The sheet's two numbers and the stake

## Done

### Task 4: Add `TicketView` and the chance formatter that never prints `0%`, and render the…

- Added `TicketView` and `TicketLegView` in `internal/web/pick_ticket.go`, filled `PickDockView.Ticket` in `dockFrom` from the viewer's legs, the chance breakdown, combined odds, and preview stake, and exposed `PriceChance()` / `HeroPriceChance()` helpers so both templates render through the shared `price-chance` partial.
- Added `formatTicketChance`, which never prints `0%` and reads `<1%` below half a percent, with boundary tests at `0.004`, `0.005`, `0.5`, and `0.52` plus zero, certain, and over-99 cases.
- Rebuilt the tray sheet hero from `Ticket`: the chance is the large number, the price sits small beside it, the profit line splits the stake label and profit behind `data-payout-label` and `data-payout-profit`, and the stake chips sit beside the hero.
- Rebuilt the dock stub's chance and profit from `Ticket` too, with shared `data-payout` / `data-decimal-odds` hooks so the bar and sheet cannot drift.
- Updated dock and tray tests to the new markup, asserting the hero and stub agree and that the old multiplier and total-return line are gone.

### Task 5: Teach `applyPreviewStake` and `restoreTrayPayoutStake` to update the bar's stub and the…

- Taught `applyPreviewStake` to update every `[data-payout]` container in the document, reading each container's `data-decimal-odds` and writing `[data-payout-label]` and `[data-payout-profit]` through `formatPreviewDollars`.
- Updated `restoreTrayPayoutStake` to find `[data-payout]` containers in the swapped root and matching root, so the bar stub and sheet hero both pick up the saved stake after a swap or first load.
- Removed `data-tray-payout` and `data-payout-preview` from the sheet hero along with the duplicate `data-decimal-odds` on its profit line; the click handler now resolves the tapped chip's `[data-payout]` container.
- Dropped the unused `formatPayoutPreviewLine` helper so one dollar formatter handles both surfaces.
- Added `TestAppJSPreviewStakeSyncsTheDockAndSheet` in `internal/web/static_test.go` and updated tray payout assertions in `pick_test.go`.

### Task 6: Fold the staircase into a `How chance adds up` disclosure that keeps the existing card…

- Wrapped the tray's existing `slip-compounding-card` staircase in a `details` disclosure whose summary reads `How chance adds up` followed by the ladder percents (`data-tray-ladder`, `data-tray-ladder-summary`).
- Dropped the sheet's `Your picks` header and kept the pick count as a progress line below the legs (`data-tray-progress`).
- Updated the tray payout and review assertions in `pick_test.go` to pin the disclosure and the removed header.
- Rewrote the tray and dock paragraph in `docs/reference/routes.md` to describe the shared chance and profit, stake chips, and the `How chance adds up` disclosure.

### Phase review fix

- Removed `formatTicketChance` and formatted the ticket chance through the analyzer's exported `FormatBreakdownPct`; moved the boundary test into `internal/analyzer/breakdown_test.go`.
- Changed the analyzer's `formatHitPercent` lower boundary to round-based half a percent so both the ticket hero and every leg pill print the same value, and updated the analyzer docs.
- Deleted the dead `PickDockView` fields (`Combined`, `CombinedDecimal`, `CombinedAmerican`, `CombinedPriceChance`, `ProfitPreview`, `ReturnPreview`) and their writes, keeping one `combinedHit` for the ticket's implied flag and refreshing the price-guard reason.
- Added `dockOverflowCount`, shared by `PickDockView.TileOverflow` and `TicketView.Hidden`, and asserted the shared count in `pick_tiles_test.go`.
- Updated `docs/concepts/slips.md` and `docs/concepts/analyzer.md` to describe the header-less sheet hero and the `How chance adds up` disclosure around the staircase card.

## Deviations

### Task 4

- Added `TicketView.PriceChance()` and `HeroPriceChance()` methods beyond the design struct so visible prices stay inside the shared `price-chance` partial (required by the template price guard) and the hero can style the chance large and the price small without changing the dock stub.
- `TicketView.ImpliedChance` is set only when the ticket chance falls back to raw prices rather than always carrying the book implied chance, since the design has no separate implied flag and the UI shows `implied` only as a fallback.
- Kept the legacy `CombinedPriceChance`, `ProfitPreview`, `ReturnPreview`, `Combined`, and `CombinedDecimal` fields populated in `PickDockView` for compatibility even though the templates now read `Ticket`.
- Dropped the multiplier and total-return text from the tray hero now because `Ticket` carries no return or multiplier fields; Task 6 still owns dropping the `Your picks` header and folding the staircase.

### Task 5

- Added a small `updatePayoutContainer` helper so `applyPreviewStake` and `restoreTrayPayoutStake` share the container update logic while `applyPreviewStake` still fans out to every payout container in the document.

### Task 6

- Multiplier and total return were already removed from the sheet hero in Task 4, so this task only dropped the `Your picks` header and moved the progress count below the legs to match `docs/concepts/slips.md`.

### Phase review fix

- The design called for one half-percent chance formatter. Rather than keeping a second formatter in `internal/web`, the existing analyzer formatter now owns that boundary and the analyzer docs state it.

## Open issues

### Task 4

- The tray hero still carries `data-tray-payout` and `data-payout-preview` beside the new shared `data-payout` hooks so the existing `app.js` stake chips keep working until the next task switches the script over. Tapping a chip currently overwrites the profit paragraph's text and drops the label/profit hook spans until the next swap.
- `Ticket` still totals `view.Mine`; Phase 4 adds `ticketLegs` for Co-Op visibility and fills `Shared`, `TheirsChance`, `TheirsPrice`, and `ShowEffect`.
- `docs/reference/routes.md` still describes the old tray payout summary; Task 6 updates it with the tray payout test pass.

### Task 5

- None.

### Task 6

- None.

### Phase review fix

- None.

## Next-phase notes

### Task 4

- Next task: change `applyPreviewStake` and `restoreTrayPayoutStake` to find every `[data-payout]` container, read its `data-decimal-odds`, and update `[data-payout-label]` and `[data-payout-profit]` with `formatPreviewDollars`; then remove `data-tray-payout` and `data-payout-preview` from the tray hero (and the duplicate `data-decimal-odds` on the preview paragraph) and add the `static_test.go` contract assertions.
- `Ticket.Legs` and `Ticket.Hidden` are populated and ready for Phase 4 to point at `ticketLegs` and add teammate owner names/distinct tile styling.
- `data-tray-payout` is still on the sheet hero container and `data-payout` is on both the hero container and the dock stub.

### Task 5

- Task 6 still owns folding the staircase into a `How chance adds up` disclosure, dropping the sheet's `Your picks` reply header, and updating the tray payout/review tests and `docs/reference/routes.md`.
- `data-payout` now lives on both the sheet hero container and the dock stub, with `data-decimal-odds` on each; `data-payout-label` and `data-payout-profit` are the only text hooks the script rewrites.

### Task 6

- Phase 3 still owns the leg disclosure rows, heads-up lines from analyzer copy, and rendering `slip-review-tags` without the card wrapper; the ladder disclosure and `slip-compounding-card` layout are ready to sit alongside those rows.
- `docs/concepts/slips.md` still describes the tray's **Hit chance by legs** card and review strip in pre-redesign terms; Phase 3 updates that paragraph.

### Phase review fix

- Phase 4 should render tiles from `Ticket.Legs` and `Ticket.Hidden`; `Hidden` now matches `TileOverflow` through `dockOverflowCount`.
- The legacy `PickDockView` combined and profit fields are gone; both surfaces read `Ticket` and its `PriceChance` / `HeroPriceChance` views.

## Files touched

- `docs/concepts/analyzer.md`
- `docs/concepts/slips.md`
- `docs/reference/analyzer-rules.md`
- `docs/reference/routes.md`
- `internal/analyzer/breakdown.go`
- `internal/analyzer/breakdown_test.go`
- `internal/analyzer/value.go`
- `internal/web/pick.go`
- `internal/web/pick_test.go`
- `internal/web/pick_ticket.go`
- `internal/web/pick_tiles.go`
- `internal/web/pick_tiles_test.go`
- `internal/web/static_test.go`
- `internal/web/template_price_guard_test.go`
- `web/static/app.css`
- `web/static/app.js`
- `web/templates/partials.html`

## Run log

- Mode: 
- Checkpoints: task-4, task-5, task-6, phase-2-review-2
- Verify: verify passed: gv-fix changed: docs/concepts/analyzer.md, docs/concepts/slips.md, generate 500ms, mod 0s, lint reused, test reused, betterleaks 100ms; skipped: actionlint (no matching files), shellcheck (no matching files), hadolint (no matching files), weekly-stats-test (no matching files)
- Rounds used: 2 of 3; verify failures: 0
