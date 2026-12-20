# Design: Pick-Em mode for straight-up weekly game picks

## Key decisions

- **Approach:** Build Pick-Em as a dedicated vertical slice alongside shared parlay slips: a `pickem_picks` SQLite
  table, a pure `internal/pickem` package for kickoff-lock rules, grading, and season stats, a phone-first `/pickem`
  picking screen powered by existing cached game lines and weather, a **Parlays | Pick-Em** toggle on `/record`, and an
  explicit opt-in `POST /pickem/to-slip` bridge that turns chosen upcoming picks into a one-off custom slip. Reusing
  `slips` and `legs` with a Pick-Em flag was ruled out because slips carry leg caps, group-wide finalization, combined
  odds, export, and Record Book payout accounting that do not apply to casual straight-up picks.
- **Touches:** `internal/db` (migration `0040_pickem.sql` and `pickem.go`), `internal/pickem` (new package),
  `internal/refresh/grade.go` (auto-grade pending Pick-Em picks on `FINAL` games), `internal/web` (`page.go`,
  `routes.go`, `home.go`, `record.go`, new `pickem.go`), `web/templates` (`pickem.html`, `week.html`, `record.html`,
  `record_member.html`), `GLOSSARY.md`, and `docs/` (`concepts/pick-em.md`, `concepts/record-book.md`,
  `reference/routes.md`, `reference/schema.md`). Existing parlay slip math, analyzer grading, replay cache, live
  progress, parlay Record Book stats, and metered odds sync paths must not change.
- **Done when:** A group member can open `/pickem` on a phone, see cached spread/total/moneyline and weather on every
  game card, tap to pick/switch/clear straight-up winners with instant HTMX swaps, see picks lock per game at kickoff
  and reveal groupmates' picks, watch `FINAL` games auto-grade picks with zero external API calls, track season
  standings and streaks under `/record?mode=pickem`, and optionally turn 1–5 upcoming picks into an open parlay slip
  without affecting casual play.

## Context

Sunday Parlay Club stores global NFL schedule, venue/weather, live score, and odds data in SQLite (`weeks`, `games`,
`odds`), while scoping group play by `group_id` via `groups.Scope`. Free sources (ESPN scoreboard, Open-Meteo weather,
auto-grading) refresh in the background via `internal/refresh` on authenticated full-page `GET`s; metered odds calls run
only on game-day pre-fill and slip pick-time views.

Today, every user pick flows through `slips` and `legs`, which couple picking to a shared group ticket, a per-member leg
cap, `LOCKED` finalization, sportsbook export, and unit/dollar Record Book accounting.

### Before

```mermaid
flowchart LR
  subgraph Global["Global SQLite tables"]
    Weeks["weeks & games<br/>(scores, status, weather)"]
    Odds["odds<br/>(spread, total, ML, props)"]
  end

  subgraph Refresh["internal/refresh"]
    Grade["gradeSource / syncGrade"]
  end

  subgraph Parlays["Group-scoped Parlays"]
    Slips["slips & legs"]
    Rec["internal/record<br/>GET /record"]
  end

  Weeks --> Grade
  Grade -->|"AutoGradeLegs"| Slips
  Weeks --> Slips
  Odds --> Slips
  Slips --> Rec
```

Key constraints to respect:

- **Zero extra metered API spend:** Pick-Em must read cached `games` and `odds` from SQLite only. It never calls
  `KickPickLines`, `KickPickGame`, or `KickGameProps`.
- **Single instance & SQLite:** All state lives in SQLite; write transactions stay short and deterministic.
- **Group boundary:** Every Pick-Em query and mutation requires membership in the active group resolved by
  `groups.Scope`.
- **Clock injection:** Kickoff-lock checks must use `deps.now()` (not `time.Now()` directly) so the Sunday sandbox's
  frozen scenario clock behaves consistently across picking, locking, and reveal.

## Approach

### After

