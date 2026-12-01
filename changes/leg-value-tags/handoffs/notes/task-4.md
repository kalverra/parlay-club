## Done

- Added `.price-good`, `.price-fair`, and `.price-rip-off` styles in `web/tailwind/input.css`, regenerated `web/static/app.css`, and extended `web/embed_test.go` to cover the `.price-*` rules.
- Added `priceTagClass` in `internal/web/analyzer.go` and migrated `ValuePillView` (`internal/web/review.go`) and `leg-review-pills` (`web/templates/partials.html`) with `whitespace-nowrap`, `data-value-pill` slugs, and updated receipt headers.
- Migrated slate game-card badges (`internal/web/pick.go`, `web/templates/partials.html`) to `Good Price` / `Fair Price` / `Rip Off` counts, and updated Record Book member leg badge styling (`internal/web/record.go`) to use `priceTagClass` while keeping `gradeClass` for slip grades.
- Updated `/docs/grading` and docs hub copy (`web/templates/analyzer_guide.html`, `internal/web/docs.go`) for single-leg Price tags while preserving `#value-grade`.
- Removed the temporary `ValueGrade.Letter` field (`internal/analyzer/value.go`) and updated all `internal/analyzer`, `internal/board`, and `internal/web` tests.

## Deviations

None.

## Open issues

None.

## Next-phase notes

All code callers of `ValueGrade` now read `Tag` and `ValueGrade.Letter` is removed. The remaining task in Phase 3 can focus on documentation updates (`ARCHITECTURE.md`, `GLOSSARY.md`, `docs/`) and final verification.

## Commit

Migrate web pills and badges to price tags

Single-leg value grades now render as Good Price, Fair Price, and Rip Off pills across the slip, pick board, Record Book, and grading guide instead of A-F letters. Removing the temporary ValueGrade.Letter field ensures all callers use the typed PriceTag consistently while keeping ParlayGrade letters intact.
