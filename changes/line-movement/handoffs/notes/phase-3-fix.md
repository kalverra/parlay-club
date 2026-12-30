# Phase 3 fix: Unified movement badge across pick board, open slips, and placed slips

## Done

- `savedLegQuotePoint` was folded into `legStoredQuotePoint`, which now handles both baseline and fallback use with the stored `(leg.Line, leg.Odds)` pair, so a re-synced leg no longer invents a saved quote from `original_line` plus the new line's price or keeps the "sync to update your slip" caption when it already matches the market; `original_line` still feeds the export footer's moved-leg count only.
- `buildLegMovementViews` evaluates the baseline against every candidate book quote and uses the first quote that clears the movement threshold, preserving split-book `FD`/`DK` attribution even when the preferred book still sits at the baseline.
- Placement snapshots now default their Hit chance to implied (`NoVig` false) because `hit_pct` does not persist whether it came from the fair resolver or the raw price fallback.
- Removed the write-only `PickRowView.DriftNote` and `TrayLegView.DriftNote` fields, their assignments, and the unreachable `pick-drift-strip` fallback branch, and clarified in `docs/concepts/slips.md` that the first-seen opening row is open-slip only.
- Added tests for re-synced legs, single-book moves, and the authenticated share-card preview's `hidePlacement` path, and updated the locked drift test to auto-sync after its initial badge; ran the 375px browser check in both `paper-turf` and `redzone` on the open slip, pick board, and locked placed slip with no horizontal overflow and readable disclosure text.

## Deviations

- None.

## Open issues

- None.

## Next-phase notes

- Placement snapshot Hit chances render as `N% implied` unless a chance-source column is added later; `hit_pct` alone cannot prove a de-vigged chance.
- `original_line` remains for `MovedLegCount`'s quiet export note, not for movement badge baselines.

## Commit

fix(web): keep movement quotes and split books

Re-synced legs paired an old line with the new price, and a book holding the baseline hid the other book's move. The badge now compares one real quote and picks the book that moved, while placed chances stay labeled implied and dead drift plumbing is gone.
