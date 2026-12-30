# Task 1 handoff

## Done

- Added `tileLabels` in `internal/web/pick_tiles.go` to derive a tile's short top and line from a leg's own columns and the market catalog.
- Added `TileTop`, `TileLine`, `OwnerName`, and `Mine` to `TrayLegView`, and populated `TileTop`, `TileLine`, and `Mine` in `buildTrayLegs`.
- Added table-driven unit tests in `internal/web/pick_tiles_test.go` for team, player, spread, moneyline, alt-line, multi-touchdown alt, no-player, short-label fallback, and suffix cases.

## Deviations

- Player props also carry a `Team` column, so `tileLabels` prefers the player's last name whenever `PlayerName` is set and falls back to the team abbreviation. Taking the team first would print the team on every prop tile.
- Multi-touchdown `ANYTIME_TD` alt lines use `db.MultiTDLabel` (`2+ TDs`) instead of a side code plus raw line.

## Open issues

None.

## Next-phase notes

- `TrayLegView.OwnerName` is still empty and `Mine` is true for every current tray leg because `buildTrayLegs` only receives `view.Mine`; Phase 4 can fill owner names when the ticket scope adds teammates' legs.
- The dock template does not consume `TileTop` or `TileLine` until the next task.

## Commit

feat(web): add leg tile labels to tray view

The redesigned builder bar needs short per-leg labels before it can render tiles. Deriving them in the view model keeps the bar and sheet on one label source without a new read.
