# Task 3 note

## Done

- Added the `slips_opened` event and `Service.NotifySlipsOpened`, which groups created slips into one event per group, and changed `EnsureWeekSlips` to return the slips a call created separately from all slips in the week.
- Raised the event after writes from every creation path: hand-written `POST /slips`, recurring schedule creation, the group-week page's `EnsureWeekSlips`, and Pick'em's "to slip".
- Sent `new_slip` pushes for one hand-made slip ("Sam started this one. You need 2 legs."), one scheduled slip ("Picks are open. You need 2 legs."), and several slips grouped per group ("3 slips are open. You need 5 legs." opening the group's week), with recipients taken from the slip members minus the actor and each slip deduped through a `push_log` row.
- Added tests for event grouping, every creation path, a refused create sending nothing, two racing visits announcing one slip once, message wording, custom-slip member filtering, the `new_slip` mute switch, and repeated-event dedupe.

## Deviations

None.

## Open issues

- `docs/concepts/notifications.md` still needs `slips_opened` / `new_slip` added to its events table and the grouped-alert title/tag/tap behavior documented; Task 4 owns the updated events table. `docs/reference/schema.md` may also list the new `new_slip` `push_log` kind.

## Next-phase notes

- `slips.Event` now carries `GroupID` and `OpenedSlips []db.Slip` for `EventSlipsOpened`; `NotifySlipsOpened(ctx, actorID, opened)` can take slips from several groups and raises one event per group.
- `db.PushLogNewSlip = "new_slip"` reserves one slip-wide row per slip. `notifySlipsOpened` groups fresh slips by `GroupID`, excludes the actor, and builds per-recipient summaries from slip membership.
- New message helpers live in `internal/push/notify.go`: `newSlipOpenedMessage(slip, actorName)` and `newSlipsOpenedMessage(group, slipCount, legs)`. Single-slip alerts use tag `slip-{id}`; grouped alerts use tag `group-{id}-week` and URL `/groups/{id}/week`.
- The Pick'em path still raises `legs_added` alongside `slips_opened`; a single-member split sends no push for either today, so Task 4's "All picks are in" handling will need to skip single-player slips.

## Commit

feat(push): announce newly opened slips

Tell group members when a slip opens without repeating a racing visit's announcement. Several scheduled slips collapse into one alert that opens the group's week, while hand-made slips name who started them.
