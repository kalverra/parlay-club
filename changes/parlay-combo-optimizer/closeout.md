# Close-out

## Overview

```mermaid
flowchart LR
  Signals["Cached Board Signals"] --> Prefilter["Mode Prefilter + Red-Drop (max 16)"]
  OpenSlip["Open Slip Legs"] --> Solver["Deterministic Combo Optimizer (2–6 legs)"]
  Controls["Target Legs (2–6) + Risk Mode"] --> Solver
  Prefilter --> Solver
  Analyzer["ScoreParlay & Construction Linter"] --> Solver
  Solver --> Strip["Highlights Strip (Multi-Leg Builder)"]
  Strip --> Batch["One-Tap Batch Add"]
```

## Consequences

- **Easier:** Building or completing 2- to 6-leg group tickets from cached board odds without manual trial and error, while keeping `Price tag` quality, low ticket hold, and Red-conflict-free construction.
- **Easier:** Keeping DFS parlay scoring aligned with `Parlay grade` via shared `ScoreParlay` helpers, eliminating formula drift between the analyzer and the board optimizer.
- **Harder:** Maintaining the highlights strip query contract, since both `risk` and `legs` parameters must round-trip across toggle links and `board-updated` refreshes.
- **Revisit:** Candidate pool caps (`16` rows, `3` per game, `2500` leaf evaluations) if dense slates cause strong cross-game 5- or 6-leg combinations to be pruned before evaluation.

## Alternatives considered

- **LLM-based parlay assembly:** Rejected because it violates the plain-Go deterministic rule, adds latency and API cost, and cannot be backtested reproducibly against archived odds.
- **Exhaustive brute-force search over the full slate:** Rejected because $\binom{N}{6}$ grows too fast for single-instance Cloud Run latency budgets; bounded prefiltering with incremental `LintRed` pruning keeps full-slate optimization under 100 ms locally.
- **Approximate inline parlay scoring in the DFS:** Rejected during review after formula drift from `gradeParlay` risked misranking candidates; sharing `ScoreParlay` keeps DFS leaf scoring exact without extra allocations.

## Implementation notes

- The proposal and design planned an offline eval hook (`internal/eval`) to backtest `OptimizeParlays`, and the design sketched wiring `OptimizeParlays` into `SelectHighlights`; neither shipped—`OptimizeParlays` is only called from the slip-hub highlights handler when `legs` (`2`–`6`) is set.
- Single-game `#pick-detail` views do not expose the leg-count selector; multi-leg optimization targets cross-game slip-hub builds (defaulting to at most 2 legs per game and 1 per player).
- Returning only newly suggested legs in `ParlayHighlight.Legs` while scoring `Grade` and `CombinedOdds` over the full ticket assumes `RemainingSlots` is checked against the delta count before batch-adding.

## Follow-ups

- Wire `board.OptimizeParlays` into `internal/eval` weekly policy backtesting so 2–6 leg optimizer builds can be benchmarked against archived slates alongside static synthetic policies.
- Evaluate whether `MaxPerGame` or pool diversity caps should relax automatically when fewer than `need` compatible cross-game candidates remain on short slates (such as playoff weeks).
