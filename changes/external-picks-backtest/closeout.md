# Close-out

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
