## Done

- Removed the dead `parlay_eval_snapshot_failures` metric and `Parlay Club — Eval Snapshot Failures` policy definitions, the `Eval Snapshot Failures` dashboard tile, and the test assertions that covered them.
- Added both retired names to `deploy/monitoring/retired.json` so `apply.sh` deletes the live GCP metric and policy, with `monitoring_test.go` and `definitions_test.go` tracking the retired entries and reduced policy count (11 → 10).
- Kept the Cloud Run HTTP 429 alert and its tests intact.
- No additional code changes were needed this turn: the cleanup was already landed in the working tree by the Phase 2 review fix pass, and `go test ./deploy/monitoring/...` passes.

## Deviations

None.

## Open issues

None.

## Next-phase notes

- Phase 4 still owns publishing versioned reports from `backup.yml` and `deploy.yml` and adding the `mise run eval-report` task.
- Running `deploy/monitoring/apply.sh` against GCP will remove the live retired metric and policy; the dashboard and remaining ten alerts apply unchanged.

## Commit

chore(monitoring): retire eval snapshot alert

Production no longer runs background eval-snapshot refreshes, so the failure metric, policy, and dashboard tile could never fire and only kept dead monitoring configuration alive.
