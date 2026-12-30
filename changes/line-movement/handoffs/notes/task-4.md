## Done

- `board.Loader` now caches `FirstSeenOddsForWeek` per week and `OddsVersion`, attaching `OpeningLine`/`OpeningPrice` to primary `board.Row`s in both `LoadWeek` and `LoadGame` (each row uses its primary book's opening quote; alt rows stay untouched).
- Added `internal/web/movement.go` with `LineMovementView` and market/unplaced builders, plus the shared `{{template "line-movement" ...}}` partial that renders directional pills and a one-tap detail disclosure with every before/after price paired through `price-chance`.
- Wired neutral `Opened → Now` movement onto pick-board rows (paired O/U line shifts on the group header, per-row line and price shifts on single-side rows) and upgraded picked board/tray drift strips to the shared movement view while keeping the one-tap **Sync line** form.
- Added board loader tests for first-seen opening attachment, caching/invalidation, per-book openings, and alt exclusion, plus pick handler tests for neutral market movement and the upgraded picked/tray movement with Hit chances.

## Deviations

- Paired O/U headers show only line shifts in the neutral header; price-only shifts stay on the individual option rows so the header never duplicates or hides side-specific price moves.
- Picked-row drift strips now appear only when `EvaluateMovement` reports a meaningful move; sub-threshold vig jitter no longer renders a strip. Picked row `DriftNote` fields are kept on the view for compatibility but the template renders `Movement`.
- Opening/current chances on pick-board neutral movement use the raw implied fallback (`QuotePointFromPrice`); a fair-reference resolver is not loaded on the board path.

## Open issues

- `LegDriftView` and locked/placed slip rendering are unchanged for Task 5; the shared view already supports `MovePerspectivePlaced`, but Task 5 still needs the placement snapshot / open-slip wiring and split-book attribution.

## Next-phase notes

- `board.Row` exposes `OpeningLine *float64` and `OpeningPrice int` (zero means no opening snapshot) from `odds_history`.
- `LineMovementView` fields: `Perspective`, `Direction`, `NumericDir`, `Moved`, `LineChanged`, `PriceOnly`, `Pill`, `PillClass`, `FromLabel`, `ToLabel`, `FromText`, `ToText`, `Caption`, `FromPriceChance`, `ToPriceChance`. Render with `{{template "line-movement" .}}`.
- Pick/tray views expose `Movement *LineMovementView`; `line-movement` is registered in `render.go` partial files for standalone rendering.
- Task 5 can reuse the partial and add a placed-snapshot builder in `internal/web/movement.go`; keep `price-chance` pairing and preserve `LegDriftView` only where split-book labels and the quiet export drift count still need it.

## Commit

feat(board): show pick-board line movement

Opening quotes now survive in `odds_history`, so the pick board can tell friends how far a line has moved since it first opened. Picked rows and tray legs share one perspective-aware badge with both prices paired to their Hit chances, while keeping the one-tap Sync line path.
