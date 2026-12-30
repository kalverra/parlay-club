# Phase 1 fix: Schema, pre-game odds history, and placement snapshot storage

## Done

- Dropped `line_key` from the `recordOddsHistory` dedup lookup and its lookup index, so it compares line and price against the newest snapshot for the selection and records a line that reverts to an earlier number.
- Skipped incoming rows with `Price == 0` so a missing quote never becomes a permanent opening snapshot.
- Added tests for line reversion, zero-price skipping, and placement snapshot upsert/delete rollback inside an outer `store.Tx`.
- Listed `odds_history` and `leg_placement_snapshots` in the sandbox replay reset table list and updated the schema doc for the lookup index and zero-price rule.

## Deviations

- None.

## Open issues

- None.

## Next-phase notes

- `idx_odds_history_lookup` is now `(game_id, book, market_type, team, player_name, side, id)`; the newest snapshot per selection is ordered by `id DESC`.
- Placement snapshot writes in `TestPlacementSnapshotWritesReuseOuterTransaction` prove both upsert and delete join an outer transaction and roll back with it.

## Commit

fix(db): correct odds history dedup and guards

History must compare against the newest quote for a selection so reverting lines are recorded, and zero-price writes must never lock in a fake opening. Placement writes now have a rollback test proving they reuse an outer transaction.
