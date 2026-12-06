# Task 3

## Done

- Migrated `pick-detail` `.Lines` and `.Players` sections in `web/templates/partials.html` to `.ui-ticket-card` + `.ui-ticket-rows` containers with `.ui-ticket-header` for player identity.
- Migrated paired O/U `pick-line-group` and `pick-ou-option` rows to the 3-column `.ui-ticket-ou-grid` layout with Col 1 market/line + `data-ticket-research-toggle` button, Cols 2-3 tinted `.ui-ticket-cell` buttons (`--good`, `--fair`, `--ripoff`, `--picked`) embedding `leg-review-inline`, and no per-leg `implied` text on primary buttons.
- Hoisted split-book badges, drift notices (`Sync line`), combo warnings, and the lazy `[data-bet-preview-drawer]` / `[data-bet-preview-body]` container into full-width sub-strips below `.ui-ticket-ou-grid`.
- Added `.ui-ticket-rows > .pick-line-group` divider rules in `web/tailwind/input.css`, regenerated `web/static/app.css`, and updated assertions in `internal/web/pick_test.go` and `internal/web/research_test.go`.

## Deviations

- Styled `.ui-ticket-rows > .pick-line-group` in `web/tailwind/input.css` alongside `.ui-ticket-row` instead of adding `ui-ticket-row` to the `class` attribute of `.pick-line-group`, preserving exact `class="pick-line-group"` matches in existing pick and player tests.

## Open issues

None.

## Next-phase notes

- `pick-line-group` keeps `class="pick-line-group"` and currently wraps the `not .IsOU` branch in `<div class="p-3">` so non-O/U game lines keep their spacing inside `.ui-ticket-rows` until Task 4 migrates `pick-option` and Anytime TD rows.

## Commit

feat(web): migrate pick-detail O/U rows to divided ticket cards

Paired Over/Under markets on the pick board previously stacked separate
rounded buttons with per-leg implied text and nested disclosures, taking
excess vertical space on phones. Moving them onto 3-column divided
ticket-card rows with semantic price-tag tints, inline review spans, and
full-width sub-strips fits more markets per screen while keeping HTMX
swaps and live-key updates intact.
