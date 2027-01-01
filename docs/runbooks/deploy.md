---
id: deploy
title: Deploy
type: runbook
summary: How a commit reaches Cloud Run, how the drain protects writes, and how to verify, roll back, and read the spend.
tags: [deploy, cloud-run, github-actions, litestream, rollback, runbook, cloud-scheduler]
budget:
  max_lines: 330
  max_spans_per_100_lines: 65
  reason: Names exact Cloud Run flags, secrets, workflow variables, drain sequence, client tap and engagement lookup queries, verification commands, and the one-time 0033 vacuum and replica cutover across the deploy runbook.
---

# Deploy

## Purpose

Ship a commit to Cloud Run without losing writes, and know how to check, undo, and pay for it. The one-time project
setup lives in [GCP setup](../guides/gcp-setup.md); this runbook covers every deploy after it.

## Preconditions

- The [GCP setup](../guides/gcp-setup.md) is finished: the bucket, secrets, service accounts, Workload Identity, and
  GitHub variables all exist.
- The five required secrets have an `ENABLED` version. `github-token`, `prefill-token`, `refresh-token`, the VAPID pair,
  and `reminder-token` are optional: a version mounts the legacy `GITHUB_TOKEN` (unused since `POST /bug-reports` was
  removed), the prefill fallback, Cloud Tasks background refreshes (with `REFRESH_QUEUE` or `REMINDER_QUEUE` set), Web
  Push (both halves), and reminders (with `REMINDER_QUEUE` set); without one they stay off. Per-game-day pre-fill still
  runs automatically on the first authenticated visit at or after 6:00 AM ET on a scheduled game day via
  `prefill:gameday` in `sync_state`.
- `parlay-deployer` can read Secret Manager metadata and the Litestream bucket, read replica objects, and write verified
  backups under `backups/`. A project set up before these checks existed needs `deploy/setup.sh` run once more; it
  grants `roles/secretmanager.viewer`, `roles/storage.bucketViewer`, `roles/storage.objectViewer`, and
  `roles/storage.objectCreator`.
- You can open the repo's **Actions** tab, or you have `gcloud` signed in for traffic changes and log checks.
- For a normal deploy, CI passes on `main`. For a manual deploy, you know which branch head will ship.

## Steps

### How a deploy starts

- **On a merge to `main`:** CI runs, and when it succeeds the Deploy workflow runs on the same commit. A failed or
  cancelled CI run deploys nothing. Pull request CI never deploys, even if a fork branch is named `main`.
- **By hand:** **Actions → Deploy → Run workflow** and choose the branch. This deploys that branch's head; it does not
  wait for CI.

Deploys queue. The `deploy` concurrency group runs one at a time and does not cancel a run in progress, because two
overlapping deploys can leave the old and new revisions writing at once.

