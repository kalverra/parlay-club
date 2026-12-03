## Done

- Updated `liveMode` in `internal/web/slips.go` via `slipLiveMode` and `hasActiveGames` to stay active when `slip.Status == db.SlipGraded` has any `LIVE` game or `SCHEDULED` game after another leg's game has started.
- Added `BarSegmentView` and `Segments` on `SlipLiveView` and `LegLiveView`, populated from `progress.SlipProgress.Segments` and `progress.LegProgress.Segments` via `barSegmentViews`.
- Added `GameQuarterView` (`Quarters`: `Q1`–`Q4` plus `OT` when `Period >= 5`), `NotablePlayView` (`NotablePlays`, most recent first from `progress.NotablePlaysForLegs`), and guarded `KickoffISO`/`KickoffLabel` on `LiveGameGroup`.
- Added unit tests in `internal/web/slips_unit_test.go` covering `hasActiveGames`, early-bust `liveMode`, segmented bar views, quarters (including OT), notable plays, and kickoff timestamps, and updated `TestSlipLiveRefresh` in `internal/web/slips_test.go` to transition the game to `FINAL` on grade.

## Deviations

None.

## Open issues

None.

## Next-phase notes

- `LiveGameGroup.NotablePlays` is ordered most recent first so templates can render the top 3 plays with `lt $i 3` and overflow plays with `ge $i 3` inside `<details>`, while still ranging over all items for timeline marker dots at `left: {{.GamePct}}%`.
- `LiveGameGroup.Quarters` always contains 4 items (`Q1`–`Q4`) or 5 items (`Q1`–`Q4`, `OT`) for linked games, each with `Label` and `FillPct` (`0..100`).
- `SlipLiveView.Segments` and `LegLiveView.Segments` contain `FillPct` (`0..100`), `BarClass`, and `Tone`.

## Commit

Keep Live View active on early bust and populate view models

Early-busted parlays now remain in Live View while any leg's game is still active so members can keep following the remaining games. The slip and game view models also expose segmented bar data, quarter breakdowns, notable plays, and kickoff timestamps for the upcoming template updates.
