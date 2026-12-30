# Phase 1: Phase 1: Schema, pre-game odds history, and placement snapshot storage

## Done

### Task 1: Add migration `0052_line_movement.sql` creating `odds_history` and…

- Added `0052_line_movement.sql` creating `odds_history` and `leg_placement_snapshots` with their indexes.
- Wired deduplicated pre-kickoff primary (`is_alt = 0`) snapshot recording into `Store.UpsertOdds` inside the existing write transaction, with no extra API calls, and pruned settled-week `odds_history` in `Store.PruneSettledWeeks`.
- Added `Store.OddsHistoryForGame`, `Store.FirstSeenOddsForWeek`, and placement snapshot CRUD (`UpsertLegPlacementSnapshots`, `LegPlacementSnapshotsForSlipUser`, `DeleteLegPlacementSnapshots`, `DeleteLegPlacementSnapshotsForSlip`).
- Updated sandbox reset, prodclone rewind/unsynced-slate cleanup, `docs/reference/schema.md`, and `docs/concepts/data-refresh.md`.
- Added store, first-seen query, placement CRUD, prune, sandbox reset, and prodclone rewind tests.

### Phase review fix

- Dropped `line_key` from the `recordOddsHistory` dedup lookup and its lookup index, so it compares line and price against the newest snapshot for the selection and records a line that reverts to an earlier number.
- Skipped incoming rows with `Price == 0` so a missing quote never becomes a permanent opening snapshot.
- Added tests for line reversion, zero-price skipping, and placement snapshot upsert/delete rollback inside an outer `store.Tx`.
- Listed `odds_history` and `leg_placement_snapshots` in the sandbox replay reset table list and updated the schema doc for the lookup index and zero-price rule.

## Deviations

### Task 1

- `recordOddsHistory` skips incoming rows with a zero `FetchedAt` so tests or malformed writes cannot stamp year-1 snapshots into history.
- Added `OddsHistoryForGame` as a small read helper for tests and future movement debugging; not named in the design.

### Phase review fix

- None.

## Open issues

### Task 1

- `Store.PruneSettledWeeks` prunes `odds_history` but leaves `leg_placement_snapshots` on non-draft settled slips; only `DRAFT` slips and deleted legs/slips cascade them. This matches the design's bounded-history goal while keeping placed-ticket snapshots for graded slips.

### Phase review fix

- None.

## Next-phase notes

### Task 1

- `FirstSeenOddsForWeek(ctx, weekID)` returns `[]db.Odds` ordered by game/book/market/team/player/side, one earliest snapshot per `(game_id, book, market_type, team, player_name, side)` ignoring `line_key`; `FetchedAt` carries `recorded_at` and `Line`/`Price` are the opening quote.
- `OddsHistoryPoint` and `OddsHistoryForGame(ctx, gameID)` expose per-key history including `LineKey` and `RecordedAt`.
- Placement snapshot writes take `(slipID, userID, []LegPlacementSnapshot)` and reuse an outer `db.Store.Tx` transaction, so `slips.Service.SetPlaced`/`SetWager` can call them inside their existing write transaction. Reads return `map[legID]LegPlacementSnapshot` for one member only; viewer `0` must skip loading them.
- Rewind cleans `odds_history` by `recorded_at` and dropped games, and cleans `leg_placement_snapshots` by `placed_at`, dropped games/legs, and dropped weeks/slips.

### Phase review fix

- `idx_odds_history_lookup` is now `(game_id, book, market_type, team, player_name, side, id)`; the newest snapshot per selection is ordered by `id DESC`.
- Placement snapshot writes in `TestPlacementSnapshotWritesReuseOuterTransaction` prove both upsert and delete join an outer transaction and roll back with it.

## Files touched

- `docs/concepts/data-refresh.md`
- `docs/reference/sandbox-replay.md`
- `docs/reference/schema.md`
- `internal/db/games.go`
- `internal/db/line_movement_test.go`
- `internal/db/migrate_internal_test.go`
- `internal/db/migrate_test.go`
- `internal/db/migrations/0052_line_movement.sql`
- `internal/db/odds.go`
- `internal/db/odds_history.go`
- `internal/db/placement_snapshots.go`
- `internal/prodclone/prodclone_test.go`
- `internal/prodclone/rewind.go`
- `internal/sandbox/reset.go`
- `internal/sandbox/reset_test.go`

## Run log

- Mode: 
- Checkpoints: task-1, phase-1-review-2
- Verify: verify passed: gv-fix 200ms, generate 600ms, mod 0s, lint changed: internal/db/line_movement_test.go, test 9.3s, betterleaks 100ms; skipped: actionlint (no matching files), shellcheck (no matching files), hadolint (no matching files), weekly-stats-test (no matching files)
- Rounds used: 2 of 3; verify failures: 0
