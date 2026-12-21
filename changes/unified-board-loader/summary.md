---
slug: unified-board-loader
run: 20261221-230704-unified-board-loader
outcome: done
generated: 2026-12-21T23:23:43Z
---

# Run summary: unified-board-loader

## Outcome

- Status: done
- Branch: unified-board-loader
- Close-out: written
- Close: pending
- Final verdict: agy@gemini-4-neon-medium approved (issues: 0)

## Totals

- Tasks: 6 of 6
- Phases: 3
- Checkpoints: 7
- Duration: 15m12s
- Cost: $—
- Fresh input tokens: 786581
- Cache read tokens: 8506013
- Cache write tokens: 0
- Output tokens: 103960

| Model | Tokens | Cost |
| --- | ---: | ---: |
| gemini-helium-medium | 7852179 | $— |
| gemini-4-neon-medium | 1544375 | $— |

## Where the time went

| Bucket | Time | Share |
| --- | ---: | ---: |
| Worker (split unknown) | 11m42s | 77% |
| Gate checks | 1m13s | 8% |
| Review | 2m16s | 15% |
| Other | 1s | 0% |

## Phases

### Phase 1: Add `board.Loader` and unified `board.Suggestions`

Tasks:

- [x] Implement `board.Loader` (`NewLoader`, `LoadWeek`, `LoadGame`, `CacheStats`) in `internal/board/loader.go` with `OddsVersion`-keyed week caching `(weekID, homeBook, includeAlts)`, viewer-independent row isolation, scoped single-game queries (`GameByID`, `OddsForGame`, two-team `RosterForTeams`), and cross-game `SignalGames` + `SlipLegs` signal loading, plus unit and `-race` tests in `internal/board/loader_test.go`.
- [x] Implement `board.Suggestions` and `SuggestionOptions` in `internal/board/suggestions.go` dispatching between `SelectHighlights` (`TargetLegs == 0`) and `OptimizeParlays` (`TargetLegs > 0`), with unit tests in `internal/board/suggestions_test.go` covering auto highlights, fit-ranked highlights, same-game highlights, and 2–6 leg parlay optimization.

Phase totals: 2 checkpoints, 3m37s, $—, 1711467 input / 22320 output / 1555758 cache read / 0 cache write tokens

Checkpoints: task-1, task-2 Review fixes: 0 Integration checks: 0

#### Done

### Task 1: Implement `board.Loader` (`NewLoader`, `LoadWeek`, `LoadGame`, `CacheStats`) in…

- Added `internal/board/loader.go` implementing `board.Loader` (`NewLoader`, `LoadWeek`, `LoadGame`, `CacheStats`).
- Cached viewer-independent base rows keyed by `(weekID, homeBook, includeAlts)` and invalidated via `Store.OddsVersion()`, with a version recheck before writing so stale concurrent builds never overwrite newer versions.
- Isolated viewers by filtering cached base rows into a fresh slice before calling `OverlayMine` and optional `ScoreRows`.
- Added `LoadGame` with scoped `GameByID` (skipped when `req.Game != nil`), `OddsForGame`, and two-team `RosterForTeams` reads, bypassing the week cache and forwarding `SignalGames` + `SlipLegs` player IDs to `analyzer.LoadBoardSignals`.
- Added unit and `-race` tests in `internal/board/loader_test.go` covering cache sharing, invalidation, alt separation, viewer isolation, subset filtering, scoped single-game loading with cross-game signals, and concurrent refresh safety.

### Task 2: Implement `board.Suggestions` and `SuggestionOptions` in…

- Added `board.SuggestionOptions` and `board.Suggestions` in `internal/board/suggestions.go` dispatching to `OptimizeParlays` when `TargetLegs > 0` and to `SelectHighlights` otherwise.
- Added `internal/board/suggestions_test.go` covering auto highlights across risk modes, fit-ranked highlights with `SlipLegs`, same-game highlights, 2–6 leg parlay optimization, and out-of-range `TargetLegs`.

### Phase 2: Wire `board.Loader` into `internal/web` and migrate Pick Board and Slip handlers

Tasks:

- [x] Add `Board *board.Loader` to `web.Dependencies` (auto-initialized in `NewWithDeps` when `Store != nil`), remove `pickBoardCache` from `internal/web/slips.go` and `internal/web/pick.go`, and migrate `pickPageData`, `pickSlateData`, `pickResults`, `pickDockData`, `pickDetailData`, `pickPairRow`, and `gameHighlightsView` to `Loader.LoadWeek`, `Loader.LoadGame`, and `board.Suggestions`, updating the cache hit/miss/invalidation tests in `internal/web/slips_unit_test.go`.
- [x] Migrate `slipBoardRows`, `slipSplitLinesForLegs`, and `slipHighlights` in `internal/web/slips.go` to `Loader.LoadWeek` and `board.Suggestions`, adding a test in `internal/web/slips_unit_test.go` confirming Slip views reuse the week board cached by Pick Board without extra `OddsForWeek` reads.

