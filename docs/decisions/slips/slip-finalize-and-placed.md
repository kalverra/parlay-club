---
id: adr-slip-finalize-and-placed
title: Replace per-member lock-in with 1-tap finalize and placed tracking
type: decision
summary: Drop per-member lock-in for a 1-tap slip finalize flow and add visible per-member placed tracking.
area: slips
touched:
    - ARCHITECTURE.md
    - cmd/server
    - internal/db
    - internal/db/migrations
    - internal/push
    - internal/reminders
    - internal/slips
    - internal/web
    - web/static
    - web/templates
related:
    - architecture
    - data-refresh
    - export
    - notifications
    - push-setup
    - routes
    - sandbox-replay
    - schema
    - slips
closed: "2026-12-01"
---

# Replace per-member lock-in with 1-tap finalize and placed tracking

## Context

On a typical Sunday morning, members log in between 9:00 AM and 12:45 PM to add picks and lock in, then review the full
slip over group text right before kickoff. Today's per-member lock-in model fights that workflow in three ways:

1. **Extra lock-in ceremony:** Adding every leg is not enough—each member must also tap Lock in, and the slip stalls in
   `waiting` if someone picked their legs but forgot the second click.
2. **All-or-nothing unlock:** When the group text decides to swap one leg, unlocking wipes every member's lock. Everyone
   else has to log back in and lock in again before the export card returns.
3. **No placed visibility:** Once the slip locks, there is no group indicator showing who has actually placed the bet at
   their sportsbook and who still needs to.

```mermaid
flowchart LR
  Pick["Pick legs"] --> LockEach["Each member locks in"]
  LockEach -->|"All locked"| Export["Locked & Export<br/>(no placed status)"]
  Export -->|"Text thread swap:<br/>Unlock wipes everyone"| LockEach
```

## Goals and non-goals

### Goals

- Remove per-member lock-in so members can freely edit their own pre-kickoff legs while a slip is open.
- Let any single member finalize the slip once every member has all their legs in, triggering lock-time sportsbook link
  enrichment and the ready-to-place push notification.
- Let a single member reopen a finalized slip for a late swap and re-finalize it without requiring anyone else to log
  back in, while warning if anyone has already marked the slip as placed.
- Add lightweight, visible **Placed** tracking per member on finalized slips via a 1-tap toggle that also auto-checks
  when a member logs a personal wager, paired with a zero-typing wager prefill (last-used stake, home book, that book's
  slip odds, 1-tap boost chips, and the 3% protection toggle).
- Keep pre-kickoff push reminders focused strictly on members who still owe picks.

### Non-goals

- No sportsbook bet verification or money handling; placed status is self-reported or inferred from saving a wager.
- No push reminders for unplaced bets after a slip is finalized.
- No change to kickoff-lock rules (games that have started remain uneditable) or to the Odds API credit guardrail that
  runs deep-link enrichment only when a slip finalizes.
- No change to voting rules beyond keeping votes open while the slip is open.

## Decision

### Before

```mermaid
flowchart LR
  P["Pick legs"] --> ML["Per-member Lock In<br/>(member_locked push)"]
  ML -->|"Every member locked"| L["Slip LOCKED<br/>(enrich links + slip_locked push)"]
  L -->|"Unlock clears ALL locks"| ML
  L --> E["Export card<br/>(no placed tracking)"]
  REM["Kickoff reminders"] -.->|"pick or lock_in"| P
```

### After

```mermaid
flowchart LR
  P["Pick legs<br/>(freely editable while OPEN)"] -->|"All legs in"| R["Ready to finalize<br/>(still editable for text review)"]
  R -->|"Any 1 member taps Finalize"| L["Slip LOCKED<br/>(enrich links + slip_locked push)"]
  L -->|"Reopen (warns if placed)"| R
  L --> E["Export card + 1-tap 'I placed it'<br/>(auto-checked on wager save · Placed N/M)"]
  REM["Kickoff reminders"] -.->|"pick only"| P
```

Drop per-member lock-in so the slip moves through **Open** (picking and freely revising legs), **Ready to finalize**
(all legs are in; any member can still tweak picks during group review), and **Finalized** (one member locks the slip
for export and live tracking). Finalizing preserves the single trigger for The Odds API deep-link enrichment and the
ready-to-place push, while reopening and re-finalizing take only one person instead of resetting the whole group. If
someone reopens after another member already marked the slip as placed, the UI warns the editor up front and flags or
notifies placed members when a pick changes so nobody places a stale ticket.

On a finalized slip, the export card adds a 1-tap **I placed it** toggle and a live `Placed N/M` readout with per-member
checkmarks, and saving a personal wager automatically marks that member as placed. To cut manual entry when logging real
odds and boosts without relying on brittle sportsbook share-link scraping, **My wager** prefills each member's last-used
stake, home book, and that book's current slip odds, with 1-tap boost chips (`0%`, `25%`, `30%`, `50%`) and the 3%
protection toggle inline. Removing per-member lock-in also retires the `member_locked` push event and narrows
pre-kickoff reminders to members who still owe picks.

