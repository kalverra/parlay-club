# Final fix note

## Done

- Kept the slate card's lines row on one line at 412px: dropped the duplicated `Prefix` from the card's split-line badge and limited the card to one badge, preferring the spread badge when both lines split (a total-only split still shows its badge).
- Added assertions in `TestPickBoardRendersSplitLinesWithHomeBookFirst` using a fixture where both spread and total split, proving the card renders only the spread badge and no price-chance markup.
- Renamed `TestPickBoardSurfacesAGradeCountsAndTopPlaysInGame` to `TestPickBoardShowsGameShelfAndNoCardPriceHooks`.
- Updated the slate card split-badge wording in `docs/concepts/slips.md` and `docs/reference/routes.md` to match the single-badge behavior.

## Manual pass

- Rendered a slate where both spread and total split in headless Chrome at 360×800, 412×915, and 448×997. At 412px the lines row measured 29px tall with all items on one row (no wrap), card width 390px, and `scrollWidth` equal to viewport width at every size. Before the fix the same fixture wrapped the lines row to 53px across two rows.
- `mise run phone-audit`: 84 checks passed across 14 routes, 3 viewports, and themes paper-turf and almanac.
- `good-vibes verify --exec -- go test -race ./...` passed, as did `golangci-lint run ./internal/web/...` (0 issues) and `good-vibes docs lint` (0 errors, pre-existing warnings).

## Deviations

None.

## Open issues

None.

## Next-phase notes

None.

## Commit

fix(pick): keep slate card lines row to one line

A card whose spread and total both split rendered two badges plus duplicated prefixes, wrapping the lines row to two lines at 412px. Keeping one prefix-free badge per card preserves the books-disagree signal without growing the card past four rows.
