# Phase 4: Phase 4: Slip legs, pick tray, and shared slip

## Done

### Task 6: Migrate slip leg lists (`#slip-panel`), pick tray (`#pick-tray`), and public shared…

- Migrated `#slip-panel` live game leg lists and member leg lists in `web/templates/partials.html` to `.ui-ticket-rows` / `.ui-ticket-row` inside flush `.ui-slip-card` containers, removing per-leg `implied` text and its per-leg help bubble while keeping combined parlay implied chance on slip totals.
- Migrated `#pick-tray` leg lists in `web/templates/partials.html` to `.ui-ticket-rows` / `.ui-ticket-row`, keeping combined parlay implied chance on `#pick-dock`.
- Migrated public shared slip leg lists (`data-share-leg`) in `web/templates/partials.html` (both live and non-live views) to `.ui-ticket-rows` / `.ui-ticket-row` and removed per-leg `implied` text.
- Updated `internal/web/slips_test.go`, `internal/web/pick_test.go`, `internal/web/share_test.go`, and `internal/web/analyzer_test.go`, and regenerated `web/static/app.css`.

## Deviations

None.

## Open issues

None.

## Next-phase notes

### Task 6

All phases of `compact-leg-ticket-cards` are complete.

## Files touched

- `internal/web/analyzer_test.go`
- `internal/web/pick_test.go`
- `internal/web/share_test.go`
- `internal/web/slips_test.go`
- `web/static/app.css`
- `web/templates/partials.html`

## Run log

- Mode: 
- Checkpoints: task-6
- Verify: verify passed: generate reused, lint reused, test reused; skipped: gv-fix (no matching files), actionlint (no matching files)
- Rounds used: 1 of 2; verify failures: 0
