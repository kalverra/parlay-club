---
id: notifications
title: Notifications
type: concept
summary: How the app installs, manages per-device Web Push and per-person alert-type switches, and sends test messages, slip events, staged kickoff reminders, and timed results checks through VAPID.
tags: [pwa, install, manifest, service-worker, icons, ios, safe-area, notifications, web-push, vapid, push-subscriptions, alert-types, slip-events, reminders, results-checks, cloud-tasks, kickoff]
budget:
  max_lines: 580
  reason: Install, per-device push, opt-in prompt, alert types, slip events, staged kickoff reminders, and timed results checks all end at the same worker and sender, so they read as one concept.
---

# Notifications

## Overview

The app is installable. A person can add it to a phone's home screen or a desktop launcher, and it opens in its own
window without browser chrome. The pieces are a public manifest, four generated PNG icons, a service worker at the site
root, and a few Apple tags in the shared layout.

Web Push rides on the same worker. A person turns notifications on for one device at a time from the opt-in prompt on
authenticated pages or from `/me`. The server stores that device's endpoint and keys, then sends through the browser's
push service with a VAPID key pair. Push stays off unless both VAPID keys are configured. Each person also chooses which
alert types reach any of their devices; every message carries one type, and a send drops anyone who turned it off.

```mermaid
flowchart LR
  BROWSER[browser] -->|"GET /manifest.webmanifest"| MANIFEST[Manifest]
  BROWSER -->|"GET /sw.js"| WORKER[Service worker]
  LAYOUT[layout.html] -->|"manifest link, 180 icon, Apple tags"| BROWSER
  APPJS[app.js] -->|"register on load"| WORKER
  MANIFEST -->|"hashed icon URLs"| STATIC["/static icons"]
  PROMPT["Prompt / /me card"] -->|"POST /push/subscription"| PUSH[internal/push]
  PUSH -->|"VAPID, 3 second cap"| SVC[Apple / Google push service]
  SVC -->|"push event"| WORKER
```

## Installing the app

- **Android Chrome:** open the browser menu and choose **Install app** (older builds say **Add to Home screen**). The
  installed app opens standalone with the launcher icon and the paper-turf splash color.
- **iPhone and iPad:** open the page in Safari, tap **Share**, then **Add to Home Screen**. iOS does not offer a browser
  install prompt, so this is the only route. The home-screen icon comes from the 180 PNG.
- **Desktop Chrome, Edge, and Safari:** use the install control in the address bar, or the browser's Apps menu. The app
  gets its own window and dock entry.

Install does not change sign-in. The installed app runs the same Google OAuth flow and keeps the same kind of session
cookie as a browser tab.

The manifest sets the start URL and scope to `/`, so an installed app opens the group list or the person's only group's
week. The display mode is `standalone`. The name is "Sunday Parlay Club" and the short name is "Parlay Club". The
background color matches the paper-turf page, which is what the splash screen shows while the app boots. The theme color
is the paper-turf theme color, whatever theme the person has picked.

## Manifest

`GET /manifest.webmanifest` is public and sits outside every session check, because an installed app reads it before
anyone signs in. It answers `application/manifest+json` with `Cache-Control: no-cache`.

The handler builds the JSON in Go instead of serving a checked-in file. That lets every icon URL carry the existing
`/static` content hash. The static route caches for a year, so without the hash a changed icon would stay stale on an
installed device.

The icon list has three entries:

| Sizes     | Purpose    | File                      |
| --------- | ---------- | ------------------------- |
| `192x192` | `any`      | `icon-192.png`            |
| `512x512` | `any`      | `icon-512.png`            |
| `512x512` | `maskable` | `icon-maskable-512.png`   |

## Icons

The PNGs come from `cmd/genicons`, which `go generate ./...` runs through the directive in `web/embed.go`. The program
draws a football mark from the paper-turf colors and writes four files into `web/static`:

- `icon-180.png` for the Apple touch icon, full bleed because iOS applies its own mask;
- `icon-192.png` and `icon-512.png` as the rounded-square manifest icons;
- `icon-maskable-512.png`, full bleed with the mark inside the platform's safe zone.

Do not hand-edit the PNGs. Change the generator, then regenerate. A new size is a new entry in `cmd/genicons` and, for
manifest sizes, a new icon in the handler.

## Service worker

