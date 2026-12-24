## Done

- Added log-based metrics and alert policies for slow requests, failed starts, backup trouble, and prefill failures.
- Changed the HTTP 429, refresh, and eval snapshot thresholds to match the replay table, and narrowed refresh failures to `refresh failed`.
- Gave every policy three-line documentation with a runbook link and a 30-minute auto-close.
- Added definition tests that check every metric and policy JSON file, replay thresholds, new filters, metric references, and that every log message named by a filter still exists in Go code.

## Deviations

None.

## Open issues

None.

## Next-phase notes

New metric names are `parlay_slow_requests`, `parlay_failed_starts`, `parlay_backup_trouble`, and `parlay_prefill_failures`; use those in the dashboard. New policy display names are `Parlay Club — Slow requests`, `Parlay Club — Failed starts`, `Parlay Club — Backup trouble`, and `Parlay Club — Prefill failed`. `docs/runbooks/deploy.md` still lists the old seven alerts and thresholds until task 6 rewrites that section. All policy documentation links to `https://github.com/kalverra/parlay-club/blob/main/docs/runbooks/deploy.md#monitoring-and-alerts`, so keep that heading and anchor.

## Commit

feat(monitoring): add slow and failure alerts

Production needed alerts for stalls, failed starts, backup trouble, and prefill failures, while the old refresh and eval thresholds were too noisy. Every alert now carries responder documentation and a 30-minute auto-close.
