# Close-out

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

- Easier: Group review and late swaps on Sunday morning, because any single member can finalize, reopen, edit, and re-finalize without forcing everyone else to log back in and re-lock.
- Easier: Seeing who has actually bet, because the export card tracks `Placed N of M` with a 1-tap toggle and auto-marks members placed when they save a wager.
- Easier: Logging personal wagers, because `My wager` prefills home book, last-used stake, and book-matched odds with 1-tap boost chips.
- Easier: Pre-kickoff reminders, because narrowing `Due` to `StepPick` stops nagging members whose picks are already in.
- Harder: Catching stale tickets after a late swap, because any member can reopen a finalized slip and placed members rely on the reopen prompt, cleared `placed_at` state, and `slip_changed_after_placed` push to notice changes.
- Revisit: `KickSlipExportEnrich` runs on every `OPEN` to `LOCKED` transition; watch `sync_state` credit usage if groups reopen and re-finalize frequently on new markets.
- Revisit: `slip_members.locked_at` remains an unused nullable column in SQLite because historical migration tests insert into it; drop it if those fixtures are ever rewritten.

## Alternatives considered

- **Clearing only the editor's lock on unlock:** Rejected because it still forces every member to perform a redundant second lock-in click every Sunday.
- **Auto-locking when the last leg is added:** Rejected because it would fire paid link enrichment and ready-to-place pushes before the group finishes reviewing the full slip over text.
- **Tying placed status strictly to saving a personal wager:** Rejected because members who do not track dollar stakes would have to fill out a wager form just to say they placed the bet.
- **Clearing `placed_at` on `Reopen` instead of on leg mutation:** Rejected because an accidental reopen followed by an immediate re-finalize would force everyone who already placed the bet to re-confirm.
- **Adding `users.default_stake` instead of querying `LatestWagerForUser`:** Rejected to avoid extra profile schema and settings UI when recent wager history already supplies the last stake.
- **Dropping `slip_members.locked_at` in `0026_slip_placed.sql`:** Rejected because historical migration tests insert into `locked_at` and leaving it nullable has zero runtime cost.

## Implementation notes

- **Leg mutation guard:** The design called for rejecting leg edits whenever `Status != OPEN`, but `internal/seed` adds and grades historical legs one at a time on slips that become `GRADED` mid-import. Leg mutations check `Status == LOCKED` instead so seeding keeps working.
- **Sandbox reminder test:** `TestSandboxSendRemindersNow` previously relied on seeded members with full legs receiving `StepLockIn` reminders; a seeded leg was removed so a member stays in `StepPick` after narrowing reminders.
- **Self-reported placement:** Placed status is self-reported or inferred from saving a wager, with no sportsbook verification and no post-finalize push reminders for unplaced members.
- **Manual UI check:** Automated Go test suites and `good-vibes docs lint` passed during implementation, while phone-width (375px) layout and live SSE behavior in `/dev/sandbox` still need manual verification.

## Follow-ups

- Verify the 375px phone-width layout (hub banner, `Reopen to edit` confirmation dialog, export card `Placed N of M` bar, boost preset chips, and live SSE updates) in `/dev/sandbox`.
