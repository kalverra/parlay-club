---
slug: seamless-live-updates
status: implementing
created: "2026-11-28"
accepted_by:
    - Adam Hamrick
accepted_at: "2026-11-28T17:14:50Z"
area: odds-and-refresh
complexity: medium
risk: medium
---

# Seamless live score, stat, and pre-game odds updates

## Context

Slip pages already open an SSE stream that refreshes live ESPN scores and box-score stats every 20–25 seconds and pushes
shared board updates without a full reload. In practice, three gaps still force manual refreshes on game day:

1. **Silent 3-minute freeze during live games.** The server grants a 15-minute live SSE window, but the browser closes
   the stream after 3 minutes with no tap or scroll and shows no sign that updates stopped. Anyone watching games on TV
   with their phone propped up stops seeing score and stat changes after 3 minutes.
2. **Jarring mode flips and missed kickoffs.** Switching into or out of the live view triggers a full browser reload,
   and a locked slip opened more than 30 minutes before kickoff never starts live updates on its own when the first game
   begins.
3. **Stale pre-game odds on an open pick board.** Pre-game lines and props only refresh when someone navigates to a game
   or taps "Refresh odds." Friends sitting on an open pick board before kickoff do not see line moves arrive
   automatically.

```mermaid
flowchart LR
  Viewer["Phone on coffee table"] -->|"EventSource"| Stream["Live SSE Stream (15m server deadline)"]
  Viewer -. "kills stream silently after 3m idle" .-> Frozen["Frozen scores & stats (no indicator)"]
  Stream -->|"25s tick (free ESPN only)"| ESPN["ESPN Scoreboard & Box Scores"]
  PickBoard["Open Pick Board"] -. "no periodic pre-game odds tick" .-> StaleOdds["Stale lines until manual tap"]
```

## Goals and non-goals

**Goals:**

- Keep live scores, game clocks, box-score stats, and auto-grading updating hands-free while a viewer actively watches a
  visible live slip, without silently freezing after 3 minutes.
- Show a clear live connection state (Live vs. Paused, with one-tap resume) whenever the stream pauses on an idle or
  server deadline, while still closing immediately when the tab is hidden so Cloud Run scales to zero.
- Transition a locked slip into live updates automatically at kickoff without requiring a manual reload, and avoid
  disruptive full-page reloads where a partial swap works.
- Auto-refresh pre-game game lines (and optionally the currently viewed game's props) on active `OPEN` pick-board
  streams while staying strictly inside existing staleness windows, credit floors, and the 1,000-credit monthly Parlay
  API free tier.
- Flash a brief (0.5–1s) fade-out highlight on odds or prices that changed after a live swap so in-place updates are
  noticeable rather than jarring.

**Non-goals:**

- Polling or displaying live in-game sportsbook odds from paid providers (Parlay API or The Odds API); legs lock at
  kickoff and in-game polling would exhaust monthly credits in a single Sunday.
- Running an always-on background cron or global poller when nobody has a page open.
- Holding SSE streams open on background/hidden tabs or on glance pages like the group home screen.
- Expanding live box-score polling to games that have no legs on the slip.

## Decision

Keep live score and stat streams alive for hands-free viewing with an explicit pause/resume indicator and automatic
kickoff transition, and add a staleness- and credit-floor-gated pre-game odds tick for active open pick boards.

### Before

```mermaid
flowchart LR
  LiveTab["Visible Live Slip"] -->|"3m client idle kills stream silently"| Paused["Frozen UI (no status pill)"]
  EarlyTab["Locked Slip (>30m before kickoff)"] -. "never starts live tick" .-> Reload["Manual reload needed"]
  Stream["SSE Stream"] -->|"25s live tick"| FreeESPN["Free ESPN Only"]
  PickTab["Open Pick Board"] -. "manual tap or navigation only" .-> PaidOdds["Parlay API Lines & Props"]
```

### After

```mermaid
flowchart LR
  LiveTab["Visible Live Slip"] -->|"live-aware idle window + status pill [CHANGED]"| Stream["SSE Stream"]
  Stream -->|"on pause/bye"| Pill["Paused pill with 1-tap resume [NEW]"]
  EarlyTab["Locked Slip (pre-kickoff)"] -->|"kickoff wake-up [NEW]"| Stream
  Stream -->|"25s live tick (free ESPN)"| FreeESPN["ESPN Scores, Box Scores & Auto-Grade"]
  Stream -->|"staleness- & floor-gated pre-game tick [NEW]"| PaidOdds["Parlay API Pre-Game Lines (OPEN pick board only)"]
  FreeESPN -->|"SSE signal"| Swap["HTMX Partial Swap + brief change highlight [CHANGED]"]
  PaidOdds -->|"SSE signal"| Swap
```

Extending the visible-tab idle policy during live games and adding a clear pause/resume indicator beats removing stream
deadlines altogether because Cloud Run still scales to zero as soon as tabs hide or hit the cap, while viewers never
wonder whether scores are live or frozen.

Attaching a staleness-gated pre-game odds tick to active `OPEN` pick-board streams beats both manual-only refreshes
(which leave groups staring at stale lines on Sunday morning) and a scheduled background poller (which spends credits
and keeps the instance warm when nobody is picking). Reusing the existing 15-minute lines staleness window and Parlay
API credit floors caps worst-case spend at 3 credits per 15 minutes only while someone is actively on the pick board,
with zero The Odds API calls.

This change has `medium` complexity because it coordinates across multiple seams—SSE stream lifecycle, client idle and
visibility state, live-mode kickoff transitions, and staleness-gated pre-game odds refreshes—requiring consistent
contracts across server and browser without altering core storage or auth.

Its `risk` is `medium` because changes to SSE stream lifetimes and metered pre-game odds ticks carry a moderate blast
radius around Cloud Run idle billing and Parlay API credit burn if gating or cleanup drifts, and browser-side
EventSource and HTMX swap interactions are only partially exercised by automated unit tests.