**Why this beats alternatives:** Patching unlock to clear only one member's lock still keeps the redundant lock-in step
for every member every Sunday. Auto-locking the moment the last leg is added would fire paid link enrichment and
ready-to-place pushes before the group text reviews the full slip. Tying placed status strictly to logging a personal
wager would force members who do not track dollar stakes to fill out a form just to say they bet.

**Complexity (`medium`):** Coordinating the lifecycle shift across the slip state machine, hub and pick-board views,
export enrichment trigger, wager sync, push events, and reminders spans several packages and contracts without requiring
novel algorithms or concurrency redesign.

**Risk (`medium`):** Updating persistent slip state, reopen safety checks, and live-swapped templates has a moderate
blast radius where Go service and handler tests catch contract regressions well, while phone-width UX and SSE behavior
still need manual verification.

**Architecture amendment:** Amends `ARCHITECTURE.md` because retiring per-member lock-in removes the `member_locked`
slip event from the outbound push and timed reminders section.

## Overview

```mermaid
flowchart LR
  P["Pick legs (editable while OPEN)"] -->|"All legs in"| R["Ready to finalize"]
  R -->|"1 member taps Finalize"| L["Slip LOCKED (enrich links + slip_locked push)"]
  L -->|"Reopen (confirms if Placed)"| R
  R -->|"Leg edited"| C["Clear placed_at + slip_changed_after_placed push"]
  C --> R
  L --> E["Export card: Placed N of M + 1-tap I placed it"]
  L --> W["My wager: prefilled book, stake, odds + boost chips (auto-marks Placed)"]
  REM["Kickoff reminders"] -.->|"StepPick only"| P
```

## Consequences

- Easier: Group review and late swaps on Sunday morning, because any single member can finalize, reopen, edit, and
  re-finalize without forcing everyone else to log back in and re-lock.
- Easier: Seeing who has actually bet, because the export card tracks `Placed N of M` with a 1-tap toggle and auto-marks
  members placed when they save a wager.
- Easier: Logging personal wagers, because `My wager` prefills home book, last-used stake, and book-matched odds with
  1-tap boost chips.
- Easier: Pre-kickoff reminders, because narrowing `Due` to `StepPick` stops nagging members whose picks are already in.
- Harder: Catching stale tickets after a late swap, because any member can reopen a finalized slip and placed members
  rely on the reopen prompt, cleared `placed_at` state, and `slip_changed_after_placed` push to notice changes.
- Revisit: `KickSlipExportEnrich` runs on every `OPEN` to `LOCKED` transition; watch `sync_state` credit usage if groups
  reopen and re-finalize frequently on new markets.
- Revisit: `slip_members.locked_at` remains an unused nullable column in SQLite because historical migration tests
  insert into it; drop it if those fixtures are ever rewritten.

## Alternatives considered

- **Clearing only the editor's lock on unlock:** Rejected because it still forces every member to perform a redundant
  second lock-in click every Sunday.
- **Auto-locking when the last leg is added:** Rejected because it would fire paid link enrichment and ready-to-place
  pushes before the group finishes reviewing the full slip over text.
- **Tying placed status strictly to saving a personal wager:** Rejected because members who do not track dollar stakes
  would have to fill out a wager form just to say they placed the bet.
- **Clearing `placed_at` on `Reopen` instead of on leg mutation:** Rejected because an accidental reopen followed by an
  immediate re-finalize would force everyone who already placed the bet to re-confirm.
- **Adding `users.default_stake` instead of querying `LatestWagerForUser`:** Rejected to avoid extra profile schema and
  settings UI when recent wager history already supplies the last stake.
- **Dropping `slip_members.locked_at` in `0026_slip_placed.sql`:** Rejected because historical migration tests insert
  into `locked_at` and leaving it nullable has zero runtime cost.

## Implementation notes

- **Leg mutation guard:** The design called for rejecting leg edits whenever `Status != OPEN`, but `internal/seed` adds
  and grades historical legs one at a time on slips that become `GRADED` mid-import. Leg mutations check
  `Status == LOCKED` instead so seeding keeps working.
- **Sandbox reminder test:** `TestSandboxSendRemindersNow` previously relied on seeded members with full legs receiving
  `StepLockIn` reminders; a seeded leg was removed so a member stays in `StepPick` after narrowing reminders.
- **Self-reported placement:** Placed status is self-reported or inferred from saving a wager, with no sportsbook
  verification and no post-finalize push reminders for unplaced members.
- **Manual UI check:** Automated Go test suites and `good-vibes docs lint` passed during implementation, while
  phone-width (375px) layout and live SSE behavior in `/dev/sandbox` still need manual verification.

## Follow-ups

- Verify the 375px phone-width layout (hub banner, `Reopen to edit` confirmation dialog, export card `Placed N of M`
  bar, boost preset chips, and live SSE updates) in `/dev/sandbox`.
