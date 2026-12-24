# Phase 2: Phase 2: Better moments

## Done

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

## Deviations

None.

## Open issues

### Task 3

- `docs/concepts/notifications.md` still needs `slips_opened` / `new_slip` added to its events table and the grouped-alert title/tag/tap behavior documented; Task 4 owns the updated events table. `docs/reference/schema.md` may also list the new `new_slip` `push_log` kind.

### Task 4

- `picks_complete` replaces `legs_added` for the add that completes a slip; push handles both the `ready` and `friend_pick` messages from that single event. Any future listener expecting `legs_added` on every add should account for the completion event.
- The events table and `push_log` docs now include `slips_opened`/`new_slip` and `picks_complete`/`all_picks_in`.
- Real-phone checks remain manual per the design verification section.

## Next-phase notes

### Task 3

- `slips.Event` now carries `GroupID` and `OpenedSlips []db.Slip` for `EventSlipsOpened`; `NotifySlipsOpened(ctx, actorID, opened)` can take slips from several groups and raises one event per group.
- `db.PushLogNewSlip = "new_slip"` reserves one slip-wide row per slip. `notifySlipsOpened` groups fresh slips by `GroupID`, excludes the actor, and builds per-recipient summaries from slip membership.
- New message helpers live in `internal/push/notify.go`: `newSlipOpenedMessage(slip, actorName)` and `newSlipsOpenedMessage(group, slipCount, legs)`. Single-slip alerts use tag `slip-{id}`; grouped alerts use tag `group-{id}-week` and URL `/groups/{id}/week`.
- The Pick'em path still raises `legs_added` alongside `slips_opened`; a single-member split sends no push for either today, so Task 4's "All picks are in" handling will need to skip single-player slips.

### Task 4

- Phase 3's results check should keep going through `AutoGradeLegs`/`SetLegResult`; `EventLegGraded.SlipResult` carries the newly settled result when that grade ends the slip, and the push side already reserves `PushLogGraded` and sends the single slip alert.
- `EventSlipGraded` still carries the manual actor (`0` for auto) and is the path for slips that settle without a WON/LOST leg transition; it now skips a manual actor.
- `PushLogAllPicksIn` is slip-wide (`user_id` 0), and new-status pushes call `ReservePushLog` before building deliveries.

### Phase review fix

Versus and Co-Op home counts now differ intentionally: Co-Op reports the whole slip's record, Versus reports only the
owner's legs. All tests pass with `go test -short ./...`.

## Files touched

- `docs/concepts/notifications.md`
- `docs/concepts/slips.md`
- `docs/reference/schema.md`
- `internal/db/migrate_test.go`
- `internal/db/push.go`
- `internal/push/alerts.go`
- `internal/push/notify.go`
- `internal/push/notify_internal_test.go`
- `internal/push/notify_test.go`
- `internal/push/recipients_test.go`
- `internal/slips/events_test.go`
- `internal/slips/manage_test.go`
- `internal/slips/rules.go`
- `internal/slips/slips.go`
- `internal/slips/slips_test.go`
- `internal/web/home.go`
- `internal/web/new_slip_test.go`
- `internal/web/pickem.go`
- `internal/web/slips.go`

## Run log

- Mode: 
- Checkpoints: task-3, task-4, phase-2-review-2
- Verify: verify passed: gv-fix 400ms, generate 600ms, mod 0s, lint 6.5s, test 7.3s, betterleaks 0s; skipped: actionlint (no matching files), shellcheck (no matching files), hadolint (no matching files), weekly-stats-test (no matching files)
- Rounds used: 2 of 3; verify failures: 2
