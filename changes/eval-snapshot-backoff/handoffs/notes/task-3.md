## Done

- Added the `parlay_eval_snapshot_failures` DELTA/INT64 log-based metric in `deploy/monitoring/apply.sh` matching `resource.type="cloud_run_revision"`, `resource.labels.service_name="${SERVICE}"`, and `jsonPayload.message="eval snapshot refresh failed"`.
- Added the `"Parlay Club — HTTP 429s"` alert policy (`run.googleapis.com/request_count` with `metric.label.response_code="429"`, `ALIGN_SUM`/`REDUCE_SUM` over `300s`, `COMPARISON_GT` `0`).
- Added the `"Parlay Club — Eval Snapshot Failures"` alert policy (`logging.googleapis.com/user/parlay_eval_snapshot_failures`, `ALIGN_SUM`/`REDUCE_SUM` over `900s`, `COMPARISON_GT` `1`).
- Updated the `apply.sh` usage comment to list the new metric and seven alert policies.
- Added `TestEvalSnapshotFailureMetricAndAlerts` in `deploy/monitoring/monitoring_test.go` using a generalized `readJSONHeredoc` helper to parse and validate the metric and both policy heredocs.

## Deviations

None.

## Open issues

`deploy/monitoring/apply.sh` must be run manually against GCP after deploy so the new metric and alert policies are provisioned in production.

## Next-phase notes

All tasks in the design are complete; ready for closeout.
