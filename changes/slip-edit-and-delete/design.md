# Design: Edit and delete slips

## Key decisions

- **Approach:** Use a deterministic, risk-tiered **Manage slip** screen (`GET /slips/{id}/manage`) backed by a single
  server-side `EvaluateManageImpact` classifier in `internal/slips`, rather than uniform high-friction confirmation on
  every action or permission roles. Hard-delete slips in a transaction with a `group_slip_schedule_skips` table so
  deleted recurring slips do not regenerate for the same week while future weeks continue normally.
- **Touches:** `internal/db` (migration `0032_schedule_skips.sql`, slip name/scope updates, hard delete + skip
  recording), `internal/slips` (`EnsureWeekSlips` skip check, `EvaluateManageImpact`, `RenameSlip`,
  `UpdateSlipSettings`, `DeleteSlip`), `internal/web` and `web/templates` (secondary hub link, Manage slip page, rename,
  settings, and tiered delete endpoints), plus `docs/concepts/slips.md` and `docs/reference/schema.md`. Must not change:
  peer-group auth model (no roles), recurring schedule management on the week overview, or Record Book replay logic
  outside invalidating `ReplayCache` when a graded slip is deleted.
- **Done when:** A member can rename any slip in one step, edit an unlocked one-off slip's settings without dropping
  existing legs, delete an unused closed slip or throwaway open one-off slip with a single confirmation, and delete or
  structurally edit a recurring group, shared-active, locked, live, or settled slip only after passing the high-friction
  warning / typed-name barrier—with deleted recurring slips staying gone for that week and Record Book / sibling views
  updating cleanly.

## Context

The slip stack already separates storage (`internal/db`), domain rules (`internal/slips`), and HTTP/HTMX handlers
(`internal/web` + `web/templates`):

```mermaid
flowchart LR
  WEB["internal/web<br/>slipHandlers + templates"] --> SVC["internal/slips<br/>Service + EnsureWeekSlips + NextStep"]
  SVC --> DB["internal/db<br/>Store (SQLite)"]
  SVC --> PUB["live.Hub<br/>slip:{id}"]
  SVC --> CACHE["ReplayCache<br/>via onGradeChange"]
  WEB --> REM["reminders.SyncNow"]
```

Key existing seams and constraints:

- **Foreign-key cascades:** `slip_members`, `legs` (and `leg_votes`), `wagers`, `activity`, `slip_games`,
  `reminder_tasks`, and `slip_risk_votes` all declare `REFERENCES slips(id) ON DELETE CASCADE`. `push_log` stores
  `slip_id` without a foreign key, so deletion must clear `push_log` explicitly.
- **Existing mutations:** `db.Store.UpdateSlip` updates `name` and `legs_per_member` (and currently omits mapping
  `isConstraintUnique` to `db.ErrSlipNameTaken`). `slips.Service` already exposes `UpdateSlip`, `AddMember`, and
  `RemoveMember`, all restricted to `OPEN` slips, and `internal/web` mounts `PATCH /slips/{id}`,
  `POST /slips/{id}/members`, and `DELETE /slips/{id}/members/{userID}`, though no template links to them.
- **Recurring slip generation:** `slips.EnsureWeekSlips` runs on `GET /groups/{id}/week` and `POST /slips` (recurring
  mode). It checks `ActiveGroupSlipSchedules` against `SlipsForWeek` and creates any missing scheduled slip; today
  deleting a scheduled slip would cause `EnsureWeekSlips` to immediately recreate it on the next week-overview visit.
- **Closed vs. locked vs. live:** `SlipStatus` in SQLite is `OPEN`, `LOCKED`, or `GRADED`. A `closed` slip is an `OPEN`
  slip whose scoped games have all kicked off while at least one member is still short of legs (`StepClosed`). A live
  slip is a `LOCKED` slip where at least one leg's game is `LIVE`, `FINAL`, or past kickoff (`StepLive`).
