## Done

- Added `internal/web/build_fits.go` with `BestFitsView`, `BuildAutoFinishView`, and `BestFitCardView` mappers backed by `research.BuildBestFits` and `board.OptimizeParlays` (`Safe | Balanced | Longshot`, `2–6` target legs, cross-game default).
- Added `case "build":` to `addLegsBatch` in `internal/web/slips.go` so the Auto-Finish Slip strip batch-adds legs via `POST /slips/{id}/legs/batch` and returns an OOB `#build-workbench` refresh with `Hx-Trigger: build-updated, slip-updated`.
- Flipped `normalizeBuildView`'s default from `explore` to `fits` in `internal/web/research.go`, wired `fit`, `risk`, and `legs` query params (omitting defaults from URLs), and populated `ResearchExploreView.BestFits` on the `fits` view.
- Added the `research-best-fits` partial to `web/templates/partials.html` with the Auto-Finish Slip strip, `+EV Only` / `Stats Edge` / `Game Lines` / `Props` filter chips, glossary `term-tip` pop-ups (`ev`, `vig`, `fair-odds`, `sgp-tax`, `xyds`, `epa`, `wopr`, `cpoe`), compact CSS visual proof cards (price spectrum bar, L5 mini-bars, actual-vs-expected bars, opponent EPA rank bar, vacated usage note, Slip Impact line), and one-tap `+ Add` forms.
- Added `internal/web/build_fits_test.go` and updated default-view assertions in `internal/web/build_workbench_test.go` and `internal/web/research_test.go` (verifying both Best Fits and Explore stay under the 150 KB HTML cap).

## Deviations

- Kept glossary `term-tip` pop-ups in a compact shared legend strip directly below the filter chips (rather than repeating 3–4 `<details>` pop-ups on every card) to keep HTML payloads lean on phone screens and well below the 150 KB cap.
- Reused existing `add-all-legs` and `add-leg` `data-track` names instead of adding duplicate entries to `engagementTapNames`.

## Open issues

None.

## Next-phase notes

Phase 4 can plug `ClassifyGameScripts` into the `eq .View "scripts"` branch of `#research-explore` in `web/templates/partials.html` using the same `resolveBuildWorkbenchWithView` / `resolveBuildTargetView` and `from=build` OOB add pattern, then update `docs/concepts/slips.md`, `docs/concepts/docs-hub.md`, and `docs/reference/routes.md`.
