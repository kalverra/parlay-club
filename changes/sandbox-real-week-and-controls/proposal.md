---
slug: sandbox-real-week-and-controls
status: implementing
created: "2026-12-02"
accepted_by:
    - Adam Hamrick
accepted_at: "2026-12-02T21:58:47Z"
area: infra-and-dev
complexity: medium
risk: medium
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
