# Design: Better notifications

## Key decisions

**Approach:** Give every message an alert type, and drop muted people at the one place all sends pass through. Raise new
events where slips open and picks finish. Check results with timed tasks on the reminder queue. Ruled out: settings in
the browser (the server decides who to send to), settings per device (more to manage for little gain), and steady
polling (keeps the app awake).

**Touches:** Slip events, the push sender, the reminder scheduler, the refresh service, the profile page, and one new
table each for settings and scheduled checks. Reminder timing, the per-device switch, and grading rules stay the same.

**Done when:** With every phone locked, members of a test slip hear that it opened, that all picks are in, and how their
own legs did within about 20 minutes of a normal game's end. Someone who left the opt-in types off gets nothing else.

## Context

- `slips.Service` raises an `Event` after commit through the `Notifier` seam. `internal/push` picks recipients and
  words. Reminders send through the same `SendToUsers`.
- Sends run inside the request, capped at 3 seconds, because Cloud Run slows the CPU after a response.
- `push_log` stops repeats. Its key is kind, slip, user, and a free-form key.
- Slips are created in three places. `POST /slips` and Pick'em's "to slip" write through the store. `EnsureWeekSlips`
  creates scheduled slips when a page is first opened that week, and returns every slip, not just the new ones.
- Only `POST /slips` with a custom slip can leave group members out. Recipients must come from the slip's members.
- A Co-Op slip becomes GRADED as soon as one leg loses, while other legs are still PENDING. A Versus slip waits for
  every leg.
- `AutoGradeLegs` raises `leg_graded` and then `slip_graded`, so the last leg sends two alerts today.
- `SyncLive` has a 10 second limit, too short for a cold start with several box scores.
- Scores and box scores come from ESPN and use no paid credits.
- Only `POST /internal/*` routes with a bearer token skip sign-in. `reminders.Sync` runs after each refresh pass and
  after a slip is created. Production has no push subscribers yet, so no one's settings need migrating.

## Approach

### Before

```mermaid
flowchart LR
  EVENT["Slip event"] --> PUSH["push.Service"]
  REMIND["Reminder fire"] --> PUSH
  PUSH --> SUBS["Every device of every recipient"]
```

### After

```mermaid
flowchart LR
  EVENT["Slip events<br/>+ slips opened, picks complete (NEW)"] --> PUSH["push.Service"]
  REMIND["Reminder fire"] --> PUSH
  CHECK["Results check (NEW)"] --> GRADE["Scores and grading"] --> EVENT
  PUSH --> FILTER["Drop people who muted<br/>this alert type (NEW)"] --> SUBS["Devices"]
```

### Alert types

`push.Message` gains a `Kind`, which never reaches the phone. One Go table holds each kind's name, label, help text, and
default. `SendToUsers` removes anyone who muted the kind. An empty kind always sends, and only Send test uses it.

| Kind | Label | Default |
| ---- | ----- | ------- |
| `new_slip` | New slips | on |
| `reminder` | Kickoff reminders | on |
| `ready` | Ready to place | on |
| `my_result` | My results | on |
| `friend_pick` | Friends' picks | off |
| `friend_leg` | Friends' legs | off |

`notification_prefs(user_id, kind, enabled)` has the primary key `(user_id, kind)` and stores only choices that differ
from the default, so a later default change reaches everyone who never chose. If the read fails, the send uses the
defaults and logs the error.

The Notifications card on `/me` lists the six switches under "What to send me", with the line "Applies to all your
devices." Each switch saves itself with `PUT /me/notifications/{kind}` and answers with the saved switch. An unknown
kind answers 400. The switches show even when this device is off.

### Who hears what

