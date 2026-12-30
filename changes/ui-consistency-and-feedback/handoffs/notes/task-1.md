# Task 1 notes

## Done

- Switched page-canvas text in `pickem.html`, `recap.html` (including `#recap-share-card`), `research_bet.html` section headings, and `live-panel` in `partials.html` from `text-ink`/`text-ink-muted`/`text-ink-subtle` to `text-page-ink`/`text-page-muted`.
- Replaced ad-hoc card wrappers in `pickem.html` (`pickem-to-slip` banner), `pick-boost-bar`, and `pick-detail-empty` with `.ui-card`.
- Added `internal/web/contrast_test.go` with rendered HTML tests asserting page ink classes on the four views and `.ui-card` usage on the three wrappers.
- Regenerated CSS with `go generate ./...`; `go test -short ./...` passes.

## Deviations

None.

## Open issues

None.

## Next-phase notes

- `pick-detail-empty` now uses `ui-card border-dashed p-4 text-sm text-ink-muted` instead of the prior chrome-tinted placeholder; later phases should preserve the `.ui-card` wrapper when restyling.
- `pick-boost-bar` inner panel now uses `.ui-card mt-2 space-y-3 p-3 shadow-sm`; the boost summary chip remains a filter chip until the shared `.ui-chip` task.
- Existing `text-page-ink`/`text-page-muted` utilities were already compiled in `web/static/app.css`, so regeneration produced no CSS diff for this task.

## Commit

fix(templates): use page ink on page canvas

Page-canvas headings and share cards inherited surface ink tokens, which disappear against dark page backgrounds. Ad-hoc card wrappers now use the shared `.ui-card` primitive so later surface styling stays consistent.
