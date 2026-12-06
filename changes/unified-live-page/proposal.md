---
slug: unified-live-page
status: designed
created: "2026-12-05"
summary: Add a single Live page that tracks all of a signed-in user's currently live parlays across every group and slip, backed by one shared SSE stream.
accepted_by:
    - Adam Hamrick
accepted_at: "2026-12-05T18:55:57Z"
depends_on:
    - live-timeline-play-impact
area: slips
complexity: medium
risk: medium
---

# Unified Live page across all groups and slips

## Context

Today every slip lives inside one active group at a time. When Sunday games kick off, someone who belongs to more than
one group—or has multiple active slips in the same week, such as a main Sunday parlay, a prime-time slip, and a side
group's ticket—has to open the group switcher, jump to each group's week page, and click into each slip separately to
sweat their bets.

```mermaid
flowchart LR
  User["Signed-in user"] --> Switch["Group switcher"]
  Switch --> G1["Group A -> Slip 1"]
  Switch --> G2["Group A -> Slip 2"]
  Switch --> G3["Group B -> Slip 3"]
```

There is no single screen that answers "how are all my live parlays doing right now?" without bouncing between groups
and tabs.

## Goals and non-goals

**Goals:**

- Add a dedicated **Live** page reachable from the primary navigation so a signed-in user can sweat every currently live
  parlay they belong to across all groups and slips in one place.
- Show each live parlay with its group label, slip name, combined progress bar and live hit chance, live game cards
  (reusing the parlay-aware timeline dots and play impact from `live-timeline-play-impact`), and a one-tap link into the
  full slip hub.
- Power live updates on the page with a single SSE stream that watches all of the user's live slips and their weeks,
  enforcing the same free-tier Cloud Run guardrails as a single slip stream (15-minute live deadline, 3-minute idle
  deadline, `bye` on expiry, close on tab hide, and free ESPN live ticks only).
- Provide a clear, useful empty state when no parlays are currently live (such as surfacing upcoming locked slips with
  kickoff times and links to open slips).
- Keep the layout phone-first and scannable even when someone has three or more live parlays running at once.

**Non-goals:**

- Replacing the per-slip hub, picking board, voting, wager logging, or slip management flows (those stay on each slip's
  own page).
- Showing slips from groups the signed-in user does not belong to, or adding cross-group sharing/combining of slips.
- Adding new paid odds or prop fetches from the Live page (live sync remains free ESPN data only).
- Removing the active-group concept from the week overview, Research, or Record Book tabs.

## Decision

Add a cross-group **Live** destination in the bottom navigation backed by a single multi-slip live view and one unified
SSE stream that reuses the existing live-progress rendering and free-tier stream deadlines.

### Before

```mermaid
flowchart TD
  Nav["Bottom nav<br/>Groups · This week · Research · Record Book"]
  Nav --> Group["Active group only"]
  Group --> Slip1["Slip A<br/>(own SSE stream)"]
  Group -.->|"switch group"| Slip2["Slip B<br/>(own SSE stream)"]
```

### After

```mermaid
flowchart TD
  Nav["Bottom nav<br/>Groups · This week · Live (NEW) · Research · Record Book"]
  Nav --> LivePage["Live page (NEW)<br/>all live slips across user's groups"]
  LivePage --> MultiSSE["Unified SSE stream (NEW)<br/>subscribes to user's live slips + weeks"]
  MultiSSE --> Hub["In-memory Hub<br/>slip:* and week:* topics"]
  LivePage --> Cards["Live parlay cards<br/>group badge + progress + game timelines"]
  Cards -->|"tap slip"| SlipHub["Full slip hub"]
```

**How it works at a high level:**

- **What counts as live:** The page gathers every slip across all groups where the user is a member that currently has
  at least one game in progress (or recently settled legs alongside live games on an active locked/live slip), ordered
  with active live slips first and showing each slip's group name clearly so tickets from different clubs never blur
  together. Tapping a slip header opens its full slip page (switching the active group context cleanly if needed).
- **One SSE stream, same cost guardrails:** Rather than opening one `EventSource` per slip card, the Live page opens a
  single SSE endpoint that subscribes to every relevant `slip:{id}` and `week:{weekID}` topic on the existing in-memory
  hub. It reuses the same live-window check, 25-second free ESPN live tick, 15-minute live deadline, 3-minute idle
  deadline, `bye` pause, and visibility-change disconnect so Cloud Run billing stays bounded.
- **Phone-first density:** Each live parlay renders a compact summary header (group badge, slip name, hit count, live
  hit chance, and segmented bar) with its live game cards and legs immediately scannable, reusing the same live game
  card partial as the slip hub so updates stay consistent in one place.

**Why this beats the alternatives:**

- *Versus adding a "Live" filter inside each group's week overview:* Still forces users to switch groups to check every
  active parlay and hides live game progress behind another tap per slip.
- *Versus opening multiple SSE connections from one page:* Browsers cap concurrent HTTP/1.1 connections per origin and
  multiple streams multiply keep-alive pings and live-tick work on the single Cloud Run instance.
- **Complexity (`medium`):** Coordinating cross-group slip lookup, a multi-topic SSE stream on the existing hub,
  live-tick deduplication across weeks, and a shared live-parlay partial spans storage, live streaming, and web routing
  without changing core grading or slip state rules.
- **Risk (`medium`):** Cross-group queries must strictly enforce user membership so no slip leaks across groups, and the
  unified SSE stream must honor all idle, live-window, and shutdown deadlines to avoid keeping Cloud Run billed; both
  are directly testable in Go unit and handler tests, while multi-slip HTMX refresh and reconnect behavior rely
  partially on client-side DOM handling.
