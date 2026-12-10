# Close-out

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
