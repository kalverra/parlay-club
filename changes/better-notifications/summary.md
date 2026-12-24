---
slug: better-notifications
run: 20261224-170845-better-notifications
outcome: done
generated: 2026-12-24T17:53:59Z
---

# Run summary: better-notifications

## Outcome

- Status: done
- Branch: better-notifications
- Close-out: written
- Close: pending
- Final verdict: no final review

## Totals

- Tasks: 7 of 7
- Phases: 3
- Checkpoints: 9
- Duration: 44m4s
- Cost: $4.30
- Fresh input tokens: 2283485
- Cache read tokens: 78019974
- Cache write tokens: 586741
- Output tokens: 559287

| Model | Tokens | Cost |
| --- | ---: | ---: |
| claude-sonnet-5-6 | 7083576 | $3.43 |
| fireworks-ai/accounts/fireworks/models/deepseek-v4p1-flash-1214 | 74365911 | $0.87 |

## Where the time went

| Bucket | Time | Share |
| --- | ---: | ---: |
| Worker model | 36m2s | 75% |
| Worker commands | 4m6s | 9% |
| Gate checks | 2m24s | 5% |
| Review | 5m37s | 12% |
| Overlap | 4m5s | 8% |

Buckets overlap by this much because lanes ran in parallel; the Duration counts each lane once.

Slowest commands:

| Command | Kind | Count | Time |
| --- | --- | ---: | ---: |
| `go test -race -short ./internal/slips ./internal/push ./internal/web >/tmp/test_race.out` | test | 1 | 21s |
| `good-vibes verify lint` | other | 2 | 19s |
| `go test -short ./internal/web/...` | test | 6 | 18s |
| `go test -short ./...` | test | 2 | 16s |
| `good-vibes verify lint && good-vibes verify test` | other | 1 | 16s |

Duplicate work:

- `go test -short ./...`: 2 runs, 16s; the gate ran `test` 8 times, 54s.
## Phases

### Phase 1: Alert types and switches

Tasks:

- [x] Add the alert type table, the settings table and store methods, and the filter in `SendToUsers`. Give every existing message a kind and split leg results into yours and friends', with the settings and recipient tests.
- [x] Add the six switches to the Notifications card with their save route, route tests, and updates to `docs/concepts/notifications.md`, `docs/reference/routes.md`, and `docs/reference/schema.md`. Add "Alert type" to `GLOSSARY.md`.

Phase totals: 3 checkpoints, 11m44s, $0.92, 19210597 input / 145473 output / 18525357 cache read / 120180 cache write tokens

Checkpoints: task-1, task-2, phase-1-review-2 Review fixes: 1 Integration checks: 0

#### Done

### Task 1: Add the alert type table, the settings table and store methods, and the filter in…

- Added the six-entry alert type table in `internal/push/alerts.go` with `Kind`, `Label`, `Help`, and `DefaultOn`, plus `AlertTypeFor` and `AlertType.Enabled`.
- Added migration `0042_notification_prefs.sql` for `notification_prefs(user_id, kind, enabled)` with primary key `(user_id, kind)`, and store methods `NotificationPrefs`, `NotificationPrefsForUsers`, and `SetNotificationPref` that store only choices differing from the default.
- Added `Kind` to `push.Message`, excluded it from the wire payload, and made `SendToUsers` drop users who muted the kind; an empty kind always sends, and a failed preference read logs the error and falls back to defaults.
- Gave every existing message a kind: legs added (`friend_pick`), slip locked and changed after placed (`ready`), slip graded (`my_result`), reminders (`reminder`), and Send test remains empty.
- Split leg grade alerts into the owner's `my_result` and other members' `friend_leg`, added `LegGradeEvent.UserID` so the notifier knows the leg's owner, and added settings and recipient tests.

### Task 2: Add the six switches to the Notifications card with their save route, route tests, and…

- Added the six per-person alert-type switches under "What to send me" on `/me`, rendering defaults from `push.AlertTypes` and stored overrides from `notification_prefs` even when no device is subscribed.
- Added `PUT /me/notifications/{kind}`, which saves one switch, swaps in the saved `notification-switch` partial, answers 400 for an unknown kind or bad value, and answers 404 when VAPID is off.
- Added profile and route tests for defaults, each switch both ways, another person's settings staying untouched, unknown kinds and bad values, VAPID-off 404, and the empty-device case.
- Updated `docs/concepts/notifications.md`, `docs/reference/routes.md`, `docs/reference/schema.md`, and `GLOSSARY.md` for alert types and `notification_prefs`, and regenerated `docs/llms.txt`.

