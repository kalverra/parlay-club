---
id: adr-seamless-live-updates
title: Seamless live score, stat, and pre-game odds updates
type: decision
summary: Keep live score and stat streams alive for hands-free viewing with an explicit pause/resume indicator and automatic kickoff transition, and add a staleness- and credit-floor-gated pre-game odds tick for active open pick boards.
area: odds-and-refresh
touched:
    - cmd/server
    - internal/live
    - internal/web
    - web/static
    - web/tailwind
    - web/templates
related:
    - data-refresh
    - live-updates
    - routes
    - slips
closed: "2026-11-28"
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

## Overview

```mermaid
flowchart LR
  Page["Slip page or pick board (one EventSource)"] -->|"GET /slips/{id}/events"| Stream["live.Stream"]
  Stream -->|"first frame"| Handshake["live-state {live, deadlineSec}"]
  Stream -->|"?mode=pick, OPEN slips only"| Lines["60s KickPickLines tick (15m staleness, 50-credit floor)"]
  Stream -->|"25s in the live window"| ESPN["KickLive (free ESPN only)"]
  Lines --> Signal["slip-updated / board-updated"]
  ESPN --> Signal
  Signal --> Swap["HTMX partial swap"]
  Swap --> Flash["data-live-key diff -> 850ms flash"]
  Handshake --> Idle["Live-aware idle policy: no 3m freeze while live; status pill + resume"]
  Locked["Locked slip before kickoff"] -->|"data-next-kickoff within 6h"| Wake
  Wake["Kickoff wake-up: reconnect at kickoff + 2s"] --> Stream
  Swap -->|"data-live-mode flips"| Shell["In-place #slip-shell swap, stream stays open"]
```

## Consequences

- Easier: a visible live slip now stays connected hands-free until the server's 15-minute cap, and the header says
  whether it is live, reconnecting, or paused instead of freezing silently.
- Easier: an open pick board refreshes game lines on its own while someone is looking, bounded by the existing 15-minute
  staleness window and the 50-credit floor. Worst case is 3 Parlay credits per 15 minutes, and The Odds API is never
  called.
- Easier: a slip opened more than 30 minutes before kickoff reconnects itself at kickoff, and live-mode flips swap the
  shell in place rather than reloading the page, so the stream and its tick cadence survive the transition.
- Easier: changed odds, scores, and stats flash briefly, so an in-place update is noticeable without being jarring.
- Easier: every decision to spend pre-game credits passes one gate: `OPEN` plus `mode=pick` in the events handler. The
  tick itself is registered once in `cmd/server` and omitted in sandbox.
- Harder: two clocks now govern a stream, the server's live/idle window and the client's live-aware idle policy. If they
  disagree, a live page freezes or a dead stream stays billed.
- Harder: the pre-game tick rides on a user-held stream, so every new stream entry point has to decide deliberately
  whether it may spend odds credits.
- Harder: the slip body is now replaceable DOM. New interactive controls inside `#slip-shell` must delegate events or
  re-bind after a swap, and the leg sheet had to move outside the shell.
- Harder: change flashes depend on stable keys and a swap target with an `id`. A key that encodes the changing value, or
  an id-less target, loses the flash without an error.
- Revisit: the flash and pill were checked by template and static assertions, not by eye. Phone-width feel across the
  three themes is still unconfirmed.
- Revisit: a live-to-not-live transition (grading) swaps the shell but leaves `data-live-url` and the client's `liveURL`
  set, so the page keeps one obsolete stream URL until the next full load.
- Revisit: `docs/concepts/data-refresh.md` sits exactly at its 360-line budget.

## Alternatives considered

- Keep streams open without deadlines. Rejected because Cloud Run could no longer scale to zero and every open stream
  bills the instance. The 15-minute live cap plus immediate close on hidden tabs and `pagehide` keeps live viewing
  hands-free without that cost.
- Run a scheduled background poller for pre-game odds. Rejected because it spends credits and keeps an instance warm
  with nobody picking. Binding the tick to an active `OPEN` pick-board stream spends only while someone is watching.
- Refresh the selected game's props on the periodic tick. Rejected in favor of game lines only. Per-game props would tie
  the stream URL to the selected game, forcing a reconnect on every game switch, and would press on the 150-credit props
  floor. Props stay on demand through game selection and "Refresh odds."
- Let the client infer whether it got the live or idle deadline. Rejected in favor of the server's `live-state` frame,
  so the browser never guesses and the two policies stay in step.
- Reload the page when `data-live-mode` flips. Rejected because it flashes the page and drops the stream. Swapping
  `#slip-shell` in place keeps the EventSource, the pre-game tick, and the live tick connected.
- Flash every value after a swap, or diff by DOM position. Rejected because it flashes on navigation and game switches.
  Snapshotting stable `data-live-key` values inside the swap target flashes only values that actually changed.

## Implementation notes

- The design's example key included a book segment, but `PickRowView` has no book field. Keys use row identity
  (`game:market:team:player:side`) plus a `:price` or `:line` suffix, and the shared over/under line keys its group.
- The design named one `score:{gameID}` key. Score and clock are separate elements, so each carries its own key.
- Review found the row key copied at every template call site. It now comes from one `pickRowKey` helper in `render.go`,
  which covers both `PickRowView` and `LegHighlightView`. A key change should stay in that helper.
- The design did not place the leg sheet. It lives outside `#slip-shell` so a shell swap cannot orphan its dialog or
  close listener; the tag dialog looks up its elements on each call and closes from a delegated click.
- `slipPageData` crossed the cyclomatic limit, so the locked/live gate that decides `data-next-kickoff` lives in
  `lockedNextKickoff` rather than inline.
- The live pill dropped its `uppercase` class so `Reconnecting…` keeps ordinary casing.
- `liveServerLive` is not reset when a stream closes. It stays true until the next handshake, which briefly suppresses
  the idle timer and keeps a live reconnect from arming a stale 3-minute window.
- Matching a swap to its snapshot uses the target's `id`. A target without an id gets no flash rather than a guess, so
  future dynamic cells should keep an id.
- Under `prefers-reduced-motion` the animation never fires, so `.live-flash` removal falls back to a 1-second timer.
- `liveSwapRoot()` reads `htmx:afterSwap`'s `detail.elt` because `detail.target` is the detached old node for
  `outerHTML` swaps, which is what the pick board and slip panel use.
- The pre-game integration test pins the refresh clock, so it proves the staleness short-circuit but not a 15-minute
  expiry crossing. `internal/refresh` covers that cadence.
- The docs split is a judgment worth keeping: `live-updates.md` is the single narrative source for stream and client
  behavior, and routes, data refresh, and slips link to it. `data-refresh.md` is at its line budget, so the next
  addition there needs a trim.

## Follow-ups

- Run a manual phone-width pass at 375px on a real slip and pick board across Paper & Turf, RedZone, and 90s Almanac.
  Check that the live pill and resume button do not wrap, and that the 850ms flash feels right on odds, scores, and
  stats.
- Clear the live state on a live-to-not-live shell swap: remove `data-live-url` from the section and reset the client's
  `liveURL` so a graded slip stops carrying an obsolete stream URL until the next full load.
- Reset `liveServerLive` in `closeLive()` so a reopen never starts from a stale live flag.
- Trim `docs/concepts/data-refresh.md` below its 360-line budget before adding more to it.
- Consider deriving the kickoff wake-up from a server-sent remaining-seconds value instead of an ISO timestamp, so a
  badly wrong device clock cannot miss the wake-up.