```mermaid
flowchart LR
  subgraph Global["Global SQLite tables"]
    Weeks["weeks & games<br/>(scores, status, weather)"]
    Odds["odds<br/>(cached game lines)"]
  end

  subgraph Refresh["internal/refresh"]
    Grade["gradeSource / syncGrade"]
  end

  subgraph Parlays["Group-scoped Parlays"]
    Slips["slips & legs"]
    ParlayRec["GET /record<br/>(mode=parlays)"]
  end

  subgraph PickEm["Group-scoped Pick-Em (new)"]
    Picks["pickem_picks"]
    PickUI["GET /pickem<br/>PUT/DELETE /pickem/picks"]
    PickRec["GET /record?mode=pickem"]
  end

  Weeks --> Grade
  Grade -->|"AutoGradeLegs"| Slips
  Grade -->|"GradePickEmPicks"| Picks
  Weeks --> PickUI
  Odds -->|"read-only lines"| PickUI
  PickUI --> Picks
  PickUI -. "opt-in: POST /pickem/to-slip" .-> Slips
  Slips --> ParlayRec
  Picks --> PickRec
```

### Data model

Migration `0040_pickem.sql` adds one table, `pickem_picks`, scoped to `(group_id, game_id, user_id)`:

```mermaid
erDiagram
  groups ||--o{ pickem_picks : scopes
  weeks ||--o{ pickem_picks : contains
  games ||--o{ pickem_picks : targets
  users ||--o{ pickem_picks : authors

  pickem_picks {
    int id PK
    int group_id FK
    int week_id FK
    text game_id FK
    int user_id FK
    text picked_team "ESPN abbr: home_team or away_team"
    text result "PENDING | WON | LOST | PUSH"
    text created_at "RFC3339 UTC"
    text updated_at "RFC3339 UTC"
  }
```

- Unique constraint: `UNIQUE (group_id, game_id, user_id)` so each member has at most one pick per game in a group.
  Upserting switches the pick in place; deleting clears it.
- Indexes: `(group_id, week_id)` for weekly slate rendering and `(group_id, result)` for season Record Book queries.
- `result` reuses the existing `PENDING`, `WON`, `LOST`, and `PUSH` values (`parlay.Result`).

### Pick lifecycle and auto-grading

```mermaid
stateDiagram-v2
  [*] --> Open: before game.Kickoff & SCHEDULED
  Open --> Open: tap team to pick, switch, or clear
  Open --> Locked: now >= game.Kickoff or status != SCHEDULED
  Locked --> Graded: game.Status == FINAL (syncGrade)
  Graded --> [*]
```

- **Kickoff lock (`internal/pickem`):** A pick is editable only when `game.Status == db.GameScheduled` and
  `now.Before(game.Kickoff)`. Mutations after kickoff return `ErrPickLocked` (mapped to HTTP 409 Conflict).
- **Group pick visibility:** Before a game locks, a card shows only the viewer's own selection and a neutral count of
  how many group members have picked (`"3 picked"`), avoiding copycat picks. Once the game locks (`!now.Before(Kickoff)`
  or `LIVE`/`FINAL`), the card reveals which group members picked Away vs. Home.
- **Auto-grading (`internal/refresh/grade.go`):** `gradeSource.due` checks both `PendingLegsOnFinalGames` and
  `PendingPickEmOnFinalGames`. `syncGrade` grades pending Pick-Em picks directly from `games.home_score` and
  `games.away_score` (no ESPN box score fetch needed): higher score wins (`WON` / `LOST`), equal scores grade `PUSH`.
  `GradePickEmPicks` updates only `PENDING` rows in a single transaction.

### Picking UX and cached context

- **Navigation:** Add `TabPickEm` (`"Pick-Em"`, `/pickem`) to `navTabs` in `internal/web/page.go` (5 bottom-bar tabs:
  `Groups`, `This week`, `Pick-Em`, `Research`, `Record Book`). Also add a compact Pick-Em status card on
  `/groups/{id}/week` showing the viewer's pick count for the active week (`"6 of 15 picked"` or
  `"Make your Week 9 picks"`) with a direct link to `/pickem`.
