# Task 1 note

## Done

- Added the six-entry alert type table in `internal/push/alerts.go` with `Kind`, `Label`, `Help`, and `DefaultOn`, plus `AlertTypeFor` and `AlertType.Enabled`.
- Added migration `0042_notification_prefs.sql` for `notification_prefs(user_id, kind, enabled)` with primary key `(user_id, kind)`, and store methods `NotificationPrefs`, `NotificationPrefsForUsers`, and `SetNotificationPref` that store only choices differing from the default.
- Added `Kind` to `push.Message`, excluded it from the wire payload, and made `SendToUsers` drop users who muted the kind; an empty kind always sends, and a failed preference read logs the error and falls back to defaults.
- Gave every existing message a kind: legs added (`friend_pick`), slip locked and changed after placed (`ready`), slip graded (`my_result`), reminders (`reminder`), and Send test remains empty.
- Split leg grade alerts into the owner's `my_result` and other members' `friend_leg`, added `LegGradeEvent.UserID` so the notifier knows the leg's owner, and added settings and recipient tests.

## Deviations

None.

## Open issues

- `new_slip` is in the alert table but no message uses it yet; Task 2 adds the slips-opened event and messages.
- Leg grade wording now uses "Your ... hit/missed" and "Sam's ... hit/missed", and friends' batch messages use tag `slip-{id}-friends-legs` so they do not overwrite the owner's batch. `docs/concepts/notifications.md` still describes the old leg-grade wording and tags.
- The count of legs home, deciding-leg naming, one-alert rules, and the full recipient table test are still pending for Task 2.

## Next-phase notes

- Use `push.AlertTypes` in order for the profile switches, `push.AlertTypeFor` to reject unknown kinds with 400, and `alertType.Enabled(prefs)` to resolve a displayed switch with defaults.
- Store API for the route is `store.NotificationPrefs(ctx, userID)` and `store.SetNotificationPref(ctx, userID, kind, enabled, defaultOn)`.
- `AlertTypes` is an exported slice and should be treated as read-only.
- Existing tests opt users into `friend_pick` and `friend_leg` explicitly because both default off.

## Commit

feat(push): filter sends by alert type

Give each notification an alert type and apply per-person settings at the one send path so muted alerts stay quiet across devices. Split leg results into the owner's result and friends' leg alerts, and add the settings table and tests that lock down the defaults.
