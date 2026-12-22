---
id: adr-slip-risk-tolerance-vote
title: Per-slip group risk-tolerance voting
type: decision
summary: Let group members vote on a slip's risk tolerance (Safe, Balanced, or Longshot) so open slips establish a shared risk posture that sets the default mode for suggested bets.
area: slips
touched:
    - internal/db
    - internal/db/migrations
    - internal/slips
    - internal/web
    - web/templates
related:
    - analyzer
    - routes
    - schema
    - slips
closed: "2026-12-10"
---

# Per-slip group risk-tolerance voting

## Context

The highlights strip currently offers a stateless per-viewer **Safe / Balanced / Longshot** toggle so an individual
member can steer **Cleanest builds** and **Best fits for this slip** toward higher **Hit chance** or higher payout.

In a shared group parlay, however, risk appetite is a group decision. One member quietly toggling to **Safe** while
everyone else defaults to **Balanced** or hunts **Longshot** props leads to mismatched tickets—especially when a group
is trying to align on playing it safer for a week to snap a losing streak. Today there is no lightweight way on an open
slip for the group to vote on how risky they want this specific ticket to be.

```mermaid
flowchart LR
  MemberA["Member A"] --> ToggleA["Local Stateless Toggle (Safe)"]
  MemberB["Member B"] --> ToggleB["Local Stateless Toggle (Balanced default)"]
  ToggleA --> StripA["Highlights Strip (Safe)"]
  ToggleB --> StripB["Highlights Strip (Balanced)"]
```

## Goals and non-goals

**Why now:** The **Safe / Balanced / Longshot** selection engine already exists in the highlights selector. Adding a
lightweight per-slip vote lets the group coordinate on a single risk posture per ticket without inventing a new grading
system or restricting what anyone can pick.

**Goals:**

- Let each group member cast or change one risk-tolerance vote (**Safe**, **Balanced**, or **Longshot**) on an open
  slip, visible to the whole group on phone and desktop widths.
- Resolve the slip's active group posture deterministically from the votes (majority wins, with a clear tie-breaker such
  as falling back to **Balanced** or the safer tied option—finalized in design) and show the tally.
- Default the slip's highlights strip (**Cleanest builds** and **Best fits for this slip**) to the group's voted risk
  posture while still allowing any member to preview another mode locally without overwriting the group vote.
- Broadcast vote updates over the existing slip live-update stream so everyone viewing the slip sees the group posture
  shift in real time.
- Lock or freeze the vote once the slip locks so settled slips preserve what the group aimed for.

**Non-goals:**

- Blocking or rejecting legs that do not match the voted risk posture (every pick stays allowed).
- Changing how **Hit chance**, **Price tag**, **Parlay grade**, or **Construction linter** scores are calculated.
- Adding per-group global default risk settings or recurring schedule risk presets in this change (votes stay
  slip-by-slip).
- Adding external API calls or push notifications for individual risk votes.

## Decision

### Before

```mermaid
flowchart LR
  Viewer["Viewer Request"] --> Default["Hardcoded Balanced Default"]
  Viewer --> Local["Optional ?risk= Override"]
  Default --> Highlights["Highlights Selector"]
  Local --> Highlights
```

### After

```mermaid
flowchart LR
  Members["Group Members"] --> Vote["Per-Slip Risk Vote (SQLite + SSE) [new]"]
  Vote --> Posture["Resolved Slip Risk Posture [new]"]
  Posture --> Highlights["Highlights Selector (default mode)"]
  Viewer["Viewer Local Toggle"] -. "optional preview override" .-> Highlights
```

Persist a per-slip, per-member risk-tolerance vote (**Safe**, **Balanced**, or **Longshot**) on open slips, resolve the
group's active posture from those votes, and feed that posture as the default risk mode into the highlights selector
while keeping the local toggle as a non-destructive preview override.

Making risk voting slip-by-slip beats a persistent group-level setting because a club's appetite changes from week to
week (for example, voting **Safe** during a slump and **Longshot** on a holiday slate). Driving the highlights default
while keeping picks unblocked beats enforcing risk caps because it preserves the app's funny, never-blocking rule while
nudging the group toward shared construction.

`complexity: medium` fits because the change spans persistence, deterministic vote resolution, live SSE/HTMX updates,
and highlights-strip defaulting across the slip and board boundaries. `risk: medium` fits because it introduces a new
database table and interactive voting state on open slips where live UI and SSE behavior are only partially covered by
unit tests.

## Overview

```mermaid
flowchart LR
  Members["Group Members"] -->|"POST /slips/{id}/risk-vote"| Vote["slip_risk_votes (SQLite)"]
  Vote -->|"slips.Service + live.Hub"| SSE["SSE slip-updated"]
  Vote --> Posture["ResolveRiskPosture (Plurality + Tie-Break)"]
  Posture -->|"default when ?risk= omitted"| Highlights["Slip Highlights & Pick-Board Detail"]
  Viewer["Viewer ?risk= Toggle"] -. "local preview override" .-> Highlights
```

## Consequences

- **Easier:** Group members align on a single risk posture (`Safe`, `Balanced`, or `Longshot`) per open slip, with slip highlights and pick-board game details inheriting that posture automatically.
- **Easier:** All members viewing an open slip see live vote tallies and resolved posture updates over the existing `slip:{id}` SSE stream without extra polling.
- **Harder:** Schema migrations must keep both `internal/db/migrate_test.go` and `internal/db/migrate_internal_test.go` (`TestMigration0002PreservesData`) aligned with `latestSchemaVersion`.
- **Revisit:** Preserve a viewer's active `?risk=` preview override across `#slip-panel` SSE swaps if concurrent group voting disrupts local browsing.

## Alternatives considered

- **Persistent group-level risk setting:** Rejected because a club's risk appetite shifts week to week (for example, voting `Safe` during a slump and `Longshot` on a holiday slate); per-slip voting keeps each ticket independent.
- **Enforcing risk caps or blocking off-posture legs:** Rejected because it would violate the product rule that every pick stays allowed; steering the highlights default nudges construction without blocking anyone.
- **Breaking `Safe` vs. `Longshot` ties toward `Longshot`:** Rejected in favor of breaking two-way `Safe`/`Longshot` ties toward `Safe` (while choosing `Balanced` whenever `Balanced` is tied for the lead or no votes exist) so split groups err on the safer side.

## Implementation notes

- The design anticipated updating `internal/db/migrate_test.go`, but `TestMigration0002PreservesData` in `internal/db/migrate_internal_test.go` also hardcodes the expected schema version and had to be bumped to `31`.
- Because `slip-updated` replaces `#slip-panel` via `outerHTML` and reloads `#slip-highlights`, a vote change from another member resets any viewer's local `?risk=` preview back to the resolved group posture until re-selected.
- Risk votes freeze read-only once a slip leaves `OPEN` status and unlock again if the slip is reopened.

## Follow-ups

None.