| Moment | Kind | Goes to | Example |
| ------ | ---- | ------- | ------- |
| One slip opens by hand | `new_slip` | Members but the creator | "Sam started this one. You need 2 legs." |
| One scheduled slip opens | `new_slip` | Members but whoever's visit opened it | "Picks are open. You need 2 legs." |
| Several open at once | `new_slip` | Same, one alert per group | "3 slips are open. You need 5 legs." |
| Someone adds picks | `friend_pick` | Members but the actor | "Sam added Bills -3.5" |
| The last pick goes in | `ready` | Members but the actor | "All picks are in. Finalize it when you're ready." |
| Finalized, or changed after placing | `ready` | As today | As today |
| Your leg settles | `my_result` | The leg's owner | "Your Bills -3.5 hit. 3 of 5 home." |
| A friend's leg settles | `friend_leg` | Other members | "Sam's Bills -3.5 missed." |
| The slip settles | `my_result` | Every member | As today |

Rules that keep one moment to one alert:

- **Last pick:** a member with `ready` on gets only "All picks are in." Everyone else with `friend_pick` on gets the
  pick alert.
- **Leg that settles the slip:** the event carries the slip's new result. Members with `my_result` on get only the slip
  alert, which names the deciding leg when there is one.
- **Several legs at once:** each person gets at most one summary of their own legs and one of their friends' legs.
- **After a bust:** later legs in the same slip still send, without the "3 of 5 home" count.
- **Manual grades:** the person who entered the grade gets no alert, as today.

Versus slips never send `friend_pick` or "All picks are in." Leg results are safe there because kickoff has passed, and
the count covers only that player's own legs. Single-player slips skip "All picks are in."

"All picks are in" sends once per slip through a new `push_log` kind. It fires only when an add completes the slip, not
when a member leaves or the leg count changes.

### New slips

`EnsureWeekSlips` also returns the slips this call created, so two visits at once cannot both announce one. A new method
on `slips.Service` raises one `slips_opened` event per group with the created slips and the actor. All three creation
paths call it after the write. A `push_log` row per slip guards against repeats. An alert for one slip opens that slip;
an alert for several opens the group's week.

### Results checks

```mermaid
stateDiagram-v2
  [*] --> Scheduled: Sync sees a kickoff on an open or locked slip
  Scheduled --> Checking: 3 h 15 m after kickoff
  Checking --> Done: no pending legs for that kickoff
  Checking --> Waiting: a leg is still pending
  Waiting --> Checking: 15 minutes later
  Waiting --> GaveUp: 5 hours after kickoff
  Done --> [*]
  GaveUp --> [*]
```

- `reminders.Sync` also schedules one check per distinct kickoff time across eligible games of OPEN and LOCKED slips, up
  to 7 days out. Games that start together share a check.
- `result_checks(kickoff_utc)` is the primary key of a small table that records accepted tasks, so a normal pass makes
  no scheduler call. A moved kickoff adds a row, and the old task finds nothing pending and stops.
- The task calls `POST /internal/results?kickoff={unix}&attempt={n}` with the reminder token on the reminder queue, so
  no new setup is needed. The endpoint answers 404 with no token and 401 with a wrong one.
- The handler first looks for PENDING legs on games with that kickoff, whatever the slip's status. With none, it stops
  before any network call.
- Otherwise a new refresh method forces a scoreboard sync, then runs the grade pass, with a 60 second limit. The
  existing grade path raises the alerts.
- If legs are still PENDING, the handler enqueues the next attempt. The limit is 8 attempts. A leg marked NEEDS_GRADING
  does not count as pending. Giving up logs one warning.
- A failed enqueue or a database error answers 500, and the queue retries. Task names include the kickoff and attempt,
  so a retry cannot fork a second chain.
- Results checks run only when push is on. Sandbox mode has no scheduler, so it runs none. A dev server uses timers.

```mermaid
sequenceDiagram
  participant Q as Cloud Tasks
  participant S as Server
  participant E as ESPN
  participant P as Phones
  Q->>S: POST /internal/results (kickoff, attempt 1)
  S->>S: Any pending legs for this kickoff?
  S->>E: Scoreboard, then box scores for final games
  S->>S: Grade legs and commit
  S->>P: My results and Friends' legs
  alt legs still pending
    S->>Q: Enqueue attempt 2 in 15 minutes
  end
```

