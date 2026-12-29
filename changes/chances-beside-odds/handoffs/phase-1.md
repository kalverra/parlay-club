# Phase 1: Phase 1: One source for every chance

## Done

### Task 1: Add `FairProbResolver.HitChance`, `CombineHitChances`, and `HitChanceFromReplay`, route…

- Added `FairProbResolver.HitChance`, `CombineHitChances`, and `HitChanceFromReplay` in `internal/analyzer`, sharing one `HitChance` builder so fair, implied, and replayed chances get the same percent, band, summary, and payout fields.
- Routed `ForLegs`, `BuildChanceBreakdown`, `ResolvePickHitPct`, `probToHitPct`, and `rowHitProb` through the widened seam. Board rows now read `Report.Hit` only and no longer fall back to raw odds.
- Resolved the pick-swap candidate through `FairProbResolver.HitChance` using that game's stored odds, and removed the swap preview's raw-odds fallback.
- Added table tests for resolver hit chances, combined chances, replayed chances, Versus pick percentages, and a handler test proving an identical swap keeps the combined chance unchanged.
- Existing live, Versus, replay, and analyzer tests pass unchanged; lint passes.

### Task 2: Delete `betDevigEdge` and read the bet page's edge from the bet's `HitChance`, then add…

- Deleted `betDevigEdge` and its spread/opposite-selection helpers, and read the research bet page's edge from the bet's `HitChance.Prob` minus the best cached price's implied chance, shown only when `ComputeEV`'s real-market-reference test passes.
- Added `analyzer.HitChanceFromPrice` for a raw book price's break-even implied chance and routed the bet page edge through it; `BuildPricing` now takes the bet's `HitChance` and market-reference flag instead of re-de-vigging.
- Added `TestOnlyTheAnalyzerTurnsPricesIntoChances`, scanning non-test Go files for de-vig calls outside `internal/analyzer` and raw implied-probability calls outside `internal/analyzer`, `internal/parlay`, and a reasoned allowlist.
- Added pricing tests for sharp, consensus, same-book two-way, mismatched spread lines, one-way quotes, and one-way touchdown estimates, plus a `LoadBet` check that the edge matches the shown Hit chance.
- Updated `docs/concepts/analyzer.md` and `docs/reference/odds-math.md` to describe the single seam and the bet page edge.

### Phase review fix

- Read-only pick boards no longer apply per-leg Versus eligibility marks, filter rows under `eligible=1`, or offer the Hit % sort when the slip is not editable; added a locked per-leg Versus board/detail test.
- Removed the `market_type` fallback from `pickSwap`; the swap sheet now reads only `market`.
- Deleted the unused `TrayLegView.RawOdds` field and its assignment.
- Deleted the duplicated `expectedEdge` assertion block in `internal/research/pricing_test.go`.

## Deviations

### Task 2

- The design named the three widened analyzer methods but not a raw-price helper; added `HitChanceFromPrice` because the guard requires break-even chances for a single book's price to come from an analyzer helper.
- Kept the existing `BetPricing` fields (`HasDevig`, `DevigFairProb`, `DevigEdge`, `DevigNote`) and "De-vig fair" note wording so the bet page copy and existing handler assertions stayed stable.

## Open issues

### Task 1

- `TrayLegView.RawOdds` is no longer read by the swap preview, but it stays for the price-and-chance display work in later phases.
- `HitChanceFromReplay` is ready for the Record Book but is not wired into its views until Phase 4.

### Task 2

- `TestOnlyTheAnalyzerTurnsPricesIntoChances` currently allowlists six `internal/web` files, `internal/board/explorer.go`, and other raw-price consumers. Phases 2 to 4 should remove the pending display entries as those surfaces convert; permanent entries for bankroll fallback, price spectrum, popularity sorting, live-progress fallback, sandbox seeding, offline eval, and Record Book vs-odds lift stay with their reasons.

### Phase review fix

- Non-editable (locked or graded) pick boards still load rows without signals, so `Report.Hit` is empty there and no chance pills render. Phase 2's price-chance conversion must resolve a chance for those read-only board rows from the analyzer if every visible price needs one.

## Next-phase notes

### Task 1

- `CombineHitChances` returns an invalid chance when any input leg is invalid, so callers that need to skip unpriced legs must filter them first (as `BuildChanceBreakdown` does).
- Board rows must be scored (`board.ScoreRows`) for `RowHitPct` and hit sorting to see a chance; there is no raw-price fallback anymore.
- `ResolvePickHitPct` now calls the resolver even when it is nil, which returns the implied chance for games/odds without a benchmark.
- `swapCandidateHitChance` accepts either `market` or the older `market_type` query name and reads `Store.OddsForGame` for the candidate's game.

### Task 2

- Use `analyzer.HitChanceFromPrice(odds)` for a single book's break-even implied chance in `PriceChanceView` and book rows; no `internal/web` file should remain on the guard allowlist at the end.
- `BuildPricing`'s signature is now `BuildPricing(odds, row, homeBook, hit, marketFair)`; callers outside `research.LoadBet` need to supply the bet's `HitChance` and whether a real market fair reference exists.

### Phase review fix

- `pickSwap` only accepts `market` now; `SwapURL` already emits it.
- `TrayLegView` no longer carries a raw odds integer; use the resolved Hit chance for display work.
- Versus eligibility marks, the eligible filter, and the Hit % sort chip are gated on `slip.Status.IsEditable()`.

## Files touched

- `docs/concepts/analyzer.md`
- `docs/llms.txt`
- `docs/reference/odds-math.md`
- `internal/analyzer/breakdown.go`
- `internal/analyzer/breakdown_test.go`
- `internal/analyzer/fair_ref.go`
- `internal/analyzer/fair_ref_test.go`
- `internal/analyzer/price_guard_test.go`
- `internal/analyzer/value.go`
- `internal/board/board.go`
- `internal/board/board_test.go`
- `internal/board/highlights.go`
- `internal/board/optimizer.go`
- `internal/board/versus_test.go`
- `internal/research/bet.go`
- `internal/research/bet_test.go`
- `internal/research/pricing.go`
- `internal/research/pricing_test.go`
- `internal/slips/versus.go`
- `internal/slips/versus_test.go`
- `internal/web/pick.go`
- `internal/web/pick_test.go`
- `internal/web/pick_versus_test.go`
- `web/templates/partials.html`

## Run log

- Mode: 
- Checkpoints: task-1, task-2, phase-1-review-2
- Verify: verify passed: gv-fix 200ms, generate 600ms, mod 0s, lint 8.4s, test 8s, betterleaks 100ms; skipped: actionlint (no matching files), shellcheck (no matching files), hadolint (no matching files), weekly-stats-test (no matching files)
- Rounds used: 2 of 3; verify failures: 0
