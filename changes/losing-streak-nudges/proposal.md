---
slug: losing-streak-nudges
status: implementing
created: "2026-12-10"
summary: Show a deterministic sharp-friend slump heads-up on open slips during a group losing streak, pointing to the specific construction habits most likely hurting the group without blocking any pick.
accepted_by:
    - Adam Hamrick
accepted_at: "2026-12-10T18:48:29Z"
area: analyzer
complexity: medium
risk: low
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
