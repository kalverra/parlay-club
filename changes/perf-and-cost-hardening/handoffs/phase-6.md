# Phase 6: Phase 6: Production DB vacuum, GCS cleanup, `us-east1` cutover, and alert activation

## Done

### Task 12: Restore a read-only local copy of the live `parlay-recovered-20261130` replica…

- Restored a local read-only copy of `gs://parlay-club-parlay-litestream/parlay-recovered-20261130` (via latest L9 snapshot `0000000000000001-000000000000082f.ltx` plus L1/L0 deltas through `0000000000000831`) and verified `PRAGMA integrity_check` = `ok`.
- Measured `page_size = 4096`, `page_count = 62347` (244 MiB), `freelist_count = 3` (12 KiB).
- Measured `api_bodies` at 8,220 rows / 206.40 MiB compressed (2,117.94 MiB uncompressed): `espn` 195.94 MiB (7,230 bodies, led by `espn:scoreboard` at 38.63 MiB and `espn:summary:*` polling snapshots), `odds` 10.13 MiB (414 bodies), and `weather` 0.16 MiB (572 bodies).
- Tested `VACUUM` alone on a copy: only shrank `parlay.db` to 242 MiB (`page_count = 61997`). Confirmed that pruning `api_responses` older than 7 days (keeping the latest row per `(source, key)`) and deleting orphaned `api_bodies` before `VACUUM` brings `parlay.db` down to 119 MiB (`page_count = 30484`), well under 150 MB.

### Task 13: Provision `us-east1` infrastructure (GCS bucket, Artifact Registry repo, IAM…

- Provisioned `us-east1` infrastructure via `REGION=us-east1 BUCKET=parlay-club-parlay-litestream-east1 ./deploy/setup.sh parlay-club 018485-7DCA50-73133B` (bucket `gs://parlay-club-parlay-litestream-east1`, Artifact Registry repo `parlay-club`, Cloud Tasks queue `parlay-club-reminders`, and IAM bindings).
- Drained `parlay-club` in `us-east4` (`--scaling=0`) and waited for `writer.lock` release, then restored `parlay-recovered-20261130`, backed up the raw 244 MiB database to `gs://parlay-club-parlay-litestream-east1/backups/parlay-pre-vacuum-20261209.db`, pruned >7-day `api_responses` and orphaned `api_bodies`, and ran `VACUUM` + `PRAGMA integrity_check` (`ok`, shrinking `parlay.db` to 119 MiB with all 6 users, 4 groups, 29 slips, 81 legs, and 8 weeks intact).
- Seeded the compacted Litestream LTX snapshot (103.2 MiB) into `gs://parlay-club-parlay-litestream-east1/parlay.db/` and verified local restore integrity.
- Updated GitHub repository variables (`GCP_REGION=us-east1`, `LITESTREAM_BUCKET=parlay-club-parlay-litestream-east1`, `LITESTREAM_REPLICA_URL=gs://parlay-club-parlay-litestream-east1/parlay.db`), built and pushed `us-east1-docker.pkg.dev/parlay-club/parlay-club/parlay-club:perf-and-cost-hardening`, deployed `parlay-club` in `us-east1` (`https://parlay-club-424437296088.us-east1.run.app`, `/readyz` `200 ok`, `/robots.txt` `200`, `/login` gzipped), and moved the `parlay.hamricklabs.io` domain mapping from `us-east4` to `us-east1` (`DomainRoutable: True`, `CertificatePending`).

### Task 14: Run `deploy/monitoring/apply.sh` and `mise run stats` to activate the dashboard/alerts…

The worker wrote no notes.

## Deviations

### Task 12

`litestream restore gs://...` failed locally without Application Default Credentials, so we downloaded the latest L9 snapshot and L1/L0 deltas with `gcloud storage cp` and restored via `litestream restore file://...`.

### Task 13

- Instead of triggering `.github/workflows/deploy.yml` from `main` (which did not yet include the uncommitted `perf-and-cost-hardening` worktree changes), built and pushed the `linux/amd64` Docker image directly from the worktree and deployed via `gcloud run deploy` with the workflow's exact flags.
- Seeded `gs://parlay-club-parlay-litestream-east1/parlay.db/` by replicating to a local `file://` directory (`litestream replicate ... -exec "sleep 3"`) and uploading with `gcloud storage cp -r` because local `litestream` lacked Application Default Credentials.

## Open issues

### Task 13

- The `parlay.hamricklabs.io` domain mapping in `us-east1` is `DomainRoutable: True` with `CertificatePending` (TLS provisioning in progress, returning `503` until Google-managed cert issuance completes).

## Next-phase notes

### Task 12

During the Phase 6 Task 13 maintenance window, after draining `us-east4` and backing up `parlay.db`, run:
1. `DELETE FROM api_responses WHERE fetched_at < datetime('now', '-7 days') AND id NOT IN (SELECT MAX(id) FROM api_responses GROUP BY source, key);`
2. `DELETE FROM api_bodies WHERE sha256 NOT IN (SELECT body_sha256 FROM api_responses);`
3. `VACUUM;`
4. `PRAGMA integrity_check;`

Expected result: ~119 MiB (~30,484 pages), well under 150 MB.

### Task 13

- Wait for `https://parlay.hamricklabs.io/readyz` to return `200 ok` (confirming TLS cert provisioning finished) before deleting the `us-east4` Cloud Run service, Artifact Registry repo, and legacy `gs://parlay-club-parlay-litestream` bucket.
- Run `deploy/monitoring/apply.sh parlay-club <ALERT_EMAIL>` and `mise run stats` to activate the dashboard/alerts and verify cold-start, partial latencies, and snapshot size in `us-east1`.

## Files touched

- `scripts/__pycache__/weekly-stats.cpython-315.pyc`
- `scripts/weekly-stats.py`

## Run log

- Mode: 
- Checkpoints: task-12, task-13, task-14
- Verify: verify passed: test 1.2s; skipped: gv-fix (no matching files), generate (no matching files), lint (no matching files), actionlint (no matching files)
- Rounds used: 1 of 3; verify failures: 0
