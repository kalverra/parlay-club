---
id: adr-grading-calibration-evals
title: Grading calibration evals and Record Book transparency
type: decision
summary: Add an offline market-wide calibration and linter eval runner over archived odds and outcomes alongside a Record Book transparency view showing how grades, hit chances, and payouts held up.
area: evals
touched:
    - cmd/eval
    - internal/analyzer
    - internal/eval
    - internal/record
    - internal/replay
    - internal/web
    - web/static
    - web/templates
related:
    - analyzer
    - record-book
closed: "2026-12-08"
---

# Grading calibration evals and Record Book transparency

## Context

After the clean-slate grading shift, the analyzer produces four plain-Go outputs: **Hit chance** (de-vigged market
probability), **Price tag** (price quality against the market), **Parlay grade** (ticket-level price quality minus
bloat, vig stack, and Red conflicts), and the **Construction linter** (Red conflicts, Yellow crowding, and Green
stacks). The Record Book replays settled slips to show per-slip **Process vs. Outcome** stamps, but stops there.

Today we have two blind spots:

- **Members cannot see how the math holds up.** There is no aggregate view in the Record Book showing whether Hit-chance
  percentages match real outcomes, how much vig the group paid across `A`–`F` slips, or how `A`–`B` builds compared to
  `C`–`F` builds on payout efficiency and Units P/L.
- **We cannot empirically audit our rules.** One friend group settles only a few dozen slips a season—far too small to
  tell whether our one-way hold estimates (such as anytime touchdowns) are calibrated or whether Red conflicts and Green
  stacks truly move joint hit rates in NFL games. Meanwhile, the response archive already stores raw pre-kickoff odds
  and settled game results across whole slates.

```mermaid
flowchart LR
  Archive["Archived Pre-Kickoff Odds + Outcomes"] --> Replay["Record Book Replay"]
  Replay --> Stamps["Per-Slip Process vs. Outcome"]
  Archive -. "unused for calibration or correlation" .-> Blind["No Market-Wide Eval"]
  Stamps -. "no grade/payout rollup" .-> Members["No Transparency Summary"]
```

## Goals and non-goals

**Why now:** Clean-slate grading is live and raw odds plus game outcomes are accumulating in the archive. Measuring
calibration and construction correlation now lets us verify our hold baselines and linter rules with real data and show
members why the rules exist—without drifting back into predictive modeling.

**Goals:**

- Build an offline, leak-free eval runner that replays archived pre-kickoff odds and settled NFL outcomes across full
  slates to measure:
  - **Hit-chance calibration** by probability bucket and market type (catching bias in de-vigging and one-way hold
    baselines).
  - **Price tag and Parlay grade efficiency** (hold drag, payout efficiency, and Units P/L—not raw win rate).
  - **Construction linter correlation** (whether Red conflicts co-occur less often and Green stacks co-occur more often
    than independent leg odds imply).
- Add a user-facing **"How the grades held up"** transparency section to the Record Book that rolls up the group's
  settled slips and legs by Parlay grade, Price tag, Hit-chance bucket, and linter findings, alongside payout/Units P/L,
  vig paid, Process vs. Outcome counts, and explicit sample-size context.
- Keep all copy and metrics framed around price quality, calibration, and construction hygiene, matching the
  sharp-friend tone with no +EV or Vegas-beating claims.

**Non-goals:**

- Adding machine-learning models, predictive overlays, or features aimed at beating sportsbook closing lines.
- Tuning Parlay grades or auto-suggestions to maximize raw win rate (which rewards heavy-chalk bloat).
- Calling external APIs, spending odds credits, or persisting derived grade snapshots in SQLite.
- Adding line-shopping or best-book routing features.

## Decision

### Before

```mermaid
flowchart LR
  Archive["Archived Odds + Settled Games"] --> Replay["Group Slip Replay"]
  Replay --> Record["Record Book: Leaderboard & Per-Slip Stamps"]
  Analyzer["Analyzer: Hit Chance, Price Tag, Parlay Grade, Linter"] --> Replay
```

### After

```mermaid
flowchart LR
  Archive["Archived Odds + Settled Games"] --> Replay["Group Slip Replay"]
  Archive --> MarketEval["Offline Market-Wide Eval Runner [new]"]
  Analyzer["Analyzer: Hit Chance, Price Tag, Parlay Grade, Linter"] --> Replay
  Analyzer --> MarketEval
  MarketEval --> Audit["Calibration, Hold & Linter Correlation Report [new]"]
  Replay --> Record["Record Book: Leaderboard & Per-Slip Stamps"]
  Replay --> Transparency["Record Book: How the Grades Held Up [new]"]
```

Build an offline, leak-free market-wide eval runner to audit Hit-chance calibration, hold baselines, and linter
correlations over archived slates, and pair it with a Record Book transparency view that rolls up group-level grade,
payout, vig, and calibration results with honest sample sizes.

Splitting market-wide auditing from group-level reporting beats running evals only on group slips because a single
friend group's seasonal sample is too small to validate de-vig calibration or game-script correlations, while members
still want to see how their own tickets performed by grade and payout. Measuring grades against payout efficiency and
hold drag rather than raw win rate avoids rewarding heavy-chalk slips that win often while paying poorly, and keeping
the runner offline avoids adding runtime cost or live-path complexity.

`complexity: medium` fits because the work coordinates leak-free pre-kickoff reconstruction over archived market-wide
odds and settled game outcomes, correlation and calibration aggregation across multiple market types, and a new Record
Book rollup surface while preserving existing analyzer and replay invariants. `risk: low` fits because the offline eval
runner is strictly read-only with no schema changes or live-grading impact, and both the eval math and Record Book
rollups are verified by deterministic unit tests.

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
