# Design: SGP guardrails and wager haircut receipt

## Key decisions

- **Approach:** Keep the same-game parlay check as a non-blocking Yellow **Construction linter** finding on multi-game
  slates (`same_game_parlay` at exactly 2 legs in one game, handing off to `one_game_pile` at 3+ legs), leave
  **Parlay grade** scoring untouched, default multi-game **Best fits** and **OptimizeParlays** to cross-game builds (`1`
  leg per game), and calculate the exact SGP payout haircut in `My wager` from entered sportsbook odds versus straight
  combined odds. Ruled out penalizing **Parlay grade** with a synthetic SGP hold or predicting sportsbook SGP curves
  with a copula.
- **Touches:** `internal/analyzer` (`lint.go`, `catalog.go`), `internal/board` (`highlights.go`, `optimizer.go`),
  `internal/parlay`, `internal/web` (`slips.go`), `web/templates/partials.html`, and living docs (`analyzer.md`,
  `analyzer-rules.md`, `slips.md`, `odds-math.md`). Must not change **Price tag** math, **Parlay grade** weights, Record
  Book replay grades, SQLite schema, or external API calls.
- **Done when:** Multi-game 2-leg SGPs emit Yellow `same_game_parlay` (3+ legs emit `one_game_pile`, single-game slates
  emit neither), multi-game highlights and 2–6 leg optimizer suggestions stop prioritizing same-game combinations, and
  saving a wager on an SGP with cut odds displays the exact percentage haircut and boost offset note in `My wager`.

## Context

Three packages currently treat same-game combinations inconsistently:

- `internal/analyzer/lint.go` checks `len(c.games) <= 1` inside `oneGamePile()` and only fires when `len(group) >= 3`. A
  2-leg SGP on a multi-game slate emits no Yellow warning, while the six Green stack rules emit positive correlation
  banners with a trailing payout-cut note. `Catalog()` in `internal/analyzer/catalog.go` drives `/docs/grading` and is
  enforced 1:1 against every lint code by `internal/analyzer/lint_copy_test.go`.
- `internal/board/highlights.go` runs `selectTopFitLegs` on open slips: `compareFitLegs` sorts `cand.green == true`
  candidates ahead of every cross-game leg regardless of `len(games)`, and `selectTopParlays` allows same-game pairs
  even when `!opts.SameGameOnly`. `internal/board/optimizer.go` sets `defaultOptMaxPerGame = 2`, allowing 2-leg SGP
  clusters in multi-game 2–6 leg builds and rewarding `pairGreen` / `slipGreen` stacks in leaf scoring.
- `internal/web/slips.go` builds `WagerView` in `wagerView` from `db.Wager` and `parlay.Payout`/`parlay.NetProfit`, and
  already computes book-matched straight combined odds in `prefillWagerOdds`. When `found` is true, `wagerView` never
  loads the slip's legs or compares `wager.Odds` against straight `parlay.CombinedOdds`.

### Before

```mermaid
flowchart LR
  Lint["analyzer.Lint<br/>one_game_pile >= 3 legs"] --> NoWarn["2-leg SGP: no Yellow warning"]
  Fit["board.selectTopFitLegs"] --> Boost["Green SGP promoted first"]
  Opt["board.OptimizeParlays<br/>defaultMaxPerGame = 2"] --> SGPBuild["2 legs/game + Green bonus"]
  Wager["web.wagerView (saved)"] --> Payout["Return & Profit only"]
```

## Approach

### 1. Scope-aware Yellow `same_game_parlay` rule

In `internal/analyzer/lint.go`, add `lintSameGameParlay = "same_game_parlay"` and a `sameGameParlay()` pass inside
`lintContext.run()` (right beside `oneGamePile()`):

- Skip when `len(c.games) <= 1` (Thursday night, Monday night, or custom 1-game slips stay quiet).
- Group filtered legs by `GameID` in slip order. Fire only when `len(group) == 2`; games with 3+ legs continue to fire
  `one_game_pile` so the user never sees two overlapping crowding banners for the same game.
- Emit `LintYellow` with title `"Same-game parlay tax"` and sharp-friend detail naming the legs and owners when mixed:
  *"2 legs in one game: &lt;legs&gt;. Books tack extra juice onto same-game combos and cut the payout—split across games
  to keep the straight math."*
- Register `lintSameGameParlay` in `internal/analyzer/catalog.go` (`Catalog()`) and `lint_copy_test.go` so
  `/docs/grading#lint-same_game_parlay` stays in sync automatically. Because it is `LintYellow`, `gradeParlay` is
  unaffected.

### 2. Cross-game defaults in Highlights and Optimizer

