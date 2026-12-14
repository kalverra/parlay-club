# Phase 1 handoff: Prod-scale benchmark baseline

## Done

- Added `BenchmarkPickResultsGameTap`, `BenchmarkHome`, and `BenchmarkGroupWeek` to the web package.
- Extended only the group benchmark fixture with a second group, one current-slip leg, and five graded historical slips
  with settled legs. `/` therefore renders the group list, and group week exercises weekly odds, recent slips, and
  record loading.
- Added `BenchmarkLoadBoardSignals` with 14 games, exactly 15,500 odds rows, 2,100 roster players, fresh team profiles,
  three NFLverse player weeks and one JSON game log per resolved active athlete.
- Added the analyzer package to `mise run bench` and pinned `benchstat` in the mise tools.
- Documented focused six-run and before/after `benchstat` commands in `docs/guides/local-dev.md`.
- Ran every old and new tap benchmark six times. Raw output, environment metadata, and summaries are in
  `changes/mobile-tap-telemetry/benchmark-baseline.txt`.
- Verified `go generate ./...`, `golangci-lint run ./...`, `go test -short ./...`, `git diff --check`, and the complete
  `mise run bench` task.

## Baseline summary

| Benchmark | Median time | Bytes/op | Allocations/op |
| --- | ---: | ---: | ---: |
| Home | 263.6 µs | 113.5 KiB | 1,547 |
| GroupWeek | 67.12 ms | 68.82 MiB | 299,300 |
| PickBoard | 240.3 ms | 286.9 MiB | 1.230 M |
| PickSlate | 133.7 ms | 167.6 MiB | 746,200 |
| PickDetail | 36.91 ms | 40.47 MiB | 382,800 |
| PickResultsGameTap | 266.8 ms | 318.8 MiB | 1.546 M |
| LoadBoardSignals | 118.1 ms | 127.7 MiB | 587,900 |

The slow web benchmarks varied by about 1%; LoadBoardSignals varied by 3%. PickResultsGameTap is the most expensive web
request in this fixture. LoadBoardSignals alone accounts for roughly half the PickBoard runtime before considering that
the current full-board path loads signals twice.

## Deviations

- Put the analyzer benchmark in a focused `signals_benchmark_test.go` file rather than growing the already large signals
  test file.
- Pinned `benchstat` in `mise.toml`; the machine had a shim, but the project did not select a version, so the documented
  command would otherwise fail on a fresh setup.

## Open issues

None for Phase 2. Production smoke verification for browser telemetry remains a later-phase requirement.

## Files touched

- `internal/web/pick_test.go`
- `internal/web/home_test.go`
- `internal/analyzer/signals_benchmark_test.go`
- `mise.toml`
- `docs/guides/local-dev.md`
- `changes/mobile-tap-telemetry/proposal.md`
- `changes/mobile-tap-telemetry/design.md`
- `changes/mobile-tap-telemetry/benchmark-baseline.txt`

## Next-phase notes

- Follow the design's narrow timing scopes: instrument actual store and `EnsureWeekSlips` calls, including those hidden
  in `latestWeek`, `groupWeekSummary`, and `overviewRecordSeason`; do not count overview construction or rendering as DB
  time.
- Add nonzero DB/render assertions for full-page `/`, HTMX `/`, and `/groups/{id}/week` while preserving existing
  response and active-group behavior.
