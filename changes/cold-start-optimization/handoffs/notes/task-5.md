# Task 5

## Done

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

## Deviations

- `litestream replicate -restore-if-db-not-exists` does **not** avoid the cold-start full-database L0, so
  `entrypoint.sh` keeps `litestream restore -integrity-check quick` followed by `replicate`. Tested both paths: each
  writes a full-size L0 at the first sync because a restored database has no WAL for Litestream to verify continuity
  against (`wal salt reset`), regardless of the restored TXID. Corrected Approach step 4 and noted the finding in the
  entrypoint comment.
- The config comment does not claim the L0 upload is gone. It says the file must stay small and that the snapshot should
  be compacted away quickly, which is what this config does.

## Open issues

- Every cold start still uploads a full-database L0. With a ~15–20 MB `parlay.db` that is one ~20 MB object per cold
  start, not the old ~125 MB. It leaves the replica once the 15-minute L1 compaction covers it and the L0 retention
  monitor (5 minutes) removes it; an instance that dies before a 15-minute compaction boundary leaves its L0s for the
  next instance to compact.
- Snapshot retention never deletes the last snapshot (Litestream keeps at least one), so a very quiet period keeps one
  older snapshot past 12 hours. That is the safe behavior.
- The GCS bucket total is not measured here. The design's 2.49 GiB → under 200 MiB estimate still needs a production
  check after migration 0033 and the one-time `VACUUM`.

## Next-phase notes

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

## Commit

perf(deploy): flatten the Litestream replica tiers

The replica kept three compaction levels plus 24-hour snapshots, so GCS stacked about 21 full-database copies and every
restore read a long chain. Two levels with 2-hour snapshots kept for 12 hours bound the replica to a handful of recent
generations, and a local replica test confirmed cold starts still restore cleanly and keep their data.
