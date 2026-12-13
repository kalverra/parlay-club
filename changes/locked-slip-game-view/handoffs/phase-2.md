# Phase 2: Phase 2: Persist unplaced book line moves (`original_line` and sync)

## Done

### Task 3: Add migration `internal/db/migrations/0035_leg_original_line.sql`…

- Added `internal/db/migrations/0035_leg_original_line.sql` adding nullable `original_line REAL` to `legs`.
- Wired `OriginalLine *float64` into `db.Leg`, `legColumns`, `CreateLeg`, `scanLeg`, and `PendingLegsOnFinalGames`, and added `Store.SyncLegLine` in `internal/db/legs.go`.
- Added `TestSyncLegLine` and `OriginalLine` coverage in `internal/db/legs_test.go`, and bumped the expected schema version to `35` in `internal/db/migrate_test.go` and `internal/db/migrate_internal_test.go`.
- Documented `0035_leg_original_line.sql` and `legs.original_line` in `docs/reference/schema.md`.

### Task 4: Add `syncUnplacedLegLines` (and token-safe selection line replacement) in…

- Added `syncUnplacedLegLines` and `replaceSelectionLine` in `internal/refresh/leg_lines.go` to persist pre-kickoff consensus or single-book line moves into `legs` when `Placed == 0`, clearing `original_line` back to `NULL` if a line reverts to its original value.
- Wired `syncUnplacedLegLines` after odds upserts and before `publishWeek` in `internal/refresh/sources.go` (`commitWeekLinesEnrich`, `publishOdds`) and `internal/refresh/research.go` (`writeOddsProps`).
- Added unit and integration tests in `internal/refresh/leg_lines_test.go` covering token-safe selection replacement, consensus moves and reverts, single-book prop moves, split-book non-mutation, placement and kickoff freezes, and auto-grading against the updated line.

## Deviations

### Task 3

- Also updated `PendingLegsOnFinalGames` in `internal/db/legs.go` (which selects leg columns explicitly rather than using `legColumns`) so `PendingFinalLeg.Leg.OriginalLine` is populated consistently.
- Bumped `latestSchemaVersion` and `userVersionOf` expectations from `34` to `35` in `internal/db/migrate_test.go` and `internal/db/migrate_internal_test.go` for the new migration.

### Task 4

- Passed a `SlipLocked` copy to `export.Plan` inside `syncSlipLegLines` because `export.Plan` returns an empty plan for `SlipOpen` slips, allowing non-graded open unplaced slips to sync alongside locked ones.

## Open issues

### Task 3

- None.

### Task 4

- None.

## Next-phase notes

### Task 3

- Phase 2 Task 4 can now call `Store.SyncLegLine` from `internal/refresh/leg_lines.go` to persist unplaced consensus or single-book line moves and clear `original_line` back to `NULL` when a line returns to its original value.

### Task 4

- Phase 3 can now read `Leg.OriginalLine` in `internal/web/slips.go` and `internal/web/export.go` to render directional drift indicators for persisted moves alongside live split-book or post-placement drift.

## Files touched

- `docs/reference/schema.md`
- `internal/db/legs.go`
- `internal/db/legs_test.go`
- `internal/db/migrate_internal_test.go`
- `internal/db/migrate_test.go`
- `internal/db/migrations/0035_leg_original_line.sql`
- `internal/refresh/leg_lines.go`
- `internal/refresh/leg_lines_test.go`
- `internal/refresh/research.go`
- `internal/refresh/sources.go`

## Run log

- Mode: 
- Checkpoints: task-3, task-4
- Verify: verify passed: generate 500ms, format reused, lint reused, test reused; skipped: gv-fix (no matching files), actionlint (no matching files), shellcheck (no matching files), hadolint (no matching files), weekly-stats-test (no matching files)
- Rounds used: 1 of 3; verify failures: 0
