# Task 10

## Done

- Added 6-panel Cloud Monitoring dashboard in `deploy/monitoring/dashboard.json` covering Cloud Run request latency (p50/p95), startup latency (p95) and instance count, memory and CPU utilization (p95), daily billable instance time, HTTP 4xx/5xx counts, and GCS bucket bytes plus `ListObjects`/`WriteObject` Class A ops.
- Added idempotent `deploy/monitoring/apply.sh` to create/update the email notification channel, dashboard (with `etag` update support), `parlay_refresh_failures` log-based metric, three alert policies (memory >70% for 5m, HTTP 5xx >=3 in 5m, refresh/prefill failures >=1 in 15m), and the `$5` monthly billing budget notification channel link.
- Linked `deploy/monitoring/apply.sh` and `deploy/monitoring/dashboard.json` from `docs/runbooks/deploy.md`.

## Deviations

None.

## Open issues

None.

## Next-phase notes

Run `deploy/monitoring/apply.sh PROJECT_ID ALERT_EMAIL` during Phase 6 after `us-east1` cutover to activate the dashboard, alerts, and billing budget email notifications.

## Commit

ops(monitoring): add Cloud Monitoring dashboard and alert setup

Give operators free-tier visibility into Cloud Run latency, utilization, billable instance time, errors, and GCS Class A operations alongside automated email alerts for memory pressure, 5xx spikes, refresh failures, and billing thresholds.
