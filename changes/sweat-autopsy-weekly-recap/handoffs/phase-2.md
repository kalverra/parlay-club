# Phase 2: Phase 2: Cross-mode Weekly Club Recap service, superlatives, and route

## Done

### Task 3: Add `LiveProbSnapshotsForSlips` in `internal/db/live_prob_snapshots.go` and…

- Added `Store.LiveProbSnapshotsForSlips` in `internal/db/live_prob_snapshots.go` using a parameterized `IN (...)` query ordered by `(slip_id ASC, recorded_at ASC, id ASC)`, returning an empty non-nil map for empty/nil input.
- Extracted `scanLiveProbSnapshot` so `LiveProbSnapshotsForSlip` and `LiveProbSnapshotsForSlips` share the same row-scanning logic.
- Added `Store.SettledWeeksForGroup` in `internal/db/record.go` returning weeks (newest first) that have at least one `GRADED` slip (Co-Op or Versus) or at least one decided `pickem_picks` row (`WON`, `LOST`, or `PUSH`) for `groupID`.
- Added SQLite tests in `internal/db/live_prob_snapshots_test.go` and `internal/db/record_test.go` covering empty-slice safety, per-slip chronological ordering, cross-mode/Pick-Em coverage, deduplication, and strict group scoping.

### Task 4: Implement pure `record.BuildWeeklyRecap` (Co-Op, Versus, and Pick-Em rollups plus…

- Added pure `record.BuildWeeklyRecap` in `internal/record/recap.go` with Co-Op, Versus, and Pick-Em rollups plus the five deterministic Weekly Superlatives (`Weekly MVP`, `Cardiologist's Nightmare`, `Brutal Beat`, `Terrorist of the Week`, and `House Slayer`).
- Added `Service.LoadWeeklyRecap` in `internal/record/service.go` using `SettledWeeksForGroup`, `SlipsWithLegsForWeek`, `LiveProbSnapshotsForSlips`, `PickEmPicksForGroupWeek`, season user loaders, and cached replay grades with zero metered syncs.
- Kept Co-Op/Versus award boundaries explicit: `Terrorist of the Week`, `Cardiologist's Nightmare`, and `Brutal Beat` inspect Co-Op slips only; `House Slayer` inspects winning Versus tickets only; `Weekly MVP` spans decided Co-Op + Versus legs with exact integer Hit% cross-multiplication and the `+120` fallback.
- Added unit tests in `internal/record/recap_test.go` and service integration tests in `internal/record/service_test.go` covering all modes, award thresholds, ties, missing snapshots, empty modes, departed member names, and cross-group week isolation.

### Task 5: Mount authenticated `GET /recap` (`?week=`) in `internal/web/recap.go` and…

- Mounted authenticated `GET /recap` (`?week=`) in `internal/web/recap.go` (registered in `internal/web/slips.go`, `internal/web/render.go`, and `internal/web/render_test.go`) backed by `record.Service.LoadWeeklyRecap`.
- Added phone-first `web/templates/recap.html` rendering week switcher, Co-Op/Versus/Pick-Em score strips, Weekly Superlatives cards, settled Co-Op slips with inline Sweat Autopsy, and Versus match rows without personal dollar wagers or admin controls.
- Added slim `"Week N Recap →"` entry links (`data-recap-link`) on `/groups/{id}/week` (`internal/web/home.go`, `web/templates/week.html`) and `/record` (`internal/web/record.go`, `web/templates/record.html`) whenever settled weeks exist.
- Added `internal/web/recap_test.go` covering empty state, invalid `?week=`, no active group, cross-mode rendering, superlatives, omission of personal wagers, week switching, 404 group isolation, entry link visibility, and zero metered refresh calls.
- Documented Weekly Club Recap in `GLOSSARY.md`, `docs/concepts/record-book.md` (trimmed to stay within the 250-line concept doc budget), and `docs/reference/routes.md`.

## Deviations

None.

## Open issues

None.

## Next-phase notes

### Task 3

Task 4 can call `store.LiveProbSnapshotsForSlips(ctx, slipIDs)` and `store.SettledWeeksForGroup(ctx, groupID)` directly from `internal/record/service.go` when implementing `Service.LoadWeeklyRecap`.

### Task 4

Task 5 can call `record.Service.LoadWeeklyRecap(ctx, groupID, requestedWeekID)` from `internal/web/recap.go`. When `requestedWeekID > 0` does not belong to the group's `SettledWeeks`, the method returns a zero `Week.ID` with `SettledWeeks` populated so the handler can return 404 or an empty state cleanly.

### Task 5

- Phase 3 can wrap the recap body in `web/templates/recap.html` with `#recap-share-card` and add the **Share Recap** button using the generalized `[data-share-card-image]` handler in `web/static/app.js`.
- `recap.html` already omits all personal dollar wagers and admin controls, so wrapping it for share-card capture preserves privacy by construction.

## Files touched

- `GLOSSARY.md`
- `docs/concepts/record-book.md`
- `docs/reference/routes.md`
- `internal/db/live_prob_snapshots.go`
- `internal/db/live_prob_snapshots_test.go`
- `internal/db/record.go`
- `internal/db/record_test.go`
- `internal/record/recap.go`
- `internal/record/recap_test.go`
- `internal/record/service.go`
- `internal/record/service_test.go`
- `internal/web/home.go`
- `internal/web/recap.go`
- `internal/web/recap_test.go`
- `internal/web/record.go`
- `internal/web/render.go`
- `internal/web/render_test.go`
- `internal/web/slips.go`
- `web/templates/recap.html`
- `web/templates/record.html`
- `web/templates/week.html`

## Run log

- Mode: 
- Checkpoints: task-3, task-4, task-5
- Verify: verify passed: gv-fix reused, changed: docs/concepts/record-book.md, generate 500ms, mod 0s, lint 3.5s, test reused, betterleaks 0s; skipped: actionlint (no matching files), shellcheck (no matching files), hadolint (no matching files), weekly-stats-test (no matching files)
- Rounds used: 1 of 3; verify failures: 2
