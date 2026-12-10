# Design: Deterministic multi-leg parlay combo optimizer

## Key decisions

- **Approach:** Add a pure, bounded combinatorial optimizer (`board.OptimizeParlays`) in `internal/board` that accepts
  cached board rows, an optional slice of existing open-slip legs, a target total leg count (`2` to `6`), and a
  `RiskMode`, prefilters candidates to a bounded pool, searches combinations with branch-and-bound pruning against
  `analyzer.Lint` and `analyzer.ReviewSlip`, and surfaces the resulting multi-leg builds via the existing highlights
  strip and `POST /slips/{id}/legs/batch` endpoint.
- **Touches:** `internal/board` (new `optimizer.go` + tests, small integration hook in `highlights.go`), `internal/web`
  (`slips.go`, `pick.go` query/view wiring for target leg count), `web/templates/partials.html` (compact leg-count
  selector inside `"highlights-strip"`), `internal/eval` (optional callable hook so future/existing evals can backtest
  optimizer output), and `docs/concepts/analyzer.md` + `docs/reference/routes.md`. Grading formulas in
  `internal/analyzer` and SQLite schemas stay unchanged.
- **Done when:** On an open slip (empty or partially filled), a member can pick a target leg count (`2`–`6`) and a risk
  mode (**Safe**, **Balanced**, **Longshot**) in the highlights strip, receive up to 2 distinct, Red-conflict-free
  multi-leg builds (completing the open slip when legs are already present), add all suggested legs in one tap via
  `/slips/{id}/legs/batch`, and full-slate optimization stays under the 100 ms local latency budget.

## Context

`internal/board/highlights.go` currently implements `SelectHighlights`:

- Scores eligible `Row`s via `analyzer.GradeLeg` and builds a mode-filtered pool (`RiskSafe`, `RiskBalanced`,
  `RiskLongshot`).
- When `len(opts.SlipLegs) == 0`, builds 2- and 3-leg combos (`allow3Leg := mode != RiskSafe`) by enumerating all
  combinations over `boundedUniqueLinePool(pool, maxComboPoolA)` (12 unique line groups), calling `analyzer.ReviewSlip`
  on each, dropping `LintRed`, and deduplicating overlapping combos (`sharesMoreThanOneLeg`).
- When `len(opts.SlipLegs) > 0`, sets `maxParlays = 0` and only returns single-leg fits (`selectTopFitLegs`).
- `web/templates/partials.html` (`"highlights-strip"`) already renders multi-leg combos with a batch-add `<form>`
  posting `legs[0][...]`, `legs[1][...]` to `POST /slips/{id}/legs/batch`, which supports arbitrary leg counts
  atomically via `h.deps.Slips.AddLegs`.
- `GET /slips/{id}/highlights` currently accepts `risk` and optional `game`.

```mermaid
flowchart LR
  Rows["Board Rows + Cached Signals"] --> Select["board.SelectHighlights"]
  Select -->|"empty slip"| Greedy["Enumerate 2–3 leg combos (pool=12)"]
  Select -->|"non-empty slip"| SingleOnly["Single-leg fits only (maxParlays=0)"]
  Greedy --> Strip["highlights-strip -> POST /slips/{id}/legs/batch"]
```

## Approach

### Pure combinatorial solver (`internal/board/optimizer.go`)

Add a dedicated, self-contained solver in `internal/board` that reuses `RowToAnalyzerLeg`, `selectModePool`,
`analyzer.GradeLeg`, `analyzer.Lint`, `analyzer.ReviewSlip`, and `analyzer.TicketHoldPct`:

```go
type OptimizeOptions struct {
    TargetLegs   int            // clamped to [2, 6]; total legs including SlipLegs
    MaxParlays   int            // default 2
    MaxPerPlayer int            // default 1
    MaxPerGame   int            // default 2 (prevents Yellow one_game_pile unless SameGameOnly)
    SameGameOnly bool
    ExcludePicked bool
    RiskMode     RiskMode
    SlipLegs     []analyzer.Leg // existing open-slip legs to build around
}

func OptimizeParlays(
    rows []Row,
    games map[string]analyzer.Game,
    opts OptimizeOptions,
) []ParlayHighlight
```

#### Algorithm & latency bounds

Enumerating $\binom{N}{6}$ blindly over a full NFL slate would blow the 100 ms latency budget. Keep the search fast and
deterministic with four layered bounds:

