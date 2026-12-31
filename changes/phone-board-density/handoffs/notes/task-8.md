## Done

- Conformed `bankroll.html`, `recap.html`, `groups.html`, and `profile.html` to `.ui-card-pad`, compact header/spacing rhythm, `.ui-identity-wrap` for primary names and titles, hairline `.ui-row-list` / `.ui-row-item` lists for ledger entries, Kelly samples, and club members, and `>= 44px` controls including radio tiles, inputs, selects, and inline profile links.
- Switched Bankroll's base-unit presets to `.ui-chip--compact` with `gap-y-2` separation, tightened the settings panels and Recap's share card, and moved Recap's Share Recap and Open Record Book controls onto shared `.ui-btn` classes.
- Updated affected class assertions in `bankroll_test.go`, `slips_test.go`, `contrast_test.go`, `static_test.go`, and `template_components_test.go`.
- Verified `#recap-share-card` html2canvas capture in headless Chrome at `412 × 915` against the synthetic sandbox Week 8 recap: captures rendered non-empty 784px-wide canvases in `paper-turf`, `almanac`, and `redzone` with no horizontal overflow (`scrollWidth = 412`).
- Verified `go test -short ./...` passes across the repository.

## Deviations

- None.

## Open issues

- Inline links in the Recap awards (`Slip →`) remain compact text links; Profile's bankroll and market-eval links now carry `min-h-11`, and the Profile member switch relies on `.ui-switch::after` for its expanded 44px hit area.
- Bankroll's peer-checked radio tiles use `min-h-11` 44px boxes rather than `.ui-segmented` markup so the existing form and peer-selected styling stay unchanged.

## Next-phase notes

- The phone audit's touch check should count `.ui-switch::after` and radio tile spans as 44px targets, and should decide whether compact inline text links such as Recap's `Slip →` are excluded.
- Keep `#recap-share-card` free of forms/admin controls and preserve its `data-share-card` / `data-weekly-recap` hooks; the updated responsive padding/spacing class is pinned in `internal/web/contrast_test.go`.
- Updated template anchors in `static_test.go` now expect Profile's `space-y-2.5 sm:space-y-4` section and Groups' `ui-card ui-card-pad space-y-3 sm:space-y-4` card class; reuse those exact patterns for future guard additions.

## Commit

feat(ui): compact bankroll and club screens

Bankroll, Recap, Groups, and Profile still used older desktop-leaning spacing, ad hoc card padding, clipped titles, and sub-44px form controls on phones. They now share the phone density primitives, hairline lists, wrapped identities, and full-size touch targets, with Recap's html2canvas share capture verified in headless Chrome.
