# Close-out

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
