---
id: adr-better-notifications
title: Better notifications
type: decision
summary: Tell people about new slips, finished picks, and results on time, and let each person choose which alerts they get.
area: ui-and-notifications
touched:
    - AGENTS.md
    - ARCHITECTURE.md
    - GLOSSARY.md
    - cmd/server
    - internal/db
    - internal/db/migrations
    - internal/push
    - internal/refresh
    - internal/reminders
    - internal/slips
    - internal/web
    - web/templates
related:
    - architecture
    - config
    - glossary
    - notifications
    - push-setup
    - routes
    - schema
    - slips
closed: "2026-12-24"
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

## Overview

### Before

```mermaid
flowchart LR
  VISIT["Someone opens the app"] --> GRADE["Grade finished games"]
  GRADE --> EVENTS["Slip events"]
  REMIND["Kickoff reminders"] --> PUSH["Push sender"]
  EVENTS --> PUSH
  PUSH --> ALL["Every subscribed device of every recipient"]
```

### After

```mermaid
flowchart LR
  TIMER["Timed results check per kickoff (new)"] --> GRADE["Grade finished games"]
  VISIT["Someone opens the app"] --> GRADE
  GRADE --> EVENTS["Slip events"]
  OPEN["Slips opened, all picks in (new)"] --> EVENTS
  EVENTS --> PUSH["Push sender"]
  REMIND["Kickoff reminders"] --> PUSH
  PUSH --> FILTER["Each person's alert-type switches (new)"]
  FILTER --> DEVICES["Their subscribed devices"]
```

## Consequences

- Easier: a new alert needs only an alert type and a message. Muting happens in the one place every send passes through.
- Easier: results can arrive with the app closed, using the reminder queue and token and no paid odds calls.
- Harder: one moment must still mean one alert. The last pick, a settling leg, and grade batches each have their own
  rule, and a new event has to fit them.
- Harder: the reminder queue now carries results checks too, so a broken queue stops both.
- Revisit: the fixed check times (first at 3 h 15 m after kickoff, give up at 5 h) once a few weeks of real games show
  when results land.
- Revisit: which alerts start on, once people have used the switches.

## Alternatives considered

- Regular polling for results: rejected because it keeps the app awake and billed all day.
- Keeping notification settings in the browser: rejected because the server decides who to send to.
- Settings per device: rejected as more to manage for little gain.
- Settings per group or per slip, quiet hours, in-game alerts, odds or injury alerts, and email or SMS: left out to keep
  this change to push and one switch per alert type. In-game alerts would also need steady score checks.

## Implementation notes

- The design missed that timed grading could collide with other work in the refresh service's single-flight groups. A
  check for one kickoff could join a full grading pass and skip its own work. A box score fetch could join a live summary
  fetch and panic on its empty result; that bug predated this change. Each now has its own flight key. Keep flight keys
  separate when the work or the return type differs.
- A results attempt has a longer budget (75 s) than its refresh (60 s), so a slow or failed refresh can still queue the
  next attempt.
- The design did not say plainly how to count legs home. Co-Op counts the whole slip; Versus counts only the player's own
  legs.
- A check is scheduled only if the app schedules it before its first run time, from a page load or a slip change, and no
  more than 7 days ahead. If nobody triggers that, or the enqueue keeps failing, results wait for the next visit.
- A game that runs more than about 5 hours past kickoff, such as a long weather delay, outlasts its checks.
- The 3 second send cap is per event, not per request. A request that raises events for several slips or groups can wait
  longer if the push service hangs.
- On a dev server, a restart in the middle of a retry chain drops it. Only first checks still ahead are armed again.

## Follow-ups

- Turn push on in production by following `docs/runbooks/push-setup.md`, including the secret access grant and the
  first-week reminder and results checks.
- Check on one iPhone and one Android phone: create a slip, finish the picks, let a real game end with the app closed,
  and compare the alerts with the events table in `docs/concepts/notifications.md`.
- Check the alert switches on `/me` at phone width in all three themes. The handoffs do not record that this was done.
- In-game alerts, such as an under that is already blown: propose separately, including the cost of steady score checks.
