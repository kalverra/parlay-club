## Done

- Added `boardSignalsFromPreloaded` in `internal/web/pick.go` and passed `loaded.Roster`, `loaded.TeamEPA`, and `loaded.PlayerUsage` from `pickDetailData` into `buildPickDetail` via `preloadedSignals`, eliminating the duplicate `boardSignalsForGame` SQL/nflverse pass on every `GET /slips/{id}/pick/detail` request.
- Updated `boardSignalsForGame` to reuse `boardSignalsFromPreloaded` and kept `pickPageData` passing `nil` so `LoadWeek`-backed full-page loads stay unchanged.
- Guarded `gameHighlightsView` in `buildPickDetail` with `state.Category == ""` so narrowed category taps (`passing`, `rushing`, `receiving`, etc.) skip redundant highlight recomputation while preserving the `All` overview and `/slips/{id}/highlights`.
- Exposed `board *board.Loader` on `slipFixture` in `internal/web/slips_test.go`, updated `TestPickBoardCollapsesPlayerPropRowsAndSwapsAcrossLines` to assert `Rushing Yards O/U` instead of the removed highlights text `Rush Yds`, and added `TestPickDetailCategorySwitchSkipsHighlightsAndReusesCache` plus `BenchmarkPickDetailCategorySwitch` (`~4.1 ms/op` on Apple M3 Max) in `internal/web/pick_test.go`.

## Deviations

None.

## Open issues

None.

## Next-phase notes

`pickDetailData` now reuses `GameBoard.Roster`, `TeamEPA`, and `PlayerUsage` with zero extra signal queries and skips highlight recomputation on narrowed category tabs. `BenchmarkPickDetailCategorySwitch` ran at ~4.1 ms/op (3.79 MB/op, 55,195 allocs/op) with 50 iterations.
