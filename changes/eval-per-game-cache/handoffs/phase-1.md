# Phase 1: Phase 1: Add `eval_game_cache` table, DB helpers, and sandbox reset

## Done

### Task 1: Add migration `internal/db/migrations/0039_eval_game_cache.sql` creating…

- Added migration `internal/db/migrations/0039_eval_game_cache.sql` creating `eval_game_cache`.
- Added `EvalGameCacheRow`, `EvalGameInputState`, `EvalGameCacheEntries`, `UpsertEvalGameCache`, and `EvalGameInputs` in `internal/db/eval_game_cache.go` with unit tests in `internal/db/eval_game_cache_test.go`.
- Updated `internal/db/migrate_test.go` (`latestSchemaVersion = 39` and `"eval_game_cache"` table) and `internal/db/migrate_internal_test.go` (expected version `39` in `TestMigration0002PreservesData`).
- Added `"DELETE FROM eval_game_cache"` to `internal/sandbox/reset.go` and verified deletion in `internal/sandbox/reset_test.go`.
- Documented migration `0039_eval_game_cache.sql`, the `eval_game_cache` table row, and DDL in `docs/reference/schema.md` (`good-vibes docs lint` passed with 0 errors).

## Deviations

### Task 1

Also bumped the hardcoded schema version assertion from `38` to `39` in `internal/db/migrate_internal_test.go`, which was not named in the task text.

## Open issues

None.

## Next-phase notes

### Task 1

`EvalGameInputs` returns `AliasFingerprint` formatted as `fmt.Sprintf("%d:%s", count, maxKey)` (matching `EvalWatermark`) even when there are no final games, and always returns a non-nil `SummaryIDByGame` map containing only final games with archived `espn:summary:*` rows.

## Files touched

- `docs/reference/schema.md`
- `internal/db/eval_game_cache.go`
- `internal/db/eval_game_cache_test.go`
- `internal/db/migrate_internal_test.go`
- `internal/db/migrate_test.go`
- `internal/db/migrations/0039_eval_game_cache.sql`
- `internal/sandbox/reset.go`
- `internal/sandbox/reset_test.go`

## Run log

- Mode: 
- Checkpoints: task-1
- Verify: verify passed: gv-fix 200ms, generate 900ms, mod 0s, lint 14.7s, test 4.4s, betterleaks 100ms; skipped: actionlint (no matching files), shellcheck (no matching files), hadolint (no matching files), weekly-stats-test (no matching files)
- Rounds used: 1 of 3; verify failures: 0
