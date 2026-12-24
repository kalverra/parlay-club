## Done

- `deploy/monitoring/apply.sh --check PROJECT_ID ALERT_EMAIL [BILLING_ACCOUNT]` renders the repo definitions, reads the live metrics, policies, dashboards, and notification channel, reports missing, changed, unknown `parlay` items, retired items still live, and a missing channel, exits 1 on drift, and never calls a write command.
- `deploy/monitoring/retired.json` holds exact retired metric names and policy/dashboard display names; `apply.sh` deletes only exact matches from that list and ignores near-matches.
- Fake `gcloud` integration tests in `deploy/monitoring/apply_test.go` cover no drift, a missing policy, a changed threshold, unknown items, retired item reporting, exact retired deletion, and read-only check behavior.
- `docs/runbooks/deploy.md` documents `--check` and `retired.json`, staying within the runbook line budget (299 lines).

## Deviations

None.

## Open issues

None.

## Next-phase notes

The design did not name the retired list file; it is `deploy/monitoring/retired.json` with `metrics`, `policies`, and `dashboards` string arrays. Phase 3 definitions will be picked up by `--check` automatically because it scans `metrics/*.json` and `policies/*.json`; keep retired lists exact, since matching is literal. Check mode also reports a missing email notification channel because policy files render `${CHANNEL_NAME}`.

## Commit

feat(monitoring): add drift check and retired list

Renamed or stale metrics and policies stayed live, and nothing proved the live project matched the repo. The script can now report drift without writing and delete only explicitly retired names.
