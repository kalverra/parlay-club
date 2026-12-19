# Close-out

## Overview

### Before

```mermaid
flowchart LR
  PARLAY["Parlay API bulk props<br/>(flat 3 credits/game)"] -->|"9 player prop markets"| ODDS["Odds store"]
  TOA["The Odds API event props<br/>(1 credit per market)"] -->|"9 player prop markets"| ODDS
  ESPN["ESPN box score &amp; game log"] -->|"core yard/TD/att/kick stats"| GRADER["Leg grader &amp; live progress"]
  NFLV["nflverse weekly table"] -->|"existing core columns"| EVAL["External picks backtester"]
  ODDS --> BOARD["Dual-book pick board &amp; analyzer<br/>(7 categories)"]
  GRADER --> BOARD
  GRADER --> EVAL
```

### After

```mermaid
flowchart LR
  PARLAY["Parlay API bulk props<br/>(flat 3 credits/game)"] -->|"23 player prop markets<br/>(+14 new, alt-tagged suffixes)"| ODDS["Odds store<br/>(no schema change)"]
  TOA["The Odds API event props<br/>(1 credit per market)"] -->|"unchanged 9 markets"| ODDS
  ESPN["ESPN box score &amp; game log"] -->|"expanded stats<br/>(pass, rush, rec, kick, def)"| GRADER["Leg grader, live progress<br/>&amp; play impact"]
  NFLV["nflverse weekly table<br/>(no schema change)"] -->|"reused columns (+5 markets)"| EVAL["External picks backtester"]
  ODDS --> BOARD["Dual-book pick board &amp; analyzer<br/>(+Defense category)"]
  GRADER --> BOARD
  GRADER --> EVAL
```

## Consequences

- **Easier:** Club members and external-pick backtests now cover 14 more full-game player props (passing, rushing, receiving, kicking, and defense) from Parlay API's existing flat-cost bulk fetch with zero extra odds spend and no SQLite migration.
- **Easier:** Centralizing canonical player-market membership and labels in `db.IsPlayerMarket` and `db.MarketLabel` removes four duplicate market switches across seed validation, analyzer, web protection, and external picks.
- **Easier:** Adding a new player prop later has fewer places to drift out of sync, and The Odds API market lists stay protected by unit tests and sandbox query-parity checks.
- **Harder:** Live play-by-play impact matching and box-score parsing now carry sport-specific edge cases (passing-scoped vs. defensive interceptions, fractional half-sacks, defensive plays bypassing offensive-team filters, and discrete count vs. continuous projection models).
- **Harder:** The pick-board category chip bar grows from 7 to 8 chips with `Defense`, leaving less room at phone width.
- **Harder:** Book-specific Parlay API raw keys (including `_alternate` and `_milestones` suffixes and `player_tackles` semantics) can drift upstream without triggering API errors.
- **Revisit:** Revisit the explicit `propsMarkets` allowlist size and `credits_used` if a full-slate game's `/props` response approaches the 10,000-row page cap and triggers a second 3-credit page.
- **Revisit:** Revisit archive-free backtest gaps if we want historical grading for the 9 markets absent from `nflverse_player_weeks` on pre-archive seasons.

## Alternatives considered

- **Requesting the 14 new markets from The Odds API too:** Rejected because The Odds API bills per returned market against a 500-credit monthly cap, while Parlay API already serves these markets at a flat 3 credits per game.
- **Grading-only support for external picks:** Rejected because it would hide dual-book props from the live pick board and drop pre-kickoff CLV tracking for markets Parlay API fetches for free.
- **Including player fantasy points:** Rejected because scoring formulas differ across DraftKings, PrizePicks, Underdog, and Sleeper, FanDuel does not quote it on Parlay API, and ESPN box scores omit two-point conversions.
- **Including longest passing completion or pass+rush+rec yards:** Rejected because ESPN passing box scores do not include longest completion, and Parlay API does not offer pass+rush+rec yards.
- **Including first/last TD scorer or period lines:** Rejected because they require play-by-play scoring order or partial-game linescores beyond full-game box-score totals.
- **Omitting the `markets` filter on Parlay API `/props`:** Rejected because Parlay API serves 800+ raw NFL keys (including period, drive, and book-specific specials), risking multi-page pagination above `limit=10000` and bloated archived bodies.

## Implementation notes

- **Missed play-impact seam during design:** The plan covered live prop projection specs and situational multipliers but missed `internal/progress/plays.go`. Because `db.IsPlayerMarket` now included the 14 new markets, play-by-play impact matching began running on `PASS_INT`, `SACKS`, `FG_MADE`, `XP_MADE`, `RUSH_TDS`, and `REC_TDS` without dedicated handling—flipping polarity on interceptions and sacks and dropping field goals. A final review fix added the missing matching, text scoping, impact polarity, and offensive-team filter bypass for defensive markets, along with regression tests and the remaining route, analyzer, and export doc updates.
- **Minor naming drift from design:** `internal/web/research.go` uses `buildNFLverseResearchGameLog` rather than `buildNFLversePlayerGames`, and `positionPrimaryMarkets` lookups had to guard against keys absent from `nflverse_player_weeks`.
- **Pre-existing lint failure resolved:** Extracting `resolveArchivedGamePlayer` from `resolvePlayer` in `internal/eval/picks/evaluate.go` cleared a pre-existing `gocyclo` limit violation so the lint gate passed.
- **Limits users and maintainers will hit:**
  - Nine of the 14 new markets (`PASS_COMP`, `PASS_INT`, `LONGEST_RUSH`, `LONGEST_REC`, `FG_MADE`, `XP_MADE`, `SACKS`, `SOLO_TACKLES`, `TACKLES_ASSISTS`) have no column in `nflverse_player_weeks`; external picks for those markets on pre-archive seasons report `NeedsGrading`.
  - Unlinked legs for the 14 new markets are skipped by lock-time The Odds API enrichment and fall back to manual export.
  - Markets quoted on only one book or DFS-only remain stored for archive replay, CLV, and manual legs, but do not appear on the dual-book (`draftkings` ∩ `fanduel`) pick board.

## Follow-ups

- Monitor live archive body sizes, row counts against `limit=10000`, and `credits_used` after the first game-day pre-fill to confirm no game paginates past one 3-credit page.
- Check live Parlay API quotes for `player_tackles` and book-specific defensive/kicking alias keys on the first live sync to confirm none have drifted or flipped semantics.
- Verify the 8-chip pick-board category bar (including `Defense`) visually at 375px phone width if not already exercised in a live browser.
- Propose a separate small change for the line-less `almost_upset` external pick format that was kept out of scope here.
