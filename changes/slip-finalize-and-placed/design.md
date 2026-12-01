# Design: Replace per-member lock-in with 1-tap finalize and placed tracking

## Context

Slip lifecycle state spans five packages today:

- `internal/db`: `slips.status` (`OPEN`, `LOCKED`, `GRADED`), `slip_members.locked_at`, and `wagers` keyed by
  `(slip_id, user_id)`.
- `internal/slips`: `Service.LockIn` sets `slip_members.locked_at` per member and flips `slips.status` to `LOCKED` when
  everyone locks; `Service.Unlock` clears every member's `locked_at` and flips back to `OPEN`; `NextStep` derives
  `StepPick`, `StepLockIn`, `StepWaiting`, `StepExport`, `StepLive`, `StepClosed`, `StepJoin`, and `StepDone`.
- `internal/push`: implements `slips.Notifier` for `legs_added`, `member_locked`, `slip_locked`, `leg_graded`, and
  `slip_graded`.
- `internal/reminders`: `Due` schedules and fires Cloud Tasks checkpoints (`15m`, `5m`, `2m`, `1m` before slip start)
  for members in `StepPick` or `StepLockIn`.
- `internal/web` + `web/templates`: serves `/slips/{id}`, `/slips/{id}/pick`, `/slips/{id}/export`, `/slips/{id}/lock`,
  `/slips/{id}/unlock`, and `/slips/{id}/wagers/me`. Locking a slip into `LOCKED` triggers
  `Refresh.KickSlipExportEnrich` once, preserving the Odds API credit guardrail.

```mermaid
flowchart LR
  WEB["internal/web<br/>handlers + templates"] --> SLIPS["internal/slips<br/>Service + NextStep"]
  WEB -->|"on LOCKED"| REFRESH["internal/refresh<br/>KickSlipExportEnrich"]
  SLIPS --> DB[("internal/db<br/>slips, slip_members, wagers")]
  SLIPS -->|"Publisher"| HUB["internal/live<br/>SSE hub"]
  SLIPS -->|"Notifier"| PUSH["internal/push<br/>Web Push"]
  REM["internal/reminders<br/>Due + Cloud Tasks"] --> SLIPS
  REM --> PUSH
```

Key constraints:

- **Single SQLite writer + SSE hub:** All state mutations commit in one SQLite transaction and publish `slip:{id}` after
  commit; push sends run synchronously after commit while Cloud Run CPU is active.
- **Credit guardrail:** The Odds API link enrichment runs only when a slip transitions into `LOCKED`, never on leg
  edits.
- **Migration compatibility:** Existing migration tests (`internal/db/migrate_internal_test.go`) insert into
  `slip_members.locked_at`, so `locked_at` remains an unused nullable column in SQLite rather than being dropped.

## Approach

### 1. Slip lifecycle and state machine (`internal/slips`, `internal/db`)

Remove per-member lock-in and move to a slip-level **Open → Finalized (LOCKED) → Graded** lifecycle with independent
per-member **Placed** tracking.

```mermaid
stateDiagram-v2
  [*] --> OPEN: slip created
  OPEN --> OPEN: members add, edit, or delete own pre-kickoff legs
  OPEN --> LOCKED: any member calls Finalize (all members at legs_per_member)
  LOCKED --> OPEN: any member calls Reopen (warns if anyone Placed)
  LOCKED --> LOCKED: member toggles Placed or saves Wager (auto-marks Placed)
  LOCKED --> GRADED: result leaves PENDING
  OPEN --> GRADED: result leaves PENDING
```

