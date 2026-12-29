## Done

- Historical chart lookup now receives the athlete ID, returns the first row matching `HistoricalLine.PlayerID`, and skips rows bound to another known athlete ID before falling back to name/team matching. `PreferredLine` now returns just `float64`.
- Moved archive payload parsing, event/team matching, and backfill orchestration out of `internal/db` into `internal/oddsync/backfill.go`; the storage layer now exposes `UpsertHistoricalLines`, `HistoricalLineGameIDs`, `SettledGamesBeforeWeek`, and `HasHistoricalLines`.
- Wired the archive backfill into the refresh prune/page-load path so it runs once lazily when no historical lines exist, guarded by a `historical_lines:backfill` sync_state marker.
- Added tests for player-ID matching over mismatched names/teams, opponent-defense historical-line fallback, and refresh-triggered archive backfill; moved the archive backfill test to `internal/oddsync`.
- Reverted the unrelated `internal/eval/cache_test.go` stabilization from this feature diff.

## Deviations

- The lazy backfill trigger records a `historical_lines:backfill` sync_state marker after its first attempt so page loads never rescan the archive when no historical rows can be recovered.

## Open issues

- None.

## Next-phase notes

- `resolveChartPlayerGameLine` now takes an athlete ID; pass it for any future chart lookup that has a roster athlete available.
- Clearing the `historical_lines:backfill` sync_state row forces a one-time archive rescan when historical lines are absent.
- Web views and templates still need `LinePct`, `BeatOwnLine`, `OwnLineHits`, and `OwnLineTotal` wiring in Phase 3.

## Commit

fix(research): close phase 1 review gaps

Reviewers found historical lines missed stored player IDs, archive parsing leaked into the storage layer, and the backfill had no production caller. Matching by player ID first, moving archive orchestration into oddsync, and triggering the backfill lazily from refresh fixes those gaps without retaining raw odds rows.
