---
slug: notifications-prompt-and-alerts
run: 20261128-155455-notifications-prompt-and-alerts
outcome: done
generated: 2026-11-28T16:22:33Z
---

# Run summary: notifications-prompt-and-alerts

## Outcome

- Status: done
- Branch: notifications-prompt-and-alerts
- Close-out: written
- Close: pending
- Final verdict: agy@gemini-4-neon-medium approved (issues: 0)

## Totals

- Tasks: 6 of 6
- Phases: 4
- Checkpoints: 7
- Duration: 24m39s
- Cost: $—
- Fresh input tokens: 1681231
- Cache read tokens: 15483993
- Cache write tokens: 0
- Output tokens: 246191

| Model | Tokens | Cost |
| --- | ---: | ---: |
| gemini-4-hydrogen-medium | 14350670 | $— |
| gemini-4-neon-medium | 3060745 | $— |

## Phases

### Phase 1: Member lock-in and leg pass/fail push events

Tasks:

- [x] Add `PushLogLegGraded` in `internal/db`, emit `EventMemberLocked` on non-final `LockIn` and `EventLegGraded` on `SetLegResult`/`AutoGradeLegs` for `WON`/`LOST` legs in `internal/slips`, and deliver them in `internal/push` with per-leg outcome dedupe, batch collapsing, and distinct notification tags, with tests across `internal/db`, `internal/slips`, and `internal/push`.

Phase totals: 1 checkpoints, 4m32s, $—, 1579153 input / 24910 output / 1465295 cache read / 0 cache write tokens

Checkpoints: task-1 Review fixes: 0 Integration checks: 0

#### Done

### Task 1: Add `PushLogLegGraded` in `internal/db`, emit `EventMemberLocked` on non-final `LockIn` and `EventLegGraded` on `SetLegResult`/`AutoGradeLegs` for `WON`/`LOST` legs in `internal/slips`, and deliver them in `internal/push` with per-leg outcome dedupe, batch collapsing, and distinct notification tags, with tests across `internal/db`, `internal/slips`, and `internal/push`.

- Added `PushLogLegGraded` (`"leg_graded"`) in `internal/db` with dedupe tests for per-leg outcome keys.
- Added `EventMemberLocked`, `EventLegGraded`, and `LegGradeEvent` in `internal/slips`, emitting `EventMemberLocked` on non-final `LockIn` and `EventLegGraded` on `SetLegResult`/`AutoGradeLegs` for `WON`/`LOST` transitions before `EventSlipGraded`.
- Implemented `EventMemberLocked` and `EventLegGraded` delivery in `internal/push` with `push_log` per-leg outcome dedupe, multi-leg batch collapsing, and distinct notification tags (`slip-{id}-lock`, `slip-{id}-leg-{legID}`, `slip-{id}-legs`, and `slip-{id}-graded`).
- Added and updated unit and integration tests across `internal/db`, `internal/slips`, and `internal/push`.

### Phase 2: Staged 15m, 5m, 2m, and 1m kickoff reminders

Tasks:

- [x] Add `internal/db/migrations/0023_reminder_checkpoints.sql`, update `internal/db` reminder task storage to key by `(slip_id, lead_minutes)`, and add optional `Urgency` to `push.Message` in `internal/push`, with migration, store, and sender tests.
- [x] Update `internal/reminders` to schedule and fire the four checkpoints (`15m`, `5m`, `2m`, `1m`) with contiguous windows, per-checkpoint `push_log` dedupe, high urgency for `5m`/`2m`/`1m`, and checkpoint-scoped `CloudTasks` and `LocalTimers` names; update `cmd/server` `POST /internal/reminders` (`lead` query param plus graceful `stale` skip when omitted), with full scheduler, reminder, and handler tests.

Phase totals: 2 checkpoints, 7m18s, $—, 3158306 input / 49820 output / 2930590 cache read / 0 cache write tokens

Checkpoints: task-2, task-3 Review fixes: 0 Integration checks: 0

#### Done

### Task 2: Add `internal/db/migrations/0023_reminder_checkpoints.sql`, update `internal/db` reminder task storage to key by `(slip_id, lead_minutes)`, and add optional `Urgency` to `push.Message` in `internal/push`, with migration, store, and sender tests.

