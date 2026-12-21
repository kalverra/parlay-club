## Done

- Added `internal/research/player.go` with `Service.LoadPlayer`, `PlayerRequest`, `PlayerReport`, `MatchupContext`, `UsageTile`, and `MarketOption`.
- Moved NFLverse weekly game-log fallback, active market/line resolution, matchup context, usage tiles, and opponent-defense signal loading into `internal/research/player.go`.
- Derived `positionPrimaryMarkets`, `defaultResearchMarket`, `nflverseSupportedMarkets`, and `buildMarketOptions` from `internal/market` (`PlayerPropIDs`, `CategoryOf`, `BoxStats`, `PlayerStat`) with no duplicated market slices.
- Added `internal/research/charts.go` with semantic `BarChart`, `HitBar`, `DefRank`, `BarOutcome`, and `RankTier` types, plus `buildPlayerChart`, `buildOppDefenseChart`, `loadPlayerChartContext`, `loadOppDefenseChartContext`, and `resolvePlayerGameLine`.
- Verified `internal/research` passes `go test` and `golangci-lint` with zero issues and imports neither `net/http` nor `internal/refresh`.

## Deviations

None.

## Open issues

None.

## Next-phase notes

Task 4 can switch `loadPlayerResearch` in `internal/web/research.go` to call `h.researchService().LoadPlayer` and map `research.PlayerReport` to `PlayerResearchView` (attaching `/research/players/{id}?market=` hrefs, `Initials`, formatted numbers, and CSS classes), and migrate the player research, NFLverse fallback, usage-tile, and L5 chart tests from `internal/web/research_unit_test.go` into `internal/research/player_test.go` and `internal/research/charts_test.go`.
