# Phase 3: Phase 3: Unified movement badge across pick board, open slips, and placed slips

## Done

### Task 4: Attach cached first-seen opening quotes to primary rows in `internal/board/loader.go`…

- `board.Loader` now caches `FirstSeenOddsForWeek` per week and `OddsVersion`, attaching `OpeningLine`/`OpeningPrice` to primary `board.Row`s in both `LoadWeek` and `LoadGame` (each row uses its primary book's opening quote; alt rows stay untouched).
- Added `internal/web/movement.go` with `LineMovementView` and market/unplaced builders, plus the shared `{{template "line-movement" ...}}` partial that renders directional pills and a one-tap detail disclosure with every before/after price paired through `price-chance`.
- Wired neutral `Opened → Now` movement onto pick-board rows (paired O/U line shifts on the group header, per-row line and price shifts on single-side rows) and upgraded picked board/tray drift strips to the shared movement view while keeping the one-tap **Sync line** form.
- Added board loader tests for first-seen opening attachment, caching/invalidation, per-book openings, and alt exclusion, plus pick handler tests for neutral market movement and the upgraded picked/tray movement with Hit chances.

### Task 5: Wire `{{template "line-movement" ...}}` into open slip legs and locked/placed slip legs…

- Added `buildLegMovementViews` in `internal/web/movement.go` to compare saved/original legs or viewer placement snapshots against current stored odds, preferring the placement book then the viewer's home book and falling back to the stored leg quote; split-book line moves keep `FD`/`DK` attribution and open slips include the first-seen opening quote.
- Wired `{{template "line-movement" ...}}` through `LegView.Movement` into open Co-Op and Versus leg rows, locked/placed Co-Op leg rows, revealed Versus locked tickets, and public share member rows, removing the rendered numeric `LegDriftView` pill while preserving the export card's quiet moved-leg count.
- Kept placement snapshots viewer-only (nil for viewer `0`) and hid them on the authenticated share-card preview too, so share surfaces always render the unplaced comparison.
- Updated `docs/concepts/slips.md` with the line-movement model and added open-slip, placed-perspective, and public-share redaction rendering tests in `internal/web/line_movement_test.go`.

### Phase review fix

- `savedLegQuotePoint` was folded into `legStoredQuotePoint`, which now handles both baseline and fallback use with the stored `(leg.Line, leg.Odds)` pair, so a re-synced leg no longer invents a saved quote from `original_line` plus the new line's price or keeps the "sync to update your slip" caption when it already matches the market; `original_line` still feeds the export footer's moved-leg count only.
- `buildLegMovementViews` evaluates the baseline against every candidate book quote and uses the first quote that clears the movement threshold, preserving split-book `FD`/`DK` attribution even when the preferred book still sits at the baseline.
- Placement snapshots now default their Hit chance to implied (`NoVig` false) because `hit_pct` does not persist whether it came from the fair resolver or the raw price fallback.
- Removed the write-only `PickRowView.DriftNote` and `TrayLegView.DriftNote` fields, their assignments, and the unreachable `pick-drift-strip` fallback branch, and clarified in `docs/concepts/slips.md` that the first-seen opening row is open-slip only.
- Added tests for re-synced legs, single-book moves, and the authenticated share-card preview's `hidePlacement` path, and updated the locked drift test to auto-sync after its initial badge; ran the 375px browser check in both `paper-turf` and `redzone` on the open slip, pick board, and locked placed slip with no horizontal overflow and readable disclosure text.

## Deviations

### Task 4

- Paired O/U headers show only line shifts in the neutral header; price-only shifts stay on the individual option rows so the header never duplicates or hides side-specific price moves.
- Picked-row drift strips now appear only when `EvaluateMovement` reports a meaningful move; sub-threshold vig jitter no longer renders a strip. Picked row `DriftNote` fields are kept on the view for compatibility but the template renders `Movement`.
- Opening/current chances on pick-board neutral movement use the raw implied fallback (`QuotePointFromPrice`); a fair-reference resolver is not loaded on the board path.

### Task 5

- There is no separate "final pre-kickoff quote" store: once a game starts, the last stored `odds` rows are the final pre-kickoff market, so movement compares against those rows (and falls back to the stored leg quote when no rows remain).
- Split-book attribution compares each of FanDuel and DraftKings against the movement's baseline quote directly, so a book that still quotes a moved line keeps its label even when export has no link for that leg.
- `slips.View` is the placement snapshot carrier (`View`, not `ViewerView`), and `shareCardData` drops snapshots before building movement to match public `/s/{token}` redaction.

### Phase review fix

- None.

## Open issues

### Task 4

- `LegDriftView` and locked/placed slip rendering are unchanged for Task 5; the shared view already supports `MovePerspectivePlaced`, but Task 5 still needs the placement snapshot / open-slip wiring and split-book attribution.

### Task 5

- None.

### Phase review fix

- None.

## Next-phase notes

### Task 4

- `board.Row` exposes `OpeningLine *float64` and `OpeningPrice int` (zero means no opening snapshot) from `odds_history`.
- `LineMovementView` fields: `Perspective`, `Direction`, `NumericDir`, `Moved`, `LineChanged`, `PriceOnly`, `Pill`, `PillClass`, `FromLabel`, `ToLabel`, `FromText`, `ToText`, `Caption`, `FromPriceChance`, `ToPriceChance`. Render with `{{template "line-movement" .}}`.
- Pick/tray views expose `Movement *LineMovementView`; `line-movement` is registered in `render.go` partial files for standalone rendering.
- Task 5 can reuse the partial and add a placed-snapshot builder in `internal/web/movement.go`; keep `price-chance` pairing and preserve `LegDriftView` only where split-book labels and the quiet export drift count still need it.

### Task 5

- `LineMovementView` now carries `BookNote`, `HasOpening`, `OpeningLabel`, `OpeningText`, and `OpeningPriceChance`; the shared partial renders the book note in the summary and the optional opening row in the disclosure with every price through `price-chance`.
- Live and graded templates still do not render movement badges; locked/live slips compute movement only for `OPEN`/`LOCKED` statuses and the live branch omits the badge.
- `ExportView.LegDrifts` and `mergeExportDrifts` remain only for `MovedLegCount`'s quiet "N lines moved since lock" footer note.

### Phase review fix

- Placement snapshot Hit chances render as `N% implied` unless a chance-source column is added later; `hit_pct` alone cannot prove a de-vigged chance.
- `original_line` remains for `MovedLegCount`'s quiet export note, not for movement badge baselines.

## Files touched

- `docs/concepts/slips.md`
- `docs/llms.txt`
- `internal/board/board.go`
- `internal/board/loader.go`
- `internal/board/loader_test.go`
- `internal/web/export.go`
- `internal/web/export_test.go`
- `internal/web/line_movement_test.go`
- `internal/web/live.go`
- `internal/web/movement.go`
- `internal/web/pick.go`
- `internal/web/pick_test.go`
- `internal/web/render.go`
- `internal/web/slips.go`
- `internal/web/slips_test.go`
- `internal/web/slips_unit_test.go`
- `web/static/app.css`
- `web/templates/partials.html`

## Run log

- Mode: 
- Checkpoints: task-4, task-5, phase-3-review-2, phase-3-review-3
- Verify: verify passed: gv-fix reused, changed: docs/concepts/slips.md, generate 500ms, mod 0s, lint reused, test reused, betterleaks 100ms; skipped: actionlint (no matching files), shellcheck (no matching files), hadolint (no matching files), weekly-stats-test (no matching files)
- Rounds used: 3 of 3; verify failures: 1
