# Close-out

## Overview

### Before

```mermaid
flowchart LR
  APP["App and platform logs"] --> GRID["Flat grid of 14 panels"]
  APP --> OLD["Alerts: memory, 5xx, any refresh failure,<br/>eval snapshots, credits"]
  SLOW["Stalls, refused requests,<br/>failed starts, backup and prefill errors"] -.->|"no alert"| NOBODY["Nobody hears"]
  HEREDOC["Metric and policy heredocs<br/>inside apply.sh"] --> LIVE["Live project"]
  LIVE -.->|"renamed or stale items<br/>stay live"| DRIFT["Drift unseen"]
  APPLOG["App logs with zerolog level,<br/>no Cloud Logging severity"] --> LIVE
```

### After

```mermaid
flowchart LR
  APP["App logs with severity<br/>and phase timings"] --> SIGNALS["Clean signals<br/>and log-based metrics"]
  PLATFORM["Platform and replication logs"] --> SIGNALS
  FILES["metrics/*.json<br/>policies/*.json<br/>dashboard.json"] --> APPLY["apply.sh"]
  FILES --> CHECK["apply.sh --check<br/>read only, exit 1 on drift"]
  APPLY --> LIVE["Live project"]
  CHECK --> LIVE
  RETIRED["retired.json<br/>exact names only"] --> APPLY
  SIGNALS --> DASH["Dashboard: up, fast, fresh, cost"]
  SIGNALS --> ALERTS["Alerts with meaning, first check,<br/>runbook link, 30-minute auto-close"]
```

## Consequences

- **Easier:** bad production days now raise email for stalls, refused requests, failed starts, backup trouble, prefill failures, and repeat refresh or eval failures, with a note saying what each alert means and where to look first.
- **Easier:** the dashboard answers four questions in order, shows true percentiles across all requests, excludes live-update streams, and counts views correctly.
- **Easier:** metric and policy definitions exist as files that apply, check, and tests all read, so the live project can be compared to the repo without writing.
- **Easier:** slow-page diagnosis has database and render timings on every main page, and app errors carry a Cloud Logging `severity` beside the old `level`.
- **Harder:** every new metric or policy is a JSON file plus filter and threshold tests, and renaming a log message named by a filter breaks those tests on purpose.
- **Harder:** the live rules still need a person to apply and verify after merge; tests pin filters but cannot prove a rule fires in production.
- **Revisit:** refresh and eval thresholds after the first week of real email; keep them high before muting them.

## Alternatives considered

- **Percentage alert thresholds.** Traffic is small enough that one slow request swings a percentage, so alerts count bad events in a window instead.
- **A constant uptime check.** The app scales to zero, so every probe would restore the database and pay for a start. Accepted cost: an outage with no visitors goes unseen until someone visits.
- **An outside monitoring service.** Keeping the existing free Cloud Monitoring path avoids new cost and setup, and platform logs already hold cold starts and requests that never reach the app.
- **Deleting every live `parlay` item not in the repo.** Too risky if a manual item exists; `apply.sh` deletes only exact names from the retired list and reports the rest.
- **Alerting on single refresh or eval failures.** Those failures are common today, so thresholds are raised to repeated failures and total prefill failure is its own alert.
- **Using the platform request-latency metric for the latency panels.** It includes live-update streams and cannot filter by path, so the slow-request rule and latency panels use filtered log data.

## Implementation notes

- The design did not name the retired-name file; it shipped as `deploy/monitoring/retired.json` with `metrics`, `policies`, and `dashboards` arrays. Matching is literal, so near-matches are ignored.
- The first pass of the 429 and 5xx policies lacked pinned response-code filters. The replay table now pins each response-code filter so those alerts cannot fire on unrelated traffic.
- `docs/runbooks/deploy.md#monitoring-and-alerts` is the anchor every policy's documentation links to; renaming or moving that heading breaks the alert notes.
- The new log-based metrics hold no history. They stay empty until matching log lines occur after the next deploy, so their panels and alerts need about a week of real traffic to prove out.
- Production events carry both `severity` and `level`; existing log queries still use `jsonPayload.level`. Filters can use `severity` only after the new logger deploys.
- Service-backed reads such as `record.LoadSeason` and `research.LoadBet` are counted as database time, matching existing analyzer and slips spans. Research board loads record board time separately.
- The visitor panel remains in **Is it up?** until `signed-in-engagement` replaces it.
- The helper `apply.sh --check` also reports a missing email notification channel because policies render `${CHANNEL_NAME}`.

## Follow-ups

- After merge, run `deploy/monitoring/apply.sh PROJECT_ID ALERT_EMAIL`, then `--check` and confirm it reports no drift.
- Open every dashboard panel after apply and confirm it loads without error; then confirm the new slow-request, failed-start, backup, and prefill metrics show data in the first week.
- After the first week, review alert email counts and adjust refresh, eval, backup, and prefill thresholds if noise or gaps appear; raising noisy thresholds comes before muting.
- Add log-based metric filters for app errors using `severity>=ERROR` once deployed, and retire any old `jsonPayload.level` error queries that become redundant.
- Replace the visitor panel in **Is it up?** when `signed-in-engagement` lands.
- If an unvisited outage matters later, propose a low-cost external probe that accounts for the scaled-to-zero start cost; that was explicitly out of scope here.
