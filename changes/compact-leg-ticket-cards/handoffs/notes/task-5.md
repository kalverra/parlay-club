# Task 5

## Done

- Migrated board highlights (`data-highlight-leg`) and suggested parlay leg lists (`data-highlight-parlay`) in `web/templates/partials.html` into `.ui-ticket-card` / `.ui-ticket-rows` / `.ui-ticket-row` via a shared `highlight-leg-row` helper, keeping `+ Add`, `Add all`, split-book badges, combined parlay implied chance, and inline `bet-research-control` previews intact.
- Migrated Research explorer bet cards in `web/templates/partials.html` into a divided `.ui-ticket-card` > `.ui-ticket-rows` feed with tinted right-hand odds/review cells (`ui-ticket-cell--good`, `--fair`, `--ripoff`), `+ Add`, split-book badges, and full-width `Why this line?` drawers, while removing per-leg `implied` text from the primary row.
- Regenerated `web/static/app.css` via `good-vibes verify generate`.
- Updated `internal/web/research_test.go` and `internal/web/pick_test.go` (including `TestHighlightsStripTicketCardAndParlayLayout`) to assert divided ticket-card markup, cell tints, preserved `CombinedImplied` on suggested parlays, and omission of per-leg `implied` text.

## Deviations

None.

## Open issues

None.

## Next-phase notes

- Phase 4 can migrate `#slip-panel`, `#pick-tray`, and `data-share-leg` onto `.ui-ticket-rows` and remove per-leg `implied` text from those remaining leg lists while keeping combined parlay implied chance on slip totals and dock.

## Commit

feat(web): use divided ticket rows for highlights and research

Board highlights, suggested parlay legs, and Research explorer cards now share the compact divided ticket-card layout and drop per-leg implied percentages from primary rows. This reduces card clutter on phone screens while keeping combined parlay implied odds and inline Research previews accessible.
