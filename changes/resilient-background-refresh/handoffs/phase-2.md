# Phase 2: Phase 2: Three-lane bounded refresh scheduler and docs

## Done

### Task 3: Add `sourceLane` (`laneFast`, `laneWeather`, `laneBulk`) and per-source `timeout` to…

- Added `sourceLane` (`laneFast`, `laneWeather`, `laneBulk`), per-source `timeout`, `fastSourceConcurrency` (4), `bulkSyncTimeout` (90s), `defaultWeatherPace` (250ms), `DisableWeatherPace`, and `Deps.WeatherPace` to `internal/refresh/refresh.go`.
- Assigned `weatherSource` to `laneWeather` in `internal/refresh/sources.go` and `nflverseSource` to `laneBulk` with `bulkSyncTimeout` in `internal/refresh/nflverse.go`.
- Replaced unbounded goroutine fan-out in `Kick`/`RunOnce` and mixed pooling in `RunPrefill` with `runScheduledSources`, featuring a 4-worker fast pool, serialized weather worker with skip-aware `sleepPace`, and isolated bulk lane, while disabling weather pacing in `cmd/server/sandbox.go`.
- Added `internal/refresh/scheduler_test.go` covering lane concurrency caps, bulk non-blocking isolation, skip-aware weather pacing, bulk timeout isolation, and immediate shutdown cancellation during pace sleep.

### Task 4: Update `docs/concepts/data-refresh.md` to document the three-lane scheduler (`Kick`…

- Updated `docs/concepts/data-refresh.md` to document `runScheduledSources` and its three concurrent lanes (`laneFast` 4-worker pool at 30s, serialized `laneWeather` at 30s, isolated `laneBulk` at 90s) across `Kick`, `RunPrefill`, and `RunOnce`.
- Documented skip-aware Open-Meteo pacing (250ms inter-request gap after executed fetches, 0ms for skipped/fresh games, disabled in sandbox).
- Documented `nflverse`'s 90s `bulkSyncTimeout` and 45s `bulkIngestTimeout` per-attempt HTTP timeout.
- Documented `retry.Transport` rules for free ingest clients (`espn`, `weather`, `nflverse`)—including `GET`-only eligibility, `429`/`5xx`/timeout retries, `Retry-After` respect, archive ordering, and immediate cancellation—while explicitly stating that metered odds clients use the non-retrying `ingestClient`.

## Deviations

None.

## Open issues

None.

## Next-phase notes

### Task 3

- Task 4 can update `docs/concepts/data-refresh.md` to document the three-lane scheduler, Open-Meteo pacing, `nflverse`'s 90s/45s timeouts, and free-source transient retry rules.

### Task 4

All tasks in Phase 2 are complete.

## Files touched

- `cmd/server/sandbox.go`
- `docs/concepts/data-refresh.md`
- `internal/refresh/nflverse.go`
- `internal/refresh/refresh.go`
- `internal/refresh/scheduler_test.go`
- `internal/refresh/sources.go`

## Run log

- Mode: 
- Checkpoints: task-3, task-4
- Verify: verify passed: gv-fix changed: docs/concepts/data-refresh.md, test 1.3s; skipped: generate (no matching files), lint (no matching files), actionlint (no matching files)
- Rounds used: 1 of 3; verify failures: 0
