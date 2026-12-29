# Phase 2: Phase 2: Shared display, Build, and Pick-Em

## Done

### Task 3: Add `PriceChanceView` and the `price-chance` partial, use them for Best Fits, game…

- Added `PriceChanceView` and the `price-chance` partial, printing the chance first, `implied` only when the chance came from a raw price, a dash for unpriced legs, an aria-label for both, and keeping `data-live-key` on the price.
- Converted Best Fits, game scripts and their same-game pair, Auto-Finish legs and total, the Best Fits Fair/Book price bar, the Build dock and its legs, the pick board cells and picked-alt bar, and the pick tray/dock combined prices to the shared partial.
- Combined prices now use `analyzer.CombineHitChances` over their legs, including Auto-Finish totals with existing slip legs and the Build and Pick docks.
- Added `TestTemplatesPairEveryPriceWithAChance` with the remaining unconverted templates and a reasoned `HideChance` list, and widened `TestTemplatesContainNoOneInCopy` to catch `x in y` and `x times in y` copy in templates and glossary strings.
- Resolved read-only (locked/graded) pick board row chances through `analyzer.FairProbResolver` over cached odds, and removed the `build_fits.go`, `build_workbench.go`, and `pick.go` entries from the analyzer price guard allowlist.

### Task 4: Show the chance on each pick in the Pick-Em to parlay sheet from the odds already…

- Pick-Em to parlay sheet options now carry a `PriceChanceView` resolved with `analyzer.FairProbResolver.HitChance` over the cached week odds the handler already loads, and the dialog renders the shared `price-chance` partial.
- Pick-Em slate team moneyline prices also render through the shared partial with their resolved chance, so no Pick-Em price is bare.
- Removed `templates/pickem.html` from `TestTemplatesPairEveryPriceWithAChance`'s unconverted list.
- Added handler tests covering fair chances (`58%` at `-145`, `42%` at `+125`), implied fallback (`52% implied` at default `-110`), HTMX out-of-band sheet refresh, and zero odds refresher calls.
- Updated `docs/concepts/pick-em.md` for the card and sheet chance display.

## Deviations

### Task 3

- `PriceChanceView` also carries optional `Class`, `PriceClass`, `ChanceClass`, `LiveKey`, and `AriaLabel` fields so existing typography and live-flash keys stay intact; the constructor is still formatting-only over an American price and `analyzer.HitChance`.
- Chrome rows that already render a chance pill (`PickRowView` cells and `TrayLegView` rows) set `HideChance`, keeping the existing review pill and receipt as the one visible chance.
- The Best Fits Fair price chance uses `analyzer.HitChanceFromPrice`, so it honestly labels as implied per the raw-price rule.
- Updated the existing pick dock test to expect the fair combined chance (`29%`) instead of the old raw combined `implied` (`31%`), since the dock now combines leg `HitChance`s.
- Removed the pick tray header's separate "Hit chance" text now that the combined price itself carries the combined chance.

### Task 4

- `RenderPartial` only parsed `partials.html` when rendering a partial defined there, so the page-backed `pickem-card-swap` partial could not resolve `price-chance` on HTMX mutations. It now loads `partialsFile` for page-backed partials too.
- The design's "Where it goes" table named only the Pick-Em to parlay sheet, but the slate team buttons also print cached moneyline prices. Converted those to the shared partial as well to meet the change's every-visible-price rule.

## Open issues

### Task 3

- `TestTemplatesPairEveryPriceWithAChance` still allowlists `templates/partials.html` (remaining slip/share/research/live/highlight surfaces belong to Phase 3), plus `pickem.html`, `research_bet.html`, `recap.html`, `market_eval.html`, and the `record_*.html` templates for later phases.
- `TestHideChanceIsListed` currently lists `pickRowView` and `buildTrayLegs`; later phases adding `HideChance` must add a reasoned entry.
- Pick board and tray rows still show the chance through the existing review pill (`HideChance` hides it in the partial); pick market buttons keep their separate percent span beside the hidden-chance price pair.

### Task 4

- None.

## Next-phase notes

### Task 3

- `newPriceChanceView` and `PriceChanceView.withHitChance` are ready for the remaining rows; `price-chance` is also registered in `partialFiles` for direct `RenderPartial` tests.
- `fillReadOnlyRowHitChances` resolves row chances from cached odds without loading full signals; reuse it if another read-only board path appears.
- `PickDockView.CombinedPriceChance`, `BuildWorkbenchView.CombinedPriceChance`, and `TrayLegView.PriceChance` are populated for the pick and Build surfaces; Phase 3 can follow the same pattern for slip, live, share, and Versus rows.
- Old plain fields (`Odds`, `CombinedImplied`, `Implied`, etc.) were kept where existing views or tests may reference them, but templates now render the shared partial.

### Task 4

- `pickEmHitChance` is the shared Pick-Em helper for resolving an ML pick's chance from cached odds.
- `PickEmCardView` now exposes `AwayML` / `HomeML` as `PriceChanceView` values with `HasAwayML` / `HasHomeML` flags rather than plain price strings.

## Files touched

- `docs/concepts/pick-em.md`
- `internal/analyzer/price_guard_test.go`
- `internal/web/analyzer_test.go`
- `internal/web/build_fits.go`
- `internal/web/build_scripts.go`
- `internal/web/build_workbench.go`
- `internal/web/copy_guard_test.go`
- `internal/web/pick.go`
- `internal/web/pick_test.go`
- `internal/web/pickem.go`
- `internal/web/pickem_test.go`
- `internal/web/price_chance.go`
- `internal/web/price_chance_internal_test.go`
- `internal/web/price_chance_test.go`
- `internal/web/render.go`
- `internal/web/task3_display_test.go`
- `internal/web/template_price_guard_test.go`
- `web/templates/partials.html`
- `web/templates/pickem.html`

## Run log

- Mode: 
- Checkpoints: task-3, task-4
- Verify: verify passed: gv-fix changed: docs/concepts/pick-em.md, generate 500ms, mod 0s, lint changed: internal/web/render.go, test 9.8s, betterleaks 100ms; skipped: actionlint (no matching files), shellcheck (no matching files), hadolint (no matching files), weekly-stats-test (no matching files)
- Rounds used: 1 of 3; verify failures: 0
