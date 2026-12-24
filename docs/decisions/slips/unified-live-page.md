---
id: adr-unified-live-page
title: Unified Live page across all groups and slips
type: decision
summary: Add a single Live page that tracks all of a signed-in user's currently live Co-Op, Single-Player, and Versus slips across every group, backed by one shared SSE stream.
area: slips
touched:
    - internal/db
    - internal/live
    - internal/web
    - web/static
    - web/templates
related:
    - data-refresh
    - groups
    - live-updates
    - routes
    - slips
closed: "2026-12-24"
---

# Unified Live page across all groups and slips

## Context

Every slip today lives inside one active group at a time. When games kick off, someone who belongs to more than one
group—or has multiple slips in the same week across Co-Op parlays, Single-Player tickets, and Versus matches—has to open
the group switcher, jump to each group's week page, and click into each slip separately to sweat their bets.

```mermaid
flowchart LR
  User["Signed-in user"] --> Switch["Group switcher"]
  Switch --> G1["Group A -> Co-Op slip"]
  Switch --> G2["Group A -> Versus slip"]
  Switch --> G3["Group B -> Single-Player / Co-Op slip"]
```

There is no single screen that answers "how are all my active slips doing right now?" without bouncing between groups
and tabs.

## Goals and non-goals

**Goals:**

- Add a dedicated **Live** page reachable from the primary bottom navigation so a signed-in user can sweat every
  currently live slip they belong to across all groups in one place.
- Support all slip modes cleanly:
  - **Co-Op and Single-Player slips:** Show the group badge, slip mode badge when helpful, slip name, combined progress
    bar, live Hit chance and Hit chance chart (when snapshots exist), live game cards (with parlay-aware play timeline
    dots, play impact, and per-leg sparklines), and a one-tap link into the full slip hub.
  - **Versus slips:** Show the group badge, slip name, the live House-anchored leaderboard (ranks, alive/busted status,
    The House anchor, and live Hit chance), and the viewer's own live game cards when they entered—with opponent tickets
    collapsed or one tap away on the full slip hub. Never expose opponent picks before a Versus slip's first kickoff
    reveal.
- Power live updates on the page with a single SSE stream that watches all of the user's active slips and their weeks.
  While games are live and the tab is visible, keep the stream running continuously with free ESPN live ticks—no
  15-minute cutoff or manual Resume taps—accepting Cloud Run uptime during active game watching. Still bound idle cost
  when no games are live (3-minute idle deadline with a 15-minute hard cap and `bye` pause), wind down once all live
  games finish, close on tab hide, reconnect cleanly on server shutdown, and auto-wake within 6 hours of kickoff.
- Provide a clear, useful empty state when no slips are currently live, surfacing upcoming locked Co-Op/Single-Player
  slips and pre-reveal Versus lobbies (respecting hidden opponent picks) with kickoff countdowns, plus quick links to
  open slips or `This week`.
- Keep the layout and primary navigation phone-first and scannable at 375px width even with six bottom-bar destinations
  and three or more live slips running at once.

**Non-goals:**