- **Caches and reminders:** Deleting a `GRADED` slip affects Record Book history cached in `ReplayCache` (invalidated
  via `Service.onGradeChange(groupID)`). Reminder tasks in Cloud Tasks recheck SQLite when they fire and no-op safely
  when a slip is missing; changing a slip's scope may shift `FirstKickoff`, so the web handler calls `h.syncReminders`.

## Approach

### 1. Storage: recurring-week skips, scope updates, and hard delete (`internal/db`)

Add migration `0032_schedule_skips.sql`:

```mermaid
erDiagram
  group_slip_schedules ||--o{ group_slip_schedule_skips : "skipped in week"
  weeks ||--o{ group_slip_schedule_skips : "week"
  group_slip_schedule_skips {
    integer schedule_id PK,FK
    integer week_id PK,FK
    text created_at
  }
```

- `group_slip_schedule_skips` has `PRIMARY KEY (schedule_id, week_id)` with `ON DELETE CASCADE` on both foreign keys and
  an index on `(week_id)`.
- `Store.SkippedScheduleIDsForWeek(ctx, groupID, weekID) (map[int64]bool, error)` joins `group_slip_schedules` to return
  skipped schedule IDs for a group and week.
- `Store.UpdateSlipName(ctx, slipID, name) (Slip, error)` trims `name`, validates `ErrSlipNameRequired`, updates
  `slips.name`, and maps unique constraint violations to `ErrSlipNameTaken`. Also add the `ErrSlipNameTaken` mapping to
  `Store.UpdateSlip`.
- `Store.UpdateSlipScope(ctx, slipID, slateScope, gameIDs) (Slip, error)` validates `slateScope.Valid()`, deduplicates
  and verifies `gameIDs` belong to `slip.WeekID` when `SlateScopeCustom` (`ErrSlipGamesRequired`, `ErrGameNotFound`),
  updates `slips.slate_scope`, replaces `slip_games` rows in one transaction, and returns the hydrated `Slip`.
- `Store.DeleteSlip(ctx, slipID) error` runs in one transaction:
  1. Loads the slip (returning `ErrSlipNotFound` if absent).
  2. If `slip.ScheduleID != nil`, inserts `(schedule_id, week_id)` into `group_slip_schedule_skips` with
     `ON CONFLICT DO NOTHING`.
  3. Deletes `push_log` rows where `slip_id = ?`.
  4. Executes `DELETE FROM slips WHERE id = ?`, letting SQLite `ON DELETE CASCADE` remove all child rows.

### 2. Service rules and risk-tiered classification (`internal/slips`)

Extend `slips.Store` with `SkippedScheduleIDsForWeek` so `EnsureWeekSlips` skips any active schedule already marked
skipped for `(groupID, weekID)`.

Add a pure, viewer-aware `EvaluateManageImpact` function returning `SlipImpact`:

```mermaid
flowchart TD
  In["Slip, members, legs, wagers,<br/>games, groupCount, viewerID, now"]
  Flags["Compute flags:<br/>isClosed, isLive, isRecurringGroup,<br/>otherLegs, placedCount, wagerCount"]
  In --> Flags
  Flags --> Edit{"Edit tier"}
  Edit -->|"GRADED or LOCKED"| Blocked["Structural edits locked<br/>(Rename still allowed)"]
  Edit -->|"OPEN + isRecurringGroup + !isClosed"| EditHigh["EditTier: High<br/>(group-impact warning)"]
  Edit -->|"OPEN otherwise"| EditLow["EditTier: Low<br/>(direct; inline note if others have legs)"]
  Flags --> Del{"Delete tier"}
  Del -->|"isClosed, no placed/wagers"| DelLow1["DeleteTier: Low<br/>(1-step confirm)"]
  Del -->|"OPEN one-off, no other legs/bets/wagers"| DelLow2["DeleteTier: Low<br/>(1-step confirm)"]
  DelHigh["DeleteTier: High<br/>(Danger zone + typed name)"]
  Del -->|"Recurring group, other legs,<br/>locked/live/settled, placed/wagers"| DelHigh
```

