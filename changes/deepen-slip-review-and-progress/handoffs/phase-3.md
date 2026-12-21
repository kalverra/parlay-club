# Phase 3: Phase 3: Move live-game grouping and notable plays into `internal/progress`

## Done

### Task 5: Add `QuarterProgress`, `LiveGameGroup`, `NotablePlaysForGame`, and `GroupLiveGames` in…

- Added `QuarterProgress`, `LiveGameGroup`, `NotablePlaysForGame`, and `GroupLiveGames` in `internal/progress/live_games.go`.
- Reused `indexGamesAndBoxes` from `internal/progress/slip.go` so `GroupLiveGames` decodes `BoxScoreJSON` once per live or final game and fails soft on invalid JSON.
- Reused `maxOTRemFrac` from `internal/progress/clock.go` for overtime quarter fill math (`Period >= 5` on live or final games) and added `computeQuarters`, `liveGameStatusOrder`, `legStateSortOrder`, `notablePlaysFromBox`, and `roundPct`.
- Added unit tests in `internal/progress/live_games_test.go` covering status/kickoff/leg sorting (including missing `LegProgress` entries defaulting to scheduled), unlinked and unknown-game legs, regular and OT quarter fills, most-recent-first notable plays, sentiment aggregation, and malformed/empty/scheduled fail-soft behavior.

### Task 6: Rewire `buildLiveGames` in `internal/web/slips.go` to map `progress.GroupLiveGames`…

- Rewired `buildLiveGames` in `internal/web/slips.go` to call `progress.GroupLiveGames(legs, games, legProgs)` and map the returned groups into `LiveGameGroup` view structs (logos, scores, kickoff labels, situation, quarters, and notable plays).
- Added `notablePlayViews` in `internal/web/slips.go` to map pre-ordered `progress.NotablePlay` slices into `NotablePlayView` values using `playSentimentStyle`.
- Passed `legProgs` through `slipLiveGames` to `buildLiveGames`, removed the now-unused `internal/ingest/espn` import, and deleted `gameQuarters`, `gameNotablePlays`, `otMaxRemFrac`, `liveGameStatusOrder`, and `legLiveSortOrder` from `internal/web/slips.go`.
- Updated `internal/web/slips_unit_test.go` to pass `legProgs` to `buildLiveGames` and call `notablePlayViews(progress.NotablePlaysForGame(g, legs))` in `TestGameNotablePlaysSentimentAndImpacts`.

## Deviations

### Task 5

- Reused the existing `maxOTRemFrac = 0.167` constant from `internal/progress/clock.go` instead of introducing a duplicate `otMaxRemFrac` constant.

### Task 6

- Kept `notablePlayViews` as a small presentation mapper in `internal/web/slips.go` so `TestGameNotablePlaysSentimentAndImpacts` can continue verifying sentiment-to-CSS-class mapping after `gameNotablePlays` was removed.
- Passed `legProgs` into `slipLiveGames` and `buildLiveGames` (already in scope at the call site) because `progress.GroupLiveGames` sorts legs using `map[int64]progress.LegProgress` instead of view structs.

## Open issues

None.

## Next-phase notes

### Task 5

Task 6 can rewire `buildLiveGames` in `internal/web/slips.go` to map `progress.GroupLiveGames(legs, games, legProgs)` into `web.LiveGameGroup` view structs (note `web.LiveGameGroup` needs the `legProgs` map or a caller adjustment), remove `gameQuarters`, `gameNotablePlays`, `liveGameStatusOrder`, and `legLiveSortOrder` from `internal/web/slips.go`, and update `internal/web/slips_unit_test.go`.

### Task 6

All planned phases and tasks are complete. `internal/web` no longer unmarshals `BoxScoreJSON`, groups `db.LiveProbSnapshot` rows, computes quarter progress or live sort orders, or filters analyzer legs/reviews.

## Files touched

- `internal/progress/live_games.go`
- `internal/progress/live_games_test.go`
- `internal/web/slips.go`
- `internal/web/slips_unit_test.go`

## Run log

- Mode: 
- Checkpoints: task-5, task-6
- Verify: verify passed: generate 400ms, mod 0s, lint reused, changed: internal/web/slips.go, test 4.5s, betterleaks 0s; skipped: gv-fix (no matching files), actionlint (no matching files), shellcheck (no matching files), hadolint (no matching files), weekly-stats-test (no matching files)
- Rounds used: 1 of 3; verify failures: 0
