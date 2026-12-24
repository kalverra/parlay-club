# Design: Production health monitoring

## Key decisions

**Approach:** Keep Cloud Monitoring and log-based metrics. Alert on counts of bad events from the platform's own logs,
because the app's logs miss cold starts and requests that never reached it. Ruled out: percentage alerts (too little
traffic), a constant uptime check (wakes the scaled-to-zero app), and an outside service.

**Touches:** The monitoring folder, the production logger, phase timing on a few page handlers, and the deploy runbook.
Request behavior, page content, credit floors, and the budget stay the same.

**Done when:** The new rules, replayed on December 11 to 24, flag the 13th, 20th, 23rd, and 24th, and the live project
matches the repo with nothing missing.

## Context

- `deploy/monitoring/apply.sh` holds every metric and policy as an inline JSON heredoc. It matches policies and the
  dashboard by `displayName`, so renaming one leaves the old copy live. `monitoring_test.go` parses those heredocs.
- The live project lacks `parlay_eval_snapshot_failures` and the **HTTP 429s** and **Eval Snapshot Failures** policies.
- `newLogger` in `cmd/server/main.go` writes zerolog's `level`. Cloud Logging reads `severity`, so app errors arrive
  with none. Existing queries read `jsonPayload.level`, so that field stays.
- `withRequestTiming` already skips live-update streams, so `parlay_endpoint_latency_ms` has none. The platform metric
  `run.googleapis.com/request_latencies` includes them and cannot filter by path.
- App durations exclude the wait for a cold start. On December 23 the platform logged 15.5 s for a home page load that
  the app logged as 8.6 ms.
- Handlers report phases with `web.AddDBTiming` and `web.AddRenderTiming`. The Record Book, Recap, Live, Pick'em, and
  Research pages miss one or both.
- Litestream writes plain text lines such as `level=ERROR msg="sync error"`, so they appear in `textPayload`.

## Approach

### Before

```mermaid
flowchart LR
  HEREDOC["Heredocs in apply.sh"] --> LIVE["Live project"]
  PLATFORM["Platform latency<br/>with streams"] --> LIVE
  APPLOG["App logs, no severity"] --> LIVE
```

### After

```mermaid
flowchart LR
  FILES["metrics/*.json<br/>policies/*.json<br/>dashboard.json"] --> APPLY["apply.sh"]
  FILES --> CHECK["apply.sh --check<br/>exit 1 on drift"]
  APPLY --> LIVE["Live project"]
  CHECK -->|"read only"| LIVE
  RETIRED["Retired names list"] --> APPLY
```

**Definitions as files.** Each metric and policy moves to its own JSON file with `${SERVICE}` and `${CHANNEL_NAME}`
placeholders. `apply.sh` renders and applies them. `--check` compares each field the repo sets with the live copy,
ignores fields the server adds, lists missing, changed, and unknown `parlay` items, and writes nothing. A short list of
retired names lets `apply.sh` delete exactly those items and no others.

**Alert rules.** Thresholds come from replaying the last 14 days.

| Policy | Source | Fires at | Days it would have fired |
| ------ | ------ | -------- | ------------------------ |
| Slow requests (new) | Platform request log, latency >= 10 s, no `/events` or `/internal/` | 3 in 5 min | 23, 24 |
| HTTP 429s (changed) | Platform request count | 3 in 5 min | 13, 20, 21, 24 |
| 5xx (kept) | Platform request count | 3 in 5 min | 13 |
| Failed starts (new) | Platform text `Container called exit(1)` | 1 in 15 min | 13, 17 |
| Backup trouble (new) | Litestream `level=ERROR`, or `writer lease lost` | 1 in 15 min | 12, 13 |
| Refresh failures (changed) | `refresh failed` | 5 in 15 min | 11, 12, 20, 23 |
| Prefill failed (new) | `game-day prefill failed` or `prefill: run` | 1 in 15 min | none |
| Eval snapshot failures (changed) | `eval snapshot refresh failed` | 5 in 15 min | 11, 13, 14, 20 |
| Memory, credits low, credit floor | Unchanged | Unchanged | Not replayed |

