# Phase 2: Phase 2: Implement per-game cached loader and wire `SnapshotCache`

## Done

### Task 2: Factor `evaluateFinalGame` in `internal/eval/loader.go`, add gzipped…

- Factored `evaluateFinalGame` and `assignSlateLegIDs` in `internal/eval/loader.go` so `LoadMarketSlate` and `LoadMarketSlateCached` share the same per-game reconstruction, grading, and dense sequential `Leg.ID`/`Report.LegID` assignment (`1..N`), while keeping `LoadMarketSlate` read-only.
- Added `internal/eval/game_cache.go` with `gameCoverage`, `cachedAnalyzerGame` (serializing `analyzer.Game`'s `json:"-"` `Sharp`, `SharpByLine`, and `Quotes` maps as sorted slices), gzipped `cachedGamePayload` encode/decode (`gzip.BestSpeed`), `evalGameFingerprint` (formatting `*int` scores safely as `"nil"` or integer text), and `LoadMarketSlateCached` with immediate per-game upsert persistence and `GamePace` sleeps on cache misses only.
- Added `internal/eval/game_cache_test.go` covering cold/warm bit-for-bit parity (including zero-odds final game, Push/Void legs, sharp/quote maps, and dense sequential IDs), incremental single-new-final-game replay, score/summary/alias/version invalidation matrix, corrupt row self-healing, and interrupted cold-rebuild resume.

### Task 3: Switch `eval.SnapshotCache` in `internal/eval/cache.go` to default to…

- Switched `eval.SnapshotCache.RefreshIfStale` in `internal/eval/cache.go` to default `loader` to `LoadMarketSlateCached` and updated the `loadSlate` doc comment, keeping `LoadMarketSlate` read-only for `cmd/eval`.
- Updated `docs/concepts/data-refresh.md` (step 6 under "One pass") to describe incremental per-game eval caching via `LoadMarketSlateCached` and `eval_game_cache`, staying within the concept doc's line and code-span budgets (`good-vibes docs lint`: 0 errors).
- Verified `go test -race ./internal/eval/...` passes, including `internal/eval/cache_test.go`.

## Deviations

### Task 2

- `g.HomeScore` and `g.AwayScore` are `*int` rather than `int`, so `evalGameFingerprint` formats them with `formatScorePtr` (`"nil"` or decimal value) instead of `%d`.
- Moved sequential `Leg.ID`/`Report.LegID` assignment to `assignSlateLegIDs` at the end of both `LoadMarketSlate` and `LoadMarketSlateCached` so skipped Push/Void/Pending/NeedsGrading legs do not create ID gaps between the two loaders.
- Dropped `omitempty` from `cachedGamePayload.Game` so `golangci-lint`'s `modernize` check passes without conflicting edits.

## Open issues

None.

## Next-phase notes

### Task 2

- `LoadMarketSlateCached` is ready to be wired as the default `loader` in `eval.SnapshotCache.RefreshIfStale` (`internal/eval/cache.go`).
- `LoadMarketSlate` remains pure read-only for `cmd/eval` and parity tests.

### Task 3

All tasks in Phase 2 are complete. Ready for final checks and close-out.

## Files touched

- `docs/concepts/data-refresh.md`
- `internal/eval/cache.go`
- `internal/eval/game_cache.go`
- `internal/eval/game_cache_test.go`
- `internal/eval/loader.go`

## Run log

- Mode: 
- Checkpoints: task-2, task-3
- Verify: verify passed: gv-fix changed: docs/concepts/data-refresh.md, generate 500ms, mod 0s, lint 7.8s, test 2.9s, betterleaks 100ms; skipped: actionlint (no matching files), shellcheck (no matching files), hadolint (no matching files), weekly-stats-test (no matching files)
- Rounds used: 1 of 3; verify failures: 0
