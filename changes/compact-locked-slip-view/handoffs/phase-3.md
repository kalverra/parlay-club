# Phase 3: Phase 3: Consolidate the pre-kickoff locked slip into a single unified ticket card

## Done

### Task 4: Restructure `web/templates/slip.html` and `web/templates/partials.html` for…

- Restructured `web/templates/slip.html` and `web/templates/partials.html` for `Status == LOCKED && !LiveMode`, moving `[data-sibling-switcher]` above the unified `.ui-slip-card`, omitting the `NEXT: Ready to place` banner, and organizing the card with hairline dividers.
- Added the `⋯` overflow menu (`[data-slip-overflow]`) in the locked header for `Reopen to edit` (preserving `hx-confirm`) and `Manage slip`, plus the inline summary strip (combined odds, compact `Parlay grade` pill with expandable receipt, `Sweat pacing` pill, and Construction linter rows when present) and decluttered member leg rows (hiding pre-kickoff `PENDING` and cross-slip `+ Add`).
- Embedded `#slip-export` as the shaded bottom footer inside `#slip-panel` via `ExportView.Inline` (populated in `renderPanel` as well as `renderSlip` and `exportView`), rendering side-by-side book buttons + `Copy slip as text` when `AllBooksCombined` is true and omitting duplicate `hx-trigger="slip-updated from:body"` on the inline variant.
- Updated `internal/web/slips_test.go`, `internal/web/next_test.go`, `internal/web/export_test.go`, and `docs/concepts/slips.md`.

## Deviations

None.

## Open issues

None.

## Next-phase notes

None.

## Files touched

- `docs/concepts/slips.md`
- `internal/web/export.go`
- `internal/web/export_test.go`
- `internal/web/next_test.go`
- `internal/web/slips.go`
- `internal/web/slips_test.go`
- `web/static/app.css`
- `web/templates/partials.html`
- `web/templates/slip.html`

## Run log

- Mode: 
- Checkpoints: task-4
- Verify: verify passed: gv-fix changed: docs/concepts/slips.md, generate 11s, lint reused, changed: internal/web/slips_test.go, test 400ms; skipped: actionlint (no matching files)
- Rounds used: 1 of 3; verify failures: 0
