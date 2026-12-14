# Task 1 Notes

## Done

- Updated `Store.EvalWatermark` in `internal/db/eval_snapshots.go` to fingerprint `nflverse_player_aliases` using `COUNT(*)` and `COALESCE(MAX(espn_id || ':' || norm_name), '')` in place of `sync_state` `fetched_at`, formatting the watermark as `final=%d:%s|aliases=%d:%s|espn=%d`.
- Updated `TestEvalWatermarkChangesOnSettledInputs` in `internal/db/eval_snapshots_test.go` to verify that repeated `nflverse:season:*` `RecordSync` calls leave the watermark unchanged while new `UpsertNFLversePlayerAliases` rows advance it and duplicate alias upserts do not.
- Updated `TestKickRefreshesEvalSnapshotOnFinalGameAndNFLverseUpdate` in `internal/refresh/eval_snapshot_test.go` so an unchanged nflverse sync preserves the cached snapshot and a subsequent sync adding a player alias advances the watermark and rebuilds.

## Deviations

- Also updated `internal/refresh/eval_snapshot_test.go` (`TestKickRefreshesEvalSnapshotOnFinalGameAndNFLverseUpdate`), which was not listed in Phase 1, because it previously asserted that any `nflverse:season:*` sync with empty players invalidated the eval watermark.

## Open issues

None.

## Next-phase notes

- Phase 2 can rely on `EvalWatermark` staying stable across no-op nflverse syncs and changing only on final games, replaced final summaries, or new player aliases.

## Commit

perf(eval): scope eval watermark to player aliases

Prevent no-op nflverse season syncs from invalidating the cached market eval
snapshot when no player aliases changed. Only final games, replaced final
boxscore summaries, and player-alias changes affect archive evaluation results.
