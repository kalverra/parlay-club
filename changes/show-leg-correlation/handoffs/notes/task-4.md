## Done

- Added `SlipView.ShowPairs`, rendered the lazy `data-slip-pairs-slot` after the review block on open and pre-kickoff locked layouts, and cleared `ShowPairs` in `NewShareHandler`. The slot eligibility check lives in `showsSlipPairs` so `buildSlipPage` stays under the cyclomatic-complexity gate.
- Added tests for the slot on open and locked pages, its absence on live, graded, and share pages, and for the slip page and panel never touching `EvalCache.Get` (using a source that fails the test if loaded).
- Updated `docs/reference/routes.md`, the hub section of `docs/concepts/slips.md`, and the report readers and `correlation` context note in `docs/concepts/docs-hub.md`, trimming nearby prose to keep the route and slips line budgets.
- Ran the phone check against the production clone report (`EVAL_REPORT_FILE` generated from the 2026-12-29 backup) on slips with 1, 3, and 15 pairs at 375px in `paper-turf` (dark) and `almanac` (light): zero horizontal overflow, no card overflow, 44px disclosure targets, and the 15-pair card keeps the top three linked pairs with both directions represented behind `All 15 pairs`.

## Deviations

None.

## Open issues

None.

## Next-phase notes

- The slot only appears in the open and pre-kickoff locked layouts (the `LOCKED` branch and open `else` branch); live, graded, Versus lobby/revealed, and share templates do not render it.
- Phone-check fixtures live only in the gitignored `data/` clone copy; the production report was generated to `data/market-eval.json` and is also gitignored.

## Commit

feat(web): slot slip pair readout into panel

Show same-game leg correlations as a lazy fragment so the slip page keeps rendering without waiting on the eval report and looks unchanged when the report is missing.
