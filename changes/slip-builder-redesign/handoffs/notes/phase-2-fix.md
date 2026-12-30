# Phase 2 fix note

## Done

- Removed `formatTicketChance` and formatted the ticket chance through the analyzer's exported `FormatBreakdownPct`; moved the boundary test into `internal/analyzer/breakdown_test.go`.
- Changed the analyzer's `formatHitPercent` lower boundary to round-based half a percent so both the ticket hero and every leg pill print the same value, and updated the analyzer docs.
- Deleted the dead `PickDockView` fields (`Combined`, `CombinedDecimal`, `CombinedAmerican`, `CombinedPriceChance`, `ProfitPreview`, `ReturnPreview`) and their writes, keeping one `combinedHit` for the ticket's implied flag and refreshing the price-guard reason.
- Added `dockOverflowCount`, shared by `PickDockView.TileOverflow` and `TicketView.Hidden`, and asserted the shared count in `pick_tiles_test.go`.
- Updated `docs/concepts/slips.md` and `docs/concepts/analyzer.md` to describe the header-less sheet hero and the `How chance adds up` disclosure around the staircase card.

## Deviations

- The design called for one half-percent chance formatter. Rather than keeping a second formatter in `internal/web`, the existing analyzer formatter now owns that boundary and the analyzer docs state it.

## Open issues

- None.

## Next-phase notes

- Phase 4 should render tiles from `Ticket.Legs` and `Ticket.Hidden`; `Hidden` now matches `TileOverflow` through `dockOverflowCount`.
- The legacy `PickDockView` combined and profit fields are gone; both surfaces read `Ticket` and its `PriceChance` / `HeroPriceChance` views.

## Commit

fix(ticket): unify chance formatting and drop dead fields

The dock and sheet drifted from the analyzer's percent formatter, and legacy dock fields duplicated the ticket math. One shared formatter and one overflow helper keep both surfaces and future tile rendering consistent.
