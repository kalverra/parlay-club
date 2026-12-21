## Done

- Added `WithBoard(*board.Loader)` and `boardLoader()` to `research.Service` in `internal/research/service.go`, and wired `deps.Board` into `deps.Research` in `internal/web/routes.go` and `playerHandlers.researchService` in `internal/web/player.go`.
- Migrated `Service.LoadPlayerLines` in `internal/research/player_lines.go` (called by `loadStandaloneBody` and `loadSlipPlayer`) to `s.boardLoader().LoadWeek` with `IncludeAlts: true` and `WithSignals: req.ScoreRows`, removing redundant `OddsForWeek`, `BuildDualBookWithAlts`, `LoadBoardSignals`, and `ScoreRows` glue.
- Migrated `pickSuggest` and `researchSuggest` in `internal/web/suggest.go` to `h.deps.Board.LoadWeek`, removing redundant `OddsForWeek` and `BuildDualBook` calls while keeping the `roster` load needed for `loadAliasesByESPNID` and `board.Suggest`.
- Added `TestSuggestReusesSharedBoardCache` and `TestPlayerLinesReusesSharedAltsBoardCache` in `internal/web/slips_unit_test.go`, dropping the `odds` table after warming to prove both paths hit the shared `OddsVersion` cache without extra `OddsForWeek` queries.

## Deviations

- `loadStandaloneBody` and `loadSlipPlayer` in `internal/web/player.go` already delegated to `research.Service.LoadPlayerLines` in `internal/research/player_lines.go`, so the `LoadWeek` migration lives in `LoadPlayerLines` and `web.NewWithDeps` shares `deps.Board` with `deps.Research` via `WithBoard`.

## Open issues

- None.

## Next-phase notes

- All tasks in Phase 3 are complete. `internal/web/research.go` still constructs `research.New(...)` without `.WithBoard(h.deps.Board)` in its nil-fallback helper, which only matters when tests construct `researchHandlers` directly with a nil `deps.Research`.

## Commit

refactor(web): migrate player and suggest to loader

Route player-line loading and both search autofill endpoints through the shared OddsVersion-keyed board loader so they reuse cached week boards instead of running redundant OddsForWeek queries and dual-book rebuilds.
