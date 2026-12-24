# Phase 1: Phase 1: Alert types and switches

## Done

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

## Deviations

None.

## Open issues

### Task 1

- `new_slip` is in the alert table but no message uses it yet; Task 2 adds the slips-opened event and messages.
- Leg grade wording now uses "Your ... hit/missed" and "Sam's ... hit/missed", and friends' batch messages use tag `slip-{id}-friends-legs` so they do not overwrite the owner's batch. `docs/concepts/notifications.md` still describes the old leg-grade wording and tags.
- The count of legs home, deciding-leg naming, one-alert rules, and the full recipient table test are still pending for Task 2.

### Task 2

- The `new_slip` switch is present and defaults on, but no sender uses `new_slip` yet; Phase 2 adds the slips-opened event and messages.
- Phase 2 still needs the "All picks are in" alert, deciding-leg naming, the count of legs home, and the full recipient table tests.
- `docs/concepts/notifications.md` now matches Task 1's leg-grade wording and tags; Phase 2 should extend its events table for the new events.

## Next-phase notes

### Task 1

- Use `push.AlertTypes` in order for the profile switches, `push.AlertTypeFor` to reject unknown kinds with 400, and `alertType.Enabled(prefs)` to resolve a displayed switch with defaults.
- Store API for the route is `store.NotificationPrefs(ctx, userID)` and `store.SetNotificationPref(ctx, userID, kind, enabled, defaultOn)`.
- `AlertTypes` is an exported slice and should be treated as read-only.
- Existing tests opt users into `friend_pick` and `friend_leg` explicitly because both default off.

### Task 2

- The save route lives in `pushHandlers` (`internal/web/push.go`), and `RenderPartial` maps `notification-switch` to `web/templates/partials.html`. The new button uses allowlisted `data-track="toggle-notification"` in `internal/web/engagement.go`.
- `profile` loads `NotificationPrefs` only when push is enabled and builds `PushCard.Alerts` through `newNotificationSwitch`; use the same helper if another screen needs a switch.
- The switch form posts `enabled=1` or `enabled=0`; `parseActive` also accepts an empty value to flip the stored current state.

### Phase review fix

Leg-grade events send at most one `my_result` and one `friend_leg` summary per recipient across the whole batch. Keep
the build-then-send-concurrently pattern for any new multi-message event so it stays inside the 3 second send cap, and
take owner names only from the slip member list.

## Files touched

- `GLOSSARY.md`
- `docs/concepts/notifications.md`
- `docs/llms.txt`
- `docs/reference/routes.md`
- `docs/reference/schema.md`
- `internal/db/migrate_internal_test.go`
- `internal/db/migrate_test.go`
- `internal/db/migrations/0042_notification_prefs.sql`
- `internal/db/notification_prefs.go`
- `internal/db/notification_prefs_test.go`
- `internal/push/alerts.go`
- `internal/push/alerts_test.go`
- `internal/push/notify.go`
- `internal/push/notify_internal_test.go`
- `internal/push/notify_test.go`
- `internal/push/send.go`
- `internal/push/send_internal_test.go`
- `internal/reminders/reminders.go`
- `internal/reminders/reminders_test.go`
- `internal/slips/events_test.go`
- `internal/slips/rules.go`
- `internal/web/engagement.go`
- `internal/web/push.go`
- `internal/web/push_test.go`
- `internal/web/render.go`
- `internal/web/slips.go`
- `web/templates/partials.html`
- `web/templates/profile.html`

## Run log

- Mode: 
- Checkpoints: task-1, task-2, phase-1-review-2
- Verify: verify passed: gv-fix changed: docs/concepts/notifications.md, generate 400ms, mod 0s, lint 7.9s, test 5.3s, betterleaks 0s; skipped: actionlint (no matching files), shellcheck (no matching files), hadolint (no matching files), weekly-stats-test (no matching files)
- Rounds used: 2 of 3; verify failures: 0
