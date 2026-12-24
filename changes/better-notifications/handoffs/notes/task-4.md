## Done

- Added the `picks_complete` slip event, raised only when an add fills every member's quota, and sent the `ready` "All picks are in. Finalize it when you're ready." alert once per slip through `push_log` kind `all_picks_in`; Versus and single-player slips skip it.
- Applied the last-pick one-alert rule in one event build: members with `ready` on get only "All picks are in" while members with it off get the normal `friend_pick` alert if opted in, all sent concurrently.
- Added the slip's new result to `leg_graded` events so the settling grade sends members with `my_result` on only the slip alert, naming the deciding leg when there is one, and reserves `graded` so the following `slip_graded` event stays quiet.
- Added owner-only home counts ("3 of 5 home.") while a slip or Versus ticket is alive, skipped counts after a bust, kept later legs sending, and excluded manual graders from both leg and slip alerts.
- Added the full recipient table tests for every row and one-alert rule across Co-Op, Versus, and single-player slips, message helper tests, and updated the events table in `docs/concepts/notifications.md`, `docs/concepts/slips.md`, and `docs/reference/schema.md`.

## Deviations

None.

## Open issues

- `picks_complete` replaces `legs_added` for the add that completes a slip; push handles both the `ready` and `friend_pick` messages from that single event. Any future listener expecting `legs_added` on every add should account for the completion event.
- The events table and `push_log` docs now include `slips_opened`/`new_slip` and `picks_complete`/`all_picks_in`.
- Real-phone checks remain manual per the design verification section.

## Next-phase notes

- Phase 3's results check should keep going through `AutoGradeLegs`/`SetLegResult`; `EventLegGraded.SlipResult` carries the newly settled result when that grade ends the slip, and the push side already reserves `PushLogGraded` and sends the single slip alert.
- `EventSlipGraded` still carries the manual actor (`0` for auto) and is the path for slips that settle without a WON/LOST leg transition; it now skips a manual actor.
- `PushLogAllPicksIn` is slip-wide (`user_id` 0), and new-status pushes call `ReservePushLog` before building deliveries.

## Commit

feat(push): add all-picks-in and result context

Friends now hear when the last pick lands, and leg results say whose pick it was, how many legs are home, and which leg settled the slip without double alerts.
