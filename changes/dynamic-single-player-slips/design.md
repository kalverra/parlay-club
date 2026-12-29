# Design: Dynamic draft-first slip building for Single-Player

## Key decisions

**Approach:** Add a `DRAFT` status (`db.SlipDraft`) to `slips`, relax `slips.legs_per_member` from `1..5` to `1..20` via
a foreign-key-safe migration, and lazily create at most one `DRAFT` slip (`slate_scope = 'full_week'`, `mode = 'coop'`,
sole member = viewer) per solo `(group_id, week_id, user_id)`. Reuse `/slips/{id}/pick`, player lines, dock, tray,
highlights, and analyzer review while bypassing `ErrLegLimit` (up to `MaxDraftLegs = 20`) and suppressing notifications
until the user commits the draft (`POST /slips/{id}/commit`) into a real `OPEN` or `LOCKED` slip whose `legs_per_member`
and custom `slip_games` are inferred from the picked legs. Ruled out: browser-only `localStorage` drafts (would
duplicate the HTMX pick board and analyzer stack) and eagerly creating real `OPEN` slips (pollutes reminders,
spotlights, and history when abandoned).

**Touches:** `internal/db` (migration runner support for safe table rebuild + migration `0045_draft_slips.sql`,
`slips.go`, `games.go`, `reminders.go`, `record.go`), `internal/slips` (`rules.go`, `next.go`, `manage.go`, `view.go`),
`internal/web` (`pick.go`, `slips.go`, `home.go`, `research.go`, `engagement.go`, `client_timing.go`), `web/templates`
(`week.html`, `pick.html`, `partials.html`), and `docs/concepts/slips.md`, `docs/reference/routes.md`,
`docs/reference/schema.md`. Co-Op and Versus slip creation, Versus privacy guards, and grading rules stay unchanged.

**Done when:** From a solo group's week page or Research `+ Add`, a user taps once to start picking across any upcoming
game in the week with no upfront create form and no 5-leg cap, plays with legs while watching combined odds, implied
chance, `$10 profits $X`, Hit chance, and analyzer warnings update live, and commits the draft into a named
Single-Player slip (open or locked) from the tray—while uncommitted drafts never appear in reminders, Live, Record Book,
recent slips, or share links.

## Context

- `slips` (`internal/db/migrations/0001_init.sql`, `0041_slip_modes_versus.sql`) has
  `legs_per_member INTEGER NOT NULL DEFAULT 2 CHECK (legs_per_member BETWEEN 1 AND 5)` and no `CHECK` constraint on
  `status`.
- Child tables (`slip_members`, `legs`, `wagers`, `activity`, `slip_games`, `leg_votes`, `live_prob_snapshots`,
  `push_log`) hold `REFERENCES slips(id) ON DELETE CASCADE`.
  - **Critical SQLite constraint:** `internal/db/migrate.go` runs each migration inside a transaction where
    `PRAGMA foreign_keys = ON`. Running `DELETE FROM slips; DROP TABLE slips;` like `0002_google_identity.sql` would
    cascade-delete every child row in production! Any rebuild of `slips` must toggle `PRAGMA foreign_keys = OFF` outside
    the transaction on a pinned `*sql.Conn`, recreate/copy/swap without `DELETE FROM slips`, run
    `PRAGMA foreign_key_check`, and re-enable `PRAGMA foreign_keys = ON`.
- Solo groups are identified throughout `internal/web` (`home.go`, `slips.go`) by `len(groupMembers) == 1`, and
  `slips.EffectiveDisplayMode` renders any 1-member `coop` slip as `Single-Player`.
- `internal/web/pick.go` serves `/slips/{id}/pick`, `/pick/dock`, `/tray`, `/pick/detail`, `/pick/results`, and
  `/pick/players/{playerID}` for any `OPEN` slip where the viewer is a member.
- `internal/web/home.go` (`groupWeek`) renders spotlight cards or the quiet-state CTA (`+ Start a slip` → `/slips/new`).
- `internal/web/research.go` (`betAddSheet`) lists open slips with room for the bet's game, falling back to
  `+ New slip`.
- `internal/web/engagement.go` enforces that every signed-in full-page GET route and every `data-track` button name is
  registered in its allowlists.

## Approach

### Draft slip lifecycle

