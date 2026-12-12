---
slug: cold-start-optimization
run: 20261212-192140-cold-start-optimization
outcome: done
generated: 2026-12-12T19:54:40Z
---

# Run summary: cold-start-optimization

## Outcome

- Status: done
- Branch: cold-start-optimization
- Close-out: written
- Close: pending
- Final verdict: agy@gemini-4-neon-medium approved (issues: 0)
- Final verdict: docs:agy@gemini-4-neon-medium approved (issues: 0)

## Totals

- Tasks: 6 of 6
- Phases: 3
- Checkpoints: 7
- Duration: 31m56s
- Cost: $0.57
- Fresh input tokens: 1273576
- Cache read tokens: 29733323
- Cache write tokens: 0
- Output tokens: 211833

| Model | Tokens | Cost |
| --- | ---: | ---: |
| fireworks-ai/accounts/fireworks/models/deepseek-v4p1-flash-1017 | 25395476 | $0.57 |
| gemini-4-neon-medium | 5823256 | $— |

## Where the time went

| Bucket | Time | Share |
| --- | ---: | ---: |
| Worker model | 14m28s | 45% |
| Worker commands | 3m2s | 9% |
| Worker other | 8m41s | 27% |
| Gate checks | 49s | 3% |
| Review | 3m5s | 10% |
| Other | 1m51s | 6% |

Slowest commands:

| Command | Kind | Count | Time |
| --- | --- | ---: | ---: |
| `rm -rf fast && mkdir -p fast/replica && cat > fast/litestream.yml <<'EOF' sync-interval: 1s levels: - interval: 2s - interval: 4s snapshot: interval: 6s retention: 12s dbs: - path: ${DB_PATH} replica: url: ${LITESTREAM_REPLICA_URL} EOF sqlite3 fast/parlay.db "PRAGMA page_size=4096` | other | 1 | 35s |
| `go test -short ./...` | test | 5 | 29s |
| `export PATH="$PWD/bin:$PATH" SMOKE_CONFIG="$PWD/litestream.yml" SMOKE_APP="$PWD/app.sh" DB_PATH="$PWD/parlay.db" LITESTREAM_REPLICA_URL="file://$PWD/replica/parlay.db" sh /Users/adamhamrick/Projects/parlay-club/.good-vibes/worktrees/cold-start-optimization/deploy/entrypoint.sh > boot1.log` | other | 2 | 12s |
| `go test -race -short ./internal/ingest/archive ./internal/db ./internal/eval` | test | 1 | 12s |
| `export PATH="$PWD/bin:$PATH" SMOKE_CONFIG="$PWD/litestream.yml" SMOKE_APP="$PWD/app.sh" DB_PATH="$PWD/parlay.db" LITESTREAM_REPLICA_URL="file://$PWD/replica/parlay.db" rm -f parlay.db parlay.db-wal parlay.db-shm find replica -type f` | other | 1 | 8s |

Duplicate work:

- `go test -short ./...`: 5 runs, 29s; the gate ran `test` 8 times, 33s.
## Phases

### Phase 1: Scoped archiving, monotonic eval watermark, and live-line write guard

Tasks:

- [x] Filter `internal/ingest/archive/transport.go` to skip persisting `espn:scoreboard`, `espn:gamelog:*`, and `weather:*` (while preserving timing logs), update `Store.SaveAPIResponse` in `internal/db/archive.go` to replace older `espn:summary:*` rows and delete orphaned `api_bodies` in one transaction, and switch `Store.EvalWatermark` in `internal/db/eval_snapshots.go` from `COUNT(*)` to `COALESCE(MAX(id), 0)` for `espn:summary:`, with unit tests in `internal/ingest/archive`, `internal/db`, and `internal/eval`.
- [x] Guard `rowsForLines` in `internal/refresh/sources.go` to skip games where `game.Status != db.GameScheduled || !now.Before(game.Kickoff)` so flat-rate slate line fetches never write live-line churn for started games, with unit tests in `internal/refresh/sources_test.go`.

Phase totals: 2 checkpoints, 5m51s, $0.18, 9938608 input / 44615 output / 9710136 cache read / 0 cache write tokens

Checkpoints: task-1, task-2 Review fixes: 0 Integration checks: 0

#### Done

### Task 1: Filter `internal/ingest/archive/transport.go` to skip persisting `espn:scoreboard`…

- `archive.Transport` now logs every call but skips storing bodies for `espn:scoreboard`, `espn:gamelog:*`, and `weather:*`; it still archives `odds:*`, `espn:summary:*`, and `espn:roster:*`.
- `Store.SaveAPIResponse` keeps only the newest `espn:summary:*` row per key in the same transaction and deletes bodies the removed rows no longer share.
- `Store.EvalWatermark` fingerprints summaries with `COALESCE(MAX(id), 0)` instead of `COUNT(*)`, so an in-place summary replacement still invalidates eval snapshots.
- Added tests in `internal/ingest/archive`, `internal/db`, and `internal/eval`, and updated the `cmd/server` wiring tests that used the scoreboard as their "archive is live" probe.

### Task 2: Guard `rowsForLines` in `internal/refresh/sources.go` to skip games where…

