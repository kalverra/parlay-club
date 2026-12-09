# Task 12

## Done

- Restored a local read-only copy of `gs://parlay-club-parlay-litestream/parlay-recovered-20261130` (via latest L9 snapshot `0000000000000001-000000000000082f.ltx` plus L1/L0 deltas through `0000000000000831`) and verified `PRAGMA integrity_check` = `ok`.
- Measured `page_size = 4096`, `page_count = 62347` (244 MiB), `freelist_count = 3` (12 KiB).
- Measured `api_bodies` at 8,220 rows / 206.40 MiB compressed (2,117.94 MiB uncompressed): `espn` 195.94 MiB (7,230 bodies, led by `espn:scoreboard` at 38.63 MiB and `espn:summary:*` polling snapshots), `odds` 10.13 MiB (414 bodies), and `weather` 0.16 MiB (572 bodies).
- Tested `VACUUM` alone on a copy: only shrank `parlay.db` to 242 MiB (`page_count = 61997`). Confirmed that pruning `api_responses` older than 7 days (keeping the latest row per `(source, key)`) and deleting orphaned `api_bodies` before `VACUUM` brings `parlay.db` down to 119 MiB (`page_count = 30484`), well under 150 MB.

## Deviations

`litestream restore gs://...` failed locally without Application Default Credentials, so we downloaded the latest L9 snapshot and L1/L0 deltas with `gcloud storage cp` and restored via `litestream restore file://...`.

## Open issues

None.

## Next-phase notes

During the Phase 6 Task 13 maintenance window, after draining `us-east4` and backing up `parlay.db`, run:
1. `DELETE FROM api_responses WHERE fetched_at < datetime('now', '-7 days') AND id NOT IN (SELECT MAX(id) FROM api_responses GROUP BY source, key);`
2. `DELETE FROM api_bodies WHERE sha256 NOT IN (SELECT body_sha256 FROM api_responses);`
3. `VACUUM;`
4. `PRAGMA integrity_check;`

Expected result: ~119 MiB (~30,484 pages), well under 150 MB.

## Commit

chore(perf-and-cost-hardening): audit live DB size

Measure page counts, freelist pages, and api_bodies usage on a local copy of the production Litestream replica. Confirm that VACUUM alone leaves parlay.db at 242 MiB and that pruning api_responses older than 7 days is required to drop below 150 MB.
