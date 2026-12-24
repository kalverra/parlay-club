---
slug: better-notifications
status: implementing
created: "2026-12-24"
summary: Tell people about new slips, finished picks, and results on time, and let each person choose which alerts they get.
accepted_by:
    - Adam Hamrick
accepted_at: "2026-12-24T15:48:20Z"
area: ui-and-notifications
amends:
    - architecture
complexity: medium
risk: medium
---

# Better notifications

## Context

The app can already send push alerts, but production has never had the keys, so nobody gets them yet. Before we turn
them on, four gaps would make them less useful than they should be:

- **New slips are silent.** Nobody hears about a new slip until the first reminder, 15 minutes before kickoff.
- **Results can come hours late.** Legs are graded only while someone has the app open. If nobody looks, nobody hears.
- **Nobody hears that picks are done.** Each pick sends an alert, but the moment that matters, when the last person
  finishes and the slip can be finalized, does not.
- **Results lack context.** "Bills -3.5 passed!" does not say whose leg it was or how the slip stands.

It is also all or nothing. Someone who wants reminders must also take an alert for every pick each friend makes. In a
group of four with three legs each, that is up to nine pick alerts per slip.

```mermaid
flowchart LR
  EVENTS["Picks, finalize, grades, reminders"] --> SWITCH["One switch per device"] --> PHONE["Everything or nothing"]
  NEW["New slip, all picks in"] -.->|"no alert"| PHONE
```

## Goals and non-goals

**Why now:** Push is about to be turned on. No one has chosen settings yet, so we can pick good defaults without
changing what anyone already gets.

**Goals:**

- Tell members when a slip opens and how many legs they owe. Several slips that open together send one alert.
- Send results soon after games end, even when nobody has the app open.
- Send one alert when the last pick is in.
- Say whose leg hit or missed, and how many legs are home.
- Give each person a switch per alert type that applies to all their devices.
- Never send two alerts for one moment, and never reveal Versus picks early.

**Which alerts start on:** An alert starts on when it needs you to act or it is your own result. Everything else is
opt-in.

| Alert type | What it covers | Default |
| ---------- | -------------- | ------- |
| New slips | A slip opened and you owe legs | On |
| Kickoff reminders | You still owe legs near kickoff | On |
| Ready to place | All picks in, slip finalized, or a pick changed after you placed it | On |
| My results | Your legs, and how the slip ended | On |
| Friends' picks | Each pick someone else makes | Opt-in |
| Friends' legs | Each of their legs that hits or misses | Opt-in |

**Non-goals:**

- Alerts during a game, such as an under that is already blown. That needs steady score checks and its own proposal.
- Settings per group, per slip, or per device, and quiet hours.
- Alerts about odds, injuries, or analyzer findings.
- Changing when kickoff reminders fire.
- Email, SMS, or chat alerts.

## Decision

Tell people about new slips, finished picks, and results on time, and let each person choose which alerts they get.

### Before

```mermaid
flowchart LR
  VISIT["Someone opens the app"] --> GRADE["Grade finished games"] --> ALL["Alert everyone"]
```

### After

```mermaid
flowchart LR
  TIMER["Timed results check (NEW)"] --> GRADE["Grade finished games"]
  VISIT["Someone opens the app"] --> GRADE
  OPEN["Slip opens, last pick in (NEW)"] --> TYPES["Alert types with<br/>personal switches (NEW)"]
  GRADE --> TYPES
  TYPES --> PHONE["Only what you chose"]
```

Results checks reuse the task queue that reminders already use. Each kickoff time gets a first check about when its
games should end, then a few more only while legs are still waiting. That is a handful of wake-ups per game day, and it
uses only free score data. A regular polling job was the obvious alternative, but it would keep the app awake and billed
all day.

This adds a scheduled job, which the project rules allow only with an approved plan change. Accepting this proposal is
that approval, and the rule is updated to match. The architecture doc changes because its push section says reminders
are the only timed work.

`complexity: medium` fits because slip changes, grading, scheduling, and settings must agree on who hears what.
`risk: medium` fits because a mistake can spam or miss people and real phones need manual checks, but no bets or picks
change.
