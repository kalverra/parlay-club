## Done

- Replaced `/slips/{id}/lock` and `/slips/{id}/unlock` with `POST /slips/{id}/finalize`, `POST /slips/{id}/reopen`, and `POST /slips/{id}/placed` in `internal/web/slips.go`, kicking `KickSlipExportEnrich` only on `OPEN` -> `LOCKED` transitions.
- Updated hub, pick tray, and group overview handlers and templates (`internal/web/slips.go`, `internal/web/pick.go`, `internal/web/home.go`, `internal/web/export.go`, `web/templates/partials.html`) for `StepFinalize`, `StepWaiting` copy, `Reopen to edit` with `hx-confirm` when `PlacedCount > 0`, member `Placed` pills, and the export card's `Placed N of M` bar + 1-tap `I placed it` toggle.
- Switched `slips.NextStep` to `StepFinalize` and removed the Phase 1/2 compatibility lock-in symbols (`StepLockIn`, `LockIn`, `Unlock`, `ErrLockedIn`, `EventMemberLocked`, `LockedCount`, `MemberCount`, `db.SlipMember.LockedAt`, `db.Store.SetSlipMemberLock`).
- Updated `internal/db`, `internal/slips`, and `internal/web` tests and added `TestExportCardPlacedBarAndReopenConfirm` in `internal/web/export_test.go`.

## Deviations

None.

## Open issues

- Zero-typing wager prefill, boost preset chips, and `PUT /slips/{id}/wagers/me` `Hx-Trigger: slip-updated` remain for Task 8; living docs (`docs/concepts/slips.md`, `docs/concepts/export.md`, `docs/reference/routes.md`) remain for Task 9.

## Next-phase notes

- Task 8 can now implement zero-typing wager prefill in `wagerView`, add the boost preset chips to `slip-wager` in `web/templates/partials.html` and `web/static/app.js`, and emit `Hx-Trigger: slip-updated` on `PUT /slips/{id}/wagers/me`.

## Commit

Replace slip lock-in routes with finalize and placed

Members no longer lock in individually before a slip can be finalized. Switching the web handlers, templates, and next-step state machine to slip-level finalize, reopen, and per-member placed tracking lets any member finalize once picks are in and track who has placed the bet.
