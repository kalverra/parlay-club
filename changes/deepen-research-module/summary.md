---
slug: deepen-research-module
run: 20261221-213701-deepen-research-module
outcome: done
generated: 2026-12-21T21:55:06Z
---

# Run summary: deepen-research-module

## Outcome

- Status: done
- Branch: deepen-research-module
- Close-out: written
- Close: pending
- Final verdict: agy@gemini-4-neon-medium approved (issues: 0)

## Totals

- Tasks: 6 of 6
- Phases: 3
- Checkpoints: 7
- Duration: 16m33s
- Cost: $—
- Fresh input tokens: 951143
- Cache read tokens: 10413998
- Cache write tokens: 0
- Output tokens: 139325

| Model | Tokens | Cost |
| --- | ---: | ---: |
| gemini-helium-medium | 9218107 | $— |
| gemini-4-neon-medium | 2286359 | $— |

## Where the time went

| Bucket | Time | Share |
| --- | ---: | ---: |
| Worker (split unknown) | 12m54s | 78% |
| Gate checks | 57s | 6% |
| Review | 2m42s | 16% |
| Other | 1s | 0% |

## Phases

### Phase 1: Scaffold internal/research with Game research and Player lines

Tasks:

- [x] Create `internal/research` (`service.go`, `game.go`, `player_lines.go`) with `Service`, `LoadGame`, `LoadPlayerLines`, and `ProbePlayerGame`, wire `Research *research.Service` into `web.Dependencies` in `internal/web/routes.go`, and add unit tests in `internal/research/game_test.go` and `internal/research/player_lines_test.go`.
- [x] Switch `loadGameResearch` in `internal/web/research.go` and `loadStandaloneBody`, `loadSlipPlayer`, and `loadProps` in `internal/web/player.go` to delegate to `research.Service` and map domain structs to template views, keeping all `internal/web/player_test.go` and game-research tests in `internal/web/research_test.go` green.

Phase totals: 2 checkpoints, 4m7s, $—, 2527988 input / 33890 output / 2265854 cache read / 0 cache write tokens

Checkpoints: task-1, task-2 Review fixes: 0 Integration checks: 0

#### Done

### Task 1: Create `internal/research` (`service.go`, `game.go`, `player_lines.go`) with `Service`…

- Created `internal/research/service.go` with `research.Service`, `New(store, now, logger)`, and shared game/team helpers.
- Created `internal/research/game.go` with `LoadGame` and domain types (`GameReport`, `TeamInjuries`, `Injury`, `PropMatch`, `RosterOption`) without `Initials`, URLs, or CSS classes.
- Created `internal/research/player_lines.go` with `LoadPlayerLines` and `ProbePlayerGame` covering standalone and slip-scoped player line loading, dual-book scoring, and board signals.
- Wired `Research *research.Service` into `web.Dependencies` and default initialization in `internal/web/routes.go`.
- Added unit tests in `internal/research/game_test.go` and `internal/research/player_lines_test.go`.

### Task 2: Switch `loadGameResearch` in `internal/web/research.go` and `loadStandaloneBody`…

- Added `researchService()` helpers on `researchHandlers` (`internal/web/research.go`) and `playerHandlers` (`internal/web/player.go`) using `h.deps.Research` with a fallback to `research.New(h.deps.Store, h.deps.Now, h.deps.Logger)`.
- Switched `loadGameResearch` in `internal/web/research.go` to delegate to `research.Service.LoadGame` and added `gameResearchViewFromReport` to map `research.GameReport` to `GameResearchView` (computing `Initials` for injuries and matched prop players in `web`).
- Removed the now-unused `buildInjuryViews`, `gameTeamName`, and `gameTeamLogo` helpers from `internal/web/research.go`.
- Switched `loadStandaloneBody`, `loadSlipPlayer`, and `loadProps` in `internal/web/player.go` to delegate to `research.Service.LoadPlayerLines` and `research.Service.ProbePlayerGame`, reusing `report.AllGames` and `report.Rows` when building `PickDockView`.
- Removed the now-unused `boardSignalsForPlayer` helper and unused imports (`analyzer`, `slips`, `time`) from `internal/web/player.go`.

