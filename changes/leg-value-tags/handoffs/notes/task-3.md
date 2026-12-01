# Task 3

## Done

- Replaced `ExploreQuery.Grades` and `ExploreResult.GradeCounts` with `PriceTags []analyzer.PriceTag` and `PriceTagCounts map[analyzer.PriceTag]int` in `internal/board/explorer.go`, normalizing inputs with `analyzer.ParsePriceTag` and pre-populating counts from `analyzer.PriceTags()`.
- Updated `internal/web/research.go` (`normalizeResearchGrade`, `researchPriceTags`, `buildExplore`, and `researchGradeChips`) to render four price-tag chips (`All`, `Good Price`, `Fair Price`, `Rip Off`) backed by `""`, `good`, `fair`, and `rip_off` query values and `ExploreResult.PriceTagCounts`.
- Updated `BuildRecordGrades` in `internal/replay/record.go` to store `string(report.Value.Tag)` in `grades.Legs` while keeping `review.Parlay.Letter` in `grades.Slips`.
- Updated `internal/board/explorer_test.go`, `internal/web/research_test.go`, and `internal/replay/record_test.go`, and verified `golangci-lint run ./internal/board/... ./internal/replay/... ./internal/web/...` and `go test -short ./...` pass.

## Deviations

None.

## Open issues

None.

## Next-phase notes

- `ResearchExploreView.Grade`, `ResearchExploreView.GradeChips`, and the `grade` query parameter name were preserved in `internal/web/research.go` so `web/templates/partials.html` continues to work; Phase 3 can update template labels if desired and remove `ValueGrade.Letter`.
- `BuildRecordGrades` now stores `Good Price` / `Fair Price` / `Rip Off` strings in `grades.Legs`, which `internal/web/record.go` (`buildMemberBets`) will style with `priceTagClass` in Phase 3.

## Commit

Use price tags in explorer, research, and replay

Migrates the research explorer, web explorer chips, and replay leg grade
cache from legacy single-leg A-F letters to single-leg price tags while
preserving A-F Parlay grades for slips.
