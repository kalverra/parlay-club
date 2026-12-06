# Task 6

## Done

- Migrated `#slip-panel` live game leg lists and member leg lists in `web/templates/partials.html` to `.ui-ticket-rows` / `.ui-ticket-row` inside flush `.ui-slip-card` containers, removing per-leg `implied` text and its per-leg help bubble while keeping combined parlay implied chance on slip totals.
- Migrated `#pick-tray` leg lists in `web/templates/partials.html` to `.ui-ticket-rows` / `.ui-ticket-row`, keeping combined parlay implied chance on `#pick-dock`.
- Migrated public shared slip leg lists (`data-share-leg`) in `web/templates/partials.html` (both live and non-live views) to `.ui-ticket-rows` / `.ui-ticket-row` and removed per-leg `implied` text.
- Updated `internal/web/slips_test.go`, `internal/web/pick_test.go`, `internal/web/share_test.go`, and `internal/web/analyzer_test.go`, and regenerated `web/static/app.css`.

## Deviations

None.

## Open issues

None.

## Next-phase notes

All phases of `compact-leg-ticket-cards` are complete.
