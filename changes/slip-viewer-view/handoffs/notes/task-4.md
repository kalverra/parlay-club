# Task 4 handoff

## Done

- `loadSlipPlayer` now loads `slips.Picks` with `LoadPicks` and `GamesAlways` for the body partial, or one `LoadView` for the full player page so the dock and body share that load.
- `research.PlayerLinesRequest` takes `*slips.Picks` in place of the slip, raw legs, viewer ID, and mine; `LoadPlayerLines` reads `WeekGames`, `Games`, `Mine`, and `Visible` from it and no longer calls `GamesForWeek` on the slip path.
- Removed the duplicate `LegsForSlip` and `LoadView` calls from the player loader and updated `player_lines_test.go` to build picks through `slips.LoadPicks`.

## Deviations

None.

## Open issues

- `POST /players/{id}/props` still calls `ProbePlayerGame` before loading the player body, so that refresh path loads week games once for the probe and once for `LoadPicks`. This is outside the player lines request change.

## Next-phase notes

- A `Picks` value passed to research must be loaded with games (`GamesAlways`); research trusts `Picks.WeekGames` and `Picks.Games` instead of querying them again.
- `loadSlipPlayer` deliberately uses `LoadView` when the dock is included and `LoadPicks` for the body partial; the dock no longer triggers a second load on the player page.
- `loadProps` and `slipPlayerBody` still take the `LoadPicks` path with no member query.

## Commit

refactor(web): load player lines from picks

The player page loaded raw slip legs for research and then loaded the slip's week games a second time for the dock and player lines. Research now takes the viewer-scoped Picks and reuses its games and visible legs, and the player page loads one View for its dock and body.