- **Routes (`internal/web/pickem.go`):**
  - `GET /pickem?week={id}` — resolves the active week (requested `?week=`, else first upcoming week, else latest week),
    loads the week's games, cached `OddsForWeek`, and the group's `pickem_picks`. Renders `web/templates/pickem.html`.
  - `PUT /pickem/picks` — form fields `game_id` and `team`; validates membership, game existence, team matches
    `AwayTeam` or `HomeTeam`, and game is unlocked; upserts the pick and returns the updated single matchup card partial
    plus an out-of-band progress strip update (`hx-swap-oob`) when called via HTMX (or 303 redirect to `/pickem?week=`
    for non-HTMX).
  - `DELETE /pickem/picks/{gameID}` — validates membership and unlocked game, deletes the viewer's pick, and returns the
    updated card partial + OOB progress strip (or 303 redirect).
- **Inline game lines and weather:** Reuse `board.BuildDualBook` (or a thin helper over cached `OddsForWeek`) to extract
  each game's spread, total, and moneyline (`board.GameLines`), and reuse `gameWeatherSummary` from
  `internal/web/pick.go` for the dome/temperature/wind badge. When odds have not synced yet, the card still renders and
  stays pickable, simply omitting the line strip.

### Season tracking in the Record Book

```mermaid
sequenceDiagram
  participant User
  participant Web as internal/web/record.go
  participant Store as internal/db
  participant PickEm as internal/pickem

  User->>Web: GET /record?mode=pickem&season=2026
  Web->>Store: PickEmSeasonsForGroup, PickEmPicksForGroupSeason, Users
  Web->>PickEm: BuildRecord(picks, games, users)
  PickEm-->>Web: GroupTotals, Leaderboard, WeeklyRows
  Web-->>User: Render record.html (Pick-Em view)
```

- `GET /record` and `GET /record/members/{id}` gain an optional `?mode=pickem` query parameter (defaulting to
  `parlays`). A top segmented control switches between **Parlays** and **Pick-Em** while keeping `?season=`.
- `internal/pickem.BuildRecord` is pure (no DB or clock):
  - Considers graded picks (`WON`, `LOST`, `PUSH`) for the active group and season.
  - Computes group-wide accuracy, per-member leaderboard (`Wins`, `Losses`, `Pushes`, `WinPct`, `WeeksPlayed`,
    `CurrentStreak`, `LongestWin`, `LongestLoss`), and weekly group breakdown (week label, member records, top picker).
  - Qualification threshold matches Record Book conventions (e.g. minimum 6 decided picks before ranking by `WinPct`,
    unqualified members sorted below by wins then name).
  - `GET /record/members/{id}?mode=pickem&season=` lists that member's graded Pick-Em picks grouped newest week first,
    with team logos, final scores, and `WON`/`LOST`/`PUSH` pills.

### Optional betting hand-off (`POST /pickem/to-slip`)

- On `/pickem`, when the viewer has at least 1 upcoming (unlocked) pick, a secondary button
  (**"Build a parlay slip from picks"**) opens a `<dialog>` listing their upcoming Pick-Em picks with checkboxes
  (pre-selecting up to 5, or letting them check 1–5).
- Submitting `POST /pickem/to-slip` with `week_id` and `game_id[]`:
  1. Validates 1–5 selected games, all belonging to the viewer's upcoming unlocked Pick-Em picks in the active group and
     week.
  2. Creates an `OPEN` one-off custom slip (`SlateScopeCustom`, `legs_per_member = len(selected)`, viewer as member) via
     `Store.CreateSlipWithGames`, named e.g. `"Week N Pick-Em"` (with `#2`, `#3` suffix if taken).
  3. Builds one `ML` leg per selected game using the viewer's cached home-book (or consensus) moneyline price from
     `OddsForWeek` (falling back to `-110` when no cached ML exists) and inserts them via `slips.Service.AddLegs`.
  4. Redirects `303 See Other` to `/slips/{newSlipID}`.
- Normal Pick-Em picking, locking, grading, and Record Book tracking never touch `slips`, `legs`, or `wagers`.

## Verification

