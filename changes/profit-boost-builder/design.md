# Design: Profit boost builder for DK and FD promos

## Key decisions

- **Approach:** Model a **Boost goal** as stateless query/form parameters carried through `pickState` and `#pick-state`
  (plus optional `sessionStorage` handoff per slip for the My wager dialog), backed by a pure `board.BoostGoal`
  evaluator and extended `board.OptimizeParlays` constraints. Ruled out adding a new `slips.mode` or SQLite promo-wallet
  table because profit boosts are personal sportsbook tokens, not shared club modes.
- **Touches:** `internal/board` (`boost.go`, `optimizer.go`, `highlights.go`, `loader.go`), `internal/web`
  (`pick_state.go`, `pick.go`, `wagers.go`, `week.go`, `engagement.go`), `web/templates` (`partials.html`, `pick.html`,
  `week.html`), `web/static/app.js`, and docs (`docs/concepts/slips.md`, `GLOSSARY.md`). `internal/slips` lifecycles,
  Versus privacy, and export deep-link builders stay unchanged.
- **Done when:** A player can tap "+ Use a profit boost" (or open the Boost goal bar on any open pick board), pick a
  DK/FD promo preset (e.g., `+25%`, `SGP+`, `3+ legs`, `+300 min`), see live pass/fail rule chips and boosted payout in
  the dock and tray, get qualifying Red-conflict-free combo suggestions from Cleanest builds, and see `book` and
  `boost_pct` prefilled when opening My wager.

## Context

`internal/board` already owns dual-book row building (`BuildDualBook`), suggestion scoring (`SelectHighlights`), and
combinatorial parlay optimization (`OptimizeParlays` in `internal/board/optimizer.go`, supporting `TargetLegs`,
`SameGameOnly`, `RiskMode`, `MinHitPct`/`MaxHitPct`, and existing `SlipLegs`). `internal/parlay` already provides
`CombinedOdds`, `DecimalToAmerican`, `Payout(stake, decimal, boostPct)`, and `EvaluateSGPHaircut`.

On the web layer, `internal/web/pick_state.go` drives all pick-board query params and hidden inputs (`#pick-state`) from
one table (`pickFields`), which automatically propagates state across slate search, game drilldown, detail swaps, and
swap sheets. Solo users already have zero-friction **Draft slips** (`GET /slips/draft?week={id}`).
`GET /slips/{id}/wagers/me` renders the **My wager** modal (`slip-wager`).

### Before

```mermaid
flowchart LR
  PS["pickState<br/>(q, group, cat, tf, win, sort, game, eligible)"] --> PICK["pick.go / highlights"]
  PICK --> OPT["board.OptimizeParlays<br/>(TargetLegs, SameGameOnly, RiskMode)"]
  PICK --> DOCK["Dock & Tray<br/>(straight combined odds & $10 preview)"]
  SLIP["Locked slip"] --> WAGER["GET /slips/{id}/wagers/me<br/>(defaults boost=0, book=homeBook)"]
```

## Approach

### After

```mermaid
flowchart LR
  WEEK["Week page<br/>(+ Use a profit boost)"]
  PS["pickState<br/>(+ boost book, %, type, mins, game)"]
  WEEK -->|"draft or open slip + boost params"| PS
  PS --> EVAL["board.EvaluateBoostGoal<br/>(pass/fail rules + boosted payout + SGP note)"]
  PS --> OPT["board.OptimizeParlays<br/>(+ BoostGoal constraints)"]
  EVAL --> DOCK["Dock & Tray<br/>(rule chips + boosted return)"]
  OPT --> HI["Cleanest builds / Best fits<br/>(qualifying combos)"]
  DOCK -->|"sessionStorage / query prefill"| WAGER["GET /slips/{id}/wagers/me<br/>(prefills book + boost_pct)"]
```

### 1. Pure boost model and evaluator (`internal/board/boost.go`)

Define `BoostType` (`any`, `sgp`, `sgp_plus`) and `BoostGoal`:

```go
type BoostGoal struct {
	Book           string    // "draftkings" or "fanduel" (empty = inactive)
	BoostPct       float64   // e.g. 25, 30, 50
	Type           BoostType // any | sgp | sgp_plus
	MinLegs        int       // e.g. 3 (0 = unset)
	MinCombinedOdd int       // American, e.g. +300 (0 = unset)
	MinLegOdd      int       // American floor, e.g. -200 (0 = unset)
	RequiredGameID string    // optional game ID that must appear on the ticket
}
```

