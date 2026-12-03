# Phase 3: Phase 3: Phone-first in-app sandbox control drawer

## Done

### Task 7: Add `SandboxChrome` to `web.Page` and `web.Dependencies`, wire it in `cmd/server/main.go` only when `cfg.Sandbox` is true, and mount `GET /dev/sandbox/drawer` in `cmd/server/sandbox.go` returning the `sandbox-drawer` partial with before/during/after stage controls, persona switcher, outsider invite link, reset, and reminders.

- Added `SandboxChrome` (`StageLabel`, `PersonaName`) to `web.Page` and `SandboxChrome func(context.Context) *SandboxChrome` to `web.Dependencies`, populated in `slipHandlers.pageWithTab` and `researchHandlers.page`.
- Wired `SandboxChrome` in `cmd/server/main.go` (and `openSandboxApp` in `cmd/server/sandbox_test.go`) only when `cfg.Sandbox` is true, leaving `Page.Sandbox` nil in non-sandbox builds.
- Added `sandboxRuntime.Chrome`, `GET /dev/sandbox/drawer` in `cmd/server/sandbox.go`, and the `sandbox-drawer` partial in `web/templates/partials.html` (registered in `internal/web/render.go`) with before/during/after stage controls, persona switcher, outsider invite link, reminders, and reset.
- Added `TestSandboxDrawerEndpointAndChrome` in `cmd/server/sandbox_test.go` covering unauthenticated redirects, rendered drawer controls, and `SandboxChrome` labels.

### Task 8: Render the compact header trigger button and `#sandbox-drawer-dialog` in `web/templates/layout.html` (only when `.Sandbox` is non-nil) with minimal open/close wiring in `web/static/app.js`, and add layout and server tests proving in-place stage/persona switching in sandbox mode and zero sandbox markup or routes outside sandbox mode.

- Rendered `#sandbox-drawer-trigger` in the sticky `<header>` (icon-compact on narrow phones, `Stage · Persona` label at `sm:`) and `#sandbox-drawer-dialog` in `web/templates/layout.html` only when `.Sandbox` is non-nil, loading `/dev/sandbox/drawer` via HTMX into `#sandbox-drawer-body`.
- Wired open, close button (`data-close-sandbox-drawer`), backdrop click, and body cleanup on close for `#sandbox-drawer-dialog` in `web/static/app.js`.
- Added `TestLayoutSandboxDrawerTriggerAndDialog` and `TestLayoutMatchesAppJSSandboxDrawerIDs` in `internal/web/layout_test.go`.
- Added `TestSandboxInPlaceStageAndPersonaSwitching` and `TestNonSandboxModeOmitsSandboxMarkupAndRoutes` in `cmd/server/sandbox_test.go`.

### Task 9: Docs: update `docs/reference/sandbox-replay.md`, `docs/reference/routes.md`, and `docs/guides/local-dev.md` to document the in-app sandbox drawer and `GET /dev/sandbox/drawer`.

- Updated `docs/reference/routes.md` to document `GET /dev/sandbox/drawer`, `POST /dev/sandbox/reminders`, `web.SandboxChrome`, and the `#sandbox-drawer-trigger` / `#sandbox-drawer-dialog` layout behavior.
- Updated `docs/reference/sandbox-replay.md` with an `In-app sandbox drawer` section covering `web.Page.Sandbox`, the header trigger and bottom-sheet dialog, `GET /dev/sandbox/drawer` controls, and the new layout and server tests.
- Updated `docs/guides/local-dev.md` under `Sandbox controls` to explain opening the in-app drawer from the header pill on any screen alongside `/dev/sandbox`.

## Deviations

None.

## Open issues

None.

## Next-phase notes

### Task 7

- Task 8 can now render the header trigger button (`#sandbox-drawer-trigger`) and `#sandbox-drawer-dialog` in `web/templates/layout.html` whenever `.Sandbox` is non-nil, wire the dialog open/close in `web/static/app.js`, and add layout + production-guard tests.

### Task 8

- The next task can update `docs/reference/sandbox-replay.md` (and any related living docs) to document the real completed-week fixtures, multi-week Record Book history, and the in-app sandbox control drawer.

### Task 9

- All Phase 3 tasks (including documentation) are complete.

## Files touched

- `cmd/server/main.go`
- `cmd/server/sandbox.go`
- `cmd/server/sandbox_test.go`
- `docs/guides/local-dev.md`
- `docs/reference/routes.md`
- `docs/reference/sandbox-replay.md`
- `internal/web/layout_test.go`
- `internal/web/page.go`
- `internal/web/render.go`
- `internal/web/research.go`
- `internal/web/routes.go`
- `internal/web/slips.go`
- `web/static/app.js`
- `web/templates/layout.html`
- `web/templates/partials.html`

## Run log

- Mode: 
- Checkpoints: task-7, task-8, task-9
- Verify: verify passed: test 400ms; skipped: generate (no matching files), lint (no matching files), actionlint (no matching files)
- Rounds used: 1 of 2; verify failures: 0
