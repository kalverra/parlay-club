## Done

- Added `QuarterProgress`, `LiveGameGroup`, `NotablePlaysForGame`, and `GroupLiveGames` in `internal/progress/live_games.go`.
- Reused `indexGamesAndBoxes` from `internal/progress/slip.go` so `GroupLiveGames` decodes `BoxScoreJSON` once per live or final game and fails soft on invalid JSON.
- Reused `maxOTRemFrac` from `internal/progress/clock.go` for overtime quarter fill math (`Period >= 5` on live or final games) and added `computeQuarters`, `liveGameStatusOrder`, `legStateSortOrder`, `notablePlaysFromBox`, and `roundPct`.
- Added unit tests in `internal/progress/live_games_test.go` covering status/kickoff/leg sorting (including missing `LegProgress` entries defaulting to scheduled), unlinked and unknown-game legs, regular and OT quarter fills, most-recent-first notable plays, sentiment aggregation, and malformed/empty/scheduled fail-soft behavior.

## Deviations

- Reused the existing `maxOTRemFrac = 0.167` constant from `internal/progress/clock.go` instead of introducing a duplicate `otMaxRemFrac` constant.

## Open issues

None.

## Next-phase notes

Task 6 can rewire `buildLiveGames` in `internal/web/slips.go` to map `progress.GroupLiveGames(legs, games, legProgs)` into `web.LiveGameGroup` view structs (note `web.LiveGameGroup` needs the `legProgs` map or a caller adjustment), remove `gameQuarters`, `gameNotablePlays`, `liveGameStatusOrder`, and `legLiveSortOrder` from `internal/web/slips.go`, and update `internal/web/slips_unit_test.go`.

## Commit

feat(progress): add live-game grouping helpers

Move live-game grouping, quarter fill math, leg/status sort ordering, and most-recent-first notable-play extraction into `internal/progress` so web handlers can drop duplicate BoxScoreJSON decoding and domain sorting logic.
