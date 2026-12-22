# Phase 2: Phase 2: Replace quadrant SVG with compact horizontal hit-chance staircase

## Done

### Task 2: Replace `SlipQuadrantView`, `SlipQuadrantDot`, and SVG geometry in…

- Replaced `SlipQuadrantView`, `SlipQuadrantDot`, `newSlipQuadrantView`, and the inline-SVG quadrant constants/geometry (`nudgeQuadrantDots`, `quadrantX`, `quadrantY`, `clampUnitProb`) in `internal/web/review.go` with `SlipCompoundingView`, `CompoundingBarView`, and `newSlipCompoundingView` (clamping `WidthPct` to `[4, 100]`, formatting `"1 leg"` / `"N legs"`, carrying `VigNote`, `Takeaway`, and all `pick-dock` summary fields).
- Replaced `Quadrant` and `ShowLegBars` with `Breakdown` (`SlipCompoundingView`) and removed `QuadrantIndex` in `internal/web/slips.go` and `internal/web/pick.go`, simplifying `attachSlipQuadrant` into `buildSlipCompounding`.
- Updated `internal/web/review_test.go` to test `newSlipCompoundingView` for empty input, 1-leg output, 6-leg width clamping (`[4, 100]`), `Current` flag, `VigNote`, `Takeaway`, and dock summary fields.
- Replaced `slip-quadrant-card` and `leg-chance-bars` with `slip-compounding-card` (horizontal Tight Staircase bars), removed `QuadrantIndex` badges, and updated `pick-dock` to read `.Breakdown` in `web/templates/partials.html`, with matching test updates in `internal/web/pick_test.go` and `internal/web/slips_test.go`.

### Task 3: Replace `slip-quadrant-card` and `leg-chance-bars` in `web/templates/partials.html`…

- Verified `slip-compounding-card` and `pick-dock` `.Breakdown` wiring in `web/templates/partials.html` along with matching assertions in `internal/web/pick_test.go` and `internal/web/slips_test.go` (already updated in Task 2).
- Replaced `shrink-0` with `min-w-[4px]` on the staircase bar element in `web/templates/partials.html` so wide bars (`75%+`) shrink instead of pushing the tip percentage and `← now` label past the right edge on narrow phone viewports.
- Updated `docs/concepts/analyzer.md` to replace quadrant SVG, numbered badge, and Hit/Payout mini-bar descriptions with the **Hit chance by legs** staircase across slip panel and pick tray, and updated the stale risk-vote default note to state omitted `risk` defaults to **Balanced**.
- Updated `docs/concepts/slips.md` to replace quadrant SVG, numbered badge, and Hit/Payout bar descriptions with the **Hit chance by legs** staircase on the hub and pick tray.
- Verified `good-vibes docs lint` passes with 0 errors and targeted `internal/web` tests pass (`go test -short ./internal/web -run 'TestPickTray|TestPickDock|TestSlipPanelQuadrant|TestSlipRiskVoteRemoved'`).

## Deviations

### Task 2

- Removing `SlipQuadrantView`, `QuadrantIndex`, and `ShowLegBars` broke compilation in `internal/web/pick_test.go` and template execution in `web/templates/partials.html` (both scheduled for the next task). Included the `slip-compounding-card` template swap and `pick_test.go`/`slips_test.go` assertion updates in this task so `go test -short ./...` stays green at the task boundary. Left living-doc updates (`docs/concepts/analyzer.md` and `docs/concepts/slips.md`) for the next task.

### Task 3

- Task 2 had already swapped `slip-quadrant-card` / `leg-chance-bars` for `slip-compounding-card`, updated `pick-dock` to `.Breakdown`, and updated `internal/web/pick_test.go` and `internal/web/slips_test.go` to keep the suite green. This task focused on the bar overflow guard and updating `docs/concepts/analyzer.md` and `docs/concepts/slips.md`.

## Open issues

### Task 2

- `docs/concepts/analyzer.md` (including line 228's stale risk-vote default note) and `docs/concepts/slips.md` still describe the old quadrant SVG and per-leg Hit/Payout bars.

## Next-phase notes

### Task 2

- Task 3 only needs to update `docs/concepts/analyzer.md` and `docs/concepts/slips.md` (and any optional test renames such as `TestPickTrayRendersQuadrantCompoundingChanceBarsAndLintBadges` / `TestSlipPanelQuadrantAndLegBars`), since `slip-compounding-card` and `pick-dock` `.Breakdown` are already in place in `web/templates/partials.html`.
- Phase 3 will then restructure the `OPEN` branch of `slip-panel` in `web/templates/partials.html` into the single picks-first `.ui-slip-card` with `slip-compounding-card` in the footer (`border-t` instead of `border-b` when placed at the bottom of the card).

### Task 3

- Phase 3 restructures the `OPEN` branch of `slip-panel` in `web/templates/partials.html` into one unified `.ui-slip-card` with `slip-compounding-card` in the footer (`border-t` instead of `border-b` when placed after the legs), inline `data-next-strip`, overflow menu (`+ New slip`, `Manage slip`), hidden `PENDING` pills on ungraded open legs, and slump nudge / `#slip-highlights` below the ticket card.

## Files touched

- `docs/concepts/analyzer.md`
- `docs/concepts/slips.md`
- `internal/web/pick.go`
- `internal/web/pick_test.go`
- `internal/web/review.go`
- `internal/web/review_test.go`
- `internal/web/slips.go`
- `internal/web/slips_test.go`
- `web/static/app.css`
- `web/templates/partials.html`

## Run log

- Mode: 
- Checkpoints: task-2, task-3
- Verify: verify passed: gv-fix changed: docs/concepts/analyzer.md, docs/concepts/slips.md, generate changed: web/static/app.css, test 4.1s, betterleaks 0s; skipped: mod (no matching files), lint (no matching files), actionlint (no matching files), shellcheck (no matching files), hadolint (no matching files), weekly-stats-test (no matching files)
- Rounds used: 1 of 3; verify failures: 0
