---
slug: chances-beside-odds
run: 20261229-192453-chances-beside-odds
outcome: done
generated: 2026-12-29T20:46:20Z
---

# Run summary: chances-beside-odds

## Outcome

- Status: done
- Branch: chances-beside-odds
- Close-out: written
- Close: pending
- Final verdict: claude@claude-sonnet-5-6 requested changes (issues: 3)
- Final verdict: docs:claude@claude-sonnet-5-6 approved (issues: 0)

## Totals

- Tasks: 7 of 7
- Phases: 4
- Checkpoints: 11
- Duration: 1h14m
- Cost: $9.46
- Fresh input tokens: 4277067
- Cache read tokens: 200979647
- Cache write tokens: 1064596
- Output tokens: 783665

| Model | Tokens | Cost |
| --- | ---: | ---: |
| claude-sonnet-5-6 | 25989958 | $7.89 |
| fireworks-ai/accounts/fireworks/models/deepseek-v4p1-flash-1214 | 181115017 | $1.57 |

## Where the time went

| Bucket | Time | Share |
| --- | ---: | ---: |
| Worker model | 44m5s | 59% |
| Worker commands | 12m35s | 17% |
| Worker other | 26s | 1% |
| Gate checks | 2m0s | 3% |
| Review | 11m50s | 16% |
| Other | 3m48s | 5% |

Slowest commands:

| Command | Kind | Count | Time |
| --- | --- | ---: | ---: |
| `good-vibes verify lint` | other | 6 | 1m49s |
| `go test -short ./...` | test | 11 | 1m43s |
| `good-vibes verify test` | other | 6 | 1m9s |
| `gofmt -w internal/web/template_price_guard_test.go && good-vibes verify --exec -- go test -race ./...` | lint | 1 | 1m3s |
| `good-vibes verify --exec -- go test -race ./...` | other | 1 | 1m0s |

Duplicate work:

- `go test -short ./...`: 11 runs, 1m43s; the gate ran `test` 6 times, 1m9s.
## Phases

### Phase 1: One source for every chance

Tasks:

- [x] Add `FairProbResolver.HitChance`, `CombineHitChances`, and `HitChanceFromReplay`, route `ForLegs`, `BuildChanceBreakdown`, `ResolvePickHitPct`, `probToHitPct`, and `rowHitProb` through them, and resolve the swap sheet's candidate fairly, with table tests and unchanged live, Versus, and replay results.
- [x] Delete `betDevigEdge` and read the bet page's edge from the bet's `HitChance`, then add `TestOnlyTheAnalyzerTurnsPricesIntoChances` with its reasoned list, including the `internal/web` files Phases 2 to 4 still have to convert. Update `docs/concepts/analyzer.md` and `docs/reference/odds-math.md`.

Phase totals: 3 checkpoints, 11m37s, $1.18, 18875779 input / 129681 output / 18209241 cache read / 149068 cache write tokens

Checkpoints: task-1, task-2, phase-1-review-2 Review fixes: 1 Integration checks: 0

#### Done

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

### Phase 2: Shared display, Build, and Pick-Em

Tasks:

- [x] Add `PriceChanceView` and the `price-chance` partial, use them for Best Fits, game scripts, Auto-Finish, the Fair price, the Build dock, the pick board, and the tray, and add `TestTemplatesPairEveryPriceWithAChance` with its list of unconverted templates. Extend `TestTemplatesContainNoOneInCopy` to the wider "x in y" wording.
- [x] Show the chance on each pick in the Pick-Em to parlay sheet from the odds already loaded, with handler tests. Update `docs/concepts/pick-em.md`.

Phase totals: 2 checkpoints, 11m14s, $0.34, 34267015 input / 133512 output / 33203200 cache read / 0 cache write tokens

Checkpoints: task-3, task-4 Review fixes: 0 Integration checks: 0

#### Done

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

### Phase 3: Slips, live, share, and bet sheets

Tasks:

- [x] Use the partial on locked, live, finished, Versus, and share leg rows and on combined prices, following the flow above and the live rule, with handler tests for each state and the Versus leak tests passing. Update the live and settled card rules in `docs/concepts/slips.md`.
- [x] Convert quick-add chips, book snapshots, research prices, the sportsbook export list, and home cards, with handler tests.

Phase totals: 4 checkpoints, 21m36s, $1.78, 55056854 input / 225724 output / 53236946 cache read / 188784 cache write tokens

Checkpoints: task-5, task-6, phase-3-review-2, phase-3-review-3 Review fixes: 2 Integration checks: 0

#### Done

### Task 5: Use the partial on locked, live, finished, Versus, and share leg rows and on combined…

- Locked, live, finished, Versus, share, and live-panel leg rows now render the shared `price-chance` partial, resolved from the slip review, the live resolver, or the replay cache.
- Combined prices on open, locked, graded, Versus lobby/ticket headers, share headers, live headers, and slip highlights show `analyzer.CombineHitChances` over their legs, labeled `implied` only when a leg fell back to a raw price.
- Finished legs without a live pair show their pre-game chance (replayed when cached, otherwise `implied pre-game`); scheduled legs on live slips hide the Before/Now pair and show their pre-game chance; live legs keep Before/Now and print only the price.
- Added handler tests for locked, live/scheduled/finished, Versus, and share states plus internal tests for warm replay, cold fallback, and breakdown parity, and updated `docs/concepts/slips.md`.

