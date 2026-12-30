# Task 3 handoff

## Done

- Added the `--dock-reserve` fallback and the phone `#content:has(.ui-pick-page)` padding rule in `input.css`; wide pick/build pages dropped the fixed `8.5rem` base padding while keeping the `lg` wide padding.
- Added a `ResizeObserver` in `app.js` that writes `--dock-reserve` from the dock bar height, tab bar height when present, and one rem, wired on first load, HTMX swaps/OOB swaps, and window resize.
- Added the dock component styles: bar grid with grabber, capped three-column tiles, ticket stub, cues, empty state, and a desktop in-flow layout without the grabber.
- Updated the dock tests in `pick_test.go`, `draft_slips_test.go`, `pick_boost_test.go`, and the static/layout/embed tests to assert tile/stub markup, the overflow tile, the reserve script contract, the CSS fallback/rule, and compiled dock classes.
- Updated the dock and pick-board reserve paragraphs in `docs/concepts/slips.md`.

## Deviations

None.

## Open issues

- The player-lines page also renders `pick-dock` but is not `Page.Wide` or `.ui-pick-page`; it keeps the old `8.5rem` main padding plus its own `pb-24` rather than `--dock-reserve`.
- The manual 360px pass with and without the tab bar was not run here; automated tests cover the markup and CSS contracts.

## Next-phase notes

- Phase 2 can add the `Ticket` and `data-payout` hooks; the stub still uses temporary `data-dock-payout` / `data-dock-stake` hooks and `CombinedPriceChance` / `ProfitPreview`.
- `--dock-reserve` re-measures after outerHTML and OOB dock swaps through `observeDockReserve()`, so later stub changes only need to keep `.ui-dock-bar` intact.
- Component styles include `.ui-dock-effect` ready for Phase 4's without-yours line.
- `docs/concepts/slips.md` now describes the bar as tiles plus stub; later phases should leave that wording and extend it for the sheet changes.

## Commit

feat(web): style the dock and reserve its height

The bar now grows with its leg tiles, so a fixed 8.5rem gutter could hide the last board row with six or more legs or a tab bar. The reserve follows the measured height while a two-row fallback keeps the page usable before the script runs, and the bar gets its own component styling so the tiles and stub read as one control.
