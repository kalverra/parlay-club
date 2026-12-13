# Phase 3: Phase 3: Directional drift indicator and calmer export footer

## Done

### Task 5: Add `LegDriftView`, `LegDrifts`, `MovedLegCount`, and `mergeExportDrifts` in…

- Added `LegDriftView`, `ExportView.LegDrifts`, `ExportView.MovedLegCount`, `mergeExportDrifts`, and `countMovedLegs` in `internal/web/export.go` to aggregate live sportsbook line moves (`FD`, `DK`, `FD & DK`, or split-book) and count unique moved legs across persisted and live drift.
- Added `LegView.Drift`, `buildLegDrift` (for persisted `OriginalLine` moves), and `attachExportDrifts` in `internal/web/slips.go`, wired into `renderSlip` and `renderPanel`.
- Updated `web/templates/partials.html` to render the directional drift pill (`data-leg-drift`) beside each locked leg's selection and replaced duplicated per-book `Book at ...` lines in the inline combined `#slip-export` footer with a single `N line(s) moved since lock` (`data-export-drift-summary`) line.
- Updated `internal/web/export_test.go` and added unit and handler tests in `internal/web/slips_unit_test.go` and `internal/web/slips_test.go`; verified `good-vibes verify format`, `lint`, and `test` pass.

### Task 6: Calm the inline injury-protection callout in `#slip-export`…

- Replaced `BadgeClass` with `DotClass` on `ProtectionAdviceView` in `internal/web/protection.go` so `take`, `borderline`, and `skip` verdicts map to `bg-positive`, `bg-warning`, and `bg-ink-muted` dot accents.
- Updated `#slip-export` in `web/templates/partials.html` to render `.Protection` as a compact neutral-surface (`border-line bg-surface`) single-row wrapping callout with the verdict dot, keeping the sportsbook buttons primary.
- Updated `TestExportCardProtectionAdvice` and added `TestExportCardNonInlineAndFallbackRetainBookDriftAndManualNotes` in `internal/web/export_test.go` to verify the calm protection callout and confirm non-inline (Live mode) and fallback (non-combined) export blocks retain book-attributed drift and manual notes.
- Updated `docs/concepts/export.md` to describe the neutral-surface protection callout, the inline `N line(s) moved since lock` summary, and the fallback/non-inline per-book drift and manual notes.

## Deviations

### Task 5

- None.

## Open issues

### Task 5

- None.

## Next-phase notes

### Task 5

- Phase 3 Task 6 can now calm the inline injury-protection callout in `#slip-export`, verify non-inline and fallback export blocks retain book-attributed drift and manual notes, and update `docs/concepts/export.md`.

### Task 6

All Phase 3 tasks are complete; ready for close-out.

## Files touched

- `docs/concepts/export.md`
- `internal/web/export.go`
- `internal/web/export_test.go`
- `internal/web/protection.go`
- `internal/web/slips.go`
- `internal/web/slips_test.go`
- `internal/web/slips_unit_test.go`
- `web/templates/partials.html`

## Run log

- Mode: 
- Checkpoints: task-5, task-6
- Verify: verify passed: gv-fix changed: docs/concepts/export.md, generate 400ms, format reused, lint reused, test reused; skipped: actionlint (no matching files), shellcheck (no matching files), hadolint (no matching files), weekly-stats-test (no matching files)
- Rounds used: 1 of 3; verify failures: 0
