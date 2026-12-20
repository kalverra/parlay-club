# Phase 1: Phase 1: Pick-Em storage, rules, and auto-grading

## Done

### Task 1: Add migration `internal/db/migrations/0039_pickem.sql` (`pickem_picks` table and…

- Added migration `internal/db/migrations/0040_pickem.sql` creating `pickem_picks` with `UNIQUE (group_id, game_id, user_id)`, `CHECK (result IN ('PENDING', 'WON', 'LOST', 'PUSH'))`, `ON DELETE CASCADE` on `group_id`, and indexes `idx_pickem_picks_group_week` and `idx_pickem_picks_group_result`.
- Added `internal/db/pickem.go` implementing `UpsertPickEmPick`, `DeletePickEmPick`, `PickEmPicksForGroupWeek`, `PickEmPicksForGroupSeason`, `PickEmSeasonsForGroup`, `PendingPickEmOnFinalGames`, and `GradePickEmPicks`.
- Added `internal/db/pickem_test.go` covering upsert/switch/delete, group and user isolation, season queries, pending final games, transactional grading, invalid result rejection, and group cascade delete.
- Updated `internal/db/migrate_test.go` and `internal/db/migrate_internal_test.go` for schema version 40 and `pickem_picks`, and updated `docs/reference/schema.md` (bumping `budget.max_lines` from 640 to 660).

### Task 2: Create `internal/pickem` with pure kickoff-lock checks (`CanEdit`, `ErrPickLocked`) and…

- Added `internal/pickem/pickem.go` with `ErrPickLocked`, `CanEdit(game db.Game, now time.Time) bool`, and `GradePick(pickedTeam string, game db.Game) parlay.Result` using pure, deterministic logic.
- Added table-driven unit tests in `internal/pickem/pickem_test.go` covering scheduled/live/final lock boundaries and win/loss/push/pending grading cases.
- Extended `internal/refresh/grade.go` (`gradeSource.due` and `syncGrade`) to split leg grading (`syncGradeLegs`) and Pick-Em grading (`syncGradePickEm`), auto-grading pending `pickem_picks` on `FINAL` games with zero external HTTP calls and even when `s.slips` is `nil`.
- Added `TestGradeSourcePickEmAutoGradeZeroAPI` in `internal/refresh/grade_test.go` verifying `WON`/`LOST`/`PUSH` grading on `FINAL` games, `PENDING` preservation on `LIVE`/`SCHEDULED` games, zero box-score calls, and idempotent re-runs.

## Deviations

### Task 1

- Used migration `0040_pickem.sql` instead of `0039_pickem.sql` because `0039_eval_game_cache.sql` already exists. Updated the non-TODO migration references in `design.md` to `0040_pickem.sql`.
- Bumped `docs/reference/schema.md` `budget.max_lines` to 660 so `good-vibes docs lint` passes with 0 errors.

### Task 2

- None.

## Open issues

### Task 1

- None.

### Task 2

- None.

## Next-phase notes

### Task 1

- Task 2 can use `store.PendingPickEmOnFinalGames(ctx)` and `store.GradePickEmPicks(ctx, updates)` directly from `internal/refresh/grade.go`.
- `UpsertPickEmPick` takes an explicit `now time.Time` parameter so callers can pass `deps.now()` consistently for sandbox clock support.

### Task 2

- Phase 2 handlers can call `pickem.CanEdit(game, deps.now())` and return HTTP 409 Conflict with `pickem.ErrPickLocked` when false.
- `syncGrade` now runs both leg grading and Pick-Em grading independently and records `GradeSource` once if either changed, returning joined errors via `errors.Join`.

## Files touched

- `docs/reference/schema.md`
- `internal/db/migrate_internal_test.go`
- `internal/db/migrate_test.go`
- `internal/db/migrations/0040_pickem.sql`
- `internal/db/pickem.go`
- `internal/db/pickem_test.go`
- `internal/pickem/pickem.go`
- `internal/pickem/pickem_test.go`
- `internal/refresh/grade.go`
- `internal/refresh/grade_test.go`

## Run log

- Mode: 
- Checkpoints: task-1, task-2
- Verify: verify passed: generate 400ms, mod 0s, lint changed: internal/pickem/pickem_test.go, internal/refresh/grade_test.go, test 2.9s, betterleaks 0s; skipped: gv-fix (no matching files), actionlint (no matching files), shellcheck (no matching files), hadolint (no matching files), weekly-stats-test (no matching files)
- Rounds used: 1 of 3; verify failures: 0
