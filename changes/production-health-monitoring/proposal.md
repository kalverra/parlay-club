---
slug: production-health-monitoring
status: implementing
created: "2026-12-24"
summary: Rebuild the dashboard and alerts around what users feel, so stalls, refused requests, failed starts, and backup trouble send an email and routine noise does not.
accepted_by:
    - Adam Hamrick
accepted_at: "2026-12-24T15:27:35Z"
area: infra-and-dev
complexity: medium
risk: medium
---

# Production health monitoring

## Context

The worst production problems send no alert. On December 23 and 24, 53 page loads took more than 10 seconds, and some
took 42. Every one returned 200, so the 5xx alert stayed quiet. No alert watches speed.

A review of the live project on December 24 found these problems:

| Area | What is wrong | Evidence |
| ---- | ------------- | -------- |
| Slow pages | No latency alert | 53 page loads over 10 s on December 23 and 24 |
| Refused requests | The 429 alert is in the repo but was never applied | 42 requests gave up waiting for an instance in 14 days |
| Failed starts | No alert | 14 `exit(1)` crashes and 13 failed startup probes in 14 days |
| Backups | No alert on replication errors or a lost writer lease | One of each, on December 12 and 13 |
| Eval snapshots | The metric and alert are in the repo but were never applied | 45 failures in 14 days |
| Refresh failures | Alerts on a single failure, and misses a total prefill failure | Failures on 9 of 14 days |
| Request latency chart | Counts live-update streams as slow requests | Hourly p95 peaks at 923 s |
| Percentile charts | Average each revision's p95, which is not a p95 | Most latency panels |
| Record page | Logs no database or render time | 42 s requests with every phase at 0 |
| Log severity | App errors reach Cloud Logging with no severity | Filtering by `ERROR` hides all of them |

The dashboard is also one flat grid of 14 panels. Cost and storage charts sit beside user-facing ones, and per-route
charts draw many thin lines from very little traffic.

## Goals and non-goals

**Why now:** People hit 40-second pages this week, and we learned about it from a manual log search.

**Goals:**

- Send an email when signed-in pages stall, requests are refused, the app fails to start, or replication fails.
- Replaying the December 13, 20, and 23 log patterns against the new rules would have raised an alert for each.
- Alert on refresh failures only when they repeat or a whole prefill fails.
- Give every alert a short note that says what it means and where to look first.
- Leave live-update streams out of latency numbers, and compute percentiles across all requests.
- Give app logs a severity Cloud Logging understands, and give every main page database and render timings.
- Order the dashboard by question: is it up, is it fast, is the data fresh, what does it cost.
- Make it obvious when the live setup no longer matches the repo.

**Non-goals:**

- Fixing the stalls, crashes, or refused requests. This change makes them visible.
- Measuring who uses what. `signed-in-engagement` covers that.
- Adding an outside monitoring service, or a constant uptime probe that keeps the instance awake.
- Changing the credit floors or the billing budget.

## Decision

Rebuild the dashboard and alerts around what users feel, and keep everything else as supporting detail.

### Before

```mermaid
flowchart LR
  APP["App and platform logs"] --> GRID["Flat grid of 14 panels"]
  APP --> OLD["Alerts: memory, 5xx, any refresh failure, credits"]
  SLOW["Stalls, refused requests,<br/>failed starts, backup errors"] -.->|"no alert"| NOBODY["Nobody hears"]
```

### After

```mermaid
flowchart LR
  APP["App logs with severity<br/>and full timings (CHANGED)"] --> SIGNALS["Clean signals<br/>no streams (CHANGED)"]
  PLATFORM["Platform and replication logs"] --> SIGNALS
  SIGNALS --> DASH["Dashboard sections:<br/>up, fast, fresh, cost (CHANGED)"]
  SIGNALS --> PAGE["Alerts on stalls, refusals,<br/>failed starts, backups (NEW)"]
  REPO["Repo definitions"] -->|"drift check (NEW)"| DASH
```

This keeps the free Cloud Monitoring path the app already uses. A regular uptime probe is the obvious alternative, but
the app scales to zero, so each probe would restore the database and bill for a start. The cost of skipping it is that
an outage with no visitors stays unseen until someone opens the app.

Traffic is small, so alerts count bad events instead of using percentages, which one slow request could swing.

`complexity: medium` fits because app logs, metric definitions, and alert rules must agree on the same fields.
`risk: medium` fits because a wrong rule fails silently and tests cannot fully exercise Cloud Monitoring, but no user
data or request behavior changes.
