# Phase 4: Phase 4: Architecture and living docs

## Done

### Task 6: Docs: amend `ARCHITECTURE.md` (`Outbound push and timed reminders`), update the `AGENTS.md` free-tier guardrail for four reminder checkpoints, and update `docs/concepts/notifications.md`, `docs/reference/schema.md`, and `docs/reference/routes.md`, then run `good-vibes docs lint`.

- Amended `ARCHITECTURE.md` (`Outbound push and timed reminders`) to reflect the five slip events (`legs_added`, `member_locked`, `slip_locked`, `leg_graded`, `slip_graded`) and the four staged kickoff reminder checkpoints (`15m`, `5m`, `2m`, `1m`).
- Updated the `AGENTS.md` free-tier guardrail from one 20-minute reminder task to four staged checkpoint tasks per open slip.
- Updated `docs/concepts/notifications.md` for the authenticated opt-in prompt, service worker `activate`/`renotify`/`pushsubscriptionchange` behavior, `member_locked` and `leg_graded` events, and staged reminders, keeping code-span density within the concept-doc budget.
- Updated `docs/reference/schema.md` for migration `0023_reminder_checkpoints.sql`, the `(slip_id, lead_minutes)` `reminder_tasks` schema, and `push_log` keys, and updated `docs/reference/routes.md` for `/sw.js` and `POST /internal/reminders?lead=`.
- Ran `good-vibes docs lint` and confirmed `0 error(s)` with no warnings on the edited docs.

## Deviations

None.

## Open issues

None.

## Next-phase notes

None.

## Files touched

- `AGENTS.md`
- `ARCHITECTURE.md`
- `docs/concepts/notifications.md`
- `docs/reference/routes.md`
- `docs/reference/schema.md`

## Run log

- Mode: 
- Checkpoints: task-6
- Verify: verify passed: test 600ms; skipped: generate (no matching files), lint (no matching files), actionlint (no matching files), deploy-blackout (no matching files)
- Rounds used: 1 of 2; verify failures: 0
