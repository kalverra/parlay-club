## Done

- Added `PriceChanceView` and the `price-chance` partial, printing the chance first, `implied` only when the chance came from a raw price, a dash for unpriced legs, an aria-label for both, and keeping `data-live-key` on the price.
- Converted Best Fits, game scripts and their same-game pair, Auto-Finish legs and total, the Best Fits Fair/Book price bar, the Build dock and its legs, the pick board cells and picked-alt bar, and the pick tray/dock combined prices to the shared partial.
- Combined prices now use `analyzer.CombineHitChances` over their legs, including Auto-Finish totals with existing slip legs and the Build and Pick docks.
- Added `TestTemplatesPairEveryPriceWithAChance` with the remaining unconverted templates and a reasoned `HideChance` list, and widened `TestTemplatesContainNoOneInCopy` to catch `x in y` and `x times in y` copy in templates and glossary strings.
- Resolved read-only (locked/graded) pick board row chances through `analyzer.FairProbResolver` over cached odds, and removed the `build_fits.go`, `build_workbench.go`, and `pick.go` entries from the analyzer price guard allowlist.

## Deviations

- `PriceChanceView` also carries optional `Class`, `PriceClass`, `ChanceClass`, `LiveKey`, and `AriaLabel` fields so existing typography and live-flash keys stay intact; the constructor is still formatting-only over an American price and `analyzer.HitChance`.
- Chrome rows that already render a chance pill (`PickRowView` cells and `TrayLegView` rows) set `HideChance`, keeping the existing review pill and receipt as the one visible chance.
- The Best Fits Fair price chance uses `analyzer.HitChanceFromPrice`, so it honestly labels as implied per the raw-price rule.
- Updated the existing pick dock test to expect the fair combined chance (`29%`) instead of the old raw combined `implied` (`31%`), since the dock now combines leg `HitChance`s.
- Removed the pick tray header's separate "Hit chance" text now that the combined price itself carries the combined chance.

## Open issues

- `TestTemplatesPairEveryPriceWithAChance` still allowlists `templates/partials.html` (remaining slip/share/research/live/highlight surfaces belong to Phase 3), plus `pickem.html`, `research_bet.html`, `recap.html`, `market_eval.html`, and the `record_*.html` templates for later phases.
- `TestHideChanceIsListed` currently lists `pickRowView` and `buildTrayLegs`; later phases adding `HideChance` must add a reasoned entry.
- Pick board and tray rows still show the chance through the existing review pill (`HideChance` hides it in the partial); pick market buttons keep their separate percent span beside the hidden-chance price pair.

## Next-phase notes

- `newPriceChanceView` and `PriceChanceView.withHitChance` are ready for the remaining rows; `price-chance` is also registered in `partialFiles` for direct `RenderPartial` tests.
- `fillReadOnlyRowHitChances` resolves row chances from cached odds without loading full signals; reuse it if another read-only board path appears.
- `PickDockView.CombinedPriceChance`, `BuildWorkbenchView.CombinedPriceChance`, and `TrayLegView.PriceChance` are populated for the pick and Build surfaces; Phase 3 can follow the same pattern for slip, live, share, and Versus rows.
- Old plain fields (`Odds`, `CombinedImplied`, `Implied`, etc.) were kept where existing views or tests may reference them, but templates now render the shared partial.

## Commit

feat(web): pair prices with hit chances

Players should not have to do implied-probability math in their heads, so display views now draw prices and chances through one analyzer-backed partial, with guard tests keeping future templates from printing bare prices.
