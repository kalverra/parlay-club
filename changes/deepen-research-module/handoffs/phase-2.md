# Phase 2: Phase 2: Extract Player research, NFLverse fallback, and L5 chart context

## Done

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

## Deviations

### Task 4

- Moved `abbreviatePlayerName` into `internal/web/pick.go` because `pick.go` still calls it for game-card top-player summaries.
- Also migrated `TestExpandedMarketsResearchNFLverseAndOptions` from `internal/web/market_wiring_unit_test.go` into `internal/research/player_test.go` since it directly tested the moved unexported helpers (`buildNFLverseResearchGameLog`, `positionPrimaryMarkets`, `defaultResearchMarket`, `buildMarketOptions`).
- Omitted the template-rendering assertion (step 3) from `TestLastFiveChartWeatherAndHistoricalLines` during migration to `internal/research/charts_test.go`, since `internal/research` does not render HTML templates.

## Open issues

None.

## Next-phase notes

### Task 3

Task 4 can switch `loadPlayerResearch` in `internal/web/research.go` to call `h.researchService().LoadPlayer` and map `research.PlayerReport` to `PlayerResearchView` (attaching `/research/players/{id}?market=` hrefs, `Initials`, formatted numbers, and CSS classes), and migrate the player research, NFLverse fallback, usage-tile, and L5 chart tests from `internal/web/research_unit_test.go` into `internal/research/player_test.go` and `internal/research/charts_test.go`.

### Task 4

Phase 3 can move bet context, multi-book pricing/de-vigging, team bet context, prop bar geometry, and deterministic thesis/driver synthesis into `internal/research/bet.go`, `internal/research/pricing.go`, and `internal/research/story.go`, then migrate the remaining four bet/story tests out of `internal/web/research_unit_test.go` and delete that file.

## Files touched

- `internal/research/charts.go`
- `internal/research/charts_test.go`
- `internal/research/player.go`
- `internal/research/player_test.go`
- `internal/web/market_wiring_unit_test.go`
- `internal/web/pick.go`
- `internal/web/research.go`
- `internal/web/research_unit_test.go`

## Run log

- Mode: 
- Checkpoints: task-3, task-4
- Verify: verify passed: generate 400ms, mod 0s, lint 4.3s, test 2.7s, betterleaks 0s; skipped: gv-fix (no matching files), actionlint (no matching files), shellcheck (no matching files), hadolint (no matching files), weekly-stats-test (no matching files)
- Rounds used: 1 of 3; verify failures: 0
