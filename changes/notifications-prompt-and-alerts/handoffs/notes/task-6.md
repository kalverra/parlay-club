# Task 6

## Done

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

## Commit

Update architecture and living docs for push alerts

Align the architecture overview, free-tier guardrails, concept guide, schema reference, and routes reference with the new opt-in prompt, member lock and leg grade notifications, and staged kickoff reminders.
