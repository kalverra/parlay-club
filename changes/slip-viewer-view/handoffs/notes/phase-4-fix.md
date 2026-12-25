## Done

- Research player sheets now resolve `leg_id` in `internal/web` through the same group membership and `slips.LegVisible` check as `loadLeg`, passing only the leg's market and line into `research.PlayerRequest`; `LegID` and the `LegByID` read are gone from research.
- The call guard now scans both `internal/web` and `internal/research`, inspects the whole file for raw leg selectors (including method values and package-level literals), keys allowlist entries by enclosing function, and matches `SlipsWithLegsForWeek`.
- The route walk requests every registered GET route with `leg_id`, `slip_id`, `slip`, and `game_id` query values and seeds every path placeholder, so query-based overrides and `pick/detail` are exercised.
- Updated `ARCHITECTURE.md` and `docs/concepts/slips.md` to describe the research leg guard and the wider route walk.

## Deviations

None.

## Open issues

None.

## Next-phase notes

None.

## Commit

fix(research): lock leg overrides and widen tests

Research player sheets read any leg ID directly, which exposed opponent lines and bypassed the privacy boundary. Moving the lookup into the guarded web layer and widening the route walk and call guard closes that path.
