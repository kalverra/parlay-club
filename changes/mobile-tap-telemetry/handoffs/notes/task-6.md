# Task 6 note: Client interaction metric and dashboard panels

## Done

- Added the `parlay_client_interaction_ms` log-based distribution metric to `deploy/monitoring/apply.sh`. It filters on
  the `client timing` message and a present `duration_ms`, extracts the duration, and labels samples by `kind`, canonical
  `route`, and `basis`, with exponential buckets matching the other latency metrics.
- Added Client Tap Latency p50 and p95 panels to `deploy/monitoring/dashboard.json`, grouped by `kind`, `route`, and
  `basis` and placed beside the existing server latency panels. The dashboard now has 13 widgets.
- Added `deploy/monitoring/monitoring_test.go`, a test-only package that pulls the metric JSON out of `apply.sh` and
  checks the filter, value extractor, label extractors, label keys and types, bucket options, and that the script
  actually applies the metric. It also parses `dashboard.json` and checks both client panels' metric filters, grouped
  labels, legends, percentile aligners, and ms axis.
- Updated the panel count and metric list in `apply.sh`'s usage text and the count in `docs/runbooks/deploy.md`.

## Deviations

- The metric filter also scopes to `resource.labels.service_name="${SERVICE}"`, as every other metric in the script
  does. The design only named the message and `duration_ms` predicates; the service scope keeps the metric limited to
  this deployment.
- The validation test lives in `deploy/monitoring` as a test-only Go package so it runs under the existing
  `go test -short ./...` check. The metric definition stays an inline heredoc beside the others, and the test extracts
  that block instead of duplicating the config in a fixture.
- The task did not name docs, but the dashboard count in `docs/runbooks/deploy.md` would have gone stale, so it now says
  13 panels. The production lookup steps remain for the next task.

## Open issues

- The metric and its label values appear only after the next deploy and after a browser sends a valid beacon. Nothing
  will show in the dashboard until then.
- `apply.sh` has not been run against a project this pass; the checks cover JSON shape, shell syntax, and wiring, not
  the live Cloud Monitoring API accepting the descriptor.
- Phase 1's benchmark code is still absent from this worktree, so the design's baseline and `mise run bench` checks
  cannot pass from this tree. Unrelated to this task.
- Real-phone verification of tap samples, metric aggregation, and dashboard panels still needs a deployment; it belongs
  to the post-deploy smoke check.

## Next-phase notes

- Weekly stats must match exactly `message="client timing"` with a numeric `duration_ms`, summarize by `kind` and
  canonical route, and keep `basis` separate. Never fold the beacon's own HTTP request (`route="/client-timing"`,
  Debug) into tap latency.
- The metric name is `parlay_client_interaction_ms`; its Cloud Monitoring type is
  `logging.googleapis.com/user/parlay_client_interaction_ms`. `fcp_ms` is absent when `basis` is `dcl`.
- If the browser allowlist changes, the metric's `route` label can grow new values automatically; no metric change is
  needed, but the digest's route list and docs should follow `internal/web/client_timing.go`.
- The deploy runbook's new dashboard and digest fields, and local-dev before/after instructions, are the remaining
  phase 4 docs work.

## Commit

feat(monitoring): chart client tap latency

Production needs to see how long a phone waits, not just how long the server takes. The new distribution metric and
p50/p95 panels keep browser tap timings separate from request latency and label them only with bounded route and
milestone names.
