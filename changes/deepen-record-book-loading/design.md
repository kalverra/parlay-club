# Design: Deepen Record Book season loading and Process vs. Outcome

## Key decisions

- **Approach:** Add a store-backed `record.Service` in `internal/record` that owns season resolution, parlay season
  loading, `replay.Cache` lookups, Pick-Em season loading (backed by a single-query `PickEmUsersForGroupSeason` store
  method), precomputed member bet history (with sole-killer and Process vs. Outcome already computed), slump-nudge
  building, and single-slip Process vs. Outcome. Keep pure `record.Build` and `record.BuildTransparency` exported and
  unchanged so database-free unit tests stay intact.
- **Touches:** `internal/db` (add `PickEmUsersForGroupSeason`), `internal/record` (add `Service`, report types, shared
  sole-killer helper, and store-backed tests), and `internal/web` (wire `*record.Service` into `Dependencies` /
  `slipHandlers`, remove `loadRecordSeasonData`, `loadPickEmRecordSeasonData`, `loadRecordGrades`,
  `toRecordSlipsAndLegs`, `buildRecordBook`, `soleKillerLeg`, and inline losing-streak scanning from `record.go` and
  `slips.go`). HTTP routes, templates, view models, and `replay.Cache` invalidation wiring must not change.
- **Done when:** `internal/web` has zero direct calls to `ReplayCache.GetOrCompute`, zero `db.*` to `record.*` struct
  translators, no `soleKillerLeg` helper, no N+1 `UserByID` loop in Pick-Em loading, and all parlay Record Book, Pick-Em
  Record Book, member history, slump-nudge, and Process vs. Outcome behaviors pass unchanged.

## Context

`internal/record` currently holds only pure functions (`Build`, `BuildTransparency`, tag evaluation) and imports
`internal/analyzer`, `internal/parlay`, and `internal/replay`. None of `internal/db`, `internal/replay`,
`internal/pickem`, or `internal/analyzer` import `internal/record`, so `internal/record` can import `internal/db` and
`internal/pickem` with zero import cycles.

Today, `internal/web/record.go` and `internal/web/slips.go` shoulder all store orchestration and replay wiring:

- `loadRecordSeasonData` executes seven `db.Store` queries (`SeasonsForGroup`, `GradedSeasonsForGroup`, optional
  `LatestWeek`, `GradedSlipsForGroupSeason`, `GradedLegsForGroupSeason`, `RecordUsersForGroupSeason`,
  `WagersForGroupSeason`, `VotesForGroupSeason`), calls `ReplayCache.GetOrCompute`, translates into `record.Slip`,
  `record.Leg`, `record.Member`, and `record.Wager` via `toRecordSlipsAndLegs` and `buildRecordBook`, and calls
  `record.BuildTransparency`.
- `buildMemberBets` and `buildRecordSlips` re-scan `loaded.slips` and `loaded.legs` in reverse order, re-run
  `analyzer.ClassifyProcessResult`, and call a duplicate `soleKillerLeg` helper that mirrors the terrorist-count check
  in `internal/record/record.go`.
- `loadPickEmRecordSeasonData` loads `Members` and then calls `Store.UserByID` inside a loop over picks for any former
  member not in `group_members`, creating an N+1 query pattern.
- `internal/web/slips.go` duplicates season-slip loading and `ReplayCache.GetOrCompute` in `loadSlumpNudge` (with an
  inline losing-streak scan and `LegsForSlips` fetch) and `slipProcessOutcome`.

### Before

```mermaid
flowchart TD
  WREC["internal/web/record.go<br/>loadRecordSeasonData, toRecordSlipsAndLegs<br/>buildRecordBook, soleKillerLeg"]
  DB["internal/db.Store<br/>7 parlay queries + N+1 UserByID"]
  WREC --> DB
  WREC --> RC["internal/replay.Cache"]
  WREC --> REC["internal/record<br/>Build, BuildTransparency"]
  WREC --> PE["internal/pickem<br/>BuildRecord"]
  WSLIP["internal/web/slips.go<br/>loadSlumpNudge<br/>slipProcessOutcome"] --> DB
  WSLIP --> RC
  WSLIP --> ANZ["internal/analyzer<br/>BuildSlumpNudge<br/>ClassifyProcessResult"]
```

