---
slug: leg-value-tags
run: 20261201-183833-leg-value-tags
outcome: done
generated: 2026-12-01T19:04:50Z
---

# Run summary: leg-value-tags

## Outcome

- Status: done
- Branch: leg-value-tags
- Close-out: written
- Close: pending
- Final verdict: agy@gemini-4-neon-low approved (issues: 0)

## Totals

- Tasks: 5 of 5
- Phases: 3
- Checkpoints: 6
- Duration: 23m24s
- Cost: $—
- Fresh input tokens: 1132285
- Cache read tokens: 11736232
- Cache write tokens: 0
- Output tokens: 164154

| Model | Tokens | Cost |
| --- | ---: | ---: |
| gemini-4-hydrogen-medium | 10678345 | $— |
| gemini-4-neon-low | 2354326 | $— |

## Phases

### Phase 1: Core analyzer price tags, verdicts, and catalog

Tasks:

- [x] Add `PriceTag` (`Good Price` ≥ 88, `Fair Price` 85–87, `Rip Off` ≤ 84), `PriceTags()`, `Slug()`, `ParsePriceTag`, and `ValueGrade.Tag` in `internal/analyzer/value.go`, split `parlayLetter` into `internal/analyzer/parlay.go`, re-key `valueVerdicts` and `valueVerdictFallbacks` on `PriceTag`, update `sectionCatalog` in `internal/analyzer/catalog.go`, and update `internal/analyzer` unit and copy tests.

Phase totals: 1 checkpoints, 4m36s, $—, 1509073 input / 22107 output / 1395597 cache read / 0 cache write tokens

Checkpoints: task-1 Review fixes: 0 Integration checks: 0

#### Done

### Task 1: Add `PriceTag` (`Good Price` ≥ 88, `Fair Price` 85–87, `Rip Off` ≤ 84), `PriceTags()`, `Slug()`, `ParsePriceTag`, and `ValueGrade.Tag` in `internal/analyzer/value.go`, split `parlayLetter` into `internal/analyzer/parlay.go`, re-key `valueVerdicts` and `valueVerdictFallbacks` on `PriceTag`, update `sectionCatalog` in `internal/analyzer/catalog.go`, and update `internal/analyzer` unit and copy tests.

- Added `PriceTag` (`PriceTagGood`, `PriceTagFair`, `PriceTagRipOff`), `PriceTags()`, `(PriceTag).Slug()`, `ParsePriceTag`, `valuePriceTag`, and `ValueGrade.Tag` in `internal/analyzer/value.go`, keeping `ValueGrade.Letter` populated as a temporary bridge.
- Split `parlayLetter` and `parlayVerdictKey` into `internal/analyzer/parlay.go` and updated `gradeParlay` to check `report.Value.Tag == ""`.
- Re-keyed `valueVerdicts` and `valueVerdictFallbacks` on `PriceTag` and updated `sectionCatalog` (`value_grade` entry) in `internal/analyzer/catalog.go` to describe Price tags and score bands.
- Updated `internal/analyzer/value_test.go`, `internal/analyzer/value_copy_test.go`, `internal/analyzer/parlay_internal_test.go`, and `internal/analyzer/parlay_test.go`, adding boundary and helper tests for `PriceTag`.

### Phase 2: Pick board, explorer, and replay integration

Tasks:

- [x] Update `SelectHighlights`, `gradeSections`, and `groupGradeScore` in `internal/board` to use `Value.Tag` and `analyzer.PriceTagGood` (`price_good` / `price_fair` / `price_rip_off` buckets), and update `internal/board` tests.
- [x] Replace `ExploreQuery.Grades` / `ExploreResult.GradeCounts` with `PriceTags` / `PriceTagCounts` in `internal/board/explorer.go` alongside the explorer chip wiring in `internal/web/research.go`, update `BuildRecordGrades` in `internal/replay/record.go` to store `string(report.Value.Tag)` for legs while keeping `Parlay.Letter` for slips, and update explorer, research, and replay tests.

Phase totals: 2 checkpoints, 6m35s, $—, 3018146 input / 44214 output / 2791194 cache read / 0 cache write tokens

Checkpoints: task-2, task-3 Review fixes: 0 Integration checks: 0

#### Done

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

### Phase 3: Web pills, styling, Letter removal, and docs

