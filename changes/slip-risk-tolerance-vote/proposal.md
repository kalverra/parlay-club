---
slug: slip-risk-tolerance-vote
status: implementing
created: "2026-12-10"
summary: Let group members vote on a slip's risk tolerance (Safe, Balanced, or Longshot) so open slips establish a shared risk posture that sets the default mode for suggested bets.
accepted_by:
    - Adam Hamrick
accepted_at: "2026-12-10T18:48:29Z"
area: slips
complexity: medium
risk: medium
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
