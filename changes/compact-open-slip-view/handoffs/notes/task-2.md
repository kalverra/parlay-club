## Done

- Replaced `SlipQuadrantView`, `SlipQuadrantDot`, `newSlipQuadrantView`, and the inline-SVG quadrant constants/geometry (`nudgeQuadrantDots`, `quadrantX`, `quadrantY`, `clampUnitProb`) in `internal/web/review.go` with `SlipCompoundingView`, `CompoundingBarView`, and `newSlipCompoundingView` (clamping `WidthPct` to `[4, 100]`, formatting `"1 leg"` / `"N legs"`, carrying `VigNote`, `Takeaway`, and all `pick-dock` summary fields).
- Replaced `Quadrant` and `ShowLegBars` with `Breakdown` (`SlipCompoundingView`) and removed `QuadrantIndex` in `internal/web/slips.go` and `internal/web/pick.go`, simplifying `attachSlipQuadrant` into `buildSlipCompounding`.
- Updated `internal/web/review_test.go` to test `newSlipCompoundingView` for empty input, 1-leg output, 6-leg width clamping (`[4, 100]`), `Current` flag, `VigNote`, `Takeaway`, and dock summary fields.
- Replaced `slip-quadrant-card` and `leg-chance-bars` with `slip-compounding-card` (horizontal Tight Staircase bars), removed `QuadrantIndex` badges, and updated `pick-dock` to read `.Breakdown` in `web/templates/partials.html`, with matching test updates in `internal/web/pick_test.go` and `internal/web/slips_test.go`.

## Deviations

- Removing `SlipQuadrantView`, `QuadrantIndex`, and `ShowLegBars` broke compilation in `internal/web/pick_test.go` and template execution in `web/templates/partials.html` (both scheduled for the next task). Included the `slip-compounding-card` template swap and `pick_test.go`/`slips_test.go` assertion updates in this task so `go test -short ./...` stays green at the task boundary. Left living-doc updates (`docs/concepts/analyzer.md` and `docs/concepts/slips.md`) for the next task.

## Open issues

- `docs/concepts/analyzer.md` (including line 228's stale risk-vote default note) and `docs/concepts/slips.md` still describe the old quadrant SVG and per-leg Hit/Payout bars.

## Next-phase notes

- Task 3 only needs to update `docs/concepts/analyzer.md` and `docs/concepts/slips.md` (and any optional test renames such as `TestPickTrayRendersQuadrantCompoundingChanceBarsAndLintBadges` / `TestSlipPanelQuadrantAndLegBars`), since `slip-compounding-card` and `pick-dock` `.Breakdown` are already in place in `web/templates/partials.html`.
- Phase 3 will then restructure the `OPEN` branch of `slip-panel` in `web/templates/partials.html` into the single picks-first `.ui-slip-card` with `slip-compounding-card` in the footer (`border-t` instead of `border-b` when placed at the bottom of the card).

## Commit

refactor(web): replace quadrant SVG with compounding staircase

The inline-SVG quadrant chart and per-leg Hit/Payout mini-bars duplicated information already on leg pills and crowded narrow phones. Replacing them with SlipCompoundingView and compact horizontal staircase bars keeps the math and dock summary fields while preparing the open slip card for a picks-first layout.