- **Viewer-independent `isClosed`:** Compute `isClosed` directly from `slip.Status == db.SlipOpen`,
  `len(membersShort(...)) > 0`, and `noGamesLeft(FilterGamesForSlip(games, slip), now)` instead of `NextStep`, so a
  group member who never joined an abandoned closed slip still sees it as unused/closed.
- **New typed errors** (mapped to 422 in `internal/web` `ruleErrors`):
  - `ErrScopeDropsLegs = errors.New("remove legs from dropped games first")`
  - `ErrDeleteConfirmMismatch = errors.New("type the slip name to confirm deletion")`
- **Service methods on `*slips.Service`:**
  - `RenameSlip(ctx, actorID, slipID, name) (db.Slip, error)`: Any group member (`store.IsMember`), any slip status
    (`OPEN`, `LOCKED`, `GRADED`). Trims name, no-ops if unchanged, writes one activity entry
    (`"<actor> renamed the slip to \"<name>\""`), publishes `slip:{id}`.
  - `UpdateSlipSettings(ctx, actorID, slipID, UpdateSettingsInput) (db.Slip, error)`: Any slip member while
    `slip.Status == db.SlipOpen` (else `ErrSlipNotOpen`). Atomically validates and applies `Name`, `LegsPerMember`,
    `MemberIDs`, `SlateScope`, and `GameIDs`:
    - `LegsPerMember` cannot drop below any member's current leg count (`ErrLegsPerMemberTooLow`).
    - `MemberIDs` must be non-empty (`ErrSlipMembersRequired`), every user must belong to `slip.GroupID`, and no removed
      member may have legs (`ErrMemberHasLegs`). Removed members' leg votes and risk votes are cleared.
    - Every existing leg with a non-nil `GameID` must remain eligible under the new `SlateScope` / `GameIDs` (else
      `ErrScopeDropsLegs`).
    - Writes one concise activity entry summarizing the changed fields and publishes `slip:{id}`.
  - `DeleteSlip(ctx, actorID, slipID, DeleteSlipInput) error`: Any group member (`store.IsMember`). Inside one
    transaction, loads slip, members, legs, wagers, week games, and group member count, evaluates `EvaluateManageImpact`
    using `s.now()`, and if `DeleteTier == TierHigh`, requires
    `strings.EqualFold(strings.TrimSpace(input.ConfirmName), strings.TrimSpace(slip.Name))` (else
    `ErrDeleteConfirmMismatch`). Calls `tx.DeleteSlip(ctx, slipID)`. After commit: publishes `slip:{id}`, and if
    `slip.Status == db.SlipGraded && s.onGradeChange != nil`, calls `s.onGradeChange(slip.GroupID)`.

### 3. Manage slip UI and routes (`internal/web`, `web/templates`)

Mount four new routes on `slipHandlers`:

| Method & Path | Handler | Behavior |
| --- | --- | --- |
| `GET /slips/{id}/manage` | `manageSlipPage` | Renders `slip_manage.html` with `SlipImpact`, group members, week games, and lock badges for members/games with legs. |
| `POST /slips/{id}/rename` | `renameSlip` | Calls `Slips.RenameSlip`; re-renders Manage slip (or redirects back with saved banner). |
| `POST /slips/{id}/settings` | `updateSlipSettings` | Calls `Slips.UpdateSlipSettings`, calls `h.syncReminders(ctx)` if scope changed, and returns updated Manage slip page. |
| `POST /slips/{id}/delete` | `deleteSlip` | Calls `Slips.DeleteSlip` with `confirm_name`; redirects to `/groups/{groupID}/week` (`HX-Redirect` or `303 See Other`). |

UI layout (phone-first):

- **Hub entry point (`web/templates/slip.html`):** Add a quiet secondary link (`Manage slip`) below `slip-activity` (and
  inside the secondary `<details>` block when `LiveMode` is true)—never in the primary action bar or live header.