- Added `internal/db/migrations/0023_reminder_checkpoints.sql` to recreate `reminder_tasks` with `PRIMARY KEY (slip_id, lead_minutes)` and drop pre-migration 20-minute rows, with `TestMigration0023ReminderCheckpoints` in `internal/db/migrate_test.go` and updated schema version assertions.
- Updated `internal/db/reminders.go` (`ReminderTaskKey`, `ReminderTask.LeadMinutes`, `ReminderTasks`, `UpsertReminderTask`) to key reminder tasks by `(slip_id, lead_minutes)`, with store tests in `internal/db/reminders_test.go`.
- Updated the existing `ReminderTasks` map lookups in `internal/reminders/reminders.go` and `internal/reminders/sync_test.go` to use `db.ReminderTaskKey{SlipID: slip.ID}` so `internal/reminders` continues to compile and pass tests ahead of the next task.
- Added `UrgencyNormal`, `UrgencyHigh`, and `Message.Urgency` (`json:"-"`) in `internal/push/send.go` so callers can request high-urgency Web Push delivery while defaulting to normal, with `TestSendToUsersUsesMessageUrgency` in `internal/push/send_test.go`.

### Task 3: Update `internal/reminders` to schedule and fire the four checkpoints (`15m`, `5m`, `2m`, `1m`) with contiguous windows, per-checkpoint `push_log` dedupe, high urgency for `5m`/`2m`/`1m`, and checkpoint-scoped `CloudTasks` and `LocalTimers` names; update `cmd/server` `POST /internal/reminders` (`lead` query param plus graceful `stale` skip when omitted), with full scheduler, reminder, and handler tests.

- Replaced the single 20-minute `LeadTime` in `internal/reminders/reminders.go` with ordered `Checkpoints` (`15m`, `5m`, `2m`, `1m`), contiguous fire windows (`20m-10m`, `7m-3m`, `3m-90s`, `90s-0s`), per-checkpoint `push_log` dedupe (`"%dm"`), exact minute copy, and `push.UrgencyHigh` for `5m`/`2m`/`1m` (`push.UrgencyNormal` for `15m`), with `SendNow` firing the `15m` checkpoint.
- Updated `Scheduler.Enqueue` and `FireFunc` in `internal/reminders/scheduler.go` to pass `leadMinutes`, keyed `LocalTimers` by `{slipID}-{startUnix}-{leadMinutes}m`, and updated `CloudTasks` in `internal/reminders/cloud_tasks.go` to name tasks `{hash}-slip-{slipID}-{startUnix}-{leadMinutes}m` targeting `&lead={minutes}`.
- Updated `cmd/server/main.go` (`reminderRunner` and `newReminderHandler`) to require a valid `lead` checkpoint query parameter and return `200 {"skipped":"stale"}` when `lead` is omitted for legacy pre-deploy 20m tasks.
- Updated and expanded tests in `internal/reminders/reminders_test.go`, `internal/reminders/sync_test.go`, `internal/reminders/cloud_tasks_test.go`, `internal/reminders/local_timers_test.go`, and `cmd/server/reminders_test.go`.

### Phase 3: Mobile and desktop opt-in prompt and service-worker reliability

Tasks:

- [x] Add `PushPublicKey` to `web.Page` for signed-in users, render the phone-first dismissible `[data-push-prompt]` banner in `web/templates/layout.html`, and implement prompt state, 7-day `localStorage` dismissal, iOS Add to Home Screen guidance, and once-per-session subscription resync in `web/static/app.js`, with layout and handler tests.
- [x] Update `web/sw.js` to call `clients.claim()` on `activate`, set `renotify` on tagged notifications, and re-sync rotated endpoints on `pushsubscriptionchange` via `POST /push/subscription`, with worker route tests.

Phase totals: 2 checkpoints, 4m21s, $—, 3158306 input / 49820 output / 2930590 cache read / 0 cache write tokens

Checkpoints: task-4, task-5 Review fixes: 0 Integration checks: 0

#### Done

