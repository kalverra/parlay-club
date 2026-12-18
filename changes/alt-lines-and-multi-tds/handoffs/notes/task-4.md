## Done

- Updated `odds.MergeProps` (`internal/ingest/odds/props.go`) to partition primary rows (`!IsAlt`, keyed line-agnostically for lock-time link adoption) from alternate rows (`IsAlt`, keyed with `formatPropLineKey(prop.Line)` so distinct alt rungs and 2+/3+ TDs never collide or merge with primary enrichment).
- Updated `oddsKey` and `oddsRowKey` in `internal/refresh/sources.go` with `isAlt` and `lineKey` so `mergeEnrichedOdds` leaves stored `IsAlt` rows intact during lock-time primary enrichment.
- Updated `mapPropsToOdds` (`internal/refresh/research.go`) and `mapPropsToArchivedOdds` (`internal/replay/replay.go`) to propagate `IsAlt: prop.IsAlt` and include `db.FormatLineKey(row.Line)` in their deduplication keys.
- Added unit tests in `internal/ingest/odds/props_test.go`, `internal/refresh/research_test.go`, and `internal/replay/replay_test.go`, and updated `docs/reference/data-sources.md` for alt-line filtering, `player_touchdowns_scored`, and line-partitioned merging.

## Deviations

Also updated `oddsRowKey` in `internal/refresh/sources.go` because `commitGamePropsEnrich` merges incoming primary enrichment rows against stored `odds` rows via `mergeEnrichedOdds`, which previously keyed without `is_alt` or `line_key`.

## Open issues

None.

## Next-phase notes

Phase 3 can now rely on primary, alternate, and 2+/3+ TD `db.Odds` rows flowing cleanly through ingest, lock-time enrichment, and archive replay into grading, live progress, and analyzer.
