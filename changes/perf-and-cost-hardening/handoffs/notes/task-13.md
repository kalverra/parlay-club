## Done

- Provisioned `us-east1` infrastructure via `REGION=us-east1 BUCKET=parlay-club-parlay-litestream-east1 ./deploy/setup.sh parlay-club 018485-7DCA50-73133B` (bucket `gs://parlay-club-parlay-litestream-east1`, Artifact Registry repo `parlay-club`, Cloud Tasks queue `parlay-club-reminders`, and IAM bindings).
- Drained `parlay-club` in `us-east4` (`--scaling=0`) and waited for `writer.lock` release, then restored `parlay-recovered-20261130`, backed up the raw 244 MiB database to `gs://parlay-club-parlay-litestream-east1/backups/parlay-pre-vacuum-20261209.db`, pruned >7-day `api_responses` and orphaned `api_bodies`, and ran `VACUUM` + `PRAGMA integrity_check` (`ok`, shrinking `parlay.db` to 119 MiB with all 6 users, 4 groups, 29 slips, 81 legs, and 8 weeks intact).
- Seeded the compacted Litestream LTX snapshot (103.2 MiB) into `gs://parlay-club-parlay-litestream-east1/parlay.db/` and verified local restore integrity.
- Updated GitHub repository variables (`GCP_REGION=us-east1`, `LITESTREAM_BUCKET=parlay-club-parlay-litestream-east1`, `LITESTREAM_REPLICA_URL=gs://parlay-club-parlay-litestream-east1/parlay.db`), built and pushed `us-east1-docker.pkg.dev/parlay-club/parlay-club/parlay-club:perf-and-cost-hardening`, deployed `parlay-club` in `us-east1` (`https://parlay-club-424437296088.us-east1.run.app`, `/readyz` `200 ok`, `/robots.txt` `200`, `/login` gzipped), and moved the `parlay.hamricklabs.io` domain mapping from `us-east4` to `us-east1` (`DomainRoutable: True`, `CertificatePending`).

## Deviations

- Instead of triggering `.github/workflows/deploy.yml` from `main` (which did not yet include the uncommitted `perf-and-cost-hardening` worktree changes), built and pushed the `linux/amd64` Docker image directly from the worktree and deployed via `gcloud run deploy` with the workflow's exact flags.
- Seeded `gs://parlay-club-parlay-litestream-east1/parlay.db/` by replicating to a local `file://` directory (`litestream replicate ... -exec "sleep 3"`) and uploading with `gcloud storage cp -r` because local `litestream` lacked Application Default Credentials.

## Open issues

- The `parlay.hamricklabs.io` domain mapping in `us-east1` is `DomainRoutable: True` with `CertificatePending` (TLS provisioning in progress, returning `503` until Google-managed cert issuance completes).

## Next-phase notes

- Wait for `https://parlay.hamricklabs.io/readyz` to return `200 ok` (confirming TLS cert provisioning finished) before deleting the `us-east4` Cloud Run service, Artifact Registry repo, and legacy `gs://parlay-club-parlay-litestream` bucket.
- Run `deploy/monitoring/apply.sh parlay-club <ALERT_EMAIL>` and `mise run stats` to activate the dashboard/alerts and verify cold-start, partial latencies, and snapshot size in `us-east1`.

## Commit

chore(deploy): cut over parlay-club to us-east1

Move Cloud Run, Artifact Registry, and Litestream storage from us-east4 (Tier 2) to us-east1 (Tier 1) with a vacuumed 119 MiB database to cut cold-start latency and stay within free-tier compute and storage limits.
