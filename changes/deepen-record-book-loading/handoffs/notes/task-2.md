## Done

- Added store-backed `record.Service` in `internal/record/service.go` with `New`, `LoadSeason`, `LoadPickEmSeason`, `SlumpNudge`, and `SlipProcessOutcome`, plus `SeasonReport`, `SlipEntry`, `MemberBet`, and `PickEmSeasonReport` (with `MemberBets` and `UserByID` helpers).
- Extracted shared `soleKillerLeg` and `soleKillerLegID` helpers in `internal/record/record.go` so `accumulateSlips` and `SeasonReport.MemberBets` share the same sole-killer rule (a `LOST` slip with exactly one `LOST` leg).
- Updated the package comment in `internal/record/record.go` to reflect both the pure aggregation core and the store-backed `Service`.
- Added SQLite-backed tests in `internal/record/service_test.go` covering season fallback precedence, explicit season selection, newest-first slips and member bets, sole-killer detection, nil-cache degradation, Pick-Em departed pickers, slump-nudge streak/reset behavior, and single-slip Process vs. Outcome.

## Deviations

- Used a `soleKillerLeg(parlay.Result, []Leg) (Leg, bool)` helper underneath `soleKillerLegID` because existing `record_test.go` unit tests pass legs with zero `ID`.
- `db.Store.LatestWeek` returns `db.ErrWeekNotFound` rather than `(Week, bool, error)`, so `Service.resolveSeason` checks `errors.Is(err, db.ErrWeekNotFound)`.

## Open issues

None.

## Next-phase notes

Phase 2 can wire `Dependencies.Record` in `internal/web/routes.go` and `internal/web/share.go` using `record.New(deps.Store, deps.ReplayCache, deps.Logger, deps.Now)` and replace handler loading/replay calls in `internal/web/record.go` and `internal/web/slips.go`.
