# Task 11

## Done

- Deleted the replay metrics, gates, market mode, market grader, line-move, and market-line export files, leaving `internal/replay` as the archive loader, `Cache`, and `RecordGrades`.
- Deleted `cmd/eval`, its benchmark fixture, `scripts/eval-prod.sh`, the `eval-prod` mise task, the CI benchmark step, the Grading Results handler, its template, and its view tests.
- `/docs/evals` and `/analyzer/results` now answer `301` to `/docs/grading`, forwarding a safe `from` back link, with route tests for both paths.
- Removed the "Eval Results" item from the docs switcher so no nav label points at a redirect.
- Trimmed the replay tests to the loader, cache, and record paths, and regenerated `app.css`.

## Deviations

- The design named the Grading Results view but not its nav entry. The switcher item went with the page; keeping a label that immediately redirects would be worse.
- Removed replay fields that only metrics or exports read: `WagerOdds`, the archive key/hash and player ID on archived odds rows, and `ReplayMode`. The loader no longer carries the export provenance it cannot serve.
- Dropped the `refresher.SetOnMarketDataChange(replayCache.InvalidateMarket)` registration in `cmd/server`, since market-wide eval entries no longer exist. The refresh hook itself stays because its tests and other callers still use it.
- The redirect drops any other query parameters (`source`, `season`, `engine`) from old bookmarks because the grading guide has no equivalent filters.

## Open issues

- `docs/concepts/docs-hub.md`, `docs/reference/routes.md`, and `docs/guides/local-dev.md` still describe the Eval Results page and `mise run eval-prod`; the docs phase owns those edits.
- `ml/` and the `train-v2` mise task remain until Phase 5 deletes the model path, so `ml/export.py` still mentions `cmd/eval --export-lines` in a help string.
- The refresh service's `SetOnMarketDataChange` hook now has no production subscriber.

## Next-phase notes

- `internal/replay` exports only `LoadDataset`, `ReplayDataset`, `Cache`, `RecordGrades`, and `BuildRecordGrades`; Phase 5 can rename `ReplayDataset` freely once the tests are the only external readers.
- Deleted CSS classes from `analyzer_results.html` are gone from `web/static/app.css`; rerun `go generate ./...` after any template removals in Phase 5.
- The docs switcher no longer has an `evals` section, so the docs rewrite should describe only Overview, Glossary, and Grading & Rules.

## Commit

Delete eval reports and redirect old routes

The Grading Results page and its offline report stack are gone now that the
Record Book grades settled slips through the replay cache. Old bookmarks keep
working by landing on the grading guide instead.
