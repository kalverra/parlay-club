## Done

- Inspected Parlay API `/v1/meta/markets` and confirmed `player_touchdowns_scored` as the multi-TD scored-touchdown market key alongside `player_anytime_td`, adding `player_touchdowns_scored` to `propsMarkets` while keeping The Odds API fallback `EventProps` on the 10-market `eventPropsMarkets` list.
- Added `Prop.IsAlt`, `propMarketAliases` entries (`player_touchdowns_scored`, `player_tds_over`, and fixed 2+/3+ TD aliases), and `anytimeTDLine` + `betterSingleSideProp` deduplication in `internal/ingest/odds/props.go` so 0.5/nil maps to `ANYTIME_TD` (`IsAlt: false`, `Line: nil`) and 1.5/2.5 map to `ANYTIME_TD` (`Side: YES`, `IsAlt: true`).
- Replaced `isStandardPropType` with `isAllowedPropType` to drop DFS `goblin`/`demon`/`discount`/`promo` and non-standard DFS rows (`prizepicks`, `pick6`, `underdog`, `sleeper`, `betr`) while accepting traditional sportsbook `alt`/`alternate`/`milestone` rows, keeping `TEAM_TOTAL` primary-only and emitting numeric player prop alternates with `IsAlt: true`.
- Updated `internal/sandbox/registry.go` (`week9PropMarkets`) so sandbox `/props` replay URLs match `propsMarkets`, and added unit tests in `internal/ingest/odds/props_test.go` covering alt ladders, 2+/3+ TDs, DFS filtering, `TEAM_TOTAL` exclusion, 4+ TD/first-TD/period drops, and `EventProps` market scoping.

## Deviations

- Also updated `week9PropMarkets` in `internal/sandbox/registry.go` to mirror `propsMarkets` so sandbox replay tests match the updated `/props` query string.

## Open issues

None.

## Next-phase notes

- `odds.MergeProps` still keys by `(book, market, team, normPlayer, side)` without line, and `mapPropsToOdds` / `mapPropsToArchivedOdds` do not yet copy `Prop.IsAlt` or include `line_key` in dedupe keys; Task 4 will update those and `docs/reference/data-sources.md`.

## Commit

feat(odds): ingest alt player props and multi-TD markets

Add Parlay API's player_touchdowns_scored key and extend parseProps to preserve traditional sportsbook alternate ladders and 2+/3+ TD thresholds with IsAlt=true while keeping DFS gimmicks, TEAM_TOTAL alts, and The Odds API fallback scoped to primary markets.
