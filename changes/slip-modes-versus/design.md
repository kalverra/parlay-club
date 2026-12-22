# Design: Slip modes and Versus parlays

## Key decisions

- **Approach:** Store `mode` (`coop` or `versus`) and Versus rule parameters (`chance_rule`, `chance_min_pct`,
  `chance_max_pct`) directly on `slips` and `group_slip_schedules`, derive **Single-Player** automatically as a display
  style for 1-person groups or 1-member Co-Op slips, enforce pick-time Hit chance bounds and pre-kickoff opponent
  redaction at the service and view seams, auto-lock valid complete entries at the slate's first kickoff for one
  simultaneous reveal, rank every Versus round with **The House** permanently on the leaderboard (ties among busted
  entries broken by longer combined odds on hit legs), and isolate Versus stats in a dedicated Record Book tab. Ruled
  out per-group modes (forces clubs to split groups), per-game staggered reveals (enables late-window peeking), and a
  separate entity outside `slips` (would duplicate schedules, pick board, export, live progress, and wagers).
- **Touches:** SQLite schema (`0041_slip_modes_versus.sql`), `internal/db` (slips, schedules, legs, record queries),
  `internal/slips` (display mode, Versus rules, auto-lock/reveal, House podium ranking, grading, `NextStep`, mutation
  service), `internal/board` (viewer-scoped signals and legal-pick filtering), `internal/push` and `internal/refresh`
  (pre-reveal privacy, auto-lock on grade/live, per-member placement line sync), `internal/record` (Co-Op isolation and
  Versus season standings), `internal/web` and `web/templates` (creation/schedules, mode styling, Versus lobby/live hub,
  pick board rules UX, share privacy, Record Book tabs), plus living docs. Must not change Co-Op slip behavior, Pick-Em,
  paid API credit budgets, or the advisory-only analyzer philosophy.
- **Done when:** A multi-person group can create one-off and recurring Co-Op or Versus slips with creator-chosen leg
  count and Hit chance constraints (per-leg, whole-ticket, or open); solo groups and 1-member slips automatically wear
  Single-Player styling; opponents cannot see each other's Versus picks on the hub, pick board, highlights, activity,
  push notifications, or `/s/{token}` before the slate's first kickoff; complete valid entries auto-lock and reveal
  together at first kickoff while incomplete players sit out; each player can export and log wagers for their own
  ticket; live and settled Versus leaderboards always place **The House** between cashers and busted entries with
  longer-odds tiebreaking; and the Record Book's `Versus` tab tracks Versus standings without altering Co-Op totals or
  Pick-Em.

## Context

Today every slip in `slips` represents a single shared ticket (`legs_per_member` 1–5) where all members contribute legs
to one parlay. Every downstream package assumes a single shared leg list per slip:

- `internal/slips/rules.go`: `AddLeg` emits `EventLegsAdded` with `Selection`, `Finalize` requires every slip member to
  finish before locking, `clearPlacedForEdit` clears every member's `placed_at`, and `gradeSlip` marks a slip `GRADED`
  as soon as any single leg is `LOST`.
- `internal/slips/next.go`: `NextStep` returns `waiting` or `finalize` based on whether every member has
  `legs_per_member` legs.
- `internal/web/slips.go`, `internal/web/pick.go`, `internal/web/export.go`, `internal/web/share.go`: load every leg on
  a slip for review, highlights, combo warnings, export, and public sharing.
- `internal/db/record.go` and `internal/record/service.go`: load every `GRADED` slip in a group and season into the
  single Parlays Record Book (and `SlumpNudge` / group overview record snapshot).
- `internal/refresh/leg_lines.go`: skips syncing line moves for an entire slip if any one member has `placed_at != nil`.

### Before

```mermaid
flowchart LR
  Slips["slips (shared only)"] --> Service["slips.Service<br/>all legs visible<br/>1 LOST grades slip"]
  Service --> Push["push.Service<br/>sends selection text"]
  Slips --> Board["pick board & export<br/>all slip legs"]
  Slips --> Share["GET /s/{token}<br/>all slip legs"]
  Slips --> Record["record.Service<br/>all GRADED slips -> Parlays"]
```

Invariants to preserve:

- **Single SQLite writer & single Cloud Run instance:** Auto-lock at kickoff must not rely on a new cron job or second
  process; it must work purely from the server clock plus idempotent state transitions on request, live, or grade reads.
- **Zero new paid API calls:** Hit-chance validation reads cached `odds` via `analyzer.FairProbResolver` (falling back
  to `parlay.ImpliedProb(leg.Odds)`).
- **Advisory analyzer:** Price tags, Parlay grade, and Red/Yellow/Green linter findings never block picks; only
  creator-configured Versus match rules (`legs_per_member`, `chance_rule`) gate Versus entry validity.

## Approach

### 1. Schema and storage (`internal/db/migrations/0041_slip_modes_versus.sql`, `internal/db/`)

