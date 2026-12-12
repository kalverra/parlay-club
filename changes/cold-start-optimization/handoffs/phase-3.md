# Phase 3: Phase 3: Litestream tuning, docs, and Cloudflare WAF runbook

## Done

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

## Deviations

### Task 5

- `litestream replicate -restore-if-db-not-exists` does **not** avoid the cold-start full-database L0, so
  `entrypoint.sh` keeps `litestream restore -integrity-check quick` followed by `replicate`. Tested both paths: each
  writes a full-size L0 at the first sync because a restored database has no WAL for Litestream to verify continuity
  against (`wal salt reset`), regardless of the restored TXID. Corrected Approach step 4 and noted the finding in the
  entrypoint comment.
- The config comment does not claim the L0 upload is gone. It says the file must stay small and that the snapshot should
  be compacted away quickly, which is what this config does.

### Task 6

- `docs/runbooks/deploy.md` line budget moved from 220 to 250 with an updated reason. The cutover checklist needs exact
  restore, `sqlite3`, and `LITESTREAM_REPLICA_URL` commands, and the file is still under the new cap at 239 lines.
- `docs/concepts/persistence.md` needed a structural cleanup to pass the changed-doc lint: it gained an `## Overview`
  mermaid diagram, its `sh` fences became prose, and two local database paths became plain words. Behavior is unchanged.
- The task's four-file list left other stale docs untouched: `docs/reference/schema.md`, `docs/reference/data-sources.md`,
  `docs/runbooks/archive-size.md`, and `docs/concepts/data-refresh.md` still carry pre-0033 wording. They are listed as
  open issues rather than edited outside the task.

## Open issues

### Task 5

- Every cold start still uploads a full-database L0. With a ~15–20 MB `parlay.db` that is one ~20 MB object per cold
  start, not the old ~125 MB. It leaves the replica once the 15-minute L1 compaction covers it and the L0 retention
  monitor (5 minutes) removes it; an instance that dies before a 15-minute compaction boundary leaves its L0s for the
  next instance to compact.
- Snapshot retention never deletes the last snapshot (Litestream keeps at least one), so a very quiet period keeps one
  older snapshot past 12 hours. That is the safe behavior.
- The GCS bucket total is not measured here. The design's 2.49 GiB → under 200 MiB estimate still needs a production
  check after migration 0033 and the one-time `VACUUM`.

### Task 6

- `docs/reference/schema.md` still ends at 0032: its summary, migration list, "fresh database ends at version 32", and
  "Add `0033_name.sql`" need updating. Its `api_responses` paragraph also still says rows are never updated or deleted,
  which is false for summaries now. It is at its 600-line budget, so it needs a trim or an override with a reason
  (precedent: `docs/reference/routes.md`).
- `docs/reference/data-sources.md` still says every successful call is saved raw. The archive now skips scoreboard,
  game-log, and weather bodies.
- `docs/runbooks/archive-size.md` has a post-deploy `VACUUM` section for migration 0022 only. It should point at the
  0033 cutover checklist, since 0033 leaves the same freed pages.
- `docs/concepts/data-refresh.md` does not mention the active-player `last_season` filter or the settled prior-week odds
  and injury prune.
- Roster snapshots still append on every fetch after 0033, so `parlay.db` will resume growing slowly with roster polls.
- The design's size numbers are unmeasured here: `parlay.db` under 20 MB, the GCS bucket under 200 MiB, and 2–4 s cold
  starts all need the production cutover and a bucket check.

## Next-phase notes

### Task 5

- Task 6 must update `docs/concepts/persistence.md`: it still describes `levels` (`15m`, `1h`, `24h`) and snapshot
  (`interval: 24h`, `retention: 24h`) at lines 90–93, and still says the Dockerfile pins Litestream 0.5.18 while it
  pins 0.5.20. The Cloudflare WAF and `VACUUM` cutover docs are also Task 6.
- For the one-time cutover checklist, Litestream can force the new shape without waiting: `litestream replicate -once
  -force-snapshot -enforce-retention -config /etc/litestream.yml` takes a snapshot and applies snapshot retention in one
  pass. Run it only while no other replicator is live.
- Verification recipe used here, for reuse: build a ~10–16 MB SQLite file at `DB_PATH`, set
  `LITESTREAM_REPLICA_URL=file:///path/replica/parlay.db`, run `deploy/entrypoint.sh` (the `gs://` lease calls are
  skipped for a file replica), terminate it, delete the database, and run it again. Compare `find replica -type f
  -exec ls -l {} \;` sizes and the `post-restore integrity check passed` line.

### Task 6

- The cutover needs a person with GCS and Litestream access. The deploy workflow cannot run `VACUUM` in the container,
  so the runbook's restored-copy reseed is the path.
- If `schema.md` is updated in a follow-up, add 0033 to the migration list and summary, change the fresh-database version
  to 33, and name 0034 as the next migration.
- Keep 0033 frozen. Later archive or settled-game pruning belongs in a new migration, and summary retention must stay on
  `MAX(id)` so `EvalWatermark` never points at a deleted row.

## Files touched

- `deploy/entrypoint.sh`
- `deploy/litestream.yml`
- `docs/concepts/archive.md`
- `docs/concepts/persistence.md`
- `docs/llms.txt`
- `docs/runbooks/custom-domain.md`
- `docs/runbooks/deploy.md`

## Run log

- Mode: 
- Checkpoints: task-5, task-6
- Verify: verify passed: gv-fix changed: docs/concepts/archive.md, docs/concepts/persistence.md, docs/llms.txt, docs/runbooks/custom-domain.md, docs/runbooks/deploy.md, test 1.1s; skipped: generate (no matching files), lint (no matching files), actionlint (no matching files)
- Rounds used: 1 of 3; verify failures: 0
