# Phase 3: Phase 3: Slips, live, share, and bet sheets

## Done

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

## Deviations

### Task 5

- Converted the slip highlights strip's leg rows and combined parlay price as well: Task 3's guard note assigned highlight surfaces to Phase 3 and Task 6 does not name them.
- Extended `PriceChanceView` with `Qualifier` (`pre-game`), `Prefix` (`Hit`), and `Suffix` (`combined`), and added a `withoutChance` template helper for rows that already render a review chance pill.
- Updated existing expectations in `slips_test.go` where the old implied combined label became the fair combined chance and a graded pending leg now shows `pre-game`.

### Task 6

- The props loader does not grade rows because it calls `LoadGame` without signals. `games.go` now resolves each quick-add row's chance with `analyzer.FairProbResolver` over the odds already loaded, rather than adding a signals load.
- Research cards, player research options, the bet page header, and related bet cards already render review chance pills, so their `PriceChance` views hide the duplicate chance text with `withoutChance`. The preview's top pair still shows the bet's fair chance because it has no review pill.
- Each bet book row and snapshot card shows its own price with the implied chance for that price, while the bet summary keeps the bet's fair HitChance. Consensus, best, and home-book cards follow the same implied-per-price rule.
- `ResearchCardView`, `BetPreviewView`, `BetPricingView`, `BetBookView`, `PlayerResearchOptionView`, `ExportLinkView`, `GameLineView`, and `DraftSlipCard` gained `PriceChance` fields; legacy implied strings remain populated from `HitChanceFromPrice` where existing code references them but templates no longer print them.

## Open issues

### Task 5

- `templates/partials.html` stays in `TestTemplatesPairEveryPriceWithAChance`'s unconverted list for Task 6's export list, quick-add chips, book snapshots, and research prices.

### Task 6

- None.

### Phase review fix

- None.

## Next-phase notes

### Task 5

- `cachedLegSummaries` and `settledLegHits` in `internal/web/leg_chances.go` are reusable for Task 4's Record Book replay chances and never wait for a cold cache.
- `PriceChanceView` formatting supports qualifiers, price prefixes, and price suffixes; `withoutChance` is the shared helper for rows with an existing chance pill and is listed in `TestHideChanceIsListed`.
- Live progress blocks now hide Before/Now for `SCHEDULED` and `UNAVAILABLE` legs; `legLivePairShowing` is the matching Go predicate.

### Task 6

- Phase 4's remaining template-guard entries are `market_eval.html`, `recap.html`, `record_group.html`, `record_member.html`, `record_parts.html`, and `record_profile.html`.
- Record Book replay chances can reuse `cachedLegSummaries` and `settledLegHits` in `internal/web/leg_chances.go`; they never wait for a cold replay cache.
- `internal/web` now has no allowlisted raw implied-probability calls; break-even chances for one book's price should go through `analyzer.HitChanceFromPrice` or `FairProbResolver.HitChance`.

### Phase review fix

- `TestHideChanceIsListed` requires a reasoned entry for every template block that calls `withoutChance` as well as every Go function that sets `HideChance` directly.
- `leg-review-pills`, `leg-review-inline`, and `pick-market-btn-body` label raw-price chances `implied`; Record Book replay chances should keep setting `NoVig` honestly.
- `task3_display_test.go` remains named after its build task; it was outside this review's requested rename.

## Files touched

- `docs/concepts/slips.md`
- `internal/analyzer/price_guard_test.go`
- `internal/board/explorer.go`
- `internal/board/explorer_test.go`
- `internal/web/analyzer.go`
- `internal/web/export.go`
- `internal/web/games.go`
- `internal/web/home.go`
- `internal/web/leg_chances.go`
- `internal/web/leg_chances_internal_test.go`
- `internal/web/live.go`
- `internal/web/modes.go`
- `internal/web/pick.go`
- `internal/web/pick_test.go`
- `internal/web/player.go`
- `internal/web/price_chance.go`
- `internal/web/render.go`
- `internal/web/research.go`
- `internal/web/research_price_chance_test.go`
- `internal/web/research_test.go`
- `internal/web/review.go`
- `internal/web/review_test.go`
- `internal/web/share.go`
- `internal/web/slip_price_chance_test.go`
- `internal/web/slips.go`
- `internal/web/slips_test.go`
- `internal/web/template_price_guard_test.go`
- `web/templates/partials.html`
- `web/templates/research_bet.html`
- `web/templates/week.html`

## Run log

- Mode: 
- Checkpoints: task-5, task-6, phase-3-review-2, phase-3-review-3
- Verify: verify passed: gv-fix reused, generate 500ms, mod 0s, lint reused, test reused, betterleaks 100ms; skipped: actionlint (no matching files), shellcheck (no matching files), hadolint (no matching files), weekly-stats-test (no matching files)
- Rounds used: 3 of 3; verify failures: 2