## Approach

### Package dependencies and cycle check

`internal/record` imports `internal/analyzer`, `internal/db`, `internal/parlay`, `internal/pickem`, and
`internal/replay`. Checked against existing imports:

- `internal/db` imports `internal/parlay` only.
- `internal/replay` imports `internal/analyzer`, `internal/db`, `internal/parlay`.
- `internal/pickem` imports `internal/db`, `internal/parlay`.
- `internal/analyzer` imports `internal/parlay`.

No package in this set imports `internal/record`. The dependency graph remains strictly acyclic.

### After

```mermaid
flowchart TD
  WREC["internal/web/record.go<br/>HTTP param parsing +<br/>view-model formatting"] --> RSVC["internal/record.Service"]
  WSLIP["internal/web/slips.go<br/>HTTP view wiring"] --> RSVC
  RSVC --> DB["internal/db.Store<br/>+ PickEmUsersForGroupSeason"]
  RSVC --> RC["internal/replay.Cache"]
  RSVC --> RPURE["internal/record<br/>Build, BuildTransparency,<br/>soleKillerLegID"]
  RSVC --> PE["internal/pickem<br/>BuildRecord"]
  RSVC --> ANZ["internal/analyzer<br/>BuildSlumpNudge<br/>ClassifyProcessResult"]
```

### Database addition (`internal/db/pickem.go`)

Add `PickEmUsersForGroupSeason(ctx context.Context, groupID int64, season int) ([]User, error)` matching
`RecordUsersForGroupSeason` in `internal/db/record.go`:

```sql
SELECT u.id, u.name, u.avatar_color, u.home_book, u.active, u.email, u.picture_url
FROM users u
WHERE u.id IN (
    SELECT user_id FROM group_members WHERE group_id = ?
    UNION
    SELECT p.user_id
    FROM pickem_picks p
    JOIN weeks wk ON wk.id = p.week_id
    WHERE p.group_id = ? AND wk.season = ?
)
ORDER BY u.id
```

This fetches all current group members plus any departed member who made a Pick-Em pick in `season` in a single query,
eliminating the N+1 `UserByID` loop.

### `internal/record/service.go` types and methods

Keep `Build`, `BuildTransparency`, and their input/output structs exported and unchanged. Update the package comment in
`internal/record/record.go` to note that the package provides both the pure aggregation core and the store-backed
`Service`.

Extract one unexported helper `soleKillerLegID(result parlay.Result, legs []Leg) int64` (or a generic/shared helper over
`parlay.Result` + leg ID/userID) so `accumulateSlips` (terrorist count) and `SeasonReport.MemberBets` share the exact
same sole-killer rule: a `LOST` slip with exactly one `LOST` leg.

```go
type Service struct {
    store  *db.Store
    cache  *replay.Cache
    logger zerolog.Logger
    now    func() time.Time
}

func New(store *db.Store, cache *replay.Cache, logger zerolog.Logger, now func() time.Time) *Service
```

`New` defaults `now` to `time.Now` when nil. If `cache` is nil, replay-grade lookups return empty `replay.RecordGrades`
without error (matching current behavior when `ReplayCache` is nil). If `cache.GetOrCompute` returns an error, `Service`
logs a warning via `logger` and returns empty `replay.RecordGrades` so a replay failure degrades gracefully to ungraded
output instead of failing the page.

#### Report types

```go
type SeasonReport struct {
    Season       int
    AllSeasons   []int
    Users        []db.User
    Book         Book
    Transparency TransparencySummary
    Slips        []SlipEntry // newest-first
    // unexported pre-indexed data for MemberBets(userID)
    memberBets map[int64][]MemberBet
}

type SlipEntry struct {
    Slip           db.Slip
    Week           db.Week
    ParlayGrade    string
    ProcessOutcome analyzer.ProcessOutcome
}

type MemberBet struct {
    Week               db.Week
    Slip               db.Slip
    SlipGrade          string
    SlipProcessOutcome analyzer.ProcessOutcome
    Leg                db.Leg
    LegGrade           string
    SoleKiller         bool
    NetVotes           int
}

type PickEmSeasonReport struct {
    Season     int
    AllSeasons []int
    Users      []db.User
    Record     pickem.Record
}
```