### Phase 2: Extract Player research, NFLverse fallback, and L5 chart context

Tasks:

- [x] Move player research assembly (`LoadPlayer`, NFLverse game-log fallback, market/line resolution using the unified market catalog, matchup context, usage tiles, and opponent-defense signals) and historical L5 game/weather/line matching (`BarChart`, `loadPlayerChartContext`, `loadOppDefenseChartContext`, `resolvePlayerGameLine`) into `internal/research/player.go` and `internal/research/charts.go`.
- [x] Update `loadPlayerResearch` in `internal/web/research.go` to call `research.Service.LoadPlayer` and map `research.PlayerReport` to `PlayerResearchView` (attaching market tab URLs and rank badge CSS classes), and migrate the player research, NFLverse fallback, usage-tile, and L5 chart tests from `internal/web/research_unit_test.go` into `internal/research/player_test.go` and `internal/research/charts_test.go`.

Phase totals: 2 checkpoints, 3m53s, $—, 2149086 input / 37137 output / 1954971 cache read / 0 cache write tokens

Checkpoints: task-3, task-4 Review fixes: 0 Integration checks: 0

#### Done

### Task 3: Move player research assembly (`LoadPlayer`, NFLverse game-log fallback, market/line…

- Added `internal/research/player.go` with `Service.LoadPlayer`, `PlayerRequest`, `PlayerReport`, `MatchupContext`, `UsageTile`, and `MarketOption`.
- Moved NFLverse weekly game-log fallback, active market/line resolution, matchup context, usage tiles, and opponent-defense signal loading into `internal/research/player.go`.
- Derived `positionPrimaryMarkets`, `defaultResearchMarket`, `nflverseSupportedMarkets`, and `buildMarketOptions` from `internal/market` (`PlayerPropIDs`, `CategoryOf`, `BoxStats`, `PlayerStat`) with no duplicated market slices.
- Added `internal/research/charts.go` with semantic `BarChart`, `HitBar`, `DefRank`, `BarOutcome`, and `RankTier` types, plus `buildPlayerChart`, `buildOppDefenseChart`, `loadPlayerChartContext`, `loadOppDefenseChartContext`, and `resolvePlayerGameLine`.
- Verified `internal/research` passes `go test` and `golangci-lint` with zero issues and imports neither `net/http` nor `internal/refresh`.

### Task 4: Update `loadPlayerResearch` in `internal/web/research.go` to call…

- Updated `loadPlayerResearch` in `internal/web/research.go` to delegate domain loading to `research.Service.LoadPlayer` and map `research.PlayerReport` into `PlayerResearchView` (attaching `/research/players/{id}?market=` hrefs, `Initials`, formatted numbers, `"Line "` prefixes, and rank/bar CSS classes).
- Removed the duplicated player-research, NFLverse game-log, market/line resolution, matchup, usage-tile, and L5 chart helpers (and the now-unused `encoding/json`, `unicode/utf8`, `espn`, and `market` imports) from `internal/web/research.go`.
- Migrated `TestLoadPlayerDetails`, `TestNFLverseGameLogIncludesRushRecYds`, and `TestBuildUsageTilesByPosition` into `internal/research/player_test.go`, and migrated `TestLastFiveChartWeatherAndHistoricalLines` into `internal/research/charts_test.go`.
- Moved `abbreviatePlayerName` into `internal/web/pick.go` where game-card insights still use it, and migrated `TestExpandedMarketsResearchNFLverseAndOptions` from `internal/web/market_wiring_unit_test.go` into `internal/research/player_test.go`.
- Verified `go test ./internal/research/... ./internal/web/...` and `golangci-lint run ./internal/research/... ./internal/web/...` pass with zero issues.

### Phase 3: Extract Bet context, multi-book pricing, and thesis/driver synthesis

