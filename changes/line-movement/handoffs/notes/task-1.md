# Task 1: Schema, pre-game odds history, and placement snapshot storage

## Done

- Added `0052_line_movement.sql` creating `odds_history` and `leg_placement_snapshots` with their indexes.
- Wired deduplicated pre-kickoff primary (`is_alt = 0`) snapshot recording into `Store.UpsertOdds` inside the existing write transaction, with no extra API calls, and pruned settled-week `odds_history` in `Store.PruneSettledWeeks`.
- Added `Store.OddsHistoryForGame`, `Store.FirstSeenOddsForWeek`, and placement snapshot CRUD (`UpsertLegPlacementSnapshots`, `LegPlacementSnapshotsForSlipUser`, `DeleteLegPlacementSnapshots`, `DeleteLegPlacementSnapshotsForSlip`).
- Updated sandbox reset, prodclone rewind/unsynced-slate cleanup, `docs/reference/schema.md`, and `docs/concepts/data-refresh.md`.
- Added store, first-seen query, placement CRUD, prune, sandbox reset, and prodclone rewind tests.

## Deviations

- `recordOddsHistory` skips incoming rows with a zero `FetchedAt` so tests or malformed writes cannot stamp year-1 snapshots into history.
- Added `OddsHistoryForGame` as a small read helper for tests and future movement debugging; not named in the design.

## Open issues

- `Store.PruneSettledWeeks` prunes `odds_history` but leaves `leg_placement_snapshots` on non-draft settled slips; only `DRAFT` slips and deleted legs/slips cascade them. This matches the design's bounded-history goal while keeping placed-ticket snapshots for graded slips.

## Next-phase notes

- `FirstSeenOddsForWeek(ctx, weekID)` returns `[]db.Odds` ordered by game/book/market/team/player/side, one earliest snapshot per `(game_id, book, market_type, team, player_name, side)` ignoring `line_key`; `FetchedAt` carries `recorded_at` and `Line`/`Price` are the opening quote.
- `OddsHistoryPoint` and `OddsHistoryForGame(ctx, gameID)` expose per-key history including `LineKey` and `RecordedAt`.
- Placement snapshot writes take `(slipID, userID, []LegPlacementSnapshot)` and reuse an outer `db.Store.Tx` transaction, so `slips.Service.SetPlaced`/`SetWager` can call them inside their existing write transaction. Reads return `map[legID]LegPlacementSnapshot` for one member only; viewer `0` must skip loading them.
- Rewind cleans `odds_history` by `recorded_at` and dropped games, and cleans `leg_placement_snapshots` by `placed_at`, dropped games/legs, and dropped weeks/slips.

## Commit

feat(db): add line movement storage tables

Store deduplicated pre-kickoff primary odds snapshots and per-member placement quotes so later phases can compare lines with zero extra API calls. Prune, sandbox reset, and prodclone rewind keep the new tables bounded and lifecycle-safe.
