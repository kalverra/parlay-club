# Task 4

## Done

- Added per-slip manual expand/collapse override tracking (`liveSlipOpenOverrides`) in `web/static/app.js`, recording only clicks on `details[data-live-slip-card] > summary` (ignoring clicks inside links such as `Open slip`) so newly busted slips the user never opened still auto-collapse.
- Added `Alive only` filter state (`liveFilterAlive`) backed by `sessionStorage` key `pc_live_filter_alive`, toggling `aria-pressed`, active pill classes, and `card.hidden` for non-alive/non-upcoming slip cards on click, initial load, and `#live-panel` swaps.
- Added `snapshotLivePanelState` / `restoreLivePanelState` wired into `htmx:beforeSwap` and `htmx:afterSwap` to restore manual slip overrides, the `Alive only` filter, and open `details[data-live-leg-research]` elements across `#live-panel` HTMX/SSE swaps.
- Added `TestAppJSPreservesLivePanelStateAcrossSwaps` in `internal/web/static_test.go` covering the live panel persistence hooks and swap handler wiring.

## Deviations

None.

## Open issues

None.

## Next-phase notes

Phase 3 wires `<details data-live-leg-research="{{.ID}}">` onto live leg rows in `web/templates/partials.html` with `hx-trigger="toggle once"`. When `restoreLivePanelState` restores `open` on a leg research `<details>` after a `#live-panel` swap, the browser fires `toggle`, which triggers the lazy HTMX fetch cleanly.

## Commit

feat(web): preserve live panel state across swaps

Live SSE refreshes replace #live-panel and would otherwise reset manual slip
expand/collapse choices, the Alive only filter, and open leg research panels.
Tracking explicit summary clicks, sessionStorage filter state, and open leg
research IDs keeps the user's view steady while still auto-collapsing newly
busted slips.