- `rowsForLines` in `internal/refresh/sources.go` now skips any matched game whose status is not `db.GameScheduled` or whose kickoff is not after `now`, so a slate fetch only writes lines for games still ahead.
- Free event matching still records `OddsEventID` for started games; only the paid line rows stop updating.
- Added `TestRowsForLinesSkipsGamesThatHaveStarted` (scheduled included; live, final, and at-kickoff excluded) and `TestSyncOddsDoesNotRewriteStartedGames` (stored pre-kickoff line keeps its price and `FetchedAt` while the upcoming game gets a new row).
- Updated odds fixtures in `internal/refresh` to use a new `scheduledGame` helper instead of the live `storedGame`, and adjusted `TestRunOnceWaitsForEverySource` to expect no rows for its started game.

### Phase 2: Active-player nflverse filtering, settled-game pruning, and migration 0033

Tasks:

- [x] Parse optional `last_season` in `internal/ingest/nflverse/players.go`, filter `syncNFLverse` in `internal/refresh/nflverse.go` to keep players with `LastSeason == 0 || LastSeason >= week.Season-1` (replacing stale historical player/alias rows), and prune `odds` rows and `games.injuries_json` for settled prior-week `FINAL` games during refresh, with unit tests.
- [x] Add `internal/db/migrations/0033_compact_archive_and_settled_data.sql` to prune unread archive sources, superseded `espn:summary:*` and `espn:roster:*` rows, orphan `api_bodies`, prior-week `FINAL` `odds` and `games.injuries_json`, and `DROP TABLE IF EXISTS lost_and_found`, with comprehensive retention tests in `internal/db/migrate_test.go`.

Phase totals: 2 checkpoints, 8m10s, $0.16, 6993400 input / 46336 output / 6764806 cache read / 0 cache write tokens

Checkpoints: task-3, task-4 Review fixes: 0 Integration checks: 0

#### Done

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

### Phase 3: Litestream tuning, docs, and Cloudflare WAF runbook

Tasks:

- [x] Flatten `deploy/litestream.yml` (`levels: [15m, 1h]`, `snapshot.interval: 2h`, `snapshot.retention: 12h`) and test/update `deploy/entrypoint.sh` restore/replicate handoff against a local `file://` replica to verify clean restore and bounded LTX growth.
- [x] Update `docs/concepts/archive.md`, `docs/concepts/persistence.md`, `docs/runbooks/custom-domain.md` (Cloudflare WAF scanner-blocking rule), and `docs/runbooks/deploy.md` (post-deploy `VACUUM` + Litestream snapshot cutover checklist).

Phase totals: 3 checkpoints, 16m37s, $0.23, 13725244 input / 114990 output / 12964325 cache read / 0 cache write tokens

Checkpoints: task-5, task-6, final Review fixes: 0 Integration checks: 0

#### Done

### Task 5: Flatten `deploy/litestream.yml` (`levels: [15m, 1h]`, `snapshot.interval: 2h`…

- `deploy/litestream.yml` now uses `levels: [15m, 1h]`, `snapshot.interval: 2h`, and `snapshot.retention: 12h`. The `24h`
  L3 level and the 24-hour snapshot cadence are gone, so the replica keeps a handful of recent generations instead of
  stacking ~21 full-database copies.
- Tested the shipped config and the real `deploy/entrypoint.sh` against a `file://` replica with Litestream 0.5.20: one
  warm boot plus two cold starts. Both cold starts restored with `post-restore integrity check passed`, the server kept
  writing, and rows written before the restart were present after it.
- Added a comment to `deploy/entrypoint.sh` recording why the explicit restore stays: a restored file has no local WAL,
  so the first replicate pass must write one full-database L0 snapshot, and `replicate -restore-if-db-not-exists` does the
  same while skipping the integrity check.
- Also ran a time-compressed copy of the config (`levels: [2s, 4s]`, snapshot `6s`/`12s`) for 30 s of writes to exercise
  compaction and retention: L0 → L1 → L2 compaction ran, L9 snapshots were replaced on schedule, and replica size stayed
  near a few full-database copies instead of growing with every sync.

### Task 6: Update `docs/concepts/archive.md`, `docs/concepts/persistence.md`…

- `docs/concepts/archive.md` now describes the scoped archive: odds, `espn:summary:*`, and `espn:roster:*` are stored,
  while `espn:scoreboard`, `espn:gamelog:*`, and `weather:*` only log timing. It replaces the append-only claim with the
  summary replace-latest rule and its `MAX(id)` watermark, and folds migration 0033 into the growth section.
- `docs/concepts/persistence.md` documents `levels: [15m, 1h]`, `snapshot 2h/12h`, the Litestream 0.5.20 pin, the
  cold-start full-database L0, and the 15–20 MB target after migration 0033. The boot and local-container commands stay
  as readable prose because concept docs allow only mermaid fences.
- `docs/runbooks/custom-domain.md` adds a free-plan WAF Custom Rule that blocks `/wp-*`, `/xmlrpc.php`, `/.env`,
  `/.git`, `service-account.json`, and `.php` paths at the edge, plus rollback and verification steps. Removed the
  retired `sources` and `last_verified` front-matter fields that tripped the docs linter.
- `docs/runbooks/deploy.md` adds the one-time migration 0033 checklist: drain to zero, restore and `VACUUM` a scratch
  copy, reseed a dated replica prefix, repoint `LITESTREAM_REPLICA_URL`, and delete the old prefix after a clean day.
- `good-vibes docs lint` reports 0 errors for the four changed docs.

## Final gate

- Rounds used: 1; verify failures: 0
- Final verify: passed
- Open issues: none

## Ship

- Sync: none
- Recipe: ask