Every policy gets `documentation.content` with three lines: what it means, where to look, and the runbook link. Every
policy gets an auto-close of 30 minutes.

**Severity.** The production logger adds a hook that writes `severity` from the event's level: `DEBUG`, `INFO`,
`WARNING`, `ERROR`, `CRITICAL`. Dev console output does not change.

**Percentiles.** Panels over all routes use `histogram_quantile(0.95, sum by (le) (increase(..._bucket[...])))`, checked
against live data. Per-route panels show the top 5 routes over one hour instead of every route over 5 minutes. Counts
use `sum_over_time`, not `increase`: on live data `increase` returned 1,462 page views where the real count was 706.

**Dashboard.** A mosaic layout with a header for each section:

| Section | Panels |
| ------- | ------ |
| Is it up? | Alert status, 429 and 5xx counts, failed starts, backup errors |
| Is it fast? | Slow requests, app p50 and p95, slowest 5 routes, tap p95, startup time, slow SQLite |
| Is the data fresh? | Refresh and prefill failures, eval failures, provider latency and errors, credits |
| What does it cost? | Billable time, instances, memory and CPU, bucket size and writes |

The two credit charts become one with both floors. The visitor panel stays until `signed-in-engagement` replaces it.

## Verification

- Run `go test ./...`, `shellcheck`, and the lint checks.
- Definition tests parse every JSON file, check that each policy reads a metric the repo or the platform defines, has
  documentation, and uses no `increase` for counts.
- Logger tests cover each level in production and confirm dev output has no `severity`.
- Handler tests confirm nonzero database and render time on each page named above.
- Test `--check` and the retired list against a fake `gcloud`: no drift, a missing policy, a changed threshold, an
  unknown item, and proof that check mode never calls a write command.
- After merge, a person runs `apply.sh`, then `--check`, which reports no drift. Every panel loads without an error.
- Filter Cloud Logging by `severity>=ERROR` after the next deploy and find app errors there.

## Risks

- **A rule that never fires.** A wrong filter fails silently. The tests pin the filters, and the replay table is the
  baseline. New log-based metrics hold no history, so confirm data arrives in the first week.
- **Too much email.** Refresh and eval failures are common today. Raise their thresholds before muting them.
- **An outage with no visitors goes unseen.** Accepted in the proposal.
- **Deleting the wrong live item.** Only exact names in the retired list are deleted.
- **A changed log message breaks a metric.** Tests assert that each message a filter names still exists in the code.

## TODO

### Phase 1: Better signals from the app

Complexity: low (local logger and timing changes that follow existing patterns)

Risk: low (log output only, covered by unit tests)

- [x] Write `severity` beside `level` in production logs, with tests for every level and for unchanged dev output.
- [x] Record database and render time on the Record Book, member, Recap, Live, Pick'em, and Research pages, with handler
      tests.

### Phase 2: Definitions as files with a drift check

Complexity: medium (apply, check, and tests must agree on one format without changing live definitions)

Risk: medium (the script writes to the live project and is tested only against a fake `gcloud`)

- [x] Move each metric and policy from `apply.sh` into its own JSON file with no change in meaning, and point the
      existing tests at the files.
- [x] Add `apply.sh --check` and the retired names list, with fake `gcloud` tests, and document both in
      `docs/runbooks/deploy.md`.

### Phase 3: Alerts and dashboard

Complexity: medium (filters, metrics, alert rules, and charts must name the same fields)

Risk: medium (tests pin the definitions, but only the live project proves the queries)

- [x] Add the slow request, failed start, backup, and prefill metrics and policies, change the refresh, 429, and eval
      thresholds, and give every policy documentation, with tests for the table above.
- [x] Rebuild the dashboard into the four sections with corrected percentile and count queries, and rewrite the
      monitoring section of `docs/runbooks/deploy.md` with what each alert means and what to check first.

## Reviews

- [x] Final review: claude@claude-sonnet-5-6
