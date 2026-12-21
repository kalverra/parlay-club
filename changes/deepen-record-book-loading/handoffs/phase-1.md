# Phase 1: Phase 1: Add Pick-Em user query and store-backed `record.Service`

## Done

### Task 1: Add `Store.PickEmUsersForGroupSeason` in `internal/db/pickem.go` using a `UNION` of…

- Added `Store.PickEmUsersForGroupSeason` in `internal/db/pickem.go`, using a `UNION` of `group_members` and `pickem_picks` joined with `weeks` to return current members and departed pickers for a group and season in one query, ordered by user ID.
- Added `TestPickEmUsersForGroupSeason` in `internal/db/pickem_test.go` covering active members without picks, departed pickers with multiple picks (deduplicated), cross-season isolation, and cross-group isolation.

### Task 2: Add `record.Service` in `internal/record/service.go` (`LoadSeason`, `LoadPickEmSeason`…

- Added store-backed `record.Service` in `internal/record/service.go` with `New`, `LoadSeason`, `LoadPickEmSeason`, `SlumpNudge`, and `SlipProcessOutcome`, plus `SeasonReport`, `SlipEntry`, `MemberBet`, and `PickEmSeasonReport` (with `MemberBets` and `UserByID` helpers).
- Extracted shared `soleKillerLeg` and `soleKillerLegID` helpers in `internal/record/record.go` so `accumulateSlips` and `SeasonReport.MemberBets` share the same sole-killer rule (a `LOST` slip with exactly one `LOST` leg).
- Updated the package comment in `internal/record/record.go` to reflect both the pure aggregation core and the store-backed `Service`.
- Added SQLite-backed tests in `internal/record/service_test.go` covering season fallback precedence, explicit season selection, newest-first slips and member bets, sole-killer detection, nil-cache degradation, Pick-Em departed pickers, slump-nudge streak/reset behavior, and single-slip Process vs. Outcome.

## Deviations

### Task 2

- Used a `soleKillerLeg(parlay.Result, []Leg) (Leg, bool)` helper underneath `soleKillerLegID` because existing `record_test.go` unit tests pass legs with zero `ID`.
- `db.Store.LatestWeek` returns `db.ErrWeekNotFound` rather than `(Week, bool, error)`, so `Service.resolveSeason` checks `errors.Is(err, db.ErrWeekNotFound)`.

## Open issues

None.

## Next-phase notes

### Task 1

`Store.PickEmUsersForGroupSeason(ctx, groupID, season)` is ready for `record.Service.LoadPickEmSeason` in Task 2.

### Task 2

Phase 2 can wire `Dependencies.Record` in `internal/web/routes.go` and `internal/web/share.go` using `record.New(deps.Store, deps.ReplayCache, deps.Logger, deps.Now)` and replace handler loading/replay calls in `internal/web/record.go` and `internal/web/slips.go`.

## Files touched

- `internal/db/pickem.go`
- `internal/db/pickem_test.go`
- `internal/record/record.go`
- `internal/record/service.go`
- `internal/record/service_test.go`

## Run log

- Mode: 
- Checkpoints: task-1, task-2
- Verify: verify passed: generate 400ms, mod 0s, lint reused, test 900ms, betterleaks 0s; skipped: gv-fix (no matching files), actionlint (no matching files), shellcheck (no matching files), hadolint (no matching files), weekly-stats-test (no matching files)
- Rounds used: 1 of 3; verify failures: 1
