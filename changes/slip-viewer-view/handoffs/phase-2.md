# Phase 2: Phase 2: Move the pick screens

## Done

### Task 3: Move the pick page, slate, detail, row refresh, dock, and highlights to the new loads…

- Moved the pick page, detail, dock, and highlights to `LoadView`, and the pick slate and row refresh to `LoadPicks` with `GamesAlways`, `GamesWithLegs`, and `GamesForReveal` as chosen in the design.
- `dockFrom` now takes a `slips.View` (plus the request's `now`) and builds member names from `View.Members` instead of loading members itself; every pick screen now uses `View.Mine`, `View.Visible`, `View.Games`, `View.Next`, and `View.LegCount`.
- Dropped the hand-written `VisibleLegsForViewer`, `legsForUser`, `FilterGamesForSlip`, `SlipMembers`, `NextStep`, and separate `LegsForSlip`/`GamesForWeek` loads from the pick page, slate, detail, dock, row refresh, and highlights paths.
- Changed `slipBoardRows` to take `slips.Picks` so it reads scoped games and `Mine` directly, and added `memberStateNames` for building analyzer owner names from `View.Members`.

### Task 4: Move the player page and body. Research takes `Picks` in its player lines request in…

- `loadSlipPlayer` now loads `slips.Picks` with `LoadPicks` and `GamesAlways` for the body partial, or one `LoadView` for the full player page so the dock and body share that load.
- `research.PlayerLinesRequest` takes `*slips.Picks` in place of the slip, raw legs, viewer ID, and mine; `LoadPlayerLines` reads `WeekGames`, `Games`, `Mine`, and `Visible` from it and no longer calls `GamesForWeek` on the slip path.
- Removed the duplicate `LegsForSlip` and `LoadView` calls from the player loader and updated `player_lines_test.go` to build picks through `slips.LoadPicks`.

### Phase review fix

- Removed `PlayerLinesReport.AllGames` and its assignment, and reworded the struct comment to describe only the dual-book rows.
- Dropped the two `AllGames` assertions from `player_lines_test.go`.
- Removed the `stepIsPick` parameter from `slipBoardRows`, its unreachable `LegCount == 0 && !stepIsPick` clause, and the now-unused `LegCount` literal in `slips_unit_test.go`.

## Deviations

None.

## Open issues

### Task 3

- `playerHandlers.loadSlipPlayer` still loads raw legs for the research request, and now also calls `LoadView` for the dock because `dockFrom` takes a `View`. Task 4 should move the player page/body to `Picks` and remove that duplicate load.

### Task 4

- `POST /players/{id}/props` still calls `ProbePlayerGame` before loading the player body, so that refresh path loads week games once for the probe and once for `LoadPicks`. This is outside the player lines request change.

## Next-phase notes

### Task 3

- `LoadView` also runs for the player page's dock, so the player page currently reads week games twice until Task 4 takes `Picks` in research.
- `slipBoardRows` now accepts `slips.Picks`; the cache-reuse unit test constructs the value directly.
- `pickDetailData` still validates the requested game against the slip's scope with `FilterGamesForSlip` on the single game, because `GamesWithLegs` does not load games for a closed Co-Op slip with no legs.
- `syncPickScope` in `pick.go` still uses `FilterGamesForSlip` to find upcoming games for refresh scheduling; it does not read or filter legs.

### Task 4

- A `Picks` value passed to research must be loaded with games (`GamesAlways`); research trusts `Picks.WeekGames` and `Picks.Games` instead of querying them again.
- `loadSlipPlayer` deliberately uses `LoadView` when the dock is included and `LoadPicks` for the body partial; the dock no longer triggers a second load on the player page.
- `loadProps` and `slipPlayerBody` still take the `LoadPicks` path with no member query.

## Files touched

- `internal/research/player_lines.go`
- `internal/research/player_lines_test.go`
- `internal/web/modes.go`
- `internal/web/pick.go`
- `internal/web/player.go`
- `internal/web/slips.go`
- `internal/web/slips_unit_test.go`

## Run log

- Mode: 
- Checkpoints: task-3, task-4, phase-2-review-2
- Verify: verify passed: gv-fix 100ms, generate 400ms, mod 0s, lint 7.7s, test 6s, betterleaks 0s; skipped: actionlint (no matching files), shellcheck (no matching files), hadolint (no matching files), weekly-stats-test (no matching files)
- Rounds used: 2 of 3; verify failures: 0