- **Manage slip page (`web/templates/slip_manage.html`):**
  1. **Rename card** (top, always enabled): name input + `Save name`. On recurring slips, adds one muted line:
     *"Renames only this week's slip; the recurring schedule stays unchanged."*
  2. **Settings card**:
     - `OPEN`: legs per member (1–5), member checkboxes (members with legs rendered checked + disabled with a hidden
       input and `N legs` badge), and slate scope selector + custom game checklist (games with legs rendered checked +
       disabled with a hidden input and `Has legs` badge).
     - When `EditTier == TierHigh` (active recurring group slip): amber warning callout explaining this edits the
       group's recurring slip for this week only, with a required acknowledgment checkbox to unlock `Save settings`.
     - When `OtherMembersLegCount > 0` on a one-off `OPEN` slip: brief inline heads-up that changes affect other members
       and log an activity entry.
     - `LOCKED`: read-only summary + `Reopen slip` form (reusing the existing placed-bet confirmation text).
     - `GRADED`: read-only summary noting settings are locked for Record Book history.
  3. **Delete card**:
     - `DeleteTier == TierLow`: compact card showing status and leg count with a single `Delete slip` button gated by a
       1-step `confirm(...)` prompt (no typed name).
     - `DeleteTier == TierHigh`: **Danger zone** card listing concrete blast-radius bullets (status, legs, members,
       placed bets, logged wagers removed from Record Book P/L, broken share link, recurring-week skip), a text input
       for the slip's name, and a button unlocked via minimal progressive-enhancement JS when the typed name matches
       (and always re-checked server-side).

### Trade-offs and rejected options

- **Client-only friction gating:** Rejected. Recomputing `EvaluateManageImpact` on the server inside `DeleteSlip`
  ensures a forged or stale POST cannot bypass the typed-name check if another member adds a leg or places a bet while
  the Manage page is open.
- **Reusing `PATCH /slips/{id}` for all edits:** Kept `PATCH /slips/{id}` intact for backwards compatibility and added
  dedicated `POST /slips/{id}/rename` and `POST /slips/{id}/settings` handlers so renaming works on `LOCKED`/`GRADED`
  slips without weakening `PATCH`'s existing `OPEN`-only contract.

## Verification

