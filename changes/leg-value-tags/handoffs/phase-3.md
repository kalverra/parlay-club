# Phase 3: Phase 3: Web pills, styling, Letter removal, and docs

## Done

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

## Deviations

None.

## Open issues

None.

## Next-phase notes

### Task 4

All code callers of `ValueGrade` now read `Tag` and `ValueGrade.Letter` is removed. The remaining task in Phase 3 can focus on documentation updates (`ARCHITECTURE.md`, `GLOSSARY.md`, `docs/`) and final verification.

### Task 5

All Phase 3 tasks and documentation updates are complete and ready for close-out.

## Files touched

- `ARCHITECTURE.md`
- `GLOSSARY.md`
- `docs/concepts/analyzer.md`
- `docs/reference/analyzer-rules.md`
- `internal/analyzer/parlay_internal_test.go`
- `internal/analyzer/value.go`
- `internal/analyzer/value_test.go`
- `internal/board/explorer_test.go`
- `internal/web/analyzer.go`
- `internal/web/analyzer_test.go`
- `internal/web/docs.go`
- `internal/web/pick.go`
- `internal/web/pick_test.go`
- `internal/web/record.go`
- `internal/web/record_unit_test.go`
- `internal/web/review.go`
- `internal/web/slips_test.go`
- `web/embed_test.go`
- `web/static/app.css`
- `web/tailwind/input.css`
- `web/templates/analyzer_guide.html`
- `web/templates/partials.html`

## Run log

- Mode: 
- Checkpoints: task-4, task-5
- Verify: verify passed: test 700ms; skipped: generate (no matching files), lint (no matching files), actionlint (no matching files)
- Rounds used: 1 of 2; verify failures: 0