`GET /sw.js` is public too. It answers `text/javascript` with `no-cache` and `nosniff`, so a deploy's new worker is
picked up on the next load.

The worker lives at the site root because a worker only controls pages under its own path. A copy under `/static/` could
not control `/slips/{id}`. It has five listeners:

- `install` calls `skipWaiting`, so a new worker takes over without waiting for every tab to close.
- `activate` calls `self.clients.claim()`, so a newly activated worker takes control of open tabs right away.
- `push` shows a notification from the JSON payload `{title, body, url, tag}` that `internal/push` sends. The app icon
  is `/static/icon-192.png`, a `tag` replaces an older notification with the same tag on the device, and
  `renotify: Boolean(payload.tag)` ensures replaced notifications (such as countdown reminders) still alert and chime.
- `pushsubscriptionchange` re-subscribes on a best-effort basis using `event.oldSubscription?.options` (or
  `{ userVisibleOnly: true }`) and posts the refreshed subscription to `POST /push/subscription`.
- `notificationclick` closes the notification, focuses an open app tab, and navigates it to the payload's URL, or opens
  a new window.

There is no `fetch` handler and no cache. Page loads still come straight from the server, so a stale worker can never
serve an old page, and offline support stays out of scope.

`app.js` registers `/sw.js` on `window.load` when the browser has service workers. A browser without them, or one that
refuses registration, leaves the app working normally.

## Turning notifications on

When the server has both VAPID keys and a person is signed in, `layout.html` renders a hidden `[data-push-prompt]`
banner above `<main>` carrying `data-public-key`. `app.js` skips it on `/me` (which renders the full Notifications card
instead) and when dismissed within the last 7 days (stored in `pc_push_prompt_dismissed_until`):

- If Web Push is supported and permission is not denied with no active subscription, the prompt unhides **Turn on** and
  **Not now**.
- If permission is granted and a subscription already exists, the prompt stays hidden and `app.js` resyncs it once per
  session (tracked in `pc_push_synced`) via `POST /push/subscription` so a pruned or rotated endpoint heals.
- On iPhone or iPad Safari outside the installed home-screen app, the prompt unhides the **Add to Home Screen** hint
  instead.

`/me` renders the Notifications card only when the server has both VAPID keys. The card starts hidden, then `app.js`
binds it and reads the browser: permission, the service worker registration, and `pushManager.getSubscription()`. The
state lives on the device, so the server never says whether a particular phone is on.

- **On.** The card shows Turn off and Send test.
- **Off.** It shows Turn on.
- **Blocked.** When permission is `denied`, it shows the site-settings hint and hides Turn on. An existing subscription
  can still be turned off.
- **Unsupported.** Without a secure context, service workers, `Notification`, or `PushManager`, it says so. On iPhone
  Safari outside the installed app, it shows the Add to Home Screen hint instead.

The turn-on sequence:

1. The tap calls `Notification.requestPermission()` before any other await, because iOS and Chrome only prompt inside a
   user gesture.
2. With permission granted, the browser subscribes with `userVisibleOnly: true` and the server's VAPID public key.
3. `app.js` posts the browser's `subscription.toJSON()` to `POST /push/subscription` with the `HX-Request: true` header
   CSRF needs.
4. A 204 swaps the card to On. If the post fails after creating a new subscription, the browser drops that subscription
   rather than leaving the card On with nothing stored.

The server stores the endpoint, `p256dh`, and `auth`, and refreshes `created_at` when the endpoint already exists. That
makes a second person subscribing on a shared phone the owner. Each person may keep 10 endpoints; an 11th drops the
oldest. The endpoint must be `https` on `push.apple.com`, `fcm.googleapis.com`, `push.services.mozilla.com`, or
`notify.windows.com`, including their subdomains, so a signed-in person cannot point the server at an arbitrary URL.

Turn off calls `subscription.unsubscribe()` first, then sends `DELETE` with the endpoint. A missing row is fine, so
turning it off twice is harmless. The sign-out form on `/me` runs the same two steps before the plain logout post, so a
signed-out shared phone stops receiving the previous person's notifications. A browser that signs out by cookie expiry
does not, until it signs in again or turns notifications off.

An expired session answers an HTMX request with `HX-Redirect: /login`. The card follows that header instead of showing
On or Off, so it never claims a state the server did not accept. A non-HTMX post gets 403 from `CSRF`, and every push
route answers 404 when VAPID is unset.

## Alert types

