## Done

- Replaced `LinesClient`, `PropsClient`, `FallbackPropsClient`, `marketLinesClient`, `marketPropsClient`, and the inline `enrichEventsClient` interface (plus the `New` and enrichment runtime type assertions) in `internal/refresh/refresh.go` with `Deps.PrimaryOdds`/`Deps.FallbackOdds` (`oddsync.Provider`) backed by `s.odds *oddsync.Coordinator`, re-exporting `oddsync`'s source-key and credit-floor constants.
- Slimmed `internal/refresh/sources.go` and `internal/refresh/research.go` to delegate `syncOdds`, `syncOddsProps`, and `prefillProps` to `s.odds` and removed the duplicated mapping, merging, and `sync_state` write helpers. Added `afterOddsChange` to keep `syncUnplacedLegLines` and `publishWeek` inside `internal/refresh`.
- Updated `cmd/server/main.go` (`PrimaryOdds`/`FallbackOdds`), `cmd/server/sandbox.go` (`PrimaryOdds`), and `cmd/server/main_test.go` (`PrimaryOdds`).
- Migrated `internal/web/export_test.go`, `internal/web/pregame_events_test.go`, `internal/web/pick_test.go`, and the simpler `internal/refresh/*_test.go` call sites to `oddsync.MemoryProvider` / `oddsync.*` helpers, and added a temporary `internal/refresh/test_odds_test.go` adapter so the remaining legacy refresh tests compile and pass until Task 5 migrates them.
- Verified `good-vibes verify lint` (0 issues) and `good-vibes verify test` (all packages pass).

## Deviations

- Added a temporary `internal/refresh/test_odds_test.go` adapter (`adaptPrimary`/`adaptFallback`) to keep legacy split refresh test stubs compiling and passing `go test -short ./...` without preempting Task 5's full migration to `oddsync.MemoryProvider`.
- Updated `internal/refresh/prefill_test.go` (`TestKickMultiDayHolidayPrefillIdempotencyAndCreditConservation`, `TestRunPrefillNonGameDayFallsBackToAllUpcomingWeekGames`, and `TestKickGameDayPrefillHaltsPropsBelowCreditFloor`) with valid lines for `evt-bf-1` (`Kansas City Chiefs`) and `evt-sun-1` (`Buffalo Bills`) so `SyncWeekLines` does not trigger fallback on empty rows after the primary game kicks off.
- Updated `internal/refresh/pick_test.go` (`blockingPropsClient` sites) to set `eventsCredits: odds.Credits{Remaining: 400}` so `SyncWeekLines` sharing the unified provider does not overwrite the pre-seeded balance with `0`.

## Open issues

- Task 5 should remove `internal/refresh/test_odds_test.go` and the remaining unused fake structs in `internal/web/pick_test.go` (`fakePickLinesClient`, `fakePickPropsClient`, `blockingPickLinesClient`, `blockingPickPropsClient`) as part of migrating all `internal/refresh/*_test.go` and `internal/web/*_test.go` odds stubs to `oddsync.MemoryProvider`.

## Next-phase notes

- Migrate the remaining legacy refresh test stubs (`fakeLines`, `fakePropsClient`, `fakeFallbackPropsClient`, `blockingLinesClient`, `blockingPropsClient`, `partialErrPropsClient`, `recordingPropsClient`) to `oddsync.MemoryProvider` and delete `internal/refresh/test_odds_test.go`.
- Remove the now-unused `fakePickLinesClient`, `fakePickPropsClient`, `blockingPickLinesClient`, and `blockingPickPropsClient` helpers in `internal/web/pick_test.go`.
