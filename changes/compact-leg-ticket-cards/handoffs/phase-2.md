# Phase 2: Phase 2: Pick board ticket cards (player props, game lines, Anytime TD)

## Done

### Task 3: Migrate `pick-detail` player cards and paired O/U `pick-line-group` / `pick-ou-option`…

- Migrated `pick-detail` `.Lines` and `.Players` sections in `web/templates/partials.html` to `.ui-ticket-card` + `.ui-ticket-rows` containers with `.ui-ticket-header` for player identity.
- Migrated paired O/U `pick-line-group` and `pick-ou-option` rows to the 3-column `.ui-ticket-ou-grid` layout with Col 1 market/line + `data-ticket-research-toggle` button, Cols 2-3 tinted `.ui-ticket-cell` buttons (`--good`, `--fair`, `--ripoff`, `--picked`) embedding `leg-review-inline`, and no per-leg `implied` text on primary buttons.
- Hoisted split-book badges, drift notices (`Sync line`), combo warnings, and the lazy `[data-bet-preview-drawer]` / `[data-bet-preview-body]` container into full-width sub-strips below `.ui-ticket-ou-grid`.
- Added `.ui-ticket-rows > .pick-line-group` divider rules in `web/tailwind/input.css`, regenerated `web/static/app.css`, and updated assertions in `internal/web/pick_test.go` and `internal/web/research_test.go`.

### Task 4: Migrate non-O/U game lines (Spread, Moneyline, Team Total) and single-option sections…

- Added `.ui-ticket-single-grid` and `.ui-ticket-cell--flush` in `web/tailwind/input.css` and regenerated `web/static/app.css` via `good-vibes verify generate`.
- Migrated non-O/U `pick-line-group` rows (Spread, Moneyline, and single-option Anytime TD) in `web/templates/partials.html` onto `.ui-ticket-ou-grid` / `.ui-ticket-single-grid` with shared `pick-ticket-cell`, `pick-cell-body`, and `pick-drift-strip` helpers, plus full-width split-line, drift, combo-warning, and lazy Research drawer strips.
- Migrated `pick-option` and `pick-detail` `.Options` ("Group by Grade") onto `.ui-ticket-card` / `.ui-ticket-rows` / `.pick-grade-row.ui-ticket-row` with tinted flush cells, inline `leg-review-inline` pills, and Research drawer support, removing per-leg `implied` and `tap to ...` copy from primary buttons.
- Updated `internal/web/pick_test.go`, `internal/web/research_test.go`, and `internal/web/help_bubble_test.go` for the new ticket-card markup and added `TestPickTicketCardsForNonOULinesAnytimeTDAndGrade`.

## Deviations

### Task 3

- Styled `.ui-ticket-rows > .pick-line-group` in `web/tailwind/input.css` alongside `.ui-ticket-row` instead of adding `ui-ticket-row` to the `class` attribute of `.pick-line-group`, preserving exact `class="pick-line-group"` matches in existing pick and player tests.

## Open issues

None.

## Next-phase notes

### Task 3

- `pick-line-group` keeps `class="pick-line-group"` and currently wraps the `not .IsOU` branch in `<div class="p-3">` so non-O/U game lines keep their spacing inside `.ui-ticket-rows` until Task 4 migrates `pick-option` and Anytime TD rows.

### Task 4

- `pick-detail` now uses `leg-review-inline` (without nested `<details>` help-bubble receipts) across all pick-board sections (`Lines`, `Players`, `TDs`, and `Group by Grade`), while `data-highlights` still uses `leg-review-pills` and per-leg `implied` text until Phase 3 migrates highlights and Research explorer cards.
- `pick-ticket-cell` and `pick-drift-strip` are available in `web/templates/partials.html` for any remaining pick-board surfaces.

## Files touched

- `internal/web/help_bubble_test.go`
- `internal/web/pick_test.go`
- `internal/web/research_test.go`
- `web/static/app.css`
- `web/tailwind/input.css`
- `web/templates/partials.html`

## Run log

- Mode: 
- Checkpoints: task-3, task-4
- Verify: verify passed: generate reused, lint reused, test reused; skipped: gv-fix (no matching files), actionlint (no matching files)
- Rounds used: 1 of 2; verify failures: 0
