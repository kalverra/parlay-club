## Done

- Pick-Em to parlay sheet options now carry a `PriceChanceView` resolved with `analyzer.FairProbResolver.HitChance` over the cached week odds the handler already loads, and the dialog renders the shared `price-chance` partial.
- Pick-Em slate team moneyline prices also render through the shared partial with their resolved chance, so no Pick-Em price is bare.
- Removed `templates/pickem.html` from `TestTemplatesPairEveryPriceWithAChance`'s unconverted list.
- Added handler tests covering fair chances (`58%` at `-145`, `42%` at `+125`), implied fallback (`52% implied` at default `-110`), HTMX out-of-band sheet refresh, and zero odds refresher calls.
- Updated `docs/concepts/pick-em.md` for the card and sheet chance display.

## Deviations

- `RenderPartial` only parsed `partials.html` when rendering a partial defined there, so the page-backed `pickem-card-swap` partial could not resolve `price-chance` on HTMX mutations. It now loads `partialsFile` for page-backed partials too.
- The design's "Where it goes" table named only the Pick-Em to parlay sheet, but the slate team buttons also print cached moneyline prices. Converted those to the shared partial as well to meet the change's every-visible-price rule.

## Open issues

- None.

## Next-phase notes

- `pickEmHitChance` is the shared Pick-Em helper for resolving an ML pick's chance from cached odds.
- `PickEmCardView` now exposes `AwayML` / `HomeML` as `PriceChanceView` values with `HasAwayML` / `HasHomeML` flags rather than plain price strings.

## Commit

feat(web): show chances on Pick-Em prices

Pick-Em screens showed moneyline prices without the chance beside them, so people had to estimate what each price meant. The Pick-Em cards and parlay sheet now draw each price with its analyzer-resolved chance, labeled implied only when no market reference exists.