- Standard unit, race, and lint checks: `go test -race ./...` and `golangci-lint run ./...`.
- **Store & grading integration:** Migration `0040_pickem.sql` applies cleanly on fresh and migrated SQLite databases;
  upserting, switching, and deleting picks respects `(group_id, game_id, user_id)` uniqueness; `syncGrade` grades `WON`,
  `LOST`, and tied `PUSH` picks on `FINAL` games without issuing any HTTP calls and leaves `SCHEDULED`/`LIVE` picks
  `PENDING`.
- **Kickoff-lock & group isolation:** Attempting `PUT /pickem/picks` or `DELETE /pickem/picks/{gameID}` on a game at or
  past `deps.now()` returns 409; non-members cannot read or mutate another group's picks; before kickoff, groupmates'
  team choices are hidden in rendered HTML and revealed once kickoff passes.
- **Zero metered API spend:** Opening `GET /pickem`, tapping picks, and viewing `/record?mode=pickem` invoke zero
  `Refresher` odds methods (`KickPickLines`, `KickPickGame`, `KickGameProps`).
- **Record Book separation:** Graded Pick-Em picks appear in `/record?mode=pickem` and
  `/record/members/{id}?mode=pickem` with accurate win%, streaks, and weekly totals while leaving `/record` (parlays)
  totals, units, and tags completely unchanged.
- **Optional slip hand-off:** `POST /pickem/to-slip` with 2 upcoming picks creates a custom `OPEN` slip with 2 `ML` legs
  and redirects to `/slips/{id}`; submitting 0 games, >5 games, or a kicked-off game returns 422 and creates no slip.

## Risks

- **Clock drift or sandbox mismatch:** If any Pick-Em handler calls `time.Now()` instead of `deps.now()`, sandbox mode
  will lock or unlock the wrong games. Mitigated by passing `deps.now()` into all lock checks and testing with a fixed
  clock.
- **SQLite write contention during Sunday kickoff rush:** Rapid taps across games write one row per tap. Keeping
  `UpsertPickEmPick` a single-statement `INSERT ... ON CONFLICT DO UPDATE` and avoiding extra queries inside the write
  transaction keeps write locks sub-millisecond.
- **Bottom-bar crowding on small phones:** Adding a 5th bottom-bar tab (`Pick-Em`) narrows each label on 320px–375px
  screens. Mitigated by keeping the label short (`Pick-Em`) and checking layout classes (`text-[11px] px-1`) match
  existing tabs.
- **Duplicate slip name on repeated hand-off:** Tapping "Build a parlay slip" twice in the same week would violate
  `UNIQUE (group_id, week_id, name)` if the name is static. Mitigated by reusing the existing unique-name suffix helper
  (`Week N Pick-Em`, `Week N Pick-Em #2`).

## TODO

### Phase 1: Pick-Em storage, rules, and auto-grading

Complexity: low (pattern-following SQLite migration, store CRUD, pure grading logic, and hooking into the existing
`gradeSource` path)

Risk: medium (adds a persistent SQLite table and modifies `refresh.syncGrade`, though isolated from parlay tables and
verified by store and refresh tests)

- [x] Add migration `internal/db/migrations/0039_pickem.sql` (`pickem_picks` table and indexes) and
      `internal/db/pickem.go` store methods (`UpsertPickEmPick`, `DeletePickEmPick`, `PickEmPicksForGroupWeek`,
      `PickEmPicksForGroupSeason`, `PickEmSeasonsForGroup`, `PendingPickEmOnFinalGames`, `GradePickEmPicks`) with store
      tests. Update `docs/reference/schema.md`.
- [x] Create `internal/pickem` with pure kickoff-lock checks (`CanEdit`, `ErrPickLocked`) and straight-up grading
  (`GradePick`), and extend `internal/refresh/grade.go` (`gradeSource` / `syncGrade`) to auto-grade pending
  `pickem_picks` on `FINAL` games with zero external API calls, covered by unit and refresh tests.

### Phase 2: Phone-first Pick-Em slate and instant picking

Complexity: medium (coordinates cached game lines, weather badges, HTMX single-card swaps, kickoff-lock enforcement,
post-kickoff group pick reveal, and navigation)

Risk: medium (introduces new interactive HTML/HTMX routes and access/lock boundaries whose visual layout is only
partially exercised by handler tests)

