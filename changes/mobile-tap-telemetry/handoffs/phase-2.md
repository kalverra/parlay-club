# Phase 2: Phase 2: Instrument group-list and group-overview server phases

## Done

### Task 3: Add nonoverlapping database timing to `home` and `groupWeek`, switch `renderHome` and…

- Added narrow `AddDBTiming` spans around the store reads and `EnsureWeekSlips` calls in `home`, `latestWeek`,
  `groupWeekSummary`, `groupWeek`, and `overviewRecordSeason`, leaving auth, authorization lookups, redirects, next-step
  calculation, and overview construction outside them.
- `renderHome` now uses `renderPartialCtx`/`renderPageCtx` with the request context, and `groupWeek` renders through
  `renderPageCtx`, so both routes record `render_ms`.
- Added `TestGroupRoutesRecordPhaseTimings` in `internal/web/home_test.go`, covering full-page `/`, HTMX `/`, and
  `/groups/{id}/week` with nonzero database and render assertions plus an upper bound against total request time.
- Existing HTML, redirect, and active-group tests pass unchanged.

## Deviations

### Task 3

- None. `IsMember` and `GroupByID` stay untimed because the design keeps authorization outside the database spans.

## Open issues

### Task 3

- None for Phase 3. Production smoke verification for browser telemetry remains a later-phase requirement.

## Next-phase notes

### Task 3

- Phase 3 can rely on `/` and `/groups/{id}/week` reporting both phases; no other route changed.

## Files touched

- `internal/web/home.go`
- `internal/web/home_test.go`

## Run log

- Mode: 
- Checkpoints: task-3
- Verify: verify passed: gv-fix 200ms, generate 700ms, format reused, lint reused, test reused; skipped: actionlint (no matching files), shellcheck (no matching files), hadolint (no matching files), weekly-stats-test (no matching files)
- Rounds used: 1 of 3; verify failures: 0
