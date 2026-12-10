---
slug: slip-edit-and-delete
status: implementing
created: "2026-12-03"
summary: Add risk-tiered slip editing and deletion so renames and unused or unlocked throwaways are quick, while recurring group, live, and settled slips require high-friction confirmation.
accepted_by:
    - Adam Hamrick
accepted_at: "2026-12-10T21:52:00Z"
area: slips
complexity: medium
risk: high
---

# Edit and delete slips

## Context

Today a slip is effectively permanent the moment someone creates it. If a member picks the wrong week, selects the wrong
games, sets the wrong leg count, forgets a friend, creates a duplicate slip, or leaves a slate unfinished until kickoff
closes it, there is no way in the app to fix most of it or remove the slip.

The service layer already supports changing a slip's name, legs per member, and roster while the slip is open, but no
screen exposes those controls. A slip's selected games or slate scope cannot change at all after creation, and no delete
path exists anywhere in the stack. Abandoned closed slips and accidental drafts linger in the week overview, sibling
switcher, and Record Book forever.

```mermaid
flowchart LR
  Create["Create slip"] --> Slip["Slip hub"]
  Slip -->|"Edit / delete legs"| Legs["Own legs only"]
  Slip -->|"Finalize / reopen"| State["Lock state"]
  Slip -.->|"No UI"| Settings["Name, leg limit, members"]
  Slip -.->|"Not supported"| Scope["Games / slate scope"]
  Slip -.->|"Not supported"| Delete["Delete slip"]
```

Because the app has no admin roles—every group member is an equal peer—protection cannot rely on permissions. At the
same time, treating every edit or delete as a high-ceremony hazard would make harmless everyday actions (renaming a
slip, fixing an unlocked draft, or clearing out an unused closed slip) needlessly painful. Friction should match the
blast radius.

## Goals and non-goals

**Goals:**

