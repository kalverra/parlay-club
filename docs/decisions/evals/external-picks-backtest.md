---
id: adr-external-picks-backtest
title: External picks CSV backtester
type: decision
summary: External picks CSV backtester
area: evals
touched:
    - cmd/eval
    - internal/eval/picks
related:
    - external-picks
closed: "2026-12-19"
---

# External picks CSV backtester

## Context

We archive pre-kickoff sportsbook odds, PrizePicks standard prop lines, ESPN box scores, and nflverse player stats, and
our offline evaluator already audits market calibration and synthetic parlay policies. What we cannot do today is feed
in a list of external picks—starting with The Fantasy Footballers' weekly Starts of the Week and Fantasy Faceoff
PrizePicks selections, and later other analysts, channels, or pick formats—and measure whether they beat the market over
time.

Without a dedicated backtester, testing an outside analyst's track record means either doing spreadsheet math by hand or
polluting a live club's slips and Record Book. Worse, judging fixed-multiplier pick'em entries at standard `-110`
single-leg odds misstates their real break-even hit rates, and non-betting calls like fantasy "Starts of the Week" have
no line of their own until they are mapped onto pre-kickoff prop proxies.

## Goals and non-goals

**Why now:** We want to start logging weekly Fantasy Footballers picks in a simple CSV and measure whether their Starts
of the Week and PrizePicks selections show real closing line value (CLV) or positive ROI across seasons, while keeping
the format open to other pickers and formats later.

**Goals:**

- Ingest manually entered external picks from a plain, source-agnostic CSV (tagging source/channel, picker, and pick
  format) without touching live club slips, users, or the Record Book.
- Keep the evaluator structured around pluggable pick formats and payout models so new sources, sportsbook
  straight/parlay picks, or other DFS pick'em platforms can be added without rewriting the grading pipeline.
- Resolve player names to canonical identities and grade every settled pick against archived box scores (with nflverse
  stats as a fallback when a past week has no archived game data).
- Map fantasy Starts of the Week (and similar line-less recommendation formats) onto deterministic pre-kickoff over-prop
  proxies by position so they can be evaluated against real market lines and prices.
- Evaluate PrizePicks selections using actual PrizePicks slip payout tables (Power and Flex tiers) alongside per-leg hit
  rate, CLV against pre-kickoff market consensus, and sample-size confidence intervals, broken down by source, picker,
  format, and market.
- Flag or exclude non-standard DFS modifiers (such as Green Goblins, Demons, or promos) whose custom multipliers are
  absent from standard odds archives.

**Non-goals:**

- Automated YouTube transcript scraping or LLM-based pick extraction (banter, nicknames, fake-outs, and missing speaker
  labels make deterministic transcript parsing unreliable).
- Storing external picks in the live web app, showing them in the Record Book, or exposing new HTTP routes.
- Fetching extra paid odds credits or changing live ingest and refresh behavior.

## Decision

Add an offline CSV backtesting mode to the existing evaluation CLI that reads manually logged external picks from any
source, resolves line-less formats (such as Starts of the Week) to pre-kickoff prop proxies, grades them read-only
against our archived slate and nflverse stats, and reports hit rate, CLV, and format-aware ROI.

### Before

```mermaid
flowchart LR
  ARCHIVE[Archived odds and box scores] --> EVAL[Offline market evaluator]
  NFLV[nflverse weekly stats] -. unused by eval .-> EVAL
  EVAL --> REPORT[Calibration and synthetic policy report]
```

### After

```mermaid
flowchart LR
  CSV[External picks CSV] --> BACKTEST[External picks backtester]
  ARCHIVE[Archived odds and box scores] --> PROXY[Line-less format proxy mapper]
  PROXY --> BACKTEST
  ARCHIVE --> BACKTEST
  NFLV[nflverse weekly stats] --> BACKTEST
  PAYOUT[Format payout models] --> BACKTEST
  BACKTEST --> OUT[Source, picker, format, CLV, and ROI report]
```

This beats two obvious alternatives:

- **Importing into live slips (`history` seed):** Mixes external picks into a real club's Record Book, forces every
  format into standard sportsbook parlay semantics, and mutates the database.
- **Automated YouTube transcript parsing:** Real episode transcripts lack speaker diarization and contain nicknames,
  fake-out jokes, and implicit "less" phrasing; a source-agnostic manual CSV (~24 rows per week per show) is faster to
  maintain, stays 100% deterministic, and works equally well for podcasts, newsletters, X posts, or friends' picks.

`complexity` is `medium` because the change coordinates player-identity resolution, extensible format/payout seams
(starting with position prop proxies and PrizePicks Power/Flex tables), and dual grading sources (archived box scores
plus nflverse fallback) across existing evaluation packages. `risk` is `low` because it runs strictly offline against a
read-only database handle with zero effect on live web traffic or stored club data, and deterministic unit tests can
cover every CSV parsing, proxy mapping, and payout rule.