Add non-destructive columns via `ALTER TABLE` (no table rebuild needed; existing rows default cleanly to Co-Op):

```sql
ALTER TABLE slips ADD COLUMN mode TEXT NOT NULL DEFAULT 'coop'
  CHECK (mode IN ('coop', 'versus'));
ALTER TABLE slips ADD COLUMN chance_rule TEXT NOT NULL DEFAULT 'none'
  CHECK (chance_rule IN ('none', 'per_leg', 'ticket'));
ALTER TABLE slips ADD COLUMN chance_min_pct INTEGER
  CHECK (chance_min_pct IS NULL OR (chance_min_pct BETWEEN 1 AND 99));
ALTER TABLE slips ADD COLUMN chance_max_pct INTEGER
  CHECK (chance_max_pct IS NULL OR (chance_max_pct BETWEEN 1 AND 99));

ALTER TABLE group_slip_schedules ADD COLUMN mode TEXT NOT NULL DEFAULT 'coop'
  CHECK (mode IN ('coop', 'versus'));
ALTER TABLE group_slip_schedules ADD COLUMN chance_rule TEXT NOT NULL DEFAULT 'none'
  CHECK (chance_rule IN ('none', 'per_leg', 'ticket'));
ALTER TABLE group_slip_schedules ADD COLUMN chance_min_pct INTEGER
  CHECK (chance_min_pct IS NULL OR (chance_min_pct BETWEEN 1 AND 99));
ALTER TABLE group_slip_schedules ADD COLUMN chance_max_pct INTEGER
  CHECK (chance_max_pct IS NULL OR (chance_max_pct BETWEEN 1 AND 99));

ALTER TABLE slip_members ADD COLUMN ready_at TEXT;
ALTER TABLE legs ADD COLUMN pick_hit_pct INTEGER
  CHECK (pick_hit_pct IS NULL OR (pick_hit_pct BETWEEN 1 AND 99));
```

Go types in `internal/db/slips.go` and `internal/db/schedules.go`:

- `type SlipMode string` with `SlipModeCoOp = "coop"` and `SlipModeVersus = "versus"` (`Valid()`, `IsVersus()`).
- `type ChanceRule string` with `ChanceRuleNone = "none"`, `ChanceRulePerLeg = "per_leg"`,
  `ChanceRuleTicket = "ticket"`.
- `type VersusRules struct { ChanceRule ChanceRule; MinPct *int; MaxPct *int }` with `Validate() error` (rejects
  `min > max`, rejects bounds outside `1..99`, requires at least one of min/max when `ChanceRule != ChanceRuleNone`, and
  clears bounds when `ChanceRuleNone` or `SlipModeCoOp`).
- Extend `db.Slip` and `db.GroupSlipSchedule` with `Mode SlipMode` and `Rules VersusRules`; extend `db.SlipMember` with
  `ReadyAt *time.Time`; extend `db.Leg` with `PickHitPct *int`.
- Add `CreateSlipWithOptions` (or pass `SlipCreateOptions{Mode, Rules, GameIDs}` while keeping `CreateSlip` defaulting
  to Co-Op for existing callers), `SetSlipMemberReady(ctx, slipID, userID, *time.Time)`, and
  `ClearSlipMemberPlaced(ctx, slipID, userID)` for per-member Versus edits.
- Keep `legs_per_member` within `1..5` (matching the existing `CHECK` constraint across `slips` and
  `group_slip_schedules`).

### 2. Mode presentation (`internal/slips/mode.go`)

`Single-Player` is strictly an automatic presentation mode, never stored in SQLite:

```go
type DisplayMode string

const (
    DisplayModeSinglePlayer DisplayMode = "single_player"
    DisplayModeCoOp         DisplayMode = "coop"
    DisplayModeVersus       DisplayMode = "versus"
)

func EffectiveDisplayMode(slip db.Slip, groupMemberCount, slipMemberCount int) DisplayMode
```

- If `slip.Mode == db.SlipModeVersus`, returns `DisplayModeVersus` (`Versus`).
- Otherwise (`coop`), if `groupMemberCount <= 1 || slipMemberCount <= 1`, returns `DisplayModeSinglePlayer`
  (`Single-Player`).
- Otherwise returns `DisplayModeCoOp` (`Co-Op`).

Solo groups (`len(groupMembers) <= 1`) do not see the Co-Op/Versus selector on `/slips/new` or recurring schedules.

### 3. Versus lifecycle, pick-time rules, and House ranking (`internal/slips/versus.go`)

```mermaid
stateDiagram-v2
  [*] --> Lobby: OPEN & now < FirstKickoff
  Lobby --> Lobby: Member adds/edits legal legs or toggles Ready
  Lobby --> Revealed: now >= FirstKickoff (auto-lock valid complete entries; incomplete -> DNS)
  Lobby --> Closed: now >= FirstKickoff & 0 valid complete entries
  Revealed --> Live: LOCKED & games in progress / pending legs
  Live --> Graded: All legs of all entered players settled (no PENDING/NEEDS_GRADING)
  Closed --> [*]
  Graded --> [*]
```