`EvaluateBoostGoal(goal BoostGoal, legs []BoostLeg) BoostStatus` checks every active constraint deterministically
without ever blocking a pick:

- **Leg count:** `len(legs) >= goal.MinLegs`.
- **Shape (`Type`):**
  - `sgp`: at least 2 legs and all legs share one `GameID`.
  - `sgp_plus`: at least 2 legs share one `GameID` **and** at least 1 leg belongs to a different `GameID` (matching
    DK/FD SGP+ definitions).
  - `any`: always passes.
- **Required game:** if `RequiredGameID != ""`, at least one leg has `GameID == RequiredGameID` (for `sgp`, all legs
  must be in `RequiredGameID`).
- **Per-leg odds floor (`MinLegOdd`):** every leg's book-matched American odds (falling back to the leg's stored odds)
  must be `>= MinLegOdd` in decimal terms (e.g., `-150` passes `-200`; `-250` fails `-200`). Reports which legs are
  below the floor.
- **Combined odds (`MinCombinedOdd`):** straight combined decimal odds of the legs must meet or exceed
  `parlay.AmericanToDecimal(MinCombinedOdd)`.
- **Boosted payout preview:** computes straight return vs. `parlay.Payout(stake, combinedDec, goal.BoostPct)` and flags
  `HasSGP` when 2+ legs share a game so the UI can show a plain-English SGP haircut heads-up ("Books price same-game
  legs lower than straight math—your boost helps offset the cut").

### 2. Optimizer integration (`internal/board/optimizer.go`, `internal/board/highlights.go`)

Extend `OptimizeOptions` with `Boost *BoostGoal`:

- When `Boost != nil && Boost.Active()`:
  - Filter candidate rows using `Boost.Book`'s quote (`DK` or `FD`) when checking `MinLegOdd`.
  - Enforce `SameGameOnly = true` when `Boost.Type == BoostSGP` (and lock to `RequiredGameID` if set).
  - For `BoostSGPPlus`, allow `MaxPerGame = 2` (or higher if needed) and require the final leaf to satisfy
    `EvaluateBoostGoal` (at least 2 legs in one game + 1 leg in another, `RequiredGameID` included if set, and
    `combinedDecimal >= AmericanToDecimal(MinCombinedOdd)`).
  - Target `max(opts.TargetLegs, Boost.MinLegs)` when the user hasn't picked a higher leg count.
  - Score leaves using the existing `Parlay grade` / `Price tag` / `Construction linter` rules so suggested tickets stay
    Red-conflict-free and never promote bad-price bloat just to hit an odds floor.

### 3. Pick board state, UI, and wager handoff (`internal/web/`, `web/templates/`, `web/static/app.js`)

- **`pick_state.go`:** Add the 7 boost fields (`bb`, `bp`, `bt`, `bl`, `bo`, `blo`, `bg`) to `pickFields` with strict
  validation/clamping. They automatically flow through `#pick-state`, `PageURL`, `DetailURL`, `ResultsURL`, and
  `SwapURL`, and forward to `GET /slips/{id}/highlights`, `/pick/dock`, and `/tray`.
- **Boost Goal bar (pick board header):** Collapsed behind a compact **"Profit boost"** pill button
  (`data-track="boost-goal-toggle"`). Expanding reveals a 3-tap phone-first panel:
  - One-tap common presets (`DK 25% SGP+`, `FD 30% 3+ Leg`, `50% SGP`, `Clear`) plus compact controls for Book, Boost %,
    Type, Min legs, Min odds, Optional per-leg floor, and Required game dropdown (scoped to the slip's upcoming games).
  - Submitting applies via HTMX swap of `#pick-body` + OOB dock/tray update and pushes the URL.
- **Week page entry point:** For solo groups with an upcoming week, add a secondary **"+ Use a profit boost"** link next
  to "+ Build a slip" that opens `/slips/draft?week={id}&boost_open=1` so the Boost Goal bar starts expanded.
- **Dock & tray checklist:** When a Boost goal is active, render compact pass/fail rule chips (`3/3 legs ✓`, `SGP+ ✓`,
  `+260 / +300 min`) and the boosted profit preview (`$10 → $42.50 w/ +25%`), plus an SGP haircut note when legs share a
  game.
- **Wager prefill:** When a Boost goal is active on `/slips/{id}/pick` (or when committing a Draft slip with an active
  Boost goal), `app.js` stores `{book, boostPct}` in `sessionStorage` keyed by `slipID` (and Draft commit preserves it
  onto the committed slip ID). Opening `#wager-dialog` passes `?book=&boost=` to `GET /slips/{id}/wagers/me`, which
  prefills `book` and `boost_pct` only when the member has no saved wager yet.
- **Engagement tracking:** Register every new `data-track` name in `internal/web/engagement.go` (`engagementTapNames`).

## Verification

- Standard unit, lint, and template checks: `go generate ./... && golangci-lint run ./... && go test -short ./...`
- `internal/board` unit tests covering `EvaluateBoostGoal` for `any`, `sgp`, and `sgp_plus` (including edge cases: 2
  legs in 1 game fails `sgp_plus`, 3 legs in 3 games fails `sgp_plus`, negative American per-leg floors like `-150` vs
  `-250`, required game checks, and boosted payout math).
- `internal/board` optimizer tests verifying `OptimizeParlays` with a `BoostGoal` returns only Red-conflict-free tickets
  meeting `MinCombinedOdd`, `MinLegOdd`, `SGP`, `SGP+`, and `RequiredGameID`, and completes partially built `SlipLegs`
  cleanly (returning empty rather than invalid tickets when impossible).
- `internal/web` handler tests verifying `pickState` round-tripping of boost params, dock/tray checklist rendering,
  highlights filtering with boost params, "+ Use a profit boost" draft flow, and
  `GET /slips/{id}/wagers/me?book=&boost=` prefill without overwriting existing saved wagers.
- Engagement template test (`TestEngagementTemplates`) passes for all new buttons/controls.

## Risks

- **Optimizer search space on `SGP+`:** Allowing multiple legs in one game plus cross-game legs can expand combinations;
  mitigate by keeping `maxOptPool` and `maxLeafEvaluations` bounded and pruning invalid `MinLegOdd` candidates before
  leaf enumeration.
- **Straight math vs. actual book SGP odds:** Sportsbooks price SGP legs lower than straight multiplication, so a ticket
  that shows `+310` in straight math might quote `+280` on DK/FD. Mitigate by showing an explicit heads-up note whenever
  `HasSGP` is true ("SGP odds on the book may be lower than straight math—leave a little cushion above the minimum").
- **URL bloat:** Keep param names short (`bb`, `bp`, `bt`, `bl`, `bo`, `blo`, `bg`) and omit empty defaults so normal
  pick-board URLs stay untouched.

## TODO

### Phase 1: Pure boost goal evaluator and optimizer constraints

Complexity: medium (requires coordinating SGP/SGP+ structural rules, American odds floor math, and combinatorial search
pruning inside `internal/board`)

Risk: low (pure deterministic Go logic in `internal/board` with direct unit-test coverage and zero UI or storage blast
radius)

- [x] Add `BoostGoal`, `BoostType`, `BoostStatus`, and `EvaluateBoostGoal` in `internal/board/boost.go` with tests
      covering `any`, `sgp`, `sgp_plus`, per-leg odds floors, combined odds minimums, required game checks, and boosted
      payout math.
- [x] Extend `board.OptimizeOptions`, `OptimizeParlays`, and `SelectHighlights` in `internal/board/optimizer.go` and
      `internal/board/highlights.go` to filter and complete Red-conflict-free qualifying combos when a `BoostGoal` is
      active, with unit tests for SGP, SGP+, min-odds floors, required games, and impossible constraints.

### Phase 2: Pick board Boost Goal bar, dock/tray checklist, and wager prefill

Complexity: medium (wires new `pickState` fields across pick-board templates, HTMX highlights/dock/tray partials, solo
draft entry, and wager prefill)

Risk: medium (touches pick-board HTMX state, engagement allowlists, and client `sessionStorage` handoff where template
and JS mismatches need handler and layout tests)

- [x] Add boost query fields to `internal/web/pick_state.go`, render the collapsible 3-tap Boost Goal bar (with DK/FD
      presets and clear action) on `web/templates/pick.html` / `partials.html`, add the solo "+ Use a profit boost"
      shortcut on `web/templates/week.html`, and register all new `data-track` names in `internal/web/engagement.go`,
      with handler tests in `internal/web/`.
- [x] Surface the live Boost Goal eligibility checklist, boosted payout preview, and SGP cushion heads-up in the pick
      dock, tray, and highlights (`internal/web/pick.go`, `web/templates/partials.html`), wire `sessionStorage` +
      `?book=&boost=` prefill into `GET /slips/{id}/wagers/me` (`internal/web/wagers.go`, `web/static/app.js`), and
      update `docs/concepts/slips.md` and `GLOSSARY.md` (`Boost goal`).

## Reviews

- [x] Final review: agy@gemini-4-neon-medium
