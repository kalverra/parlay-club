---
id: adr-sandbox-real-week-and-controls
title: Real completed-week sandbox data and admin controls
type: decision
summary: Replace the hand-edited Week 9 sandbox fixtures with real completed-week captures, seed multi-week replayable Record Book history, and expose a collapsible in-app sandbox control drawer on every screen in sandbox mode.
area: infra-and-dev
touched:
    - cmd/server
    - internal/groups
    - internal/ingest/espn/testdata
    - internal/ingest/odds/testdata
    - internal/ingest/weather/testdata
    - internal/sandbox
    - internal/web
    - web/static
    - web/templates
related:
    - local-dev
    - routes
    - sandbox-replay
closed: "2026-12-03"
---

# Real completed-week sandbox data and admin controls

## Context

The local Sunday sandbox replays a mostly synthetic Week 9 slate: 43 of its 100 fixtures are hand-derived rather than
captured. Only 1 of 14 games has a prop board (itself hand-built), team rosters, an injury summary, and 4 player game
logs; the other 13 games hit empty fallbacks. All three post-morning scoreboards (`early-loss`, `all-clear`,
`sunday-complete`) are hand-edited rather than grounded in a real week's results.

The sandbox also seeds zero prior completed weeks. As a result, Record Book leaderboards, member qualification
thresholds, earned tags, and Process vs. Outcome stamps have nothing realistic to render locally. Finally, switching
between before-game, during-game, and after-game stages or changing personas requires leaving the current screen and
navigating to the standalone sandbox controls page by hand.

```mermaid
flowchart LR
  DEV["Developer"] -->|"manual nav"| PAGE["Standalone sandbox page"]
  PAGE --> CTRL["Sandbox controller"]
  CTRL --> FEAT["1 of 14 games (derived props, 4 logs)"]
  CTRL --> FALLBACK["13 other games (empty fallbacks)"]
  CTRL --> STAGES["4 Week 9 stages (hand-edited scoreboards)"]
  CTRL --> HISTORY["0 prior weeks (empty Record Book)"]
```

## Goals and non-goals

Goals:

- Replace the hand-built Week 9 dataset with real captured data from a recent completed NFL week (final scoreboard,
  rosters, injury summaries, player game logs, nflverse stats, plus real pre-kickoff game lines, props, and weather
  across multiple games) so local UI work matches real provider shapes and edge cases.
- Keep pre-kickoff, in-progress, and final time-period stages coherent without hand-editing JSON—using archived live
  captures where available and deterministic derivation from the real final scoreboard where historical APIs only serve
  final state.
- Seed multiple prior completed weeks with settled slips, pre-kickoff odds snapshots, votes, and wagers so Record Book
  rankings, qualification thresholds, earned tags, and Process vs. Outcome badges all render through the real replay
  path.
- Add a collapsible, phone-first sandbox admin control bar or drawer available from any screen in sandbox mode to switch
  time-period stages, personas (shared members and outsider), and quick actions (reset, reminders) without leaving the
  current page.

Non-goals:

- Calling live paid odds APIs during sandbox startup or use; the replay transport remains strictly offline and
  fail-closed.
- Mounting, rendering, or seeding any sandbox controls or data outside sandbox mode.
- Building a live game simulator or arbitrary clock-scrubbing engine; discrete time-period stages are enough.
- Committing every NFL player's game log across the entire league; keep fixture coverage realistic while keeping repo
  size bounded with labeled empty fallbacks for the uncaptured long tail.

## Decision

Replace the hand-edited Week 9 sandbox fixtures with real completed-week captures, seed multi-week replayable Record
Book history, and expose a collapsible in-app sandbox control drawer on every screen in sandbox mode.

Before:

```mermaid
flowchart LR
  DEV["Developer"] -->|"manual nav"| PAGE["Standalone sandbox page"]
  PAGE --> CTRL["Sandbox controller"]
  CTRL --> W9["Week 9: 1 derived game + 13 empty fallbacks"]
  CTRL -. "none" .-> RB["Record Book history"]
```

After:

```mermaid
flowchart LR
  DEV["Developer"] -->|"in-app drawer (new) or sandbox page"| CTRL["Sandbox controller"]
  CTRL -->|"before / during / after stages"| REAL["Real completed-week captures + deterministic stages (new)"]
  CTRL -->|"seeded slips + archived pre-kickoff odds"| HIST["Multi-week Record Book history (new)"]
  REAL -->|"uncaptured long tail"| FB["Labeled empty fallbacks"]
```

