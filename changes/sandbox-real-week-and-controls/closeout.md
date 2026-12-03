# Close-out

## Overview

```mermaid
flowchart LR
  DEV["Developer (any signed-in screen)"] -->|"header drawer or /dev/sandbox"| CTRL["Sandbox controller (SUNDAY_SANDBOX=1)"]
  CTRL -->|"DeriveScoreboard (in-memory stages)"| REAL["Real Week 9 captures (15 games, 5 with props/logs)"]
  REAL -->|"uncaptured long tail"| FB["Labeled empty fallbacks"]
  CTRL -->|"SeedHistory (Weeks 5-8 + pre-kickoff archives)"| REPLAY["Real internal/replay & Record Book"]
  PROD["Non-sandbox builds"] -. "Page.Sandbox = nil, /dev/sandbox/* 404" .-> PROD
```

## Consequences

- `Easier:` Testing UI screens against real provider shapes (multi-window kickoffs, varied prop markets, missing lines, real Open-Meteo weather) offline without spending API credits.
- `Easier:` Exercising Record Book rankings, qualification thresholds, earned tags, Dollar P/L, and `Process vs. Outcome` stamps locally through the real `internal/replay` and `internal/record` pipeline.
- `Easier:` Switching stages (`morning`, `early-loss`, `all-clear`, `sunday-complete`) and personas (`Ada`, `Ben`, `Cleo`, `Dex`) in place from any signed-in screen via the collapsible drawer.
- `Harder:` Moving the sandbox to a different NFL week requires capturing a matching set of pre-kickoff odds, weather, rosters, summaries, game logs, and nflverse CSVs, and aligning seeded legs and `AllClearTime()` with that week's real outcomes and kickoff windows.
- `Revisit:` Capturing prop boards and player game logs beyond the 5-game subset if future analyzer or research work needs broader league coverage.

## Alternatives considered

- **Hand-edited stage scoreboards vs. in-memory derivation:** Maintaining separate edited JSON files for `morning`, `early-loss`, and `all-clear` added ~1.8 MB of brittle fixtures; `DeriveScoreboard` derives all intermediate stages from one unedited final capture using `UseNumber()`.
- **Continuous clock simulator vs. discrete stages:** Arbitrary clock scrubbing was rejected as unnecessary complexity; four discrete stages cover pre-kickoff, live early window, Sunday complete, and full week complete.
- **Mocking Record Book grades vs. seeding pre-kickoff archives:** Writing fake `Parlay grade` or `Process vs. Outcome` values via a sandbox-only bypass would mask regressions in `internal/replay` and `internal/record`; seeding `api_responses` rows with `FetchedAt < kickoff` exercises the production replay path unchanged.
- **Persistent footer bar vs. collapsible header drawer:** A persistent bar would crowd mobile navigation and the pick tray at 375px; a compact header trigger opening a `<dialog>` bottom sheet keeps phone layouts clean.

## Implementation notes

- All three phases shipped without deviations from the design.
- `DeriveScoreboard` classifies `early-loss` and `all-clear` events relative to the stage `clock` (`kickoff.After(clock)` stays scheduled; in `early-loss`, `clock.Sub(kickoff) < 4h` runs at Q3), so `AllClearTime()` must stay between Sunday Night Football and Monday Night Football kickoffs.
- Fixture coverage is intentionally bounded: 5 of the 15 Week 9 games carry captured prop boards, team rosters, summaries, and 16 player game logs, while the remaining 10 games and long-tail players hit labeled `X-Sandbox-Replay: empty` fallbacks.
- Automated tests verify every stage transition, Record Book replay calculation, persona switch, and non-sandbox guard, but visual fit of the header trigger and bottom sheet at 375px relies on manual inspection.

## Follow-ups

- Verify `#sandbox-drawer-trigger` and `#sandbox-drawer-dialog` visually at 375px phone width across `/`, `/record`, `/research`, and `/slips/{id}` using `mise run sandbox`.
