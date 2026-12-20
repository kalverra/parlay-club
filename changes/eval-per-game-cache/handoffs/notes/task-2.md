## Done

- Factored `evaluateFinalGame` and `assignSlateLegIDs` in `internal/eval/loader.go` so `LoadMarketSlate` and `LoadMarketSlateCached` share the same per-game reconstruction, grading, and dense sequential `Leg.ID`/`Report.LegID` assignment (`1..N`), while keeping `LoadMarketSlate` read-only.
- Added `internal/eval/game_cache.go` with `gameCoverage`, `cachedAnalyzerGame` (serializing `analyzer.Game`'s `json:"-"` `Sharp`, `SharpByLine`, and `Quotes` maps as sorted slices), gzipped `cachedGamePayload` encode/decode (`gzip.BestSpeed`), `evalGameFingerprint` (formatting `*int` scores safely as `"nil"` or integer text), and `LoadMarketSlateCached` with immediate per-game upsert persistence and `GamePace` sleeps on cache misses only.
- Added `internal/eval/game_cache_test.go` covering cold/warm bit-for-bit parity (including zero-odds final game, Push/Void legs, sharp/quote maps, and dense sequential IDs), incremental single-new-final-game replay, score/summary/alias/version invalidation matrix, corrupt row self-healing, and interrupted cold-rebuild resume.

## Deviations

- `g.HomeScore` and `g.AwayScore` are `*int` rather than `int`, so `evalGameFingerprint` formats them with `formatScorePtr` (`"nil"` or decimal value) instead of `%d`.
- Moved sequential `Leg.ID`/`Report.LegID` assignment to `assignSlateLegIDs` at the end of both `LoadMarketSlate` and `LoadMarketSlateCached` so skipped Push/Void/Pending/NeedsGrading legs do not create ID gaps between the two loaders.
- Dropped `omitempty` from `cachedGamePayload.Game` so `golangci-lint`'s `modernize` check passes without conflicting edits.

## Open issues

None.

## Next-phase notes

- `LoadMarketSlateCached` is ready to be wired as the default `loader` in `eval.SnapshotCache.RefreshIfStale` (`internal/eval/cache.go`).
- `LoadMarketSlate` remains pure read-only for `cmd/eval` and parity tests.