- [x] Add `TabPickEm` (`Pick-Em`, `/pickem`) to `internal/web/page.go` and implement `internal/web/pickem.go` +
      `web/templates/pickem.html` for `GET /pickem`, `PUT /pickem/picks`, and `DELETE /pickem/picks/{gameID}` with
      inline cached game lines, weather badges, one-tap Away/Home selection, per-game kickoff lock, post-kickoff group
      pick reveals, and zero odds API calls, with handler tests.
- [x] Add a compact Pick-Em summary card to `/groups/{id}/week` (`internal/web/home.go`, `web/templates/week.html`)
  linking to `/pickem`, with overview handler tests. Add `Pick-Em` to `GLOSSARY.md` and document the flow in
  `docs/concepts/pick-em.md` and `docs/reference/routes.md`.

### Phase 3: Pick-Em season tracking in the Record Book

Complexity: medium (pure season leaderboard, streak, and weekly aggregation in `internal/pickem` integrated into
`/record` and `/record/members/{id}` without altering parlay views)

Risk: low (read-only queries and pure aggregation with thorough unit and handler tests; parlay Record Book calculations
remain untouched)

- [x] Implement pure `pickem.BuildRecord` in `internal/pickem` computing group totals, member leaderboard (`Wins`,
  `Losses`, `Pushes`, `WinPct`, streaks, weeks played), weekly breakdowns, and per-member pick history, with
  table-driven unit tests.
- [x] Add a **Parlays | Pick-Em** toggle (`?mode=pickem`) to `GET /record` and `GET /record/members/{id}`
  (`internal/web/record.go`, `web/templates/record.html`, `web/templates/record_member.html`) and link to it from
  `/pickem`, with handler tests verifying parlay Record Book isolation. Update `docs/concepts/record-book.md`.

### Phase 4: Optional betting hand-off to parlay slips

Complexity: medium (bridges upcoming Pick-Em picks into `CreateSlipWithGames` and `slips.Service.AddLegs` using cached
ML odds while keeping betting opt-in)

Risk: medium (writes to `slips` and `legs` tables via the slip service; edge cases around kicked-off games, leg caps,
and duplicate slip names require handler integration tests)

- [x] Add the opt-in **"Build parlay slip"** dialog on `/pickem` and `POST /pickem/to-slip` in `internal/web/pickem.go`
      to create an `OPEN` one-off custom slip with `ML` legs for 1–5 selected upcoming Pick-Em picks priced from cached
      odds (defaulting to `-110` when unpriced) and redirect to `/slips/{id}`, with handler tests for valid creation,
      duplicate naming, kicked-off game rejection, and invalid counts. Update `docs/concepts/pick-em.md` and
      `docs/reference/routes.md`.

## Reviews

- [ ] Final review: agy@gemini-4-neon-medium ||||||| ed4e4afd8f0b8c76eda78c98076bd720909dc644 =======
- **Touches:** `internal/db` (migration `0039_pickem.sql` and `pickem.go`), `internal/pickem` (new package),
  `internal/refresh/grade.go` (auto-grade pending Pick-Em picks on `FINAL` games), `internal/web` (`page.go`,
  `routes.go`, `home.go`, `record.go`, new `pickem.go`), `web/templates` (`pickem.html`, `week.html`, `record.html`,
  `record_member.html`), `GLOSSARY.md`, and `docs/` (`concepts/pick-em.md`, `concepts/record-book.md`,
  `reference/routes.md`, `reference/schema.md`). Existing parlay slip math, analyzer grading, replay cache, live
  progress, parlay Record Book stats, and metered odds sync paths must not change.
- **Done when:** A group member can open `/pickem` on a phone, see cached spread/total/moneyline and weather on every
  game card, tap to pick/switch/clear straight-up winners with instant HTMX swaps, see picks lock per game at kickoff
  and reveal groupmates' picks, watch `FINAL` games auto-grade picks with zero external API calls, track season
  standings and streaks under `/record?mode=pickem`, and optionally turn 1–5 upcoming picks into an open parlay slip
  without affecting casual play.