Tasks:

- [x] Move bet context resolution, multi-book pricing/de-vigging, team bet context, prop bar geometry, and deterministic thesis/driver synthesis (including Signal vs. noise, role/usage, out teammates, weather, injury, L5 median, and matchup rank) into `internal/research/bet.go`, `internal/research/pricing.go`, and `internal/research/story.go`, with unit tests in `internal/research/bet_test.go`, `internal/research/pricing_test.go`, and `internal/research/story_test.go`.
- [x] Update `buildBetResearch` and `buildBetPreview` in `internal/web/research.go` to call `research.Service.LoadBet` and map `research.BetReport` to `BetResearchView` and `BetPreviewView` (keeping URL/href builders, slip preference, and related card links in `internal/web`), migrate the remaining tests out of `internal/web/research_unit_test.go` and remove that file, and verify the full test suite passes.

Phase totals: 3 checkpoints, 8m6s, $—, 6548798 input / 64603 output / 6090126 cache read / 0 cache write tokens

Checkpoints: task-5, task-6, final Review fixes: 0 Integration checks: 0

#### Done

### Task 5: Move bet context resolution, multi-book pricing/de-vigging, team bet context, prop bar…

- Added `internal/research/pricing.go` with `BetPricing`, `BookQuote`, `BuildPricing`, multi-book median/best selection, FanDuel/DraftKings snapshot ordering, exact-line filtering, and two-way de-vig calculation using `internal/market` constants.
- Added `internal/research/story.go` with `BetStory`, `Driver`, `DriverTone`, `PropBar`, `BuildLineStory`, `BuildPropBar`, and deterministic thesis/driver synthesis (L5 median, role & usage, out same-position teammates, Signal vs. noise, injury report with 5-driver no-designation drop cap, matchup rank, game offense/injuries, and weather).
- Added `internal/research/bet.go` with `BetRequest`, `BetReport`, `TeamBetContext`, `TeamEPAContext`, and `Service.LoadBet` (resolving cached game, dual-book primary/alt row, analyzer signals, pricing, player/team context, story, and prop bar without triggering paid syncs).
- Added unit tests in `internal/research/pricing_test.go`, `internal/research/story_test.go`, and `internal/research/bet_test.go`; `go test ./internal/research/...` and `golangci-lint run ./internal/research/...` pass with 0 issues.
- Verified `internal/research` imports neither `net/http` nor `internal/refresh`.

### Task 6: Update `buildBetResearch` and `buildBetPreview` in `internal/web/research.go` to call…

- Updated `buildBetPreview` and `buildBetResearch` in `internal/web/research.go` to call `h.researchService().LoadBet` and map `research.BetReport` into `BetPreviewView` and `BetResearchView` via `mapBetPricingView`, `mapBetBookView`, `mapBetLineStory`, `mapBetPreviewPropBarView`, and `mapTeamBetContextView`.
- Extracted shared `mapTeamInjuriesViews` and reused it in both `mapTeamBetContextView` and `gameResearchViewFromReport`.
- Kept URL/href builders (`DetailHref`, `AddHref`, `BackHref`, `ReturnURL`), slip preference (`preferBetSlip`), and related card links (`relatedBetCards`) in `internal/web/research.go`.
- Removed the migrated domain logic (`resolvedBetContext`, `resolveBetContext`, `buildBetLineStory`, `buildBetPreviewPropBar`, `buildBetPricing`, `buildTeamBetContext`, and their helpers) from `internal/web/research.go` (3,341 lines down to 1,935 lines).
- Deleted `internal/web/research_unit_test.go` after confirming all four remaining tests already live in `internal/research/story_test.go`; verified `go test ./...` and `golangci-lint run ./internal/research/... ./internal/web/...` pass with 0 issues, and that `internal/research` imports neither `net/http` nor `internal/refresh`.

## Final gate

- Rounds used: 1; verify failures: 0
- Final verify: passed
- Open issues: none

## Ship

- Sync: none
- Recipe: ask
