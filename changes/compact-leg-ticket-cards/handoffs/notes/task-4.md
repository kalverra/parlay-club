# Task 4

## Done

- Added `.ui-ticket-single-grid` and `.ui-ticket-cell--flush` in `web/tailwind/input.css` and regenerated `web/static/app.css` via `good-vibes verify generate`.
- Migrated non-O/U `pick-line-group` rows (Spread, Moneyline, and single-option Anytime TD) in `web/templates/partials.html` onto `.ui-ticket-ou-grid` / `.ui-ticket-single-grid` with shared `pick-ticket-cell`, `pick-cell-body`, and `pick-drift-strip` helpers, plus full-width split-line, drift, combo-warning, and lazy Research drawer strips.
- Migrated `pick-option` and `pick-detail` `.Options` ("Group by Grade") onto `.ui-ticket-card` / `.ui-ticket-rows` / `.pick-grade-row.ui-ticket-row` with tinted flush cells, inline `leg-review-inline` pills, and Research drawer support, removing per-leg `implied` and `tap to ...` copy from primary buttons.
- Updated `internal/web/pick_test.go`, `internal/web/research_test.go`, and `internal/web/help_bubble_test.go` for the new ticket-card markup and added `TestPickTicketCardsForNonOULinesAnytimeTDAndGrade`.

## Deviations

None.

## Open issues

None.

## Next-phase notes

- `pick-detail` now uses `leg-review-inline` (without nested `<details>` help-bubble receipts) across all pick-board sections (`Lines`, `Players`, `TDs`, and `Group by Grade`), while `data-highlights` still uses `leg-review-pills` and per-leg `implied` text until Phase 3 migrates highlights and Research explorer cards.
- `pick-ticket-cell` and `pick-drift-strip` are available in `web/templates/partials.html` for any remaining pick-board surfaces.

## Commit

feat(web): migrate non-O/U and grade picks to ticket cards

Unify Spread, Moneyline, Anytime TD, and Group-by-Grade rows on the same
divided ticket-card layout as Over/Under props. Removing per-leg implied
copy and nested receipts from primary buttons keeps phone-width pick
rows compact and valid HTML while preserving HTMX targets and live keys.
