## Done

- Added `sourceLane` (`laneFast`, `laneWeather`, `laneBulk`), per-source `timeout`, `fastSourceConcurrency` (4), `bulkSyncTimeout` (90s), `defaultWeatherPace` (250ms), `DisableWeatherPace`, and `Deps.WeatherPace` to `internal/refresh/refresh.go`.
- Assigned `weatherSource` to `laneWeather` in `internal/refresh/sources.go` and `nflverseSource` to `laneBulk` with `bulkSyncTimeout` in `internal/refresh/nflverse.go`.
- Replaced unbounded goroutine fan-out in `Kick`/`RunOnce` and mixed pooling in `RunPrefill` with `runScheduledSources`, featuring a 4-worker fast pool, serialized weather worker with skip-aware `sleepPace`, and isolated bulk lane, while disabling weather pacing in `cmd/server/sandbox.go`.
- Added `internal/refresh/scheduler_test.go` covering lane concurrency caps, bulk non-blocking isolation, skip-aware weather pacing, bulk timeout isolation, and immediate shutdown cancellation during pace sleep.

## Deviations

None.

## Open issues

None.

## Next-phase notes

- Task 4 can update `docs/concepts/data-refresh.md` to document the three-lane scheduler, Open-Meteo pacing, `nflverse`'s 90s/45s timeouts, and free-source transient retry rules.

## Commit

feat(refresh): add three-lane bounded refresh scheduler

Unbounded cold-start fan-out contended on SQLite's single writer, burst Open-Meteo into 429s, and starved or timed out slow nflverse syncs. Partitioning refresh work into bounded fast, paced weather, and isolated bulk lanes keeps cold starts predictable and responsive to shutdown.
