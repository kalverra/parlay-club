# Phase 4: Phase 4: Replace evals with a Record Book replay

## Done

### Task 10: Rename `internal/eval` to `internal/replay`, keep the archive replay and `Cache`, return `RecordGrades` built with `ReviewSlip`, and repoint `/record`, `/record/members/{id}`, and `/slips/{id}` Process vs. Outcome to the Parlay letter, with replay and record tests. Redefine Process vs. Outcome in `GLOSSARY.md` to read the Parlay grade.

- Renamed `internal/eval` to `internal/replay` across the package, `cmd/server`, `cmd/eval`, and the web handlers and tests.
- `replay.Cache.GetOrCompute` now returns `RecordGrades` built by `BuildRecordGrades`, which replays each settled slip,
  fills player positions from the replayed stats, and calls `analyzer.ReviewSlip`; the slip gets its Parlay letter and
  each priced leg gets its Value letter.
- `/record`, `/record/members/{id}`, and `/slips/{id}` stamp Process vs. Outcome from that Parlay letter, and the record
  slip pill reads "Parlay" instead of "Build".
- Added replay tests for the letter mapping (fair price A, heavy chalk D, Red conflict B from A legs, unpriced no letter)
  and for the cache matching `BuildRecordGrades`; retargeted the record Process vs. Outcome test to the new grades.
- Redefined Process vs. Outcome in `GLOSSARY.md` around the Parlay grade.

### Task 11: Delete metrics, gates, exports, market mode, line-move reports, `cmd/eval`, the Grading Results view and template, `scripts/eval-prod.sh`, the `eval-prod` mise task, and the CI benchmark step; redirect `/docs/evals` and `/analyzer/results` to `/docs/grading`, with route tests.

- Deleted the replay metrics, gates, market mode, market grader, line-move, and market-line export files, leaving `internal/replay` as the archive loader, `Cache`, and `RecordGrades`.
- Deleted `cmd/eval`, its benchmark fixture, `scripts/eval-prod.sh`, the `eval-prod` mise task, the CI benchmark step, the Grading Results handler, its template, and its view tests.
- `/docs/evals` and `/analyzer/results` now answer `301` to `/docs/grading`, forwarding a safe `from` back link, with route tests for both paths.
- Removed the "Eval Results" item from the docs switcher so no nav label points at a redirect.
- Trimmed the replay tests to the loader, cache, and record paths, and regenerated `app.css`.

### Task 12: Docs: update `docs/concepts/record-book.md` and `docs/concepts/docs-hub.md`, delete eval sections from the guides and runbooks, and update the `evals` area summary in `good-vibes.toml`.

- Rewrote `docs/concepts/record-book.md` around `replay.Cache`, `RecordGrades`, Parlay and Value letters, and Process
  vs. Outcome reading the Parlay grade, with the pill and badge labels updated.
- Removed the Eval Results screen from `docs/concepts/docs-hub.md`, leaving the three-section switcher and a section on
  the `301` redirects from `/docs/evals` and `/analyzer/results` to `/docs/grading`.
- Deleted the offline eval and eval-prod sections from `docs/guides/local-dev.md`, removed the remaining `eval-prod`
  references, and updated the guide front matter.
- Changed the `evals` area summary in `good-vibes.toml` to Record Book archive replay plus the retired pipeline's
  history, then regenerated the docs index.
- Updated the stale eval references in `docs/reference/routes.md`, `docs/concepts/analyzer.md`, and
  `docs/concepts/archive.md`.

## Deviations

### Task 10

- `Cache` keeps `GetOrComputeMode` and `InvalidateMarket` plus its SuiteReport map as a bridge for `/docs/evals`,
  `/analyzer/results`, and `cmd/eval`, which the next task deletes. The Record Book path itself now uses only
  `GetOrCompute`, `InvalidateGroup`, and `InvalidateAll`.
- The replay loader still reads nflverse, usage, stats, nfelo, and market legs because metrics, gates, and exports still
  consume them. Task 11 deletes those readers and can trim the loader then.
- The record template label changed from "Build {{.Grade}}" to "Parlay {{.Grade}}"; the task named the views but not the
  copy, and the old label would name the wrong grade.
- The bad-build fixture in the record Process vs. Outcome test now prices its legs at −800/+500 so it still lands in the
  C–F band under `ReviewSlip`.

### Task 11

- The design named the Grading Results view but not its nav entry. The switcher item went with the page; keeping a label that immediately redirects would be worse.
- Removed replay fields that only metrics or exports read: `WagerOdds`, the archive key/hash and player ID on archived odds rows, and `ReplayMode`. The loader no longer carries the export provenance it cannot serve.
- Dropped the `refresher.SetOnMarketDataChange(replayCache.InvalidateMarket)` registration in `cmd/server`, since market-wide eval entries no longer exist. The refresh hook itself stays because its tests and other callers still use it.
- The redirect drops any other query parameters (`source`, `season`, `engine`) from old bookmarks because the grading guide has no equivalent filters.

### Task 12

- The task named only `record-book.md`, `docs-hub.md`, the guides and runbooks, and the TOML summary. `routes.md`,
  `analyzer.md`, and `archive.md` also described the removed eval cache, Grading Results pages, or `cmd/eval`. Leaving
  them would have shipped docs that contradict the routes and replay package, so I updated those references too.
- No runbook mentioned evals, so the runbook part of the task was a no-op.

## Open issues

### Task 10

