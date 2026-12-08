# Task 5: Add the offline `cmd/eval` CLI and document usage and metrics in `docs/concepts/analyzer.md`

## Done

- Added `cmd/eval/main.go` with `--db`, `--season`, `--from-week`, `--to-week`, and `--format text|json` flags, opening SQLite read-only via `db.OpenReadOnly` and rendering `DataCoverage`, Hit-chance calibration (overall, bands, deciles, and market families), Price tag payout efficiency, and Red/Green linter correlation tables.
- Added smoke and flag-validation tests in `cmd/eval/main_test.go` covering text and JSON reports, season/week filtering, and invalid flag/database errors.
- Documented `cmd/eval` usage and metrics in `docs/concepts/analyzer.md` and verified `good-vibes docs lint`, `good-vibes verify lint`, and `good-vibes verify test` pass.

## Deviations

None.

## Open issues

None.

## Next-phase notes

Phase 4 can extend `cmd/eval`'s text and JSON output with structural market-pair correlation discovery and weekly construction-policy backtesting.
