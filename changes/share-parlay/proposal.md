---
slug: share-parlay
status: implementing
created: "2026-12-02"
accepted_by:
    - adam
accepted_at: "2026-12-02T14:31:54Z"
area: slips
complexity: medium
risk: medium
---

# Share parlay link and screenshot

## Context

Today, every slip page sits behind Google sign-in and group membership checks. When a member copies the slip URL and
sends it to a friend outside the group, that outsider hits the login screen (or a 404 if they are signed in to a
different group).

To show off a Sunday parlay in a text thread or Discord, members have to take manual phone screenshots or copy plain
export text. Manual screenshots clip long parlays and leak private controls like personal wager inputs, edit buttons,
and nudge prompts, while plain export text strips away the Parlay grade, price tags, and live progress.

```mermaid
flowchart LR
  MEMBER[Group member] -->|"opens"| HUB["Slip Hub (auth + group check)"]
  MEMBER -->|"manual screenshot / export text"| CHAT["Outside chat"]
  OUTSIDER[Outsider] -->|"opens slip URL"| LOGIN["Login wall / 404"]
```

## Goals and non-goals

**Goals:**

- Add a **Share** button on the slip hub so any member can share a group's parlay in one tap.
- Provide an unguessable **perma-link** that opens a clean, read-only view of the parlay (legs, odds, Parlay grade,
  construction review, and live or settled status) without signing in.
- Provide a **screenshot** option that captures a clean share card of the whole parlay (without private controls or
  personal wagers) and hands the image and/or link to the native share sheet, with download and copy fallbacks.
- Preserve group privacy and free-tier limits: omit personal wagers and edit actions, never trigger metered odds
  refreshes from public views, and keep public views free of open SSE streams.

**Non-goals:**

- Letting outsiders join the group, vote, edit picks, or place bets from the shared page (group invites stay separate).
- Server-side headless browser rendering or external object storage for share images.
- Live SSE streaming or push notifications on the public view (outsiders can reload for updated scores).
- Sharing other group pages such as the Record Book, Pick Board, or Research explorer.

## Decision

Add a **Share** button to the slip hub that gives members an unguessable public perma-link and a client-captured parlay
card screenshot, backed by a read-only public slip route.

**Before:**

```mermaid
flowchart LR
  MEMBER[Group member] --> HUB["Slip Hub (auth + group)"]
  HUB --> EXPORT["Sportsbook export / Nudge"]
  OUTSIDER[Outsider] -->|"slip URL"| BLOCKED["Blocked at login"]
```

**After:**

```mermaid
flowchart LR
  MEMBER[Group member] --> HUB["Slip Hub (auth + group)"]
  HUB -->|"new"| SHARE["Share sheet (link and/or card image)"]
  SHARE -->|"capability URL"| PUBLIC["Public Slip View (new, read-only, no auth)"]
  PUBLIC -->|"reads cached state"| DB[("SQLite (no SSE, no metered sync)")]
  OUTSIDER[Outsider] -->|"opens perma-link or views image"| PUBLIC
```

**Why this beats alternatives:**

- **Per-slip capability token vs. public numeric IDs or a group-wide toggle:** An unguessable token per slip lets
  members share one parlay without exposing other slips to ID enumeration and without adding a new permissions model.
- **Client-side card capture vs. server-side rendering:** Capturing a dedicated share card in the browser reuses the
  app's existing layout, fonts, and themes, avoids running a headless browser or image pipeline on Cloud Run, and keeps
  server memory and CPU flat.
- **Static read-only view vs. public SSE:** Reading cached SQLite state without opening an SSE stream lets Cloud Run
  scale to zero and prevents unauthenticated traffic from holding open connections.

**Complexity and risk:**

- `complexity: medium` because the change spans slip UI, a capability-token access boundary outside the authenticated
  group middleware, and client-side image capture plus Web Share fallbacks across mobile and desktop browsers.
- `risk: medium` because the public route sits outside auth and must never leak private group data or trigger metered
  API syncs, while client-side screenshot capture and native share behavior are only partially covered by automated
  server tests.