Every push except Send test carries one alert type. The Notifications card on `/me` lists the six under
**What to send me**, with the line "Applies to all your devices." The switches show even when this device is off,
because the choice belongs to the person, not the device.

| Kind          | Label             | Default |
| ------------- | ----------------- | ------- |
| `new_slip`    | New slips         | on      |
| `reminder`    | Kickoff reminders | on      |
| `ready`       | Ready to place    | on      |
| `my_result`   | My results        | on      |
| `friend_pick` | Friends' picks    | off     |
| `friend_leg`  | Friends' legs     | off     |

Each switch is its own HTMX form. Tapping it sends `PUT /me/notifications/{kind}` with the desired `enabled` value,
saves the choice, and swaps in the saved switch. An unknown kind or unreadable value answers 400. `notification_prefs`
stores a row only when the choice differs from the type's default, so a later default change reaches everyone who never
chose. A missing row reads as the default.

## Sending

`internal/push` owns the subscriptions, the message, and the send. It wraps `github.com/SherClockHolmes/webpush-go`,
which does the RFC 8291 encryption and the VAPID signing. A message is JSON: a title, body, the path to open on tap, and
a tag. `Message.Kind` names the alert type for the server's filter and never reaches the phone. The worker shows the
message with the app icon, and a tap focuses an open app window on that path or opens a new one.

`SendToUsers` drops anyone who muted the message's kind, then loads the subscriptions of the named active users and
sends to all of them at once under one 3 second deadline. An empty kind always sends and only Send test uses it. If the
preference read fails, the send logs the error and uses each type's default. Each request sets:

| Setting        | Value                                             | Why |
| -------------- | ------------------------------------------------- | --- |
| `TTL`          | 6 hours                                           | A push service keeps an undelivered message that long. |
| `Urgency`      | `normal` (or `high` for 5m, 2m, 1m reminders)     | Deliver promptly without waking a device out of a low-power state, except for urgent late-kickoff reminders. |
| `Topic`        | the tag, reduced to URL-safe characters and at most 32 | An undelivered message with the same topic is replaced, so a burst collapses. |
| VAPID subject  | `BASE_URL`                                        | Apple requires a contact URL, and prod uses `https`. |

A `404` or `410` from the push service deletes that endpoint. Any other status or transport error is logged and the row
is kept: a missed nudge is better than a request that waits on a push service.

Sends run inside the request that caused them, before the handler answers. Cloud Run bills CPU by request, so work
started after the response can stall until the next request. The send uses `context.WithoutCancel` with its own timeout,
so the work survives a client disconnect. Send test sends "Notifications are on for this device." to the caller's own
devices. Slip events send the same way, described below.

The `push_log` table exists for dedupe: a sender reserves a row before it sends, so a retried event never sends twice.
Slip grades use it (graded), leg grades use it (leg_graded keyed by `{legID}:{result}`), new slips use it (new_slip per
slip), all picks in uses it (all_picks_in per slip), and reminders use it (reminder keyed by `{lead}m` per person per
slip), so a moved kickoff, a Cloud Tasks retry, or a repeated auto-grade cannot send a duplicate.

## Slip events

