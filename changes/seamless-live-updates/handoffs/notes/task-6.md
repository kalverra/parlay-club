# Task 6 notes

## Done

- `docs/concepts/live-updates.md` now documents the `live-state` handshake and its `deadlineSec` values, the live-aware
  idle suppression and status/resume pill, the kickoff wake-up and in-place `#slip-shell` swap, and the `data-live-key`
  change flash with its reduced-motion guard.
- `docs/reference/routes.md` adds `?mode=pick` to the events route and explains the OPEN-only pre-game tick, the
  `data-next-kickoff` wake-up, the `[data-live-status]` and resume control, and the swap-scoped change flash.
- `docs/concepts/data-refresh.md` ties the locked slip's kickoff reconnect to the live window and the 25-second
  `KickLive` tick, alongside the existing 60-second pre-game `KickPickLines` tick.
- `good-vibes docs lint` reports no errors for the three edited docs, and `data-refresh.md` stays inside its 360-line
  budget.

## Deviations

- None.

## Open issues

- The docs are checked by lint only; no test asserts their prose. A later UI change should update these three pages by
  hand.
- `data-refresh.md` sits exactly at its 360-line budget, so the next addition there needs a matching trim.

## Next-phase notes

- This closes Phase 3. The next work is review and closeout, which should check the documented phone-width behavior and
  flash feel against a real slip and pick board.
- Keep `docs/concepts/live-updates.md` as the single narrative source for stream and client behavior; routes and data
  refresh should stay short pointers to it.

## Commit

Document the seamless live updates behavior

The stream now opens with a live-state frame, ticks pick-board odds before kickoff, and stays open hands-free during
live games, while the client wakes at kickoff and flashes changed values. The docs need to describe that behavior so the
next change does not have to reverse-engineer it.