- **Schema (`0026_slip_placed.sql`):**
  - `ALTER TABLE slip_members ADD COLUMN placed_at TEXT;`
  - `db.SlipMember` replaces `LockedAt *time.Time` with `PlacedAt *time.Time` (retaining `LockedAt` until Phase 3
    migrates all remaining callers so each phase compiles and passes tests independently).
  - `db.Store` replaces `SetSlipMemberLock` (retained until Phase 3 migrates all remaining callers) with:
    - `SetSlipMemberPlaced(ctx, slipID, userID int64, at *time.Time) error`
    - `ClearSlipPlaced(ctx, slipID int64) ([]int64, error)` (returns user IDs whose `placed_at` was non-NULL)
    - `LatestWagerForUser(ctx, userID int64) (Wager, bool, error)` (most recent logged wager across slips, ordered by
      `slip_id DESC` limit 1, for zero-typing prefill).
- **`NextStep` (`internal/slips/next.go`):**
  - Remove `StepLockIn` (retained alongside `LockIn`/`Unlock`/`EventMemberLocked` until Phase 2 and Phase 3 migrate all
    remaining callers). Add `StepFinalize` (`"finalize"`, label `"Ready to finalize"`).
  - For a slip member on a non-graded slip:
    - `slip.Status == db.SlipLocked`: `StepLive` if `legGamesStarted(...)`, else `StepExport`.
    - `slip.Status == db.SlipOpen`:
      - Viewer short of `legs_per_member`: `StepClosed` if `noGamesLeft`, else `StepPick`.
      - Viewer at `legs_per_member` and `short := membersShort(...)` is non-empty: `StepClosed` (with
        `WaitingOn: short`) if `noGamesLeft`, else `StepWaiting` (with `WaitingOn: short`).
      - Viewer at `legs_per_member` and everyone has all legs: `StepFinalize`.
- **Service mutations (`internal/slips/rules.go`, `internal/slips/wagers.go`):**
  - `Finalize(ctx, actorID, slipID) error`: verifies membership; no-ops if already `LOCKED`; rejects non-`OPEN` with
    `ErrSlipNotOpen`; checks every member has `legs_per_member` legs (else `ErrLegsNotReady`); sets status `LOCKED`,
    writes `"{name} finalized the slip"`, publishes `slip:{id}`, and raises `EventSlipLocked`.
  - `Reopen(ctx, actorID, slipID) error`: verifies membership and `slip.Status == db.SlipLocked` (else `ErrNotLocked`);
    sets status `OPEN`, writes `"reopened by {name}"`, and publishes `slip:{id}`. Does **not** clear `placed_at` on
    reopen alone so an accidental reopen followed by re-finalize preserves placed marks.
  - **Leg edits (`AddLeg`, `AddLegs`, `UpdateLeg`, `DeleteLeg`):** remove `ErrLockedIn` (edits are allowed whenever
    `slip.Status == db.SlipOpen`, still respecting `ErrNotOwner` and `ErrKickoffLocked`). When a leg is added, deleted,
    or updated with a canonical selection change (`!db.SameSelection` or `OTHER` change), call `tx.ClearSlipPlaced`. If
    any other member had `placed_at != nil`, raise `EventSlipChangedAfterPlaced` after commit with those recipient IDs.
  - `SetPlaced(ctx, actorID, slipID int64, placed bool) error`: verifies membership and `slip.Status != db.SlipOpen`
    (else `ErrNotLocked`), updates `placed_at` (`&now` or `nil`), no-ops if unchanged, and publishes `slip:{id}` without
    activity noise.
  - `SetWager`: inside its existing transaction, if the actor is a slip member and `slip.Status != db.SlipOpen` and
    `placed_at == nil`, also call `tx.SetSlipMemberPlaced(ctx, slipID, actorID, &now)`. `DeleteWager` leaves `placed_at`
    untouched so clearing personal dollar tracking does not falsely unmark a placed bet.

### 2. Notifications and reminders (`internal/push`, `internal/reminders`)

