# Phase 2: Phase 2: Collapsible live slips, sorting, filter strip, and WON-leg dimming

## Done

### Task 3: Update `internal/web/live.go` and `web/templates/partials.html` to sort live slips…

The worker wrote no notes.

### Task 4: Update `web/static/app.js` to preserve manual slip expand/collapse overrides…

- Added per-slip manual expand/collapse override tracking (`liveSlipOpenOverrides`) in `web/static/app.js`, recording only clicks on `details[data-live-slip-card] > summary` (ignoring clicks inside links such as `Open slip`) so newly busted slips the user never opened still auto-collapse.
- Added `Alive only` filter state (`liveFilterAlive`) backed by `sessionStorage` key `pc_live_filter_alive`, toggling `aria-pressed`, active pill classes, and `card.hidden` for non-alive/non-upcoming slip cards on click, initial load, and `#live-panel` swaps.
- Added `snapshotLivePanelState` / `restoreLivePanelState` wired into `htmx:beforeSwap` and `htmx:afterSwap` to restore manual slip overrides, the `Alive only` filter, and open `details[data-live-leg-research]` elements across `#live-panel` HTMX/SSE swaps.
- Added `TestAppJSPreservesLivePanelStateAcrossSwaps` in `internal/web/static_test.go` covering the live panel persistence hooks and swap handler wiring.

## Deviations

None.

## Open issues

None.

## Next-phase notes

### Task 4

Phase 3 wires `<details data-live-leg-research="{{.ID}}">` onto live leg rows in `web/templates/partials.html` with `hx-trigger="toggle once"`. When `restoreLivePanelState` restores `open` on a leg research `<details>` after a `#live-panel` swap, the browser fires `toggle`, which triggers the lazy HTMX fetch cleanly.

## Files touched

- `internal/web/engagement.go`
- `internal/web/live.go`
- `internal/web/live_test.go`
- `internal/web/static_test.go`
- `web/static/app.js`
- `web/templates/partials.html`

## Run log

- Mode: 
- Checkpoints: task-3, task-4
- Verify: verify passed: generate 500ms, mod 0s, lint 4.3s, test 6.3s, betterleaks 0s; skipped: gv-fix (no matching files), actionlint (no matching files), shellcheck (no matching files), hadolint (no matching files), weekly-stats-test (no matching files)
- Rounds used: 1 of 3; verify failures: 1