#### Service methods

1. `LoadSeason(ctx context.Context, groupID int64, requestedSeason int) (SeasonReport, error)`:
   - Loads `allSeasons` (`SeasonsForGroup`) and `gradedSeasons` (`GradedSeasonsForGroup`).
   - Resolves `season` via `resolveSeason(ctx, requestedSeason, allSeasons, gradedSeasons)`: uses `requestedSeason` if
     `> 0`, else `gradedSeasons[0]`, else `allSeasons[0]`, else `LatestWeek().Season`, else `now().Year()`.
   - Loads graded slips, graded legs, record users, wagers, votes, and replay grades (`loadGrades`).
   - Converts internally to `[]Slip`, `[]Leg`, `[]Member`, `[]Wager`, runs `Build` and `BuildTransparency`.
   - Builds `Slips` (newest-first) and `memberBets` (newest-first per user, with `SoleKiller`, `SlipGrade`,
     `SlipProcessOutcome`, `LegGrade`, and `NetVotes` already populated).
   - Exposes `func (r SeasonReport) MemberBets(userID int64) []MemberBet` returning `r.memberBets[userID]`.
   - Exposes `func (r SeasonReport) UserByID(userID int64) (db.User, bool)` for member profile lookup.

2. `LoadPickEmSeason(ctx context.Context, groupID int64, requestedSeason int) (PickEmSeasonReport, error)`:
   - Loads `allSeasons` (`PickEmSeasonsForGroup`).
   - Resolves `season` via `resolveSeason(ctx, requestedSeason, allSeasons, allSeasons)`.
   - Loads `picks` (`PickEmPicksForGroupSeason`), `users` (`PickEmUsersForGroupSeason` — single query), and unique games
     (`GamesByIDs`).
   - Converts `users` to `[]pickem.Member` and calls `pickem.BuildRecord(season, picks, games, members)`.
   - Exposes `func (r PickEmSeasonReport) UserByID(userID int64) (db.User, bool)`.

3. `SlumpNudge(ctx context.Context, groupID int64, weekID int64, openSlipLegs int) (*analyzer.SlumpNudge, error)`:
   - Looks up `week` (`WeekByID`) and `gradedSlips` (`GradedSlipsForGroupSeason`).
   - Scans the trailing losing streak (resetting on `Won` or `Push`, appending on `Lost`). Returns `nil, nil` when the
     trailing streak is shorter than `analyzer.MinSlumpStreak`.
   - Loads `LegsForSlips(ctx, streakIDs)` (tolerating error by treating leg counts as 0, or returning error — keep
     current graceful behavior on `LegsForSlips` error by logging warn) and `loadGrades(ctx, groupID, week.Season)`.
   - Assembles `[]analyzer.SlumpSlipInput` and returns `analyzer.BuildSlumpNudge(inputs, openSlipLegs), nil`.

4. `SlipProcessOutcome(ctx context.Context, slip db.Slip) (analyzer.ProcessOutcome, error)`:
   - Returns zero `analyzer.ProcessOutcome{}` when `slip.Status != db.SlipGraded` or `s.cache == nil`.
   - Looks up `week` (`WeekByID`), calls `loadGrades(ctx, slip.GroupID, week.Season)`, and returns
     `analyzer.ClassifyProcessResult(grades.Slips[slip.ID], slip.Result), nil`.

### Web wiring (`internal/web`)

- Add optional `Record *record.Service` to `web.Dependencies`.
- In `NewWithDeps` and `NewShareHandler`, when `deps.Record == nil && deps.Store != nil`, initialize
  `deps.Record = record.New(deps.Store, deps.ReplayCache, deps.Logger, deps.Now)`.
