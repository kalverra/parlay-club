# Phase 1: Phase 1: Bar tiles as one control

## Done

### Task 1: Add the tile label helper and the `TileTop`, `TileLine`, `OwnerName`, and `Mine` fields…

- Added `tileLabels` in `internal/web/pick_tiles.go` to derive a tile's short top and line from a leg's own columns and the market catalog.
- Added `TileTop`, `TileLine`, `OwnerName`, and `Mine` to `TrayLegView`, and populated `TileTop`, `TileLine`, and `Mine` in `buildTrayLegs`.
- Added table-driven unit tests in `internal/web/pick_tiles_test.go` for team, player, spread, moneyline, alt-line, multi-touchdown alt, no-player, short-label fallback, and suffix cases.

### Task 2: Rebuild `pick-dock` as one button holding the grabber, the tiles grid with its six-cell…

- Rebuilt `pick-dock` as one `ui-dock-bar` button holding the grabber, a capped tile grid with an overflow tile, the stub's chance, price, stake label, and profit, and the cues.
- Moved the heads-up dots beside the stub's chance, kept boost rule chips and the Versus target line as spans inside the button, and removed the chance gauge, bar, and factor-dot container.
- Added `PickDockView.TileLegs` and `TileOverflow` in `internal/web/pick_tiles.go` to cap the grid at six cells, with unit tests at 3, 6, 7, and 20 legs.
- Added `TestPickDockHasOneActingControl` in `internal/web/pick_test.go` to walk the rendered dock and allow only the bar button as an acting element.
- Updated existing dock assertions in `pick_test.go`, `draft_slips_test.go`, `featured_shelf_mount_test.go`, and `starter_bases_pick_test.go` to the tile and stub markup.

### Task 3: Reserve the bar's height on `#content` through `--dock-reserve` with its worst-case…

- Added the `--dock-reserve` fallback and the phone `#content:has(.ui-pick-page)` padding rule in `input.css`; wide pick/build pages dropped the fixed `8.5rem` base padding while keeping the `lg` wide padding.
- Added a `ResizeObserver` in `app.js` that writes `--dock-reserve` from the dock bar height, tab bar height when present, and one rem, wired on first load, HTMX swaps/OOB swaps, and window resize.
- Added the dock component styles: bar grid with grabber, capped three-column tiles, ticket stub, cues, empty state, and a desktop in-flow layout without the grabber.
- Updated the dock tests in `pick_test.go`, `draft_slips_test.go`, `pick_boost_test.go`, and the static/layout/embed tests to assert tile/stub markup, the overflow tile, the reserve script contract, the CSS fallback/rule, and compiled dock classes.
- Updated the dock and pick-board reserve paragraphs in `docs/concepts/slips.md`.

### Phase review fix

- Keyed the `--dock-reserve` rule to `#content:has(.ui-pick-dock)` instead of `.ui-pick-page`, so pages with a dock (`player.html`) reserve its height and pages without one keep the normal padding; updated the two `web/embed_test.go` assertions.
- Added `min-height: 2.75rem` to `.ui-dock-bar` and asserted the compiled rule in `web/embed_test.go` alongside the other tap-floor checks.
- Asserted the dock's full accessible name (leg count, implied chance, profit) in `TestPickDockShowsTheCombinedPriceOfYourLegs`.
- Corrected the dock paragraph in `docs/concepts/slips.md` to say tiles cover each of the viewer's legs.
- Updated the `GET /slips/{id}/pick/dock` description in `docs/reference/routes.md` to the tile grid, stub, and boost/Versus cues.

## Deviations

### Task 1

- Player props also carry a `Team` column, so `tileLabels` prefers the player's last name whenever `PlayerName` is set and falls back to the team abbreviation. Taking the team first would print the team on every prop tile.
- Multi-touchdown `ANYTIME_TD` alt lines use `db.MultiTDLabel` (`2+ TDs`) instead of a side code plus raw line.

### Task 2

- The stub prints the chance and price through the shared `price-chance` partial rather than a raw `CombinedPriceChance.Price` field, because the template price guard forbids printing a price outside that partial. The profit line still carries the stake label from `ProfitPreview`.
- `tileLine` now normalizes the legacy `MONEYLINE` market alias to the `ML` short label, which the draft tile fixture exposed; a unit test covers it.

## Open issues

### Task 2

- None.

### Task 3

- The player-lines page also renders `pick-dock` but is not `Page.Wide` or `.ui-pick-page`; it keeps the old `8.5rem` main padding plus its own `pb-24` rather than `--dock-reserve`.
- The manual 360px pass with and without the tab bar was not run here; automated tests cover the markup and CSS contracts.

## Next-phase notes

### Task 1

- `TrayLegView.OwnerName` is still empty and `Mine` is true for every current tray leg because `buildTrayLegs` only receives `view.Mine`; Phase 4 can fill owner names when the ticket scope adds teammates' legs.
- The dock template does not consume `TileTop` or `TileLine` until the next task.

### Task 2

- The dock's bar styles and `--dock-reserve` sizing are not added yet; the next task owns the component styles, the content reserve, and the remaining dock test/docs updates.
- Phase 2 can replace the stub's `CombinedPriceChance`/`ProfitPreview` data with `TicketView` and add the `data-payout` hooks; the current stub keeps `data-dock-payout` and `data-dock-stake` as temporary hooks.
- `TrayLegView.OwnerName` still renders nothing on tiles; Phase 4 adds teammate names and the distinct border.

### Task 3

- Phase 2 can add the `Ticket` and `data-payout` hooks; the stub still uses temporary `data-dock-payout` / `data-dock-stake` hooks and `CombinedPriceChance` / `ProfitPreview`.
- `--dock-reserve` re-measures after outerHTML and OOB dock swaps through `observeDockReserve()`, so later stub changes only need to keep `.ui-dock-bar` intact.
- Component styles include `.ui-dock-effect` ready for Phase 4's without-yours line.
- `docs/concepts/slips.md` now describes the bar as tiles plus stub; later phases should leave that wording and extend it for the sheet changes.

### Phase review fix

- The dock reserve selector now follows `.ui-pick-dock`, so any new surface that renders the dock automatically reserves the measured height at phone/tablet width.
- `.ui-dock-bar` has a 2.75rem minimum height in the component CSS; later sheet work should reuse the existing tap-floor rule.

## Files touched

- `docs/concepts/slips.md`
- `docs/reference/routes.md`
- `internal/web/draft_slips_test.go`
- `internal/web/featured_shelf_mount_test.go`
- `internal/web/layout_test.go`
- `internal/web/pick.go`
- `internal/web/pick_boost_test.go`
- `internal/web/pick_test.go`
- `internal/web/pick_tiles.go`
- `internal/web/pick_tiles_test.go`
- `internal/web/starter_bases_pick_test.go`
- `internal/web/static_test.go`
- `web/embed_test.go`
- `web/static/app.css`
- `web/static/app.js`
- `web/tailwind/input.css`
- `web/templates/layout.html`
- `web/templates/partials.html`

## Run log

- Mode: 
- Checkpoints: task-1, task-2, task-3, phase-1-review-2
- Verify: verify passed: gv-fix changed: docs/concepts/slips.md, generate 500ms, mod 0s, lint 4.6s, test 8.9s, betterleaks 100ms; skipped: actionlint (no matching files), shellcheck (no matching files), hadolint (no matching files), weekly-stats-test (no matching files)
- Rounds used: 2 of 3; verify failures: 0
