# Close-out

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
