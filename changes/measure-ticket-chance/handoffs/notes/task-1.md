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

## Clone before/after

Ran `go run ./cmd/eval --db data/prod-clone/prod-2026-12-29.db --format text` on the parent revision (`a0940d69`) and
on the phase-1 worktree.

| Metric | Before | After |
| ------ | ------ | ----- |
| Canonical legs | 67,141 | 64,438 |
| Settled legs | 61,749 (won 29,330, lost 32,419, void 4,151, needs_grading 1,007) | 59,316 (won 28,110, lost 31,206, void 3,964, needs_grading 924) |
| Overall leg calibration | N=61,749, Expected=49.4%, Actual=47.5%, Error=-1.9%, Brier=0.2145 | N=59,316, Expected=49.6%, Actual=47.4%, Error=-2.2%, Brier=0.2133 |
| Price tag Good Price | 6,653 decided, 49.6% hit, -4.8% ROI | 5,230 decided, 49.4% hit, -4.6% ROI |
| Price tag Fair Price | 20,565 decided, 49.8% hit, -6.1% ROI | 17,474 decided, 49.8% hit, -6.0% ROI |
| Price tag Rip Off | 34,531 decided, 45.7% hit, -12.9% ROI | 36,612 decided, 45.9% hit, -12.6% ROI |
| Parlay grade A/B/C/D | 3,279/5,294/174/3 slips; 14.1%/3.3%/8.0%/0.0% hit | 2,817/5,702/228/3 slips; 14.2%/3.3%/5.7%/0.0% hit |

Removing the duplicate prop legs moved coverage and calibration slightly; grading logic did not change.

## Next-phase notes

- Parsed `canonicalKey` and grouping are unchanged apart from using the resolved team, player ID, and position; props that still have no team remain in calibration and must be skipped by pair estimates in Phase 2.
- `backfillPropTeam` was removed; roster team validity now lives inside `resolvePlayers`.

## Commit

feat(eval): resolve one player identity per game

Blank-team prop rows used to land in a separate leg whenever no pre-kickoff roster was archived. Resolving an identity from the roster or the game's own home and away teams makes each prop count once before prices are grouped.
