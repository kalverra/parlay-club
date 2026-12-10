# Close-out

## Overview

```mermaid
flowchart TD
  Hub["Slip hub"] --> Primary["Pick, Finalize, Reopen, Share, Own legs"]
  Hub -->|"Secondary link"| Manage["Manage slip (/slips/{id}/manage)"]
  Manage --> Rename["Rename slip (any status, direct save)"]
  Manage --> Edit["Edit settings (open: legs, members, scope)"]
  Manage --> LowDel["Delete: 1-step confirm (unused closed or throwaway open)"]
  Manage --> HighDel["Danger zone delete (impact summary + typed name)"]
  Rename --> Service["slips.Service + EvaluateManageImpact"]
  Edit -->|"Recurring group warning; locked must reopen; graded read-only"| Service
  LowDel -->|"Re-checked in delete tx"| Service
  HighDel -->|"Re-checked in delete tx"| Service
  Service -->|"Hard delete + cascade + clear push_log"| DB["SQLite slips & child tables"]
  Service -->|"If graded: invalidate"| Cache["ReplayCache"]
  Service -->|"If recurring: record week skip"| Skip["group_slip_schedule_skips"]
  Week["Group week overview"] --> Ensure["EnsureWeekSlips"]
  Ensure -->|"Skips deleted week"| Skip
  Ensure --> DB
```

## Consequences

- **Easier:** Members can rename any slip, update an open slip's leg limit, roster, or game scope without dropping existing picks, and clear unused closed or throwaway drafts in one confirmation.
- **Easier:** Risk-tier classification lives in one pure function (`EvaluateManageImpact`) shared by the Manage slip screen and the delete transaction, keeping UI friction and server enforcement aligned.
- **Harder:** Hard deletion has no undo. Deleting a settled or wagered slip permanently wipes its legs, wagers, and Record Book P/L, and breaks its public share link.
- **Harder:** Any future table referencing `slips` must declare `ON DELETE CASCADE` (or be cleared inside `Store.DeleteSlip`, like `push_log`), or slip deletion will fail on foreign-key constraints.
- **Revisit:** There is no UI to un-skip a deleted recurring slip for the current week; if a group deletes one by mistake, they have to create a one-off slip for that week instead.

## Alternatives considered

- **Uniform high-friction confirmation on every edit and delete:** Rejected. Requiring typed-name confirmation to toss an unused closed slip or fix an empty duplicate turns routine cleanup into a chore and leaves dead slips around.
- **Inline Edit/Delete buttons in the slip header:** Rejected. Header buttons sit too close to Share and sibling tabs on phone screens, inviting mis-taps during picking and live sweat.
- **Group admin roles or slip-creator permissions:** Rejected. Roles contradict the peer-group auth model and leave groups stuck when the creator is offline.
- **Soft-delete with a trash/restore view:** Rejected. Soft-delete adds tombstone checks across every slip query, Record Book replay, sibling switcher, and share route for a rare mistake-recovery path. Tiered warnings and typed confirmation prevent accidents without that ongoing state.
- **Client-only friction gating:** Rejected. Re-evaluating `EvaluateManageImpact` inside the delete transaction ensures a stale tab or forged POST cannot bypass Danger zone confirmation if another member adds a leg or places a bet while the Manage page is open.
- **Reusing `PATCH /slips/{id}` for renames and settings:** Rejected. Keeping `PATCH /slips/{id}` intact preserves its `OPEN`-only contract while dedicated `/rename` and `/settings` endpoints support renaming `LOCKED` and `GRADED` slips and atomic scope updates.

## Implementation notes

- **Settings form dropped its hidden `name` input:** The initial settings form sent the slip's current name as a hidden field, which could clobber a concurrent rename. Removing that hidden field and preserving the existing name when `UpdateSettingsInput.Name` is blank keeps rename and settings saves independent.
- **Viewer-independent `isClosed` classification:** `EvaluateManageImpact` computes `isClosed` directly from `OPEN` status, short members, and zero remaining scoped games rather than `NextStep`, so a group member who never joined an abandoned closed slip still gets the low-friction delete path.
- **Stale-page delete race:** If a slip escalates from low to high impact after the Manage page loads (for example, another member adds a leg or finalizes the slip), `POST /slips/{id}/delete` rejects the request with HTTP 422 and re-renders the page with the Danger zone and updated blast radius.
- **Fixed week and locked/graded bounds:** Changing a slip's week after creation is unsupported (create a new slip and delete the wrong one), locked slips require reopening before structural edits, and graded slips allow renames only.

## Follow-ups

- **Un-skip a deleted recurring week:** Add a control on the group week overview to clear a `group_slip_schedule_skips` entry for the current week if a recurring slip was deleted by mistake.
- **Retire or consolidate legacy slip-edit endpoints:** Evaluate whether to keep or remove the older `PATCH /slips/{id}`, `POST /slips/{id}/members`, and `DELETE /slips/{id}/members/{userID}` routes now that the Manage slip UI uses `/rename` and `/settings`.
