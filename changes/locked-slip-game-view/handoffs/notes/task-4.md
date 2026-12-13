# Task 4

## Done

- Added `syncUnplacedLegLines` and `replaceSelectionLine` in `internal/refresh/leg_lines.go` to persist pre-kickoff consensus or single-book line moves into `legs` when `Placed == 0`, clearing `original_line` back to `NULL` if a line reverts to its original value.
- Wired `syncUnplacedLegLines` after odds upserts and before `publishWeek` in `internal/refresh/sources.go` (`commitWeekLinesEnrich`, `publishOdds`) and `internal/refresh/research.go` (`writeOddsProps`).
- Added unit and integration tests in `internal/refresh/leg_lines_test.go` covering token-safe selection replacement, consensus moves and reverts, single-book prop moves, split-book non-mutation, placement and kickoff freezes, and auto-grading against the updated line.

## Deviations

- Passed a `SlipLocked` copy to `export.Plan` inside `syncSlipLegLines` because `export.Plan` returns an empty plan for `SlipOpen` slips, allowing non-graded open unplaced slips to sync alongside locked ones.

## Open issues

- None.

## Next-phase notes

- Phase 3 can now read `Leg.OriginalLine` in `internal/web/slips.go` and `internal/web/export.go` to render directional drift indicators for persisted moves alongside live split-book or post-placement drift.

## Commit

feat(refresh): sync unplaced leg lines on odds updates

Persist pre-kickoff DraftKings/FanDuel consensus and single-book line moves to SQLite before any member marks a slip placed so Live tracking and auto-grading evaluate the line the group actually places. Freeze DB rows on split-book disagreements, after placement, and at kickoff.
