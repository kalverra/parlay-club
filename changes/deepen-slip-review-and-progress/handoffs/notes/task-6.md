## Done

- Rewired `buildLiveGames` in `internal/web/slips.go` to call `progress.GroupLiveGames(legs, games, legProgs)` and map the returned groups into `LiveGameGroup` view structs (logos, scores, kickoff labels, situation, quarters, and notable plays).
- Added `notablePlayViews` in `internal/web/slips.go` to map pre-ordered `progress.NotablePlay` slices into `NotablePlayView` values using `playSentimentStyle`.
- Passed `legProgs` through `slipLiveGames` to `buildLiveGames`, removed the now-unused `internal/ingest/espn` import, and deleted `gameQuarters`, `gameNotablePlays`, `otMaxRemFrac`, `liveGameStatusOrder`, and `legLiveSortOrder` from `internal/web/slips.go`.
- Updated `internal/web/slips_unit_test.go` to pass `legProgs` to `buildLiveGames` and call `notablePlayViews(progress.NotablePlaysForGame(g, legs))` in `TestGameNotablePlaysSentimentAndImpacts`.

## Deviations

- Kept `notablePlayViews` as a small presentation mapper in `internal/web/slips.go` so `TestGameNotablePlaysSentimentAndImpacts` can continue verifying sentiment-to-CSS-class mapping after `gameNotablePlays` was removed.
- Passed `legProgs` into `slipLiveGames` and `buildLiveGames` (already in scope at the call site) because `progress.GroupLiveGames` sorts legs using `map[int64]progress.LegProgress` instead of view structs.

## Open issues

None.

## Next-phase notes

All planned phases and tasks are complete. `internal/web` no longer unmarshals `BoxScoreJSON`, groups `db.LiveProbSnapshot` rows, computes quarter progress or live sort orders, or filters analyzer legs/reviews.

## Commit

refactor(web): delegate live-game grouping to progress

Move live-game grouping, leg and group sorting, quarter fill calculation, and box-score notable-play extraction out of `internal/web/slips.go` by calling `progress.GroupLiveGames` and `progress.NotablePlaysForGame`. This keeps HTTP handlers focused on mapping domain results into view structs and removes duplicate `BoxScoreJSON` decoding from the web layer.
