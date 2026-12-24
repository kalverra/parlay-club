# Phase 2: Phase 2: Definitions as files with a drift check

## Done

### Task 3: Move each metric and policy from `apply.sh` into its own JSON file with no change in…

- All 12 log-based metrics now live in `deploy/monitoring/metrics/*.json` and all seven alert policies in `deploy/monitoring/policies/*.json`, including the previously inline `parlay_refresh_failures` metric.
- `apply.sh` renders `${SERVICE}` and `${CHANNEL_NAME}` placeholders from each file and applies them through the existing loops and `gcloud` commands; definitions are unchanged in meaning.
- Existing monitoring tests now read the JSON definition files directly, and the script assertions check the directory loops instead of inline heredoc calls.

### Task 4: Add `apply.sh --check` and the retired names list, with fake `gcloud` tests, and…

- `deploy/monitoring/apply.sh --check PROJECT_ID ALERT_EMAIL [BILLING_ACCOUNT]` renders the repo definitions, reads the live metrics, policies, dashboards, and notification channel, reports missing, changed, unknown `parlay` items, retired items still live, and a missing channel, exits 1 on drift, and never calls a write command.
- `deploy/monitoring/retired.json` holds exact retired metric names and policy/dashboard display names; `apply.sh` deletes only exact matches from that list and ignores near-matches.
- Fake `gcloud` integration tests in `deploy/monitoring/apply_test.go` cover no drift, a missing policy, a changed threshold, unknown items, retired item reporting, exact retired deletion, and read-only check behavior.
- `docs/runbooks/deploy.md` documents `--check` and `retired.json`, staying within the runbook line budget (299 lines).

## Deviations

None.

## Open issues

None.

## Next-phase notes

### Task 3

`apply.sh` now has `render_definition` and `json_field` helpers that `--check` can reuse. The refresh policy names `parlay_refresh_failures` literally, and every metric/policy file carries only `${SERVICE}` and `${CHANNEL_NAME}` placeholders. Definition filenames are `metrics/<slug>.json` and `policies/<slug>.json`.

### Task 4

The design did not name the retired list file; it is `deploy/monitoring/retired.json` with `metrics`, `policies`, and `dashboards` string arrays. Phase 3 definitions will be picked up by `--check` automatically because it scans `metrics/*.json` and `policies/*.json`; keep retired lists exact, since matching is literal. Check mode also reports a missing email notification channel because policy files render `${CHANNEL_NAME}`.

## Files touched

- `deploy/monitoring/apply.sh`
- `deploy/monitoring/apply_test.go`
- `deploy/monitoring/metrics/client-interaction.json`
- `deploy/monitoring/metrics/credit-floor-hits.json`
- `deploy/monitoring/metrics/dau.json`
- `deploy/monitoring/metrics/endpoint-db.json`
- `deploy/monitoring/metrics/endpoint-latency.json`
- `deploy/monitoring/metrics/eval-snapshot-failures.json`
- `deploy/monitoring/metrics/full-page-visits.json`
- `deploy/monitoring/metrics/odds-credits.json`
- `deploy/monitoring/metrics/refresh-failures.json`
- `deploy/monitoring/metrics/slow-sqlite.json`
- `deploy/monitoring/metrics/third-party-errors.json`
- `deploy/monitoring/metrics/third-party-latency.json`
- `deploy/monitoring/monitoring_test.go`
- `deploy/monitoring/policies/5xx.json`
- `deploy/monitoring/policies/credit-floor.json`
- `deploy/monitoring/policies/credits-low.json`
- `deploy/monitoring/policies/eval-snapshot-failures.json`
- `deploy/monitoring/policies/http-429.json`
- `deploy/monitoring/policies/memory.json`
- `deploy/monitoring/policies/refresh.json`
- `deploy/monitoring/retired.json`
- `deploy/monitoring/testdata/fake-gcloud`
- `docs/runbooks/deploy.md`

## Run log

- Mode: 
- Checkpoints: task-3, task-4
- Verify: verify passed: gv-fix reused, changed: docs/runbooks/deploy.md, mod 0s, lint reused, test reused, betterleaks 0s, shellcheck reused; skipped: generate (no matching files), actionlint (no matching files), hadolint (no matching files), weekly-stats-test (no matching files)
- Rounds used: 1 of 3; verify failures: 1
