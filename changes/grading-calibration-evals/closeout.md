# Close-out

## Overview

```mermaid
flowchart LR
  Archive[("Archived Pre-Kickoff Odds + Final Boxscores")] --> Replay["internal/replay: Pre-Kickoff Group Replay"]
  Archive --> Eval["internal/eval + cmd/eval: Offline Market-Wide Audit"]
  Analyzer["internal/analyzer: Hit Chance, Price Tag, Parlay Grade, Linter"] --> Replay
  Analyzer --> Eval
  Replay --> Transparency["Record Book: How the Grades Held Up"]
  Eval --> Report["Calibration, Payout, Linter Lift, Pair Discovery & Policy Backtests"]
```

## Consequences

- **Easier:** Auditing `internal/analyzer`'s de-vigging, one-way hold baselines, and Red/Green linter lift against full archived NFL slates without touching live request paths or spending API credits.
- **Easier:** Explaining to group members how `Parlay grade`, `Price tag`, `Hit chance`, and linter findings held up on their settled slips with ticket hold, payout efficiency, and sample-size context.
- **Harder:** Maintaining hold-baseline or vig-stack math requires keeping `analyzer.TicketHoldPct` and `analyzer.LegHold` aligned across `internal/analyzer`, `internal/replay`, and `internal/eval`.
- **Revisit:** Raise or adjust the `LowSample` thresholds (`10` graded slips / `20` decided legs) and `--min-samples` (`30` pairs) once a full season of archived prop boxscores and group slips is available.

## Alternatives considered

- **Running market-wide evals inside `cmd/server`:** Rejected because scanning full-slate archived payloads on Cloud Run request paths risks latency and memory spikes; an offline `cmd/eval` CLI keeps production lean and free-tier safe.
- **Evaluating Parlay grades by raw win rate:** Rejected because heavy-chalk `Rip Off` legs win often while paying poorly; measuring payout efficiency (Units P/L and ROI) and ticket hold drag reflects what `Price tag` and `Parlay grade` actually grade.
- **Persisting derived grade snapshots or eval reports in SQLite:** Rejected to avoid schema migrations and keep replay and eval reports idempotent from the raw response archive.
- **Auto-enabling discovered pair correlations in `analyzer.Lint`:** Rejected because multiple testing over market pairs can surface noise; pair discovery emits candidate rules with confidence bounds for human review instead.

## Implementation notes

- **Pair-discovery and backtest refinements beyond the initial plan:** Odds averaging was moved to decimal space, unbettable `book_refuses` combinations were excluded from pair discovery and Red-conflict policy backtests, and `same_player` prop archetypes were separated from `same_team` archetypes.
- **Archive coverage limits:** Older weeks that lack archived final ESPN boxscore payloads cannot settle player props; those legs drop out of prop calibration and are surfaced via `DataCoverage` counts rather than failing the run.
- **Small-sample limits:** Single-group Record Book rollups remain noisy early in a season, so `How the grades held up` displays explicit counts and a variance warning whenever a season has fewer than 10 graded slips or 20 decided legs.

## Follow-ups

- Run `cmd/eval` against a Litestream-restored production SQLite archive to audit one-way hold baselines (such as anytime touchdowns) and evaluate whether any high-confidence pair-discovery candidates warrant new Red or Green `analyzer.Lint` rules.
