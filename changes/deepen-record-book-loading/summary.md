---
slug: deepen-record-book-loading
run: 20261221-205932-deepen-record-book-loading
outcome: done
generated: 2026-12-21T21:18:28Z
---

# Run summary: deepen-record-book-loading

## Outcome

- Status: done
- Branch: deepen-record-book-loading
- Close-out: written
- Close: pending
- Final verdict: agy@gemini-4-neon-medium approved (issues: 0)
- Final verdict: docs:agy@gemini-4-neon-medium approved (issues: 0)

## Totals

- Tasks: 4 of 4
- Phases: 2
- Checkpoints: 5
- Duration: 14m23s
- Cost: $—
- Fresh input tokens: 794080
- Cache read tokens: 7029627
- Cache write tokens: 0
- Output tokens: 95222

| Model | Tokens | Cost |
| --- | ---: | ---: |
| gemini-helium-medium | 6841455 | $— |
| gemini-4-neon-medium | 1077474 | $— |

## Where the time went

| Bucket | Time | Share |
| --- | ---: | ---: |
| Worker (split unknown) | 10m28s | 73% |
| Gate checks | 53s | 6% |
| Review | 2m11s | 15% |
| Other | 51s | 6% |

## Phases

### Phase 1: Add Pick-Em user query and store-backed `record.Service`

Tasks:

- [x] Add `Store.PickEmUsersForGroupSeason` in `internal/db/pickem.go` using a `UNION` of `group_members` and `pickem_picks` for the group and season, with SQLite unit tests covering active members, departed pickers, and cross-season isolation.
- [x] Add `record.Service` in `internal/record/service.go` (`LoadSeason`, `LoadPickEmSeason`, `SlumpNudge`, `SlipProcessOutcome`, `SeasonReport`, `SlipEntry`, `MemberBet`, `PickEmSeasonReport`), share one `soleKillerLegID` helper with `record.go`, update the package comment in `internal/record/record.go`, and add SQLite tests in `internal/record/service_test.go`.

Phase totals: 2 checkpoints, 3m44s, $—, 3022789 input / 30342 output / 2817552 cache read / 0 cache write tokens

Checkpoints: task-1, task-2 Review fixes: 0 Integration checks: 0

#### Done

### Task 1: Add `Store.PickEmUsersForGroupSeason` in `internal/db/pickem.go` using a `UNION` of…

- Added `Store.PickEmUsersForGroupSeason` in `internal/db/pickem.go`, using a `UNION` of `group_members` and `pickem_picks` joined with `weeks` to return current members and departed pickers for a group and season in one query, ordered by user ID.
- Added `TestPickEmUsersForGroupSeason` in `internal/db/pickem_test.go` covering active members without picks, departed pickers with multiple picks (deduplicated), cross-season isolation, and cross-group isolation.

### Task 2: Add `record.Service` in `internal/record/service.go` (`LoadSeason`, `LoadPickEmSeason`…

- Added store-backed `record.Service` in `internal/record/service.go` with `New`, `LoadSeason`, `LoadPickEmSeason`, `SlumpNudge`, and `SlipProcessOutcome`, plus `SeasonReport`, `SlipEntry`, `MemberBet`, and `PickEmSeasonReport` (with `MemberBets` and `UserByID` helpers).
- Extracted shared `soleKillerLeg` and `soleKillerLegID` helpers in `internal/record/record.go` so `accumulateSlips` and `SeasonReport.MemberBets` share the same sole-killer rule (a `LOST` slip with exactly one `LOST` leg).
- Updated the package comment in `internal/record/record.go` to reflect both the pure aggregation core and the store-backed `Service`.
- Added SQLite-backed tests in `internal/record/service_test.go` covering season fallback precedence, explicit season selection, newest-first slips and member bets, sole-killer detection, nil-cache degradation, Pick-Em departed pickers, slump-nudge streak/reset behavior, and single-slip Process vs. Outcome.

