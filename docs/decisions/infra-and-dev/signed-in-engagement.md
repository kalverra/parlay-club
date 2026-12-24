---
id: adr-signed-in-engagement
title: Signed-in engagement
type: decision
summary: Record signed-in screen time and named button taps by account in the app's own logs, and count unique users from those records.
area: infra-and-dev
touched:
    - ARCHITECTURE.md
    - cmd/server
    - deploy/monitoring
    - deploy/monitoring/metrics
    - internal/auth
    - internal/web
    - scripts
    - web/static
    - web/templates
related:
    - access
    - architecture
    - deploy
    - routes
closed: "2026-12-24"
builds_on:
    - adr-arcade-mode-ticket-stubs
    - adr-production-health-monitoring
---

# Signed-in engagement

## Context

The Daily Active Users chart is wrong. It showed 17 users on December 13, when 3 people used the app.

The app counts by account, not by IP or device. But it remembers who it has already counted only in memory, and it
forgets on every restart. The app scales to zero and restarted 3 to 23 times a day over the last two weeks, so one
person is counted again after each start.

| Day | Chart | Real users |
| --- | ----- | ---------- |
| December 13 | 17 | 3 |
| December 17 | 7 | 1 |
| December 20 | 12 | 3 |
| December 23 | 5 | 2 |

The chart's days also do not line up with Eastern calendar days. The page-view line beside it counts signed-out traffic:
of 695 views in the last week, 60 were the login page and 95 were home page redirects.

Nothing records who did what. Request logs carry no account, tap timings leave it out on purpose, and nothing measures
time on a screen. Tap timings also skip the Live, Pick'em, and Recap screens and every button that saves something.

## Goals and non-goals

**Why now:** New screens such as Live keep landing, and we cannot see whether anyone uses them.

**Goals:**

- Show exact unique signed-in users per Eastern day, week, and month. Restarts and extra devices never add a user.
- Show active time per screen, in total and per person. Time stops when the app is hidden or left idle.
- Show which named buttons get used, how often, and by how many people.
- Cover every signed-in screen, and fail a test when a new one is missing.
- Label people by first name and last initial, and count them by account number so two people with the same label stay
  separate. Never log emails, full last names, typed text, or raw page addresses.
- Tell people in the app's docs what is recorded.

**Non-goals:**

- Tracking signed-out visitors, or tracking anyone by IP address, device, or a new cookie.
- Adding an outside analytics service, session replay, or a user-facing stats page.
- Correcting past days on the chart. The old entries hold account numbers, so a one-off count is still possible until
  the logs expire after 30 days.
- Alerting on engagement.

## Decision

Record signed-in screen time and named button taps by account in the app's own logs, and count unique users from those
records.

### Before

```mermaid
flowchart LR
  VISIT["Signed-in page load"] --> MEM["In-memory seen list<br/>lost on restart"]
  MEM --> COUNT["Count log lines"] --> WRONG["Inflated daily users"]
```

### After

```mermaid
flowchart LR
  PHONE["Browser: active screen time<br/>and named taps (NEW)"]
  PHONE --> SERVER["Server adds the account<br/>from the session (NEW)"]
  SERVER --> LOGS["Structured logs"]
  LOGS --> USERS["Distinct accounts per day (CHANGED)"]
  LOGS --> SCREENS["Time by screen and person (NEW)"]
  LOGS --> TAPS["Taps by button and person (NEW)"]
```

Counting distinct accounts when the chart is read makes duplicate log lines harmless. Saving the "seen today" list to
the database would fix the daily count, but it adds writes and answers nothing about screens or buttons. An outside
analytics product would answer everything, but it sends friends' activity to another company and adds a script to every
page.

Buttons get short, fixed names instead of being captured from page text, so a wording change does not split the history
and nothing personal leaks into a log.

This reverses part of `mobile-tap-telemetry`, which ruled out user-level tracking. The tap latency data stays anonymous;
engagement is a separate record.

`complexity: medium` fits because browser timing, sign-in, logs, and charts must agree on screen and button names.
`risk: medium` fits because phone background behavior is hard to test automatically and the records are personal, but a
failure cannot block a page or change app data.

## Overview

### Before

```mermaid
flowchart LR
  VISIT["Signed-in load of a web shell page"] --> MEM["In-memory seen list<br/>lost on restart"]
  MEM --> COUNT["Count of log lines"] --> WRONG["Inflated daily users"]
```

### After

```mermaid
flowchart LR
  LOAD["Signed-in full page"] --> VIEW["page view lines"]
  PHONE["Browser: active time<br/>and named taps"] --> BEACON["POST /engagement<br/>server adds the account"]
  BEACON --> LINES["screen time and button tap lines"]
  VIEW --> METRICS["Log-based metrics"]
  LINES --> METRICS
  METRICS --> DASH["Dashboard: distinct accounts,<br/>time, views and taps"]
  VIEW --> DIGEST["Weekly digest: distinct accounts<br/>per Eastern day, week and month"]
  LINES --> DIGEST
```

## Consequences

- Easier: Counting people. Restarts, extra devices, and duplicate lines no longer add users.
- Easier: Seeing which screens and buttons get used, and by whom, with no new database writes or outside service.
- Harder: Adding a screen or control. A full-page route needs a screen name, and a button or saving control needs an
  allowlisted `data-track` name. Tests fail otherwise.
- Harder: Privacy. Logs and metric labels now tie activity to a short personal label.
- Revisit: Metric series and labels if the club passes 50 people.

## Alternatives considered

- Saving the "seen today" list in the database: fixes the daily count, but adds writes and says nothing about screens or
  buttons.
- A database table of engagement events: adds writes on top of logs the app already keeps.
- An outside analytics product: sends friends' activity to another company and adds a script to every page.
- SQL charts over the logs: support for them was not confirmed.
- Button names taken from page text: a wording change would split history, and personal data could reach the logs.
- Tracking by IP address, device, or a new cookie: the account already identifies a signed-in person.
- `increase()` for dashboard counts: it doubled counts on live data, so the queries use `sum_over_time`.

## Implementation notes

- Signing out needed its own flush. The session is cleared before the browser's page-close event, so the sign-out form
  sends the beacon first.
- One shared button meant either join or lock. It became two buttons so each has a fixed name. A select that saves on
  change has no button, so its change counts as the tap.
- A distinct-user total over the logs can cover more days than the rest of the weekly digest. The digest states where
  its user window starts and marks cut-off or unfinished periods.
- A tap counts the press, not a completed action.
- The server refuses a whole beacon if any tap name or the path is unknown. Removing or renaming one loses the time and
  taps sent by pages still open from before the deploy.
- A screen reached by changing the address in place records time and taps under its name, but no page view.
- The new metrics start empty, so the 7-day and 30-day user counts fill in only from the deploy onward. Past days on the
  old chart were not corrected.

## Follow-ups

- After deploy, run `deploy/monitoring/apply.sh`, then check that every "Who uses what?" panel loads and that the
  24-hour unique users match the distinct `user_id` count in the raw logs.
- Check active time on a real phone against a stopwatch, within 5 seconds: switch apps, lock the phone, go idle, go
  back, change screens in place, and sign out. The handoffs record no run of this check, and automated tests only read
  the browser script as text.