```mermaid
flowchart TD
  Slate{"Multi-game slate?<br/>len(games) > 1 && !SameGameOnly"}
  Slate -->|Yes| MultiFit["Best fits: no Green SGP boost<br/>cross-game legs ranked before same-game"]
  Slate -->|Yes| MultiCombo["Auto combos & Optimizer:<br/>maxPerGame = 1 (cross-game)"]
  Slate -->|No| Single["1-game slate / #pick-detail:<br/>keep Green SGP ranking & combos"]
```

- **`internal/board/highlights.go`:**
  - Pass `multiGame := !opts.SameGameOnly && len(games) > 1` into `selectTopFitLegs` and `selectTopParlays`.
  - In `selectTopFitLegs`, when `multiGame` is true, do not set `cand.green = true` or overwrite `cand.Reason` with the
    Green stack title; instead track `sameGame` (whether `cand.Row.GameID` already appears in `slipLegs`) and sort
    cross-game candidates (`!sameGame`) ahead of same-game candidates before applying `compareLegHighlights` /
    `compareSafeLegHighlights`. On single-game slates (`!multiGame`), preserve the existing Green-first behavior.
  - In `collectAParlayCandidates` / `validCombo`, when `multiGame` is true, reject combos containing two legs from the
    same `GameID` so Auto "Cleanest builds" stay cross-game.
- **`internal/board/optimizer.go`:**
  - Resolve `maxPerGame` dynamically: when `opts.MaxPerGame == 0` and `!opts.SameGameOnly && len(games) > 1`, default to
    `1` (`defaultOptMultiGameMaxPerGame = 1`); when `opts.SameGameOnly` or `len(games) <= 1`, disable the cap as before.
    Explicit positive `opts.MaxPerGame` overrides stay respected for callers and tests.
  - Note on short multi-game slates (e.g., 2- or 3-game playoff/Thanksgiving slates when `TargetLegs` exceeds the number
    of eligible games): if `len(pool) < need` under `maxPerGame == 1`, fall back once to `maxPerGame = 2` so the
    optimizer still returns clean suggestions instead of an empty strip when cross-game supply cannot fill `TargetLegs`.

### 3. Wager SGP haircut receipt

- **`internal/parlay` (`haircut.go`):** Add pure `SGPHaircut` and
  `EvaluateSGPHaircut(enteredDec, straightDec, boostPct float64) SGPHaircut`:
  - Valid only when `enteredDec > 1`, `straightDec > 1`, and `enteredDec < straightDec`.
  - `CutPct = (1 - enteredDec/straightDec) * 100`. Emit `Show = true` when `CutPct >= 2.0` (avoids noise from 1-cent
    rounding differences across books).
  - When `boostPct > 0`, compute `boostedDec = 1 + (enteredDec - 1) * (1 + boostPct/100)` and set
    `BoostCovered = boostedDec >= straightDec`, `BoostedAmerican = DecimalToAmerican(boostedDec)`.
- **`internal/web/slips.go` (`wagerView`):**
  - When `found` is true, load `LegsForSlip` and check `hasSameGameCountingLegs(legs)` (any `GameID` appearing on 2+
    counting legs where `leg.Result.Counts()`).
  - If true, compute `straightDec` using the same book-matched leg decimal logic shared with `prefillWagerOdds`
    (refactored into one helper `straightCombinedDecimal(ctx, weekID, legs, book)`), call `parlay.EvaluateSGPHaircut`,
    and populate `WagerView.SGPHaircut` (`Has`, `Summary`, `BoostNote`, `Tone`).
  - Copy example: `"FanDuel trimmed this SGP by 21% vs. straight math (+340 vs. +455)."` (or `"Trimmed this SGP by..."`
    when `Book` is empty). With boost: `"Your 25% boost covered the cut (+425 effective)."` or
    `"Even with your 25% boost, it trails straight math (+425 vs. +455)."`
- **`web/templates/partials.html` (`slip-wager`):** Render a compact callout box (`data-sgp-haircut`) below the
  return/profit `<dl>` when `.SGPHaircut.Has` is true.

### After

```mermaid
flowchart LR
  Lint["analyzer.Lint"] --> SGP["2 legs in 1 game (multi-game)<br/>Yellow same_game_parlay"]
  Lint --> Pile["3+ legs in 1 game (multi-game)<br/>Yellow one_game_pile"]
  Fit["board.selectTopFitLegs"] --> CrossFit["Multi-game: cross-game legs first"]
  Opt["board.OptimizeParlays"] --> CrossOpt["Multi-game: 1 leg/game default"]
  Wager["web.wagerView (saved SGP)"] --> Haircut["parlay.EvaluateSGPHaircut<br/>% cut + boost offset receipt"]
```

## Verification

