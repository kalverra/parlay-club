# Phase 2: Phase 2: Active-player nflverse filtering, settled-game pruning, and migration 0033

## Done

### Task 3: Parse optional `last_season` in `internal/ingest/nflverse/players.go`, filter…

- `internal/ingest/nflverse/players.go` reads `last_season` as an optional column into `Player.LastSeason` (via `parseOptionalInt`, so a blank, `NA`, or missing column is 0) and keeps rows without it.
- `syncNFLverse` filters the fetched players to `LastSeason == 0 || LastSeason >= week.Season-1` before building the crosswalk and aliases, then prunes rows whose ESPN ID left the active set inside the same transaction through the new `Store.PruneNFLversePlayers` (chunked `DELETE`s; an empty keep list is a no-op).
- Added `Store.PruneSettledWeeks`, which deletes `odds` rows and sets `injuries_json = NULL` for weeks before `currentWeekID` where every game is `FINAL`, and wired it into `kick`, `RunOnce`, and `RunPrefill` through `Service.pruneSettledWeeks` (logs a warning and continues on failure).
- Tests: `last_season` parsing on the saved fixture and on a CSV without the column; `TestPruneNFLversePlayersRemovesStaleRows`; `TestPruneSettledWeeksDropsPriorWeekFinalData` (settled prior week pruned, prior week with an open game kept, current week kept, rerun and week 0 are no-ops); `TestSyncNFLverseDropsRetiredPlayersAndPrunesStaleRows`; `TestRunOncePrunesSettledPriorWeekData` (full pass).

### Task 4: Add `internal/db/migrations/0033_compact_archive_and_settled_data.sql` to prune unread…

- Added `internal/db/migrations/0033_compact_archive_and_settled_data.sql`. It deletes `espn:scoreboard`, `espn:gamelog:*`,
  and `weather:*` archive rows; keeps the newest `espn:summary:*` row per key; keeps the newest `espn:roster:*` row per
  team plus the newest one fetched at or before each game's kickoff; deletes orphaned `api_bodies`; deletes `odds` rows
  and clears `games.injuries_json` for `FINAL` games in prior weeks; and drops `lost_and_found`.
- `latestSchemaVersion` is 33. `TestMigration0002PreservesData` now expects `user_version` 33.
- Added `TestMigration0033CompactArchiveAndSettledData`, which applies 0001–0032, seeds every pruned and kept shape,
  asserts the exact surviving archive rows and bodies, checks that settled-game odds and injuries go while an open
  prior-week game and its box score stay, confirms `lost_and_found` is gone, then re-runs the script to prove it prunes
  nothing more.
- `TestMigration0022PruneBulkArchive` no longer expects the `weather:buf` row to survive the full migration run, since
  0033 retires that source.

## Deviations

### Task 3

None. The design left the stale-row replacement open ("prune stale rows ... or replace inside the existing `syncNFLVerse` transaction"); this task does the prune inside that transaction, reading the existing ESPN IDs and deleting the difference in bounded chunks so the statement stays under SQLite's parameter limit.

### Task 4

- The roster bound is `fetched_at <= games.kickoff`, not `<`. `LatestAPIResponseBefore` reads with `<=`, so a snapshot
  fetched exactly at kickoff is the row replay uses. Corrected the Approach step and the roster risk in `design.md`.
- Roster retention also covers team-abbreviation keys (`espn:roster:BUF`), not just ESPN-ID keys. `LoadArchivedGameRoster`
  falls back to the abbreviation key for older snapshots, so the old keys follow the same rule. Noted in `design.md`.
- Settled pruning is per game: every `FINAL` game before `MAX(weeks.id)` loses its odds and injury block, even when a
  sibling game in that week is still open. That is the design's step 5 verbatim. `PruneSettledWeeks` gates on the whole
  week being `FINAL` instead, so the two differ only for a prior week with a postponed game.

## Open issues

### Task 3

- `PruneSettledWeeks` runs on every kicked pass. After the first prune it deletes and updates zero rows, so it costs a small indexed read per pass, but it is a write transaction on the shared connection and will serialize with a concurrent sync for its duration.
- A prior week only qualifies when every one of its games is `FINAL`; one postponed game keeps that week's odds and injury blocks until it is played.
- `PruneNFLversePlayers` trusts a non-empty player list. A truncated `players.csv` would drop crosswalk and alias rows for that pass and the next good sync would add them back; only an empty list is guarded.
- `LastSeason == 0` keeps a player, so fixtures and older CSV shapes never prune.

### Task 4

- No restored production replica was available in this worktree, so the design's dry run (142 MB → under 20 MB plus
  matching eval and replay grades) still needs to happen before deploy. As a shape check I built a 112 MB synthetic DB
  with prod-like row counts; the migration ran in about 0.15 s, `VACUUM` took the file to 9.2 MB, and
  `PRAGMA integrity_check` passed. A second run of the script changed nothing.
- `VACUUM` cannot run inside the migration transaction, so a deployed instance keeps the freed pages until the runbook's
  one-time `VACUUM` and Litestream snapshot cutover. That step is Task 5's `docs/runbooks/deploy.md` checklist.
- The migration binds roster retention to the games currently in `games`. A snapshot for a team whose games were removed
  keeps only its newest row, which is the same rule replay would apply with no game to bound it.

## Next-phase notes

### Task 3

- Migration `0033` should mirror `PruneSettledWeeks`: `odds` and `games.injuries_json` for weeks before `MAX(weeks.id)` where every game is `FINAL`. The ongoing refresh path already enforces this, so 0033 only has to catch the existing backlog.
- The deployed nflverse sync prunes the existing `nflverse_player_ids` / `nflverse_player_aliases` backlog on its first pass after deploy, so 0033 does not need a player-pruning statement; if a migration step is added anyway, it must keep `last_season = 0` rows to stay consistent with ingest.
- `injuries_json` is now NULL for settled weeks everywhere; any view or replay path that reads it must tolerate NULL (the column was already nullable).

### Task 4

- `docs/reference/schema.md` still ends at 0032: its summary paragraph and migration list need a 0033 entry, "A fresh
  database ends at version 32" needs 33, and "Add `0033_name.sql` and up" needs 0034. The file is at its 600-line
  budget, so it needs a trim or a `budget.max_lines` override with a reason (precedent: `docs/reference/routes.md`).
- If 0033 is ever edited, keep `MAX(id)` as the summary retention rule; `EvalWatermark` keys on that id, so keeping any
  other row would leave the watermark pointing at a deleted row.
- 0033 is applied once in production on deploy. Treat it as frozen after that; later pruning belongs in a new migration.

## Files touched

- `internal/db/games.go`
- `internal/db/games_test.go`
- `internal/db/migrate_internal_test.go`
- `internal/db/migrate_test.go`
- `internal/db/migrations/0033_compact_archive_and_settled_data.sql`
- `internal/db/nflverse.go`
- `internal/db/nflverse_test.go`
- `internal/ingest/nflverse/nflverse_test.go`
- `internal/ingest/nflverse/players.go`
- `internal/refresh/nflverse.go`
- `internal/refresh/nflverse_test.go`
- `internal/refresh/prune.go`
- `internal/refresh/prune_test.go`
- `internal/refresh/refresh.go`

## Run log

- Mode: 
- Checkpoints: task-3, task-4
- Verify: verify passed: gv-fix changed: changes/cold-start-optimization/design.md, generate 500ms, lint 3.8s, test 4.5s; skipped: actionlint (no matching files)
- Rounds used: 1 of 3; verify failures: 0
