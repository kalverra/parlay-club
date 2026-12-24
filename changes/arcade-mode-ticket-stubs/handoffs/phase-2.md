# Phase 2: Phase 2: Arcade Home group picker and Create Slip mode tiles

## Done

### Task 3: Enrich `HomeCard` and `HomePage` (`SoloCards` vs `GroupCards`) in…

- Enriched `HomeCard` with member count, `PlayerCountLabel`, `IsSolo`, `HasActiveSlip`, `Mode`, and solo season `RecordSummary`, and split `HomePage` into `SoloCards` and `GroupCards` while keeping `Cards` populated.
- Updated `home()` to load group members, pick the headline slip's display mode, and summarize solo records as `W-L (streak)` from the current season's graded slips.
- Redesigned `home.html` and the `group-list` partial into the arcade `SELECT MODE` view: a double-bordered steel-blue `1P SINGLE PLAYER` hero card and perforated `.ui-ticket-stub` multiplayer cards with mode rails, active emblems, neutral idle rails, and `4P` / `6P` right stubs.
- Added `TestHomeArcadeModeSelect` covering solo/Co-Op/Versus/idle groups, player counts, emblems, record summary, and the HTMX group-list refresh, plus a unit test for solo/group partitioning; regenerated `web/static/app.css`.

### Task 4: Replace the slip-creation mode toggle in `web/templates/slip.html` with side-by-side…

- Replaced the slip-creation Co-Op/Versus segmented toggle in `web/templates/slip.html` with side-by-side `.ui-mode-tile` arcade cards (`data-mode-tile="coop"` and `"versus"`), each with a hidden-when-inactive `▸` cursor, an icon (star for Co-Op, crossed-swords SVG for Versus), uppercase title, flavor copy, mini player-flow diagram, and an `sr-only` full mode label.
- Simplified the `[data-slip-play-mode-btn]` click handler in `web/static/app.js` to set only `input.value`, `aria-pressed`, and `versusPanel.hidden`, leaving all tile styling to CSS `[aria-pressed]`.
- Added `TestNewSlipModeTiles` (default Co-Op selection, Versus selection, rules panel visibility, solo-group hiding, tile content) and `TestSlipPlayModeJSDrivesTilesWithAriaPressed` in `internal/web/slip_modes_test.go`.
- Regenerated `web/static/app.css` through `good-vibes verify generate`.

## Deviations

### Task 4

- None.

## Open issues

### Task 3

- A group whose latest week only has graded slips is treated as idle (`HasActiveSlip` false) while still showing its existing result summary; `Mode` is still populated for that card but templates only render the emblem when `HasActiveSlip` is true.
- The solo hero's double steel-blue border uses inline `--mode-solo*` styles over `.ui-card` so it inherits each theme's mode tokens without adding a new component class.
- `groupWeekSummary` now returns `homeWeekState` instead of a bare label; any future caller should use that struct.

### Task 4

- Tile icon and flow-diagram accents use inline `style="color: var(--tile-color)"` / `var(--tile-ink)` over the existing `.ui-mode-tile` custom properties rather than new component subclasses, matching the inline-style pattern in `group-list`.
- `versusPanel.hidden` toggling still relies on the existing JS behavior; there is no browser-level JS test covering the click handler, only the source assertions and server-rendered markup tests.

## Next-phase notes

### Task 3

- The `group-list` partial now owns both the solo hero section and `MULTIPLAYER · YOUR GROUPS` section, so HTMX refreshes replace the entire arcade selector.
- `.ui-ticket-stub` is still restricted to top-level cards directly on `--page`; the multiplayer stubs follow that constraint.
- The `mode-emblem` partial is reused for both solo hero and group stubs; pass `HomeCard.Mode` directly.

### Task 4

- The existing `.ui-mode-tile` and `.ui-mode-tile-cursor` CSS in `web/tailwind/input.css` cover the tiles; no additional tile CSS was needed.
- Task 5 can reuse `{{template "mode-emblem" .Mode}}` and `.ui-mode-rail` / `.ui-mode-banner` / `.ui-mode-emblem--log` classes for active slips, Live cards, and Match Log history.

## Files touched

- `internal/web/home.go`
- `internal/web/home_overview_test.go`
- `internal/web/home_test.go`
- `internal/web/slip_modes_test.go`
- `web/static/app.css`
- `web/static/app.js`
- `web/templates/home.html`
- `web/templates/partials.html`
- `web/templates/slip.html`

## Run log

- Mode: 
- Checkpoints: task-3, task-4
- Verify: verify passed: generate reused, mod 0s, lint reused, test reused, betterleaks 200ms; skipped: gv-fix (no matching files), actionlint (no matching files), shellcheck (no matching files), hadolint (no matching files), weekly-stats-test (no matching files)
- Rounds used: 1 of 3; verify failures: 0
