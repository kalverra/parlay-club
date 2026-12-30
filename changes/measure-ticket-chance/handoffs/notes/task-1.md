# Task 1 note

## Done

- Added `resolvePlayers` in `internal/eval/loader.go` to build one identity per normalized player name before `buildCanonicalLegs` groups rows.
- Roster lookup still wins, then a single home/away team seen on the game's own rows fills blank teams, merging those rows into one leg with one median.
- Names seen on both home and away teams stay apart, each keeping its own team and team-specific roster identity.
- Names never seen on a team keep a blank team and no athlete ID.
- Added duplicate, shared-name, and never-known tests in `loader_internal_test.go`.

## Deviations

None.

## Open issues

- Shared-name rows with a blank team stay blank; they are not guessed onto either team.
- No production-clone before/after numbers were collected in this task.

## Next-phase notes

- Parsed `canonicalKey` and grouping are unchanged apart from using the resolved team, player ID, and position; props that still have no team remain in calibration and must be skipped by pair estimates in Phase 2.
- `backfillPropTeam` was removed; roster team validity now lives inside `resolvePlayers`.

## Commit

feat(eval): resolve one player identity per game

Blank-team prop rows used to land in a separate leg whenever no pre-kickoff roster was archived. Resolving an identity from the roster or the game's own home and away teams makes each prop count once before prices are grouped.
