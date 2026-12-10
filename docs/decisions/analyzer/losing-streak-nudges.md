---
id: adr-losing-streak-nudges
title: Losing-streak nudges on open slips
type: decision
summary: Show a deterministic sharp-friend slump heads-up on open slips during a group losing streak, pointing to the specific construction habits most likely hurting the group without blocking any pick.
area: analyzer
touched:
    - internal/analyzer
    - internal/replay
    - internal/web
    - web/templates
related:
    - analyzer
closed: "2026-12-10"
---

# Losing-streak nudges on open slips

## Context

Today, the Record Book tracks a group's chronological win and loss streaks and stamps each settled slip with
**Process vs. Outcome** (`Clean Hit`, `Tough Beat`, `Total Bailout`, `Book Donation`). Open slips, however, have no
memory of how the group has been running.

When a group goes on a cold streak—or has yet to win a single parlay—the slip screen treats late-season tickets the same
as opening week. Members who refuse to cut leg counts keep repeating the same silent mistakes (stacking high-hold props,
piling up Red construction conflicts, or swinging for longshots week after week) unless someone manually digs through
the Record Book to diagnose the pattern.

```mermaid
flowchart LR
  History["Settled Slips + Process vs. Outcome"] --> Record["Record Book (passive archive)"]
  OpenSlip["Open Slip + Highlights Strip"] -. "no streak context" .-> Members["Members Repeat Same Build Habits"]
```

## Goals and non-goals

**Why now:** The Record Book already computes streaks and pre-kickoff replay grades, and the highlights strip already
supports **Safe**, **Balanced**, and **Longshot** modes. Connecting recent group history to open slips turns passive
post-mortems into timely, funny nudges while the group is actually building the next ticket.

**Goals:**

- Detect an active group losing streak (after a configurable minimum number of consecutive settled losses, with pushes
  resetting the streak as in the Record Book) and inspect the recent losing slips' construction patterns.
- Surface a compact, phone-first slump heads-up banner on open slips when a group is in a losing streak.
- Tailor the nudge to what actually happened in the slump using deterministic plain-Go rules:
  - Distinguish bad luck (`Tough Beat` A/B builds) from fixable build issues (`Book Donation` C–F builds, recurring Red
    conflicts, heavy bloat, high-hold props, or high leg counts).
  - Suggest concrete, low-friction levers—such as trying fewer legs, switching the highlights strip to **Safe** mode,
    trimming high-hold props, or clearing Red findings—with a direct jump to **Safe** highlights when helpful.
- Keep the sharp-friend tone: funny, specific, free of +EV or bankroll lectures, and never blocking any pick.

**Non-goals:**

- Blocking picks, capping leg counts, or enforcing mandatory rules during a slump.
- Changing how **Hit chance**, **Price tag**, **Parlay grade**, or **Construction linter** scores are calculated.
- Calling external APIs, LLMs, or adding new database tables for streak state (derive everything from existing settled
  slips and cached replay grades).
- Showing slump nudges on settled or live slips where picks can no longer be adjusted.

## Decision

### Before

```mermaid
flowchart LR
  Settled["Settled Group Slips"] --> Replay["Record Book Replay"]
  Replay --> RecordPage["Record Book Only"]
  OpenSlip["Open Slip Review"] --> SlipUI["Slip Panel & Highlights"]
```

### After

```mermaid
flowchart LR
  Settled["Settled Group Slips"] --> Replay["Record Book Replay"]
  Replay --> RecordPage["Record Book"]
  Replay --> Slump["Slump Nudge Evaluator [new]"]
  OpenSlip["Open Slip Review"] --> Slump
  Slump --> SlipUI["Open Slip Banner + Safe-Mode Shortcut [new]"]
```

Add a pure, deterministic slump-nudge evaluator that reads the group's active losing streak and recent
**Process vs. Outcome** and construction patterns from existing replay data, and renders a sharp-friend heads-up banner
on open slips with tailored levers to break the streak.

Deriving slump nudges on demand from existing settled slips and cached replay grades beats persisting a separate
streak-coaching table because it stays automatically consistent with slip edits, settlements, and sandbox resets with
zero schema overhead. Pairing streak length with **Process vs. Outcome** beats a generic "you lost N in a row, use fewer
legs" warning because a group losing A-grade `Tough Beat` tickets needs a different heads-up than a group donating on
C–F builds full of Red conflicts or high-hold props.

`complexity: medium` fits because the change coordinates Record Book streak and replay history with a new pure
diagnostic rule set and open-slip UI rendering while keeping Process vs. Outcome and non-blocking invariants aligned.
`risk: low` fits because it is a read-only derived banner with no schema migrations or grading changes, fails soft when
replay data is absent, and is fully verifiable with deterministic unit tests.

## Overview

### Before

```mermaid
flowchart LR
  Settled["Settled Group Slips"] --> Replay["Record Book Replay"]
  Replay --> RecordPage["Record Book Only"]
  OpenSlip["Open Slip Review"] --> SlipUI["Slip Panel and Highlights"]
```

### After

```mermaid
flowchart LR
  Settled["Settled Group Slips"] --> Streak["Active Loss Streak Check (>= 3)"]
  Streak -->|"below threshold"| Skip["Skip Replay and Banner"]
  Streak -->|"3+ losses"| Replay["Record Book Replay (fail-soft)"]
  Replay --> Evaluator["Pure Slump Evaluator"]
  OpenLegCount["Open Slip Leg Count"] --> Evaluator
  Evaluator --> Banner["Open Slip Slump Banner + Safe Shortcut"]
```

## Consequences

- **Easier:** Groups see why a cold streak is happening—bad luck on `A`/`B` builds (`Tough Beat`) versus fixable habits like Red conflicts, 5+ legs, bloat, or high-hold props—right on the open slip instead of digging through the Record Book.
- **Easier:** Slumping members can jump straight to **Safe** highlights in one tap without any pick being blocked.
- **Harder:** The first open-slip load for a group in an active 3+ loss streak pays a cold-start replay computation if the in-memory replay cache is empty, though non-slumping groups and non-open slips skip both leg and replay lookups.
- **Revisit:** The fixed 3-loss threshold (`MinSlumpStreak`) and habit priority order if groups want a higher bar before the banner appears.

## Alternatives considered

- **Persisting streak-coaching state in SQLite:** Rejected because deriving nudges on demand from settled slips and cached replay grades stays consistent with slip edits, settlements, and sandbox resets with zero schema changes.
- **Generic losing-streak warning ("lost N in a row, cut legs"):** Rejected because an `A`/`B` `Tough Beat` streak calls for reassurance and a **Safe**-mode option, whereas `C`–`F` builds with Red conflicts or high-hold props need specific construction levers.
- **Blocking picks or capping legs during a slump:** Rejected to keep every pick allowed and preserve the sharp-friend, non-blocking tone.

## Implementation notes

- The open-slip template model in `internal/web/slips.go` is `SlipPage`, not `SlipPageData` as assumed in the design.
- `replay.SlipReviewSummary` originally omitted per-slip bloat and high-hold leg counts; both (`HasBloat` and `HighHoldLegs` via exported `analyzer.HighHoldThreshold`) were added so the vig-drag diagnostic fires in production.
- When replay grades are missing, `BuildSlumpNudge` fails soft using leg counts alone rather than suppressing the banner.
- The **Try Safe highlights** button renders only when `SuggestSafe` is true and the highlights strip is active on the open slip.

## Follow-ups

None.