### Phase review fix

- Leg-grade notifications now build one `my_result` summary per owner and one `friend_leg` summary per recipient from
  all fresh legs they do not own, naming a single owner and using a neutral "Your friends'" batch otherwise.
- Removed the `UserByID` owner fallback; an owner missing from slip members is logged and left out.
- Built every leg-grade message before sending and sent them concurrently, so the whole event shares one 3 second cap.
- Updated `docs/concepts/notifications.md` and added tests for a multi-owner friends' batch and the neutral summary.

### Phase 2: Better moments

Tasks:

- [x] Raise the slips-opened event from all three creation paths and send new slip alerts, grouped per group, with tests for each path and for two visits at once.
- [x] Add the "All picks are in" alert, whose leg it was, the count of legs home, and the one-alert rules, with the full recipient table test and an updated events table in `docs/concepts/notifications.md`.

Phase totals: 3 checkpoints, 15m49s, $1.04, 22308155 input / 177886 output / 21302278 cache read / 132686 cache write tokens

Checkpoints: task-3, task-4, phase-2-review-2 Review fixes: 1 Integration checks: 0

#### Done

### Task 3: Raise the slips-opened event from all three creation paths and send new slip alerts…

- Added the `slips_opened` event and `Service.NotifySlipsOpened`, which groups created slips into one event per group, and changed `EnsureWeekSlips` to return the slips a call created separately from all slips in the week.
- Raised the event after writes from every creation path: hand-written `POST /slips`, recurring schedule creation, the group-week page's `EnsureWeekSlips`, and Pick'em's "to slip".
- Sent `new_slip` pushes for one hand-made slip ("Sam started this one. You need 2 legs."), one scheduled slip ("Picks are open. You need 2 legs."), and several slips grouped per group ("3 slips are open. You need 5 legs." opening the group's week), with recipients taken from the slip members minus the actor and each slip deduped through a `push_log` row.
- Added tests for event grouping, every creation path, a refused create sending nothing, two racing visits announcing one slip once, message wording, custom-slip member filtering, the `new_slip` mute switch, and repeated-event dedupe.

### Task 4: Add the "All picks are in" alert, whose leg it was, the count of legs home, and the…

- Added the `picks_complete` slip event, raised only when an add fills every member's quota, and sent the `ready` "All picks are in. Finalize it when you're ready." alert once per slip through `push_log` kind `all_picks_in`; Versus and single-player slips skip it.
- Applied the last-pick one-alert rule in one event build: members with `ready` on get only "All picks are in" while members with it off get the normal `friend_pick` alert if opted in, all sent concurrently.
- Added the slip's new result to `leg_graded` events so the settling grade sends members with `my_result` on only the slip alert, naming the deciding leg when there is one, and reserves `graded` so the following `slip_graded` event stays quiet.
- Added owner-only home counts ("3 of 5 home.") while a slip or Versus ticket is alive, skipped counts after a bust, kept later legs sending, and excluded manual graders from both leg and slip alerts.
- Added the full recipient table tests for every row and one-alert rule across Co-Op, Versus, and single-player slips, message helper tests, and updated the events table in `docs/concepts/notifications.md`, `docs/concepts/slips.md`, and `docs/reference/schema.md`.

### Phase review fix

- Co-Op home counts now cover the whole slip (won legs out of all slip legs, at least members × `LegsPerMember`) while
  Versus counts stay owner-only; updated `ownerHome`, its tests for both modes, and the "After a bust" docs bullet.
- Slip-opened push sends are now timed outside the home page's DB timing window.
- Removed duplicate `notifySlipsOpened` grouping and local delivery/send loops by reusing `Event.GroupID`, `pushDelivery`,
  and `sendDeliveries`, and removed the unreachable empty-members check.
- `createSlip` now goes through the shared `notifySlipsOpened` helper.
- Turned on `friend_pick` for the Versus "skip all picks in" recipient test so a leak would fail it, and dropped the
  misspelled `leggsClean` helper while rewriting the home-count test.

### Phase 3: Results on time

Tasks:

- [x] Add the refresh method that syncs scores and grades one kickoff, and `POST /internal/results` with its retry chain and limit, with fixed-clock and handler tests.
- [x] Schedule checks from `reminders.Sync` with the new table, for Cloud Tasks and dev timers, with scheduler tests. Update the scheduled-jobs rule in `AGENTS.md`, the "Outbound push and timed reminders" section of `ARCHITECTURE.md`, and `docs/concepts/notifications.md`. Add "Results check" to `GLOSSARY.md`.
- [x] Fix `docs/runbooks/push-setup.md`: add the missing step that lets the runtime account read each new secret, and add a results check to the first-week checks.

Phase totals: 3 checkpoints, 15m30s, $1.83, 38593261 input / 229196 output / 37506206 cache read / 241837 cache write tokens

Checkpoints: task-5, task-6, task-7 Review fixes: 0 Integration checks: 0

#### Done

### Task 5: Add the refresh method that syncs scores and grades one kickoff, and…

- Added `refresh.Service.SyncResults(ctx, kickoff)`, which forces a scoreboard sync under a 60-second budget and grades only pending legs and Pick-Em picks on final games at that kickoff, regardless of slip status; box-score fetches use their own `box:{summaryKey}` single-flight key so they never join a live summary flight that returns nil.
- Added `POST /internal/results?kickoff={unix}&attempt={n}` with reminder-token auth, 404/401/400/503 behavior, a pending-leg precheck that makes no network call, a 75-second attempt request budget around the 60-second refresh, and 500 responses only for database, refresh-scheduler, or enqueue failures.
- Wired the retry chain through `resultsAttemptRunner`: refresh failures log and still fall through to the pending recheck, pending legs enqueue the next attempt 15 minutes later, duplicate task names succeed through `ErrAlreadyExists`, attempt 8 logs one warning and gives up, and task keys include kickoff and attempt.
- Added the results scheduling seam now: `reminders.ResultsScheduler`, `EnqueueResults` on `CloudTasks` and `LocalTimers`, `ResultsFirstDelay`, `ResultsRetryDelay`, and `ResultsMaxAttempts`, with main wiring active only when push is on and dev-timer callbacks active outside sandbox.
- Added fixed-clock refresh tests (forced fresh scoreboard, one kickoff only, live game, missing box-score stats, busted Co-Op slip, Pick-Em scoping, scoped grade flight keys, parent deadline, prop grading beside a held-open summary flight) and handler/runner/scheduler tests covering auth, bad values, no-pending no-ESPN proof, retry, refresh failure and timeout fallthrough, stop-on-grade, repeated task, enqueue failure, duplicate task, the 8-attempt limit, and push/sandbox gating.

### Task 6: Schedule checks from `reminders.Sync` with the new table, for Cloud Tasks and dev…

- Added migration `0043_result_checks.sql` and `db.Store` methods for `result_checks` plus `OpenAndLockedSlips`; `OpenSlips` now shares the status-query helper.
- Extended `reminders.Sync` to schedule one first results check per distinct kickoff across the eligible games of OPEN and LOCKED slips whose first check is still ahead and within seven days, deduping shared kickoffs, trusting `result_checks` only for durable schedulers, treating `ErrAlreadyExists` as accepted, and leaving no row on enqueue failure.
- Added fixed-clock scheduler tests for shared kickoffs, open/locked eligibility, horizon and past-check skips, moved kickoffs, failed and already-exists enqueues, and non-durable timer re-arming, plus a store test for `result_checks`.
- Updated scheduled-job limits in `AGENTS.md`, the outbound push section in `ARCHITECTURE.md`, `docs/concepts/notifications.md`, and `GLOSSARY.md`, and also refreshed `docs/reference/schema.md`, `routes.md`, and `config.md` for the new table and results endpoint; clarified the mixed reminder/results `Sync` reads, results error responses, shared-queue trade-off, and scheduler package comments.

### Task 7: Fix `docs/runbooks/push-setup.md`: add the missing step that lets the runtime account…

- Added step 5 to `docs/runbooks/push-setup.md`, granting `roles/secretmanager.secretAccessor` on `vapid-public-key`, `vapid-private-key`, and `reminder-token` to the runtime account, with a troubleshooting row for a revision that cannot load a new secret.
- Renumbered the production enable step to 6 (now naming push, reminders, and results checks, and noting the shared queue and `REMINDER_TOKEN`) and Check delivery to 7, updating the rotation cross-reference and precondition wording.
- Expanded the first-week section into "First-week checks" with a new Results checks subsection covering task names and timing, `results: scheduled`/`results: enqueue` logs, attempt JSON and retry/give-up behavior, and phone delivery without duplicates.
- Updated the Verify bullet and queue troubleshooting rows to include results tasks and enqueue errors, refreshed the runbook summary and line budget, and regenerated `docs/llms.txt`; also tweaked the related link text in `docs/concepts/notifications.md`.

## Final gate

- Rounds used: 0; verify failures: 0
- Final verify: passed
- Open issues: none

## Ship

- Sync: none
- Recipe: ask