- `/docs/evals` still renders the old grading-suite results from `EngineV2` until the next task redirects it.
- `docs/concepts/docs-hub.md` and `docs/concepts/record-book.md` still name `eval.Cache` and the old suite; they are part
  of the docs task.
- Opening `/slips/{id}` replays the whole group and season to read one letter on a cache miss. That cost predates this
  change and the cache still absorbs repeats.

### Task 11

- `docs/concepts/docs-hub.md`, `docs/reference/routes.md`, and `docs/guides/local-dev.md` still describe the Eval Results page and `mise run eval-prod`; the docs phase owns those edits.
- `ml/` and the `train-v2` mise task remain until Phase 5 deletes the model path, so `ml/export.py` still mentions `cmd/eval --export-lines` in a help string.
- The refresh service's `SetOnMarketDataChange` hook now has no production subscriber.

### Task 12

- `good-vibes docs lint` still errors on `docs/reference/analyzer-rules.md` at 601 lines against its 600-line budget.
  Phase 5 rewrites that doc.
- `/docs/grading` still renders the old engine rubric, warning rules, and nfelo chip until Phase 5 and Phase 6, so the
  grading section of `docs-hub.md` and the help-bubble table still describe the current page rather than the target one.
- `docs/reference/routes.md` still describes the old analyzer guide pillars and warning groups until Phase 5 rebuilds
  that page.
- The docs-only change did not run the 375 px sandbox pass.

## Next-phase notes

### Task 10

- Task 11 can delete `metrics.go`, `gates.go`, `export.go`, `market.go`, `market_grade.go`, their tests, `GetOrComputeMode`,
  `InvalidateMarket`, `cmd/eval`, and `scripts/eval-prod.sh`; the replay package then keeps `LoadDataset`, the archive
  readers, `Cache`, and `RecordGrades`.
- `BuildRecordGrades` keys leg letters by `LegReport.LegID`; keep that field populated if `ReviewSlip` changes.
- `loadRecordGrades` in `internal/web/record.go` is the one replay entry point for the web handlers.

### Task 11

- `internal/replay` exports only `LoadDataset`, `ReplayDataset`, `Cache`, `RecordGrades`, and `BuildRecordGrades`; Phase 5 can rename `ReplayDataset` freely once the tests are the only external readers.
- Deleted CSS classes from `analyzer_results.html` are gone from `web/static/app.css`; rerun `go generate ./...` after any template removals in Phase 5.
- The docs switcher no longer has an `evals` section, so the docs rewrite should describe only Overview, Glossary, and Grading & Rules.

### Task 12

- Phase 5 changes the `/docs/grading` anchors (`#build-grades`, `#pillars`, `#leg-grades`, `#slip-grade`, `#rules`,
  `#rule-<id>`) and removes the warning card and nfelo chip. Update the grading bullet and help-bubble table in
  `docs/concepts/docs-hub.md`, plus the analyzer guide section in `docs/reference/routes.md`, at the same time.
- Run `good-vibes docs index` after Phase 5 and Phase 6 front-matter changes. The index also picked up earlier staged
  doc summaries in this worktree, which is expected.
- `docs/decisions/areas/evals.txt` is generated from the ADR list, so the new area summary appears in
  `docs/decisions/llms.txt` but the ADR links themselves stay as history.

## Files touched

- `.github/workflows/ci.yml`
- `GLOSSARY.md`
- `cmd/eval/main.go`
- `cmd/eval/main_test.go`
- `cmd/server/main.go`
- `cmd/server/main_test.go`
- `cmd/server/sandbox.go`
- `cmd/server/sandbox_test.go`
- `docs/concepts/analyzer.md`
- `docs/concepts/archive.md`
- `docs/concepts/docs-hub.md`
- `docs/concepts/record-book.md`
- `docs/decisions/llms.txt`
- `docs/guides/local-dev.md`
- `docs/llms.txt`
- `docs/reference/routes.md`
- `good-vibes.toml`
- `internal/eval/cache.go`
- `internal/eval/cache_test.go`
- `internal/eval/export.go`
- `internal/eval/export_test.go`
- `internal/eval/gates.go`
- `internal/eval/gates_test.go`
- `internal/eval/linemove_test.go`
- `internal/eval/market.go`
- `internal/eval/market_grade.go`
- `internal/eval/market_test.go`
- `internal/eval/metrics.go`
- `internal/eval/metrics_test.go`
- `internal/eval/testdata/benchmark_dataset.json`
- `internal/eval/types.go`
- `internal/refresh/grade_test.go`
- `internal/replay/cache.go`
- `internal/replay/cache_test.go`
- `internal/replay/record.go`
- `internal/replay/record_test.go`
- `internal/replay/replay.go`
- `internal/replay/replay_test.go`
- `internal/replay/types.go`
- `internal/web/analyzer_test.go`
- `internal/web/docs.go`
- `internal/web/docs_handlers_test.go`
- `internal/web/eval_results.go`
- `internal/web/eval_results_test.go`
- `internal/web/record.go`
- `internal/web/record_test.go`
- `internal/web/render.go`
- `internal/web/routes.go`
- `internal/web/slips.go`
- `mise.toml`
- `scripts/eval-prod.sh`
- `web/static/app.css`
- `web/templates/analyzer_results.html`
- `web/templates/record.html`
- `web/templates/record_member.html`

## Run log

- Mode: 
- Checkpoints: task-10, task-11, task-12
- Verify: verify passed: test 400ms; skipped: generate (no matching files), lint (no matching files), actionlint (no matching files)
- Rounds used: 1 of 2; verify failures: 0
