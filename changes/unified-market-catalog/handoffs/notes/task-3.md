## Done

- Re-exported `MarketML`, `MarketSpread`, and `MarketTotal` in `internal/ingest/odds/lines.go` from `internal/market`.
- Re-exported all 24 prop `Market*` constants in `internal/ingest/odds/props.go` from `internal/market` (preserving existing exported constant names).
- Replaced `eventPropsMarkets`, `propsMarkets`, `propMarketAliases`, and `apiMarketKeys` in `internal/ingest/odds/props.go` with `market.OddsAPIFallbackKeys()`, `market.ParlayPropsRequestParam()`, `market.ResolvePropAlias`, and `market.OddsAPIKey`.
- Renamed the shadowed `market` loop variable in `parseEventProps` to `mkt`.
- Updated `propsQuery` and `eventPropsQuery` in `internal/ingest/odds/props_test.go` and `week9PropMarkets` in `internal/sandbox/registry.go` to reflect `internal/market`'s `DisplayRank` ordering (same exact 10 fallback keys and 51 Parlay API request keys); `good-vibes verify test` passed.

## Deviations

`market.OddsAPIFallbackKeys()` and `market.ParlayPropsRequestParam()` emit keys in `DisplayRank` order rather than the previous hand-ordered string literals; verified both key sets are identical (10 fallback keys, 51 Parlay request keys) and updated the query-helper assertions in `internal/ingest/odds/props_test.go` and `week9PropMarkets` in `internal/sandbox/registry.go`.

## Open issues

None.

## Next-phase notes

`internal/grader/grader.go` can now adapt `espn.PlayerBoxStats` to `market.BoxStats` and delegate `GradeLeg`, `PlayerMarketStat`, and `AnytimeTDCount` to `internal/market`.

## Commit

refactor(odds): delegate market tables to catalog

Removes duplicated market constants, alias maps, Odds API key mappings, and request market lists from `internal/ingest/odds` in favor of `internal/market`. Preserves the exact 10-market Odds API fallback set, 51-key Parlay API request set, and `TARGETS` exclusion, and keeps sandbox replay query matching in sync.
