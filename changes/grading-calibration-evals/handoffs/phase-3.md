# Phase 3: Phase 3: Offline market-wide calibration and linter eval CLI

## Done

### Task 4: Build `internal/eval` to load leak-free pre-kickoff market slates from…

The worker wrote no notes.

### Task 5: Add the offline `cmd/eval` CLI (`--db`, `--season`, `--from-week`, `--to-week`…

- Added `cmd/eval/main.go` with `--db`, `--season`, `--from-week`, `--to-week`, and `--format text|json` flags, opening SQLite read-only via `db.OpenReadOnly` and rendering `DataCoverage`, Hit-chance calibration (overall, bands, deciles, and market families), Price tag payout efficiency, and Red/Green linter correlation tables.
- Added smoke and flag-validation tests in `cmd/eval/main_test.go` covering text and JSON reports, season/week filtering, and invalid flag/database errors.
- Documented `cmd/eval` usage and metrics in `docs/concepts/analyzer.md` and verified `good-vibes docs lint`, `good-vibes verify lint`, and `good-vibes verify test` pass.

## Deviations

None.

## Open issues

None.

## Next-phase notes

### Task 5

Phase 4 can extend `cmd/eval`'s text and JSON output with structural market-pair correlation discovery and weekly construction-policy backtesting.

## Files touched

- `cmd/eval/main.go`
- `cmd/eval/main_test.go`
- `docs/concepts/analyzer.md`
- `internal/eval/eval.go`
- `internal/eval/eval_test.go`
- `internal/eval/loader.go`
- `internal/eval/types.go`
- `internal/replay/replay.go`

## Run log

- Mode: 
- Checkpoints: task-4, task-5
- Verify: verify passed: gv-fix changed: docs/concepts/analyzer.md, lint reused, changed: cmd/eval/main.go, cmd/eval/main_test.go, test 600ms; skipped: generate (no matching files), actionlint (no matching files)
- Rounds used: 1 of 3; verify failures: 0