`slips.Service` raises one event after a transaction commits, through a small `Notifier` seam. It sits beside the
`Publisher` seam that drives live updates ([Slips](slips.md#editing-and-locking)), and `cmd/server` registers it with
`SetNotifier`. The seam knows nothing about push: it carries the kind, the slip, the actor, plus the event's counts,
selection, recipients, opened slips, or graded legs (`legs_added`/`picks_complete` count and single selection,
`slip_changed_after_placed` affected member IDs, `leg_graded` outcomes and the slip's new result when it settles the
slip, or `slips_opened` created slips). `internal/push` implements it and decides who hears about the change.

| Event                       | Alert type | Raised when                                                                    | Goes to                              | Body |
| --------------------------- | ---------- | ------------------------------------------------------------------------------ | ------------------------------------ | ---- |
| `slips_opened`              | `new_slip` | a creation path writes one or more slips for a group                           | members but the actor, one alert per group | "{name} started this one. You need 2 legs.", "Picks are open. You need 2 legs.", or "3 slips are open. You need 5 legs." (opens the group week) |
| `legs_added`                | `friend_pick` | `AddLeg` or `AddLegs` inserts at least one leg without completing the slip  | members but the actor                | "{name} added Bills -3.5" or "{name} added 3 legs" |
| `picks_complete`            | `ready` / `friend_pick` | the add that gives every member their full quota on a Co-Op slip with more than one member | members but the actor | "All picks are in. Finalize it when you're ready." when `ready` is on; otherwise the pick alert if `friend_pick` is on |
| `slip_locked`               | `ready`    | `Finalize` moves the slip to LOCKED                                            | members but the actor                | "{name} finalized the slip. Time to place it." |
| `slip_changed_after_placed` | `ready`    | `AddLeg`, `AddLegs`, `UpdateLeg` (selection), or `DeleteLeg` clears placed marks | affected placed members (minus actor) | "{name} changed a pick after you placed it. Check the slip." |
| `leg_graded`                | `my_result` / `friend_leg` | `SetLegResult` or `AutoGradeLegs` moves leg(s) to WON or LOST, carrying the new slip result when it settles | leg owner (`my_result`) and other members (`friend_leg`), minus manual actor | "Your Bills -3.5 hit. 3 of 5 home." / "Sam's Bills -3.5 missed.", or one summary per person per kind ("Your 2 legs hit. 3 of 5 home.", "Sam's 2 legs missed.", "Your friends' 2 legs hit, 1 missed.") |
| `slip_graded`               | `my_result` | `SetLegResult` or `AutoGradeLegs` moves the slip to GRADED                    | every member but a manual actor      | "{slip} cashed!", "{slip} came up short.", or "{slip} pushed. Stakes back.", plus "Sam's Bills -3.5 hit." when a deciding leg exists |

- Every title is the slip's name, and every tap opens `/slips/{id}`. One slip alert uses tag `slip-{id}`; grouped
  `slips_opened` alerts use `group-{id}-week` and open `/groups/{id}/week`. Leg additions, completed picks, and slip
  finalizations use `slip-{id}` so a burst collapses; post-placed pick changes use `slip-{id}-changed`; a single leg
  grade uses `slip-{id}-leg-{legID}` (or `slip-{id}-legs` for the owner's batch and `slip-{id}-friends-legs` for a
  friends' batch); and a slip grade uses `slip-{id}-graded` so a final slip outcome never overwrites a leg result.
- **Last pick:** a member with `ready` on gets only "All picks are in." Everyone else with `friend_pick` on gets the
  pick alert. "All picks are in" reserves one `push_log` row per slip and sends once. Versus slips and single-player
  slips skip it.
- **Leg that settles the slip:** the leg-grade event carries the slip's new result. Members with `my_result` on get only
  the slip alert, which names the deciding leg when there is one (the only settled leg or the sole losing leg). Members
  with `my_result` off can still get a `friend_leg` alert if they opted in.
- **Several legs at once:** each person gets at most one `my_result` summary of their own legs and one `friend_leg`
  summary of every friend's legs in the batch. A friends' summary names the owner when one person's legs settled ("Sam's
  2 legs missed.") and otherwise uses a neutral "Your friends'" batch summary.
- **After a bust:** later legs on the same slip still send, without the home count. The home count ("3 of 5 home.")
  counts winning legs out of the whole slip on Co-Op; Versus counts only that player's own legs.
- **Manual grades:** the person who entered the grade gets no leg or slip alert. A leg owner who is no longer a slip
  member is logged and left out, since removal paths refuse to drop someone with legs.
- All messages for one event are built first and sent concurrently, so the event still adds at most 3 seconds.
- Recipients are always members of the slip, so a message never shows one group's picks to an outsider. The send drops
  inactive people.
- Leg grades reserve one `push_log` row per leg outcome, so auto-grader retries and repeated identical manual grades
  stay quiet while a manual flip (LOST to WON) still notifies once. A slip grade reserves its `push_log` row before
  sending, so a settling leg and the following `slip_graded` event cannot double-send, and a later manual correction
  re-grades the slip without a second push. A reopen and re-finalize does send `slip_locked` again: it is rare and still
  true news.
- Nothing sends when the transaction rolls back. A no-op, such as an `AddLegs` that only repeats existing picks or a
  duplicate `Finalize`, raises nothing. An odds-only leg update or a change when no other member had placed the slip
  does not raise `slip_changed_after_placed`.
- `AutoGradeLegs` runs inside a page load's refresh pass (with no manual actor), so its leg and slip grade pushes share
  that pass's CPU and notify every active member. A slip can cash before anyone opens the app, and the push follows the
  next visit.

`cmd/server` passes an untyped `nil` notifier when push is off, never a nil `*push.Service`, because a typed nil inside
an interface is not `== nil`.

## Reminders

Each person gets up to four staged reminders per slip—at 15, 5, 2, and 1 minutes before the slip starts—only while they
still owe legs. Nothing polls. Every open slip gets up to four timed Cloud Tasks tasks made ahead of time, and each fire
rechecks the slip from SQLite, so the task only has to arrive inside its checkpoint window.

| Checkpoint | Lead | Fire window (before start) | Web Push urgency |
| ---------- | ---- | -------------------------- | ---------------- |
| 15m        | 15m  | 20m to 10m                 | normal           |
| 5m         | 5m   | 7m to 3m                   | high             |
| 2m         | 2m   | 3m to 1m30s                | high             |
| 1m         | 1m   | 1m30s to 0s                | high             |

```mermaid
stateDiagram-v2
  [*] --> Unscheduled: slip created
  Unscheduled --> Scheduled: Sync enqueues future checkpoints (15m, 5m, 2m, 1m)
  Unscheduled --> Skipped: checkpoint lead already past
  Scheduled --> Scheduled: kickoff moves; Sync enqueues new checkpoints
  Scheduled --> Fired: Cloud Tasks calls the endpoint
  Fired --> Sent: OPEN, start matches, inside window, member still picking
  Fired --> Skipped: stale task, LOCKED or GRADED, member has all legs in, or already sent
  Sent --> [*]
  Skipped --> [*]
```

### The slip start

The reminder targets the **slip start**: `slips.FirstKickoff`, the earliest kickoff among the slip's scoped games,
whether it has passed or not. A Thursday slip starts Thursday night. A Sunday-main slip starts at the 1 PM kickoff, or
9:30 AM on a London week. A custom one-game slip starts at that game.

This is not `NextStep`'s deadline. That deadline rolls forward to the next kickoff still ahead, because picks stay open
until every game has kicked off. A reminder keyed to it would repeat the whole series before each kickoff wave. The
fixed start plus one `push_log` row per checkpoint, person, and slip keeps each checkpoint to one send.

### Scheduling

`reminders.Sync(ctx, now)` gives a task to every open slip whose start is still ahead, and it schedules the results
checks described below for open and locked slips. It runs after each refresh pass, which every full-page load already
starts, after `POST /slips` creates a slip by hand, and after `POST /slips/{id}/settings` changes a slip's slate scope
or custom games. The pass that creates a scheduled slip also schedules its reminder.

The reminder half of `Sync` walks the OPEN slips:

```mermaid
flowchart TD
  CALL[Sync runs] --> Q[OPEN slips]
  Q --> D["start = FirstKickoff"]
  D -->|"none, or more than 30 days out"| NEXT[next slip]
  D --> CP["for each checkpoint (15m, 5m, 2m, 1m)"]
  CP -->|"start - lead already past"| CP
  CP --> R{"reminder_tasks(slip_id, lead) matches start?"}
  R -->|yes| CP
  R -->|no| E["Scheduler.Enqueue at start - lead"]
  E -->|"ok or already exists"| U[upsert reminder_tasks]
  E -->|error| LOG[log; next Sync retries]
  U --> CP
```

- A checkpoint whose start minus lead is already past is skipped, while later checkpoints are still scheduled. For
  example, a slip created 10 minutes before kickoff skips 15m and schedules 5m, 2m, and 1m.
- Cloud Tasks refuses a task more than 30 days out, so `Sync` skips it and a later pass picks it up.
- A moved first kickoff enqueues new tasks for the new start. Old ones are not deleted: they fire, see the start no
  longer matches, and skip.
- The `reminder_tasks` row is written only after the scheduler accepts the task or answers that it already exists. An
  error leaves no row, so the next `Sync` retries.
- A normal pass reads the open and locked slips, `reminder_tasks`, `result_checks`, and one set of games per week, with
  no scheduler call when no start or kickoff is new.

The scheduler is `CloudTasks` in production and `LocalTimers` on a dev server. Sandbox mode wires none, because its
clock is frozen. Cloud Tasks is durable: a `reminder_tasks` row means the wake-up exists, so a normal pass makes no
scheduler call. `LocalTimers` is not durable: a restart drops every pending timer, and the row does not count, so the
next `Sync` enqueues again. `LocalTimers` keeps an in-memory set keyed by slip, start, and lead, so a repeat `Sync` in
the same process arms nothing a second time. Duplicate fires are harmless anyway because `push_log` dedupes each
checkpoint per person.

### Firing

`POST /internal/reminders?slip={id}&start={unix}&lead={minutes}` is public like `POST /internal/prefill`. It sits
outside cookie and CSRF middleware, requires `Authorization: Bearer <REMINDER_TOKEN>`, and answers 404 when the token is
empty. If `lead` is omitted (an in-flight pre-deploy 20-minute task), the handler returns 200 with a stale skip so Cloud
Tasks drops it without retrying; non-numeric or unknown `lead` values return 400. The handler loads the slip, members,
legs, and week games, then asks the pure `reminders.Due` who should hear from it.

A fire sends only when all of these hold:

- The slip is OPEN.
- `start` still equals the slip's first kickoff.
- The clock is inside the checkpoint's fire window (20m–10m for 15m, 7m–3m for 5m, 3m–1m30s for 2m, 1m30s–0s for 1m).
- The person is active and `NextStep` is `pick` (members with all legs in stop receiving reminders immediately).
- The `push_log` row for this person, slip, reminder kind, and `{lead}m` key was new.

| Person's step | Body |
| ------------- | ---- |
| `pick`        | "Kickoff in 15 minutes. You still need 2 legs." (exact minute count and singular/plural legs) |

Each message is titled with the slip's name, opens `/slips/{id}`, sets urgency (normal for 15m; high for 5m, 2m, and
1m), and uses tag `slip-{id}-reminder`. Because the service worker sets `renotify` for tagged messages, each new
countdown replaces the previous one on the device while still alerting and chiming. Someone in two slips with the same
start gets one message per slip.

A stale or no-op fire answers 200 (`{skipped: ...}`), so Cloud Tasks stops. A database error answers 500, and the queue
retries up to three attempts with a 30 second minimum backoff. Rows are reserved before each send, so a retry after a
partial send reaches only the people not yet sent to.

### Edge cases

| Case | What happens |
| ---- | ------------ |
| Kickoff flexed later | The next `Sync` enqueues new tasks. Old ones fire early, see the start mismatch, and skip. |
| Kickoff moved earlier | The same, if a page load runs `Sync` before the new fire times. Otherwise old tasks fire after kickoff and skip. |
| Slip created 10 minutes before its start | 15m is skipped; 5m, 2m, and 1m are scheduled. |
| A member finishes their picks early | They are excluded from all remaining checkpoints immediately. |
| Someone finalizes the slip before a fire time | The slip is LOCKED, so the handler skips it. |
| A member is removed after scheduling | Members are read at fire time, so that person gets nothing. |
| Deploy or cold start at fire time | Cloud Tasks waits for the instance. A cold start costs a few seconds; high urgency speeds delivery on 5m, 2m, and 1m. |
| Pre-deploy 20m task fires after deploy | Missing `lead` returns 200 stale-skip, so Cloud Tasks drops it cleanly. |
| Dev server restarts before a fire | The pending timers are lost. The next page load's `Sync` arms them again from the open slips. |
| Cloud Tasks retries after a partial send | `push_log` rows kept the first send from repeating. |
| The start moves, so a second task fires | The `{lead}m` `push_log` key still dedupes to one send per checkpoint per person per slip. |
| Someone is in two slips that start together | Separate tasks per slip, two messages, each opening its own slip. |

### Sandbox

`/dev/sandbox` has a **Send reminders now** button. It fires the 15m checkpoint for the active group's newest open slip
against the frozen scenario clock, skipping only the fire-window check. The start and status checks still apply, so a
tester can switch personas and watch who gets a push.

### Configuration

Reminders need a sender, `REMINDER_TOKEN`, and in production `REMINDER_QUEUE`. With push off, no token, or, in
production, no queue, `Sync` does nothing and the endpoint answers `404` or skips as disabled.
[Push setup](../runbooks/push-setup.md) creates the queue, stores the token as a secret, and sets the `REMINDER_QUEUE`
repository variable that the deploy passes to the service. [Configuration](../reference/config.md) lists the values.

## Results checks

Results checks are timed wake-ups that sync scores and grade pending legs while no one has the app open. They use the
same reminder queue and `REMINDER_TOKEN`, add no paid odds calls, and run only while push is on, a scheduler is wired,
and a results syncer is set. Sandbox mode has no scheduler, so it runs none; a dev server uses `LocalTimers` for both
reminders and results attempts.

```mermaid
stateDiagram-v2
  [*] --> Scheduled: Sync enqueues attempt 1
  Scheduled --> Done: nothing pending, no ESPN call
  Scheduled --> Synced: legs pending, SyncResults ran or failed
  Synced --> Done: nothing pending
  Synced --> Scheduled: still pending, attempt + 1
  Synced --> GaveUp: attempt 8
  Done --> [*]
  GaveUp --> [*]
```

- `reminders.Sync` schedules the first check 3 hours 15 minutes after each distinct kickoff across the eligible games of
  OPEN and LOCKED slips, for kickoffs within 7 days whose first check is still ahead. Games that start together share a
  check.
- `result_checks(kickoff_utc)` is the primary key of a small table that records accepted tasks, so a normal pass makes
  no scheduler call. A durable scheduler trusts it; a dev timer re-arms because a restart drops timers. A moved kickoff
  adds a row, and the old task finds nothing pending and stops.
- The task calls `POST /internal/results?kickoff={unix}&attempt={n}` with the reminder token on the reminder queue. The
  endpoint answers 404 with no token and 401 with a wrong one, 503 in sandbox mode or when checks are disabled (push
  off, no scheduler, or no results syncer), 400 on bad values or a rejected task, and 500 on a database or enqueue error
  so the queue retries. The endpoint checks the token and parses the query, then calls `reminders.Service.RunResults`
  under a 75-second limit.
- `RunResults` first looks for PENDING legs on games with that kickoff, whatever the slip's status. With none, it stops
  before any network call. A leg marked `NEEDS_GRADING` does not count as pending.
- Otherwise it calls `refresh.Service.SyncResults` (the `ResultsSyncer`), which forces a scoreboard sync under a
  60-second limit and grades only pending legs and Pick-Em picks on final games at that kickoff. The existing grade path
  raises the slip alerts. A failed sync still rechecks and retries.
- If legs are still PENDING, `RunResults` enqueues the next attempt 15 minutes later through the same scheduler. The
  limit is 8 attempts; giving up logs one warning. Task names include the kickoff and attempt, so a retry cannot fork a
  second chain.

## iPhone layout

`layout.html` adds the manifest link, a 180 `apple-touch-icon`, and the Apple standalone tags. The status bar style is
`black-translucent`, so the installed app paints under it.

Because the installed app owns the whole screen, the sticky header and the bottom bars carry `env(safe-area-inset-top)`
and `env(safe-area-inset-bottom)` padding. The notch and the home indicator sit over that padding instead of over the
header or the tab bar. The viewport already sets `viewport-fit=cover`, which turns those insets on.

## Tests

Route tests ask for the manifest and the worker without a session cookie and check their content types, the manifest's
name, start URL, display mode, and icon sizes, and the worker's activate/`clients.claim`, renotify,
`pushsubscriptionchange`, and missing `fetch` handler. The layout test checks the manifest link, the touch icon, the
Apple meta tags, and `[data-push-prompt]` rendering when authenticated with push enabled.

Push route tests cover auth, the HTMX CSRF header, reassigning an endpoint, the push-host allowlist, the 10-device cap,
the expired-session redirect, and the VAPID-off 404. The handler tests also check that `/me` renders the card and all
six alert switches when push is on, that each switch saves both ways without touching another person's settings, and
that an unknown kind or bad value answers 400. `internal/push` tests point a stand-in server at the service and check
one request per subscription, the TTL, Topic, and Urgency headers, the 3 second cap, a 410 pruning the row while a 500
keeps it, inactive users getting nothing, and each alert type's default and stored override, including a failed
preference read falling back to defaults. A recipient table test covers every row and one-alert rule across Co-Op,
Versus, and single-player slips: new slips, picks, the last pick, finalized and changed slips, leg grades with home
counts and deciding legs, and slip grades. Notify tests also check repeated events dedupe, an outsider or inactive
member gets nothing, leg batches collapse per slip, a multi-owner batch sends each member one friends' summary, a
LOST-to-WON flip notifies once, and a slip grade reaches every member once across two passes. A recording notifier in
`internal/slips` checks that each mutation raises its event only after the commit, that a completing add raises
`picks_complete` while a leg count or member change does not, and that a rolled-back transaction or a no-op raises
nothing.

Reminder tests use a fixed clock. `Due` table tests cover each checkpoint's fire window, a stale start, a locked slip,
scoped games, and each member step. `Sync` tests with a recording scheduler check all four checkpoints (15m, 5m, 2m,
1m), skipping past checkpoints on late slips, a moved start, the 30-day horizon, an already-exists answer, and an error
leaving no row. Results scheduling tests cover shared kickoffs, open and locked slips only, eligibility and the 7-day
horizon, a moved kickoff, an already-exists answer, a failed enqueue leaving no row, and non-durable re-arming.
`CloudTasks` tests point at a stand-in metadata server and API and check the task name, schedule time, URL with `lead`,
bearer header, and a 409. Handler tests check the bearer token, the empty-token 404, a missing `lead` returning 200
stale-skip, an invalid `lead` returning 400, a database error, and one send per checkpoint across two fires. Results
tests cover auth, bad values, no pending legs making no ESPN call, retry and the 8-attempt limit, a repeated task,
forced scoreboard sync, live games, missing box scores, a busted Co-Op slip, and push/sandbox gating. Reminders package
tests follow a kickoff from scheduling through retries to grading and through attempt 8 giving up with a fake scheduler
and syncer. Sandbox tests check that only the personas who still need something get a reminder.

Real-phone behavior stays manual: the permission prompt inside the tap, the iOS install flow, a dropped subscription
showing Off, and the first-week reminder and results checks in [Push setup](../runbooks/push-setup.md).

## Trade-offs

- There is no offline mode. A worker with no `fetch` handler cannot serve a page from a cache, and that is deliberate: a
  stale slip or price is worse than a spinner.
- The manifest ignores the chosen theme. Splash and theme colors stay on paper-turf so the install shell looks the same
  for everyone; the page itself still follows the request's theme (the holiday theme or `pc_theme`). See
  [Routes](../reference/routes.md#themes).
- iOS install is manual. Safari offers no prompt, so the app has to tell people where the Share button is when it wants
  them to install.
- iOS treats the home-screen app as its own container. A person may have to sign in once inside it, and a permission
  granted in Safari does not carry into the installed app.
- Alert types are one switch per person, per category, not per device. A person can mute a category for every device,
  but cannot keep it on for one phone and off for another. The per-device switch still controls whether that device
  receives anything at all.
- Sends are best effort. An error is logged and dropped, and only a `404` or `410` retires an endpoint, so a rotated
  VAPID key leaves rows behind until each device subscribes again.
- A send can add up to 3 seconds to the request that caused it, in the worst case where a push service hangs. The cap is
  the dial if that bites.
- A new browser push host is refused until the allowlist grows. That device sees a 400 and a log line, not a server
  pointed at an arbitrary URL.
- On a shared phone the last person to subscribe owns the endpoint. Signing out clears it, but a session that simply
  expires leaves the previous person's notifications arriving until someone turns them off.
- No page load, no reminder task. Every way of creating a slip runs `Sync`, so this is rare, and a slip made inside the
  last minute has no reminder anyway (a slip made later than 15 minutes out still schedules the remaining checkpoints
  down to 1 minute before kickoff). A kickoff moved earlier with no visit since has the same result: the old tasks fire
  after kickoff and skip.
- A broken queue or missing IAM stops reminders and results checks without stopping anything else. Enqueue errors are
  logged on each `Sync`, event pushes keep working, results then wait for the next visit, and the runbook's first-week
  check catches it.

## Related

- [Access](access.md): the public routes and the session checks everything else runs through.
- [Routes](../reference/routes.md): the manifest, worker, push, and static route table.
- [Configuration](../reference/config.md): `VAPID_PUBLIC_KEY`, `VAPID_PRIVATE_KEY`, `REMINDER_TOKEN`, and
  `REMINDER_QUEUE`.
- [Database schema](../reference/schema.md): `push_subscriptions`, `push_log`, `notification_prefs`, `reminder_tasks`,
  and `result_checks`.
- [Push setup](../runbooks/push-setup.md): generating a key pair, turning push and reminders on in dev and prod, and the
  first-week check.
- [Live updates](live-updates.md): the `EventSource` stream the worker deliberately does not sit in front of.
- [Local development](../guides/local-dev.md): serving the app on `localhost`, which browsers treat as a secure context.