- Make non-destructive and low-risk actions simple:
  - Renaming any slip (one-off or recurring instance, in any state) takes one quick step with no warning ceremony.
  - Editing settings (leg limit, members, eligible games/slate scope) on an unlocked, currently picking one-off slip is
    straightforward, while enforcing existing safety rules so no picks are silently dropped.
  - Deleting an unused closed slip (never finalized, graded, bet, or wagered) or a throwaway open one-off slip (no other
    members' legs, no placed bets, no logged wagers) takes a simple one-step confirmation.
- Make group-destructive actions hard to trigger by accident:
  - Structurally editing a recurring group slip requires an explicit group-impact warning (and clarifies that it affects
    only this week's slip, not the recurring schedule); locked slips require reopening first, and settled (graded) slips
    allow renames only.
  - Deleting an active recurring group slip, an open slip with other members' legs, or any locked, live, or settled
    slip—or any slip with placed bets or logged wagers—lives behind a Danger zone with a concrete blast-radius summary
    and typed slip-name confirmation.
- Surface concrete blast-radius details whenever an action affects other members or history: current status, leg count,
  member count, placed-bet count, logged-wager count (Record Book P/L impact), share-link invalidation, and whether the
  slip came from a recurring schedule.
- Prevent a deleted recurring slip from immediately regenerating for the same week while leaving the recurring schedule
  intact for future weeks.
- Keep the phone-first slip hub uncluttered by placing management controls out of the primary picking and live-sweat
  action bar.

**Non-goals:**

- Adding group admin roles, slip owners, or per-member permissions (violates the peer-group auth model).
- Building a soft-delete trash bin, undo/restore flow, or audit log outside the slip itself.
- Editing a slip's week after creation (create a new slip and delete the wrong one instead).
- Allowing edits that silently discard existing legs or remove a member who still has picks.
- Changing how recurring schedules themselves are edited or deleted on the week overview (edits and renames here apply
  only to the materialized slip for that week).

## Decision

Add a dedicated **Manage slip** flow reachable from a secondary control on the slip hub (never in the primary picking or
live action bar), with **risk-tiered friction**: quick saves for renames, straightforward editing and one-step delete
confirmation for unused closed slips and throwaway open one-off slips, and warning-gated edits plus a typed-confirmation
**Danger zone** for recurring group, shared-active, locked, live, and settled slips.

### Before

```mermaid
flowchart TD
  Hub["Slip hub"] --> Actions["Pick / Finalize / Reopen / Share"]
  Hub --> Legs["Edit or delete own legs"]
  Week["Group week overview"] --> Ensure["Auto-create recurring slips"]
  Ensure --> Slips["Stored slips"]
```

### After

```mermaid
flowchart TD
  Hub["Slip hub"] --> Actions["Pick / Finalize / Reopen / Share"]
  Hub --> Legs["Edit or delete own legs"]
  Hub -->|"Secondary control"| Manage["Manage slip (NEW)"]
  Manage --> Rename["Rename slip: direct save (NEW)"]
  Manage --> Edit["Edit settings (NEW)"]
  Manage --> LowDel["Delete throwaway / unused closed: 1-step confirm (NEW)"]
  Manage --> HighDel["Danger zone delete: impact summary + typed name (NEW)"]
  Rename --> Service["Slip rules"]
  Edit -->|"Open one-off: direct; recurring group: warning; locked: reopen first"| Service
  LowDel -->|"Unused closed or no others' legs/bets/wagers"| Service
  HighDel -->|"Recurring group, others' legs, or locked/live/settled"| Service
  Service -->|"Hard delete + cascade"| Slips["Stored slips"]
  Service -->|"If recurring: record week skip (NEW)"| Skip["Skipped recurring week (NEW)"]
  Week["Group week overview"] --> Ensure["Auto-create recurring slips"]
  Ensure -->|"Checks skip list (NEW)"| Skip
  Ensure --> Slips
```

**How the friction tiers work:**

- **Easy — Rename any slip:** Renaming is non-destructive and available on open, closed, locked, and graded slips for
  both one-off and recurring instances, saving directly with an activity entry. On a recurring slip, a short note
  clarifies that renaming updates only this week's slip and leaves the recurring schedule unchanged.
- **Easy — Edit an unlocked one-off slip:** While a one-off slip is open and not locked in, any slip member can update
  legs per member, members, and eligible games/slate scope directly. Existing safety rules still hold: leg limits cannot
  drop below any member's current leg count, members with legs cannot be removed until their legs are gone, and games
  with existing legs cannot be dropped from scope. If other members already have picks, a brief inline heads-up notes
  that the change affects the group and logs an activity entry.
- **Easy — Delete an unused closed slip or throwaway open slip:** Deleting uses a simple one-step confirmation (showing
  status and leg count, with no typed-name barrier) when the slip has no shared or historical blast radius:
  - A **closed** slip (picking window ended before finalization) that was never graded, has no placed bets, and has no
    logged wagers.
  - An **open, unlocked one-off** slip with no other members' legs, no placed bets, and no logged wagers (including solo
    slips and fresh duplicates).
- **Harder — Edit a recurring group slip or a locked/live/settled slip:**
  - Structural edits on an active **recurring group slip** (in a multi-member group) require acknowledging a clear
    group-impact warning before saving and note that the change applies only to this week's slip.
  - Structural edits on a **locked** slip (including a live slip) stay blocked until someone reopens it first, relying
    on the existing placed-bet warning and kickoff-lock rules.
  - **Settled (graded)** slips allow renames only; structural settings are locked to preserve Record Book history.
- **Hard — Danger zone delete for high-blast-radius slips:** Deleting an active **recurring group slip**, an
  **open slip with other members' legs**, any **locked, live, or settled (graded) slip**, or any slip with
  **placed bets or logged wagers** lives in a clearly marked Danger zone. Before deletion unlocks, the screen lists the
  exact impact—status, legs, members, placed bets, logged wagers that will vanish from personal Record Book P/L, broken
  share link, and recurring-week skip—and requires typing the slip's name to confirm.
- **Clean cascade and recurring-week handling:** Deletion removes the slip and cascades through its members, legs,
  votes, wagers, activity, selected games, and reminder records; any in-flight reminder tasks already no-op safely when
  the slip is gone. If the deleted slip came from a recurring schedule (whether active or unused closed), deletion
  records a skip for that schedule and week so revisiting the week overview does not recreate it, while future weeks
  keep generating normally. After deletion, the user lands back on the group's week overview.

**Why this beats the alternatives:**

- *Versus uniform high friction on every edit and delete:* Forcing a typed-name ceremony to toss an unused closed slip
  or fix a fresh duplicate turns routine cleanup into a chore and encourages people to leave dead slips around.
- *Versus inline Edit/Delete buttons in the slip header:* Header buttons sit too close to Share and sibling tabs on
  phone screens, inviting mis-taps during picking or live sweat.
- *Versus group admins or slip-creator permissions:* Adding roles contradicts the app's peer-group product rule and
  leaves groups stuck when the creator is offline.
- *Versus soft-delete and a trash/restore view:* Soft-delete adds hidden state across every slip query, Record Book
  aggregation, sibling switcher, and share route for a rare mistake-recovery action. Risk-tiered warnings and typed
  confirmation prevent group accidents without carrying permanent tombstone complexity.

**Complexity (`medium`):** The work spans multiple seams—storage cascades and recurring-week skip tracking, slip service
validation and friction-tier classification, live-update and reminder interactions, and a phone-first Manage slip
UI—requiring steady contract coordination across packages without introducing novel concurrency or security primitives.

**Risk (`high`):** Permanent deletion wipes shared legs, logged wagers, and Record Book P/L across a peer group with no
undo, and the tier classification plus confirmation gating rely on UI and DOM interactions that automated backend tests
only partially exercise.
