# Phase 2: Phase 2: Finalize slip screen visuals and living docs

## Done

### Task 3: Populate `Quadrant`, `ShowLegBars`, and display-ordered `QuadrantIndex` on `SlipView`…

- Added `Quadrant` (`SlipQuadrantView`), `ShowLegBars`, and `LegView.QuadrantIndex` in `internal/web/slips.go`, populated via `attachSlipQuadrant` and `orderedAnalyzerLegsForSlip` for `OPEN` slips (`Members` display order) and pre-kickoff `LOCKED` slips (`LockedGames` display order) while omitting them on `LiveMode` and `GRADED` slips.
- Updated both `OPEN` and pre-kickoff `LOCKED` branches of `slip-panel` in `web/templates/partials.html` to render `slip-quadrant-card`, numbered `data-quadrant-index` leg badges, and `leg-chance-bars`.
- Added `TestSlipPanelQuadrantAndLegBars` in `internal/web/slips_test.go` verifying `OPEN`, pre-kickoff `LOCKED` (with kickoff-ordered numbering), `LiveMode`, and `GRADED` behavior.

### Task 4: Update pre-game visual descriptions in `docs/concepts/slips.md`…

- Updated `docs/concepts/slips.md` (`The hub` and `The pick board`) to describe the **Hit chance × Price tag** quadrant card, numbered leg dots and matching leg badges, percentage-only leg-count compounding strip, takeaway line, and per-leg **Hit** / **Payout** bars on `pick-tray`, `OPEN` slips, and pre-kickoff `LOCKED` slips (omitted on live and settled slips).
- Updated `docs/concepts/analyzer.md` (`What the slip panel shows` and `What the pick tray shows`) to document `BuildChanceBreakdown`, the 320×148 inline-SVG quadrant, geometric-mean compounding strip, percentage-only takeaway, and leg-row badges and mini-bars.
- Verified `web/templates/analyzer_guide.html` only covers the five grading and pacing rule tables and does not reference tray or panel UI visuals, so no edit was needed.
- Verified with `good-vibes docs lint` (`0 error(s)` and no new warnings).

## Deviations

None.

## Open issues

None.

## Next-phase notes

### Task 3

Task 4 can now update the living docs (`docs/concepts/slips.md`, `docs/concepts/analyzer.md`, and `web/templates/analyzer_guide.html` where applicable) to reflect the quadrant card, compounding strip, and finalize slip screen breakdown.

### Task 4

All Phase 2 tasks are complete.

## Files touched

- `docs/concepts/analyzer.md`
- `docs/concepts/slips.md`
- `internal/web/slips.go`
- `internal/web/slips_test.go`
- `web/templates/partials.html`

## Run log

- Mode: 
- Checkpoints: task-3, task-4
- Verify: verify passed: gv-fix changed: docs/concepts/analyzer.md, docs/concepts/slips.md; skipped: generate (no matching files), format (no matching files), lint (no matching files), test (no matching files), actionlint (no matching files), shellcheck (no matching files), hadolint (no matching files), weekly-stats-test (no matching files)
- Rounds used: 1 of 3; verify failures: 0