### Phase 2: Rewire `internal/web` handlers to `record.Service`

Tasks:

- [x] Wire `Dependencies.Record` in `internal/web/routes.go` and `internal/web/share.go` (defaulting from `Store`, `ReplayCache`, `Logger`, and `Now`), add `slipHandlers.recordService()`, and refactor `internal/web/record.go` to call `LoadSeason` and `LoadPickEmSeason`, deleting `loadRecordSeasonData`, `loadPickEmRecordSeasonData`, `loadRecordGrades`, `resolveRecordSeason`, `toRecordSlipsAndLegs`, `buildRecordBook`, `soleKillerLeg`, and `findUserByID`; update `internal/web/record_unit_test.go` to match the simplified view builders.
- [x] Refactor `loadSlumpNudge` and `slipProcessOutcome` in `internal/web/slips.go` to delegate to `record.Service.SlumpNudge` and `record.Service.SlipProcessOutcome`, verifying all `internal/web` and `internal/sandbox` tests pass and no `ReplayCache.GetOrCompute` calls remain in `internal/web`.

Phase totals: 3 checkpoints, 10m15s, $—, 4668327 input / 62048 output / 4139148 cache read / 0 cache write tokens

Checkpoints: task-3, task-4, final Review fixes: 0 Integration checks: 0

#### Done

### Task 3: Wire `Dependencies.Record` in `internal/web/routes.go` and `internal/web/share.go`…

- Added `Record *record.Service` to `web.Dependencies` and defaulted it from `Store`, `ReplayCache`, `Logger`, and `Now` in `NewWithDeps` (`internal/web/routes.go`) and `NewShareHandler` (`internal/web/share.go`).
- Added `slipHandlers.recordService()` and `parseRequestedSeason` in `internal/web/record.go`, and rewired `recordBook` and `recordMember` to call `record.Service.LoadSeason` and `record.Service.LoadPickEmSeason`.
- Deleted `recordSeasonData`, `pickEmRecordSeasonData`, `loadRecordSeasonData`, `loadPickEmRecordSeasonData`, `resolveRecordSeason`, `toRecordSlipsAndLegs`, `buildRecordBook`, `soleKillerLeg`, and `findUserByID` from `internal/web/record.go`, and simplified `buildRecordPage`, `buildRecordSlips`, `buildRecordMemberPage`, `buildMemberBets`, `buildPickEmRecordPage`, and `buildPickEmRecordMemberPage` to consume `record` report types.
- Updated `buildGroupRecordSnapshot` in `internal/web/home.go` to construct `[]record.Slip` and call `record.Build` directly instead of calling the deleted helpers.
- Updated `TestBuildRecordSlipsAndMemberBetsProcessOutcome` in `internal/web/record_unit_test.go` to pass `record.SlipEntry` and `record.MemberBet`.

### Task 4: Refactor `loadSlumpNudge` and `slipProcessOutcome` in `internal/web/slips.go` to…

- Refactored `loadSlumpNudge` in `internal/web/slips.go` to delegate to `h.recordService().SlumpNudge` and map the result to `*SlumpNudgeView`.
- Refactored `slipProcessOutcome` in `internal/web/slips.go` to delegate to `h.recordService().SlipProcessOutcome` and pass the result to `newProcessOutcomeView`.
- Removed the temporary `loadRecordGrades` helper and the unused `internal/replay` import from `internal/web/slips.go`.
- Verified `rg -n "ReplayCache\.GetOrCompute|toRecordSlipsAndLegs|buildRecordBook|soleKillerLeg|loadRecordGrades" internal/web/` returns no matches.
- Verified `go test -short ./internal/web/... ./internal/sandbox/... && go vet ./internal/web/... ./internal/sandbox/...` passes (`internal/web` ok 1.657s, `internal/sandbox` ok 0.378s).

## Final gate

- Rounds used: 0; verify failures: 1
- Final verify: passed
- Open issues: none

## Ship

- Sync: none
- Recipe: ask
