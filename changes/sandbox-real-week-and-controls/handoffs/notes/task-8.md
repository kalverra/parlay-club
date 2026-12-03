# Task 8

## Done

- Rendered `#sandbox-drawer-trigger` in the sticky `<header>` (icon-compact on narrow phones, `Stage · Persona` label at `sm:`) and `#sandbox-drawer-dialog` in `web/templates/layout.html` only when `.Sandbox` is non-nil, loading `/dev/sandbox/drawer` via HTMX into `#sandbox-drawer-body`.
- Wired open, close button (`data-close-sandbox-drawer`), backdrop click, and body cleanup on close for `#sandbox-drawer-dialog` in `web/static/app.js`.
- Added `TestLayoutSandboxDrawerTriggerAndDialog` and `TestLayoutMatchesAppJSSandboxDrawerIDs` in `internal/web/layout_test.go`.
- Added `TestSandboxInPlaceStageAndPersonaSwitching` and `TestNonSandboxModeOmitsSandboxMarkupAndRoutes` in `cmd/server/sandbox_test.go`.

## Deviations

None.

## Open issues

None.

## Next-phase notes

- The next task can update `docs/reference/sandbox-replay.md` (and any related living docs) to document the real completed-week fixtures, multi-week Record Book history, and the in-app sandbox control drawer.

## Commit

Mount in-app sandbox control drawer in layout

Add a compact header trigger and bottom-sheet dialog in sandbox mode so developers can switch stages and personas in place from any screen without leaving the current page. Guarding all markup and routes behind sandbox configuration keeps non-sandbox builds free of test controls.
