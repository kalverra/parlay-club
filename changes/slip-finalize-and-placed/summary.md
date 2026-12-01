---
slug: slip-finalize-and-placed
run: 20261201-220456-slip-finalize-and-placed
outcome: done
generated: 2026-12-01T22:57:36Z
---

# Run summary: slip-finalize-and-placed

## Outcome

- Status: done
- Branch: slip-finalize-and-placed
- Close-out: written
- Close: pending
- Final verdict: agy@gemini-4-neon-medium approved (issues: 0)

## Totals

- Tasks: 9 of 9
- Phases: 3
- Checkpoints: 10
- Duration: 39m16s
- Cost: $—
- Fresh input tokens: 3138356
- Cache read tokens: 67849915
- Cache write tokens: 0
- Output tokens: 492407

| Model | Tokens | Cost |
| --- | ---: | ---: |
| gemini-4-hydrogen-medium | 57340117 | $— |
| gemini-4-neon-medium | 14140561 | $— |

## Phases

### Phase 1: Core finalize, reopen, and placed state

Tasks:

- [x] Add migration `0026_slip_placed.sql` adding `slip_members.placed_at`, replace `LockedAt` with `PlacedAt` on `db.SlipMember`, replace `SetSlipMemberLock` with `SetSlipMemberPlaced` and `ClearSlipPlaced`, and add `LatestWagerForUser` in `internal/db` with migration and store tests.
- [x] Replace `StepLockIn` with `StepFinalize` in `internal/slips/next.go`, replace `LockIn`/`Unlock` with `Finalize`/`Reopen`, add `SetPlaced`, auto-mark `placed_at` on `SetWager` for non-open slips, clear `placed_at` and raise `EventSlipChangedAfterPlaced` on leg changes after placed, remove `EventMemberLocked`, and update `cmd/server/sandbox.go` and `internal/slips` tests.
- [x] Docs: update `docs/reference/schema.md` for `slip_members.placed_at`.

Phase totals: 3 checkpoints, 9m5s, $—, 7333651 input / 82785 output / 6630075 cache read / 0 cache write tokens

Checkpoints: task-1, task-2, task-3 Review fixes: 0 Integration checks: 0

#### Done

### Task 1: Add migration `0026_slip_placed.sql` adding `slip_members.placed_at`, replace `LockedAt` with `PlacedAt` on `db.SlipMember`, replace `SetSlipMemberLock` with `SetSlipMemberPlaced` and `ClearSlipPlaced`, and add `LatestWagerForUser` in `internal/db` with migration and store tests.

- Added `internal/db/migrations/0026_slip_placed.sql` adding `slip_members.placed_at TEXT` and bumped schema version checks in `internal/db/migrate_test.go` and `internal/db/migrate_internal_test.go` to `26`.
- Added `PlacedAt *time.Time` to `db.SlipMember` and updated `Store.SlipMembers` to scan `m.placed_at`.
- Added `Store.SetSlipMemberPlaced` and `Store.ClearSlipPlaced` in `internal/db/slips.go`, sharing a `setSlipMemberTimestamp` helper with `SetSlipMemberLock`.
- Added `Store.LatestWagerForUser` in `internal/db/wagers.go`.
- Added `TestMigration0026SlipPlaced`, `TestSlipMembersReadsPlacedTimes`, `TestClearSlipPlaced`, and `TestLatestWagerForUser`.

### Task 2: Replace `StepLockIn` with `StepFinalize` in `internal/slips/next.go`, replace `LockIn`/`Unlock` with `Finalize`/`Reopen`, add `SetPlaced`, auto-mark `placed_at` on `SetWager` for non-open slips, clear `placed_at` and raise `EventSlipChangedAfterPlaced` on leg changes after placed, remove `EventMemberLocked`, and update `cmd/server/sandbox.go` and `internal/slips` tests.

- Added `StepFinalize` (`"finalize"`, label `"Ready to finalize"`) in `internal/slips/next.go` and updated `NextStep` to check `slip.Status == db.SlipLocked` before `member.LockedAt` so finalized slips transition directly to `StepExport` or `StepLive`.
- Added `Finalize`, `Reopen`, `SetPlaced`, and `EventSlipChangedAfterPlaced` in `internal/slips/rules.go`, and updated `AddLeg`, `AddLegs`, `UpdateLeg` (on canonical pick changes), and `DeleteLeg` to reject `SlipLocked` slips, clear `placed_at`, and emit `EventSlipChangedAfterPlaced` to other placed members.
- Updated `Service.SetWager` in `internal/slips/wagers.go` to auto-mark `placed_at` when a slip member logs a wager on a non-`OPEN` slip while leaving `DeleteWager` untouched.
- Updated `cmd/server/sandbox.go` to finalize shared slips via `Service.Finalize` before running the refresher and updated `cmd/server/sandbox_test.go` to check slip status.
- Added unit tests in `internal/slips/next_test.go`, `internal/slips/rules_test.go`, `internal/slips/events_test.go`, and `internal/slips/wagers_test.go`.

### Task 3: Docs: update `docs/reference/schema.md` for `slip_members.placed_at`.

- Updated `docs/reference/schema.md` to document `0026_slip_placed.sql` adding nullable `placed_at TEXT` to `slip_members` and leaving `locked_at` as an unused legacy column.
- Bumped the documented fresh-database `PRAGMA user_version` to `26` and next-migration placeholder to `0027_name.sql`.
- Updated the `slip_members` table summary, DDL block, and `Conventions` section to describe `placed_at` placement tracking and clearing on reopened leg mutations.

