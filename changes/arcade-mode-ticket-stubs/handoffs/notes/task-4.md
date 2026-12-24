## Done

- Replaced the slip-creation Co-Op/Versus segmented toggle in `web/templates/slip.html` with side-by-side `.ui-mode-tile` arcade cards (`data-mode-tile="coop"` and `"versus"`), each with a hidden-when-inactive `▸` cursor, an icon (star for Co-Op, crossed-swords SVG for Versus), uppercase title, flavor copy, mini player-flow diagram, and an `sr-only` full mode label.
- Simplified the `[data-slip-play-mode-btn]` click handler in `web/static/app.js` to set only `input.value`, `aria-pressed`, and `versusPanel.hidden`, leaving all tile styling to CSS `[aria-pressed]`.
- Added `TestNewSlipModeTiles` (default Co-Op selection, Versus selection, rules panel visibility, solo-group hiding, tile content) and `TestSlipPlayModeJSDrivesTilesWithAriaPressed` in `internal/web/slip_modes_test.go`.
- Regenerated `web/static/app.css` through `good-vibes verify generate`.

## Deviations

- None.

## Open issues

- Tile icon and flow-diagram accents use inline `style="color: var(--tile-color)"` / `var(--tile-ink)` over the existing `.ui-mode-tile` custom properties rather than new component subclasses, matching the inline-style pattern in `group-list`.
- `versusPanel.hidden` toggling still relies on the existing JS behavior; there is no browser-level JS test covering the click handler, only the source assertions and server-rendered markup tests.

## Next-phase notes

- The existing `.ui-mode-tile` and `.ui-mode-tile-cursor` CSS in `web/tailwind/input.css` cover the tiles; no additional tile CSS was needed.
- Task 5 can reuse `{{template "mode-emblem" .Mode}}` and `.ui-mode-rail` / `.ui-mode-banner` / `.ui-mode-emblem--log` classes for active slips, Live cards, and Match Log history.

## Commit

feat(web): add arcade mode tiles to slip creation

The slip-creation mode picker should read like an arcade select screen, with distinct Co-Op and Versus cards and CSS-driven active state. Moving active styling to `aria-pressed` keeps the click handler small and avoids class drift across themes.
