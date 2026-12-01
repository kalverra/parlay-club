# Phase 1: Phase 1: Core analyzer price tags, verdicts, and catalog

## Done

### Task 1: Add `PriceTag` (`Good Price` ≥ 88, `Fair Price` 85–87, `Rip Off` ≤ 84), `PriceTags()`, `Slug()`, `ParsePriceTag`, and `ValueGrade.Tag` in `internal/analyzer/value.go`, split `parlayLetter` into `internal/analyzer/parlay.go`, re-key `valueVerdicts` and `valueVerdictFallbacks` on `PriceTag`, update `sectionCatalog` in `internal/analyzer/catalog.go`, and update `internal/analyzer` unit and copy tests.

- Added `PriceTag` (`PriceTagGood`, `PriceTagFair`, `PriceTagRipOff`), `PriceTags()`, `(PriceTag).Slug()`, `ParsePriceTag`, `valuePriceTag`, and `ValueGrade.Tag` in `internal/analyzer/value.go`, keeping `ValueGrade.Letter` populated as a temporary bridge.
- Split `parlayLetter` and `parlayVerdictKey` into `internal/analyzer/parlay.go` and updated `gradeParlay` to check `report.Value.Tag == ""`.
- Re-keyed `valueVerdicts` and `valueVerdictFallbacks` on `PriceTag` and updated `sectionCatalog` (`value_grade` entry) in `internal/analyzer/catalog.go` to describe Price tags and score bands.
- Updated `internal/analyzer/value_test.go`, `internal/analyzer/value_copy_test.go`, `internal/analyzer/parlay_internal_test.go`, and `internal/analyzer/parlay_test.go`, adding boundary and helper tests for `PriceTag`.

## Deviations

### Task 1

`parlayVerdicts` in `internal/analyzer/parlay.go` previously reused `valueVerdictKey` from `value.go`; added a separate `parlayVerdictKey` in `parlay.go` when re-keying `valueVerdictKey` on `PriceTag`.

## Open issues

None.

## Next-phase notes

### Task 1

`ValueGrade.Letter` remains populated via `parlayLetter(score)` for downstream callers until Phase 3 removes it.

## Files touched

- `internal/analyzer/catalog.go`
- `internal/analyzer/parlay.go`
- `internal/analyzer/parlay_internal_test.go`
- `internal/analyzer/parlay_test.go`
- `internal/analyzer/value.go`
- `internal/analyzer/value_copy_test.go`
- `internal/analyzer/value_test.go`

## Run log

- Mode: 
- Checkpoints: task-1
- Verify: verify passed: generate 500ms, lint reused, test 11.3s; skipped: actionlint (no matching files)
- Rounds used: 1 of 2; verify failures: 1
