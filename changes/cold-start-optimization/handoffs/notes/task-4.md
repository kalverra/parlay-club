# Task 4

## Done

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

- The roster bound is `fetched_at <= games.kickoff`, not `<`. `LatestAPIResponseBefore` reads with `<=`, so a snapshot
  fetched exactly at kickoff is the row replay uses. Corrected the Approach step and the roster risk in `design.md`.
- Roster retention also covers team-abbreviation keys (`espn:roster:BUF`), not just ESPN-ID keys. `LoadArchivedGameRoster`
  falls back to the abbreviation key for older snapshots, so the old keys follow the same rule. Noted in `design.md`.
- Settled pruning is per game: every `FINAL` game before `MAX(weeks.id)` loses its odds and injury block, even when a
  sibling game in that week is still open. That is the design's step 5 verbatim. `PruneSettledWeeks` gates on the whole
  week being `FINAL` instead, so the two differ only for a prior week with a postponed game.

## Open issues

- No restored production replica was available in this worktree, so the design's dry run (142 MB → under 20 MB plus
  matching eval and replay grades) still needs to happen before deploy. As a shape check I built a 112 MB synthetic DB
  with prod-like row counts; the migration ran in about 0.15 s, `VACUUM` took the file to 9.2 MB, and
  `PRAGMA integrity_check` passed. A second run of the script changed nothing.
- `VACUUM` cannot run inside the migration transaction, so a deployed instance keeps the freed pages until the runbook's
  one-time `VACUUM` and Litestream snapshot cutover. That step is Task 5's `docs/runbooks/deploy.md` checklist.
- The migration binds roster retention to the games currently in `games`. A snapshot for a team whose games were removed
  keeps only its newest row, which is the same rule replay would apply with no game to bound it.

## Next-phase notes

- `docs/reference/schema.md` still ends at 0032: its summary paragraph and migration list need a 0033 entry, "A fresh
  database ends at version 32" needs 33, and "Add `0033_name.sql` and up" needs 0034. The file is at its 600-line
  budget, so it needs a trim or a `budget.max_lines` override with a reason (precedent: `docs/reference/routes.md`).
- If 0033 is ever edited, keep `MAX(id)` as the summary retention rule; `EvalWatermark` keys on that id, so keeping any
  other row would leave the watermark pointing at a deleted row.
- 0033 is applied once in production on deploy. Treat it as frozen after that; later pruning belongs in a new migration.

## Commit

perf(db): compact archive and settled data

The archive kept every poll of sources no reader opens plus every historical summary and roster row, so the file and its
Litestream chain grew without bound. This migration keeps only what replay and eval read, drops settled-game prices and
injury blocks, and adds a retention test that names exactly what survives.
