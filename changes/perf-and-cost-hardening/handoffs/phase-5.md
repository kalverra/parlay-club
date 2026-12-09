# Phase 5: Phase 5: Minimal free Cloud Monitoring dashboard, alerts, and weekly stats script

## Done

### Task 10: Add `deploy/monitoring/dashboard.json` (6-panel Cloud Run + GCS dashboard) and…

- Added 6-panel Cloud Monitoring dashboard in `deploy/monitoring/dashboard.json` covering Cloud Run request latency (p50/p95), startup latency (p95) and instance count, memory and CPU utilization (p95), daily billable instance time, HTTP 4xx/5xx counts, and GCS bucket bytes plus `ListObjects`/`WriteObject` Class A ops.
- Added idempotent `deploy/monitoring/apply.sh` to create/update the email notification channel, dashboard (with `etag` update support), `parlay_refresh_failures` log-based metric, three alert policies (memory >70% for 5m, HTTP 5xx >=3 in 5m, refresh/prefill failures >=1 in 15m), and the `$5` monthly billing budget notification channel link.
- Linked `deploy/monitoring/apply.sh` and `deploy/monitoring/dashboard.json` from `docs/runbooks/deploy.md`.

### Task 11: Add `scripts/weekly-stats.py` (stdlib-only 7-day digest of slow routes, errors, cold…

- Added stdlib-only `scripts/weekly-stats.py` that uses `gcloud auth print-access-token` to query Cloud Logging, Cloud Monitoring, and Cloud Storage for the last 7 days (configurable via `--days`) and prints a compact digest of top slow non-SSE routes (p50/p95/max + response MB), 4xx/5xx counts, cold starts, `slow sqlite` counts, paid Odds/Parlay API refresh calls, Litestream snapshot/GCS bucket size, and projected 30-day GCP spend vs. free-tier limits.
- Added `--from-fixture` and `--json` flags to `scripts/weekly-stats.py` plus unit tests in `scripts/weekly_stats_test.py` (`python3 -m unittest -v scripts/weekly_stats_test.py` passes).
- Wired `tasks.stats` in `mise.toml` (`mise run stats`).

## Deviations

None.

## Open issues

None.

## Next-phase notes

### Task 10

Run `deploy/monitoring/apply.sh PROJECT_ID ALERT_EMAIL` during Phase 6 after `us-east1` cutover to activate the dashboard, alerts, and billing budget email notifications.

### Task 11

Run `mise run stats` after the Phase 6 `us-east1` cutover to verify live Cloud Run latencies, cold starts, snapshot size, and projected monthly spend.

## Files touched

- `deploy/monitoring/apply.sh`
- `deploy/monitoring/dashboard.json`
- `docs/runbooks/deploy.md`
- `mise.toml`
- `scripts/__pycache__/weekly-stats.cpython-315.pyc`
- `scripts/__pycache__/weekly_stats_test.cpython-315.pyc`
- `scripts/weekly-stats.py`
- `scripts/weekly_stats_test.py`

## Run log

- Mode: 
- Checkpoints: task-10, task-11
- Verify: verify passed: test reused; skipped: gv-fix (no matching files), generate (no matching files), lint (no matching files), actionlint (no matching files)
- Rounds used: 1 of 3; verify failures: 0