Using real completed-week captures beats hand-edited JSON because provider quirks—varied prop markets, missing lines,
unmatched player names, multi-window kickoffs, and real stats—surface automatically during local UI work. Where a
completed week's public APIs only return final state, deriving pre-kickoff and mid-game scoreboard snapshots
deterministically from the real capture (rather than hand-editing files or building a continuous clock simulator) keeps
the fail-closed replay transport reproducible and cheap to refresh.

Seeding several prior completed weeks with archived pre-kickoff odds snapshots beats a single prior week or faking
grades directly: it gives every member enough decided legs, votes, and wagers to cross Record Book qualification and tag
thresholds while exercising the real pre-kickoff replay path for Process vs. Outcome badges. Keeping the in-app admin
controls behind a compact, collapsible trigger respects phone-width layouts, reuses the existing real session and stage
transitions, and stays completely absent outside sandbox mode.

`complexity` is `medium` because the change coordinates fixture provenance, deterministic stage snapshots, replay-ready
multi-week history, and shared-chrome UI controls across several seams without altering production request paths. `risk`
is `medium` because fixture drift or incomplete replay snapshots can break sandbox boot or Record Book grades, and
phone-width drawer layout is only partially covered by automated Go tests even though the offline test suite verifies
every stage, persona switch, and production guard.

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

- `Easier:` Testing UI screens against real provider shapes (multi-window kickoffs, varied prop markets, missing lines,
  real Open-Meteo weather) offline without spending API credits.
- `Easier:` Exercising Record Book rankings, qualification thresholds, earned tags, Dollar P/L, and
  `Process vs. Outcome` stamps locally through the real `internal/replay` and `internal/record` pipeline.
- `Easier:` Switching stages (`morning`, `early-loss`, `all-clear`, `sunday-complete`) and personas (`Ada`, `Ben`,
  `Cleo`, `Dex`) in place from any signed-in screen via the collapsible drawer.
- `Harder:` Moving the sandbox to a different NFL week requires capturing a matching set of pre-kickoff odds, weather,
  rosters, summaries, game logs, and nflverse CSVs, and aligning seeded legs and `AllClearTime()` with that week's real
  outcomes and kickoff windows.
- `Revisit:` Capturing prop boards and player game logs beyond the 5-game subset if future analyzer or research work
  needs broader league coverage.

## Alternatives considered

- **Hand-edited stage scoreboards vs. in-memory derivation:** Maintaining separate edited JSON files for `morning`,
  `early-loss`, and `all-clear` added ~1.8 MB of brittle fixtures; `DeriveScoreboard` derives all intermediate stages
  from one unedited final capture using `UseNumber()`.
- **Continuous clock simulator vs. discrete stages:** Arbitrary clock scrubbing was rejected as unnecessary complexity;
  four discrete stages cover pre-kickoff, live early window, Sunday complete, and full week complete.
- **Mocking Record Book grades vs. seeding pre-kickoff archives:** Writing fake `Parlay grade` or `Process vs. Outcome`
  values via a sandbox-only bypass would mask regressions in `internal/replay` and `internal/record`; seeding
  `api_responses` rows with `FetchedAt < kickoff` exercises the production replay path unchanged.
- **Persistent footer bar vs. collapsible header drawer:** A persistent bar would crowd mobile navigation and the pick
  tray at 375px; a compact header trigger opening a `<dialog>` bottom sheet keeps phone layouts clean.

## Implementation notes

- All three phases shipped without deviations from the design.
- `DeriveScoreboard` classifies `early-loss` and `all-clear` events relative to the stage `clock`
  (`kickoff.After(clock)` stays scheduled; in `early-loss`, `clock.Sub(kickoff) < 4h` runs at Q3), so `AllClearTime()`
  must stay between Sunday Night Football and Monday Night Football kickoffs.
- Fixture coverage is intentionally bounded: 5 of the 15 Week 9 games carry captured prop boards, team rosters,
  summaries, and 16 player game logs, while the remaining 10 games and long-tail players hit labeled
  `X-Sandbox-Replay: empty` fallbacks.
- Automated tests verify every stage transition, Record Book replay calculation, persona switch, and non-sandbox guard,
  but visual fit of the header trigger and bottom sheet at 375px relies on manual inspection.

## Follow-ups

- Verify `#sandbox-drawer-trigger` and `#sandbox-drawer-dialog` visually at 375px phone width across `/`, `/record`,
  `/research`, and `/slips/{id}` using `mise run sandbox`.
