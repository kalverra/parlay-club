---
slug: production-health-monitoring
run: 20261224-153309-production-health-monitoring
outcome: done
generated: 2026-12-24T16:03:11Z
---

# Run summary: production-health-monitoring

## Outcome

- Status: done
- Branch: production-health-monitoring
- Close-out: written
- Close: pending
- Final verdict: claude@claude-sonnet-5-6 approved (issues: 0)

## Totals

- Tasks: 6 of 6
- Phases: 3
- Checkpoints: 7
- Duration: 27m32s
- Cost: $2.63
- Fresh input tokens: 620752
- Cache read tokens: 18802359
- Cache write tokens: 392166
- Output tokens: 186638

| Model | Tokens | Cost |
| --- | ---: | ---: |
| claude-sonnet-5-6 | 6080916 | $2.40 |
| fireworks-ai/accounts/fireworks/models/deepseek-v4p1-flash-1214 | 13864467 | $0.22 |
| claude-haiku-5-5 | 56532 | $0.0049 |

## Where the time went

| Bucket | Time | Share |
| --- | ---: | ---: |
| Worker model | 9m41s | 35% |
| Worker commands | 2m56s | 11% |
| Worker other | 7m7s | 26% |
| Gate checks | 46s | 3% |
| Review | 3m25s | 12% |
| Other | 3m38s | 13% |

Slowest commands:

| Command | Kind | Count | Time |
| --- | --- | ---: | ---: |
| `good-vibes verify --exec -- go test -race ./...` | other | 2 | 1m25s |
| `good-vibes verify test` | other | 3 | 14s |
| `gcloud --version 2>/dev/null` | other | 1 | 11s |
| `good-vibes verify lint` | other | 4 | 10s |
| `gcloud logging metrics list --help` | other | 1 | 7s |

Duplicate work:

- `go test -short ./...`: 1 run, 5s; the gate ran `test` 5 times, 24s.
## Phases

### Phase 1: Better signals from the app

Tasks:

- [x] Write `severity` beside `level` in production logs, with tests for every level and for unchanged dev output.
- [x] Record database and render time on the Record Book, member, Recap, Live, Pick'em, and Research pages, with handler tests.

Phase totals: 2 checkpoints, 4m30s, $0.07, 6238300 input / 39669 output / 6021584 cache read / 0 cache write tokens

Checkpoints: task-1, task-2 Review fixes: 0 Integration checks: 0

#### Done

### Task 1: Write `severity` beside `level` in production logs, with tests for every level and for…

- Production logs now write Cloud Logging's `severity` field beside zerolog's `level`.
- Severity mapping: trace and debug to DEBUG, info to INFO, warn to WARNING, error to ERROR, fatal and panic to CRITICAL.
- Dev console output is unchanged and carries no `severity` field.
- Tests cover every level in production and confirm unchanged dev output.

### Task 2: Record database and render time on the Record Book, member, Recap, Live, Pick'em, and…

- Record Book, member, Recap, Live, Pick'em, and Research handlers now record database time with `web.AddDBTiming`.
- Record Book and member pages render through `renderPageCtx`, and the Research render/partial helpers now record render time with `web.AddRenderTiming`.
- `TestMainPagesRecordPhaseTimings` covers `/record`, `/record/members/{id}`, `/recap`, `/live`, `/pickem`, and `/research` with nonzero and bounded database and render timings.

### Phase 2: Definitions as files with a drift check

Tasks:

- [x] Move each metric and policy from `apply.sh` into its own JSON file with no change in meaning, and point the existing tests at the files.
- [x] Add `apply.sh --check` and the retired names list, with fake `gcloud` tests, and document both in `docs/runbooks/deploy.md`.

Phase totals: 2 checkpoints, 5m55s, $0.06, 2863545 input / 52883 output / 2730140 cache read / 0 cache write tokens

Checkpoints: task-3, task-4 Review fixes: 0 Integration checks: 0

#### Done

### Task 3: Move each metric and policy from `apply.sh` into its own JSON file with no change in…

- All 12 log-based metrics now live in `deploy/monitoring/metrics/*.json` and all seven alert policies in `deploy/monitoring/policies/*.json`, including the previously inline `parlay_refresh_failures` metric.
- `apply.sh` renders `${SERVICE}` and `${CHANNEL_NAME}` placeholders from each file and applies them through the existing loops and `gcloud` commands; definitions are unchanged in meaning.
- Existing monitoring tests now read the JSON definition files directly, and the script assertions check the directory loops instead of inline heredoc calls.

### Task 4: Add `apply.sh --check` and the retired names list, with fake `gcloud` tests, and…

- `deploy/monitoring/apply.sh --check PROJECT_ID ALERT_EMAIL [BILLING_ACCOUNT]` renders the repo definitions, reads the live metrics, policies, dashboards, and notification channel, reports missing, changed, unknown `parlay` items, retired items still live, and a missing channel, exits 1 on drift, and never calls a write command.
- `deploy/monitoring/retired.json` holds exact retired metric names and policy/dashboard display names; `apply.sh` deletes only exact matches from that list and ignores near-matches.
- Fake `gcloud` integration tests in `deploy/monitoring/apply_test.go` cover no drift, a missing policy, a changed threshold, unknown items, retired item reporting, exact retired deletion, and read-only check behavior.
- `docs/runbooks/deploy.md` documents `--check` and `retired.json`, staying within the runbook line budget (299 lines).

### Phase 3: Alerts and dashboard

Tasks:

- [x] Add the slow request, failed start, backup, and prefill metrics and policies, change the refresh, 429, and eval thresholds, and give every policy documentation, with tests for the table above.
- [x] Rebuild the dashboard into the four sections with corrected percentile and count queries, and rewrite the monitoring section of `docs/runbooks/deploy.md` with what each alert means and what to check first.

Phase totals: 3 checkpoints, 16m39s, $2.49, 10578657 input / 91289 output / 9929885 cache read / 392166 cache write tokens

Checkpoints: task-5, task-6, final Review fixes: 0 Integration checks: 0

#### Done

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

## Final gate

- Rounds used: 2; verify failures: 0
- Final verify: passed
- Open issues: none

## Ship

- Sync: none
- Recipe: ask
