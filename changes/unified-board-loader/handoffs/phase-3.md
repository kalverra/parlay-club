# Phase 3: Phase 3: Migrate Research, Games, Player, and Suggest handlers

## Done

### Task 5: Migrate `buildExplore` and `loadBetResearch` in `internal/web/research.go` and `props`…

- Migrated `buildExplore` in `internal/web/research.go` to `h.deps.Board.LoadWeek` (`WithSignals: true`, reusing loaded `games` and `roster`) and removed the dead `loadResearchBoardSignals` helper and unused `time` import.
- Migrated `Service.LoadBet` in `internal/research/bet.go` to `board.NewLoader(s.store).LoadGame` (passing `Game: &game`, `IncludeAlts: req.WantLine != nil`, keeping the single-bet signal load scoped to `rowPlayerIDs([]board.Row{*bet})`).
- Migrated `props` in `internal/web/games.go` to `h.deps.Board.LoadGame` (`Game: &game`, `Now: time.Time{}` to preserve started-game props, keeping `AddDBTiming` and `AddBoardTiming`).
- Added `TestResearchExploreReusesSharedBoardCache`, `TestPropsUsesScopedLoadGameAndKeepsStartedGames`, and `TestResearchBetUsesScopedLoadGame` in `internal/web/slips_unit_test.go`.

### Task 6: Migrate `loadStandaloneBody` and `loadSlipPlayer` in `internal/web/player.go`…

- Added `WithBoard(*board.Loader)` and `boardLoader()` to `research.Service` in `internal/research/service.go`, and wired `deps.Board` into `deps.Research` in `internal/web/routes.go` and `playerHandlers.researchService` in `internal/web/player.go`.
- Migrated `Service.LoadPlayerLines` in `internal/research/player_lines.go` (called by `loadStandaloneBody` and `loadSlipPlayer`) to `s.boardLoader().LoadWeek` with `IncludeAlts: true` and `WithSignals: req.ScoreRows`, removing redundant `OddsForWeek`, `BuildDualBookWithAlts`, `LoadBoardSignals`, and `ScoreRows` glue.
- Migrated `pickSuggest` and `researchSuggest` in `internal/web/suggest.go` to `h.deps.Board.LoadWeek`, removing redundant `OddsForWeek` and `BuildDualBook` calls while keeping the `roster` load needed for `loadAliasesByESPNID` and `board.Suggest`.
- Added `TestSuggestReusesSharedBoardCache` and `TestPlayerLinesReusesSharedAltsBoardCache` in `internal/web/slips_unit_test.go`, dropping the `odds` table after warming to prove both paths hit the shared `OddsVersion` cache without extra `OddsForWeek` queries.

## Deviations

### Task 5

`loadBetResearch` no longer exists in `internal/web/research.go`; it was previously moved to `internal/research/bet.go` (`Service.LoadBet`). Migrated `Service.LoadBet` to `board.NewLoader(s.store).LoadGame` instead, leaving `WithSignals: false` so signal loading remains scoped strictly to the matched bet's player ID (and skipped when `bet == nil`).

### Task 6

- `loadStandaloneBody` and `loadSlipPlayer` in `internal/web/player.go` already delegated to `research.Service.LoadPlayerLines` in `internal/research/player_lines.go`, so the `LoadWeek` migration lives in `LoadPlayerLines` and `web.NewWithDeps` shares `deps.Board` with `deps.Research` via `WithBoard`.

## Open issues

### Task 6

- None.

## Next-phase notes

### Task 5

Task 6 can migrate `loadStandaloneBody` and `loadSlipPlayer` in `internal/web/player.go` (note: check whether `player.go` delegates to `internal/research/player_lines.go`) and `pickSuggest` / `researchSuggest` in `internal/web/suggest.go` to `Loader.LoadWeek`.

### Task 6

- All tasks in Phase 3 are complete. `internal/web/research.go` still constructs `research.New(...)` without `.WithBoard(h.deps.Board)` in its nil-fallback helper, which only matters when tests construct `researchHandlers` directly with a nil `deps.Research`.

## Files touched

- `internal/research/bet.go`
- `internal/research/player_lines.go`
- `internal/research/service.go`
- `internal/web/games.go`
- `internal/web/player.go`
- `internal/web/research.go`
- `internal/web/routes.go`
- `internal/web/slips_unit_test.go`
- `internal/web/suggest.go`

## Run log

- Mode: 
- Checkpoints: task-5, task-6
- Verify: verify passed: generate 400ms, mod 0s, lint reused, test reused, betterleaks 0s; skipped: gv-fix (no matching files), actionlint (no matching files), shellcheck (no matching files), hadolint (no matching files), weekly-stats-test (no matching files)
- Rounds used: 1 of 3; verify failures: 1
