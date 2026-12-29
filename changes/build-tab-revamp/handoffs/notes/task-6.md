# Task 6

## Done

- Added `BuildView` (`fits`, `scripts`, `explore`) and `slip_id` propagation to `researchQuery`, `researchURL`, `researchExplore`, and `research` in `internal/web/research.go`, along with `buildViewTabs` for the `Best Fits | Game Scripts | Explore` switcher.
- Added `resolveBuildWorkbenchWithView`, read-only `resolveBuildTargetView` for HTMX filter/search swaps, and `attachCardSlipImpact` in `internal/web/build_workbench.go` to enrich up to 30 Explore cards with live `analyzer.ReviewSlip` deltas (grade delta, cross-game fit, SGP tax, Red conflict, kickoff window pacing via `activeSlip.WeekGames` and `row.Kickoff`, and `On slip` detection) using only `activeSlip.Visible` / `activeSlip.Mine`.
- Mounted the `data-build-view-switcher` nav and `build-updated from:body` refresh hook inside `#research-explore` in `web/templates/partials.html`, with clean Phase 3/4 placeholder panels for `fits` and `scripts`, and upgraded Explore cards with `data-slip-impact` lines and direct one-tap `POST /slips/{id}/legs` forms (`from=build`, `hx-swap="none"`, keeping `/bets/add-sheet` as fallback).
- Updated existing Explore URL/add-button assertions in `internal/web/research_test.go` (preserving the 150 KB HTML cap check) and added `TestBuildViewSwitcherAndExploreSlipImpact` and `TestExploreSlipImpactRespectsVersusPrivacy` in `internal/web/build_workbench_test.go`; verified with `good-vibes verify lint` and `good-vibes verify test`.

## Deviations

Kept `explore` as the default `BuildView` during Phase 2 so `/build` and `/research` continue showing working bets and existing tests stay green until Phase 3 implements `Best Fits` and flips the default to `fits`.

## Open issues

None.

## Next-phase notes

Phase 3 can plug the `Best Fits` section directly into the `eq .View "fits"` branch of `#research-explore` in `web/templates/partials.html` (or swap in a dedicated partial) and change `normalizeBuildView`'s default return value from `BuildViewExplore` to `BuildViewFits` when `Best Fits` lands. `resolveBuildWorkbenchWithView` and `resolveBuildTargetView` already return the privacy-filtered `*slips.View` so Phase 3 and Phase 4 can reuse them directly for Best Fits and Game Scripts.
