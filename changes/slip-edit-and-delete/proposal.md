---
slug: slip-edit-and-delete
status: proposed
created: 2026-12-03
summary: Add a buried, warning-gated Manage slip flow so any group member can edit a slip's settings or permanently delete a slip after high-friction confirmation.
complexity: medium
risk: high
area: slips
---

# Edit and delete slips

## Context

Today a slip is effectively permanent the moment someone creates it. If a member picks the wrong week, selects the wrong
games, sets the wrong leg count, forgets a friend, or creates a duplicate slip by mistake, there is no way in the app to
fix most of it or remove the slip.

The service layer already supports changing a slip's name, legs per member, and roster while the slip is open, but no
screen exposes those controls. A slip's selected games or slate scope cannot change at all after creation, and no delete
path exists anywhere in the stack. Bad or accidental slips linger in the week overview, sibling switcher, and Record
Book forever.

```mermaid
flowchart LR
  Create["Create slip"] --> Slip["Slip hub"]
  Slip -->|"Edit / delete legs"| Legs["Own legs only"]
  Slip -->|"Finalize / reopen"| State["Lock state"]
  Slip -.->|"No UI"| Settings["Name, leg limit, members"]
  Slip -.->|"Not supported"| Scope["Games / slate scope"]
  Slip -.->|"Not supported"| Delete["Delete slip"]
```

Because the app has no admin roles—every group member is an equal peer—making slip edits or deletion too easy would risk
accidental wipes of shared picks, logged wagers, and Record Book history.

## Goals and non-goals

**Goals:**

- Let any slip member edit a slip's name, legs per member, member list, and eligible games/slate scope when safe to do
  so, with clear guardrails and warnings for anything that affects existing picks or placed bets.
- Let any group member permanently delete a slip—whether open, locked, or graded—behind a high-friction, warning-heavy
  confirmation flow so it is hard to trigger by accident.
- Surface concrete blast-radius warnings before any destructive or disruptive action: current status, leg count, member
  count, placed-bet count, logged-wager count (Record Book P/L impact), share-link invalidation, and whether the slip
  came from a recurring schedule.
- Prevent a deleted recurring slip from immediately regenerating for the same week while leaving the recurring schedule
  intact for future weeks.
- Keep the phone-first slip hub uncluttered by tucking management controls out of the primary picking and live-sweat
  flow.

**Non-goals:**

- Adding group admin roles, slip owners, or per-member permissions (violates the peer-group auth model).
- Building a soft-delete trash bin, undo/restore flow, or audit log outside the slip itself.
- Editing a slip's week after creation (create a new slip and delete the wrong one instead).
- Allowing edits that silently discard existing legs or remove a member who still has picks.
- Changing how recurring schedules themselves are edited or deleted on the week overview.

## Decision

Add a dedicated, low-prominence **Manage slip** flow reachable from a secondary control at the bottom of the slip hub
(and never in the primary action bar or live header), separating routine slip edits from a high-friction **Danger zone**
delete flow.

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
  Hub -->|"Secondary link / collapsed section"| Manage["Manage slip (NEW)"]
  Manage --> Edit["Edit settings with impact warnings (NEW)"]
  Manage --> Danger["Danger zone: Delete slip (NEW)"]
  Edit -->|"Validates legs, scope, lock state"| Service["Slip rules"]
  Danger -->|"Multi-step warnings + typed slip name"| Service
  Service -->|"Hard delete + cascade"| Slips["Stored slips"]
  Service -->|"If recurring: record week skip (NEW)"| Skip["Skipped recurring week (NEW)"]
  Week["Group week overview"] --> Ensure["Auto-create recurring slips"]
  Ensure -->|"Checks skip list (NEW)"| Skip
  Ensure --> Slips
```

**How it works at a high level:**

- **Hard to stumble into:** The entry point sits away from primary buttons (such as below the activity feed or inside a
  collapsed management section), never next to Finalize, Share, or Pick.
- **Edit with guardrails and warnings:** Editing lets members update the slip's name, legs per member, members, and
  games/slate scope. Existing safety rules still hold: structural edits require an open slip (a locked slip prompts the
  user to reopen first, with its existing placed-bet warning), leg limits cannot drop below any member's current leg
  count, members with legs cannot be removed until their legs are gone, and games with existing legs cannot be dropped
  from scope. Name edits remain available even on locked or graded slips with a brief note. Changes that affect other
  people (changing leg count, roster, or scope when picks or placed marks exist) show an explicit warning summary before
  saving and record an activity entry.
- **Delete with stacked warnings and high friction:** Deleting a slip lives inside a clearly marked Danger zone. Before
  the final button unlocks, the screen lists the exact impact for this slip—status (open, locked, or graded), number of
  legs, members, placed bets, logged wagers that will vanish from personal Record Book P/L, broken share link, and
  whether it is a recurring slip. The user must pass a deliberate confirmation barrier (such as typing the slip's name
  and confirming a final prompt) before the server deletes the slip.
- **Clean cascade and recurring-week handling:** Deletion removes the slip and cascades through its members, legs,
  votes, wagers, activity, selected games, and reminder records; any in-flight reminder tasks already no-op safely when
  the slip is gone. If the slip came from a recurring schedule, deletion also records a skip for that schedule and week
  so revisiting the week overview does not recreate it, while future weeks keep generating normally. After deletion, the
  user lands back on the group's week overview.

**Why this beats the alternatives:**

- *Versus inline Edit/Delete buttons in the slip header:* Header buttons are too close to Share and sibling tabs on
  phone screens, inviting mis-taps during live sweat or picking.
- *Versus group admins or slip-creator permissions:* Adding roles contradicts the app's peer-group product rule and
  leaves groups stuck when the creator is offline.
- *Versus soft-delete and a trash/restore view:* Soft-delete adds hidden state across every slip query, Record Book
  aggregation, sibling switcher, and share route for a rare mistake-recovery action. Clear pre-delete warnings plus
  typed confirmation prevent accidents without carrying permanent tombstone complexity.

**Complexity (`medium`):** The work spans multiple seams—storage cascades and recurring-week skip tracking, slip service
validation rules, live-update and reminder interactions, and a phone-first multi-step warning UI—requiring steady
contract coordination across packages without introducing novel concurrency or security primitives.

**Risk (`high`):** Permanent deletion wipes shared legs, logged wagers, and Record Book P/L across a peer group with no
undo, and the multi-step friction and confirmation gating rely on UI and DOM interactions that automated backend tests
only partially exercise.