```mermaid
sequenceDiagram
  participant M as Member
  participant W as Web Handler
  participant S as slips.Service
  participant R as refresh.Service
  participant P as push.Service

  M->>W: POST /slips/{id}/finalize
  W->>S: Finalize(actorID, slipID)
  S-->>W: committed (LOCKED)
  S->>P: EventSlipLocked
  P-->>M: push to other members ("Adam finalized the slip. Time to place it.")
  W->>R: KickSlipExportEnrich(slipID)

  M->>W: POST /slips/{id}/reopen + swap leg
  W->>S: UpdateLeg / DeleteLeg / AddLeg
  S->>S: ClearSlipPlaced -> affected user IDs
  S->>P: EventSlipChangedAfterPlaced(affectedIDs)
  P-->>M: push to placed members ("Dave changed the slip after you placed it.")
```

- **Push (`internal/push/notify.go`):**
  - Remove `EventMemberLocked`, `notifyMemberLocked`, `memberLockedMessage`, and `LockedCount`/`MemberCount` on `Event`.
  - Update `EventSlipLocked` copy to `"{actor} finalized the slip. Time to place it."`.
  - Add `EventSlipChangedAfterPlaced` (`RecipientIDs []int64`) with body
    `"{actor} changed a pick after you placed it. Check the slip."` and tag `slip-{id}-changed`, sent only to active
    users in `RecipientIDs` excluding `ActorID`.
- **Reminders (`internal/reminders/reminders.go`):**
  - Narrow `Due` to `case slips.StepPick:` only (drop `StepLockIn`). Once a member's legs are in or the slip is
    finalized, they stop receiving kickoff reminders. Unplaced finalized slips do not trigger reminders.

### 3. Web routes, export placed bar, and zero-typing wager prefill (`internal/web`, `web/templates`, `web/static`)

- **Routes (`internal/web/routes.go`, `internal/web/slips.go`):**
  - Replace `POST /slips/{id}/lock` with `POST /slips/{id}/finalize` (calls `Finalize`, kicks `KickSlipExportEnrich`
    when transitioning into `LOCKED`, returns updated `#slip-panel` with `Hx-Trigger: slip-updated`).
  - Replace `POST /slips/{id}/unlock` with `POST /slips/{id}/reopen` (calls `Reopen`, returns `#slip-panel` with
    `Hx-Trigger: slip-updated`).
  - Add `POST /slips/{id}/placed` (reads `placed=1|0`, calls `SetPlaced`, returns `#slip-export` or `#slip-panel` with
    `Hx-Trigger: slip-updated`).
- **Hub, pick board, and group overview:**
  - `StepFinalize` banner shows **"Ready to finalize"** with a primary **"Finalize slip"** button.
  - `StepWaiting` banner keeps **Nudge** buttons for members still owing picks, with copy noting picks stay editable
    until someone finalizes.
  - Member cards show `N/M picks` while `OPEN` (no per-member lock button) and a green **Placed** pill once placed on
    `LOCKED`/`GRADED` slips.
  - On `LOCKED` slips, **"Reopen to edit"** attaches an `hx-confirm` warning whenever `PlacedCount > 0`
    (`"{N} member(s) already placed this slip ({names}). Reopen to edit anyway?"`).
  - Pick board and tray drop per-member lock guards and update the tray's full-picks button to **"Review & finalize"**
    (or **"Back to slip"** while waiting on others).
  - Group overview and home summary (`internal/web/home.go`) replace `StepLockIn` with `StepFinalize` in spotlight and
    priority ordering.
- **Export card Placed bar (`web/templates/partials.html`):**
  - Renders for slip members on `LOCKED` slips inside `#slip-export`: shows `Placed N of M`, compact member status
    chips, and a 1-tap **"I placed it"** / **"Placed ✓"** toggle button posting to `/slips/{id}/placed`.