```mermaid
stateDiagram-v2
  [*] --> DRAFT: Solo "Build a slip" or Research "+ Add to draft"
  DRAFT --> DRAFT: Add / swap / remove legs (1..20, full_week)
  DRAFT --> [*]: Discard draft or PruneSettledWeeks
  DRAFT --> OPEN: CommitDraft (lockNow=false)
  DRAFT --> LOCKED: CommitDraft (lockNow=true)
  OPEN --> LOCKED: Finalize
  LOCKED --> GRADED: Auto or manual grade
```

### Flow from solo group or Research

```mermaid
sequenceDiagram
  actor User
  participant Web as internal/web
  participant Slips as internal/slips
  participant DB as internal/db

  User->>Web: Tap "Build a slip" (or Research "+ Add to draft")
  Web->>DB: FindOrCreateDraftSlip(groupID, weekID, userID)
  DB-->>Web: Slip (status=DRAFT, scope=full_week)
  Web-->>User: 303 /slips/{draftID}/pick
  User->>Web: Tap picks across any upcoming games
  Web->>Slips: AddLeg / UpdateLeg / DeleteLeg (no ErrLegLimit up to 20, no push)
  User->>Web: Tap "Save slip" or "Save & lock" in tray
  Web->>Slips: CommitDraft(actorID, draftID, name, lockNow)
  Slips->>DB: Infer custom games + legs_per_member=len(legs), status=OPEN|LOCKED
  Web->>Web: reminders.Sync (+ KickSlipExportEnrich if LOCKED)
  Web-->>User: HX-Redirect /slips/{draftID}
```

### 1. Safe schema migration and storage isolation (`internal/db`)

- **Safe foreign-key-off migration runner (`internal/db/migrate.go`):** Allow specific migrations (registered in a small
  map like `hooks`, e.g., `disableForeignKeys[45] = true`) to run on a dedicated `database.Conn(ctx)` where
  `PRAGMA foreign_keys = OFF` is set before `BeginTx`, `PRAGMA foreign_key_check` is verified to return zero rows before
  `Commit`, and `PRAGMA foreign_keys = ON` is restored in `defer` before closing the conn.
- **Migration `0045_draft_slips.sql`:** Rebuild `slips` to widen
  `legs_per_member INTEGER NOT NULL DEFAULT 2 CHECK (legs_per_member BETWEEN 1 AND 20)` without issuing
  `DELETE FROM slips`, preserving every existing column (`schedule_id`, `slate_scope`, `share_token`, `mode`,
  `chance_rule`, `chance_min_pct`, `chance_max_pct`, `status`, `result`, `created_at`) and recreating all indexes.
- **Draft status & constants (`internal/db/slips.go`):**
  - Add `SlipDraft SlipStatus = "DRAFT"` (`Valid()` returns true; `IsEditable()` helper returns
    `s == SlipOpen || s == SlipDraft`).
  - Keep `MaxCoOpLegsPerMember = 5` (for Co-Op/Versus creation/settings forms) and `MaxSlipLegsPerMember = 20` (for
    SQLite validation and committed Single-Player drafts).
  - Add `DraftSlipName(userID int64) string` (`fmt.Sprintf("__draft__:%d", userID)`).
  - Add `Store.DraftSlipForWeek(ctx, groupID, weekID, userID) (Slip, bool, error)` and
    `Store.FindOrCreateDraftSlip(ctx, groupID, weekID, userID) (Slip, error)` (idempotent inside `Tx`: looks up existing
    `DRAFT` slip for `(groupID, weekID, DraftSlipName(userID))`, or inserts one with `status = 'DRAFT'`,
    `slate_scope = 'full_week'`, `legs_per_member = 1`, `mode = 'coop'`, and sole `slip_members` row `userID`).
  - Add `Store.CommitDraftSlip(ctx, slipID, name, scope, gameIDs, legsPerMember, status) (Slip, error)` updating `name`,
    `slate_scope`, `legs_per_member`, `status`, and `slip_games` inside a transaction.