- Run `go test ./... && go vet ./...` and `golangci-lint run` (or the repo's verify command).
- **Database & recurring skips:** Verify `DeleteSlip` cascades across `slip_members`, `legs`, `leg_votes`, `wagers`,
  `activity`, `slip_games`, `reminder_tasks`, `slip_risk_votes`, and `push_log`; verify deleting a recurring slip writes
  a `group_slip_schedule_skips` row so `EnsureWeekSlips` does not recreate it in the same week, while generating it
  normally in a later week; verify `UpdateSlipName` and `UpdateSlip` return `ErrSlipNameTaken` on duplicate names in the
  same group/week.
- **Tier classification & service rules:** Verify `EvaluateManageImpact` classifies all five scenarios correctly:
  1. Unused `closed` slip (even recurring) → `DeleteTier: TierLow`.
  2. `OPEN` one-off throwaway (no other members' legs, no placed/wagers) → `EditTier: TierLow`, `DeleteTier: TierLow`.
  3. Rename on `OPEN`, `LOCKED`, `GRADED`, one-off, and recurring → always allowed with activity entry.
  4. Active recurring group slip → `EditTier: TierHigh`, `DeleteTier: TierHigh`.
  5. Shared `OPEN` slip with other members' legs, or any `LOCKED`, `LIVE`, `GRADED` slip, or slip with placed bets /
     logged wagers → `DeleteTier: TierHigh` and `DeleteSlip` refuses without matching `ConfirmName`.
- **Safety invariants:** Verify `UpdateSlipSettings` rejects lowering `legs_per_member` below a member's leg count,
  removing a member with legs, dropping a game that has legs (`ErrScopeDropsLegs`), or editing a `LOCKED`/`GRADED` slip;
  verify deleting a `GRADED` slip invokes `onGradeChange(groupID)`.
- **HTTP & UI flows:** Verify `GET /slips/{id}/manage` renders the right tier controls (1-step confirm vs. Danger zone
  - typed name, locked member/game checkboxes), `POST /slips/{id}/delete` redirects to `/groups/{groupID}/week`, a
  deleted slip's `/slips/{id}` and `/s/{token}` return 404, and non-group members get 404 on all manage endpoints.

## Risks

- **Stale page race during delete:** Member A opens Manage slip on an empty `OPEN` one-off slip (`TierLow`), then Member
  B adds a leg or finalizes it before Member A clicks Delete. *Mitigation:* `Service.DeleteSlip` recomputes
  `EvaluateManageImpact` inside the delete transaction; the empty `confirm_name` fails with `ErrDeleteConfirmMismatch`
  (422) and re-renders the Manage page showing the upgraded Danger zone.
- **Incomplete cascade leaving orphaned rows:** Adding a new table referencing `slips` without `ON DELETE CASCADE` could
  cause `DeleteSlip` to fail with a foreign-key constraint error. *Mitigation:* Integration test populates every child
  table (members, legs, votes, risk votes, wagers, activity, slip_games, reminder_tasks, push_log) and asserts clean
  deletion and zero remaining rows.
- **Accidental recurring-week recreation:** If `EnsureWeekSlips` is called from a path that skips the skip table, a
  deleted recurring slip would reappear. *Mitigation:* Skip filtering lives inside `slips.EnsureWeekSlips` itself so
  every caller (`groupWeek`, `createSlip`, future callers) respects it automatically.
- **Mobile layout crowding:** Putting Manage slip controls on the main hub would clutter phone screens. *Mitigation:*
  Only one quiet link sits below the activity feed (or inside the live secondary `<details>`), and all forms live on
  `/slips/{id}/manage`.

## TODO

### Phase 1: Storage cascades, recurring-week skips, and service rules

Complexity: medium (spans storage schema/queries in `internal/db` and domain rules, tier classification, and recurring
skip logic in `internal/slips` with tight cross-package invariants)

Risk: high (hard delete cascades persistent group data and wagers with no undo, plus server-side confirmation gating and
Record Book cache invalidation)

- [x] Add migration `0032_schedule_skips.sql` and `internal/db` methods (`UpdateSlipName`, `UpdateSlipScope`,
      `DeleteSlip` with `push_log` cleanup and recurring-week skip recording, `SkippedScheduleIDsForWeek`, and
      `ErrSlipNameTaken` mapping in `UpdateSlip`), and update `slips.EnsureWeekSlips` to honor skipped weeks, with DB
      and `EnsureWeekSlips` tests covering cascades and same-week vs. next-week generation.
- [x] Add `EvaluateManageImpact` and `slips.Service` methods (`RenameSlip`, `UpdateSlipSettings`, `DeleteSlip` with
      server-side `TierHigh` name verification and `onGradeChange` invalidation on graded deletes) in `internal/slips`,
      with unit and integration tests covering all friction tiers, stale-tier races, and leg/member/scope safety
      invariants.

### Phase 2: Manage slip UI, routes, and docs

Complexity: medium (coordinates HTTP routes, view models, phone-first templates, locked-leg checkbox preservation, and
progressive-enhancement JS in `internal/web` and `web/templates`)

Risk: high (UI/DOM confirmation barriers, Danger zone blast-radius rendering, and locked-state controls are only
partially covered by backend handler tests)

- [x] Add the secondary Manage slip link to `web/templates/slip.html`, mount `GET /slips/{id}/manage`,
      `POST /slips/{id}/rename`, and `POST /slips/{id}/settings` in `internal/web`, and build the rename and settings
      sections of `web/templates/slip_manage.html` (including locked member/game badges, recurring-group warning
      acknowledgment, and reminder sync on scope changes), with handler and template tests.
- [x] Add `POST /slips/{id}/delete` and the risk-tiered delete section in `web/templates/slip_manage.html` (1-step
      confirm for unused closed and throwaway open slips; Danger zone blast-radius list + typed slip-name unlock for
      recurring group, shared-active, locked, live, and settled slips; post-delete redirect to
      `/groups/{groupID}/week`), with handler/template tests and doc updates to `docs/concepts/slips.md` and
      `docs/reference/schema.md`.

## Reviews

- [x] Final review: agy@gemini-4-neon-medium
