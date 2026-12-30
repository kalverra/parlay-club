# Phase 4: Phase 4: The shared ticket

## Done

### Task 10: Add `ticketLegs` and fill `TicketView` from it: the ticket's legs with owner names…

- Added `ticketLegs`, returning every visible leg on Co-Op and the viewer's own legs on Versus regardless of reveal, with unit tests for a draft, solo, Co-Op, and unrevealed/revealed Versus slip.
- Filled `TicketView` from `ticketLegs`: tiles carry owner names and `Mine`, the whole-ticket chance/price/profit and implied flag come from the ticket scope, and `Shared`, `TheirsChance`, `TheirsPrice`, and `ShowEffect` come from the ticket's non-viewer legs.
- Rendered the bar tiles from `Ticket.TileLegs` / `Ticket.Hidden` and added the without-yours line (`Ticket.EffectLine`) to both the bar and the sheet hero.
- Updated the Co-Op dock fixture test to assert whole-ticket tiles, numbers, and the without-yours line on both surfaces, and adjusted the tile-cap test to `TicketView`.

### Task 11: Mark a teammate's tile with their name and a distinct border, and make the ladder…

- Marked teammate tiles on the dock with the owner's name (`data-dock-tile-owner`) and a distinct dashed `ui-dock-tile--theirs` border styled for every theme.
- Scoped the tray ladder disclosure on shared slips with a `your own legs` note (`data-tray-ladder-scope`) while keeping solo ladders unchanged.
- Added `TestPickCoOpDockMarksTeammateTilesAndSheetScopesLadder`, a Co-Op handler fixture covering the bar's teammate tile and whole-ticket effect line plus the sheet's viewer-scoped ladder and leg rows; kept `pick_versus_test.go` green.
- Updated the Co-Op dock, tray, and ladder paragraphs in `docs/concepts/slips.md`, and asserted the new dock modifier styles compile in `web/embed_test.go`.

### Task 12: Update the Co-Op paragraphs in `docs/concepts/slips.md`.

- Clarified the Co-Op dock and tray paragraph in `docs/concepts/slips.md`: the tiles and hero cover the whole shared ticket while the sheet's leg rows stay the viewer's own, and an empty ticket shows the empty-state copy.
- Updated the construction linter paragraph to match the tray: only findings naming a viewer leg appear, with yellow findings as slip-wide heads-up lines and red/green findings under their leg rows.

### Phase review fix

- Worded the dock button's accessible name as `legs on the ticket` on shared slips and appended the without-yours effect line when it shows, updating the Co-Op assertion.
- Removed the redundant `stakeLabel` parameter from `buildTicketView`; it now formats `StakeLabel` from `previewStake` beside the profit.
- Dropped the duplicate overflow assertion in `TestDockTileCapAndOverflow` and pinned `TicketView.Hidden` directly.
- Added a Co-Op handler test with only a teammate's legs asserting no dock or tray effect line, plus a `buildTicketView` table test for zero, one, and all viewer legs.

## Deviations

### Task 10

- Added `ID` to `TicketLegView` so the dock's existing `data-dock-tile` hook can keep identifying each tile.
- Extracted the ticket construction out of `dockFrom` into `buildTicketView` to stay under the cyclomatic-complexity lint limit, and moved the price-guard allowlist entry to that function.
- Built the effect line in `TicketView.EffectLine` rather than printing `.Ticket.Price` directly in the templates, keeping the template price guard intact while using the shared `Ticket` fields.
- Added a `:has(.ui-dock-effect)` grid row in `input.css` so the effect line sits above the tiles without leaving an empty gap when absent.

### Task 11

- None.

### Task 12

- Task 11 had already rewritten the main Co-Op dock, tray, and ladder paragraph; this task tightened its shared-ticket wording and fixed the remaining stale tray-linter sentence.

## Open issues

### Task 10

- None.

### Task 11

- None.

### Task 12

- None.

## Next-phase notes

### Task 10

- Task 11 still owns marking teammate tiles with their owner name and a distinct border, the shared-slip ladder disclosure wording, a dedicated Co-Op bar/sheet handler fixture, and the Co-Op paragraphs in `docs/concepts/slips.md`.
- `Ticket.Legs`, `OwnerName`, and `Mine` are now populated from `ticketLegs`; the dock tile loop reads `Ticket.TileLegs` and `Ticket.Hidden`.
- `Ticket.Shared` means teammate legs are on the ticket; `ShowEffect` is true only when the viewer also has legs and both their chance and the ticket chance are present.

### Task 11

- Phase 5 still owns the single `Save slip` action, removing `commit-draft` from the allowlist, making `commitDraft` always commit locked, and updating the Draft slip entries in `GLOSSARY.md`, `docs/concepts/slips.md`, and `docs/reference/routes.md`.

### Task 12

- Phase 5 still owns the single `Save slip` action, removing `commit-draft` from the allowlist, making `commitDraft` always commit locked, and updating the Draft slip entries in `GLOSSARY.md`, `docs/concepts/slips.md`, and `docs/reference/routes.md`.

### Phase review fix

- The draft tray still has the two-save controls (`commit-draft-lock` and `commit-draft`) and `Clear draft`; the later draft phase replaces them with one `Save slip` action.

## Files touched

- `docs/concepts/slips.md`
- `internal/web/pick.go`
- `internal/web/pick_test.go`
- `internal/web/pick_ticket.go`
- `internal/web/pick_ticket_test.go`
- `internal/web/pick_tiles.go`
- `internal/web/pick_tiles_test.go`
- `internal/web/template_price_guard_test.go`
- `web/embed_test.go`
- `web/static/app.css`
- `web/tailwind/input.css`
- `web/templates/partials.html`

## Run log

- Mode: 
- Checkpoints: task-10, task-11, task-12, phase-4-review-2
- Verify: verify passed: gv-fix 200ms, generate 500ms, mod 0s, lint changed: internal/web/pick_test.go, internal/web/pick_ticket_test.go, test 8.4s, betterleaks 100ms; skipped: actionlint (no matching files), shellcheck (no matching files), hadolint (no matching files), weekly-stats-test (no matching files)
- Rounds used: 2 of 3; verify failures: 0
