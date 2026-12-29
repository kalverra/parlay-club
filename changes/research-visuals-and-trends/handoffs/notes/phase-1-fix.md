## Done

- Removed the `HasHistoricalLines` short-circuit from `refresh.backfillHistoricalLines`; the one-time `historical_lines:backfill` sync_state marker plus per-game skip now allow the archive backfill to recover older settled weeks even after the current prune snapshots new rows.
- Deleted the now-unused `Store.HasHistoricalLines` query.
- Extended the refresh backfill test to snapshot a newly settled game in the same pass and still assert an older archived settled game is backfilled.
- Preserved the prior fixes: player-ID-first historical lookup, storage-only `internal/db`, oddsync archive parsing, and lazy backfill wiring.

## Deviations

- None.

## Open issues

- None.

## Next-phase notes

- Clearing the `historical_lines:backfill` sync_state row forces a one-time archive rescan; the backfill skips games that already have rows.
- Web views and templates still need `LinePct`, `BeatOwnLine`, `OwnLineHits`, and `OwnLineTotal` wiring in Phase 3.

## Commit

fix(refresh): backfill older historical lines

A snapshot row written during the current prune pass was blocking archive recovery for every older settled week that lost its raw odds before historical lines existed. Removing the whole-table short-circuit lets the marked one-time scan recover those missing games while staying idempotent.
