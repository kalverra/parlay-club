---
id: adr-slip-edit-and-delete
title: Edit and delete slips
type: decision
summary: Add risk-tiered slip editing and deletion so renames and unused or unlocked throwaways are quick, while recurring group, live, and settled slips require high-friction confirmation.
area: slips
touched:
    - internal/db
    - internal/db/migrations
    - internal/slips
    - internal/web
    - web/static
    - web/templates
related:
    - groups
    - notifications
    - record-book
    - routes
    - schema
    - slips
closed: "2026-12-10"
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
