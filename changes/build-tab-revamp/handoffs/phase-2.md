# Phase 2: Phase 2: Build tab shell, Draft-first slip workbench, and Explore view

## Done

### Task 4: Rename the Research bottom-nav tab to **Build** (page title **Slip Builder**, keeping…

- Renamed the `TabResearch` bottom-nav tab label to **Build** and pointed its `Href` to `/build` in `internal/web/page.go`.
- Added `GET /build` mapped to `h.research` alongside `GET /research` in `internal/web/research.go`, updated the page title to **Slip Builder**, and set `page.Wide = true`.
- Updated `web/templates/research.html` heading to **Slip Builder** and added `lg:h-full lg:overflow-y-auto lg:pb-20` on the root `<section>` so desktop content scrolls inside `layout.html`'s fixed-height wide `<main>`.
- Registered `/build` and unified both `/build` and `/research` under screen name `"Build"` in `internal/web/engagement.go`.
- Updated `internal/web/page_test.go`, `internal/web/layout_test.go`, `internal/web/engagement_test.go`, `internal/web/routes_test.go`, `internal/web/research_test.go`, and `cmd/server/navigation_test.go` to assert the **Build** tab, **Slip Builder** title, `/build` route, and `max-w-6xl` wide layout.

### Task 5: Implement target-slip resolution in `internal/web/research.go` (selected `?slip_id=`…

- Added `internal/web/build_workbench.go` with `BuildWorkbenchView`, `resolveBuildWorkbench` (selecting `?slip_id=` via `slips.LoadView`, active editable open slip via `slips.LoadViews`, existing Draft slip, or seamless `FindOrCreateDraftSlip` fallback, plus `?draft=1`), factored helpers (`loadEditableOpenViews`, `loadDraftSlipView`, `pickBuildTarget`, `loadRequestedSlipView`), `buildWorkbenchForSlip`, and `GET /build/workbench`.
- Wired `page.Workbench` and `GET /build/workbench` into `internal/web/research.go`, registered `"build-workbench"` in `internal/web/render.go`, registered `GET /build/workbench` as a partial/non-screen route in `cmd/server/navigation_test.go` and `internal/web/engagement_test.go`, and handled `from=build` in `addLeg` and `deleteLeg` in `internal/web/slips.go` to emit `Hx-Trigger: build-updated, slip-updated` and return `#build-workbench` (OOB on add, inline swap on delete unless `oob=1`).
- Added `{{define "build-workbench"}}` (and restored `{{define "term-tip"}}`) in `web/templates/partials.html` (sticky bottom dock + slide-up sheet on phones, persistent right-hand column on desktop reusing `slip-review-tags` for Parlay grade/pacing/linter and `slip-compounding-card` for the Hit-chance staircase, slip switcher, and one-tap leg removal), converted `web/templates/research.html` to a two-column desktop grid, added delegated sheet toggle JS in `web/static/app.js`, and added `build-open-tray`, `build-close-tray`, `build-remove-leg`, and `build-switch-slip` to `engagementTapNames` in `internal/web/engagement.go`.
- Added `internal/web/build_workbench_test.go` covering Draft fallback/reuse, active open slip selection, cross-group `?slip_id=` protection, `?draft=1` creation, HTMX OOB add and inline remove with live grade/staircase/pacing, and Versus privacy; verified with `good-vibes verify generate`, `lint`, and `test`.

### Task 6: Mount the dynamic view switcher (`Best Fits | Game Scripts | Explore`) inside the Build…

- Added `BuildView` (`fits`, `scripts`, `explore`) and `slip_id` propagation to `researchQuery`, `researchURL`, `researchExplore`, and `research` in `internal/web/research.go`, along with `buildViewTabs` for the `Best Fits | Game Scripts | Explore` switcher.
- Added `resolveBuildWorkbenchWithView`, read-only `resolveBuildTargetView` for HTMX filter/search swaps, and `attachCardSlipImpact` in `internal/web/build_workbench.go` to enrich up to 30 Explore cards with live `analyzer.ReviewSlip` deltas (grade delta, cross-game fit, SGP tax, Red conflict, kickoff window pacing via `activeSlip.WeekGames` and `row.Kickoff`, and `On slip` detection) using only `activeSlip.Visible` / `activeSlip.Mine`.
- Mounted the `data-build-view-switcher` nav and `build-updated from:body` refresh hook inside `#research-explore` in `web/templates/partials.html`, with clean Phase 3/4 placeholder panels for `fits` and `scripts`, and upgraded Explore cards with `data-slip-impact` lines and direct one-tap `POST /slips/{id}/legs` forms (`from=build`, `hx-swap="none"`, keeping `/bets/add-sheet` as fallback).
- Updated existing Explore URL/add-button assertions in `internal/web/research_test.go` (preserving the 150 KB HTML cap check) and added `TestBuildViewSwitcherAndExploreSlipImpact` and `TestExploreSlipImpactRespectsVersusPrivacy` in `internal/web/build_workbench_test.go`; verified with `good-vibes verify lint` and `good-vibes verify test`.

