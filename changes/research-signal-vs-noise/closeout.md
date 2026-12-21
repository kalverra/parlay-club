# Close-out

## Overview

`buildBetLineStory` now reads recency-weighted expected opportunity and QB `CPOE` from `analyzer.PlayerStats.EWMA` (computed from the already-loaded `nflverse_player_weeks` slice) and emits one neutral **Signal vs. noise** driver row for both `GET /research/bet/preview` and `GET /research/bet`. Healthy `"No designation"` injury rows drop when more than 5 drivers exist, and the cap rose from 5 to 6 so matchup and weather context never get crowded out.

### Before

```mermaid
flowchart LR
  NW["nflverse_player_weeks"] --> LS["analyzer.loadSignals"]
  LS --> PS["analyzer.PlayerStats<br/>Position, Games, Usage"]
  LS -. "unused for story" .-> EWMA["BuildPlayerEWMAUsage"]
  PS --> Story["web.buildBetLineStory<br/>(max 5 drivers)"]
  Story --> Preview["GET /research/bet/preview"]
  Story --> Detail["GET /research/bet"]
```

### After

```mermaid
flowchart LR
  NW["nflverse_player_weeks"] --> LS["analyzer.loadSignals"]
  LS --> PS["analyzer.PlayerStats<br/>+ EWMA (*PlayerEWMAUsage)"]
  PS --> Usage["lineContextRoleAndUsage"]
  PS --> SVN["lineContextSignalVsNoise<br/>actual vs. expected + CPOE"]
  Usage --> Story["web.buildBetLineStory<br/>(drop healthy injury > 5, max 6)"]
  SVN --> Story
  Story --> Preview["GET /research/bet/preview"]
  Story --> Detail["GET /research/bet"]
```

## Consequences

- **Easier:** Readers checking an L5 prop chart can now tell whether recent production ran hot, ran cold, or tracked volume—and whether QB passing output matches `CPOE`—with zero extra DB queries or paid API credits.
- **Easier:** Both the inline preview and the full bet page share one pure, fail-soft driver helper (`Tone: ""`), keeping framing neutral.
- **Harder:** An expanded inline `<details>` preview can now render up to 6 driver rows on phones when a player also carries an active injury designation.
- **Revisit:** Revisit the `±0.15` relative yardage/reception threshold and `±0.35` absolute TD threshold if real-season props show the copy reading too noisy or too flat.

## Alternatives considered

- **Pick-board or Research explorer badges:** Rejected because row pills imply a hidden edge over the sportsbook line, which the club avoids to keep picking honest.
- **Custom regression projections or feeding EWMA/CPOE into Hit chance, Price tag, or Parlay grade:** Rejected because sportsbooks already price expected volume; the value is explaining *why* a line disagrees with recent box scores rather than claiming to beat closing odds.
- **New DB queries or external data sources:** Rejected because `nflverse_player_weeks` is already loaded in `analyzer.loadSignals` on every research lookup.
- **Keeping the 5-driver cap unchanged:** Rejected because adding **Signal vs. noise** would crowd out matchup rank or weather on outdoor games; dropping healthy `"No designation"` rows above 5 and raising the cap to 6 keeps both active injuries and game-environment rows intact.

## Implementation notes

- **Plan deviation:** The design assumed `analyzer.PlayerStats` already carried `EWMA` populated by `loadSignals`. It only had `Position`, `Games`, and `Usage`, so `EWMA *PlayerEWMAUsage` was added to `PlayerStats` and computed via `BuildPlayerEWMAUsage(ordered)` from the slice already loaded in that loop.
- **Doc sync:** The final review caught that `docs/reference/routes.md` still listed the old 5-driver cap; it was updated to 6 alongside `docs/concepts/slips.md` and `docs/concepts/analyzer.md`.
- **Limits:** Only player markets with a matching `FFOpportunity` expected column emit a row (`PASS_YDS`, `RUSH_YDS`, `REC_YDS`, `RUSH_REC_YDS`, `RECEPTIONS`, `PASS_TDS`, `RUSH_TDS`, `REC_TDS`, `ANYTIME_TD`). Players with fewer than 3 `nflverse` games or zero expected opportunity omit the row silently, and `CPOE` only appends on QB passing markets when non-zero.

## Follow-ups

None.
