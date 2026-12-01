## Done

- Added `PriceTag` (`PriceTagGood`, `PriceTagFair`, `PriceTagRipOff`), `PriceTags()`, `(PriceTag).Slug()`, `ParsePriceTag`, `valuePriceTag`, and `ValueGrade.Tag` in `internal/analyzer/value.go`, keeping `ValueGrade.Letter` populated as a temporary bridge.
- Split `parlayLetter` and `parlayVerdictKey` into `internal/analyzer/parlay.go` and updated `gradeParlay` to check `report.Value.Tag == ""`.
- Re-keyed `valueVerdicts` and `valueVerdictFallbacks` on `PriceTag` and updated `sectionCatalog` (`value_grade` entry) in `internal/analyzer/catalog.go` to describe Price tags and score bands.
- Updated `internal/analyzer/value_test.go`, `internal/analyzer/value_copy_test.go`, `internal/analyzer/parlay_internal_test.go`, and `internal/analyzer/parlay_test.go`, adding boundary and helper tests for `PriceTag`.

## Deviations

`parlayVerdicts` in `internal/analyzer/parlay.go` previously reused `valueVerdictKey` from `value.go`; added a separate `parlayVerdictKey` in `parlay.go` when re-keying `valueVerdictKey` on `PriceTag`.

## Open issues

None.

## Next-phase notes

`ValueGrade.Letter` remains populated via `parlayLetter(score)` for downstream callers until Phase 3 removes it.
