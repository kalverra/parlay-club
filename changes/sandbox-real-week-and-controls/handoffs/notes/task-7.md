# Task 7

## Done

- Added `SandboxChrome` (`StageLabel`, `PersonaName`) to `web.Page` and `SandboxChrome func(context.Context) *SandboxChrome` to `web.Dependencies`, populated in `slipHandlers.pageWithTab` and `researchHandlers.page`.
- Wired `SandboxChrome` in `cmd/server/main.go` (and `openSandboxApp` in `cmd/server/sandbox_test.go`) only when `cfg.Sandbox` is true, leaving `Page.Sandbox` nil in non-sandbox builds.
- Added `sandboxRuntime.Chrome`, `GET /dev/sandbox/drawer` in `cmd/server/sandbox.go`, and the `sandbox-drawer` partial in `web/templates/partials.html` (registered in `internal/web/render.go`) with before/during/after stage controls, persona switcher, outsider invite link, reminders, and reset.
- Added `TestSandboxDrawerEndpointAndChrome` in `cmd/server/sandbox_test.go` covering unauthenticated redirects, rendered drawer controls, and `SandboxChrome` labels.

## Deviations

None.

## Open issues

None.

## Next-phase notes

- Task 8 can now render the header trigger button (`#sandbox-drawer-trigger`) and `#sandbox-drawer-dialog` in `web/templates/layout.html` whenever `.Sandbox` is non-nil, wire the dialog open/close in `web/static/app.js`, and add layout + production-guard tests.

## Commit

Add SandboxChrome and GET /dev/sandbox/drawer partial

Expose compact sandbox stage and persona state on `web.Page` only when `cfg.Sandbox` is enabled, and serve the `sandbox-drawer` HTMX partial at `GET /dev/sandbox/drawer`. This gives the upcoming in-app header drawer its server-side controls without leaking sandbox state or routes into production.