- Add a small helper `(h *slipHandlers) recordService() *record.Service` that returns `h.deps.Record` if non-nil, or
  constructs `record.New(h.deps.Store, h.deps.ReplayCache, h.deps.Logger, h.deps.Now)` when `h.deps.Store != nil` (and
  `nil` when `h.deps.Store == nil`). This keeps direct `&slipHandlers{deps: ...}` unit tests working without
  boilerplate.
- Keep `ReplayCache` on `web.Dependencies` because callers (`cmd/server/main.go`, `slips.Service` invalidation, tests)
  own and share the cache instance across `slips.Service` and `web`.
- In `internal/web/record.go`:
  - Parse optional `?season=` query param in a small `parseRequestedSeason(r)` helper (returning 400 on invalid
    non-positive or non-integer input, 0 when omitted).
  - Call `recSvc.LoadSeason(r.Context(), group.ID, requestedSeason)` and
    `recSvc.LoadPickEmSeason(r.Context(), group.ID, requestedSeason)`.
  - Delete `recordSeasonData`, `pickEmRecordSeasonData`, `loadRecordSeasonData`, `loadPickEmRecordSeasonData`,
    `loadRecordGrades`, `resolveRecordSeason`, `toRecordSlipsAndLegs`, `buildRecordBook`, `soleKillerLeg`, and
    `findUserByID`.
  - Simplify `buildRecordSlips` and `buildMemberBets` to pure formatting of `record.SlipEntry` and `record.MemberBet`.
- In `internal/web/slips.go`:
  - `loadSlumpNudge` delegates to `recSvc.SlumpNudge(ctx, slip.GroupID, slip.WeekID, openSlipLegs)` and maps the result
    to `*SlumpNudgeView`.
  - `slipProcessOutcome` delegates to `recSvc.SlipProcessOutcome(ctx, slip)` and maps to `ProcessOutcomeView`.

### Trade-offs and rejected options

- **Replacing `ReplayCache` in `web.Dependencies` with `Record` only:** Rejected because `cmd/server/main.go` and
  sandbox wiring share one `*replay.Cache` between `slips.Service` (for invalidation) and `web`; defaulting
  `deps.Record` from `deps.Store` + `deps.ReplayCache` inside `NewWithDeps` avoids caller churn while hiding
  `ReplayCache.GetOrCompute` from all handlers.
- **Replacing pure `record.Build` with store-only methods:** Rejected because `internal/record/record_test.go` exercises
  dozens of tag, tie-breaker, and transparency edge cases instantaneously without SQLite.

## Verification

- Run `go test ./internal/db/... ./internal/record/... ./internal/web/... ./internal/sandbox/... && go vet ./...` (plus
  repo lint/check commands).
- **DB tests (`internal/db`):** Verify `PickEmUsersForGroupSeason` returns current group members and former members who
  made Pick-Em picks in that season, excludes members from other groups/seasons, and returns each user once sorted by
  ID.
- **Record service tests (`internal/record/service_test.go`):** Using `dbtest.OpenStore`:
  - `LoadSeason` resolves default season (`gradedSeasons` > `allSeasons` > `LatestWeek` > `now().Year()`), respects an
    explicit `requestedSeason`, returns newest-first `Slips` with `ParlayGrade` and `ProcessOutcome`, returns
    newest-first `MemberBets` with `SoleKiller` set only on `LOST` slips with exactly one `LOST` leg, and degrades
    gracefully when `ReplayCache` is nil.
  - `LoadPickEmSeason` loads picks, games, and both active and departed pickers in one batched user query and builds the
    `pickem.Record`.
  - `SlumpNudge` returns `nil` below `MinSlumpStreak` or when a win/push resets the streak, and returns populated
    `*analyzer.SlumpNudge` inputs (including leg counts and replay summary fields) when on a losing streak.
  - `SlipProcessOutcome` returns empty for non-graded slips or ungraded replay entries and the matching quadrant for
    graded slips.
