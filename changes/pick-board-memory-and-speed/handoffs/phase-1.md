# Phase 1: Phase 1: Bound container memory and prune stale odds

## Done

### Task 1: Set `GOMEMLIMIT=700MiB` in `Dockerfile`, remove the `slices.Clone` allocation in…

- Set `GOMEMLIMIT=700MiB` in `Dockerfile` `ENV` block alongside `APP_ENV`, `DB_PATH`, and `PORT`.
- Audited all non-test `Store.OddsForWeek` callers (`internal/oddsync/enrich.go`, `internal/board/loader.go`, `internal/analyzer/signals.go`, `internal/refresh/leg_lines.go`, `internal/refresh/live_snapshots.go`, `internal/web/live.go`, `internal/web/slips.go`, `internal/web/pickem.go`, and `internal/web/home.go`) and confirmed all treat the returned slice as read-only.
- Removed `slices.Clone` from `oddsCache.get` in `internal/db/store.go` (keeping `slices.Clone` on `oddsCache.set`) and documented the read-only contract on `Store.OddsForWeek` in `internal/db/odds.go`.
- Added `TestOddsForWeekCacheZeroCopyAndReadOnlyContract` and extended `TestOddsForWeekCacheConcurrent` in `internal/db/odds_test.go` to cover zero-copy backing-array reuse and concurrent reads against week-scoped (`UpsertOdds`) and global (`SaveManualPlayerMatch`) invalidations.

### Task 2: Add `Store.PruneSupersededOdds` (`internal/db/odds.go`), wire full-bucket lines and…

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

### Task 1

- `Store.OddsForWeek` now returns a shared backing slice on cache hits; keep future callers read-only.

### Task 2

Superseded odds rows are now pruned both on migration and on every full-bucket lines or props sync; partial-market enrichments merge existing rows before upsert and intentionally skip pruning.

## Files touched

- `Dockerfile`
- `internal/db/migrate_internal_test.go`
- `internal/db/migrate_test.go`
- `internal/db/migrations/0044_prune_stale_odds.sql`
- `internal/db/odds.go`
- `internal/db/odds_test.go`
- `internal/db/store.go`
- `internal/oddsync/coordinator.go`
- `internal/oddsync/coordinator_test.go`

## Run log

- Mode: 
- Checkpoints: task-1, task-2
- Verify: verify passed: generate 400ms, mod 0s, lint changed: internal/db/odds_test.go, test 8.3s, betterleaks 0s; skipped: gv-fix (no matching files), actionlint (no matching files), shellcheck (no matching files), hadolint (no matching files), weekly-stats-test (no matching files)
- Rounds used: 1 of 3; verify failures: 1
