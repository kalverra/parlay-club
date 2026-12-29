## Done

- Added `Store.PruneSupersededOdds` (`internal/db/odds.go`) using the exact `market.IsProp` / `player_name != ''` bucket boundary as `db.CurrentOdds`, deleting rows strictly older than `keepFetchedAt` and invalidating the affected week's odds cache.
- Wired `oddsync.Coordinator.writeOdds` and `writeOddsProps` (`internal/oddsync/coordinator.go`) to prune superseded rows per touched `(game_id, is_prop)` bucket after full-bucket lines and game-props syncs while leaving partial-market enrichments (`EnrichWeekLines`, `EnrichGameProps`) untouched.
- Added migration `internal/db/migrations/0044_prune_stale_odds.sql` to delete existing superseded odds rows per `(game_id, is_prop)` bucket using a single-pass temp table.
- Bumped `latestSchemaVersion` to 44 in `internal/db/migrate_test.go` and `internal/db/migrate_internal_test.go`.
- Added `TestPruneSupersededOdds` (`internal/db/odds_test.go`), `TestMigration0044PruneStaleOdds` (`internal/db/migrate_test.go`), and `TestFullSyncPrunesSupersededOddsAndEnrichDoesNot` (`internal/oddsync/coordinator_test.go`).

## Deviations

None.

## Open issues

None.

## Next-phase notes

Superseded odds rows are now pruned both on migration and on every full-bucket lines or props sync; partial-market enrichments merge existing rows before upsert and intentionally skip pruning.
