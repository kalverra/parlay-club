# Phase 1: Phase 1: Count each prop once

## Done

### Task 1: Resolve one team and athlete ID per player name per game before `buildCanonicalLegs`…

- Added `resolvePlayers` in `internal/eval/loader.go` to build one identity per normalized player name before `buildCanonicalLegs` groups rows.
- Roster lookup still wins, then a single home/away team seen on the game's own rows fills blank teams, merging those rows into one leg with one median.
- Names seen on both home and away teams stay apart, each keeping its own team and team-specific roster identity.
- Names never seen on a team keep a blank team and no athlete ID.
- Added duplicate, shared-name, and never-known tests in `loader_internal_test.go`.

### Task 2: Bump `SnapshotVersion` to `v3`, test that a `v2` payload reads as a clean miss, and…

- Bumped `SnapshotVersion` from `v2` to `v3` in `internal/eval/cache.go`.
- Switched the GCS and file version-mismatch tests to send a `v2` payload and added a direct `v2` decode-miss assertion.
- Rewrote the loader description in `docs/concepts/analyzer.md` to cover roster-first player resolution and merged medians, trimming prose back to the 340-line budget.

### Phase review fix

- Added `canonicalRow` as the one eligibility predicate shared by `resolvePlayers` and `buildCanonicalLegs`, and removed the redundant `TOTAL` team reset in `buildCanonicalLegs`.
- Expanded the shared-name test to include a same-named roster player on each team plus a blank-team row, asserting each team row keeps its own athlete ID and position while the blank row stays blank.
- Clarified `resolvePlayers`'s comment to state that the returned slice matches `rows` by index and that blank rows of a shared name stay blank.
- Recorded parent-revision and phase-1 clone figures (coverage, leg calibration, Price tag, Parlay grades) in `task-1.md`.
- Restored the conditional clauses for the build preview and the `board-updated` event name in `docs/concepts/analyzer.md`.

## Deviations

None.

## Open issues

### Task 1

- Shared-name rows with a blank team stay blank; they are not guessed onto either team.

### Task 2

- `docs/concepts/analyzer.md` is now exactly at its 340-line budget, so Phase 2 and Phase 3 doc additions will need matching trims.

### Phase review fix

- Blank-team rows of a shared name still stay blank and join no pair; Phase 2 must skip props with an unknown team in pair estimates.

## Next-phase notes

### Task 1

- Parsed `canonicalKey` and grouping are unchanged apart from using the resolved team, player ID, and position; props that still have no team remain in calibration and must be skipped by pair estimates in Phase 2.
- `backfillPropTeam` was removed; roster team validity now lives inside `resolvePlayers`.

### Task 2

- `SnapshotVersion` is now `v3`; later phases in this release keep `v3`.
- The pair correlation bullet in `docs/concepts/analyzer.md` still describes the Wilson interval until Phase 2 replaces it.

### Phase review fix

- `canonicalRow` is now the single place that decides whether a row can become a canonical leg; any future filter belongs there.
- Pair estimates in Phase 2 must skip props whose resolved team is still blank.

## Files touched

- `docs/concepts/analyzer.md`
- `internal/eval/cache.go`
- `internal/eval/loader.go`
- `internal/eval/loader_internal_test.go`
- `internal/eval/report_cache_test.go`

## Run log

- Mode: 
- Checkpoints: task-1, task-2, phase-1-review-2
- Verify: verify passed: gv-fix changed: docs/concepts/analyzer.md, generate 600ms, mod 0s, lint 9.9s, test reused, betterleaks 100ms; skipped: actionlint (no matching files), shellcheck (no matching files), hadolint (no matching files), weekly-stats-test (no matching files)
- Rounds used: 2 of 3; verify failures: 0
