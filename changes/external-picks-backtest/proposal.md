---
slug: external-picks-backtest
status: implementing
created: "2026-12-19"
accepted_by:
    - Adam Hamrick
accepted_at: "2026-12-19T17:39:48Z"
area: evals
complexity: medium
risk: low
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