### Phase review fix

- Rejected unjoined (`rv.Next.Step == slips.StepJoin`) and wrong-week (`reqSlip.WeekID != weekID`) slips in `loadRequestedSlipView`, passing `weekID` through `pickBuildTarget`, and gated `AddPostURL` in `attachCardSlipImpact` on `activeSlip.Next.Step == slips.StepPick` so full slips keep their impact preview without broken `+ Add` forms.
- Normalized `query.SlipID = targetView.Slip.ID` unconditionally in both `research` and `researchExplore` whenever `targetView != nil`, preventing stale requested IDs from leaking into `Explore.SlipID`, `ViewTabs`, `SelfExploreURL`, `#research-filters`, or `Hx-Push-Url`.
- Passed the active `slips.View` into `buildSlipOptions` so an open slip that reaches its leg limit (`StepWaiting` or `StepFinalize`) stays present and marked `Selected: true` in `#build-slip-select`.
- Extracted shared `loadEditableOpenViews` and `loadDraftSlipView` helpers (with `AddDBTiming` and optional `weekGames` reuse) and called them from both `researchHandlers` and `buildWorkbenchForSlip`.
- Added tests in `internal/web/build_workbench_test.go` covering `GET /build/workbench` (default, `?oob=1`, `?draft=1`, and Versus privacy), unjoined `?slip_id=` rejection, `Hx-Push-Url` and tab `slip_id` normalization on rejected/overridden `?slip_id=`, and disabled `+ Add` plus preserved `<select>` option on a full open slip.

## Deviations

### Task 4

Did not pre-register unused Build `data-track` names in `engagementTapNames` because `TestTemplatesMarkEveryButtonAndSavingControl` in `internal/web/engagement_templates_test.go` fails if any allowlisted tap name is not yet used by a template control. Each `data-track` name should be added in the same task that introduces its button or control.

### Task 6

Kept `explore` as the default `BuildView` during Phase 2 so `/build` and `/research` continue showing working bets and existing tests stay green until Phase 3 implements `Best Fits` and flips the default to `fits`.

## Open issues

None.

## Next-phase notes

### Task 4

Task 5 can build the two-column desktop grid inside `web/templates/research.html` (replacing the temporary `lg:overflow-y-auto` on the root `<section>` with independent scrolling for the main pane and `#build-workbench`), and should add each new workbench `data-track` name to `engagementTapNames` alongside its template control.

### Task 5

Task 6 can mount the `Best Fits | Game Scripts | Explore` view switcher inside the left-hand column of `web/templates/research.html` and read `page.Workbench.SlipID` (when `page.Workbench != nil`) so Explore cards pass `from=build` to `POST /slips/{id}/legs` for one-tap OOB workbench updates and compute Slip Impact deltas. Because `addLeg` with `from=build` defaults to `hx-swap-oob="outerHTML:#build-workbench"`, cards can use `hx-swap="none"` (or swap their own button/badge) and still refresh `#build-workbench` in one round trip.

### Task 6

Phase 3 can plug the `Best Fits` section directly into the `eq .View "fits"` branch of `#research-explore` in `web/templates/partials.html` (or swap in a dedicated partial) and change `normalizeBuildView`'s default return value from `BuildViewExplore` to `BuildViewFits` when `Best Fits` lands. `resolveBuildWorkbenchWithView` and `resolveBuildTargetView` already return the privacy-filtered `*slips.View` so Phase 3 and Phase 4 can reuse them directly for Best Fits and Game Scripts.

### Phase review fix

Phase 3 can build the `Best Fits` and `Game Scripts` panels directly on the normalized `query.SlipID` and `targetView` passed into `buildExploreWithSlip`, and reuse `loadEditableOpenViews` / `loadDraftSlipView` when needed.

## Files touched

- `cmd/server/navigation_test.go`
- `internal/web/build_workbench.go`
- `internal/web/build_workbench_test.go`
- `internal/web/engagement.go`
- `internal/web/engagement_test.go`
- `internal/web/layout_test.go`
- `internal/web/page.go`
- `internal/web/page_test.go`
- `internal/web/render.go`
- `internal/web/research.go`
- `internal/web/research_test.go`
- `internal/web/routes_test.go`
- `internal/web/slips.go`
- `web/static/app.css`
- `web/static/app.js`
- `web/templates/partials.html`
- `web/templates/research.html`

## Run log

- Mode: 
- Checkpoints: task-4, task-5, task-6, phase-2-review-2
- Verify: verify passed: gv-fix 200ms, generate 500ms, mod 0s, lint reused, changed: internal/web/build_workbench.go, test reused, betterleaks 100ms; skipped: actionlint (no matching files), shellcheck (no matching files), hadolint (no matching files), weekly-stats-test (no matching files)
- Rounds used: 2 of 3; verify failures: 2