- Replacing the per-slip hub, picking board, voting, wager modal, sportsbook export, or slip management flows (those
  stay on each slip's own page).
- Tracking live **Pick-Em** picks or rendering settled **Sweat Autopsy** / **Weekly Club Recap** views on the Live page
  (Pick-Em stays on its own tab; settled breakdowns stay on the slip hub, Record Book, and Recap).
- Showing slips from groups the signed-in user does not belong to, exposing pre-kickoff Versus opponent picks, or adding
  cross-group sharing or combining of slips.
- Adding new paid odds or prop fetches or new scheduled jobs from the Live page (live updates remain free ESPN data
  only, and initial page loads reuse the existing on-demand background refresh).
- Removing the active-group concept from `This week`, `Pick-Em`, `Research`, or `Record Book`.

## Decision

Add a cross-group **Live** destination in the bottom navigation backed by a single multi-slip live view (supporting
Co-Op, Single-Player, and Versus slips) and one unified SSE stream that stays connected continuously while games are
live, while still closing idle and hidden tabs.

### Before

```mermaid
flowchart TD
  Nav["Bottom nav<br/>Groups · This week · Pick-Em · Research · Record Book"]
  Nav --> Group["Active group only"]
  Group --> Slip1["Co-Op / Single-Player slip<br/>(own SSE stream)"]
  Group --> Slip2["Versus slip<br/>(own SSE stream)"]
  Group -.->|"switch group"| Slip3["Other group's slip<br/>(own SSE stream)"]
```

### After

```mermaid
flowchart TD
  Nav["Bottom nav<br/>Groups · This week · Live (NEW) · Pick-Em · Research · Record Book"]
  Nav --> LivePage["Live page (NEW)<br/>all live slips across user's groups"]
  LivePage --> MultiSSE["Unified SSE stream (NEW)<br/>subscribes to user's active slips + weeks"]
  MultiSSE --> Hub["In-memory Hub<br/>slip:* and week:* topics"]
  LivePage --> CoopCards["Co-Op / Single-Player cards<br/>group badge + hero chart + game timelines"]
  LivePage --> VersusCards["Versus cards (NEW)<br/>group badge + House leaderboard + viewer's live games"]
  CoopCards -->|"tap slip"| SlipHub["Full slip hub"]
  VersusCards -->|"tap slip"| SlipHub
```

**How it works at a high level:**

- **What counts as live:** The page gathers every active slip across all groups where the user is a member that
  currently has at least one game in progress (or scheduled games remaining after earlier legs on the slip have started
  or settled, including early-busted slips with active games), ordered with live games first and clearly labeled by
  group name and slip mode so tickets from different clubs never blur together. Tapping a slip header opens its full
  slip hub (switching the active group context cleanly).
- **Mode-aware cards with strict privacy:** Co-Op and Single-Player cards reuse the existing live hero (including the
  live Hit chance chart when snapshots exist), segmented progress bar, and live game cards (with parlay-aware timeline
  dots, play impact, and per-leg sparklines). Revealed Versus slips render their compact House-anchored live leaderboard
  above the viewer's own live game cards (or leaderboard-only if the viewer sat out as DNS), keeping opponent tickets
  collapsed or one tap away on the slip hub. Pre-reveal Versus slips appear only in the upcoming section with readiness
  and kickoff countdown—never opponent picks.
- **One SSE stream, continuous while live, bounded when idle:** Rather than opening one `EventSource` per slip card, the
  Live page opens a single SSE stream that subscribes to every relevant slip and week topic on the existing in-memory
  hub. While any tracked week is in its live window and the tab is visible, the stream stays open continuously with
  25-second free ESPN live ticks deduplicated per live week—dropping the 15-minute live cutoff so users never have to
  refresh or tap Resume mid-game. Once no tracked week is live (pre-kickoff or after all games finish), the stream falls
  back to the 3-minute idle deadline with a 15-minute hard cap and `bye` pause, and it always closes on tab hide,
  reconnects cleanly on server shutdown, and auto-wakes within 6 hours of kickoff. Full-page loads participate in the
  existing on-demand background refresh without triggering paid odds ticks.
- **Phone-first density:** Each live card keeps its header compact and scopes live-update flash keys and chart overlay
  state per slip so two parlays sharing an NFL game never collide during in-place partial refreshes. Bottom navigation
  labels stay compact so all six tabs remain scannable at 375px width.

**Why this beats the alternatives:**

- *Versus adding a "Live" filter inside each group's week overview:* Still forces users to switch groups to check every
  active slip and hides live game progress behind another tap per slip.
- *Versus opening multiple SSE connections from one page:* Browsers cap concurrent HTTP/1.1 connections per origin and
  multiple streams multiply keep-alive pings and live-tick work on the single Cloud Run instance.
- *Versus expanding every opponent's game cards on a live Versus slip:* A multi-player Versus match would flood a phone
  screen and bury other live slips; leading with the House-anchored leaderboard plus the viewer's own ticket keeps the
  whole Sunday slate scannable while the full slip hub stays one tap away.
- *Versus folding Pick-Em into the Live page:* Pick-Em tracks up to 16 straight-up games per group with a different
  reveal and scoring model, which would crowd out parlay sweat; keeping Pick-Em on its own tab preserves a focused
  slip-tracking screen.
- *Versus keeping the 15-minute live `bye` cutoff on the Live page:* Forcing a manual refresh or Resume tap every 15
  minutes breaks the point of a dedicated game-day screen; accepting Cloud Run uptime while a visible tab is actively
  watching live games—while still closing hidden tabs and winding down once games end—gives a smooth live experience
  without leaving idle instances running overnight.
- **Complexity (`medium`):** Coordinating cross-group slip lookup, a multi-topic SSE stream with week-level live-tick
  deduplication and live-to-idle wind-down, mode-aware live rendering across Co-Op, Single-Player, and Versus slips, and
  slip-scoped DOM state for live flashes and chart overlays spans storage, live streaming, and web views without
  changing core grading or slip state rules.
- **Risk (`medium`):** Cross-group queries must strictly enforce user membership, pre-reveal Versus slips must never
  leak opponent picks, and the unified SSE stream must reliably wind down when live games end and honor idle, tab-hide,
  and shutdown rules so Cloud Run does not stay billed after games finish; these invariants are directly testable in Go
  unit and handler tests, while multi-slip HTMX refreshes, chart overlay persistence, and six-tab phone-width layout
  rely partially on client-side DOM behavior.

## Overview

A signed-in user can now sweat every active Co-Op, Single-Player, and Versus slip across all their groups from one `/live` page backed by a single continuous SSE stream.

### Before

```mermaid
flowchart TD
  Nav["Bottom nav<br/>Groups · This week · Pick-Em · Research · Record Book"]
  Nav --> Group["Active group only"]
  Group --> Slip1["Co-Op / Single-Player slip<br/>(own SSE stream, 15m live cutoff)"]
  Group --> Slip2["Versus slip<br/>(own SSE stream, 15m live cutoff)"]
  Group -.->|"switch group"| Slip3["Other group's slip<br/>(own SSE stream, 15m live cutoff)"]
```

### After

```mermaid
flowchart TD
  Nav["Bottom nav<br/>Groups · This week · Live · Pick-Em · Research · Record Book"]
  Nav --> LivePage["/live + /live/panel<br/>ActiveSlipsForUser across joined groups"]
  LivePage --> MultiSSE["GET /live/events -> Stream.ServeMany<br/>continuous while live, 3m/15m idle wind-down"]
  MultiSSE --> Hub["In-memory Hub<br/>deduplicated slip:* and week:* topics"]
  LivePage --> CoopCards["Co-Op / Single-Player cards<br/>group badge + hero chart + live games"]
  LivePage --> VersusCards["Revealed Versus cards<br/>House leaderboard + viewer's live games"]
  LivePage --> Upcoming["Upcoming section<br/>locked slips + pre-reveal Versus countdowns"]
  CoopCards -->|"tap slip (switches pc_group)"| SlipHub["Full slip hub"]
  VersusCards -->|"tap slip (switches pc_group)"| SlipHub
```

## Consequences

- **Easier:** Checking every active slip across multiple clubs now takes one tap from the bottom bar instead of switching groups and opening slips one by one.
- **Easier:** Watching live games on `/live` no longer hits a 15-minute `bye` cutoff or forces manual refreshes mid-game; one SSE stream serves all tracked slips and weeks with deduplicated ESPN live ticks.
- **Easier:** Reusing `group_members` filtering inside `Store.ActiveSlipsForUser` keeps `/live`, `/live/panel`, and `/live/events` aligned on one authorization seam.
- **Harder:** A visible `/live` tab keeps the single Cloud Run instance warm for the full duration of live games, so stream wind-down when weeks leave their live window is now critical for cost control.
- **Harder:** The bottom navigation bar now holds six tabs, leaving tighter horizontal room at 375px phone width.
- **Harder:** Multiple live slips sharing an NFL game now share one DOM, so live-update flash keys must stay slip-scoped (`SlipID`-prefixed) to avoid collisions during in-place swaps.
- **Revisit:** Revisit the `/live` continuous-stream cost profile after a full Sunday slate to confirm idle wind-down behaves cleanly in production Cloud Run logs.

## Alternatives considered

- **Adding a "Live" filter inside each group's week overview:** Rejected because users would still have to switch groups to see all active slips and tap into each slip for live game progress.
- **Opening one `EventSource` per slip card:** Rejected because browsers cap concurrent HTTP/1.1 connections per origin and multiple streams multiply pings and live-tick work on the single Cloud Run instance.
- **Expanding every opponent's game cards on a live Versus slip:** Rejected because a multi-player Versus match would flood a phone screen and bury other live slips. Leading with the House-anchored leaderboard plus the viewer's own live games keeps the slate scannable while leaving full opponent tickets one tap away on the slip hub.
- **Folding Pick-Em into the Live page:** Rejected because Pick-Em tracks up to 16 straight-up games per group with a different reveal and scoring model that would crowd out parlay sweat.
- **Keeping the 15-minute live `bye` cutoff on `/live`:** Rejected because forcing a refresh or Resume tap every 15 minutes breaks a dedicated game-day screen. Closing hidden tabs and winding down once all tracked weeks leave their live window bounds idle billing instead.
- **Building Live-only card templates:** Rejected in favor of reusing the existing slip live hero, Hit chance chart, game progress bar, leg progress, and play timeline partials so `/live` stays in sync with the slip hub.

## Implementation notes

- The design prose referenced `w.week_number` on the `weeks` table; the actual column is `week_num`.
- The `live-panel` partial lives in `web/templates/partials.html` rather than `web/templates/live.html` because `Renderer.RenderPartial` parses only `avatar.html`, `media.html`, and the single mapped partial file, and `live-panel` reuses shared live partials there.
- Final review added the paused-state resume control (`data-live-resume`) to the `/live` header so users can reopen the stream after idle wind-down, and changed card ordering so slips with an active `LIVE` game always sort ahead of split-slate slips that only have `FINAL` and `SCHEDULED` games.
- When no `liveTick` callback is configured on `Stream.ServeMany`, continuous live-to-idle wind-down is rechecked on `ping` rather than on a `liveTick` interval.
- Multiple live slips sharing a game prefix `score:`, `clock:`, and `situation:` `data-live-key` attributes with `SlipID` in `live-game-header`.
- Multi-slip HTMX refreshes, chart overlay toggle persistence, and the six-tab bottom bar layout were verified in Go tests only; they have not been manually checked in a 375px phone viewport yet.

## Follow-ups

- Verify `/live` manually at a 375px phone viewport: check six-tab bottom navigation fit and wrapping, multi-slip card density with three or more active slips, Hit chance chart overlay toggles across HTMX swaps, and the paused-state Resume button after idle wind-down.
- Monitor Cloud Run uptime and SSE teardown on a live game day to confirm `/live/events` transitions from continuous live streaming to the 3-minute idle / 15-minute hard-cap `bye` wind-down once the last game ends.
