# Task 2: Per-member placement capture and market-aware movement evaluator

## Done

- Added `internal/analyzer/movement.go` with `QuotePoint`, `QuoteComparison`, `LineMovement`, `CompareQuote`, and `EvaluateMovement`, covering spread, total, team total, prop, moneyline, and anytime-TD movement with market, unplaced, and placed perspectives.
- Implemented the `.5` line threshold, `1.5` percentage-point implied-price threshold, exact-line alt handling, and `market.Other`/zero-price guards.
- Added `QuotePointFromPrice` for the raw implied `HitChance` fallback while preserving caller-supplied fair `HitChance` values through movement results.
- Added exhaustive table-driven tests in `internal/analyzer/movement_test.go` covering every market family, all three perspectives, threshold boundaries, jitter filtering, alt-line mismatches, paired headers, and `HitChance` preservation.

## Deviations

- Added `Moved bool` to `LineMovement`, plus exported `QuoteComparison` and `QuotePointFromPrice`. `Direction` is always neutral for the market perspective, so `Moved` distinguishes a neutral market shift from no change.
- A line move with no directional side (such as a paired total header passed with an empty side) still reports the market-perspective numeric shift, while unplaced and placed perspectives stay neutral instead of guessing a direction.

## Open issues

- None.

## Next-phase notes

- APIs: `EvaluateMovement(market, side string, isAlt bool, perspective MovePerspective, from, to QuotePoint) LineMovement` and `CompareQuote(market, side string, isAlt bool, from, to QuotePoint) QuoteComparison`.
- `QuotePoint.Hit` is carried verbatim into `LineMovement.From` and `To`; resolve fair chances with `FairProbResolver.HitChance` or `GradeLeg`, and use `QuotePointFromPrice` only as the raw implied fallback.
- Check `movement.Moved` and `movement.NumericDir` for whether a real shift exists, especially under `MovePerspectiveMarket` where `Direction` stays `MoveNeutral`. Unplaced is favorable when `BuyDelta > 0`; placed flips the sign.
- `YES` and `NO` sides follow `OVER` and `UNDER` line-direction rules. Alt legs with mismatched lines return no movement.

## Commit

feat(analyzer): add line movement evaluator

Line movement needs one pure, market- and perspective-aware comparison so pick boards, open slips, and placed tickets cannot disagree on direction or invert Over/Under or placed math. This adds the evaluator, noise thresholds, and Hit chance carry-through with a full direction-matrix test.
