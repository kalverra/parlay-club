# Phase 3: Phase 3: Alerts and dashboard

## Done

### Task 5: Add the slow request, failed start, backup, and prefill metrics and policies, change…

- Added log-based metrics and alert policies for slow requests, failed starts, backup trouble, and prefill failures.
- Changed the HTTP 429, refresh, and eval snapshot thresholds to match the replay table, and narrowed refresh failures to `refresh failed`.
- Gave every policy three-line documentation with a runbook link and a 30-minute auto-close.
- Added definition tests that check every metric and policy JSON file, replay thresholds, new filters, metric references, and that every log message named by a filter still exists in Go code.

### Task 6: Rebuild the dashboard into the four sections with corrected percentile and count…

- Rebuilt `deploy/monitoring/dashboard.json` as a 12-column mosaic with section headers for **Is it up?**, **Is it fast?**, **Is the data fresh?**, and **What does it cost?**, covering the new slow request, failed start, backup, and prefill signals plus the existing panels.
- Corrected percentile charts to use `histogram_quantile` over `_bucket` series, limited per-route panels to the top 5 routes over one hour, and changed count panels to `sum_over_time` instead of `increase`.
- Combined the two credit panels into one **Paid API Credits Remaining** chart with both providers and all four floor thresholds, and kept the visitor panel in **Is it up?** until `signed-in-engagement` replaces it.
- Rewrote the monitoring section of `docs/runbooks/deploy.md` with the four dashboard sections and a table of every alert's meaning and first check, and updated the `apply.sh` usage text and dashboard tests.

## Deviations

None.

## Open issues

None.

## Next-phase notes

### Task 5

New metric names are `parlay_slow_requests`, `parlay_failed_starts`, `parlay_backup_trouble`, and `parlay_prefill_failures`; use those in the dashboard. New policy display names are `Parlay Club — Slow requests`, `Parlay Club — Failed starts`, `Parlay Club — Backup trouble`, and `Parlay Club — Prefill failed`. `docs/runbooks/deploy.md` still lists the old seven alerts and thresholds until task 6 rewrites that section. All policy documentation links to `https://github.com/kalverra/parlay-club/blob/main/docs/runbooks/deploy.md#monitoring-and-alerts`, so keep that heading and anchor.

### Task 6

This is the last task in the change. After merge, run `deploy/monitoring/apply.sh PROJECT_ID ALERT_EMAIL`, then `--check`, confirm every dashboard panel loads, and verify data arrives for the new log-based metrics in the first week. Dashboard PromQL queries were checked against live Cloud Monitoring; the new metrics start empty until the next requests/deploys produce log lines.

## Files touched

- `deploy/monitoring/apply.sh`
- `deploy/monitoring/dashboard.json`
- `deploy/monitoring/definitions_test.go`
- `deploy/monitoring/metrics/backup-trouble.json`
- `deploy/monitoring/metrics/failed-starts.json`
- `deploy/monitoring/metrics/prefill-failures.json`
- `deploy/monitoring/metrics/refresh-failures.json`
- `deploy/monitoring/metrics/slow-requests.json`
- `deploy/monitoring/monitoring_test.go`
- `deploy/monitoring/policies/5xx.json`
- `deploy/monitoring/policies/backup-trouble.json`
- `deploy/monitoring/policies/credit-floor.json`
- `deploy/monitoring/policies/credits-low.json`
- `deploy/monitoring/policies/eval-snapshot-failures.json`
- `deploy/monitoring/policies/failed-starts.json`
- `deploy/monitoring/policies/http-429.json`
- `deploy/monitoring/policies/memory.json`
- `deploy/monitoring/policies/prefill-failures.json`
- `deploy/monitoring/policies/refresh.json`
- `deploy/monitoring/policies/slow-requests.json`
- `docs/runbooks/deploy.md`

## Run log

- Mode: 
- Checkpoints: task-5, task-6
- Verify: verify passed: gv-fix changed: docs/runbooks/deploy.md, mod 0s, lint 1.9s, test 3.1s, betterleaks 0s, shellcheck reused; skipped: generate (no matching files), actionlint (no matching files), hadolint (no matching files), weekly-stats-test (no matching files)
- Rounds used: 1 of 3; verify failures: 1
