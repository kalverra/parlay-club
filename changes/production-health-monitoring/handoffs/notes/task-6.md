## Done

- Rebuilt `deploy/monitoring/dashboard.json` as a 12-column mosaic with section headers for **Is it up?**, **Is it fast?**, **Is the data fresh?**, and **What does it cost?**, covering the new slow request, failed start, backup, and prefill signals plus the existing panels.
- Corrected percentile charts to use `histogram_quantile` over `_bucket` series, limited per-route panels to the top 5 routes over one hour, and changed count panels to `sum_over_time` instead of `increase`.
- Combined the two credit panels into one **Paid API Credits Remaining** chart with both providers and all four floor thresholds, and kept the visitor panel in **Is it up?** until `signed-in-engagement` replaces it.
- Rewrote the monitoring section of `docs/runbooks/deploy.md` with the four dashboard sections and a table of every alert's meaning and first check, and updated the `apply.sh` usage text and dashboard tests.

## Deviations

None.

## Open issues

None.

## Next-phase notes

This is the last task in the change. After merge, run `deploy/monitoring/apply.sh PROJECT_ID ALERT_EMAIL`, then `--check`, confirm every dashboard panel loads, and verify data arrives for the new log-based metrics in the first week. Dashboard PromQL queries were checked against live Cloud Monitoring; the new metrics start empty until the next requests/deploys produce log lines.

## Commit

feat(monitoring): rebuild dashboard and alert docs

Percentile panels averaged per-revision p95 values, streams polluted latency, and counts doubled with `increase`, while the runbook still listed the old alerts. The dashboard now follows the four health questions, and every alert documents what it means and what to check first.