1. **Remaining-slot guard:** Compute `need := opts.TargetLegs - len(opts.SlipLegs)`. If `need <= 0` or
   `opts.TargetLegs < 2` or `opts.TargetLegs > 6`, return nil immediately.
2. **Pre-scored bounded candidate pool:** Score eligible rows once with `analyzer.GradeLeg`, filter via `selectModePool`
   (preserving `Good Price` preference and `Fair Price` fallback in `RiskSafe`, never `Rip Off`), drop any single
   candidate that immediately adds a `LintRed` finding against `opts.SlipLegs`, and keep at most `maxOptPool = 16`
   unique `(game, market, player/team)` candidates (balancing game diversity so no single game consumes more than 3 pool
   slots unless `SameGameOnly` is true).
3. **Depth-first search with incremental pruning:** Recurse to pick `need` legs from the 16-candidate pool:
   - Enforce at most `MaxPerPlayer` legs per player, no duplicate or opposite-side selections, and at most `MaxPerGame`
     legs per game (2 by default, avoiding `one_game_pile` Yellow crowding unless `SameGameOnly`).
   - Run `analyzer.Lint` incrementally on `slipLegs + chosen` at each step; prune the branch immediately if any
     `LintRed` appears.
   - Cap total evaluated leaf combinations at `maxLeafEvaluations = 2500` (deterministic pool order guarantees identical
     results across runs).
4. **Risk-weighted objective scoring:** Score each valid leaf combination once using pre-computed leg `LegReport`s plus
   `analyzer.ReviewSlip` and `analyzer.TicketHoldPct`:
   - Reject any combo with empty `ParlayGrade.Letter` or `LintRed`.
   - Compute `jointHitProb = Π leg.Hit.Prob` (across all `TargetLegs` legs) and `ticketHold = TicketHoldPct(...)`.
   - Compute a deterministic composite score per `RiskMode`:
     - **Safe:** maximize `jointHitProb` and minimize `ticketHold`, with tie-breakers on `ParlayGrade.Score` and fewer
       Yellow findings.
     - **Balanced:** weight `ParlayGrade.Score`, `jointHitProb`, and low `ticketHold` evenly, with a modest bonus for
       `LintGreen` stacks (`shootout_stack`, `clock_drain_stack`, `pass_catch_stack`, `fav_rb_td`).
     - **Longshot:** weight `ParlayGrade.Score`, `LintGreen` stacks, and higher `CombinedOdds` while penalizing
       `ticketHold > 25%`.
   - Return up to `MaxParlays` (2) builds where no two returned combos share more than half of their newly added legs
     (generalizing `sharesMoreThanOneLeg` for 4–6 leg builds).
   - Set `ParlayHighlight.Legs` to only the **newly suggested legs** (so one-tap `POST /slips/{id}/legs/batch` adds only
     the missing legs without duplicating existing slip legs) and label the combo clearly (e.g., `"5-leg Safe build"` or
     `"Complete to 5 legs · Safe"`), carrying the full-ticket `ParlayGrade` and `CombinedOdds` in the header.

```mermaid
flowchart LR
  Rows["Board Rows"] --> Grade["GradeLeg once per row"]
  Grade --> Pool["Mode Prefilter + Slip Red-Drop (max 16)"]
  Pool --> DFS["Bounded DFS (need = target - len(slip))"]
  DFS -->|"incremental LintRed prune"| Prune["Drop Branch"]
  DFS -->|"valid leaf (<= 2500)"| Score["Risk-Weighted Score<br/>(HitProb, TicketHold, ParlayGrade, Green/Yellow)"]
  Score --> Dedup["Top-K Distinct Builds (max 2)"]
  Dedup --> Batch["highlights-strip -> POST /slips/{id}/legs/batch"]
```

### UI & route wiring (`internal/web` + `web/templates/partials.html`)

- Extend `GET /slips/{id}/highlights` to accept optional `legs=<2..6>` (defaulting to unset/auto, which preserves
  existing 2–3 leg behavior on empty slips and single-leg fits on open slips).
- When `legs` is set (2–6) on the slip hub highlights strip (`!SameGameOnly`), call `board.OptimizeParlays` with
  `TargetLegs: legs`, `RiskMode: risk`, and `SlipLegs: slipLegs`, rendering the returned builds in the existing
  `data-highlight-parlay` card layout with one-tap `"Add N legs"` batch forms (`CanAddAll` checked against
  `remainingSlots >= len(addedLegs)`).
