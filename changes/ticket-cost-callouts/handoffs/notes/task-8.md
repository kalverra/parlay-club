## Done

- Added `ValuePillView.Badge`, true only for `Good Price` and `Rip Off`, and hid the fair pill from `leg-value-pill`, `leg-live-review-pills`, the tray's closed leg row, and Record Book member leg history while leaving pick cells, market buttons, grouped views, filters, tables, guide, and glossary on the tag.
- Moved a `Fair Price` leg's verdict and rows into its Hit chance receipt under a plain "Price" heading with the guide link, left ungraded receipts with no Price part, and blanked the fair research `PriceLabel`.
- Reworded the highlights/Quick Picks help text to "no price problem" and the Film Room God and Glue Eater rules and explanations to "picks that weren't a Rip Off".
- Covered fair, `Good Price`, `Rip Off`, and ungraded cases with tests across the shared pill, slip and tray, research, Live, featured cards, and member history, plus research price labels and tag rules.
- Updated `GLOSSARY.md` (`Price tag`), `docs/concepts/analyzer.md`, `docs/concepts/slips.md`, and `docs/concepts/record-book.md`; the in-app FAQ answer now matches the badge behavior.

## Deviations

- Record Book member history builds its own tag pill from `LegGrade` rather than `ValuePillView`, so `RecordMemberBetView` gained `GradeBadge`, computed with the same `priceTagBadge` helper as `valuePillView`.
- Added `leg-live-review-pills` to `partialFiles` so the Live surface can be render-tested directly; the partial itself is unchanged.

## Open issues

- The old `ParlayGrade` and `parlay-grade` partial remain for Phase 6 cleanup, and other in-app docs copy still mentions A–F grades.
- `Fair Price` deliberately still appears in `analyzer.PriceTag`, `ValueGrade`, board pools, grouped board and tag filters, Record Book and market report tables, guide, and glossary; only leg-surface badges are hidden.
- A fair leg's moved facts reuse `data-value-receipt` inside the Hit chance receipt and add `data-price-part`; `data-value-pill` now appears only for `Good Price` and `Rip Off`.

## Next-phase notes

- Phase 5/6 can keep reading `ValuePillView.Has` and `RecordMemberBetView.Grade`; only `.Badge` and `.GradeBadge` decide whether a pill renders.
- `priceTagBadge` in `internal/web/review.go` is the single predicate for badge-worthy tags; reuse it on any new leg surface.
- `testHitChance` and `fairValuePill` helpers live in `internal/web/fair_price_test.go` for future render tests.

## Commit

feat(web): hide Fair Price badge on leg surfaces

Fair Price already had a tag for ranking, filters, and reports, but showing it as a pill made a neutral leg look checked and gave it a separate receipt. Good Price and Rip Off keep their badges while fair facts move into the Hit chance receipt, leaving an ungraded leg with no Price part.
