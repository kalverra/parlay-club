# Task 7

## Done

- Added `analyzer.MarketQuoteForLeg` in `internal/analyzer/quote.go` as a thin exported wrapper over `marketQuoteForLeg` so `internal/research` reuses canonical quote-key lookup.
- Added `internal/research/builder.go` with `BuildBestFits`, `BestFitsFilter`, `BestFitsInput`, `BestFitsResult`, `BestFitCard`, and visual proof structs (`PriceSpectrum`, `L5Proof`, `OpportunityProof`, `DefenseProof`, `VacatedUsageProof`, `FitImpact`).
- Ranked candidates cross-game first on multi-game slates, strict `+EV` (`EV.Positive`) first when present, and honest low-vig plus statistical backing otherwise; dropped already-picked legs and Red construction conflicts.
- Prefiltered candidates to `maxBestFitReviewPool` (28) before running `analyzer.ReviewSlip` deltas, capping default output at `DefaultBestFitsLimit` (15) with filter counts (`all`, `ev`, `stats`, `lines`, `props`).
- Added `internal/research/builder_test.go` covering ranking order, strict `+EV` gating (excluding one-way ATD estimates), visual proof geometry, Red conflict filtering, empty-data degradation, and 512-row latency (<100 ms); verified with `go test -short ./internal/analyzer ./internal/research` and `golangci-lint run ./internal/analyzer/... ./internal/research/...`.

## Deviations

Exported `analyzer.MarketQuoteForLeg` in `internal/analyzer/quote.go` to reuse existing quote-key normalization instead of duplicating it in `internal/research`.

## Open issues

None.

## Next-phase notes

Task 8 can call `research.BuildBestFits` from the `Best Fits` branch in `internal/web`, render the proof structs (`Price`, `L5`, `Opportunity`, `Defense`, `Vacated`, `Impact`) alongside the Auto-Finish strip (`board.OptimizeParlays`), and flip `normalizeBuildView`'s default from `explore` to `fits`.
