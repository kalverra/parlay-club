## Done

- Replaced `txOddsDirty *atomic.Bool` on `Store` with per-transaction `txOddsInvalidation` (`markOddsWeeksDirty`, `markOddsAllDirty`, and `apply`) in `internal/db/store.go`.
- Updated `oddsCache` in `internal/db/store.go` to track `globalEpoch` and per-week `weekVer` tokens (`oddsCacheToken`), adding `invalidateWeeks` and `invalidateAll` while preserving `Store.OddsVersion()`.
- Updated `upsertOddsBatch` in `internal/db/odds.go` to resolve distinct `game_id`s to `week_id`s via `weekIDsForGames` inside the transaction and call `markOddsWeeksDirty`, falling back to `markOddsAllDirty` when no game rows match.
- Updated `SaveManualPlayerMatch` (`internal/db/players.go`) and `PruneSettledWeeks` (`internal/db/games.go`) to call `markOddsAllDirty`.
- Added `TestOddsCacheWeekScopedInvalidation` in `internal/db/odds_test.go` proving week A `UpsertOdds` leaves week B cached while `SaveManualPlayerMatch` and `PruneSettledWeeks` invalidate all weeks.

## Deviations

None.

## Open issues

None.

## Next-phase notes

- Phase 2 can add `KickGameProps(ctx, gameID)` on `refresh.Service` and update `GET /games/{id}/props` for non-blocking prop syncs.
- `go test -race ./internal/db/...` passed (`10.252s`).
