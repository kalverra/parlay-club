## Done

- Rewrote the guide's Parlay grade section and catalog rows as "Book's cut and callouts" at `#ticket-cost`, with cut mechanics and the three callout codes (`callout_conflict`, `callout_rip_off`, `callout_bloat`) documented.
- Kept the old `#parlay-grade` anchor as an empty target beside the new section and changed the guide nav, copy, and help bubbles (cut, callout, and the legacy partial) to `/docs/grading#ticket-cost`.
- Updated the guide/catalog render, anchor, and help-bubble tests, plus the docs that list guide anchors and bubble targets.
- Added `/docs/grading` to the phone audit and ran it: 90 checks passed across 15 routes, 3 viewports (360, 412, 448), and both default themes.

## Deviations

- The design only named the three callout codes; added cut row codes `book_cut`, `cut_guess`, `cut_skip`, and `cut_same_game` under the existing `CatalogParlay` kind to replace the retired grade rows.
- Added the grading guide route to `scripts/phone-audit.mjs` so the changed screen is checked at all three phone widths going forward.

## Open issues

- `CatalogParlay` and the web view field `.Parlay` keep their old names while carrying the cut/callout rows; Phase 6's cleanup should rename or remove them with the old grade.
- `docs/reference/analyzer-rules.md` still has its detailed `Parlay grade` section for the hidden grade; the guide no longer documents that score, so Phase 5/6 should fold the remaining grade docs into the cut/callout reference.
- The unused `parlay-grade` partial still exists for Phase 6 removal; its help bubble now points at `#ticket-cost`.

## Next-phase notes

- `Catalog()` now has section `ticket_cost` (`Book's cut and callouts`, anchor `ticket-cost`) and seven `CatalogParlay` rows anchored at `ticket-cost`; the rendered guide adds an empty `id="parlay-grade"` span inside the `ticket-cost` card.
- The guide template's finding list still renders `.Lints` from `lintCatalog`; Phase 3 can add finding `Kind`/`Short` labels and any new guide rows on top of the existing catalog shape.
- `TestGradingGuideRendersEveryCatalogRow`, `TestCatalogCoversEveryCode`, and `TestHelpBubblesTargetExistingDocsAnchors` now enforce the new anchor and bubble targets.

## Commit

docs(web): rewrite guide for cut and callouts

The old guide rows described the Parlay grade, which the slip no longer shows. The catalog now documents the book's cut and callout order at #ticket-cost while keeping #parlay-grade as an alias for old links.
