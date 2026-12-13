# Task 5

## Done

- Added `LegDriftView`, `ExportView.LegDrifts`, `ExportView.MovedLegCount`, `mergeExportDrifts`, and `countMovedLegs` in `internal/web/export.go` to aggregate live sportsbook line moves (`FD`, `DK`, `FD & DK`, or split-book) and count unique moved legs across persisted and live drift.
- Added `LegView.Drift`, `buildLegDrift` (for persisted `OriginalLine` moves), and `attachExportDrifts` in `internal/web/slips.go`, wired into `renderSlip` and `renderPanel`.
- Updated `web/templates/partials.html` to render the directional drift pill (`data-leg-drift`) beside each locked leg's selection and replaced duplicated per-book `Book at ...` lines in the inline combined `#slip-export` footer with a single `N line(s) moved since lock` (`data-export-drift-summary`) line.
- Updated `internal/web/export_test.go` and added unit and handler tests in `internal/web/slips_unit_test.go` and `internal/web/slips_test.go`; verified `good-vibes verify format`, `lint`, and `test` pass.

## Deviations

- None.

## Open issues

- None.

## Next-phase notes

- Phase 3 Task 6 can now calm the inline injury-protection callout in `#slip-export`, verify non-inline and fallback export blocks retain book-attributed drift and manual notes, and update `docs/concepts/export.md`.
