# Phase 1: Phase 1: Preserve historical closing lines on settled-week prune

## Done

### Task 1: Add migration `0048_historical_lines.sql` (next sequence) creating `historical_lines`…

- Added `0048_historical_lines.sql` with the compact `historical_lines` table and `idx_historical_lines_game_market` index.
- `Store.PruneSettledWeeks` now snapshots primary (`is_alt = 0`, non-null `line`) closing lines into `historical_lines` before deleting raw settled `odds`, keeping the newest quote per book/side, DK/FD lines, consensus line (DK/FD average or book median), `captured_at`, and best-effort `player_id`.
- Added `HistoricalLinesForGamesMarket`, `HistoricalLine.PreferredLine(homeBook)`, and best-effort idempotent `BackfillHistoricalLinesFromArchive` in `internal/db/historical_lines.go`.
- Added store tests covering prune snapshotting, alt/null-line exclusion, DK/FD/median consensus, player ID matching, idempotent re-prune, archive line/prop backfill, pre-kickoff filtering, and unsettled-week exclusion.
- Updated `docs/reference/schema.md` to version 48 and documented the table, migration, and prune/backfill conventions.

### Task 2: Update `internal/research/charts.go` to fall back to `HistoricalLinesForGamesMarket`…

- Chart game-line lookup now prefers raw `odds` and falls back to `HistoricalLinesForGamesMarket` for settled games, honoring the viewer's home book via `PreferredLine` in both player and opponent-defense charts.
- Historical line matching allows backfilled rows with an empty team, prefers an exact team match when present, and matches by normalized player name and aliases.
- `HitBar` gains `LinePct` and `BeatOwnLine` (`Value > *Line`), and `buildBarChart` scales per-bar ticks on the same Y-axis as bar heights, including bar lines in the max value.
- `PlayerReport` gains `OwnLineHits` and `OwnLineTotal`, counted across chart bars that have a historical/current game line.
- Added tests covering mixed pruned/unpruned games, DK/FD/consensus line selection, missing-line bars, and zero own-line totals when no bar lines exist.

### Phase review fix

- Removed the `HasHistoricalLines` short-circuit from `refresh.backfillHistoricalLines`; the one-time `historical_lines:backfill` sync_state marker plus per-game skip now allow the archive backfill to recover older settled weeks even after the current prune snapshots new rows.
- Deleted the now-unused `Store.HasHistoricalLines` query.
- Extended the refresh backfill test to snapshot a newly settled game in the same pass and still assert an older archived settled game is backfilled.
- Preserved the prior fixes: player-ID-first historical lookup, storage-only `internal/db`, oddsync archive parsing, and lazy backfill wiring.

## Deviations

### Task 1

- Raised the `schema.md` front-matter line budget from 750 to 800 because the required migration, DDL, and convention additions pushed the reference past its previous cap; docs lint now passes.
- The archive backfill skips games that already have any `historical_lines` rows and treats settled weeks as all-`FINAL` weeks before `LatestWeek`, which is slightly narrower than "when historical_lines is empty" but safe and idempotent. It is not yet wired to a lazy/migration/CLI trigger.
- Stabilized the pre-existing flaky `TestSnapshotCacheCombinedReplayAndEvaluateDeadline` in `internal/eval/cache_test.go` by waiting for `rctx.Done()` before the fake loader returns, so the full-short test gate reliably sees the expired deadline under parallel load.

### Phase review fix

- None.

## Open issues

### Task 1

- `BackfillHistoricalLinesFromArchive` is implemented and tested but has no caller yet; a later task or web/page-load hook should invoke it lazily when historical lines are absent.
- Archived prop backfill cannot always resolve player team from the archive body alone, so backfilled player-prop rows may carry `team = ''`; chart lookup should match on normalized player name when team is empty.

### Task 2

- `internal/web` views and templates do not yet map or render `LinePct`, `BeatOwnLine`, `OwnLineHits`, or `OwnLineTotal`; Phase 3 must add them to the view structs and templates.
- `BackfillHistoricalLinesFromArchive` still has no lazy/page-load caller (inherited from Task 1).
- Historical line matching relies on normalized player name plus team when present; a historical odds name with no matching alias in `player_matches` will not resolve.

### Phase review fix

- None.

## Next-phase notes

### Task 1

- `HistoricalLinesForGamesMarket(ctx, gameIDs, market)` returns `[]db.HistoricalLine` ordered by game, market, team, player. Use `PreferredLine(homeBook)` to choose `dk_line`/`fd_line` with consensus fallback. The table intentionally has no `side` column per the design.
- `PruneSettledWeeks` change tracking still reflects deleted odds, cleared injuries, and deleted drafts only; snapshot rows do not alter the returned `changed` flag.

### Task 2

- Use `HitBar.LinePct` for each bar's historical line tick and `BarChart.LinePct` for this week's comparison line; per-bar lines participate in the chart's shared max scale.
- `OwnLineHits`/`OwnLineTotal` currently cover the bars in `PlayerChart` (L5 today). If the `Window` task changes chart bar count, keep or adjust those counts to match the rendered bars.
- `resolveChartPlayerGameLine` and `resolveHistoricalPlayerGameLine` live in `internal/research/charts.go` and are reusable from any future chart line lookup.

### Phase review fix

- Clearing the `historical_lines:backfill` sync_state row forces a one-time archive rescan; the backfill skips games that already have rows.
- Web views and templates still need `LinePct`, `BeatOwnLine`, `OwnLineHits`, and `OwnLineTotal` wiring in Phase 3.

## Files touched

- `docs/llms.txt`
- `docs/reference/schema.md`
- `internal/db/games.go`
- `internal/db/historical_lines.go`
- `internal/db/historical_lines_test.go`
- `internal/db/migrate_internal_test.go`
- `internal/db/migrate_test.go`
- `internal/db/migrations/0048_historical_lines.sql`
- `internal/oddsync/backfill.go`
- `internal/oddsync/backfill_test.go`
- `internal/oddsync/provider.go`
- `internal/refresh/prune.go`
- `internal/refresh/prune_test.go`
- `internal/research/charts.go`
- `internal/research/charts_test.go`
- `internal/research/player.go`
- `internal/research/player_test.go`

## Run log

- Mode: 
- Checkpoints: task-1, task-2, phase-1-review-2, phase-1-review-3
- Verify: verify passed: gv-fix reused, generate 400ms, mod 0s, lint reused, test reused, betterleaks 0s; skipped: actionlint (no matching files), shellcheck (no matching files), hadolint (no matching files), weekly-stats-test (no matching files)
- Rounds used: 3 of 3; verify failures: 1
