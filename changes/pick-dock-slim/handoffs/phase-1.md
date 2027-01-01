# Phase 1 Handoff

- **Done**
  - Added `Signature string` to `PickDockView` and `dockSignature(legs []db.Leg)` in `internal/web/pick.go` (viewer's
    own legs' ID, line, odds in tray order).
  - Rendered `data-dock-sig` and default `data-dock-state="full"` on `#pick-dock` in `web/templates/partials.html`.
  - Moved the grabber out of `.ui-dock-bar` into a sibling `.ui-dock-grabber` button (`data-dock-toggle`,
    `aria-expanded="true"`, `data-track="dock-toggle"`, `hx-disinherit="*"`).
  - Added `.ui-dock-slim` line inside `.ui-dock-bar` (picked count, `price-chance`, payout hooks with compact `→`,
    `"Open picks"` cue).
  - Added `"dock-toggle": true` to `engagementTapNames` in `internal/web/engagement.go`.
  - Updated `TestPickDockHasOneActingControl` to `TestPickDockHasTwoActingControls` and added
    `TestPickDockSignatureChangesOnAddRemoveAndSwap` in `internal/web/pick_test.go`.
  - Added full/slim dock CSS rules in `web/tailwind/components/chrome.css` and below-`lg` slim overrides in
    `web/tailwind/overrides/chrome.css`; regenerated `web/static/app.css`.
  - Implemented `pc_dock_seen_<slipID>` session state, `applyDockState`, `markDockSeen`, `toggleDockState`, and 8s quiet
    timer in `web/client/features/dock.ts` (bundled to `web/static/app.js`), with unit tests in
    `web/client/features/dock.test.ts`.
- **Deviations**
  - Client JS lives in `web/client/features/dock.ts` (bundled via esbuild to `web/static/app.js`) rather than
    hand-edited `web/static/app.js`, and tests live in `web/client/features/dock.test.ts` rather than string-pinning
    `internal/web/static_test.go`.
  - Used `→` instead of `profits` in `.ui-dock-slim-profit` after `phone-audit` caught clipping at `360×800`
    (`scrollWidth 137 > clientWidth 112`).
- **Open issues**
  - `good-vibes` CLI is not installed in this environment.
- **Files touched**
  - `internal/web/pick.go`, `internal/web/engagement.go`, `internal/web/pick_test.go`
  - `web/templates/partials.html`
  - `web/tailwind/components/chrome.css`, `web/tailwind/overrides/chrome.css`, `web/static/app.css`
  - `web/client/features/dock.ts`, `web/client/features/dock.test.ts`, `web/static/app.js`
- **Next-phase notes**
  - Reserve measurement updated alongside Phase 1 in `dock.ts`.