**Pick-time Hit chance validation (`ValidateVersusLegs`):**

- Uses `analyzer.NewFairProbResolver(odds).ForLegs(legs)` (falling back to `parlay.ImpliedProb(leg.Odds)`), rounded to
  whole percent `clamp(round(prob*100), 1, 99)`.
- When `slip.Rules.ChanceRule != db.ChanceRuleNone`, unpriced `OTHER` legs (`MarketType == "OTHER" && Odds == 0`) are
  rejected with `ErrVersusPricedPickRequired` so players cannot bypass the rule.
- **`per_leg`:** Checked on every `AddLeg`, `AddLegs`, and `UpdateLeg`. Each new/edited leg's `pick_hit_pct` must fall
  within `[MinPct, MaxPct]`, else `ErrChanceOutOfRange`.
- **`ticket`:** Legs `1 .. N-1` may be any chance. Once a mutation brings the player's entry to `N == LegsPerMember`
  legs (add, batch add, or edit at N legs), compute combined ticket probability `∏ (pick_hit_pct_i / 100.0)` (using
  stored `PickHitPct` on existing legs so line drift never invalidates earlier picks!), round to whole percent, and
  enforce `[MinPct, MaxPct]`, else `ErrTicketChanceOutOfRange`.
- **Presets** (UI helper in `internal/slips/versus.go`): *Open* (`none`), *Coin-Flip Duel* (`per_leg`, 40–60%),
  *No Heavy Chalk* (`per_leg`, max 55%), *Longshot Shootout* (`ticket`, 5–20%). Creators can pick a preset or enter
  custom min/max bounds.

**Reveal and auto-lock (`IsVersusRevealed`, `AutoLockVersusIfDue`):**

- `RevealTime(slip, games)` is `FirstKickoff(slip, games)` (the earliest kickoff among scoped games).
- `IsVersusRevealed(slip, games, now)` is `true` iff `slip.Mode != db.SlipModeVersus`, OR `slip.Status != db.SlipOpen`,
  OR a scoped first kickoff exists and `!now.Before(firstKickoff)`.
- Once `IsVersusRevealed` is true, `AddLeg`, `AddLegs`, `UpdateLeg`, `DeleteLeg`, `SetReady`, `AddMember`,
  `RemoveMember`, and `UpdateSlip` all reject edits with `ErrVersusLocked`—even before any background transition runs.
- `Service.AutoLockVersusIfDue(ctx, slipID)` runs idempotently inside a transaction whenever a Versus slip is loaded for
  page render, live refresh, or grading after `RevealTime`:
  - If `slip.Status != db.SlipOpen` or `now.Before(firstKickoff)`, returns nil.
  - Counts each member's valid complete entry (`len(memberLegs) == slip.LegsPerMember` and satisfies `slip.Rules`).
  - If at least one member has a valid complete entry, transitions `slips.status` to `LOCKED`, sets `ready_at` on
    auto-locked members that did not click Ready manually, writes one system activity entry
    (`"Kickoff reveal: N players locked in"`), and publishes `slip:{id}`.
  - If zero members completed a valid entry, leaves `slips.status = OPEN` so `NextStep` cleanly shows `StepClosed`.
- Manual `Finalize` and `Reopen` are disabled for Versus slips (`ErrVersusNoManualLock`): pre-kickoff players use
  per-member **Ready** (`POST /slips/{id}/ready`) and kickoff handles the simultaneous lock and reveal.

**Versus `NextStep` (`internal/slips/next.go`):**

- Add `StepReady` (`"ready"`, label `"Ready · Waiting for kickoff"`) for Versus members who have `legs_per_member` valid
  legs before `FirstKickoff` (whether they toggled Ready or are simply complete and waiting for auto-lock).
- Before `FirstKickoff`: non-member -> `StepJoin`; `< legs_per_member` legs -> `StepPick`; complete valid legs ->
  `StepReady` (never `StepWaiting` or `StepFinalize`, so one unfinished player never blocks another).
- At/after `FirstKickoff`: if `slip.Status == SlipGraded` -> `StepDone`; if 0 valid complete entries -> `StepClosed`;
  otherwise -> `StepLive` (the reveal has occurred and games are underway).

**Versus grading (`gradeSlip` in `internal/slips/rules.go`):**

- In Co-Op, `gradeSlip` is unchanged.
- In Versus, identify entered players (`len(playerLegs) == slip.LegsPerMember` and rules valid). Wait until
  **every leg of every entered player** has a decided result (`WON`, `LOST`, `PUSH`, or `VOID`) so busted players still
  finish accumulating legs hit for 2nd/3rd/4th place.
