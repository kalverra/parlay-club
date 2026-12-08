# Phase 2: Phase 2: Wire risk-tolerance toggle into slip and pick-board highlights

## Done

### Task 2: Thread `?risk=` (and optional `&game=`) through `GET /slips/{id}/highlights` in…

- Extended `HighlightsView` and `GET /slips/{id}/highlights` in `internal/web/slips.go` and `internal/web/pick.go` to parse `?risk=` via `board.ParseRiskMode` and handle optional `&game=` for pick-board game detail highlights.
- Updated `highlights-strip` and `#slip-highlights` in `web/templates/partials.html` with a phone-first **Safe / Balanced / Longshot** segmented toggle, mode-specific subtitles, empty-mode fallback text, and `outerHTML` swap targets that preserve the selected `?risk=` parameter across `board-updated` refreshes.
- Added handler tests `TestSlipHighlightsRiskModes` in `internal/web/slips_test.go` and `TestPickGameHighlightsRiskModeEndpoint` in `internal/web/pick_test.go`.
- Documented the Safe, Balanced, and Longshot highlight modes and `?risk=` endpoint behavior in `docs/concepts/analyzer.md`.

## Deviations

None.

## Open issues

None.

## Next-phase notes

None.

## Files touched

- `docs/concepts/analyzer.md`
- `internal/web/pick.go`
- `internal/web/pick_test.go`
- `internal/web/slips.go`
- `internal/web/slips_test.go`
- `web/templates/partials.html`

## Run log

- Mode: 
- Checkpoints: task-2
- Verify: verify passed: gv-fix 200ms, generate 500ms, lint reused, changed: internal/web/pick_test.go, internal/web/slips_test.go, test reused; skipped: actionlint (no matching files)
- Rounds used: 1 of 3; verify failures: 0
