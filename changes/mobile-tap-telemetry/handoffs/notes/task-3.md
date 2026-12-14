# Task 3 note: Group-route phase timings

## Done

- Added narrow `AddDBTiming` spans around the store reads and `EnsureWeekSlips` calls in `home`, `latestWeek`,
  `groupWeekSummary`, `groupWeek`, and `overviewRecordSeason`, leaving auth, authorization lookups, redirects, next-step
  calculation, and overview construction outside them.
- `renderHome` now uses `renderPartialCtx`/`renderPageCtx` with the request context, and `groupWeek` renders through
  `renderPageCtx`, so both routes record `render_ms`.
- Added `TestGroupRoutesRecordPhaseTimings` in `internal/web/home_test.go`, covering full-page `/`, HTMX `/`, and
  `/groups/{id}/week` with nonzero database and render assertions plus an upper bound against total request time.
- Existing HTML, redirect, and active-group tests pass unchanged.

## Deviations

- None. `IsMember` and `GroupByID` stay untimed because the design keeps authorization outside the database spans.

## Open issues

- None for Phase 3. Production smoke verification for browser telemetry remains a later-phase requirement.

## Next-phase notes

- Phase 3 can rely on `/` and `/groups/{id}/week` reporting both phases; no other route changed.

## Commit

feat(web): time home and group week database phases

The group list and overview now report database and render time alongside the
other instrumented routes, so production latency data covers the two landing
screens people tap most.
