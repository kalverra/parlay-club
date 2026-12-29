# Close-out

## Overview

Every visible price now carries a chance beside it, drawn from the analyzer's single fair-reference seam through one shared partial. Prices that are only stored prices (average odds, recap, book rows) show a break-even chance labeled `implied`; live legs keep only their live Before/Now pair.

### Before

```mermaid
flowchart LR
  PRICE["odds and prices"] --> BARE["formatOdds alone"]
  BARE --> NONE["bare prices on Build, Pick-Em, slips, Record Book, recap"]
  PRICE --> DUP["betDevigEdge: second de-vig"] --> EDGE["bet page edge"]
  PRICE --> RAW["parlay.ImpliedProb in views"] --> MIX["X% implied labels and raw swap odds"]
  PRICE --> SEAM["ResolveFairRef + HitChance"] --> SOME["slips, board, live, Versus, replay only"]
```

### After

```mermaid
flowchart LR
  ODDS["odds rows"] --> SEAM["analyzer: ResolveFairRef + HitChance<br/>the only source"]
  REPLAY["replayed HitChanceProb + NoVig"] --> SEAM
  SEAM --> PC["NEW: price-chance partial"]
  SEAM --> COMB["CombineHitChances"]
  SEAM --> RES["FairProbResolver.HitChance"]
  SEAM --> FRESH["HitChanceFromPrice"]
  PC --> ALL["every template with a price"]
  COMB --> ALL
  RES --> ALL
  FRESH --> ALL
  GUARD["NEW: analyzer and template guard tests"] -.-> SEAM
  GUARD -.-> ALL
```

## Consequences

- **Easier:** Adding a chance to a new price means passing a `PriceChanceView` to the shared partial. A leg shows the same fair chance on the board, Build, slips, live, Versus, test, research, and Record Book, and guards catch a bare template price or a new de-vig/implied-probability call outside the approved places.
- **Easier:** Bet page edges and pick-swap previews now agree with the rest of the app because both use the analyzer's `HitChance` instead of a second de-vig or a raw candidate price.
- **Easier:** Settled Record Book prices keep their fair chance after a week's odds are pruned by replaying cached `HitChanceProb`, falling back to a labeled implied chance only when the cache is cold.
- **Harder:** A new price surface must use `PriceChanceView` or add a reasoned allowlist entry. A single book's break-even chance must go through `analyzer.HitChanceFromPrice`; `internal/web` has no raw implied-probability exceptions left.
- **Harder:** Rows that already render a review chance pill use `HideChance` or `withoutChance`, and each such use needs a reasoned entry in the template guard.
- **Revisit:** Versus history in practice always shows stored-price `implied` chances because replay excludes Versus slips, even though the carry path exists and is tested.
- **Revisit:** The final review found three remaining cleanups: a third copy of the prose formatter, a dead `DecidingOdds` field and formatter, and a `/live` test that cannot fail on its stated assertion. See Follow-ups.

## Alternatives considered

- **Add a percentage to each screen separately.** Rejected because that approach produced the gaps in the first place, and the next new screen would open another. The shared partial and guards give one display and one place for tests to check.
- **Add an odds format setting.** Rejected because people rarely change defaults, so most users would still see only American odds.
- **Create a new pricing package or a chance helper in `internal/web`.** Rejected because the analyzer seam already exists; another package or helper would become one more copy of the math.
- **Keep `betDevigEdge`, raw swap candidates, or per-view `ImpliedProb` calls.** Rejected because the bet page's second de-vig used different methods and could pair mismatched spreads, and the swap sheet compared a raw candidate chance with fair existing legs. Those numbers now move to match the analyzer seam.
- **Show a pre-game chance beside a live leg's live chance.** Rejected because two competing numbers confuse the live read. Live legs keep Before/Now and print only the price; finished legs show `pre-game`.
- **Show the bet's fair chance on every book row.** Rejected because a leg's chance does not change with the book. The bet summary keeps the fair `HitChance`; each book row shows that price's own break-even chance labeled `implied`.

## Implementation notes

- The design named three analyzer methods but not a raw-price helper. `analyzer.HitChanceFromPrice` was added so break-even chances for one book's price stay inside the analyzer seam, letting the guard allowlist drop every `internal/web` file.
- The design's surface table missed the Pick-Em slate team moneyline buttons and assigned the slip highlights strip to no phase. Both were converted to the shared partial to meet the every-visible-price rule.
- `PriceChanceView` carries optional classes, live-flash keys, and aria labels so existing typography and `data-live-key` flashing survive. The pair does not wrap apart, and names truncate first at phone width.
- `RenderPartial` now loads `partials.html` for page-backed partials too, so HTMX refreshes such as the Pick-Em card swap can resolve `price-chance`.
- Read-only locked and graded pick boards do not load signals, so their rows resolve chances with `FairProbResolver` over cached odds. Quick-add prop rows do the same instead of adding a signals load.
- Quick-add and similar rows that already show a review chance pill hide the partial's chance with `withoutChance`, keeping one visible number per row.
- Replay deliberately excludes Versus slips, so `record.VersusMemberMatch.LegHits` is populated only when a cached summary exists; in practice Versus history takes the stored-price implied fallback.
- Raw prices that intentionally stay outside the display rule: the seam's own inputs, hold and price-tag math, the price spectrum, popularity sorting, bankroll fallback, live-progress fallback, sandbox seeding, offline eval, and the Record Book's `vs odds` lift.
- The template and Go guards match known price fields and call sites. A new field with an unusual name could evade the template scan, so `PriceChanceView` remains the expected path.
- `SlipAutopsyView` pairs the deciding leg with the same pre-game chance its leg row uses, and split-line tests assert the visible `price-chance` markup rather than the hover title.

## Follow-ups

- Export one `formatOddsWithImplied` helper from `internal/analyzer` to replace the three copies at `internal/record/recap.go:746`, `internal/board/board.go:703`, and `internal/web/slips.go:5317`, delete `driftOdds` in `board.go`, and update the guard's allowlist so `(X% implied)` wording has one owner.
- Delete the dead `DecidingOdds` field in `internal/progress/autopsy.go:39` and `formatAutopsyOdds`, update `autopsy_test.go` to assert `DecidingPrice`, and remove both entries from `template_price_guard_test.go`.
- Strengthen the `/live` assertions in `internal/web/slip_price_chance_test.go:347`: slice each `data-versus-member` row and assert the busted row shows `pre-game` on its combined and `Hit` prices while the alive row does not, and update the now-inaccurate "the Live page keeps only the live chance" message.
