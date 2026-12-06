# Task 1 Notes

## Done

- Added `.ui-ticket-card`, `.ui-ticket-header`, `.ui-ticket-rows`, `.ui-ticket-row`, `.ui-ticket-ou-grid`, `.ui-ticket-cell`, and semantic cell-tint modifiers (`--good`, `--fair`, `--ripoff`, `--picked`) in `web/tailwind/input.css`, sharing card/border/shadow styling across `paper-turf`, `redzone`, and `almanac`.
- Added the non-interactive `leg-review-inline` partial in `web/templates/partials.html` with `data-leg-review`, `data-chance-pill`, and `data-value-pill` hooks suitable for use inside `<button>` cells.
- Added the delegated `[data-ticket-research-toggle]` click handler in `web/static/app.js` to toggle `aria-expanded` and `hidden` on sibling `[data-bet-preview-drawer]` containers.
- Regenerated `web/static/app.css` via `good-vibes verify generate` and added `TestTicketCardClassesCompiled` in `web/embed_test.go`.

## Deviations

None.

## Open issues

None.

## Next-phase notes

- `leg-review-inline` expects a `LegReviewView` context (`.Hit` and `.Value`), matching `leg-review-pills`.
- `[data-ticket-research-toggle]` looks up the nearest `.pick-line-group` or `.ui-ticket-row` ancestor and toggles `hidden` on its `[data-bet-preview-drawer]` child.

## Commit

feat(web): add shared ticket-card CSS, inline review, and research toggle

Introduce the shared divided ticket-card primitives, non-interactive button-safe review partial, and delegated research drawer toggle so upcoming leg-surface migrations can share consistent layout and theme behavior.
