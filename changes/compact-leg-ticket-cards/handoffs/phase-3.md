# Phase 3: Phase 3: Board highlights, suggested parlays, and Research explorer

## Done

### Task 5: Migrate board highlights (`data-highlight-leg`), suggested parlay leg lists…

- Migrated board highlights (`data-highlight-leg`) and suggested parlay leg lists (`data-highlight-parlay`) in `web/templates/partials.html` into `.ui-ticket-card` / `.ui-ticket-rows` / `.ui-ticket-row` via a shared `highlight-leg-row` helper, keeping `+ Add`, `Add all`, split-book badges, combined parlay implied chance, and inline `bet-research-control` previews intact.
- Migrated Research explorer bet cards in `web/templates/partials.html` into a divided `.ui-ticket-card` > `.ui-ticket-rows` feed with tinted right-hand odds/review cells (`ui-ticket-cell--good`, `--fair`, `--ripoff`), `+ Add`, split-book badges, and full-width `Why this line?` drawers, while removing per-leg `implied` text from the primary row.
- Regenerated `web/static/app.css` via `good-vibes verify generate`.
- Updated `internal/web/research_test.go` and `internal/web/pick_test.go` (including `TestHighlightsStripTicketCardAndParlayLayout`) to assert divided ticket-card markup, cell tints, preserved `CombinedImplied` on suggested parlays, and omission of per-leg `implied` text.

## Deviations

None.

## Open issues

None.

## Next-phase notes

### Task 5

- Phase 4 can migrate `#slip-panel`, `#pick-tray`, and `data-share-leg` onto `.ui-ticket-rows` and remove per-leg `implied` text from those remaining leg lists while keeping combined parlay implied chance on slip totals and dock.

## Files touched

- `internal/web/pick_test.go`
- `internal/web/research_test.go`
- `web/static/app.css`
- `web/templates/partials.html`

## Run log

- Mode: 
- Checkpoints: task-5
- Verify: verify passed: generate reused, lint reused, test reused; skipped: gv-fix (no matching files), actionlint (no matching files)
- Rounds used: 1 of 2; verify failures: 0
