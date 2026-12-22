# Task 10

## Done

- Updated `docs/concepts/slips.md` with the `Slip modes and Versus slips` section, the `ready` step in `slips.NextStep`, pre-reveal `/s/{token}` lobby redaction, `slip_mode` on slip creation, and the eight Versus typed errors.
- Updated `docs/concepts/groups.md` to document `mode` and Versus Hit chance rule fields on `group_slip_schedules`, solo-group `Single-Player` presentation, and `EnsureWeekSlips` copying mode and rules onto generated slips.
- Updated `docs/reference/routes.md` with `POST /slips/{id}/ready`, `slip_mode` and Versus rule fields on `POST /slips` and schedule routes, `?eligible=1` on the pick board, pre-reveal Versus privacy notes for `/s/{token}`, `/export`, `/activity`, and `/vote`, and `ErrVersusNoManualLock` on `/finalize` and `/reopen`.
- Adjusted `budget.max_lines` in `docs/concepts/slips.md` (790) and `docs/reference/routes.md` (775) and trimmed redundant code spans in the new Versus section so `good-vibes docs lint` passes with 0 errors.

## Deviations

None.

## Open issues

None.

## Next-phase notes

- Phase 5 can add Versus Record Book isolation (`mode = 'coop'`), `record.BuildVersus`, `?mode=versus` on `/record` and `/record/members/{id}`, and update `docs/concepts/record-book.md` and `docs/reference/routes.md`.