### Task 4: Add `PushPublicKey` to `web.Page` for signed-in users, render the phone-first dismissible `[data-push-prompt]` banner in `web/templates/layout.html`, and implement prompt state, 7-day `localStorage` dismissal, iOS Add to Home Screen guidance, and once-per-session subscription resync in `web/static/app.js`, with layout and handler tests.

- Added `PushPublicKey` to `web.Page` and populated it in `slipHandlers.pageWithTab` and `researchHandlers.page` when Web Push is enabled and a user is signed in.
- Rendered the phone-first dismissible `[data-push-prompt]` `<aside>` banner directly above `<main>` in `web/templates/layout.html` for signed-in users with a VAPID public key.
- Implemented `initPushPrompt` and `bindPushPrompt` in `web/static/app.js` with prompt state evaluation, 7-day `localStorage` dismissal (`pc_push_prompt_dismissed_until`), iOS Add to Home Screen guidance, user-gesture-safe `Notification.requestPermission()`, and once-per-session subscription resync (`pc_push_synced` in `sessionStorage`).
- Added layout and handler tests in `internal/web/layout_test.go` and `internal/web/push_test.go` verifying `[data-push-prompt]` rendering across authenticated, unauthenticated, and VAPID-off configurations.

### Task 5: Update `web/sw.js` to call `clients.claim()` on `activate`, set `renotify` on tagged notifications, and re-sync rotated endpoints on `pushsubscriptionchange` via `POST /push/subscription`, with worker route tests.

- Added an `activate` listener in `web/sw.js` that calls `self.clients.claim()` so updated service workers take control of open tabs immediately.
- Set `renotify: Boolean(payload.tag)` in `showNotification` so updated tagged alerts (like countdown reminders) re-alert on mobile and desktop.
- Added a `pushsubscriptionchange` listener in `web/sw.js` that re-subscribes and posts the rotated subscription to `POST /push/subscription` with `credentials: "same-origin"` and `HX-Request: true`.
- Updated `internal/web/pwa_test.go` to verify `GET /sw.js` includes `activate`, `clients.claim()`, `renotify:`, `pushsubscriptionchange`, and `/push/subscription` while keeping no `fetch` or `caches` handlers.

### Phase 4: Architecture and living docs

Tasks:

- [x] Docs: amend `ARCHITECTURE.md` (`Outbound push and timed reminders`), update the `AGENTS.md` free-tier guardrail for four reminder checkpoints, and update `docs/concepts/notifications.md`, `docs/reference/schema.md`, and `docs/reference/routes.md`, then run `good-vibes docs lint`.

Phase totals: 2 checkpoints, 7m47s, $—, 7885461 input / 110441 output / 6932318 cache read / 0 cache write tokens

Checkpoints: task-6, final Review fixes: 0 Integration checks: 0

#### Done

### Task 6: Docs: amend `ARCHITECTURE.md` (`Outbound push and timed reminders`), update the `AGENTS.md` free-tier guardrail for four reminder checkpoints, and update `docs/concepts/notifications.md`, `docs/reference/schema.md`, and `docs/reference/routes.md`, then run `good-vibes docs lint`.

- Amended `ARCHITECTURE.md` (`Outbound push and timed reminders`) to reflect the five slip events (`legs_added`, `member_locked`, `slip_locked`, `leg_graded`, `slip_graded`) and the four staged kickoff reminder checkpoints (`15m`, `5m`, `2m`, `1m`).
- Updated the `AGENTS.md` free-tier guardrail from one 20-minute reminder task to four staged checkpoint tasks per open slip.
- Updated `docs/concepts/notifications.md` for the authenticated opt-in prompt, service worker `activate`/`renotify`/`pushsubscriptionchange` behavior, `member_locked` and `leg_graded` events, and staged reminders, keeping code-span density within the concept-doc budget.
- Updated `docs/reference/schema.md` for migration `0023_reminder_checkpoints.sql`, the `(slip_id, lead_minutes)` `reminder_tasks` schema, and `push_log` keys, and updated `docs/reference/routes.md` for `/sw.js` and `POST /internal/reminders?lead=`.
- Ran `good-vibes docs lint` and confirmed `0 error(s)` with no warnings on the edited docs.

## Final gate

- Rounds used: 1; verify failures: 0
- Final verify: passed
- Open issues: none

## Ship

- Sync: none
- Recipe: ask
