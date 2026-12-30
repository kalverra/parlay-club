# Task 4 handoff

## Done

- Added `TicketView` and `TicketLegView` in `internal/web/pick_ticket.go`, filled `PickDockView.Ticket` in `dockFrom` from the viewer's legs, the chance breakdown, combined odds, and preview stake, and exposed `PriceChance()` / `HeroPriceChance()` helpers so both templates render through the shared `price-chance` partial.
- Added `formatTicketChance`, which never prints `0%` and reads `<1%` below half a percent, with boundary tests at `0.004`, `0.005`, `0.5`, and `0.52` plus zero, certain, and over-99 cases.
- Rebuilt the tray sheet hero from `Ticket`: the chance is the large number, the price sits small beside it, the profit line splits the stake label and profit behind `data-payout-label` and `data-payout-profit`, and the stake chips sit beside the hero.
- Rebuilt the dock stub's chance and profit from `Ticket` too, with shared `data-payout` / `data-decimal-odds` hooks so the bar and sheet cannot drift.
- Updated dock and tray tests to the new markup, asserting the hero and stub agree and that the old multiplier and total-return line are gone.

## Deviations

- Added `TicketView.PriceChance()` and `HeroPriceChance()` methods beyond the design struct so visible prices stay inside the shared `price-chance` partial (required by the template price guard) and the hero can style the chance large and the price small without changing the dock stub.
- `TicketView.ImpliedChance` is set only when the ticket chance falls back to raw prices rather than always carrying the book implied chance, since the design has no separate implied flag and the UI shows `implied` only as a fallback.
- Kept the legacy `CombinedPriceChance`, `ProfitPreview`, `ReturnPreview`, `Combined`, and `CombinedDecimal` fields populated in `PickDockView` for compatibility even though the templates now read `Ticket`.
- Dropped the multiplier and total-return text from the tray hero now because `Ticket` carries no return or multiplier fields; Task 6 still owns dropping the `Your picks` header and folding the staircase.

## Open issues

- The tray hero still carries `data-tray-payout` and `data-payout-preview` beside the new shared `data-payout` hooks so the existing `app.js` stake chips keep working until the next task switches the script over. Tapping a chip currently overwrites the profit paragraph's text and drops the label/profit hook spans until the next swap.
- `Ticket` still totals `view.Mine`; Phase 4 adds `ticketLegs` for Co-Op visibility and fills `Shared`, `TheirsChance`, `TheirsPrice`, and `ShowEffect`.
- `docs/reference/routes.md` still describes the old tray payout summary; Task 6 updates it with the tray payout test pass.

## Next-phase notes

- Next task: change `applyPreviewStake` and `restoreTrayPayoutStake` to find every `[data-payout]` container, read its `data-decimal-odds`, and update `[data-payout-label]` and `[data-payout-profit]` with `formatPreviewDollars`; then remove `data-tray-payout` and `data-payout-preview` from the tray hero (and the duplicate `data-decimal-odds` on the preview paragraph) and add the `static_test.go` contract assertions.
- `Ticket.Legs` and `Ticket.Hidden` are populated and ready for Phase 4 to point at `ticketLegs` and add teammate owner names/distinct tile styling.
- `data-tray-payout` is still on the sheet hero container and `data-payout` is on both the hero container and the dock stub.

## Commit

feat(web): render tray hero from shared ticket view

The bar and sheet need one source for the ticket's chance and payout so they cannot drift as the redesign reshapes both. A shared TicketView and a chance formatter that never prints 0% now feed the sheet hero, its payout hooks, and the dock stub.
