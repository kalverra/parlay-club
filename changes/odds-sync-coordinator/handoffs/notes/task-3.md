## Done

- Added `internal/oddsync/coordinator.go` implementing `Config`, `Coordinator`, `New`, capability helpers (`HasLinesProvider`, `HasPropsProvider`, `HasFallback`), `SyncWeekLines`, `SyncGameProps`, and `PrefillGameProps`.
- Added `internal/oddsync/enrich.go` implementing `FetchEnrichMatches`, `EnrichWeekLines`, and `EnrichGameProps` for lock-only market-scoped fallback enrichment.
- Added `internal/oddsync/coordinator_test.go` verifying capabilities, all four credit floors (`LinesFloor`, `PropsFloor`, `FallbackFloor`, `EnrichFloor`), fallback triggers (nil, `odds.ErrNoAPIKey`, error, below floor, zero rows), Parlay-only `PrefillGameProps`, `OddsEventID` preservation, started-game immutability, FanDuel `42.*` link preservation, `archive.WithKey(ctx, TheOddsAPISource)`, and `sync_state` writes without bumping `OddsPropsSource` on market enrichment.
- Verified `golangci-lint run ./internal/oddsync/... --fix` (0 issues) and `go test -race ./internal/oddsync/...` (pass).

## Deviations

None.

## Open issues

None.

## Next-phase notes

- Wire `internal/refresh` (`Deps`, `New`, `sources.go`, `research.go`, `refresh.go`) to replace the six odds interfaces and runtime type assertions with `PrimaryOdds`/`FallbackOdds` (`oddsync.Provider`) delegating to `*oddsync.Coordinator`, and update `cmd/server/main.go` and `cmd/server/sandbox.go`.
- `refresh.Service` keeps scheduling, staleness windows, singleflight, failure backoff, pre-prop roster sync, `syncUnplacedLegLines`, and `publishWeek` when `s.odds` reports `changed == true`.