Tasks:

- [x] Add `.price-good`, `.price-fair`, and `.price-rip-off` styles in `web/tailwind/input.css` (and regenerate `web/static/app.css`), add `priceTagClass` in `internal/web/analyzer.go`, migrate `ValuePillView`, `leg-review-pills` (phone-safe `whitespace-nowrap`), slate game-card badges (`internal/web/pick.go`), Record Book member leg badge styling (`internal/web/record.go`), and `/docs/grading` (`web/templates/analyzer_guide.html`, `internal/web/docs.go`), then remove the temporary `ValueGrade.Letter` field and update all `internal/web` tests.
- [x] Docs: amend `ARCHITECTURE.md` (`### Grading and review` diagram, caption, and prose) and `GLOSSARY.md` (redefine `## Value grade` as `## Price tag` and update `## Parlay grade` and `## Fair reference` cross-references), and update `docs/concepts/analyzer.md` and `docs/reference/analyzer-rules.md` to document the three price tags and cutpoints.

Phase totals: 3 checkpoints, 11m29s, $—, 6661598 input / 91326 output / 6043019 cache read / 0 cache write tokens

Checkpoints: task-4, task-5, final Review fixes: 0 Integration checks: 0

#### Done

### Task 4: Add `.price-good`, `.price-fair`, and `.price-rip-off` styles in `web/tailwind/input.css` (and regenerate `web/static/app.css`), add `priceTagClass` in `internal/web/analyzer.go`, migrate `ValuePillView`, `leg-review-pills` (phone-safe `whitespace-nowrap`), slate game-card badges (`internal/web/pick.go`), Record Book member leg badge styling (`internal/web/record.go`), and `/docs/grading` (`web/templates/analyzer_guide.html`, `internal/web/docs.go`), then remove the temporary `ValueGrade.Letter` field and update all `internal/web` tests.

- Added `.price-good`, `.price-fair`, and `.price-rip-off` styles in `web/tailwind/input.css`, regenerated `web/static/app.css`, and extended `web/embed_test.go` to cover the `.price-*` rules.
- Added `priceTagClass` in `internal/web/analyzer.go` and migrated `ValuePillView` (`internal/web/review.go`) and `leg-review-pills` (`web/templates/partials.html`) with `whitespace-nowrap`, `data-value-pill` slugs, and updated receipt headers.
- Migrated slate game-card badges (`internal/web/pick.go`, `web/templates/partials.html`) to `Good Price` / `Fair Price` / `Rip Off` counts, and updated Record Book member leg badge styling (`internal/web/record.go`) to use `priceTagClass` while keeping `gradeClass` for slip grades.
- Updated `/docs/grading` and docs hub copy (`web/templates/analyzer_guide.html`, `internal/web/docs.go`) for single-leg Price tags while preserving `#value-grade`.
- Removed the temporary `ValueGrade.Letter` field (`internal/analyzer/value.go`) and updated all `internal/analyzer`, `internal/board`, and `internal/web` tests.

### Task 5: Docs: amend `ARCHITECTURE.md` (`### Grading and review` diagram, caption, and prose) and `GLOSSARY.md` (redefine `## Value grade` as `## Price tag` and update `## Parlay grade` and `## Fair reference` cross-references), and update `docs/concepts/analyzer.md` and `docs/reference/analyzer-rules.md` to document the three price tags and cutpoints.

- Amended `ARCHITECTURE.md` (`### Grading and review` diagram, caption, and prose) to replace **Value grade** with **Price tag**.
- Updated `GLOSSARY.md` by redefining `## Value grade` as `## Price tag` (`Good Price` 88+, `Fair Price` 85–87, `Rip Off` 84 or lower) and updating cross-references in `## Parlay grade` and `## Fair reference`.
- Updated `docs/concepts/analyzer.md` and `docs/reference/analyzer-rules.md` to document `PriceTag` (`Good Price`, `Fair Price`, `Rip Off`), its score cutpoints, updated verdict examples, and `Good Price` highlight selection while keeping `ParlayGrade` on `A`–`F` slip bands.
- Verified `good-vibes docs lint` passes with 0 errors and no warnings on the updated files.

## Final gate

- Rounds used: 1; verify failures: 0
- Final verify: passed
- Open issues: none

## Ship

- Sync: none
- Recipe: ask
