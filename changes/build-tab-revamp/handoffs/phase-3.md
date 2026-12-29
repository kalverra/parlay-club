# Phase 3: Phase 3: Best Fits view with visual proof cards and Auto-Finish strip

## Done

### Task 7: Build the `Best Fits` assembler in `internal/research` that ranks cached candidates…

- Added `analyzer.MarketQuoteForLeg` in `internal/analyzer/quote.go` as a thin exported wrapper over `marketQuoteForLeg` so `internal/research` reuses canonical quote-key lookup.
- Added `internal/research/builder.go` with `BuildBestFits`, `BestFitsFilter`, `BestFitsInput`, `BestFitsResult`, `BestFitCard`, and visual proof structs (`PriceSpectrum`, `L5Proof`, `OpportunityProof`, `DefenseProof`, `VacatedUsageProof`, `FitImpact`).
- Ranked candidates cross-game first on multi-game slates, strict `+EV` (`EV.Positive`) first when present, and honest low-vig plus statistical backing otherwise; dropped already-picked legs and Red construction conflicts.
- Prefiltered candidates to `maxBestFitReviewPool` (28) before running `analyzer.ReviewSlip` deltas, capping default output at `DefaultBestFitsLimit` (15) with filter counts (`all`, `ev`, `stats`, `lines`, `props`).
- Added `internal/research/builder_test.go` covering ranking order, strict `+EV` gating (excluding one-way ATD estimates), visual proof geometry, Red conflict filtering, empty-data degradation, and 512-row latency (<100 ms); verified with `go test -short ./internal/analyzer ./internal/research` and `golangci-lint run ./internal/analyzer/... ./internal/research/...`.

### Task 8: Render the `Best Fits` view in `web/templates` with the **Auto-Finish Slip** strip…

- Added `internal/web/build_fits.go` with `BestFitsView`, `BuildAutoFinishView`, and `BestFitCardView` mappers backed by `research.BuildBestFits` and `board.OptimizeParlays` (`Safe | Balanced | Longshot`, `2–6` target legs, cross-game default).
- Added `case "build":` to `addLegsBatch` in `internal/web/slips.go` so the Auto-Finish Slip strip batch-adds legs via `POST /slips/{id}/legs/batch` and returns an OOB `#build-workbench` refresh with `Hx-Trigger: build-updated, slip-updated`.
- Flipped `normalizeBuildView`'s default from `explore` to `fits` in `internal/web/research.go`, wired `fit`, `risk`, and `legs` query params (omitting defaults from URLs), and populated `ResearchExploreView.BestFits` on the `fits` view.
- Added the `research-best-fits` partial to `web/templates/partials.html` with the Auto-Finish Slip strip, `+EV Only` / `Stats Edge` / `Game Lines` / `Props` filter chips, glossary `term-tip` pop-ups (`ev`, `vig`, `fair-odds`, `sgp-tax`, `xyds`, `epa`, `wopr`, `cpoe`), compact CSS visual proof cards (price spectrum bar, L5 mini-bars, actual-vs-expected bars, opponent EPA rank bar, vacated usage note, Slip Impact line), and one-tap `+ Add` forms.
- Added `internal/web/build_fits_test.go` and updated default-view assertions in `internal/web/build_workbench_test.go` and `internal/web/research_test.go` (verifying both Best Fits and Explore stay under the 150 KB HTML cap).

### Phase review fix

The worker wrote no notes.

## Deviations

### Task 7

Exported `analyzer.MarketQuoteForLeg` in `internal/analyzer/quote.go` to reuse existing quote-key normalization instead of duplicating it in `internal/research`.

### Task 8

- Kept glossary `term-tip` pop-ups in a compact shared legend strip directly below the filter chips (rather than repeating 3–4 `<details>` pop-ups on every card) to keep HTML payloads lean on phone screens and well below the 150 KB cap.
- Reused existing `add-all-legs` and `add-leg` `data-track` names instead of adding duplicate entries to `engagementTapNames`.

## Open issues

None.

## Next-phase notes

### Task 7

Task 8 can call `research.BuildBestFits` from the `Best Fits` branch in `internal/web`, render the proof structs (`Price`, `L5`, `Opportunity`, `Defense`, `Vacated`, `Impact`) alongside the Auto-Finish strip (`board.OptimizeParlays`), and flip `normalizeBuildView`'s default from `explore` to `fits`.

### Task 8

Phase 4 can plug `ClassifyGameScripts` into the `eq .View "scripts"` branch of `#research-explore` in `web/templates/partials.html` using the same `resolveBuildWorkbenchWithView` / `resolveBuildTargetView` and `from=build` OOB add pattern, then update `docs/concepts/slips.md`, `docs/concepts/docs-hub.md`, and `docs/reference/routes.md`.

## Files touched

- `internal/analyzer/quote.go`
- `internal/research/builder.go`
- `internal/research/builder_test.go`
- `internal/web/build_fits.go`
- `internal/web/build_fits_test.go`
- `internal/web/build_workbench_test.go`
- `internal/web/research.go`
- `internal/web/research_test.go`
- `internal/web/slips.go`
- `internal/web/slips_unit_test.go`
- `web/static/app.css`
- `web/templates/partials.html`

## Run log

- Mode: 
- Checkpoints: task-7, task-8, phase-3-review-2
- Verify: verify passed: gv-fix 200ms, generate 500ms, mod 0s, lint reused, changed: internal/web/build_fits_test.go, test 6.2s, betterleaks 100ms; skipped: actionlint (no matching files), shellcheck (no matching files), hadolint (no matching files), weekly-stats-test (no matching files)
- Rounds used: 2 of 3; verify failures: 0