- **Zero-typing wager prefill (`wagerView` in `internal/web/slips.go`, `slip-wager` in `web/templates/partials.html`):**
  - When no wager is saved for `(slipID, userID)`:
    - **Book:** prefill from the viewer's `User.HomeBook` (`"DraftKings"` / `"FanDuel"`), falling back to
      `LatestWagerForUser.Book`.
    - **Stake:** prefill from `LatestWagerForUser.Stake` when present.
    - **Odds:** compute combined American odds for the prefilled book via `db.MatchBookOdds` (exact line preferred,
      falling back to each leg's own price when unquoted), falling back to `parlay.CombinedOdds` when no book is set.
    - **Boost %:** default `"0"`, plus 1-tap preset chips (`0%`, `25%`, `30%`, `50%`) that set the boost input via a
      tiny delegated handler in `web/static/app.js`.
  - `PUT /slips/{id}/wagers/me` returns `Hx-Trigger: slip-updated` alongside the swapped `#slip-wager` so the export
    card's `Placed N of M` bar and member pills update immediately without a reload.

### Trade-offs and rejected options

- **Keep `slip_members.locked_at` column unused vs. `DROP COLUMN`:** Keeping it avoids breaking historical migration
  fixtures (`migrate_internal_test.go`) and costs zero runtime overhead; Go code stops reading or writing it.
- **Clear `placed_at` on leg mutation vs. on `Reopen`:** Clearing only when a leg actually changes avoids forcing
  members to re-confirm if someone accidentally tapped Reopen and immediately re-finalized.
- **Derive last stake from `wagers` vs. adding `users.default_stake`:** Querying `LatestWagerForUser` reuses existing
  data with no extra profile setting or schema column.

## Verification

- Standard suite: `go test -race ./... && golangci-lint run ./... && good-vibes docs lint`.
- **Lifecycle integration:** Create a 2-member slip → member A adds legs (`StepWaiting` on B, A can still edit legs) →
  member B adds legs (`StepFinalize` for both) → A taps Finalize (`LOCKED`, `EventSlipLocked` sent to B,
  `KickSlipExportEnrich` called once) → A marks Placed (`Placed 1/2`) → B saves wager (auto-marks Placed → `Placed 2/2`,
  `slip-updated` refreshes export card) → B reopens (confirm warning names A and B), swaps a leg (`placed_at` cleared,
  `EventSlipChangedAfterPlaced` sent to A only), and re-finalizes.
- **Reopen without edit:** A marks Placed → B reopens and immediately re-finalizes without editing any leg → A remains
  Placed and no `EventSlipChangedAfterPlaced` fires.
- **Reminders:** `Due` fires only for `StepPick` members; a member with all legs in (`StepWaiting` or `StepFinalize`)
  gets no reminder; a finalized (`LOCKED`) slip skips all checkpoints.
- **Zero-typing wager prefill:** User with `HomeBook=fanduel` and a prior `$25` wager opens a new finalized slip →
  `slip-wager` prefills `Stake=25`, `Book=FanDuel`, FanDuel combined odds, `Boost=0`, and 1-tap boost chips; saving
  marks Placed and updates Record Book Dollar P/L normally.
- **Manual phone-width check (375px):** Verify the hub banner, `Reopen to edit` confirm dialog, export card Placed bar,
  boost preset chips, and SSE live updates in the local Sunday sandbox (`/dev/sandbox`).

## Risks

- **Silent ticket drift after reopen:** If a leg changes after someone already placed the bet, they could hold a stale
  sportsbook ticket. Mitigated by the `hx-confirm` warning before reopen, clearing `placed_at` on actual leg mutations,
  and pushing `EventSlipChangedAfterPlaced` directly to affected members.
- **Stale `StepLockIn` references across handlers/templates/sandbox:** Missing one switch case could break group
  spotlight cards, pick tray CTAs, or sandbox stage seeding. Mitigated by removing `StepLockIn` and `EventMemberLocked`
  constants outright so the Go compiler catches every call site.
- **Paid Odds API enrichment on repeated reopen/finalize:** Reopening and re-finalizing runs `KickSlipExportEnrich`
  again, though existing `MatchBookOdds` skips markets that already have links on unchanged lines. Watch `sync_state`
  credit logs if groups reopen frequently.

## TODO

### Phase 1: Core finalize, reopen, and placed state

Complexity: medium (replaces per-member lock-in with slip-level finalize, reopen, placed tracking, and wager auto-place
across storage, service rules, next-step evaluation, and sandbox seeding while preserving kickoff-lock invariants)

Risk: medium (alters persistent `slip_members` schema and core slip mutation rules, with strong automated coverage in
migration, service, and next-step tests)

- [x] Add migration `0026_slip_placed.sql` adding `slip_members.placed_at`, replace `LockedAt` with `PlacedAt` on
  `db.SlipMember`, replace `SetSlipMemberLock` with `SetSlipMemberPlaced` and `ClearSlipPlaced`, and add
  `LatestWagerForUser` in `internal/db` with migration and store tests.
- [x] Replace `StepLockIn` with `StepFinalize` in `internal/slips/next.go`, replace `LockIn`/`Unlock` with
      `Finalize`/`Reopen`, add `SetPlaced`, auto-mark `placed_at` on `SetWager` for non-open slips, clear `placed_at`
      and raise `EventSlipChangedAfterPlaced` on leg changes after placed, remove `EventMemberLocked`, and update
      `cmd/server/sandbox.go` and `internal/slips` tests.
- [x] Docs: update `docs/reference/schema.md` for `slip_members.placed_at`.

### Phase 2: Push notifications, kickoff reminders, and architecture

Complexity: low (local event-handler and reminder-branch updates following existing `Notifier` and `Due` patterns)

Risk: low (narrow blast radius with deterministic unit tests covering every push event and reminder checkpoint)

- [x] Update `internal/push/notify.go` to remove `EventMemberLocked`, include the actor in `EventSlipLocked`, and send
  `EventSlipChangedAfterPlaced` to affected placed members, with unit tests in `internal/push/notify_test.go`.
- [x] Narrow `internal/reminders/reminders.go` (`Due` and message formatting) to `StepPick` only so members with all
  legs in stop receiving kickoff reminders, and update `internal/reminders/reminders_test.go`.
- [x] Docs: amend `ARCHITECTURE.md` ("Outbound push and timed reminders") to remove `member_locked` and document
  `slip_changed_after_placed`, and update `docs/concepts/notifications.md`.

### Phase 3: Hub, export placed bar, pick board, and zero-typing wager prefill

Complexity: medium (coordinates route, handler, template, and SSE refresh updates across the slip hub, export card,
wager prefill, pick board, and group overview)

Risk: medium (UI/DOM layout, reopen confirmation prompts, boost chips, and HTMX/SSE partial swaps are only partially
covered by handler tests and need phone-width verification)

- [x] Replace `/slips/{id}/lock` and `/slips/{id}/unlock` with `POST /slips/{id}/finalize`, `POST /slips/{id}/reopen`,
      and `POST /slips/{id}/placed` in `internal/web`, update hub/board/tray/home handlers and templates
      (`StepFinalize`, reopen confirm when `PlacedCount > 0`, member `Placed` pills, and the export card's
      `Placed N of M` bar + 1-tap "I placed it" toggle) with handler and export tests.
- [x] Prefill `wagerView` from `LatestWagerForUser` (stake/fallback book), `User.HomeBook`, and book-matched combined
  odds, add 1-tap boost preset chips (`0%`, `25%`, `30%`, `50%`) to `slip-wager` with a minimal handler in
  `web/static/app.js`, trigger `slip-updated` on wager save so placed status refreshes live, and add tests in
  `internal/web/wagers_test.go`.
- [x] Docs: update `docs/concepts/slips.md`, `docs/concepts/export.md`, and `docs/reference/routes.md` to match the
  finalize, reopen, placed, and wager-prefill flow, then run `good-vibes docs lint`.

## Reviews

- [x] Final review: agy@gemini-4-neon-medium