- Once all entered legs are decided: set `slips.status = GRADED` and `slips.result`:
  - `WON` if at least one entered player's ticket is `WON` (beat The House),
  - `PUSH` if no player won and every entered player pushed,
  - `LOST` if nobody cashed (The House took 1st place).
- Legs belonging to DNS (incomplete) members are ignored by Versus grading and rankings.

**House-anchored podium & live leaderboard (`RankVersus` in `internal/slips/versus.go`):**

```mermaid
flowchart TD
  Entries["Entered players (valid N legs)"] --> Split["Evaluate each player's ticket"]
  Split -->|"Ticket WON"| T1["Tier 1: Cashers<br/>sort: CombinedDecimal DESC"]
  Split -->|"Live & no LOST leg"| T2["Tier 2 (live only): Alive<br/>sort: LiveHitProb DESC"]
  T1 --> House["THE HOUSE (always present)"]
  T2 --> House
  House -->|"Ticket PUSH"| T3["Tier 3: Push"]
  T3 -->|"Ticket LOST"| T4["Tier 4: Busted<br/>sort: LegsHit DESC, HitDecimal DESC"]
  DNS["Incomplete members (< N legs)"] --> Separate["Rendered below as DNS (unranked)"]
```

- `RankVersus(members, legs, liveEvalByUser) VersusStandings` returns ordered `[]VersusStandingRow` (including one
  synthetic `IsHouse: true` row) plus `DNS []db.SlipMember`.
- **Rank numbers (standard competition ranking `1, 2, 2, 4`):**
  - Cashers rank `1..K` above The House, sorted by `CombinedDecimal` DESC (exact tie within `1e-9` shares rank).
  - During live play, Alive entries sit above The House sorted by `LiveHitProb` DESC (labeled `Alive`, no final podium
    rank until settled, or live rank ahead of The House).
  - **The House** gets rank `K + 1` on settled standings (so `1` whenever nobody cashes, `2` when one player cashes,
    etc.).
  - Pushed entries rank directly below The House (`K + 2`).
  - Busted entries rank below The House (and pushes), sorted by `LegsHit` DESC, then `HitDecimal` DESC
    (`parlay.CombinedOdds` across `WON` legs only; `1.0` when 0 legs hit). Equal `(LegsHit, HitDecimal)` share the same
    rank, ordered deterministically by `Name ASC, UserID ASC`.

### 4. Pre-reveal privacy boundary (every surface)

```mermaid
flowchart TD
  Check{"IsVersusRevealed(slip, games, now)?"}
  Check -->|"No (pre-kickoff)"| Viewer["Authenticated member"]
  Check -->|"No (pre-kickoff)"| Public["Public /s/{token}"]
  Viewer --> OwnOnly["Filter legs to userID == viewerID<br/>Hub · Board · Tray · Highlights · Export · Review"]
  Viewer --> Opponents["Opponents: name, avatar, pick count (X/N), Ready badge ONLY"]
  Viewer --> Activity["Activity: hide opponent leg add/edit/delete entries"]
  Public --> Redacted["Show rules, countdown, participant count/readiness ONLY<br/>Zero legs rendered"]
  Check -->|"Yes (at/after kickoff)"| Full["All entered tickets revealed<br/>Leaderboard + The House + expandable legs"]
```

Concrete guards across packages:

