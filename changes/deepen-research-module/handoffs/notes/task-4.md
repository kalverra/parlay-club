## Done

- Updated `loadPlayerResearch` in `internal/web/research.go` to delegate domain loading to `research.Service.LoadPlayer` and map `research.PlayerReport` into `PlayerResearchView` (attaching `/research/players/{id}?market=` hrefs, `Initials`, formatted numbers, `"Line "` prefixes, and rank/bar CSS classes).
- Removed the duplicated player-research, NFLverse game-log, market/line resolution, matchup, usage-tile, and L5 chart helpers (and the now-unused `encoding/json`, `unicode/utf8`, `espn`, and `market` imports) from `internal/web/research.go`.
- Migrated `TestLoadPlayerDetails`, `TestNFLverseGameLogIncludesRushRecYds`, and `TestBuildUsageTilesByPosition` into `internal/research/player_test.go`, and migrated `TestLastFiveChartWeatherAndHistoricalLines` into `internal/research/charts_test.go`.
- Moved `abbreviatePlayerName` into `internal/web/pick.go` where game-card insights still use it, and migrated `TestExpandedMarketsResearchNFLverseAndOptions` from `internal/web/market_wiring_unit_test.go` into `internal/research/player_test.go`.
- Verified `go test ./internal/research/... ./internal/web/...` and `golangci-lint run ./internal/research/... ./internal/web/...` pass with zero issues.

## Deviations

- Moved `abbreviatePlayerName` into `internal/web/pick.go` because `pick.go` still calls it for game-card top-player summaries.
- Also migrated `TestExpandedMarketsResearchNFLverseAndOptions` from `internal/web/market_wiring_unit_test.go` into `internal/research/player_test.go` since it directly tested the moved unexported helpers (`buildNFLverseResearchGameLog`, `positionPrimaryMarkets`, `defaultResearchMarket`, `buildMarketOptions`).
- Omitted the template-rendering assertion (step 3) from `TestLastFiveChartWeatherAndHistoricalLines` during migration to `internal/research/charts_test.go`, since `internal/research` does not render HTML templates.

## Open issues

None.

## Next-phase notes

Phase 3 can move bet context, multi-book pricing/de-vigging, team bet context, prop bar geometry, and deterministic thesis/driver synthesis into `internal/research/bet.go`, `internal/research/pricing.go`, and `internal/research/story.go`, then migrate the remaining four bet/story tests out of `internal/web/research_unit_test.go` and delete that file.

## Commit

refactor(research): delegate player research to service

Routes player research loading in internal/web/research.go through research.Service.LoadPlayer and maps semantic domain structs to template views. Migrates the player research, NFLverse fallback, usage-tile, and L5 chart unit tests into internal/research.
