# Close-out

## Overview

```mermaid
flowchart LR
  ESPN["ESPN /summary"] -->|"drives + boxscore"| BOX["BoxScore (Stats + Plays)"]
  BOX -->|"cached in games.boxscore_json"| PROG["progress (Segments + NotablePlays)"]
  SLIP["Locked or early-bust GRADED<br/>with active games"] --> LIVE["web LiveMode (Before/Now,<br/>segmented bars, Q1-Q4 + OT)"]
  GRADED["GRADED (all games final)"] --> COND["Condensed header +<br/>segmented bar"]
  PROG --> LIVE
  PROG --> COND
```

## Consequences

- `Easier:` Tracking early-busted parlays while other legs are still live, reading leg and prop milestones via segmented bars, and keeping `#slip-panel` and `slip-share-view` aligned through shared template partials.
- `Harder:` Maintaining deterministic play matching against ESPN play-text phrasing, which requires clause scoping (passer vs. receiver) and team disambiguation to avoid false matches.
- `Revisit:` Games whose `games.boxscore_json` was cached before `BoxScore.Plays` was added show no play markers or play feed until the next summary refresh.

## Alternatives considered

- **Separate play-by-play endpoint or SQLite migration:** Rejected in favor of decoding `drives.previous` and `drives.current` inside the existing ESPN `/summary` call and `games.boxscore_json` cache, avoiding extra API calls and schema changes.
- **Keeping `StepLive` active in `slips.NextStep` on early bust:** Rejected in favor of keeping `liveMode` active in the web layer, which preserves `StepDone` grading and home-page spotlight behavior without changing slip-state invariants.
- **Uniform 10-yard segments for `PASS_YDS`:** Rejected because 300+ yard passing lines would create 30+ slivers at 375px phone width; 25-yard chunks (50 yards at `line >= 250`) keep segments readable.

## Implementation notes

- `NotablePlaysForLegs` scopes passing-play text to the passer or receiver clause and disambiguates by team abbreviation (falling back to `box.Players` when `leg.Team` is empty) to prevent QB passing TDs from matching `ANYTIME_TD` and to avoid cross-team last-name collisions.
- `LiveGameGroup.NotablePlays` orders plays most recent first so templates render the top 3 inline and overflow inside `<details>`, while positioning timeline dots across all matched plays using `GamePct`.
- Automated tests cover ESPN play parsing, segment math, play matching, view-model assembly, and rendered HTML; live browser inspection at 375px phone width was not part of the automated gate.

## Follow-ups

- Visually inspect quartered game bars, notable-play marker spacing, and high-segment prop bars at 375px phone width in `mise run sandbox`.