- Add a compact, phone-first leg-count pill bar (`Auto | 2 | 3 | 4 | 5 | 6`) beside the existing
  **Safe / Balanced / Longshot** toggle in `"highlights-strip"` (only on the slip hub, hidden on single-game
  `#pick-detail` where 4–6 leg same-game parlays are out of scope). Both toggles preserve each other's query parameter
  (`?risk=...&legs=...`) via `hx-get` outerHTML swap on `closest [data-highlights-wrap]`.

## Verification

- **Unit, race, & lint:** `go test -race ./internal/board/... ./internal/web/... && golangci-lint run ./...`
- **Optimizer correctness tests:**
  - Empty slip with `TargetLegs` 2, 3, 4, 5, 6 across all 3 `RiskMode`s returns Red-free builds of exact target size
    with no duplicate players or `Rip Off` legs.
  - Partially filled open slip (e.g., 2 existing legs, `TargetLegs: 5`) returns exactly 3 new legs that have zero
    `LintRed` conflicts with the 2 existing legs and never duplicate an existing leg.
  - `RiskSafe` favors higher `jointHitProb` and lower `ticketHold` than `RiskLongshot` on the same fixture slate.
  - Fail-soft when `need <= 0`, `TargetLegs` out of range, or fewer than `need` compatible candidates exist.
- **Latency budget test:** Add `TestOptimizeParlaysLatencyBudget` using the full-slate fixture in `internal/board`,
  asserting 5-leg and 6-leg optimization across all 3 `RiskMode`s completes under 100 ms locally (250 ms CI, matching
  `TestSelectHighlightsFitLatencyBudget`).
- **Web & HTMX integration tests:** Verify `GET /slips/{id}/highlights?risk=safe&legs=5` renders `"Complete to 5 legs"`
  on a partially filled slip, preserves both `risk` and `legs` params across toggle links, and posts only the new legs
  to `POST /slips/{id}/legs/batch`.

## Risks

- **Search latency spike on dense slates:** A 16-candidate pool with 6 legs has $\binom{16}{6} = 8008$ combinations if
  unpruned. Mitigated by per-game caps, incremental `LintRed` pruning, `maxLeafEvaluations = 2500`, and
  `TestOptimizeParlaysLatencyBudget` in CI.
- **Batch-add slot mismatch on partially filled slips:** If `ParlayHighlight.Legs` accidentally included existing slip
  legs, `POST /slips/{id}/legs/batch` would duplicate them or fail `CanAddAll`. Mitigated by returning only the newly
  added legs in `ParlayHighlight.Legs` while computing `Grade` and `CombinedOdds` over the full combined ticket, tested
  explicitly in web integration tests.

## TODO

### Phase 1: Implement deterministic combinatorial parlay optimizer

Complexity: medium (requires bounded DFS with incremental linter pruning, risk-weighted multi-objective scoring,
distinct-build deduplication, and strict latency budgets)

Risk: low (pure function over cached board structs with no I/O or schema impact, verified by deterministic unit and
latency-budget tests)

- [x] Implement `OptimizeOptions` and `OptimizeParlays` in `internal/board/optimizer.go` supporting 2–6 target legs on
  empty or partially filled open slips across `RiskSafe`, `RiskBalanced`, and `RiskLongshot`, enforcing `LintRed`
  exclusion, per-game/per-player caps, and `maxLeafEvaluations` bounds, with unit tests and
  `TestOptimizeParlaysLatencyBudget` in `internal/board/optimizer_test.go`.

### Phase 2: Wire target leg-count controls into the highlights strip

Complexity: low (extends existing `GET /slips/{id}/highlights` query parsing, `highlightsView` mapping, and HTMX pill
toggles in `partials.html`)

Risk: low (read-only highlights swap reusing the existing atomic `POST /slips/{id}/legs/batch` path, covered by handler
tests)

- [x] Add `legs` query parsing (`2`–`6`) in `internal/web/slips.go` (`h.highlights` and `h.slipHighlights`) to invoke
  `board.OptimizeParlays` when requested, add the phone-first `Auto | 2 | 3 | 4 | 5 | 6` toggle bar to
  `"highlights-strip"` in `web/templates/partials.html` preserving `?risk=&legs=`, add handler tests in
  `internal/web/slips_test.go`, and update `docs/concepts/analyzer.md` and `docs/reference/routes.md`.

## Reviews

- [x] Final review: agy@gemini-4-neon-medium
