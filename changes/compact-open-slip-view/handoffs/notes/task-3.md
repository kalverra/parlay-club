## Done

- Verified `slip-compounding-card` and `pick-dock` `.Breakdown` wiring in `web/templates/partials.html` along with matching assertions in `internal/web/pick_test.go` and `internal/web/slips_test.go` (already updated in Task 2).
- Replaced `shrink-0` with `min-w-[4px]` on the staircase bar element in `web/templates/partials.html` so wide bars (`75%+`) shrink instead of pushing the tip percentage and `← now` label past the right edge on narrow phone viewports.
- Updated `docs/concepts/analyzer.md` to replace quadrant SVG, numbered badge, and Hit/Payout mini-bar descriptions with the **Hit chance by legs** staircase across slip panel and pick tray, and updated the stale risk-vote default note to state omitted `risk` defaults to **Balanced**.
- Updated `docs/concepts/slips.md` to replace quadrant SVG, numbered badge, and Hit/Payout bar descriptions with the **Hit chance by legs** staircase on the hub and pick tray.
- Verified `good-vibes docs lint` passes with 0 errors and targeted `internal/web` tests pass (`go test -short ./internal/web -run 'TestPickTray|TestPickDock|TestSlipPanelQuadrant|TestSlipRiskVoteRemoved'`).

## Deviations

- Task 2 had already swapped `slip-quadrant-card` / `leg-chance-bars` for `slip-compounding-card`, updated `pick-dock` to `.Breakdown`, and updated `internal/web/pick_test.go` and `internal/web/slips_test.go` to keep the suite green. This task focused on the bar overflow guard and updating `docs/concepts/analyzer.md` and `docs/concepts/slips.md`.

## Open issues

None.

## Next-phase notes

- Phase 3 restructures the `OPEN` branch of `slip-panel` in `web/templates/partials.html` into one unified `.ui-slip-card` with `slip-compounding-card` in the footer (`border-t` instead of `border-b` when placed after the legs), inline `data-next-strip`, overflow menu (`+ New slip`, `Manage slip`), hidden `PENDING` pills on ungraded open legs, and slump nudge / `#slip-highlights` below the ticket card.