- **Web tests (`internal/web`):** Existing `record_test.go`, `record_unit_test.go`, `slips_unit_test.go`, and
  `share_test.go` pass, including invalid `?season=` returning HTTP 400, nil-store placeholder rendering, and public
  share page Process vs. Outcome badges.
- **Boundary check:** Confirm
  `rg "ReplayCache\.GetOrCompute|toRecordSlipsAndLegs|buildRecordBook|soleKillerLeg" internal/web/` returns no matches.

## Risks

- **Replay error handling:** If `LoadSeason` or `SlumpNudge` propagated `ReplayCache.GetOrCompute` errors instead of
  logging and falling back to empty `RecordGrades`, a corrupt archive row would break the entire Record Book or slip
  page. Mitigation: mirror the existing warn-and-fallback behavior inside `Service.loadGrades` and cover it in
  `service_test.go`.
- **Season fallback precedence:** `LoadSeason` prefers latest graded season, then any season with slips, then latest
  loaded week, then current year; `LoadPickEmSeason` prefers latest Pick-Em season, then latest loaded week, then
  current year. Mitigation: test every fallback branch in `service_test.go`.
- **Direct `slipHandlers` construction in unit tests:** Tests that build `&slipHandlers{deps: Dependencies{...}}`
  without calling `NewWithDeps` have `deps.Record == nil`. Mitigation: lazy fallback in `h.recordService()` constructs a
  service from `h.deps.Store` and `h.deps.ReplayCache` when needed.

## TODO

### Phase 1: Add Pick-Em user query and store-backed `record.Service`

Complexity: medium (coordinates `internal/db`, `internal/record`, `internal/pickem`, `internal/replay`, and
`internal/analyzer` into a new service seam while preserving season-fallback and replay-degradation invariants)

Risk: low (purely additive code in `internal/db` and `internal/record` verified by SQLite integration tests before any
web handler switches over)

- [x] Add `Store.PickEmUsersForGroupSeason` in `internal/db/pickem.go` using a `UNION` of `group_members` and
  `pickem_picks` for the group and season, with SQLite unit tests covering active members, departed pickers, and
  cross-season isolation.
- [x] Add `record.Service` in `internal/record/service.go` (`LoadSeason`, `LoadPickEmSeason`, `SlumpNudge`,
  `SlipProcessOutcome`, `SeasonReport`, `SlipEntry`, `MemberBet`, `PickEmSeasonReport`), share one `soleKillerLegID`
  helper with `record.go`, update the package comment in `internal/record/record.go`, and add SQLite tests in
  `internal/record/service_test.go`.

### Phase 2: Rewire `internal/web` handlers to `record.Service`

Complexity: medium (rewires four web entry points across `routes.go`, `share.go`, `record.go`, and `slips.go` while
keeping nil-store placeholders, `?season=` validation, and shared `ReplayCache` invalidation intact)

Risk: medium (touches live Record Book, Pick-Em Record Book, member history, and slip slump/outcome rendering where
view-model edge cases depend on handler tests)

- [x] Wire `Dependencies.Record` in `internal/web/routes.go` and `internal/web/share.go` (defaulting from `Store`,
      `ReplayCache`, `Logger`, and `Now`), add `slipHandlers.recordService()`, and refactor `internal/web/record.go` to
      call `LoadSeason` and `LoadPickEmSeason`, deleting `loadRecordSeasonData`, `loadPickEmRecordSeasonData`,
      `loadRecordGrades`, `resolveRecordSeason`, `toRecordSlipsAndLegs`, `buildRecordBook`, `soleKillerLeg`, and
      `findUserByID`; update `internal/web/record_unit_test.go` to match the simplified view builders.
- [x] Refactor `loadSlumpNudge` and `slipProcessOutcome` in `internal/web/slips.go` to delegate to
  `record.Service.SlumpNudge` and `record.Service.SlipProcessOutcome`, verifying all `internal/web` and
  `internal/sandbox` tests pass and no `ReplayCache.GetOrCompute` calls remain in `internal/web`.

## Reviews

- [x] Final review: agy@gemini-4-neon-medium
