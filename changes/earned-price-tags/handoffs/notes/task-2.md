## Done

- Replaced the cutpoint tag decision with the evidence rule: `Good Price` needs a positive measured row and a score of 88 or higher; `Rip Off` needs a material measured negative (chalk, poor price, or 3+ hold points over 5%) or two negatives; everything else is `Fair Price`. `Rip Off` is checked first and `hold_drag_est` never scores or decides.
- Reworked verdicts so a nothing-measured `Fair Price` reads "No market read yet. Nothing was measured against this price.", while a measured fair leg reads "Fair price. Nothing measured wrong."; `hold_drag_est` never becomes the deciding row.
- Added the `hold_drag_est` catalog entry with points `0`, clarified `hold_drag` as measured-only, and rewrote the `value_grade` section rule around the evidence rule instead of cutpoints.
- Updated analyzer tests for the tag boundaries, verdict copy, catalog entries, and positive-row/boundary cases; adjusted board, replay, and web fixtures and expectations so the full short suite passes under the new tag mix.

## Deviations

None from the design. Existing board, replay, and web fixtures that relied on a 90 score alone being `Good Price` were updated to either supply measured positive rows or expect `Fair Price`; the explorer fixture now reflects its one key-number `Good Price` row and eight `Fair Price` rows.

## Open issues

- The balanced and longshot board highlight pools still select only `Good Price` rows (except Safe, which already widens to `Fair Price`). Phase 2's board-reader task still needs to add Fair fallback there and pin that none emit `Rip Off`.
- The Signals fixture now carries three intended `Good Price` rows (Buffalo ML, Allen PASS_YDS, Shakir REC_YDS over), matching the pre-Task-1 sample after extra books provide positive price rows.

## Next-phase notes

- Phase 2 should check highlights Quick Picks, Signals, optimizer, and explorer against the new tags and add explicit Fair-fallback tests.
- Phase 2 still needs to bump `eval.SnapshotVersion`, pin the new version, and keep empty `Good Price` policy rows printing.
- The docs pass remains Task 3: analyzer rules, analyzer concept page, glossary `Price tag`/`Signal` entries, and web docs copy.

## Commit

feat(analyzer): earn Price tags from evidence

The score cutpoints let an unmeasured 90 score read as Good Price and let a guessed hold drag a leg down, so the tag now requires measured evidence while guessed hold stays a note.