- Standard verification (`go test -short ./...`, `golangci-lint run ./...`, `good-vibes docs lint`) passes after each
  phase.
- **Linter edge cases:** 2 legs in 1 game on a 2-game slate fires `same_game_parlay` (Yellow) and not `one_game_pile`; 3
  legs in 1 game fires `one_game_pile` and not `same_game_parlay`; 2 legs in 1 game on a 1-game slate fires neither;
  `ParlayGrade.Score` and `Letter` remain identical before and after; `/docs/grading` renders `#lint-same_game_parlay`.
- **Highlights & Optimizer:** On a multi-game slate with an open leg in Game A, `SelectHighlights` ranks cross-game
  `Good Price` legs ahead of a Game A Green stack partner; Auto combos contain no same-game pairs; `OptimizeParlays`
  returns cross-game tickets for 2–6 legs when enough games exist and falls back cleanly on a 2-game slate requesting 4
  legs; `#pick-detail` (`SameGameOnly: true`) still returns Green same-game fits. Latency test
  `TestSelectHighlightsFitLatencyBudget` stays green.
- **Wager haircut:** Saving a wager on a 2-leg SGP with `+300` vs. `+450` straight math renders `data-sgp-haircut` with
  the exact cut percentage and American odds; adding a boost renders the covered/trails note; cross-game slips and SGPs
  within 2% of straight math omit the box.

## Risks

- **Short multi-game slates (playoffs / Thanksgiving):** Enforcing `maxPerGame = 1` strictly would yield zero 4–6 leg
  optimizer builds on a 2- or 3-game slate. Mitigated by falling back to `maxPerGame = 2` only when `maxPerGame = 1`
  cannot fill `TargetLegs`.
- **Existing tests asserting Green-first fit ordering or 2-per-game optimizer builds:** Multi-game fixtures in
  `internal/board/highlights_test.go` and `optimizer_test.go` may assert the old same-game preference. Update multi-game
  expectations intentionally while keeping explicit single-game (`SameGameOnly` / 1-game map) tests covering Green fit
  ranking.
- **Stale book odds in `wagerView`:** If archived/current odds moved after placement, `straightCombinedDecimal` falls
  back to each leg's stored `leg.Odds` when a book quote is absent, keeping the comparison anchored to the slip's own
  prices without failing or hitting external APIs.

## TODO

### Phase 1: Add Yellow same-game parlay linter rule and catalog entry

Complexity: low (local rule addition following the exact `oneGamePile` and `Catalog()` pattern in `internal/analyzer`)

Risk: low (pure deterministic Go with full unit, copy-contract, and grading-guide coverage and zero impact on Parlay
grade)

- [x] Add `same_game_parlay` (`LintYellow`) to `internal/analyzer/lint.go` for games with exactly 2 legs on multi-game
      slates (`len(c.games) > 1`), register it in `internal/analyzer/catalog.go`, add unit and copy tests in
      `lint_test.go` and `lint_copy_test.go`, and update `docs/concepts/analyzer.md` and
      `docs/reference/analyzer-rules.md`.

### Phase 2: Default multi-game highlights and optimizer to cross-game builds

Complexity: medium (coordinates slate-scope logic across fit ranking, Auto combos, and branch-and-bound optimizer
fallback)

Risk: low (read-only selection logic over cached rows covered by deterministic unit and latency-budget tests)

- [x] Update `internal/board/highlights.go` (`selectTopFitLegs`, `selectTopParlays`) so multi-game slates rank
      cross-game `Good Price` fits ahead of same-game legs and keep Auto combos cross-game while preserving Green fits
      on single-game slates and `#pick-detail`, with tests and doc updates in `docs/concepts/analyzer.md` and
      `docs/concepts/slips.md`.
- [x] Update `internal/board/optimizer.go` (`OptimizeParlays`) to default multi-game builds to `1` leg per game (with
      fallback to `2` when `TargetLegs` exceeds eligible game count), with unit tests covering multi-game, short-slate,
      and single-game builds.

### Phase 3: Show SGP payout haircut receipt in My wager

Complexity: low (pure math helper in `internal/parlay` wired into `wagerView` and `slip-wager` template)

Risk: low (read-only display addition on saved wagers with zero schema changes and direct handler test coverage)

- [x] Add `parlay.EvaluateSGPHaircut` in `internal/parlay` with unit tests, wire it into `slipHandlers.wagerView` using
      shared straight combined odds for slips with 2+ counting legs in one game, render the `data-sgp-haircut` callout
      in `web/templates/partials.html`, add handler tests in `internal/web/wagers_test.go`, and document the formula in
      `docs/reference/odds-math.md`.

## Reviews

- [x] Final review: agy@gemini-4-neon-medium
