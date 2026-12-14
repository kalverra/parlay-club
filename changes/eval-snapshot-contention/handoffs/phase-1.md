# Phase 1: Phase 1: Scope eval watermark to player-alias changes

## Done

### Task 1: Update `Store.EvalWatermark` in `internal/db/eval_snapshots.go` to fingerprint…

- Updated `Store.EvalWatermark` in `internal/db/eval_snapshots.go` to fingerprint `nflverse_player_aliases` using `COUNT(*)` and `COALESCE(MAX(espn_id || ':' || norm_name), '')` in place of `sync_state` `fetched_at`, formatting the watermark as `final=%d:%s|aliases=%d:%s|espn=%d`.
- Updated `TestEvalWatermarkChangesOnSettledInputs` in `internal/db/eval_snapshots_test.go` to verify that repeated `nflverse:season:*` `RecordSync` calls leave the watermark unchanged while new `UpsertNFLversePlayerAliases` rows advance it and duplicate alias upserts do not.
- Updated `TestKickRefreshesEvalSnapshotOnFinalGameAndNFLverseUpdate` in `internal/refresh/eval_snapshot_test.go` so an unchanged nflverse sync preserves the cached snapshot and a subsequent sync adding a player alias advances the watermark and rebuilds.

## Deviations

### Task 1

- Also updated `internal/refresh/eval_snapshot_test.go` (`TestKickRefreshesEvalSnapshotOnFinalGameAndNFLverseUpdate`), which was not listed in Phase 1, because it previously asserted that any `nflverse:season:*` sync with empty players invalidated the eval watermark.

## Open issues

None.

## Next-phase notes

### Task 1

- Phase 2 can rely on `EvalWatermark` staying stable across no-op nflverse syncs and changing only on final games, replaced final summaries, or new player aliases.

## Files touched

- `internal/db/eval_snapshots.go`
- `internal/db/eval_snapshots_test.go`
- `internal/refresh/eval_snapshot_test.go`

## Run log

- Mode: 
- Checkpoints: task-1
- Verify: verify passed: gv-fix 200ms, generate 700ms, format 5.3s, lint reused, changed: internal/db/eval_snapshots_test.go, test reused; skipped: actionlint (no matching files), shellcheck (no matching files), hadolint (no matching files), weekly-stats-test (no matching files)
- Rounds used: 1 of 3; verify failures: 0
