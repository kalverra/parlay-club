# Phase 2: Phase 2: Parlay API alt-ladder and multi-TD ingest, merge, and replay

## Done

### Task 3: Inspect Parlay API's live market metadata/coverage for 2+ and 3+ TD keys, add confirmed…

- Inspected Parlay API `/v1/meta/markets` and confirmed `player_touchdowns_scored` as the multi-TD scored-touchdown market key alongside `player_anytime_td`, adding `player_touchdowns_scored` to `propsMarkets` while keeping The Odds API fallback `EventProps` on the 10-market `eventPropsMarkets` list.
- Added `Prop.IsAlt`, `propMarketAliases` entries (`player_touchdowns_scored`, `player_tds_over`, and fixed 2+/3+ TD aliases), and `anytimeTDLine` + `betterSingleSideProp` deduplication in `internal/ingest/odds/props.go` so 0.5/nil maps to `ANYTIME_TD` (`IsAlt: false`, `Line: nil`) and 1.5/2.5 map to `ANYTIME_TD` (`Side: YES`, `IsAlt: true`).
- Replaced `isStandardPropType` with `isAllowedPropType` to drop DFS `goblin`/`demon`/`discount`/`promo` and non-standard DFS rows (`prizepicks`, `pick6`, `underdog`, `sleeper`, `betr`) while accepting traditional sportsbook `alt`/`alternate`/`milestone` rows, keeping `TEAM_TOTAL` primary-only and emitting numeric player prop alternates with `IsAlt: true`.
- Updated `internal/sandbox/registry.go` (`week9PropMarkets`) so sandbox `/props` replay URLs match `propsMarkets`, and added unit tests in `internal/ingest/odds/props_test.go` covering alt ladders, 2+/3+ TDs, DFS filtering, `TEAM_TOTAL` exclusion, 4+ TD/first-TD/period drops, and `EventProps` market scoping.

### Task 4: Make `odds.MergeProps` line-aware for `IsAlt` rows (while keeping primary rows…

- Updated `odds.MergeProps` (`internal/ingest/odds/props.go`) to partition primary rows (`!IsAlt`, keyed line-agnostically for lock-time link adoption) from alternate rows (`IsAlt`, keyed with `formatPropLineKey(prop.Line)` so distinct alt rungs and 2+/3+ TDs never collide or merge with primary enrichment).
- Updated `oddsKey` and `oddsRowKey` in `internal/refresh/sources.go` with `isAlt` and `lineKey` so `mergeEnrichedOdds` leaves stored `IsAlt` rows intact during lock-time primary enrichment.
- Updated `mapPropsToOdds` (`internal/refresh/research.go`) and `mapPropsToArchivedOdds` (`internal/replay/replay.go`) to propagate `IsAlt: prop.IsAlt` and include `db.FormatLineKey(row.Line)` in their deduplication keys.
- Added unit tests in `internal/ingest/odds/props_test.go`, `internal/refresh/research_test.go`, and `internal/replay/replay_test.go`, and updated `docs/reference/data-sources.md` for alt-line filtering, `player_touchdowns_scored`, and line-partitioned merging.

### Phase review fix

The worker wrote no notes.

## Deviations

### Task 3

- Also updated `week9PropMarkets` in `internal/sandbox/registry.go` to mirror `propsMarkets` so sandbox replay tests match the updated `/props` query string.

### Task 4

Also updated `oddsRowKey` in `internal/refresh/sources.go` because `commitGamePropsEnrich` merges incoming primary enrichment rows against stored `odds` rows via `mergeEnrichedOdds`, which previously keyed without `is_alt` or `line_key`.

## Open issues

None.

## Next-phase notes

### Task 3

- `odds.MergeProps` still keys by `(book, market, team, normPlayer, side)` without line, and `mapPropsToOdds` / `mapPropsToArchivedOdds` do not yet copy `Prop.IsAlt` or include `line_key` in dedupe keys; Task 4 will update those and `docs/reference/data-sources.md`.

### Task 4

Phase 3 can now rely on primary, alternate, and 2+/3+ TD `db.Odds` rows flowing cleanly through ingest, lock-time enrichment, and archive replay into grading, live progress, and analyzer.

## Files touched

- `docs/reference/data-sources.md`
- `internal/ingest/odds/props.go`
- `internal/ingest/odds/props_test.go`
- `internal/refresh/research.go`
- `internal/refresh/research_test.go`
- `internal/refresh/sources.go`
- `internal/replay/replay.go`
- `internal/replay/replay_test.go`
- `internal/sandbox/registry.go`

## Run log

- Mode: 
- Checkpoints: task-3, task-4, phase-2-review-2
- Verify: verify passed: gv-fix 100ms, generate 400ms, mod 0s, lint reused, test reused, betterleaks 0s; skipped: actionlint (no matching files), shellcheck (no matching files), hadolint (no matching files), weekly-stats-test (no matching files)
- Rounds used: 2 of 3; verify failures: 0
