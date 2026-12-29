## Done

- Set `GOMEMLIMIT=700MiB` in `Dockerfile` `ENV` block alongside `APP_ENV`, `DB_PATH`, and `PORT`.
- Audited all non-test `Store.OddsForWeek` callers (`internal/oddsync/enrich.go`, `internal/board/loader.go`, `internal/analyzer/signals.go`, `internal/refresh/leg_lines.go`, `internal/refresh/live_snapshots.go`, `internal/web/live.go`, `internal/web/slips.go`, `internal/web/pickem.go`, and `internal/web/home.go`) and confirmed all treat the returned slice as read-only.
- Removed `slices.Clone` from `oddsCache.get` in `internal/db/store.go` (keeping `slices.Clone` on `oddsCache.set`) and documented the read-only contract on `Store.OddsForWeek` in `internal/db/odds.go`.
- Added `TestOddsForWeekCacheZeroCopyAndReadOnlyContract` and extended `TestOddsForWeekCacheConcurrent` in `internal/db/odds_test.go` to cover zero-copy backing-array reuse and concurrent reads against week-scoped (`UpsertOdds`) and global (`SaveManualPlayerMatch`) invalidations.

## Deviations

None.

## Open issues

None.

## Next-phase notes

- `Store.OddsForWeek` now returns a shared backing slice on cache hits; keep future callers read-only.
