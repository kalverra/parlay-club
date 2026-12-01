# Task 10 notes

## Done

- Renamed `internal/eval` to `internal/replay` across the package, `cmd/server`, `cmd/eval`, and the web handlers and tests.
- `replay.Cache.GetOrCompute` now returns `RecordGrades` built by `BuildRecordGrades`, which replays each settled slip,
  fills player positions from the replayed stats, and calls `analyzer.ReviewSlip`; the slip gets its Parlay letter and
  each priced leg gets its Value letter.
- `/record`, `/record/members/{id}`, and `/slips/{id}` stamp Process vs. Outcome from that Parlay letter, and the record
  slip pill reads "Parlay" instead of "Build".
- Added replay tests for the letter mapping (fair price A, heavy chalk D, Red conflict B from A legs, unpriced no letter)
  and for the cache matching `BuildRecordGrades`; retargeted the record Process vs. Outcome test to the new grades.
- Redefined Process vs. Outcome in `GLOSSARY.md` around the Parlay grade.

## Deviations

- `Cache` keeps `GetOrComputeMode` and `InvalidateMarket` plus its SuiteReport map as a bridge for `/docs/evals`,
  `/analyzer/results`, and `cmd/eval`, which the next task deletes. The Record Book path itself now uses only
  `GetOrCompute`, `InvalidateGroup`, and `InvalidateAll`.
- The replay loader still reads nflverse, usage, stats, nfelo, and market legs because metrics, gates, and exports still
  consume them. Task 11 deletes those readers and can trim the loader then.
- The record template label changed from "Build {{.Grade}}" to "Parlay {{.Grade}}"; the task named the views but not the
  copy, and the old label would name the wrong grade.
- The bad-build fixture in the record Process vs. Outcome test now prices its legs at −800/+500 so it still lands in the
  C–F band under `ReviewSlip`.

## Open issues

- `/docs/evals` still renders the old grading-suite results from `EngineV2` until the next task redirects it.
- `docs/concepts/docs-hub.md` and `docs/concepts/record-book.md` still name `eval.Cache` and the old suite; they are part
  of the docs task.
- Opening `/slips/{id}` replays the whole group and season to read one letter on a cache miss. That cost predates this
  change and the cache still absorbs repeats.

## Next-phase notes

- Task 11 can delete `metrics.go`, `gates.go`, `export.go`, `market.go`, `market_grade.go`, their tests, `GetOrComputeMode`,
  `InvalidateMarket`, `cmd/eval`, and `scripts/eval-prod.sh`; the replay package then keeps `LoadDataset`, the archive
  readers, `Cache`, and `RecordGrades`.
- `BuildRecordGrades` keys leg letters by `LegReport.LegID`; keep that field populated if `ReviewSlip` changes.
- `loadRecordGrades` in `internal/web/record.go` is the one replay entry point for the web handlers.

## Commit

Rename eval to replay for Record Book grades

The Record Book graded settled slips with the old engine, so its letters disagreed with what the slip showed before kickoff. Replaying the archive through ReviewSlip makes Process vs. Outcome read the same Parlay letter everywhere.
