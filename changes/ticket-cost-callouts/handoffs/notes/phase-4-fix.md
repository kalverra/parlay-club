## Done

- Anchored the fair-leg receipt test to the actual Price heading markup, so deleting the heading fails the suite.
- Reworded both `docs/concepts/slips.md` descriptions of leg pills: a Price pill shows only for `Good Price` or `Rip Off`, and a `Fair Price` leg's verdict and rows sit in its chance receipt.
- Updated `LegReviewView` and `ValuePillView` comments and documented what `Has` (the leg was graded) and `Badge` (the tag renders its own pill) mean.

## Deviations

- None.

## Open issues

- None.

## Next-phase notes

- `ValuePillView.Has` still means "graded"; use `Badge` to decide whether a separate pill renders so a fair leg stays inside the Hit chance receipt.

## Commit

fix(web): tighten Fair Price badge coverage and docs

The Fair Price phase left the receipt heading test matching unrelated text, documented the old two-pill rule twice, and left the pill view comments describing the old layout. The test now checks the heading section and the docs and comments match the one-pill behavior.
