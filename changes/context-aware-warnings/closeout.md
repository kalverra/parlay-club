# Close-out

## Overview

```mermaid
flowchart LR
  subgraph Before["Before"]
    I1["Legs + Eligible game map"] --> R1["Slip review"]
    R1 --> L1["Scope-blind linter<br/>misfiring thresholds · Red pass-vs-rush<br/>stacked Under Reds · repeated SGP notes"]
    R1 --> P1["Scope-blind pacing<br/>1 PM note on Early-only slates"]
    L1 --> G1["Parlay grade<br/>-8 per Red"]
    L1 --> O1["Optimizer<br/>multi-leg Yellows only"]
    E1["Offline eval<br/>missing prop teams · raw odds lift"]
  end
  subgraph After["After"]
    I2["Legs + Eligible game map"] --> R2["Slip review"]
    R2 --> L2["Context-aware linter<br/>map count · calibrated rules · folded Under Red<br/>6 new findings · pre-kickoff gating"]
    R2 --> P2["Context-aware pacing<br/>map kickoff windows"]
    L2 --> G2["Parlay grade<br/>-8 per Red (unchanged)"]
    L2 --> O2["Optimizer<br/>new Green stacks · single-leg Yellows"]
    E2["Offline eval<br/>roster team backfill · HitA * HitB lift<br/>Red, Yellow & Green pairs"]
  end
```

## Consequences

- **Easier:** Deriving slate scope from the eligible `games` map preserves `ReviewSlip`, `Lint`, and `ScoreParlay` signatures across every caller and prevents drift between the game map and a second scope argument.
- **Easier:** Folding overlapping favorite-spread conflicts into `total_contradiction` keeps the `-8` per Red finding invariant intact across `gradeParlay`, the combo optimizer, and `/docs/grading`.
- **Easier:** Roster team backfill and empirical marginal baselines (`HitA * HitB`) let `cmd/eval` measure real correlation lift without seasonal Over/Under hit-rate skew or duplicated teamless props.
- **Harder:** Pre-kickoff gating (`Game.Started`) and single-leg Yellow findings (`injured_player`, `weather_over`) add state boundaries that must stay aligned across signal loading, linting, and `board.OptimizeParlays`'s per-item Yellow accounting.
- **Harder:** Changing Red severities and thresholds shifts replayed Record Book grades and highlight filtering for older slips that hit those edges.
- **Revisit:** Thresholds for `blowout_passing` (`-9.5`), `trailing_rb` (`+175` ML), `dog_spread_fav_ml_middle` (`+3.5`), `dog_passing_stack` (`+6.5`), and severe outdoor weather if a larger settled-game archive shifts the empirical curves.

## Alternatives considered

- **Explicit `SlipContext` parameter on `ReviewSlip` / `Lint`:** Rejected because every live caller already filters `games map[string]Game` to the slip's eligible games; a second parameter adds signature churn and drift risk.
- **Filtering warnings in the web layer:** Rejected because the slip panel, pick tray, highlights, combo optimizer, and Record Book replay all read the analyzer directly.
- **Deduplicating Under penalties inside `gradeParlay`:** Rejected because it breaks the `-8` per Red finding rule across receipts, the optimizer, and `/docs/grading`.
- **Single `dog_spread_fav_ml` code with mixed Red/Yellow severities:** Rejected because `CatalogEntry`, `/docs/grading`, replay, and eval assume one severity per lint code.
- **Keeping `pass_vs_rush` as Red (`-8`):** Rejected after the 2026 archive (`+4.8%` to `+5.3%` marginal-adjusted lift) and 14-week nflverse data (`r = -0.019` yards, `-0.020` carries) showed no negative correlation; Yellow keeps the heads-up without docking grades or blocking highlights.
- **Splitting `quiet_game_stack` into separate 2-leg and 3-leg codes:** Rejected to avoid redundant stacked Green banners on the same Under ticket.
- **Auto-generating linter rules from `cmd/eval`:** Rejected to keep runtime rules small, human-curated, and explainable.
- **Adding combined rushing-and-receiving yards to `pass_vs_rush` or a heavy-chalk Yellow banner:** Rejected because dump-offs correlate positively (`r = +0.128`), and Price tags already flag heavy chalk with `Rip Off`, chalk tax, and payout share.

## Implementation notes

- `buildLinterCorrelations` initially passed single-leg Yellow findings (`injured_player`, `weather_over`) into pair correlation stats; final review fixed it to skip findings with `len(f.LegIDs) < 2` while keeping JSON schemas unchanged.
- `pairAccum` and `buildLinterCorrelations` align `wonA` and `wonB` using `pairArchetype`'s canonical swap bit, falling back to `expectedSum / n` when `HitA * HitB` is `0` or `1` (degenerate all-win or all-loss samples).
- `board.OptimizeParlays` subtracts per-item `itemYellow` counts from pairwise and slip-level counts so single-leg Yellows penalize DFS candidates once per leg.
- `lookupQuoteHold` retries with `Team: ""` when a roster-backfilled leg misses an exact team lookup, preserving hold resolution for quotes originally keyed without a team.
- A false-positive `good-vibes check` `high-level` error on `GLOSSARY.md` cleared once the updated `good-vibes` binary was installed.

## Follow-ups

- `[Docs]` `GLOSSARY.md` terms under `Construction linter` changed or removed; an accepted change must list `glossary` in `amends`. Confirm the proposal front matter includes `glossary` before closing or address the mismatch in a follow-up docs change.
- Run `cmd/eval` against a fresh production archive snapshot to review the roster-backfilled pair discovery, marginal `HitA * HitB` lift, and Yellow-rule audit output end to end.