| Surface | Pre-reveal Versus behavior |
| --- | --- |
| `GET /slips/{id}`, `/panel` | Viewer sees their own full ticket (legs, analyzer review, export, wager, Ready toggle). Opponents show only mystery cards (`Picking 2/3` or `Ready ✓`). Activity feed filters out opponent leg mutations (`add`/`edit`/`delete`) while keeping joins and Ready events. Voting is disabled on Versus slips (`ErrVersusNoVotes`). |
| `GET /slips/{id}/pick`, `/tray`, `/dock`, `/highlights` | Filter `legs` strictly to `viewerID` before `board.ApplySignals`, `board.SelectHighlights`, `board.OptimizeParlays`, and `analyzer.ReviewSlip`. Highlights also filter candidate rows to `slip.Rules` (`per_leg` bounds) so suggestions are always legal. |
| `GET /slips/{id}/export` | Always scoped to `viewerID`'s own legs on Versus slips, and enabled pre-kickoff once `viewerID` has all `LegsPerMember` valid legs so players can place their bet before kickoff. `SetPlaced` and `clearPlacedForEdit` update only `actorID`'s own `placed_at`. |
| `GET /s/{token}` (`internal/web/share.go`) | Has no viewer; when `!IsVersusRevealed`, passes empty legs and renders a redacted Versus Lobby card (title, rules, countdown, player readiness counts). Once revealed, renders the full House leaderboard and tickets. |
| `internal/push/notify.go` | Suppresses `EventLegsAdded` and cross-member `EventSlipChangedAfterPlaced` on Versus slips so no opponent selection ever leaks via Web Push. `EventSlipGraded` uses Versus summary copy (`"Results are in for {slip}"`). |
| `internal/reminders/reminders.go` | Works with `NextStep`: reminds members still in `StepPick` at `start - 15m/5m/2m/1m` before slate kickoff, skipping players who already finished picking (`StepReady`). |
| `internal/refresh/leg_lines.go` | On Versus slips, checks `placed_at` per member (skipping only legs belonging to members who already marked placed), and preserves each leg's stored `pick_hit_pct`. |
| `internal/refresh/live_snapshots.go` | On Versus slips, skips pre-reveal open slips; once revealed, records per-leg live snapshots (so each player's legs get sparklines) without collapsing all players' legs into one bogus shared parlay probability. |

### 5. Web UI and routes (`internal/web/`, `web/templates/`)

**New routes:**

- `POST /slips/{id}/ready`: toggles `ready_at` for the acting member on an unrevealed Versus slip (requires complete
  valid legs to mark Ready; can un-ready before kickoff to keep editing).
- Existing routes extended cleanly:
  - `POST /slips` and `POST /groups/{id}/schedules` / `PUT /groups/{id}/schedules/{schedID}` accept `mode`,
    `chance_rule`, `chance_min_pct`, `chance_max_pct`.
  - `GET /record?mode=versus&season=` and `GET /record/members/{id}?mode=versus&season=`.

**Phone-first UI layout:**

- **Mode badges:** Every slip card on `/groups/{id}/week`, sibling switcher, and slip header carries a compact mode
  badge: `Single-Player`, `Co-Op`, or `Versus`. Single-Player slips drop multi-member waiting/nudge chrome.
- **Create slip / schedule (`/slips/new`):** For multi-person groups, shows a 2-option segmented toggle (**Co-Op** |
  **Versus**). Selecting **Versus** reveals preset chips (*Open*, *Coin-Flip 40–60%*, *No Heavy Chalk ≤55%*,
  *Longshot 5–20%*) plus the `chance_rule` selector (`Open` / `Per leg %` / `Whole ticket %`) and min/max `%` inputs.
- **Versus Lobby (pre-reveal hub):**
  1. Compact match header (`VERSUS` badge, slate scope, rule summary pill e.g. `3 legs · 40–60% per leg`, kickoff reveal
     countdown).
  2. **Your ticket card:** Your picks (`X of N`), Pick Board CTA, Analyzer tag strip, Ready toggle (`Mark Ready` /
     `Ready ✓`), and Export & Wager drawer once your N legs are complete.
  3. **Opponents strip:** Compact mystery cards per opponent (`Avatar · Name · 2/3 picked` or
     `Ready ✓ · Hidden until kickoff`).
- **Versus Live & Settled Hub (post-reveal):**
  1. Pinned **Leaderboard card**: Ranked rows for every entered player plus the highlighted **The House** row (`1st`
     when nobody cashes, or right below cashers). Each row shows rank, avatar, name, combined odds, status (`Cashed`,
     `Alive · 42%`, `Busted · 2/3 legs`), and a disclosure toggle.
  2. **Expandable player tickets:** Tapping a player row expands (or opens below) their full ticket with game cards,
     segmented live progress bars, leg sparklines, and grades (defaulting the viewer's own ticket open).
  3. Compact **Did not finish** note at the bottom for any DNS members, plus personal **My export & wager** collapsed
     below.
- **Versus Pick Board (`/slips/{id}/pick`):**
  - Displays a slim match-rules bar under the header (`Versus · 3 legs · 40–60% per leg`).
  - For `per_leg` rules, out-of-range options render muted with an `Outside rules` tag and disabled add control (with a
    `"Hide ineligible"` filter on by default on phones).
  - For `ticket` rules, the bottom dock and tray show the live combined Hit chance against the target band
    (`Ticket: 18% · Target 10–25% ✓`).

### 6. Versus Record Book (`internal/db/record.go`, `internal/record/`, `internal/web/record.go`)

```mermaid
flowchart LR
  DB["SQLite slips"] -->|"mode = 'coop'"| CoopRB["record.Service.LoadSeason<br/>Co-Op Record Book (unchanged)"]
  DB -->|"mode = 'versus'"| VersusRB["record.Service.LoadVersusSeason (NEW)<br/>pure record.BuildVersus"]
  PickEm["pickem_picks"] --> PickEmRB["record.Service.LoadPickEmSeason<br/>Pick-Em Record Book (unchanged)"]
  CoopRB --> UI["GET /record<br/>Co-Op | Versus | Pick-Em"]
  VersusRB --> UI
  PickEmRB --> UI
```

- **Strict Co-Op isolation:** Add `AND s.mode = 'coop'` to existing Co-Op Record Book queries
  (`GradedSlipsForGroupSeason`, `GradedLegsForGroupSeason`, `VotesForGroupSeason`, `RecordUsersForGroupSeason`,
  `WagersForGroupSeason`, `SeasonsForGroup`, `GradedSeasonsForGroup`) and `replay.LoadDataset` so Versus slips never
  contaminate Co-Op group record, Units P/L, Parlay Terrorist counts, slump nudges, or the group overview Co-Op
  snapshot.
- **Versus DB queries (`internal/db/record.go`):** `VersusSeasonsForGroup`, `GradedVersusSlipsForGroupSeason`,
  `GradedVersusLegsForGroupSeason`, `VersusRecordUsersForGroupSeason`, `VersusWagersForGroupSeason`.
- **Pure `record.BuildVersus` (`internal/record/versus.go`):**
  - Re-runs `slips.RankVersus` over each graded Versus slip's entered players to produce season aggregates:
    - **Group vs. House summary:** Total Versus matches, **Group beat The House** count (matches with ≥1 casher),
      **The House wins** count (matches where The House took 1st), total cashers.
    - **Member leaderboard:** Ranked by **1st-place finishes (Crowns)** DESC, then **Beat-the-House cashes** DESC, then
      **Versus Units P/L** DESC (flat `1u` per entered match: `+netProfit` on `WON`, `0` on `PUSH`, `-1u` on `LOST`),
      then **Avg legs hit** DESC. Also tracks **Podiums (top 3)**, **Matches entered**, **Legs hit / total**, and
      **Personal Dollar P/L** from logged Versus wagers.
    - **Graded Versus slips list (newest first):** Week, slip name, rules summary, winner name (or `The House`), and top
      3 podium pills, linking to `/slips/{id}`.
    - **Member Versus history (`GET /record/members/{id}?mode=versus&season=`):** Each entered Versus slip with the
      member's rank, `Beat The House` / `Lost to House` pill, legs hit, combined odds, and leg rows.
- **Tab toggle:** `GET /record` shows **Co-Op | Versus | Pick-Em** (`?mode=parlays` or omitted -> Co-Op, `?mode=versus`
  -> Versus, `?mode=pickem` -> Pick-Em). For 1-person groups with no Versus history, the Versus tab can stay hidden
  (just as empty Pick-Em does if gated, or show a clean empty state).

## Verification

- Standard suite: `go generate ./... && golangci-lint run ./... && go test -short -race ./...`
- **Schema & DB tests (`internal/db/`):** Fresh migration through `0041`, backfill defaults (`mode='coop'`,
  `chance_rule='none'`), Versus slip & schedule CRUD, `ready_at`, `pick_hit_pct`, and strict Co-Op vs. Versus isolation
  in all Record Book queries.
- **Versus rules & ranking tests (`internal/slips/`):**
  - `EffectiveDisplayMode`: solo group -> `Single-Player`, 1-member Co-Op slip -> `Single-Player`, 2+ Co-Op -> `Co-Op`,
    Versus -> `Versus`.
  - `ValidateVersusLegs`: `per_leg` rejects out-of-range legs and unpriced `OTHER`, `ticket` permits intermediate legs
    and enforces combined chance on the Nth leg, and stored `pick_hit_pct` stays valid after subsequent odds drift.
  - `RankVersus`: single casher beats The House (House = 2nd); two cashers rank by longest combined odds (House = 3rd);
    nobody cashes -> The House = 1st, busted players rank 2nd/3rd/4th by legs hit; equal legs hit breaks ties by longer
    combined odds across hit legs; exact ties share rank (`1, 2, 2, 4`); DNS members excluded from ranks.
  - `AutoLockVersusIfDue` & `gradeSlip`: kickoff auto-locks valid complete entries, marks incomplete members DNS, keeps
    Versus slip ungraded until all legs of all entered players settle (even after early bust), and sets final result
    (`WON` if any casher, `LOST` if The House took 1st).
- **Pre-reveal privacy integration tests (`internal/web/`, `internal/push/`):**
  - Before `FirstKickoff`, Player B requesting `/slips/{id}`, `/slips/{id}/panel`, `/slips/{id}/pick`, `/tray`,
    `/highlights`, `/export`, and unauthenticated `/s/{token}` receives zero occurrences of Player A's leg selections,
    players, or combo warnings.
  - Adding a leg on a Versus slip sends zero Web Push notifications containing the selection.
  - At/after `FirstKickoff`, edits return 422 (`ErrVersusLocked`), all valid entries reveal together on hub and share
    views, and incomplete players appear under DNS.
- **Record Book isolation tests (`internal/record/`, `internal/web/record_test.go`):**
  - Graded Versus slips never change Co-Op W-L, Units P/L, Parlay Terrorist badges, or slump nudges.
  - `GET /record?mode=versus` and `GET /record/members/{id}?mode=versus` render House wins, crowns, flat-unit P/L, and
    member slip history accurately.

## Risks

- **Pre-reveal pick leak across secondary endpoints:** Opponent picks could leak indirectly through board combo
  warnings, Best Fits highlight exclusions, activity feed lines, push notifications, or `/s/{token}`. Mitigate with a
  single `slips.VisibleLegsForViewer(slip, legs, games, viewerID, now)` helper used across every read path plus explicit
  negative-assertion privacy tests on every endpoint.
- **Co-Op regression in shared handlers and grading:** Branching `slips.Service`, `NextStep`, `exportView`, and
  `slipPageData` on `slip.Mode` could accidentally alter Co-Op locking, voting, or early-bust grading. Mitigate by
  keeping Co-Op paths unchanged when `!slip.Mode.IsVersus()` and running the entire existing test suite on every phase.
- **Clock boundary / lazy auto-lock edge cases:** If a user opens a Versus slip at `kickoff + 1s` before any refresh
  runs, SQLite may still say `OPEN`. Mitigate by deriving reveal and edit-lock purely from
  `IsVersusRevealed(slip, games, now)` while triggering idempotent `AutoLockVersusIfDue` on slip load, live refresh, and
  auto-grade.
- **Line drift invalidating a legal Versus entry:** If `syncUnplacedLegLines` or live odds change a leg's probability
  after picking, a player could be surprised at kickoff. Mitigate by storing `legs.pick_hit_pct` at pick time and
  evaluating Versus rules exclusively from `pick_hit_pct` once picked.
- **Record Book metric contamination:** Any query missing `s.mode = 'coop'` (including `replay.LoadDataset` or
  `SlumpNudge`) would mix Versus slips into Co-Op stats. Mitigate by auditing every query in `internal/db/record.go` and
  `internal/replay/` with explicit mixed-mode unit tests.

## TODO

### Phase 1: Schema, slip modes, and Versus domain engine

Complexity: high (Introduces the SQLite migration, mode and rule types across slips and schedules, pick-time hit-chance
validation, kickoff reveal/auto-lock state machine, Versus `NextStep`, House-anchored `RankVersus` podium math, and
all-entered-legs Versus grading.)

Risk: high (Modifies core `slips`, `group_slip_schedules`, `slip_members`, and `legs` tables and core slip grading
rules; strong unit and DB tests cover state transitions, while schema correctness underpins every later phase.)

- [x] Add migration `internal/db/migrations/0041_slip_modes_versus.sql` adding `mode`, `chance_rule`, `chance_min_pct`,
      `chance_max_pct` to `slips` and `group_slip_schedules`, `ready_at` to `slip_members`, and `pick_hit_pct` to
      `legs`, and extend `internal/db/slips.go`, `internal/db/schedules.go`, and `internal/db/legs.go` (CRUD, validation
      errors, `SetSlipMemberReady`, `ClearSlipMemberPlaced`) with DB tests and `docs/reference/schema.md` updates.
- [x] Add `internal/slips/mode.go` (`EffectiveDisplayMode` for automatic `Single-Player` vs. `Co-Op` vs. `Versus`) and
      `internal/slips/versus.go` (presets, pick-time Hit chance validation for `per_leg` and `ticket` rules,
      `RevealTime`, `IsVersusRevealed`, `VisibleLegsForViewer`, `RankVersus` with permanent **The House** row and
      longer-odds hit-leg tiebreakers), plus unit tests and new `Slip mode` and `Versus slip` entries in `GLOSSARY.md`.
- [x] Update `internal/slips/next.go` (`StepReady`, kickoff reveal/auto-lock transitions, non-blocking Versus states)
      and `gradeSlip` in `internal/slips/rules.go` (wait for all legs of all entered players on Versus slips before
      grading, setting `WON`/`LOST`/`PUSH` relative to The House) with comprehensive tests.

### Phase 2: Versus mutation service, pre-reveal privacy, and refresh/push safety

Complexity: high (Coordinates transactional pick-time Hit chance enforcement, kickoff edit lock and lazy
`AutoLockVersusIfDue`, per-member Ready and placement clearing, push notification suppression, and refresh auto-grade /
line-sync / live-snapshot interactions across four packages.)

Risk: high (Enforces the server-side privacy boundary and mutation invariants for Versus slips while preserving every
Co-Op mutation, push, reminder, and refresh contract.)

- [x] Extend `internal/slips/rules.go` (`AddLeg`, `AddLegs`, `UpdateLeg`, `DeleteLeg`, `SetReady`,
      `AutoLockVersusIfDue`, per-member `SetPlaced` and `clearPlacedForEdit`, rejecting `Vote`/`Finalize`/`Reopen` on
      Versus, and rejecting edits after `RevealTime`) and `EnsureWeekSlips` in `internal/slips/slips.go` (copying
      schedule `Mode` and `Rules`), with full service tests.
- [x] Update `internal/push/notify.go` (suppress `EventLegsAdded` and cross-member `EventSlipChangedAfterPlaced` on
      Versus; Versus copy for `EventSlipGraded`), `internal/refresh/grade.go` (auto-lock due Versus slips before
      grading), `internal/refresh/leg_lines.go` (per-member `placed_at` check preserving `pick_hit_pct`), and
      `internal/refresh/live_snapshots.go` (skip pre-reveal Versus slips, record per-leg snapshots post-reveal), with
      unit tests in each package.

### Phase 3: Slip creation, schedules, mode styling, and Versus pick board

Complexity: medium (Spans create-slip and recurring schedule forms, automatic Single-Player/Co-Op/Versus badges across
the week overview and slip header, and viewer-scoped pick board signals, legal-pick filtering, and ticket-chance dock
progress.)

Risk: medium (Touches shared slip-creation, schedule, and pick-board handlers and templates; handler tests verify HTML
and rule enforcement while phone-first layout density relies partially on visual check.)

- [x] Wire `mode`, `chance_rule`, `chance_min_pct`, and `chance_max_pct` (with one-tap rule presets) into slip creation
      (`internal/web/slips.go`, `web/templates/slip_manage.html` / new-slip form) and recurring schedules
      (`internal/web/schedules.go`, `web/templates/week.html`), hiding the Versus option for 1-person groups, and render
      automatic `Single-Player`, `Co-Op`, and `Versus` badges and streamlined Single-Player copy across week cards and
      slip headers, with handler tests.
- [x] Scope `internal/web/pick.go` and `internal/board/` highlights/signals/tray/dock strictly to `VisibleLegsForViewer`
      on Versus slips, filter/badge out-of-range options for `per_leg` rules (including Cleanest Builds / Best Fits),
      and show the live ticket Hit chance target indicator in the dock and tray for `ticket` rules, with board and
      handler privacy tests.

### Phase 4: Versus lobby, simultaneous reveal, live leaderboard, export, and public share

Complexity: high (Builds the two-phase Versus hub—pre-reveal lobby with personal export/wager/Ready and redacted
opponents, transitioning into the post-reveal live & settled leaderboard with The House line and expandable player
tickets—plus public share redaction and live progress evaluation per player.)

Risk: high (Core multi-player UX surface and public `/s/{token}` privacy boundary; every endpoint must enforce
pre-reveal redaction and cleanly handle SSE refreshes across the kickoff reveal transition.)

- [x] Implement the Versus pre-reveal lobby and `POST /slips/{id}/ready` in `internal/web/slips.go`,
      `internal/web/export.go`, and `web/templates/slip.html`: viewer's own editable ticket, personal pre-kickoff export
      and wager logging, Ready toggle, opponent mystery cards, filtered activity feed, and `AutoLockVersusIfDue` on slip
      load, with handler and pre-reveal privacy leak tests.
- [x] Implement the post-reveal Versus live and settled hub (pinned House-anchored leaderboard with per-player
      `progress.EvaluateSlip` live hit %, expandable per-player tickets with game cards and live bars, DNS section) and
      update `internal/web/share.go` + `web/templates/share.html` to redact pre-reveal Versus shares and render the
      revealed leaderboard post-kickoff, with handler tests.
- [x] Update `docs/concepts/slips.md`, `docs/concepts/groups.md`, and `docs/reference/routes.md` to document slip modes,
      Versus rules, kickoff reveal/auto-lock, `POST /slips/{id}/ready`, and share privacy.

### Phase 5: Versus Record Book and member history

Complexity: medium (Adds mode filtering to Record Book storage and replay to isolate Co-Op stats, implements pure
`record.BuildVersus` season aggregation over `slips.RankVersus`, and adds the `Versus` tab and member drilldown to the
Record Book UI.)

Risk: medium (Touches Record Book queries, replay caching, and group overview snapshots; mixed Co-Op + Versus tests
verify strict metric isolation and exact House/crown/unit math.)

- [x] Isolate Co-Op Record Book queries (`mode = 'coop'`) in `internal/db/record.go`, `internal/db/wagers.go`, and
      `internal/replay/replay.go`, add Versus Record Book queries, and implement pure `record.BuildVersus` plus
      `record.Service.LoadVersusSeason` in `internal/record/versus.go` and `internal/record/service.go`, with mixed-mode
      isolation tests.
- [x] Add the `Co-Op | Versus | Pick-Em` toggle (`?mode=versus`) to `internal/web/record.go`,
      `web/templates/record.html`, and `web/templates/record_member.html` (group vs. House summary, member Versus
      leaderboard with crowns/cashes/podiums/units/dollars, graded Versus slip list, and per-member Versus slip
      history), with handler tests and updates to `docs/concepts/record-book.md` and `docs/reference/routes.md`.

## Reviews

- [x] Phase 1 review: agy@gemini-4-neon-medium
- [x] Phase 2 review: agy@gemini-4-neon-medium
- [x] Phase 3 review: agy@gemini-4-neon-medium
- [x] Phase 4 review: agy@gemini-4-neon-medium
- [x] Phase 5 review: agy@gemini-4-neon-medium
