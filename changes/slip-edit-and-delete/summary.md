---
slug: slip-edit-and-delete
run: 20261210-215524-slip-edit-and-delete
outcome: done
generated: 2026-12-10T23:58:11Z
---

# Run summary: slip-edit-and-delete

## Outcome

- Status: done
- Branch: slip-edit-and-delete
- Close-out: written
- Close: pending
- Final verdict: agy@gemini-4-neon-medium approved (issues: 0)
- Final verdict: docs:agy@gemini-4-neon-medium approved (issues: 0)

## Totals

- Tasks: 4 of 4
- Phases: 2
- Checkpoints: 5
- Duration: 25m50s
- Cost: $—
- Fresh input tokens: 1204912
- Cache read tokens: 17328389
- Cache write tokens: 0
- Output tokens: 155852

| Model | Tokens | Cost |
| --- | ---: | ---: |
| gemini-4-hydrogen-medium | 11658328 | $— |
| gemini-4-neon-medium | 7030825 | $— |

## Where the time went

| Bucket | Time | Share |
| --- | ---: | ---: |
| Worker (split unknown) | 20m51s | 81% |
| Gate checks | 5s | 0% |
| Review | 3m9s | 12% |
| Other | 1m45s | 7% |

## Phases

### Phase 1: Storage cascades, recurring-week skips, and service rules

Tasks:

- [x] Add migration `0032_schedule_skips.sql` and `internal/db` methods (`UpdateSlipName`, `UpdateSlipScope`, `DeleteSlip` with `push_log` cleanup and recurring-week skip recording, `SkippedScheduleIDsForWeek`, and `ErrSlipNameTaken` mapping in `UpdateSlip`), and update `slips.EnsureWeekSlips` to honor skipped weeks, with DB and `EnsureWeekSlips` tests covering cascades and same-week vs. next-week generation.
- [x] Add `EvaluateManageImpact` and `slips.Service` methods (`RenameSlip`, `UpdateSlipSettings`, `DeleteSlip` with server-side `TierHigh` name verification and `onGradeChange` invalidation on graded deletes) in `internal/slips`, with unit and integration tests covering all friction tiers, stale-tier races, and leg/member/scope safety invariants.

Phase totals: 2 checkpoints, 10m38s, $—, 4163859 input / 51948 output / 3899544 cache read / 0 cache write tokens

Checkpoints: task-1, task-2 Review fixes: 0 Integration checks: 0

#### Done

### Task 1: Add migration `0032_schedule_skips.sql` and `internal/db` methods (`UpdateSlipName`…

- Added migration `internal/db/migrations/0032_schedule_skips.sql` creating `group_slip_schedule_skips` with cascading foreign keys on `group_slip_schedules` and `weeks`, plus `idx_schedule_skips_week_id`.
- Added `Store.SkippedScheduleIDsForWeek` in `internal/db/schedules.go` and `Store.UpdateSlipName`, `Store.UpdateSlipScope`, `Store.DeleteSlip` (with `push_log` cleanup and recurring-week skip recording), plus `ErrSlipNameTaken` mapping in `Store.UpdateSlip` in `internal/db/slips.go`.
- Updated `slips.Store` and `slips.EnsureWeekSlips` in `internal/slips/slips.go` to filter out schedules skipped for the target week.
- Added DB tests in `internal/db/slips_test.go`, updated schema version/table expectations in `internal/db/migrate_test.go` and `internal/db/migrate_internal_test.go`, and added unit and integration tests in `internal/slips/slips_test.go`.

### Task 2: Add `EvaluateManageImpact` and `slips.Service` methods (`RenameSlip`…

- Added `ErrScopeDropsLegs` and `ErrDeleteConfirmMismatch` in `internal/slips/rules.go`.
- Added `ImpactTier` (`TierLow`, `TierHigh`), `SlipImpact`, `UpdateSettingsInput`, `DeleteSlipInput`, and `EvaluateManageImpact` in `internal/slips/manage.go`.
- Implemented `Service.RenameSlip`, `Service.UpdateSlipSettings`, and `Service.DeleteSlip` (with transactional `EvaluateManageImpact` re-check, `TierHigh` case-insensitive trimmed name confirmation, `slip:{id}` publish, and `onGradeChange` invalidation on graded deletes) in `internal/slips/manage.go`.
- Added unit and integration tests in `internal/slips/manage_test.go` covering all impact tiers, rename across statuses, atomic settings updates with leg/member/scope safety invariants, stale-tier races, and graded delete invalidation.

### Phase 2: Manage slip UI, routes, and docs

Tasks:

- [x] Add the secondary Manage slip link to `web/templates/slip.html`, mount `GET /slips/{id}/manage`, `POST /slips/{id}/rename`, and `POST /slips/{id}/settings` in `internal/web`, and build the rename and settings sections of `web/templates/slip_manage.html` (including locked member/game badges, recurring-group warning acknowledgment, and reminder sync on scope changes), with handler and template tests.
- [x] Add `POST /slips/{id}/delete` and the risk-tiered delete section in `web/templates/slip_manage.html` (1-step confirm for unused closed and throwaway open slips; Danger zone blast-radius list + typed slip-name unlock for recurring group, shared-active, locked, live, and settled slips; post-delete redirect to `/groups/{groupID}/week`), with handler/template tests and doc updates to `docs/concepts/slips.md` and `docs/reference/schema.md`.

Phase totals: 3 checkpoints, 14m15s, $—, 14132378 input / 99434 output / 13235738 cache read / 0 cache write tokens

Checkpoints: task-3, task-4, final Review fixes: 0 Integration checks: 0

#### Done

### Task 3: Add the secondary Manage slip link to `web/templates/slip.html`, mount…

The worker wrote no notes.

### Task 4: Add `POST /slips/{id}/delete` and the risk-tiered delete section in…

- Mounted `POST /slips/{id}/delete` in `internal/web/slips.go` and implemented `deleteSlip` in `internal/web/manage.go` with server-side `DeleteSlip` verification, HTTP 422 re-rendering on `ErrDeleteConfirmMismatch`, and redirect to `/groups/{groupID}/week` (`HX-Redirect` for HTMX, `303 See Other` otherwise).
- Added the risk-tiered delete section to `web/templates/slip_manage.html` and progressive-enhancement name-matching unlock in `web/static/app.js` (1-step `confirm(...)` card for `TierLow` unused closed and throwaway open one-off slips; Danger zone with concrete blast-radius bullets and typed slip-name confirmation for `TierHigh` slips).
- Added handler and template tests in `internal/web/manage_test.go` covering `TierLow` and `TierHigh` rendering, non-member 404s, HTMX/standard redirects, stale-tier races, deleted `/slips/{id}` and `/s/{token}` 404s, and recurring-week skip persistence.
- Updated `docs/concepts/slips.md` (manage/delete rules, error table, budget) and `docs/reference/schema.md` (`0032_schedule_skips.sql`, version 32, `group_slip_schedule_skips`).

## Final gate

- Rounds used: 0; verify failures: 0
- Final verify: passed
- Open issues: none

## Ship

- Sync: none
- Recipe: ask