### Phase 2: Push notifications, kickoff reminders, and architecture

Tasks:

- [x] Update `internal/push/notify.go` to remove `EventMemberLocked`, include the actor in `EventSlipLocked`, and send `EventSlipChangedAfterPlaced` to affected placed members, with unit tests in `internal/push/notify_test.go`.
- [x] Narrow `internal/reminders/reminders.go` (`Due` and message formatting) to `StepPick` only so members with all legs in stop receiving kickoff reminders, and update `internal/reminders/reminders_test.go`.
- [x] Docs: amend `ARCHITECTURE.md` ("Outbound push and timed reminders") to remove `member_locked` and document `slip_changed_after_placed`, and update `docs/concepts/notifications.md`.

Phase totals: 3 checkpoints, 5m26s, $—, 2621706 input / 27918 output / 2343290 cache read / 0 cache write tokens

Checkpoints: task-4, task-5, task-6 Review fixes: 0 Integration checks: 0

#### Done

### Task 4: Update `internal/push/notify.go` to remove `EventMemberLocked`, include the actor in `EventSlipLocked`, and send `EventSlipChangedAfterPlaced` to affected placed members, with unit tests in `internal/push/notify_test.go`.

- Removed `EventMemberLocked` handling, `notifyMemberLocked`, and `memberLockedMessage` from `internal/push/notify.go` (and their tests from `internal/push/notify_internal_test.go` and `internal/push/notify_test.go`).
- Updated `notifySlipLocked` and `slipLockedMessage` to load the actor and send `"{actor} finalized the slip. Time to place it."`.
- Added `notifySlipChangedAfterPlaced` and `slipChangedAfterPlacedMessage` for `EventSlipChangedAfterPlaced`, sending `"{actor} changed a pick after you placed it. Check the slip."` with tag `slip-{id}-changed` to active `RecipientIDs` excluding `ActorID`.
- Extracted `loadSlipAndActor` in `internal/push/notify.go` and added unit tests in `internal/push/notify_internal_test.go` and `internal/push/notify_test.go`.

### Task 5: Narrow `internal/reminders/reminders.go` (`Due` and message formatting) to `StepPick` only so members with all legs in stop receiving kickoff reminders, and update `internal/reminders/reminders_test.go`.

- Narrowed `due` in `internal/reminders/reminders.go` to `slips.StepPick` only, dropping `slips.StepLockIn` so members with all legs in no longer receive kickoff reminders.
- Simplified `reminderMessage` in `internal/reminders/reminders.go` to format only the `StepPick` body (`"Kickoff in {n} {unit}. You still need {need} {legs}."`) and updated `Due`'s doc comment.
- Updated `internal/reminders/reminders_test.go` to remove `LockedAt`, `SetSlipMemberLock`, and `StepLockIn` expectations, verifying that members with all legs in (`StepWaiting` or `StepFinalize`) and locked slips are skipped.
- Updated `TestSandboxSendRemindersNow` in `cmd/server/sandbox_test.go` to remove one of Ada's seeded legs so the morning sandbox slip has a `StepPick` member due for a reminder.

### Task 6: Docs: amend `ARCHITECTURE.md` ("Outbound push and timed reminders") to remove `member_locked` and document `slip_changed_after_placed`, and update `docs/concepts/notifications.md`.

- Amended `ARCHITECTURE.md` ("Outbound push and timed reminders") to replace `member_locked` with `slip_changed_after_placed` in the slip events list.
- Updated `docs/concepts/notifications.md` ("Slip events" and "Tests") to remove `member_locked`, update `slip_locked` copy to `"{name} finalized the slip. Time to place it."`, and document `slip_changed_after_placed` (`slip-{id}-changed` tag, affected placed recipients, and no-op rules).
- Updated `docs/concepts/notifications.md` ("Reminders") to narrow kickoff reminders to `StepPick` only, removing `lock_in` from the state diagram, firing rules, body table, and edge cases.
- Verified with `good-vibes docs lint` (0 errors, 0 warnings on the edited files).

### Phase 3: Hub, export placed bar, pick board, and zero-typing wager prefill

Tasks:

- [x] Replace `/slips/{id}/lock` and `/slips/{id}/unlock` with `POST /slips/{id}/finalize`, `POST /slips/{id}/reopen`, and `POST /slips/{id}/placed` in `internal/web`, update hub/board/tray/home handlers and templates (`StepFinalize`, reopen confirm when `PlacedCount > 0`, member `Placed` pills, and the export card's `Placed N of M` bar + 1-tap "I placed it" toggle) with handler and export tests.
- [x] Prefill `wagerView` from `LatestWagerForUser` (stake/fallback book), `User.HomeBook`, and book-matched combined odds, add 1-tap boost preset chips (`0%`, `25%`, `30%`, `50%`) to `slip-wager` with a minimal handler in `web/static/app.js`, trigger `slip-updated` on wager save so placed status refreshes live, and add tests in `internal/web/wagers_test.go`.
- [x] Docs: update `docs/concepts/slips.md`, `docs/concepts/export.md`, and `docs/reference/routes.md` to match the finalize, reopen, placed, and wager-prefill flow, then run `good-vibes docs lint`.

Phase totals: 4 checkpoints, 24m3s, $—, 57615516 input / 367558 output / 55666724 cache read / 0 cache write tokens

Checkpoints: task-7, task-8, task-9, final Review fixes: 0 Integration checks: 0

#### Done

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

## Final gate

- Rounds used: 1; verify failures: 0
- Final verify: passed
- Open issues: none

## Ship

- Sync: none
- Recipe: ask
