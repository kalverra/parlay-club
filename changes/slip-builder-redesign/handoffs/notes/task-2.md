# Task 2 handoff

## Done

- Rebuilt `pick-dock` as one `ui-dock-bar` button holding the grabber, a capped tile grid with an overflow tile, the stub's chance, price, stake label, and profit, and the cues.
- Moved the heads-up dots beside the stub's chance, kept boost rule chips and the Versus target line as spans inside the button, and removed the chance gauge, bar, and factor-dot container.
- Added `PickDockView.TileLegs` and `TileOverflow` in `internal/web/pick_tiles.go` to cap the grid at six cells, with unit tests at 3, 6, 7, and 20 legs.
- Added `TestPickDockHasOneActingControl` in `internal/web/pick_test.go` to walk the rendered dock and allow only the bar button as an acting element.
- Updated existing dock assertions in `pick_test.go`, `draft_slips_test.go`, `featured_shelf_mount_test.go`, and `starter_bases_pick_test.go` to the tile and stub markup.

## Deviations

- The stub prints the chance and price through the shared `price-chance` partial rather than a raw `CombinedPriceChance.Price` field, because the template price guard forbids printing a price outside that partial. The profit line still carries the stake label from `ProfitPreview`.
- `tileLine` now normalizes the legacy `MONEYLINE` market alias to the `ML` short label, which the draft tile fixture exposed; a unit test covers it.

## Open issues

- None.

## Next-phase notes

- The dock's bar styles and `--dock-reserve` sizing are not added yet; the next task owns the component styles, the content reserve, and the remaining dock test/docs updates.
- Phase 2 can replace the stub's `CombinedPriceChance`/`ProfitPreview` data with `TicketView` and add the `data-payout` hooks; the current stub keeps `data-dock-payout` and `data-dock-stake` as temporary hooks.
- `TrayLegView.OwnerName` still renders nothing on tiles; Phase 4 adds teammate names and the distinct border.

## Commit

feat(web): rebuild the pick dock as one tappable bar

The old dock split its summary, gauge, and small button across several controls. One button makes the whole bar open the sheet and gives the redesign a single surface for tiles and the ticket stub.
