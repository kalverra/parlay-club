## Done

- Added `StartOfWeekProxyMapper` in `internal/eval/picks/proxy.go` mapping `QB`, `RB`, `WR`, `TE`, and `K` line-less picks to primary (`IsAlt == false`) pre-kickoff `OVER` props with documented fallback markets, and registered it in `DefaultRegistry()`.
- Added report structures, `Options` filtering, 95% Wilson CI leg summaries, and slip summaries in `internal/eval/picks/report.go`.
- Implemented read-only `Evaluate` in `internal/eval/picks/evaluate.go` with archived roster/odds/box-score loading via `internal/replay` and `internal/grader`, `nflverse_player_weeks` fallback (with `nflverse_player_aliases` lookup), line and fair-probability CLV calculation, non-standard DFS modifier and slip exclusion, and `-110` unpriced fallback tracking.
- Added unit tests (`internal/eval/picks/proxy_test.go`) and SQLite integration tests (`internal/eval/picks/evaluate_test.go`) covering all five positions, archive-free nflverse fallback, CLV signs, modifier exclusion, filtering, and `db.OpenReadOnly` execution.

## Deviations

None.

## Open issues

None.

## Next-phase notes

- `cmd/eval` can call `picks.ParseCSV` and `picks.Evaluate(ctx, store, parsed, picks.Options{Source, Picker, Format})` directly and render `picks.Report` in text or JSON (JSON struct tags are already defined on all report structs).
- Update `docs/reference/` and run the docs index update in Phase 3.
