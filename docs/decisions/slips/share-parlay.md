---
id: adr-share-parlay
title: Share parlay link and screenshot
type: decision
summary: Add a **Share** button to the slip hub that gives members an unguessable public perma-link and a client-captured parlay card screenshot, backed by a read-only public slip route.
area: slips
touched:
    - cmd/server
    - internal/db
    - internal/db/migrations
    - internal/web
    - web/static
    - web/templates
related:
    - access
    - routes
    - schema
    - slips
closed: "2026-12-02"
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

## Overview

```mermaid
flowchart LR
  MEMBER["Group member"] --> HUB["Slip Hub (auth + group)"]
  HUB -->|"Share button"| SHEET["Share Sheet (link + PNG capture)"]
  HUB -.->|"refresh on slip-updated"| CARD["Share Card Fragment"]
  SHEET -->|"capability URL"| PUBLIC["Public Slip View /s/{token} (read-only, no auth)"]
  PUBLIC -->|"cached state, no kick or SSE"| DB[("SQLite")]
  OUTSIDER["Outsider"] -->|"opens link or views PNG"| PUBLIC
```

## Consequences

- **Easier:** Members can share any Open, Live, or Settled parlay outside the group in one tap as a capability link or a
  clean PNG card, without leaking personal wagers or edit controls.
- **Easier:** Outsiders get a single read-only view that adapts to Pre-live, Live, and Settled states without needing a
  group account or invite.
- **Harder:** Every new public route and shared template partial must be checked to ensure it never calls metered APIs,
  opens an SSE stream, or leaks group-only actions or duplicate DOM IDs when embedded in the share card.
- **Revisit:** If groups later need to revoke a leaked link, add a token-rotation action on the share sheet; right now a
  slip's `share_token` is permanent once generated.
- **Revisit:** If external avatar URLs fail CORS checks during `html2canvas-pro` capture on some browsers, proxy or
  inline avatars on the share card.

## Alternatives considered

- **Public numeric slip IDs or a group-wide sharing toggle:** Rejected because sequential IDs expose other groups' slips
  to enumeration, and a group toggle adds a permissions model instead of letting members share one slip at a time.
- **Server-side headless browser rendering or external image storage:** Rejected to avoid extra memory, CPU, and storage
  dependencies on the single Cloud Run instance when client-side capture via `html2canvas-pro` reuses the app's own
  layout and themes.
- **Live SSE streaming on `/s/{token}`:** Rejected because open SSE connections from unauthenticated viewers would keep
  the Cloud Run instance billed; public viewers reload (`Cache-Control: no-store`) for updated cached scores instead.

## Implementation notes

- **Error sentinel mismatch:** The design called for returning `ErrNotFound` from `EnsureSlipShareToken` and
  `SlipByShareToken`, which does not exist in the DB package; both wrap `ErrSlipNotFound` to match the rest of the slip
  store.
- **Unauthenticated live-mode detection:** `slips.NextStep` returns `StepJoin` when `viewerID == 0`, which initially
  kept unauthenticated locked slips out of `liveMode`. The slip page builder now evaluates `NextStep` against the first
  slip member when no user is present and the slip is locked.
- **Shared partial DOM collisions:** Reusing the share partial inside `#slip-share-card` on authenticated slip pages
  risked duplicate `slip-leg-*` IDs and live-panel attributes, so those attributes were kept on the standalone public
  page template rather than the shared partial.
- **Freshness and browser limits:** Public `/s/{token}` views never stream live updates or trigger metered odds syncs,
  so scores only update when an authenticated session or scheduled pre-fill refreshes them and the viewer reloads.
  Client-side PNG sharing via `navigator.share({ files })` depends on browser support and falls back to PNG download or
  clipboard copy.

## Follow-ups

- **Manual cross-browser share check:** Verify **Share** -> **Share screenshot** on mobile Safari/Chrome (native share
  sheet with PNG) and desktop browsers (PNG download and link copy), since automated tests only cover server HTML and
  static JS references.
- **Per-slip share token revocation:** Propose a **Reset link** action in the share sheet that rotates
  `slips.share_token` if a capability URL is shared by mistake.