- **Exclude `DRAFT` from all non-draft queries:**
  - Add `AND status != 'DRAFT'` (or `s.status != 'DRAFT'`) to:
    - `SlipsForWeek`, `NewestSlipForWeek`, `PreviousSlip`, `RecentSlipsForGroup`, `SlipsWithLegsForWeek` (when
      `status == ""`), `SlipIDsForWeek`.
    - `ActiveSlipsForUser` already filters `status IN ('OPEN', 'LOCKED') OR status = 'GRADED'`; add a test proving
      `DRAFT` is excluded.
    - `OpenSlipsForReminders`, `EligibleResultsChecks`, `Record` queries (`GradedSlips*`, `MemberStats*`), and
      `EnsureSlipShareToken` (reject `SlipDraft` with `ErrSlipStatusInvalid`).
  - Update `Store.PruneSettledWeeks` (`internal/db/games.go`) to also
    `DELETE FROM slips WHERE status = 'DRAFT' AND week_id IN (<settledWeeks>)` so abandoned drafts from past weeks clean
    themselves up.

### 2. Draft rules in `internal/slips`

- Define `MaxDraftLegs = 20` and `ErrDraftNotCommitted` / `ErrDraftEmpty` / `ErrNotDraft` in `internal/slips/rules.go`.
- **Leg mutations on `SlipDraft`:**
  - `AddLeg`, `AddLegs`, `UpdateLeg`, and `DeleteLeg` accept `slip.Status == db.SlipDraft` in addition to `db.SlipOpen`.
  - When `slip.Status == db.SlipDraft`: enforce `len(mine) + len(toInsert) <= MaxDraftLegs` instead of
    `slip.LegsPerMember`, skip `Activity` spam (or write normal activity? Skipping activity entries until commit keeps
    the committed slip's activity log clean with one `"<Name> created the slip with N picks"` entry!), and emit **zero**
    push notifications (`EventLegsAdded`, `EventPicksComplete`, `EventSlipChangedAfterPlaced`). Still publish
    `slip:{id}` on the SSE hub so the viewer's own dock/tray refresh live.
- **Disallowed actions on `SlipDraft`:**
  - `Finalize`, `Reopen`, `SetPlaced`, `SetReady`, `Vote`, `SetLegResult`, `AddMember`, `RemoveMember`, `UpdateSlip`,
    and `UpdateSlipSettings` return `ErrDraftNotCommitted` when `slip.Status == db.SlipDraft`.
- **Commit and discard:**

```go
// CommitDraft turns a non-empty DRAFT slip into a real OPEN or LOCKED
// Single-Player slip, inferring legs_per_member from the leg count and custom
// game scope from the legs' distinct games. When name is blank, it picks the
// next default week label ("Week N", "Week N #2", ...).
func (s *Service) CommitDraft(
    ctx context.Context,
    actorID, slipID int64,
    name string,
    lockNow bool,
) (db.Slip, error)

// DiscardDraft deletes the acting member's DRAFT slip and its legs.
func (s *Service) DiscardDraft(ctx context.Context, actorID, slipID int64) error
```

- `CommitDraft` verifies inside one transaction: `slip.Status == db.SlipDraft`, sole member is `actorID`,
  `1 <= len(legs) <= MaxDraftLegs`, and every leg with a `game_id` still has `now.Before(game.Kickoff)` (returning
  `ErrKickoffLocked` naming the started game so the user can remove that leg in the tray first).
- Scope inference: collect sorted distinct non-empty `game_id`s from `legs`. If non-empty, set `SlateScopeCustom` +
  those `gameIDs`; if all legs are unlinked (`OTHER`), use `SlateScopeFullWeek`.
- Default name: if `strings.TrimSpace(name)` is empty, use `nextDefaultSlipName(ctx, tx, slip.GroupID, slip.WeekID)`
  (shared with `GET /slips/new`, e.g., `"Week 17"`, `"Week 17 #2"`).
- Target status: `db.SlipLocked` if `lockNow`, else `db.SlipOpen`. Write one activity entry
  (`"<Name> created this slip"` or `"<Name> created and locked this slip"`).
- **`NextStep` (`internal/slips/next.go`):** When `slip.Status == db.SlipDraft`, return `StepPick` with `Need = 0`
  (label `"Build your slip"`) while upcoming games exist, or `StepClosed` when none remain.

### 3. Routes, pick board, solo week page, and Research `+ Add` (`internal/web`)

- **New routes (`internal/web/routes.go`, `internal/web/slips.go`, `internal/web/engagement.go`):**
  - `GET /slips/draft` (optional `?week=`): requires active group to be a solo group (`len(groupMembers) == 1`; returns
    303 to `/slips/new` for multiplayer groups so bookmarks stay graceful). Picks the requested upcoming week or first
    upcoming week from `Store.UpcomingWeeks` (falling back to `/slips/new` when no upcoming week exists), calls
    `FindOrCreateDraftSlip`, and redirects `303` to `/slips/{draftID}/pick`. Register `/slips/draft` in
    `engagement.go`'s non-screen redirect list.
  - `POST /slips/draft/legs`: solo-group shortcut used by Research's `bet-add-sheet`. Lazily calls
    `FindOrCreateDraftSlip(groupID, game.WeekID, userID)` and adds the posted leg via `slips.Service.AddLeg`, returning
    `HX-Redirect` to `return` (or `/slips/{draftID}/pick` when `open=1` is posted) with a flash/toast or straight to the
    draft board.
  - `POST /slips/{id}/commit`: parses `name` and optional `lock=1`, calls `slips.Service.CommitDraft`, runs
    `reminders.Sync` (and `KickSlipExportEnrich` when `lock=1`), and answers `HX-Redirect: /slips/{id}` (or 303). On
    validation errors (duplicate name, kicked-off leg, empty draft), re-renders `#pick-tray` with an inline error banner
    (status 422).
  - `POST /slips/{id}/discard`: calls `slips.Service.DiscardDraft` and answers `HX-Redirect: /groups/{groupID}/week` (or
    303).
  - `GET /slips/{id}` (slip hub): when `slip.Status == db.SlipDraft`, redirect `303` to `/slips/{id}/pick` so a draft
    never renders a half-baked hub or share button.
- **Pick board, dock, and tray adaptations (`internal/web/pick.go`, `web/templates/pick.html`, `partials.html`):**
  - Treat `slip.Status == db.SlipDraft` as open for board signals, `kickPickIfOpen`, `pickRefresh`, `pickLiveURL`
    (`?mode=pick`), and game highlights (`remainingSlots = max(slips.MaxDraftLegs - len(view.Mine), 0)`,
    `atLimit = remainingSlots == 0`).
  - Header on `pick.html`: when `IsDraft`, show title `"Build a slip"` (with a compact `Draft` badge) and point
    `Page.Back` to `/groups/{groupID}/week`.
  - **Dock (`pick-dock`):** When `IsDraft`, show `{{.Picked}} {{if eq .Picked 1}}pick{{else}}picks{{end}}` instead of
    `{{.Picked}} of {{.Limit}}`, beside combined American odds, implied %, and `$10 profits $X` (from
    `parlay-odds-and-payout-preview`). Button reads `"Make slip"` (or `"Review"` when 0 picks).
  - **Tray (`pick-tray`):** When `IsDraft`, show:
    - All picked legs (removable), live odds + payout preview with stake chips, Hit chance staircase, Parlay grade, and
      Construction review.
    - When `len(.Legs) > 0`: an inline **Save as slip** form (`POST /slips/{{.SlipID}}/commit`) with a prefilled
      editable name input (`DefaultSlipName`, e.g., `"Week 17"`), primary button **"Save & lock"**
      (`name="lock" value="1"`, `data-track="commit-draft-lock"`), secondary button **"Save open"**
      (`data-track="commit-draft"`), and a quiet **"Clear draft"** button (`POST /slips/{{.SlipID}}/discard`,
      `data-track="discard-draft"`).
    - When `len(.Legs) == 0`: short copy `"Tap any line on the board to start building your parlay."`
- **Solo group week page (`internal/web/home.go`, `web/templates/week.html`):**
  - When `len(in.GroupMembers) == 1` and an upcoming week exists:
    - Load `Store.DraftSlipForWeek(ctx, group.ID, week.ID, viewerID)` and its leg count.
    - Top header CTA reads **"+ Build a slip"** → `/slips/draft?week={week.ID}` (instead of `/slips/new`), with a
      secondary link `"Custom / recurring"` → `/slips/new?week={week.ID}` under the Recurring schedules section.
    - If a draft exists with `len(draftLegs) > 0`, show a compact dashed **"Draft in progress"** card above/below
      spotlight slips (`"N picks · +264 · $10 profits $26.40"` + **"Continue building"** → `/slips/{draftID}/pick` and
      **"Discard"**).
    - In the quiet state (`len(Spotlight) == 0`), primary CTA is **"+ Build a slip"** → `/slips/draft?week={week.ID}`.
- **Research `+ Add` sheet (`internal/web/research.go`, `web/templates/partials.html`):**
  - In `betAddSheet`, when `len(groupMembers) == 1` and `!KickedOff`, include a dedicated draft action at the top (or
    alongside eligible open slips): **"+ Add to draft (N picks)"** (or **"+ Start a draft"** when no draft exists yet),
    posting to `POST /slips/draft/legs` (`data-track="add-to-draft"`). Include a quick link to open the draft board
    right after adding (or redirect directly to `/slips/{draftID}/pick` when starting a new draft from an empty list).
- Register new `data-track` actions (`commit-draft`, `commit-draft-lock`, `discard-draft`, `add-to-draft`) in
  `internal/web/engagement.go` and new routes in `internal/web/client_timing.go`.

## Verification

- **Migration & DB isolation tests (`internal/db`):**
  - Migration test for `0045_draft_slips.sql` seeding pre-migration `slips`, `slip_members`, `legs`, `wagers`,
    `activity`, `slip_games`, `leg_votes`, and `live_prob_snapshots`, running `Migrate`, and asserting
    **every single child row survives** with `PRAGMA foreign_key_check` clean and `legs_per_member = 10` now accepted.
  - Tests proving `FindOrCreateDraftSlip` is idempotent, `CommitDraftSlip` updates status/scope/name atomically, and
    `DRAFT` slips are excluded from `SlipsForWeek`, `RecentSlipsForGroup`, `ActiveSlipsForUser`, `PreviousSlip`,
    `OpenSlipsForReminders`, `EligibleResultsChecks`, `Record` queries, and `EnsureSlipShareToken`, and deleted by
    `PruneSettledWeeks`.
- **Service rule tests (`internal/slips`):**
  - Adding/updating/deleting up to 20 legs on a `DRAFT` slip without hitting `ErrLegLimit`, emitting zero push events,
    and enforcing `ErrLegLimit` at 21 legs.
  - `CommitDraft` happy paths (`lockNow=false` → `OPEN`, `lockNow=true` → `LOCKED`), scope inference (`custom` game IDs
    vs. `full_week` for unlinked legs), auto-incremented default names (`Week 17`, `Week 17 #2`), and error paths (empty
    draft, kicked-off leg, duplicate name, non-member, non-draft).
  - Guard tests verifying `Finalize`, `Reopen`, `Vote`, `SetLegResult`, `SetPlaced`, and `AddMember` reject `DRAFT`
    slips with `ErrDraftNotCommitted`.
- **Web & end-to-end tests (`internal/web`):**
  - Full solo flow: solo `/groups/{id}/week` → `GET /slips/draft` → `/slips/{id}/pick` → add 6 legs across 3 games →
    verify dock/tray show `6 picks`, combined odds, `$10 profits $X`, and Save form → `POST /slips/{id}/commit` with
    `lock=1` → redirects to `/slips/{id}` in `LOCKED` export state with 6 legs and custom 3-game scope.
  - Discard flow (`POST /slips/{id}/discard`) removes the draft and returns to `/groups/{id}/week`.
  - Research `+ Add` flow (`GET /bets/add-sheet` → `POST /slips/draft/legs`) in a solo group with zero existing slips
    creates the draft and adds the pick in one tap.
  - Verify `GET /slips/{draftID}` redirects to `/slips/{draftID}/pick`, multiplayer groups are unaffected, and
    `versus_route_walk_test.go`, `engagement_test.go`, `engagement_templates_test.go`, and `client_timing_unit_test.go`
    pass.
- Run `go test -race ./...` and `golangci-lint run ./...`.

## Risks

- **Data loss during `slips` table rebuild in `0045_draft_slips.sql`.** Mitigated by toggling
  `PRAGMA foreign_keys = OFF` outside the transaction on a single `*sql.Conn`, never running `DELETE FROM slips`,
  running `PRAGMA foreign_key_check` before committing, and enforcing a migration test with populated child tables.
- **`DRAFT` slip leaking into Live, Reminders, Record Book, or Share.** Mitigated by filtering `status != 'DRAFT'` in
  every storage listing query, guarding `EnsureSlipShareToken` and `GET /slips/{id}`, and adding explicit exclusion
  assertions in DB and web tests.
- **Kicked-off leg sitting in a draft when the user hits Save.** Mitigated by checking every leg's game kickoff inside
  `CommitDraft` and returning a clear inline 422 message inside `#pick-tray` so the user can remove that leg in one tap
  and commit the rest.
- **Uncommitted single-player draft with 6+ legs reopened later.** Once committed, `legs_per_member` equals the leg
  count (up to 20). Manage slip settings should allow keeping `legs_per_member` up to 20 for Single-Player slips (or
  display the current count) so reopening and managing a 6-leg Single-Player slip never fails a `1..5` check.

## TODO

### Phase 1: Safe `slips` migration and `DRAFT` storage isolation

Complexity: high (requires foreign-key-safe single-connection SQLite table rebuild without triggering
`ON DELETE CASCADE` and auditing every slip query for `DRAFT` exclusion)

Risk: high (touches the core `slips` table with cascading foreign keys and queries used by reminders, Live, and Record
Book; mitigated by comprehensive child-preservation migration tests and per-query exclusion tests)

- [x] Extend `internal/db/migrate.go` to support foreign-key-off single-connection migrations with
      `PRAGMA foreign_key_check`, add `internal/db/migrations/0045_draft_slips.sql` widening `slips.legs_per_member` to
      `1..20`, and add a migration test proving all child table rows survive intact.
- [x] Add `SlipDraft`, `DraftSlipForWeek`, `FindOrCreateDraftSlip`, and `CommitDraftSlip` in `internal/db/slips.go`;
      exclude `DRAFT` slips from all listing, reminder, results-check, share-token, and Record Book queries; prune
      settled-week drafts in `PruneSettledWeeks` (`internal/db/games.go`); and update `docs/reference/schema.md`.

### Phase 2: Draft rules and commit/discard lifecycle in `internal/slips`

Complexity: medium (coordinates draft leg limits, notification suppression, custom game inference, and guards across
`rules.go`, `next.go`, and `manage.go`)

Risk: medium (a missed guard could let someone vote, grade, or trigger reminders on a draft; unit tests cover every
service method)

- [x] Allow `AddLeg`, `AddLegs`, `UpdateLeg`, and `DeleteLeg` on `SlipDraft` slips up to `MaxDraftLegs = 20` with zero
      push notifications, guard non-draft mutations with `ErrDraftNotCommitted`, and update `NextStep`
      (`internal/slips/next.go`) for `SlipDraft`, with unit tests.
- [x] Implement `Service.CommitDraft` (inferring `legs_per_member`, custom `slip_games`, and default name; enforcing
      kickoff checks; transitioning to `OPEN` or `LOCKED`) and `Service.DiscardDraft` in `internal/slips/rules.go`, with
      unit tests covering open/locked commits, duplicate names, empty drafts, and kicked-off legs.

### Phase 3: Draft-first pick board, solo week page, and Research entry points

Complexity: medium (spans `home.go`, `pick.go`, `slips.go`, `research.go`, templates, and engagement/timing allowlists)

Risk: medium (touches the main solo navigation, pick dock/tray, and Research add sheet; handler, template, and
engagement tests verify every route and button)

- [x] Add `GET /slips/draft`, `POST /slips/{id}/commit`, `POST /slips/{id}/discard`, and `GET /slips/{id}` draft
      redirect in `internal/web/slips.go` and `routes.go`; adapt `pick.go`, `pick.html`, `pick-dock`, and `pick-tray`
      for `SlipDraft` (unbounded pick count, live odds/payout preview, inline Save/Lock and Clear draft controls); and
      register routes/actions in `engagement.go` and `client_timing.go` with handler tests.
- [x] Wire solo group week pages (`internal/web/home.go`, `web/templates/week.html`) to lead with "+ Build a slip" and a
      "Resume draft" card when picks exist, add `POST /slips/draft/legs` and "+ Add to draft" in Research's
      `bet-add-sheet` (`internal/web/research.go`, `partials.html`), and update `docs/concepts/slips.md` and
      `docs/reference/routes.md` (plus add `Draft slip` to `GLOSSARY.md`).

## Reviews

- [x] Phase 1 review: agy@gemini-4-neon-medium
- [x] Phase 2 review: agy@gemini-4-neon-medium
- [x] Phase 3 review: agy@gemini-4-neon-medium
