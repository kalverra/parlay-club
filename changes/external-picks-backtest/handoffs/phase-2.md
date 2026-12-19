# Phase 2: Phase 2: Dual grading, prop-proxy mapping, and CLV evaluation

## Done

### Task 2: Implement the built-in `start_of_week` position `ProxyMapper`, dual grader (archived…

- Added `StartOfWeekProxyMapper` in `internal/eval/picks/proxy.go` mapping `QB`, `RB`, `WR`, `TE`, and `K` line-less picks to primary (`IsAlt == false`) pre-kickoff `OVER` props with documented fallback markets, and registered it in `DefaultRegistry()`.
- Added report structures, `Options` filtering, 95% Wilson CI leg summaries, and slip summaries in `internal/eval/picks/report.go`.
- Implemented read-only `Evaluate` in `internal/eval/picks/evaluate.go` with archived roster/odds/box-score loading via `internal/replay` and `internal/grader`, `nflverse_player_weeks` fallback (with `nflverse_player_aliases` lookup), line and fair-probability CLV calculation, non-standard DFS modifier and slip exclusion, and `-110` unpriced fallback tracking.
- Added unit tests (`internal/eval/picks/proxy_test.go`) and SQLite integration tests (`internal/eval/picks/evaluate_test.go`) covering all five positions, archive-free nflverse fallback, CLV signs, modifier exclusion, filtering, and `db.OpenReadOnly` execution.

## Deviations

None.

## Open issues

None.

## Next-phase notes

### Task 2

- `cmd/eval` can call `picks.ParseCSV` and `picks.Evaluate(ctx, store, parsed, picks.Options{Source, Picker, Format})` directly and render `picks.Report` in text or JSON (JSON struct tags are already defined on all report structs).
- Update `docs/reference/` and run the docs index update in Phase 3.

## Files touched

- `internal/eval/picks/evaluate.go`
- `internal/eval/picks/evaluate_test.go`
- `internal/eval/picks/proxy.go`
- `internal/eval/picks/proxy_test.go`
- `internal/eval/picks/registry.go`
- `internal/eval/picks/report.go`

## Run log

- Mode: 
- Checkpoints: task-2
- Verify: verify passed: generate 700ms, mod 0s, lint 2.9s, test 1.2s, betterleaks 0s; skipped: gv-fix (no matching files), actionlint (no matching files), shellcheck (no matching files), hadolint (no matching files), weekly-stats-test (no matching files)
- Rounds used: 1 of 3; verify failures: 0
