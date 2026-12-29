# Task 5

## Done

- Added `internal/web/build_workbench.go` with `BuildWorkbenchView`, `resolveBuildWorkbench` (selecting `?slip_id=` via `slips.LoadView`, active editable open slip via `slips.LoadViews`, existing Draft slip, or seamless `FindOrCreateDraftSlip` fallback, plus `?draft=1`), factored helpers (`loadEditableOpenViews`, `loadDraftSlipView`, `pickBuildTarget`, `loadRequestedSlipView`), `buildWorkbenchForSlip`, and `GET /build/workbench`.
- Wired `page.Workbench` and `GET /build/workbench` into `internal/web/research.go`, registered `"build-workbench"` in `internal/web/render.go`, registered `GET /build/workbench` as a partial/non-screen route in `cmd/server/navigation_test.go` and `internal/web/engagement_test.go`, and handled `from=build` in `addLeg` and `deleteLeg` in `internal/web/slips.go` to emit `Hx-Trigger: build-updated, slip-updated` and return `#build-workbench` (OOB on add, inline swap on delete unless `oob=1`).
- Added `{{define "build-workbench"}}` (and restored `{{define "term-tip"}}`) in `web/templates/partials.html` (sticky bottom dock + slide-up sheet on phones, persistent right-hand column on desktop reusing `slip-review-tags` for Parlay grade/pacing/linter and `slip-compounding-card` for the Hit-chance staircase, slip switcher, and one-tap leg removal), converted `web/templates/research.html` to a two-column desktop grid, added delegated sheet toggle JS in `web/static/app.js`, and added `build-open-tray`, `build-close-tray`, `build-remove-leg`, and `build-switch-slip` to `engagementTapNames` in `internal/web/engagement.go`.
- Added `internal/web/build_workbench_test.go` covering Draft fallback/reuse, active open slip selection, cross-group `?slip_id=` protection, `?draft=1` creation, HTMX OOB add and inline remove with live grade/staircase/pacing, and Versus privacy; verified with `good-vibes verify generate`, `lint`, and `test`.

## Deviations

None.

## Open issues

None.

## Next-phase notes

Task 6 can mount the `Best Fits | Game Scripts | Explore` view switcher inside the left-hand column of `web/templates/research.html` and read `page.Workbench.SlipID` (when `page.Workbench != nil`) so Explore cards pass `from=build` to `POST /slips/{id}/legs` for one-tap OOB workbench updates and compute Slip Impact deltas. Because `addLeg` with `from=build` defaults to `hx-swap-oob="outerHTML:#build-workbench"`, cards can use `hx-swap="none"` (or swap their own button/badge) and still refresh `#build-workbench` in one round trip.
