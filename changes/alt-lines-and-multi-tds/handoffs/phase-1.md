# Phase 1: Phase 1: Storage schema, exact-line identity, and sync/export/vote guards

## Done

### Task 1: Add migration `internal/db/migrations/0038_alt_lines.sql` rebuilding `odds` with…

- Added migration `internal/db/migrations/0038_alt_lines.sql` rebuilding `odds` with `line_key TEXT NOT NULL DEFAULT ''` in the primary key and `is_alt INTEGER NOT NULL DEFAULT 0` (backfilling existing rows with canonical `line_key` and `is_alt = 0`), and adding `is_alt INTEGER NOT NULL DEFAULT 0` to `legs`.
- Updated `internal/db/odds.go` with `Odds.IsAlt`, `FormatLineKey`, `TDTarget`, `ANYTIME_TD` 2+/3+ selection formatting in `FormatSelection`/`BuildLegSelection`, `is_alt`-aware `UpsertOdds` and `scanOdds`, and `is_alt ASC, fetched_at DESC` ordering in `LatestPropForPlayerMarket`.
- Updated `internal/db/legs.go` with `Leg.IsAlt` across `legColumns`, `CreateLeg`, `UpdateLeg`, `PendingLegsOnFinalGames`, and `scanLeg`.
- Updated `internal/db/canonical_backfill.go` to key `odds` backfill deduplication on `line_key` when present (while staying compatible with pre-v38 migration 0013).
- Added v37→v38 migration and store tests in `migrate_test.go`, `legs_test.go`, and `odds_test.go`, updated `TestStoreUpsertOddsLinkPreservation` and `TestUpsertOddsStoresAndRefreshesLinksWithPrices` for `line_key` PK semantics, and updated `docs/reference/schema.md`.

### Task 2: Split primary vs. alternate matching in `db.MatchBookOdds` (primary legs prefer exact…

- Updated `db.MatchBookOdds` in `internal/db/odds.go` so `leg.IsAlt` legs match strictly on exact line across all book rows with no fallback, while primary legs ignore `row.IsAlt` rows, prefer exact line, and fall back only to primary rows.
- Guarded `syncSlipLegLines` (`internal/refresh/leg_lines.go`) and `legNeedsExportEnrich` (`internal/refresh/refresh.go`) to skip `leg.IsAlt` legs.
- Updated `pickChanged` (`internal/slips/rules.go`) to clear votes when `is_alt` changes or when either leg has `is_alt` and the line changes.
- Added unit tests in `internal/db/odds_test.go`, `internal/refresh/leg_lines_test.go`, `internal/refresh/pick_test.go`, `internal/slips/votes_test.go`, and `internal/export/export_test.go` covering exact-line matching, manual `no line` export fallback when an alt rung disappears, sync/enrich skipping, and vote clearing.

## Deviations

### Task 1

- `UpsertOdds` now keys conflicts on `(game_id, book, market_type, team, player_name, side, line_key)`, so moving to a new line inserts a new `line_key` row without inheriting `event_sid` from the prior line; updated `TestStoreUpsertOddsLinkPreservation` and `TestUpsertOddsStoresAndRefreshesLinksWithPrices` accordingly.
- `backfillOdds` checks `pragma_table_info('odds')` for `line_key` before selecting it so migration `0013_canonical_players.sql` continues to work on fresh databases before `0038_alt_lines.sql` runs.

## Open issues

None.

## Next-phase notes

### Task 1

- `db.MatchBookOdds` still falls back across lines and ignores `leg.IsAlt`; Task 2 will split primary vs. alt matching and add the `syncSlipLegLines`, `legNeedsExportEnrich`, and `pickChanged` guards.

### Task 2

- Phase 2 can now ingest `IsAlt` props and 2+/3+ TDs safely knowing unplaced-line sync, paid The Odds API export enrichment, primary-leg fallback matching, and vote preservation will respect `is_alt` boundaries.

## Files touched

- `docs/reference/schema.md`
- `internal/db/canonical_backfill.go`
- `internal/db/legs.go`
- `internal/db/legs_test.go`
- `internal/db/migrate_internal_test.go`
- `internal/db/migrate_test.go`
- `internal/db/migrations/0038_alt_lines.sql`
- `internal/db/odds.go`
- `internal/db/odds_test.go`
- `internal/db/sync_test.go`
- `internal/export/export_test.go`
- `internal/refresh/leg_lines.go`
- `internal/refresh/leg_lines_test.go`
- `internal/refresh/pick_test.go`
- `internal/refresh/refresh.go`
- `internal/slips/rules.go`
- `internal/slips/votes_test.go`

## Run log

- Mode: 
- Checkpoints: task-1, task-2
- Verify: verify passed: generate 400ms, mod 0s, lint reused, changed: internal/export/export_test.go, test reused, betterleaks 0s; skipped: gv-fix (no matching files), actionlint (no matching files), shellcheck (no matching files), hadolint (no matching files), weekly-stats-test (no matching files)
- Rounds used: 1 of 3; verify failures: 1
