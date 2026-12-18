## Done

- Added migration `internal/db/migrations/0038_alt_lines.sql` rebuilding `odds` with `line_key TEXT NOT NULL DEFAULT ''` in the primary key and `is_alt INTEGER NOT NULL DEFAULT 0` (backfilling existing rows with canonical `line_key` and `is_alt = 0`), and adding `is_alt INTEGER NOT NULL DEFAULT 0` to `legs`.
- Updated `internal/db/odds.go` with `Odds.IsAlt`, `FormatLineKey`, `TDTarget`, `ANYTIME_TD` 2+/3+ selection formatting in `FormatSelection`/`BuildLegSelection`, `is_alt`-aware `UpsertOdds` and `scanOdds`, and `is_alt ASC, fetched_at DESC` ordering in `LatestPropForPlayerMarket`.
- Updated `internal/db/legs.go` with `Leg.IsAlt` across `legColumns`, `CreateLeg`, `UpdateLeg`, `PendingLegsOnFinalGames`, and `scanLeg`.
- Updated `internal/db/canonical_backfill.go` to key `odds` backfill deduplication on `line_key` when present (while staying compatible with pre-v38 migration 0013).
- Added v37→v38 migration and store tests in `migrate_test.go`, `legs_test.go`, and `odds_test.go`, updated `TestStoreUpsertOddsLinkPreservation` and `TestUpsertOddsStoresAndRefreshesLinksWithPrices` for `line_key` PK semantics, and updated `docs/reference/schema.md`.

## Deviations

- `UpsertOdds` now keys conflicts on `(game_id, book, market_type, team, player_name, side, line_key)`, so moving to a new line inserts a new `line_key` row without inheriting `event_sid` from the prior line; updated `TestStoreUpsertOddsLinkPreservation` and `TestUpsertOddsStoresAndRefreshesLinksWithPrices` accordingly.
- `backfillOdds` checks `pragma_table_info('odds')` for `line_key` before selecting it so migration `0013_canonical_players.sql` continues to work on fresh databases before `0038_alt_lines.sql` runs.

## Open issues

None.

## Next-phase notes

- `db.MatchBookOdds` still falls back across lines and ignores `leg.IsAlt`; Task 2 will split primary vs. alt matching and add the `syncSlipLegLines`, `legNeedsExportEnrich`, and `pickChanged` guards.