A deploy stops the service before starting the new revision, so expect roughly 15–30 seconds of `Service unavailable`
while the old Litestream process finishes its last sync. That is deliberate: two Litestream processes writing one
replica can corrupt it. If the deploy fails after the drain, the workflow sets scaling back to automatic. See
[Persistence](../concepts/persistence.md#two-writers-during-a-deploy).

### What the workflow does

1. Checks out the tested commit. For a CI-triggered run that is the commit CI ran, not whatever `main` points at now.
2. Checks the deployment variables before any GCP call. `GCP_PROJECT`, `GCP_REGION`, `WIF_PROVIDER`, `DEPLOY_SA`,
   `RUNTIME_SA`, `LITESTREAM_BUCKET`, and `AR_REPO` must be set, and a set `BASE_URL` must be `http` or `https` with a
   host. A set `REMINDER_QUEUE` must be a full `projects/{project}/locations/{region}/queues/{queue}` path. A missing or
   malformed value fails in seconds and names the variable.
3. Authenticates to Google Cloud through Workload Identity Federation as `parlay-deployer`. No service account key is
   stored in GitHub.
4. Compares the tested commit against the commit currently live on Cloud Run (for CI-triggered runs). If no runtime,
   template, seed, container, or `.github/workflows/deploy.yml` files changed, the job skips the build and deploy.
   Manual dispatches always deploy.
5. Pre-flights the GCP project in parallel: the Artifact Registry repo, the Litestream bucket, and an `ENABLED` version
   of each required secret. It collects every failure, then exits before the build. `github-token`, `prefill-token`,
   `refresh-token`, the VAPID pair, and `reminder-token` are checked separately; when one has an `ENABLED` version the
   job sets `MOUNT_<NAME>=true` so the deploy mounts it, and when one does not the job logs a notice and leaves that
   feature off.
6. Restores the live replica with Litestream, runs `PRAGMA integrity_check` before spending time on a build, and keeps
   the verified copy. If `gs://$LITESTREAM_BUCKET/eval/market-eval-<SnapshotVersion>/` has no report yet, it publishes
   the first one from that copy before the build; a corrupt replica fails here, so the old revision keeps serving. The
   live replica can predate migrations this commit adds and the eval command reads it read-only, so the step migrates a
   throwaway copy with `go run ./cmd/migrate` and computes the report from that; the verified copy is never written.
7. Builds the `Dockerfile` with Buildx and pushes the image to Artifact Registry tagged with the commit SHA, reusing
   layers from the GitHub Actions cache.
8. Drains the service: sets manual scaling to zero, writes a `drain.req` signal next to `writer.lock` when a live lease
   is held (so the active instance closes open SSE streams and shuts down gracefully on its 3-second drain poll tick
   instead of waiting up to the 15-minute live SSE deadline), and waits until `writer.lock` is confirmed absent on two
   consecutive reads (or expired, up to 240 seconds). This prevents two Litestream processes from writing the same
   replica during the rollout; on boot, the new revision also waits up to 50 seconds for any draining predecessor.
9. Runs `gcloud run deploy` with scaling kept at zero (so the old revision cannot boot and re-acquire `writer.lock`
   before traffic shifts), one instance at most, concurrency 80, 1 vCPU, 1 GiB, Gen 2 execution environment, a 3600
   second timeout, CPU boost, public access, the runtime account, `APP_ENV=prod`, `DB_PATH=/data/parlay.db`,
   `LITESTREAM_BUCKET`, optional `LITESTREAM_REPLICA_URL`, `BASE_URL`, optional `REMINDER_QUEUE` and `REFRESH_QUEUE`
   (from repository variables), and `GITHUB_REPO` (from the optional `ISSUES_REPO` variable, or the repo that runs the
   workflow), then restores automatic scaling once traffic points to the new revision. It mounts the five required
   Secret Manager secrets, plus `GITHUB_TOKEN`, `PREFILL_TOKEN`, `REFRESH_TOKEN`, the VAPID pair, and `REMINDER_TOKEN`
   when their optional secrets have a version.
10. Reads the service URL and retries once with `BASE_URL` set to that URL if the first revision could not boot. That is
    the first-deploy path; later deploys get `BASE_URL` from the repo variable.
11. Probes `GET /readyz` on the new revision (Google Frontend reserves `/healthz` on `*.run.app`), then writes the image
    and URL to the job summary. A failure after the drain sets scaling back to automatic.

The image holds the server, the pinned Litestream binary, its config, the entrypoint, `seed/history.yaml`, and `web/`.
The entrypoint restores the database, then runs the server under `litestream replicate`.

### The build cache

The build runs under Buildx and stores image layers in the GitHub Actions cache (`cache-from` and `cache-to: type=gha`).
The `Dockerfile` also keeps the Go module cache and the Go build cache in BuildKit cache mounts. A build with a warm
cache skips dependency downloads and unchanged packages; a cold one compiles everything, so the first run after a cache
miss takes several minutes longer. Neither outcome changes the image.

GitHub evicts cache entries unused for seven days or beyond 10 GB. A cold build is not a failure. The cache lives in
GitHub, not Artifact Registry, so it does not count against the registry's 0.5 GB free tier.

### Deploy by hand

Use this when the merge path is blocked, or when you need a revision to rerun boot, for example to import
`seed/history.yaml` after the first group exists.

1. Confirm the branch is the one you mean and its CI is green if it needs to be.
2. **Actions → Deploy → Run workflow**.
3. Watch the job. A green run prints the URL; a red run names the failing step.

To rerun boot without changing code, dispatch the workflow again. A new revision always starts with a fresh `/data`, so
it restores from GCS instead of reusing a file.

### Compact the database after migration 0033

Migration `0033_compact_archive_and_settled_data.sql` deletes unread archive rows, superseded summaries and rosters,
prior-week settled odds, and `games.injuries_json`. SQLite cannot `VACUUM` inside the migration transaction, so the
freed pages stay in the file until one vacuum and replica cutover. Do this once, after the first deploy that applies
`0033`, in a quiet window. Expect a longer outage than a normal deploy. The live instance has no shell, so vacuum a
restored copy and point the replica at it.

1. Confirm the deploy applied the migration: restore a copy and check that `PRAGMA user_version` prints `33`.

2. Take a fresh verified backup (the nightly workflow, or restore plus `PRAGMA integrity_check`) and keep it until the
   cutover has served a clean day.

3. Drain the service to zero instances and wait for `writer.lock` to disappear, as a deploy does. Nothing may write
   during the restore or the upload.

4. Restore the live replica into a scratch file, vacuum it, and check the size and integrity:

   ```sh
   litestream restore -o /tmp/parlay-vacuum.db gs://BUCKET/parlay.db
   sqlite3 /tmp/parlay-vacuum.db 'PRAGMA user_version; PRAGMA integrity_check; VACUUM;'
   ls -lh /tmp/parlay-vacuum.db
   ```

   Expect `33`, `ok`, and a file under ~20 MB.

5. Seed a fresh replica from the vacuumed file with the [Database recovery](database-recovery.md#seed-a-fresh-replica)
   recipe, and upload it under a dated prefix. Keep the old `parlay.db/` prefix for a day.

6. Set `LITESTREAM_REPLICA_URL` to the new prefix in the repository variables, update the service or redeploy, and
   restore automatic scaling.

7. Check `/readyz`, the boot logs, and one slip. After a clean day, delete the old prefix to reclaim its ~2.5 GiB.

The new prefix has no old 24-hour tiers; the shipped `levels: [15m, 1h]` and `snapshot 2h/12h` govern it from the first
boot. If you keep the old prefix instead, run
`litestream replicate -once -force-snapshot -enforce-retention -config /etc/litestream.yml` with no other writer live.

## Rollback

Roll back the app by sending traffic to an earlier revision:

```sh
gcloud run services update-traffic parlay-club \
  --project PROJECT_ID --region us-east1 \
  --to-revisions REVISION=100
```

The console path is **Cloud Run → parlay-club → Revisions → Manage traffic**. The previous revision keeps its own
`BASE_URL` and secrets; nothing else needs to change.

A traffic rollback does **not** roll back the database. Migrations run at boot and only move forward:
`PRAGMA user_version` records the last applied file, and an older binary never undoes one. If the new revision applied a
migration, an older revision can meet a schema it does not know. Roll back when the schema did not change, or roll
forward with a fix. Restoring the replica to an earlier point is a last resort; treat it as data loss and say so.

A deploy that will not boot leaves the previous revision serving unless Cloud Run has already moved traffic. The service
URL keeps working while you fix the image or a secret.

## Verify

- The workflow's last step fetches `/readyz`; a green job means the revision booted.
- `curl -s SERVICE_URL/readyz` prints `ok` from your machine.
- `SERVICE_URL/login` loads, sign-in returns to `/`, and a slip opens.
- Cloud Run logs show the startup lines and no config error. On an empty replica the first boot logs
  `no matching backups found`; that is normal, not a failure.
- The first boot after someone creates a group logs the history import with the group and the number of slips created,
  skipped, and users created. Before that it logs `history: no group yet, skipping seed/history.yaml`.
- Write a slip, deploy again, and find the slip after the new revision is live. The revision started with a fresh
  `/data`, so the slip came back from the Litestream replica.
- Make one HTMX tap and one full-page tap on a phone, then find both samples with
  [Client tap lookup](#client-tap-lookup). The dashboard and weekly digest pick them up once the first sample lands.
- The app serves at phone width.

## History import after a deploy

`internal/seed` runs at boot after migrations, into the app's first group. It is idempotent by week and name, so a
restart or a second deploy adds nothing twice. A slip edited in the file after it loaded does not update; edit it in the
app, or give the entry a new name.

If no group exists, the import waits and logs. Create the first group, then deploy again. The file and its fields are in
[History file](../reference/history-file.md).

## Spend

The $5 monthly budget from setup emails the billing account's administrators and users at 50%, 90%, and 100%. Add
yourself under **Billing → Account management** if those mails never arrive.

- **Billing → Reports** shows spend by service. In `us-east1` (Tier 1), 1 vCPU / 1 GiB / Gen 2 gets 50 free active
  hours/month (180,000 vCPU-seconds; about $0.50/month at ~55 active hours/month); the bucket and secrets are pennies.
- **Billing → Budgets** shows the budget and its thresholds.
- Artifact Registry keeps only the last 3 images; older ones are deleted by the setup cleanup policy. If the 0.5 GB free
  tier is a worry, check the repo size after a busy week.
- Build layers live in the GitHub Actions cache, not Artifact Registry, so caching does not add to the repo size or the
  0.5 GB free tier.
- Cloud Scheduler's free tier includes three jobs per billing account; if configured, the optional game-day morning
  pre-fill fallback job (`parlay-club-prefill`, set up in
  [GCP setup](../guides/gcp-setup.md#8-schedule-the-game-day-morning-pre-fill-fallback-optional)) stays within it.
- Odds credits are separate from GCP spend. The app tracks them in `sync_state`; see
  [Data refresh](../concepts/data-refresh.md).

## Monitoring and alerts

Run `deploy/monitoring/apply.sh PROJECT_ID ALERT_EMAIL` to idempotently create or update the five-section Cloud Run, App
& GCS dashboard ([`deploy/monitoring/dashboard.json`](../../deploy/monitoring/dashboard.json)), log-based metrics, an
email notification channel, ten free-tier alerts, and the email link on the $5 monthly billing budget. On the first
apply, new log-based metrics can take up to 10 minutes before alert policies accept them; if `apply.sh` stops with
`Cannot find metric(s)`, wait 10 minutes, rerun `apply.sh`, then run `--check`. The dashboard asks **Is it up?**
(alerts, 429/5xx, failed starts, backups), **Is it fast?** (slow requests, p50/p95, slowest routes, tap p95, startup,
SQLite p95 by route and slow queries), **Is the data fresh?** (refresh, prefill, providers, credits),
**What does it cost?** (billable time, instances, memory, CPU, GCS), and **Who uses what?** (unique users, active
minutes, screen views, and buttons). Every alert says what it means, where to look, and links here:

| Alert | Fires when | Check first |
| ----- | ---------- | ----------- |
| **Parlay Club — Slow requests** | 3+ requests >= 10 s in 5m, not counting `/events` streams or `/internal/` routes | Cloud Run request logs with `httpRequest.latency>=10s`, slow requests, and app phase timings on **Is it fast?** |
| **Parlay Club — HTTP 429s** | 3+ 429 responses in 5m | Instance count and startup latency; Cloud Run refused requests while no instance was ready |
| **Parlay Club — 5xx >= 3 in 5m** | 3+ HTTP 5xx responses in 5m | Cloud Run request logs with status >= 500 and app error logs (severity>=ERROR) |
| **Parlay Club — Failed starts** | 1+ container exits with status 1 from a failed start or crash in 15m | The revision's startup logs for the error before the exit, or the crash log such as a lost writer lease |
| **Parlay Club — Backup trouble** | Litestream `level=ERROR` or writer lease lost in 15m | Litestream stderr lines, writer lease logs, and backup errors on **Is it up?** |
| **Parlay Club — Refresh failures** | 5+ `refresh failed` lines in 15m | refresh failed logs and provider errors on **Is the data fresh?** |
| **Parlay Club — Prefill failed** | 1+ game-day prefill failed or `prefill: run` failure in 15m | Prefill logs, provider errors, and credits on **Is the data fresh?** |
| **Parlay Club — Memory > 70%** | Container memory p95 > 70% for 5m | Memory and CPU utilization and instance count on **What does it cost?** |
| **Parlay Club — Paid API Credits Low** | Remaining credits >15 percentage points behind calendar-month pace (Parlay API 1,000/mo, The Odds API 500/mo) | The credits chart on **Is the data fresh?** and the latest third party request logs |
| **Parlay Club — Credit Floor Hit** | 1+ paid API call paused below its floor in 15m | Logs for paused credit floor calls and the credits chart on **Is the data fresh?** |

Run `deploy/monitoring/apply.sh --check PROJECT_ID ALERT_EMAIL` to compare repo definitions with the live project
without writing; it exits 1 on drift, unknown or retired live items, or a missing email notification channel.

`deploy/monitoring/retired.json` lists exact metric, policy, and dashboard names that `apply.sh` deletes. Add a name
after a rename or replacement; `--check` flags a retired item until `apply.sh` removes it.

The **Unique Users (last 24 hours, 7 days, 30 days)** panel counts distinct `user_id` values from `page view` and
`screen time` lines over each trailing window. To check the 24-hour figure:

```sh
gcloud logging read \
  'resource.type="cloud_run_revision" AND (jsonPayload.message="page view" OR jsonPayload.message="screen time")' \
  --project PROJECT_ID --freshness 24h --format json | jq '[.[] | .jsonPayload.user_id] | unique | length'
```

Run `mise run stats` ([`scripts/weekly-stats.py`](../../scripts/weekly-stats.py)) for a 7-day digest of route latencies,
4xx/5xx counts, tap percentiles, cold starts, GCS, and spend. It also counts signed-in users per Eastern day, week, and
month, reading back to the start of the current month and week. A row marked `partial` is cut off by the start of the
logs read, and one marked `so far` is still in progress. Pass `--days` for a longer look; logs last 30 days, so older
periods are partial or gone.

### Reading engagement numbers

The **Who uses what?** tables cover the trailing 24 hours. **Unique Users** and **Buttons by People** count distinct
`user_id` values, never labels. **Active Minutes by Person** and **Active Minutes by Screen and Person** group by
`user_id` and `person`, so two accounts with one label stay apart and a rename splits one account into two rows.
**Active Minutes** panels sum `parlay_screen_seconds` (`active_s`) and divide by 60. **Page Views by Screen** reads
`parlay_page_views`. **Top 15 Buttons by Taps** sums `count` from `parlay_button_taps`, and **Buttons by People** covers
the same 15.

Active time stops after 3 idle minutes, so watching Live without touching it undercounts. iPhones may drop the last
beacon on close; page views still count the person. The
[engagement beacon contract](../reference/routes.md#signed-in-engagement-beacon) has the timing rules.

### Client tap lookup

Every measured tap lands in Cloud Logging as one `client timing` sample. It carries `kind` (`htmx` for an in-place swap
or `navigation` for a full page), a canonical `route` such as `/slips/{id}/pick/results`, a `basis` naming the
milestone, and the numeric phases the browser observed.

- **Dashboard:** **Client Tap Latency p95 by Route (ms)** reads the `parlay_client_interaction_ms` metric, labeled by
  `kind`, `route`, and `basis`, and shows the top 5 routes over the last hour beside the server latency panels.
- **Weekly digest:** `mise run stats` prints a **Client taps** table with count, p50, p95, and max per kind, route, and
  basis for the last 7 days, plus how many samples it refused.
- **Raw logs:** filter one kind and read the phases on a line:

```sh
gcloud logging read \
  'resource.type="cloud_run_revision" AND jsonPayload.message="client timing" AND jsonPayload.kind="htmx"' \
  --project PROJECT_ID --limit 20 --format json
```

`request_ms` is the server round trip, and `response_start_ms`, `response_download_ms`, `dom_content_loaded_ms`,
`load_ms`, and `fcp_ms` follow the navigation. The beacon's own `POST /client-timing` request logs at Debug and measures
the beacon call, not the tap, so never fold it into these numbers.

Read `basis=fcp` and `basis=dcl` as separate groups. A browser with no paint entry reports the tap ending at DOM content
loaded instead, which is a different milestone, so the digest and dashboard keep the two apart rather than averaging
them. Prefer the trend to one slow tap: a page left open still reports, and a slow phone network moves every phase at
once.

## Troubleshooting

| Symptom                                              | Likely cause and fix                                                                       |
| ---------------------------------------------------- | ------------------------------------------------------------------------------------------ |
| `missing GitHub repository variables`                | One of the seven required variables is unset. Set it to the value `deploy/setup.sh` printed. |
| `BASE_URL must be an http or https URL with a host`  | Fix the `BASE_URL` variable, or unset it on the first deploy.                              |
| Deploy fails at authentication                       | A GitHub variable is wrong: `WIF_PROVIDER`, `DEPLOY_SA`, or `GCP_PROJECT`.                  |
| `cannot read secret ...`                             | `parlay-deployer` lacks `roles/secretmanager.viewer`. Re-run `deploy/setup.sh`.            |
| `secret ... has no ENABLED version`                  | Add a version, then deploy again. See [GCP setup](../guides/gcp-setup.md#3-add-a-version-to-each-required-secret). |
| `Litestream bucket ... is missing`                   | `LITESTREAM_BUCKET` is wrong, or the bucket was never created. Re-run `deploy/setup.sh`.    |
| `Artifact Registry repo ... is missing`              | `AR_REPO` or `GCP_REGION` is wrong, or the repo was never created. Re-run `deploy/setup.sh`. |
| Deploy fails building or pushing the image           | Check the build log. A denied push means `artifactregistry.writer` is missing; rerun setup. |
| Revision starts, then exits with a config message    | Read the message: a missing secret version, `BASE_URL`, or `LITESTREAM_BUCKET`.             |
| `entrypoint: set LITESTREAM_BUCKET or ...`           | The `LITESTREAM_BUCKET` variable is unset, so the entrypoint refuses to run without a backup. |
| Health check times out                               | The revision did not boot. Read Cloud Run logs for the startup error or GCS permission.     |
| `first revision had no BASE_URL; retrying` warning   | Expected on the first deploy. Set the `BASE_URL` repo variable to the printed URL.          |
| Bug reports save but no GitHub issue appears         | `github-token` has no `ENABLED` version, so the deploy skipped it. Add one and deploy again. |
| `POST /internal/prefill` returns `404`               | `prefill-token` has no `ENABLED` version, so the deploy skipped it. Add one and deploy again. |
| History is missing after a deploy                    | No group existed at boot, or it is not the first group. Create the first group, deploy again.|
| First boot logs `no matching backups found`          | The replica is empty. Normal. The revision starts a fresh database and replicates it.       |
| Deploy fails at `Verify the live replica`             | The replica is corrupt. Follow [Database recovery](database-recovery.md) before deploying.  |
| `database disk image is malformed (11)`               | The running revision restored a corrupt replica. Follow [Database recovery](database-recovery.md). |
| `refusing GCS writer lease ... when APP_ENV!=prod`   | Non-prod run pointed at a `gs://` replica. Set `APP_ENV=prod`, or `ALLOW_GCS_LEASE=1` for manual recovery. |
| `writer lease held by another instance`              | Predecessor held `writer.lock` past the 50s wait; check the logged `K_REVISION` holder ID and expiry. |
| Deploy fails after `Drain the old revision`           | Check the build and boot logs. The failure step sets scaling back to automatic.            |
