## Done

- Migrated `slipBoardRows` and `slipSplitLinesForLegs` in `internal/web/slips.go` to `h.deps.Board.LoadWeek`, passing `AllGames: allWeekGames` so scoped slip/leg subsets never poison the shared week cache.
- Migrated `slipHighlights` in `internal/web/slips.go` from the `if targetLegs > 0` branch to `board.Suggestions`.
- Updated `TestSlipAndExportWarmOddsCache` in `internal/web/slips_unit_test.go` for the new `allWeekGames` parameter on `slipSplitLinesForLegs` and clarified the comment distinguishing `board.Loader` from `weekOddsByGame`.
- Added `TestSlipViewsReusePickBoardCacheWithoutExtraOddsReads` in `internal/web/slips_unit_test.go` confirming `slipBoardRows` and `slipSplitLinesForLegs` hit the week board warmed by `pickPageData` with zero extra `OddsForWeek` reads even after dropping the `odds` table.
- Initialized `publicDeps.Board = board.NewLoader(publicDeps.Store)` when nil in `NewShareHandler` (`internal/web/share.go`), matching `ReplayCache` and `Record`, fixing the nil-pointer panic in `TestShareHandlerOpenSlip`.
- Verified `good-vibes verify test` passes (`go test -short ./...`).

## Deviations

- Added `allWeekGames []db.Game` parameter to `slipBoardRows` and `slipSplitLinesForLegs` so callers that already loaded the week's games pass them through directly, avoiding an extra `GamesForWeek` query and preventing a subset `games` slice from poisoning the week cache.
- Kept `loadBoardSignalsForRows` in `internal/web/pick.go` because `highlights` (`gameID != ""` path) and `slipHighlights` in `internal/web/slips.go` still call it on already-loaded rows.

## Open issues

- `loadBoardSignalsForRows` remains in `internal/web/pick.go` for `highlights` (`gameID != ""`) and `slipHighlights` in `internal/web/slips.go`.

## Next-phase notes

- Phase 3 can migrate `buildExplore` and `loadBetResearch` in `internal/web/research.go`, `props` in `internal/web/games.go`, `loadStandaloneBody` and `loadSlipPlayer` in `internal/web/player.go` (`IncludeAlts: true`, `WithSignals: true`), and `pickSuggest` / `researchSuggest` in `internal/web/suggest.go` to `deps.Board`.
