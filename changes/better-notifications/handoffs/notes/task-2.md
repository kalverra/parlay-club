# Task 2 note

## Done

- Added the six per-person alert-type switches under "What to send me" on `/me`, rendering defaults from `push.AlertTypes` and stored overrides from `notification_prefs` even when no device is subscribed.
- Added `PUT /me/notifications/{kind}`, which saves one switch, swaps in the saved `notification-switch` partial, answers 400 for an unknown kind or bad value, and answers 404 when VAPID is off.
- Added profile and route tests for defaults, each switch both ways, another person's settings staying untouched, unknown kinds and bad values, VAPID-off 404, and the empty-device case.
- Updated `docs/concepts/notifications.md`, `docs/reference/routes.md`, `docs/reference/schema.md`, and `GLOSSARY.md` for alert types and `notification_prefs`, and regenerated `docs/llms.txt`.

## Deviations

None.

## Open issues

- The `new_slip` switch is present and defaults on, but no sender uses `new_slip` yet; Phase 2 adds the slips-opened event and messages.
- Phase 2 still needs the "All picks are in" alert, deciding-leg naming, the count of legs home, and the full recipient table tests.
- `docs/concepts/notifications.md` now matches Task 1's leg-grade wording and tags; Phase 2 should extend its events table for the new events.

## Next-phase notes

- The save route lives in `pushHandlers` (`internal/web/push.go`), and `RenderPartial` maps `notification-switch` to `web/templates/partials.html`. The new button uses allowlisted `data-track="toggle-notification"` in `internal/web/engagement.go`.
- `profile` loads `NotificationPrefs` only when push is enabled and builds `PushCard.Alerts` through `newNotificationSwitch`; use the same helper if another screen needs a switch.
- The switch form posts `enabled=1` or `enabled=0`; `parseActive` also accepts an empty value to flip the stored current state.

## Commit

feat(push): add per-person alert switches

Let people choose which alert types reach their devices from the profile card. The save route stores only choices that differ from defaults so a later default change reaches anyone who never chose.
