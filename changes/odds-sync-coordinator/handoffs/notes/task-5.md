## Done

- Deleted `internal/refresh/test_odds_test.go` (`adaptPrimary`/`adaptFallback`) and migrated all remaining legacy odds test stubs in `internal/refresh/sources_test.go`, `internal/refresh/refresh_test.go`, `internal/refresh/research_test.go`, `internal/refresh/prefill_test.go`, and `internal/refresh/pick_test.go` to `*oddsync.MemoryProvider` (plus `countCalls`, `recordingMemoryProvider`, `oddsync.ScopedLineRequest`, and `oddsync.ScopedPropRequest`).
- Removed the unused `fakePickLinesClient`, `fakePickPropsClient`, `blockingPickLinesClient`, and `blockingPickPropsClient` helpers from `internal/web/pick_test.go` and wired the two tests directly to `*oddsync.MemoryProvider`.
- Preserved all concurrency barriers, singleflight coalescing, credit-floor, pre-fill, pick-refresh, and export-enrichment assertions; set `PropsErr: odds.ErrNoAPIKey` in `TestKickGameDayPrefillZeroProgressBackoffAndFallback` and `LinesForMarketsErr: odds.ErrNoAPIKey` in `TestKickSlipExportEnrich` so the unified `MemoryProvider` matches the original unconfigured-method behavior.
- Verified `good-vibes verify lint` (0 issues), `good-vibes verify test` (all packages pass), and `go test -race ./internal/refresh/... ./internal/web/...` (pass).

## Deviations

None.

## Open issues

None.

## Next-phase notes

- Replace `mapLineToDBOdds` and `mapPropsToArchivedOdds` in `internal/replay/replay.go` with `oddsync.MapLine` and `oddsync.MapProps`.
- Add a replay test verifying DraftKings team-total subjects (such as `"PHI Eagles"`) map identically to live sync.
