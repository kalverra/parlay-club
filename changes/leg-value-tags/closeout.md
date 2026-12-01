# Close-out

## Overview

```mermaid
flowchart LR
  Score["Value score (90 + Σ Impact)"] --> Tag["PriceTag<br/>Good Price ≥88 · Fair Price 85–87 · Rip Off ≤84"]
  Score --> Parlay["ParlayGrade (A–F, unchanged)"]
  Tag --> LegUI["Leg pills, receipts & Record Book legs"]
  Tag --> Hi["Highlights (Good Price pool)"]
  Tag --> Exp["Explorer (3 price-tag chips)"]
  Parlay --> SlipUI["Slip grades & Process vs. Outcome"]
```

## Consequences

- **Easier:** Spotting genuine value and price leaks on the board, because the three tags split recent slates into balanced tiers (~22–29% Good Price, ~36% Fair Price, ~35–42% Rip Off) instead of piling 99.4% of legs into `A` and `B`.
- **Easier:** Telling single-leg price checks apart from whole-slip `A`–`F` Parlay grades and Record Book Process vs. Outcome classifications.
- **Easier:** Catching unmigrated callers at compile time after removing `ValueGrade.Letter` and having `internal/record` parse leg grades via `analyzer.ParsePriceTag`.
- **Harder:** Fitting leg pills on 375 px phone screens, since `"Good Price"` and `"Fair Price"` are wider than a single letter and rely on `whitespace-nowrap` to wrap as whole pills.
- **Revisit:** The `88 / 85 / 84` cutpoints if sportsbook hold distributions or market-median pricing weights shift across future seasons.

## Alternatives considered

- **Wider Fair Price band (`76–89`):** Rejected because 92.9% of the board landed in `Fair Price` and `Rip Off` dropped to 0.7%, failing to flag overpriced props, `-255` chalk, or 12%-hold Anytime TDs.
- **Two-tag split (`Fair Price` / `Rip Off`):** Rejected because dropping `Good Price` removed the positive signal needed to separate the sharpest ~22–29% of lines from ordinary 7%-hold props in highlights and explorer filters.
- **Re-scaling the underlying Value score across `A`–`F`:** Rejected because it adds artificial spread to clustered sportsbook pricing and keeps school-grade confusion between leg prices and whole-slip Parlay grades.
- **Reusing `ValueGrade.Letter` for tag strings:** Rejected because `Letter` implies `A`–`F`, hides unmigrated callers from the Go compiler, and blurs leg tags with `ParlayGrade.Letter`.
- **Adding new CSS theme custom properties:** Rejected in favor of reusing `--grade-clean`, `--grade-solid`, and `--danger` across all three themes so `--positive` stays reserved for settled wins.

## Implementation notes

- `parlayVerdicts` in `internal/analyzer/parlay.go` previously shared `valueVerdictKey` from `internal/analyzer/value.go`; re-keying `valueVerdictKey` on `PriceTag` required splitting out a separate `parlayVerdictKey` in `parlay.go`.
- `ResearchExploreView.Grade`, `ResearchExploreView.GradeChips`, and the `grade` query parameter name were kept in `internal/web/research.go` for template compatibility, even though their values are now price-tag slugs (`""`, `good`, `fair`, `rip_off`).
- `ValueGrade.Letter` remained populated as a temporary bridge through Phases 1 and 2 and was deleted in Phase 3 once every caller read `ValueGrade.Tag`.
- Persisted `record_grades` leg entries written before this change still hold `A`–`F` strings until replayed; `priceTagClass` falls back to `grade-neutral` for unrecognized values.

## Follow-ups

None.
