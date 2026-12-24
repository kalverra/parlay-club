---
slug: signed-in-engagement
status: implementing
created: "2026-12-24"
summary: Record signed-in screen time and named button taps by account in the app's own logs, and count unique users from those records.
accepted_by:
    - Adam Hamrick
accepted_at: "2026-12-24T15:27:35Z"
depends_on:
    - arcade-mode-ticket-stubs
    - production-health-monitoring
area: infra-and-dev
complexity: medium
risk: medium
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