### Task 6: Convert quick-add chips, book snapshots, research prices, the sportsbook export list…

- Quick-add prop chips, research explorer cards, standalone player research options, research bet previews and snapshots, the full bet page, sportsbook export links, and solo draft home cards now render the shared `price-chance` partial with chances from the analyzer seam.
- Removed the last `parlay.ImpliedProb` calls from `internal/web` and the explorer's separate `ImpliedPct` calculation; the analyzer guard allowlist no longer lists any `internal/web` file.
- Removed `partials.html` and `research_bet.html` from the template guard's unconverted list, leaving only the Phase 4 Record Book, recap, and market-eval templates.
- Added handler tests covering fair and implied quick-add chips, per-book snapshot and all-books chances, research card and player-page prices, export link chances, and draft home card combined chances with and without loaded odds.

### Phase review fix

- Live Versus standings, ticket headers, and the Live page now build their combined and `Hit` price chances with a zero `HitChance` (price only) when `liveMode` is true; added a live Versus handler test covering all three.
- `HitChanceView` carries whether the chance is implied, and `leg-review-pills`, `leg-review-inline`, and `pick-market-btn-body` print `implied` on raw-price chances; added raw-price locked-slip and market-button tests and updated the research explorer expectation.
- `TestHideChanceIsListed` now scans templates for `withoutChance` per template block with reasoned entries and rejects stale or unlisted uses.
- Deleted `priceChanceAriaLabel`; `newPriceChanceView`, `pickRowView`, and `buildTrayLegs` derive their aria labels from `ariaLabel()`, and renamed the task5/task6 display tests by behavior.
- Removed dead chance and pricing text fields from leg, highlight, slip, research, and pricing views, along with `slipCombinedOdds`' implied return, `betPriceTexts`, `formatImpliedHuman`, `OddsText`, `HomePrice`, `ConsensusPrice`, `BestPrice`, and `BetBookView.Price`.

### Phase 4: Record Book and recap

Tasks:

- [x] Carry the replayed chance onto member bets, highlight legs, worst beats, and Versus history, and render the partial there, on average leg odds, and in the weekly recap, with tests that include a pruned week and a cold replay cache. Empty both guard tests' lists of unconverted files. Update `docs/concepts/record-book.md`.

Phase totals: 2 checkpoints, 29m56s, $6.16, 97935165 input / 290787 output / 96169318 cache read / 726744 cache write tokens

Checkpoints: task-7, final Review fixes: 0 Integration checks: 0

#### Done

### Task 7: Carry the replayed chance onto member bets, highlight legs, worst beats, and Versus…

- `record.MemberBet`, highlight `ProfileLeg`s, `WorstBeat`s, and Versus match history carry replayed `analyzer.HitChance` values from cached `LegSummaries`, falling back to `analyzer.HitChanceFromPrice` when a summary is missing.
- Record Book member bet rows, highlight cards, worst-beat cards, Versus match history (legs, combined odds, and `Hit` price), leaderboard/member average odds, the report's price-tag average odds, Market-Wide Eval average odds, and weekly recap combined/winning prices now render the shared `price-chance` partial.
- Settled Record Book leg and ticket chances carry the `pre-game` qualifier, while average odds and the weekly recap label stored-price chances `implied`.
- Emptied `TestTemplatesPairEveryPriceWithAChance`'s unconverted list and updated `docs/concepts/record-book.md`.
- Added handler and unit tests for a pruned settled week, a cold replay cache that never replays on main pages, Versus history pairing and fallback, profile chance propagation, recap prices, and Market-Wide Eval average odds.

## Final gate

- Rounds used: 2; verify failures: 0
- Final verify: passed
- Follow-ups:
  - [Architecture] internal/record/recap.go:746 — `formatOddsWithImplied` now exists three times, here and at internal/board/board.go:703 and internal/web/slips.go:5317, so the "(46% implied)" wording has three owners. `driftOdds` (board.go:713) only passes through to one of them. Fix: export one helper from `internal/analyzer`, which all three packages already import, delete the copies and `driftOdds`, and update the guard's allowlist.
  - [Architecture] internal/progress/autopsy.go:39 — only autopsy_test.go reads `DecidingOdds` now; the template and recap use `DecidingPrice`. Fix: delete `DecidingOdds` and `formatAutopsyOdds`, assert `DecidingPrice` in the tests, and drop their entries from template_price_guard_test.go.
  - [Tests] internal/web/slip_price_chance_test.go:347 — the `/live` checks for `chance at` and `implied at` pass whether or not the busted row shows its new `pre-game` label, and the message "the Live page keeps only the live chance" is no longer true. Fix: slice each `data-versus-member` row and assert the busted one shows `pre-game` and the alive one does not.

## Ship

- Sync: none
- Recipe: ask
