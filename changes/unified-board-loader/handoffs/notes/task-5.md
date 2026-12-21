## Done

- Migrated `buildExplore` in `internal/web/research.go` to `h.deps.Board.LoadWeek` (`WithSignals: true`, reusing loaded `games` and `roster`) and removed the dead `loadResearchBoardSignals` helper and unused `time` import.
- Migrated `Service.LoadBet` in `internal/research/bet.go` to `board.NewLoader(s.store).LoadGame` (passing `Game: &game`, `IncludeAlts: req.WantLine != nil`, keeping the single-bet signal load scoped to `rowPlayerIDs([]board.Row{*bet})`).
- Migrated `props` in `internal/web/games.go` to `h.deps.Board.LoadGame` (`Game: &game`, `Now: time.Time{}` to preserve started-game props, keeping `AddDBTiming` and `AddBoardTiming`).
- Added `TestResearchExploreReusesSharedBoardCache`, `TestPropsUsesScopedLoadGameAndKeepsStartedGames`, and `TestResearchBetUsesScopedLoadGame` in `internal/web/slips_unit_test.go`.

## Deviations

`loadBetResearch` no longer exists in `internal/web/research.go`; it was previously moved to `internal/research/bet.go` (`Service.LoadBet`). Migrated `Service.LoadBet` to `board.NewLoader(s.store).LoadGame` instead, leaving `WithSignals: false` so signal loading remains scoped strictly to the matched bet's player ID (and skipped when `bet == nil`).

## Open issues

None.

## Next-phase notes

Task 6 can migrate `loadStandaloneBody` and `loadSlipPlayer` in `internal/web/player.go` (note: check whether `player.go` delegates to `internal/research/player_lines.go`) and `pickSuggest` / `researchSuggest` in `internal/web/suggest.go` to `Loader.LoadWeek`.
