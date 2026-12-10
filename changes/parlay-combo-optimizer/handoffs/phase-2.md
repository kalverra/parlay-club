# Phase 2: Phase 2: Wire target leg-count controls into the highlights strip

## Done

### Task 2: Add `legs` query parsing (`2`–`6`) in `internal/web/slips.go` (`h.highlights` and…

- Added `TargetLegs` to `HighlightsView` and `parseTargetLegs` (`2`–`6`) in `internal/web/slips.go` (`h.highlights`, `h.slipHighlights`, `highlightsView`) so `GET /slips/{id}/highlights?legs=` invokes `board.OptimizeParlays` on the slip hub while keeping `#pick-detail` (`gameHighlightsView`) unchanged.
- Added the phone-first `Auto | 2 | 3 | 4 | 5 | 6` toggle bar (`highlight-legs-btn`) to `"highlights-strip"` in `web/templates/partials.html` (hidden on `#pick-detail`), preserving `?risk=` and `&legs=` across toggle links and `board-updated` refreshes and keeping the strip visible when a non-default `targetLegs` yields no matches in `balanced` mode.
- Added `TestSlipHighlightsTargetLegsOptimizer` in `internal/web/slips_test.go` covering 5-leg builds on empty and partially filled open slips, query parameter preservation, invalid `legs` fallback, and empty-result rendering.
- Updated `docs/concepts/analyzer.md` and `docs/reference/routes.md` to document `&legs=` and the optimizer flow.

## Deviations

None.

## Open issues

None.

## Next-phase notes

None.

## Files touched

- `docs/concepts/analyzer.md`
- `docs/reference/routes.md`
- `internal/web/pick.go`
- `internal/web/slips.go`
- `internal/web/slips_test.go`
- `web/templates/partials.html`

## Run log

- Mode: 
- Checkpoints: task-2
- Verify: verify passed: gv-fix changed: docs/concepts/analyzer.md, generate 500ms, lint reused, changed: internal/web/slips_test.go, test 400ms; skipped: actionlint (no matching files)
- Rounds used: 1 of 3; verify failures: 0
