# Task 10 handoff

## Done

- Added `ticketLegs`, returning every visible leg on Co-Op and the viewer's own legs on Versus regardless of reveal, with unit tests for a draft, solo, Co-Op, and unrevealed/revealed Versus slip.
- Filled `TicketView` from `ticketLegs`: tiles carry owner names and `Mine`, the whole-ticket chance/price/profit and implied flag come from the ticket scope, and `Shared`, `TheirsChance`, `TheirsPrice`, and `ShowEffect` come from the ticket's non-viewer legs.
- Rendered the bar tiles from `Ticket.TileLegs` / `Ticket.Hidden` and added the without-yours line (`Ticket.EffectLine`) to both the bar and the sheet hero.
- Updated the Co-Op dock fixture test to assert whole-ticket tiles, numbers, and the without-yours line on both surfaces, and adjusted the tile-cap test to `TicketView`.

## Deviations

- Added `ID` to `TicketLegView` so the dock's existing `data-dock-tile` hook can keep identifying each tile.
- Extracted the ticket construction out of `dockFrom` into `buildTicketView` to stay under the cyclomatic-complexity lint limit, and moved the price-guard allowlist entry to that function.
- Built the effect line in `TicketView.EffectLine` rather than printing `.Ticket.Price` directly in the templates, keeping the template price guard intact while using the shared `Ticket` fields.
- Added a `:has(.ui-dock-effect)` grid row in `input.css` so the effect line sits above the tiles without leaving an empty gap when absent.

## Open issues

- None.

## Next-phase notes

- Task 11 still owns marking teammate tiles with their owner name and a distinct border, the shared-slip ladder disclosure wording, a dedicated Co-Op bar/sheet handler fixture, and the Co-Op paragraphs in `docs/concepts/slips.md`.
- `Ticket.Legs`, `OwnerName`, and `Mine` are now populated from `ticketLegs`; the dock tile loop reads `Ticket.TileLegs` and `Ticket.Hidden`.
- `Ticket.Shared` means teammate legs are on the ticket; `ShowEffect` is true only when the viewer also has legs and both their chance and the ticket chance are present.

## Commit

feat(web): total the shared ticket on the bar

Co-Op slips previously showed only the viewer's own chance and profit on the dock and sheet, so the ticket understated what the group was building. Both surfaces now total the whole visible ticket and show what the ticket looks like without the viewer's legs.
