# Phase 3: Phase 3: Hub, export placed bar, pick board, and zero-typing wager prefill

## Done

### Task 7: Replace `/slips/{id}/lock` and `/slips/{id}/unlock` with `POST /slips/{id}/finalize`, `POST /slips/{id}/reopen`, and `POST /slips/{id}/placed` in `internal/web`, update hub/board/tray/home handlers and templates (`StepFinalize`, reopen confirm when `PlacedCount > 0`, member `Placed` pills, and the export card's `Placed N of M` bar + 1-tap "I placed it" toggle) with handler and export tests.

- Replaced `/slips/{id}/lock` and `/slips/{id}/unlock` with `POST /slips/{id}/finalize`, `POST /slips/{id}/reopen`, and `POST /slips/{id}/placed` in `internal/web/slips.go`, kicking `KickSlipExportEnrich` only on `OPEN` -> `LOCKED` transitions.
- Updated hub, pick tray, and group overview handlers and templates (`internal/web/slips.go`, `internal/web/pick.go`, `internal/web/home.go`, `internal/web/export.go`, `web/templates/partials.html`) for `StepFinalize`, `StepWaiting` copy, `Reopen to edit` with `hx-confirm` when `PlacedCount > 0`, member `Placed` pills, and the export card's `Placed N of M` bar + 1-tap `I placed it` toggle.
- Switched `slips.NextStep` to `StepFinalize` and removed the Phase 1/2 compatibility lock-in symbols (`StepLockIn`, `LockIn`, `Unlock`, `ErrLockedIn`, `EventMemberLocked`, `LockedCount`, `MemberCount`, `db.SlipMember.LockedAt`, `db.Store.SetSlipMemberLock`).
- Updated `internal/db`, `internal/slips`, and `internal/web` tests and added `TestExportCardPlacedBarAndReopenConfirm` in `internal/web/export_test.go`.

### Task 8: Prefill `wagerView` from `LatestWagerForUser` (stake/fallback book), `User.HomeBook`, and book-matched combined odds, add 1-tap boost preset chips (`0%`, `25%`, `30%`, `50%`) to `slip-wager` with a minimal handler in `web/static/app.js`, trigger `slip-updated` on wager save so placed status refreshes live, and add tests in `internal/web/wagers_test.go`.

- Prefilled `wagerView` in `internal/web/slips.go` when no wager exists on the current slip: `Book` from `User.HomeBook` falling back to `LatestWagerForUser.Book`, `Stake` from `LatestWagerForUser.Stake`, and `Odds` from book-matched combined odds via `db.MatchBookOdds` (falling back to each leg's own price when unquoted).
- Added 1-tap boost preset chips (`0%`, `25%`, `30%`, `50%`) to `slip-wager` in `web/templates/partials.html` with a delegated `[data-boost-preset]` click handler in `web/static/app.js`.
- Updated `setWager` (`PUT /slips/{id}/wagers/me`) in `internal/web/slips.go` to emit `Hx-Trigger: slip-updated` so the export card's placed status refreshes live when saving a wager.
- Expanded `internal/web/wagers_test.go` with `TestMyWagerZeroTypingPrefillAndPlacedRefresh` and assertions for boost preset chips and `Hx-Trigger: slip-updated`.

### Task 9: Docs: update `docs/concepts/slips.md`, `docs/concepts/export.md`, and `docs/reference/routes.md` to match the finalize, reopen, placed, and wager-prefill flow, then run `good-vibes docs lint`.

- Updated `docs/concepts/slips.md` to replace per-member lock-in (`lock_in`, `locked_at`, `ErrLockedIn`) with the slip-level `finalize` / `reopen` / `placed` lifecycle, `StepFinalize`, `slip_changed_after_placed` notifications, and zero-typing `My wager` prefill with boost preset chips and auto-placed tracking.
- Updated `docs/concepts/export.md` to document finalize-time link enrichment, the `Placed N of M` bar with member status pills and the 1-tap `I placed it` / `Placed ✓` toggle (`POST /slips/{id}/placed`), and live refreshes from wager saves.
- Updated `docs/reference/routes.md` to replace `POST /slips/{id}/lock` and `POST /slips/{id}/unlock` with `POST /slips/{id}/finalize`, `POST /slips/{id}/reopen`, and `POST /slips/{id}/placed`, document `PUT /slips/{id}/wagers/me` prefill/auto-placed/`Hx-Trigger: slip-updated` behavior, and remove `ErrLockedIn`.
- Verified with `good-vibes docs lint` (0 errors; exit code 0).

## Deviations

None.

## Open issues

### Task 7

- Zero-typing wager prefill, boost preset chips, and `PUT /slips/{id}/wagers/me` `Hx-Trigger: slip-updated` remain for Task 8; living docs (`docs/concepts/slips.md`, `docs/concepts/export.md`, `docs/reference/routes.md`) remain for Task 9.

### Task 8

- Living docs (`docs/concepts/slips.md`, `docs/concepts/export.md`, `docs/reference/routes.md`) remain for Task 9.

### Task 9

- None.

## Next-phase notes

### Task 7

- Task 8 can now implement zero-typing wager prefill in `wagerView`, add the boost preset chips to `slip-wager` in `web/templates/partials.html` and `web/static/app.js`, and emit `Hx-Trigger: slip-updated` on `PUT /slips/{id}/wagers/me`.

### Task 8

- Task 9 can update the living docs for the finalize/reopen/placed lifecycle, export placed bar, and zero-typing wager prefill.

### Task 9

- Phase 3 is complete.

## Files touched

- `docs/concepts/export.md`
- `docs/concepts/slips.md`
- `docs/reference/routes.md`
- `internal/db/slips.go`
- `internal/db/slips_test.go`
- `internal/slips/events_test.go`
- `internal/slips/next.go`
- `internal/slips/next_test.go`
- `internal/slips/rules.go`
- `internal/slips/rules_test.go`
- `internal/slips/votes_test.go`
- `internal/web/export.go`
- `internal/web/export_test.go`
- `internal/web/home.go`
- `internal/web/home_overview_test.go`
- `internal/web/home_test.go`
- `internal/web/next_test.go`
- `internal/web/pick.go`
- `internal/web/pick_test.go`
- `internal/web/slips.go`
- `internal/web/slips_test.go`
- `internal/web/slips_unit_test.go`
- `internal/web/votes_test.go`
- `internal/web/wagers_test.go`
- `web/static/app.js`
- `web/templates/partials.html`

## Run log

- Mode: 
- Checkpoints: task-7, task-8, task-9
- Verify: verify passed: test 500ms; skipped: generate (no matching files), lint (no matching files), actionlint (no matching files)
- Rounds used: 1 of 2; verify failures: 0