Phase totals: 2 checkpoints, 3m44s, $—, 2424955 input / 32327 output / 2209917 cache read / 0 cache write tokens

Checkpoints: task-3, task-4 Review fixes: 0 Integration checks: 0

#### Done

### Task 3: Add `Board *board.Loader` to `web.Dependencies` (auto-initialized in `NewWithDeps` when…

- Added `Board *board.Loader` to `web.Dependencies` in `internal/web/routes.go` and auto-initialized it in `NewWithDeps` when `Store != nil`.
- Removed `boardCache pickBoardCache` from `slipHandlers` in `internal/web/slips.go` and deleted `pickBoardCache`, `pickBoardCacheKey`, `pickBoardCacheEntry`, `pickBoardRows`, and `filterBoardRows` (plus unused `sync`/`sync/atomic` imports) from `internal/web/pick.go`.
- Migrated `pickPageData`, `pickSlateData`, and `pickDockData` to `deps.Board.LoadWeek`, `pickDetailData` and `pickPairRow` to `deps.Board.LoadGame` (preserving scoped single-game reads and cross-game `SignalGames`/`SlipLegs` on `pickDetailData`), and `gameHighlightsView` to `board.Suggestions`.
- Wired `Board: board.NewLoader(store)` into `newPartialEquivalenceHandler` and `TestPickBoardCacheReuseInvalidationAndMineOverlay` in `internal/web/slips_unit_test.go`, updating cache hit/miss/invalidation assertions to use `h.deps.Board.CacheStats()`.
- Verified `go test -race -short ./internal/web/...` passes.

### Task 4: Migrate `slipBoardRows`, `slipSplitLinesForLegs`, and `slipHighlights` in…

- Migrated `slipBoardRows` and `slipSplitLinesForLegs` in `internal/web/slips.go` to `h.deps.Board.LoadWeek`, passing `AllGames: allWeekGames` so scoped slip/leg subsets never poison the shared week cache.
- Migrated `slipHighlights` in `internal/web/slips.go` from the `if targetLegs > 0` branch to `board.Suggestions`.
- Updated `TestSlipAndExportWarmOddsCache` in `internal/web/slips_unit_test.go` for the new `allWeekGames` parameter on `slipSplitLinesForLegs` and clarified the comment distinguishing `board.Loader` from `weekOddsByGame`.
- Added `TestSlipViewsReusePickBoardCacheWithoutExtraOddsReads` in `internal/web/slips_unit_test.go` confirming `slipBoardRows` and `slipSplitLinesForLegs` hit the week board warmed by `pickPageData` with zero extra `OddsForWeek` reads even after dropping the `odds` table.
- Initialized `publicDeps.Board = board.NewLoader(publicDeps.Store)` when nil in `NewShareHandler` (`internal/web/share.go`), matching `ReplayCache` and `Record`, fixing the nil-pointer panic in `TestShareHandlerOpenSlip`.
- Verified `good-vibes verify test` passes (`go test -short ./...`).

### Phase 3: Migrate Research, Games, Player, and Suggest handlers

Tasks:

- [x] Migrate `buildExplore` and `loadBetResearch` in `internal/web/research.go` and `props` in `internal/web/games.go` to `Loader.LoadWeek` and `Loader.LoadGame` (preserving zero-time started-game props in `props` and scoped single-game reads in `loadBetResearch`), with handler tests verifying shared cache hits and single-game scoping.
- [x] Migrate `loadStandaloneBody` and `loadSlipPlayer` in `internal/web/player.go` (`IncludeAlts: true`, `WithSignals: true`) and `pickSuggest` / `researchSuggest` in `internal/web/suggest.go` to `Loader.LoadWeek`, removing redundant odds/roster/signal glue and verifying player-line and suggest handler tests pass.

Phase totals: 3 checkpoints, 7m26s, $—, 5022026 input / 46576 output / 4641808 cache read / 0 cache write tokens

Checkpoints: task-5, task-6, final Review fixes: 0 Integration checks: 0

#### Done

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

## Final gate

- Rounds used: 1; verify failures: 0
- Final verify: passed
- Open issues: none

## Ship

- Sync: none
- Recipe: ask