## Overview

### Before

```mermaid
flowchart LR
  ARCHIVE["Archived odds and box scores"] --> EVAL["Offline market evaluator"]
  NFLV["nflverse weekly stats"] -. unused by eval .-> EVAL
  EVAL --> REPORT["Calibration and synthetic policy report"]
  CACHE["Web eval cache"] --> EVAL
```

### After

```mermaid
flowchart LR
  CSV["External picks CSV"] --> CLI["cmd/eval --picks"]
  CLI --> BACKTEST["External picks backtester (internal/eval/picks)"]
  ARCHIVE["Archived odds, rosters, box scores"] --> PROXY["ProxyMapper registry (start_of_week)"]
  PROXY --> BACKTEST
  ARCHIVE --> BACKTEST
  NFLV["nflverse_player_weeks fallback"] --> BACKTEST
  PAYOUT["PayoutModel registry (prizepicks, straight, parlay)"] --> BACKTEST
  BACKTEST --> OUT["Deterministic text or JSON report"]
  ARCHIVE --> EVAL["Default market-wide evaluator"]
  CACHE["Web eval cache"] --> EVAL
```

## Consequences

- **Easier:** Measure outside analysts' weekly picks (starting with Fantasy Footballers Starts of the Week and PrizePicks selections) against archived lines, CLV, and format-aware ROI without spreadsheet math or touching live club slips.
- **Easier:** Add new line-less formats or sportsbook/DFS payout rules by registering a `ProxyMapper` or `PayoutModel` without changing the grading loop.
- **Easier:** Judge small samples and archive gaps directly from 95% Wilson CIs and explicit coverage counts.
- **Harder:** Keep manual CSV logs accurate (~24 rows/week per show) and keep explicit payout tables aligned if PrizePicks changes standard Power/Flex multipliers.
- **Revisit:** Add effective-date versioning to payout tables if tracked PrizePicks history crosses a multiplier change.
- **Revisit:** Check whether return-TD coverage matters enough to supplement `nflverse_player_weeks` for older weeks without ESPN box scores.

## Alternatives considered

- **Importing into live slips (`history` seed):** Pollutes a club's Record Book, forces every pick format into sportsbook parlay semantics, and mutates the database.
- **Automated YouTube transcript scraping or LLM extraction:** Episode transcripts lack speaker labels and include nicknames, fake-outs, and implicit "less" phrasing. A source-agnostic manual CSV stays deterministic and works for podcasts, newsletters, posts, or friends' picks.
- **Extending `internal/eval` directly:** The web server's eval cache calls `eval.LoadMarketSlate` and `eval.EvaluateSlate`. Isolating external-pick code in `internal/eval/picks` leaves the live market-wide eval path untouched.

## Implementation notes

- Final review caught and fixed four settlement/matching edge cases:
  - Incomplete multi-leg slips (where a leg failed to resolve or settle) could silently settle as stepped-down wins or refunds; incomplete slips are now excluded from settlement, and `PrizePicksPayout.Settle` enforces exact tier leg counts.
  - Stepped-down 1-active-leg refunds (`1.0x` return) were classified as `Won` or `Partial`; `1.0x` returns now classify as `Refund`.
  - One-sided proxy legs could record vigged implied probabilities; `FairProb` is now recorded only when the archived quote is no-vig.
  - Aliased `start_of_week` picks passed the raw CSV name into proxy matching instead of the resolved canonical player name; proxy matching now uses the canonical name.
- Older weeks with no archived pre-kickoff odds cannot price `start_of_week` proxies or compute CLV for `prizepicks` picks. They grade hit rate and slip ROI via `nflverse_player_weeks` only, with gaps surfaced in coverage counts.
- `nflverse_player_weeks` omits punt and kick return TDs when grading `ANYTIME_TD`. Archived ESPN box scores take precedence whenever available.
- Non-standard DFS modifiers (`goblin`, `demon`, `promo`) and any slip containing one are excluded from standard hit-rate and ROI aggregates because their custom multipliers are absent from the archive.
- Unpriced proxy/sportsbook fallback uses `-110` only when archived odds are missing and tracks that fallback in coverage.

## Follow-ups

- Add a `ProxyMapper` for additional line-less weekly formats (for example `sit_of_week` mapped to `UNDER` props or `td_call` mapped to `ANYTIME_TD` `YES`).
- Add `PayoutModel` implementations for other DFS pick'em platforms (for example Underdog Pick'em) as new external sources are logged.
- Add effective-date versioning to PrizePicks payout tables if future seasons shift standard Power/Flex multipliers.
