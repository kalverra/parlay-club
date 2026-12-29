# Close-out

## Overview

### Before

```mermaid
flowchart TD
  LIVE["/live page"] --> ALL["All slips expanded in full<br/>(busted slips block alive slips)"]
  ALL --> LEG["Live leg row<br/>(portrait + name, no jersey #, no research)"]
  ROSTER["ESPN roster sync<br/>(ignores jersey field)"] -.-> LEG
  BET["Bet research route<br/>(rejects kicked-off games)"] -.-> LEG
```

### After

```mermaid
flowchart TD
  LIVE["/live page<br/>(summary strip + Alive only filter + liveness sort)"]
  ALIVE["Alive slips (expanded; Versus sorted by viewer hit prob)<br/>(WON legs dimmed)"]
  BUST["Busted / settled slips<br/>(auto-collapsed with summary header)"]
  LIVE --> ALIVE
  LIVE --> BUST
  ALIVE --> LEG["Live leg row<br/>(portrait/fallback + #NN jersey + Research ▾ toggle)"]
  ROSTER["ESPN roster sync<br/>(stores normalized jersey #)"] --> LEG
  LEG -->|"lazy HTMX"| PREV["Live-safe leg research preview<br/>(resolveVisibleLeg + cached logs/team context)"]
  STATE["app.js swap persistence<br/>(manual overrides, filter, open research)"] -.-> LIVE
```

## Consequences

- **Easier:** Following active slips on a phone takes less scrolling because busted and settled slips auto-collapse below alive slips with a compact tally header, and `WON` legs dim so pending legs stand out.
- **Easier:** Spotting players on TV and checking slow starts happens directly on live leg rows via `#NN` jersey badges and the lazy `"Research ▾"` preview, with zero extra external API calls.
- **Easier:** Reusing `resolveVisibleLeg` for the preview route keeps group membership and pre-reveal Versus privacy checks on the existing seam and satisfies the Versus AST call guard.
- **Easier:** Exposing `VersusStandingView.LiveHitProb` keeps a viewer's live Versus ticket accurately ranked even after a rival busts.
- **Harder:** Nested `<details>` disclosures inside `#live-panel` require distinct Tailwind named groups (`group/live-slip` and `group/leg-research`) so an open slip card does not rotate closed leg chevrons.
- **Harder:** `#live-panel` SSE/HTMX refreshes rely on client-side state restoration (`app.js` overrides, `sessionStorage` filter state, and open leg research tracking) to avoid resetting the viewer's screen on every tick.
- **Revisit:** Re-opening a previously expanded leg research `<details>` after a `#live-panel` swap fires `toggle` and re-triggers the lazy fetch; if swap frequency becomes noticeable, cache or deduplicate the preview request.

## Alternatives considered

- **Separate "Busted slips" archive tab:** Rejected because players still glance at busted slips to check individual leg outcomes and Record Book progress. Auto-collapsing them at the bottom keeps them one tap away without burying active slips.
- **Reusing the pre-kickoff bet research route:** Rejected because pre-kickoff odds rows intentionally close at kickoff, while live legs already store their locked market and line.
- **Calling raw leg store methods directly in the preview handler:** Rejected during implementation in favor of reusing `resolveVisibleLeg`, which enforces Versus visibility rules and passes the AST call guard.

## Implementation notes

- Existing `roster_players` rows default to an empty `jersey` until the next ESPN roster sync populates them. The UI omits `#NN` cleanly when empty.
- The original plan did not call out non-share Versus board live/fallback leg rows for `"Research ▾"`; final review added the disclosure there so every live leg across `/live`, single-slip live views, and non-share Versus boards has inline stats.
- The original plan did not separate viewer hit probability from combined member probability on Versus slips; final review exposed `VersusStandingView.LiveHitProb` so Versus sorting reflects the viewer's own live ticket.
- Distinct Tailwind named groups (`group/live-slip` and `group/leg-research`) and a CSS rebuild were required to stop ancestor-state bleed between collapsible slip cards and nested leg research disclosures.
- Adding the live-safe preview required registering `live-leg-research` in the engagement allowlist, `research-leg-preview` in the partial registry, and `/research/legs/{id}/preview` in the non-screen and non-page GET route lists.

## Follow-ups

- Add an explicit roster refresh note or backfill command if operators want `#NN` jersey numbers populated on existing databases before the next scheduled ESPN roster sync.
- Deduplicate or cache the preview request when `restoreLivePanelState` re-opens a leg research `<details>` after a `#live-panel` SSE swap.
