# Phase 2: Phase 2: Pick board, explorer, and replay integration

## Done

### Task 2: Update `SelectHighlights`, `gradeSections`, and `groupGradeScore` in `internal/board` to use `Value.Tag` and `analyzer.PriceTagGood` (`price_good` / `price_fair` / `price_rip_off` buckets), and update `internal/board` tests.

- Updated `SelectHighlights` in `internal/board/highlights.go` to skip ungraded rows using `report.Value.Tag == ""` and filter standalone legs and combo candidates using `report.Value.Tag == analyzer.PriceTagGood`.
- Updated `gradeSections` in `internal/board/board.go` to bucket rows by `analyzer.PriceTags()` into `price_good`, `price_fair`, and `price_rip_off` sections (with `Good Price`, `Fair Price`, and `Rip Off` labels/badges) plus `ungraded`.
- Updated `groupGradeScore` in `internal/board/board.go` to skip options where `option.Report.Value.Tag == ""`.
- Updated `internal/board/highlights_test.go`, `internal/board/highlights_fit_internal_test.go`, and `internal/board/board_test.go` to use `Value.Tag` and the new price-tag buckets, and verified `golangci-lint run ./internal/board/...` and `go test -short ./...` pass.

### Task 3: Replace `ExploreQuery.Grades` / `ExploreResult.GradeCounts` with `PriceTags` / `PriceTagCounts` in `internal/board/explorer.go` alongside the explorer chip wiring in `internal/web/research.go`, update `BuildRecordGrades` in `internal/replay/record.go` to store `string(report.Value.Tag)` for legs while keeping `Parlay.Letter` for slips, and update explorer, research, and replay tests.

- Replaced `ExploreQuery.Grades` and `ExploreResult.GradeCounts` with `PriceTags []analyzer.PriceTag` and `PriceTagCounts map[analyzer.PriceTag]int` in `internal/board/explorer.go`, normalizing inputs with `analyzer.ParsePriceTag` and pre-populating counts from `analyzer.PriceTags()`.
- Updated `internal/web/research.go` (`normalizeResearchGrade`, `researchPriceTags`, `buildExplore`, and `researchGradeChips`) to render four price-tag chips (`All`, `Good Price`, `Fair Price`, `Rip Off`) backed by `""`, `good`, `fair`, and `rip_off` query values and `ExploreResult.PriceTagCounts`.
- Updated `BuildRecordGrades` in `internal/replay/record.go` to store `string(report.Value.Tag)` in `grades.Legs` while keeping `review.Parlay.Letter` in `grades.Slips`.
- Updated `internal/board/explorer_test.go`, `internal/web/research_test.go`, and `internal/replay/record_test.go`, and verified `golangci-lint run ./internal/board/... ./internal/replay/... ./internal/web/...` and `go test -short ./...` pass.

## Deviations

None.

## Open issues

None.

## Next-phase notes

### Task 2

`internal/board/explorer.go` still reads `Value.Letter` and will be updated in the next task. `DetailSection.Badge` for `gradeSections` now carries `string(tag)` (`Good Price`, `Fair Price`, `Rip Off`), which `internal/web/pick.go` (`gameGradeBadgeClass`) will style in Phase 3.

### Task 3

- `ResearchExploreView.Grade`, `ResearchExploreView.GradeChips`, and the `grade` query parameter name were preserved in `internal/web/research.go` so `web/templates/partials.html` continues to work; Phase 3 can update template labels if desired and remove `ValueGrade.Letter`.
- `BuildRecordGrades` now stores `Good Price` / `Fair Price` / `Rip Off` strings in `grades.Legs`, which `internal/web/record.go` (`buildMemberBets`) will style with `priceTagClass` in Phase 3.

## Files touched

- `internal/board/board.go`
- `internal/board/board_test.go`
- `internal/board/explorer.go`
- `internal/board/explorer_test.go`
- `internal/board/highlights.go`
- `internal/board/highlights_fit_internal_test.go`
- `internal/board/highlights_test.go`
- `internal/replay/record.go`
- `internal/replay/record_test.go`
- `internal/web/research.go`
- `internal/web/research_test.go`

## Run log

- Mode: 
- Checkpoints: task-2, task-3
- Verify: verify passed: generate 600ms, lint 5.5s, test 9.6s; skipped: actionlint (no matching files)
- Rounds used: 1 of 2; verify failures: 0