Six kickoff times in a week with two or three attempts each is about 15 short wake-ups. Overtime and late games use
more, and the 8-attempt limit caps the worst case at 48.

## Verification

- Run `go test -race ./...`, the lint checks, and `good-vibes check`.
- Settings: defaults with no rows, each switch both ways, another person's settings untouched, an unknown kind, and a
  failed read falling back to defaults. A test fails if any message except Send test has no kind.
- Recipients: a table test covers every row and every one-alert rule above for Co-Op, Versus, and single-player slips.
- New slips: each creation path, two visits at once, three schedules opening together, a member left out of a custom
  slip, and a failed create that sends nothing.
- Results checks, on a fixed clock with a recording scheduler: shared kickoffs, a moved kickoff, a game still live, a
  final game with no box score yet, a Co-Op slip already busted, overtime past the limit, and a repeated task.
- Handler: no token, wrong token, bad values, and proof that no pending legs means no ESPN call.
- Phone-width check of `/me` in all three themes.
- On real phones, after push is on: one iPhone and one Android phone. Create a slip, finish picks, and let a real game
  end with the app closed. Compare what arrives with the table above.

## Risks

- **Too many alerts at launch.** Noisy types start off. The one-alert rules are table tested.
- **Results wake-ups cost money or slow the app.** Checks stop as soon as legs settle and never exceed 8. Billable time
  is on the dashboard.
- **A new-slip alert slows the first page load of the week.** The 3 second cap already applies. Most sends take far
  less.
- **A game ends early.** Its results wait for the first check at 3 h 15 m, or for anyone opening the app.
- **ESPN is down.** Checks retry until the limit. The next visit still grades and alerts as it does today.
- **Two graders at once.** A visit and a check can overlap. Grading only touches PENDING legs, and `push_log` stops
  repeats.

## TODO

### Phase 1: Alert types and switches

Complexity: medium (one filter must cover slip events, reminders, and the test message)

Risk: medium (persistent settings and a wrong default would spam or silence people, with good unit coverage)

- [x] Add the alert type table, the settings table and store methods, and the filter in `SendToUsers`. Give every
      existing message a kind and split leg results into yours and friends', with the settings and recipient tests.
- [x] Add the six switches to the Notifications card with their save route, route tests, and updates to
      `docs/concepts/notifications.md`, `docs/reference/routes.md`, and `docs/reference/schema.md`. Add "Alert type" to
      `GLOSSARY.md`.

### Phase 2: Better moments

Complexity: medium (creation paths, slip modes, and the one-alert rules interact)

Risk: medium (a mistake could double alerts or leak Versus picks, covered by table tests)

- [x] Raise the slips-opened event from all three creation paths and send new slip alerts, grouped per group, with tests
      for each path and for two visits at once.
- [x] Add the "All picks are in" alert, whose leg it was, the count of legs home, and the one-alert rules, with the full
      recipient table test and an updated events table in `docs/concepts/notifications.md`.

### Phase 3: Results on time

Complexity: high (timed retries, overlapping graders, moved kickoffs, and shutdown must not lose or repeat work)

Risk: high (external scheduling and scores that only production fully exercises)

- [ ] Add the refresh method that syncs scores and grades one kickoff, and `POST /internal/results` with its retry chain
      and limit, with fixed-clock and handler tests.
- [ ] Schedule checks from `reminders.Sync` with the new table, for Cloud Tasks and dev timers, with scheduler tests.
      Update the scheduled-jobs rule in `AGENTS.md`, the "Outbound push and timed reminders" section of
      `ARCHITECTURE.md`, and `docs/concepts/notifications.md`. Add "Results check" to `GLOSSARY.md`.
- [ ] Fix `docs/runbooks/push-setup.md`: add the missing step that lets the runtime account read each new secret, and
      add a results check to the first-week checks.

## Reviews

- [x] Phase 1 review: claude@claude-sonnet-5-6
- [x] Phase 2 review: claude@claude-sonnet-5-6
