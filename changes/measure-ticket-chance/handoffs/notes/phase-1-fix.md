# Phase 1 fix note

## Done

- Added `canonicalRow` as the one eligibility predicate shared by `resolvePlayers` and `buildCanonicalLegs`, and removed the redundant `TOTAL` team reset in `buildCanonicalLegs`.
- Expanded the shared-name test to include a same-named roster player on each team plus a blank-team row, asserting each team row keeps its own athlete ID and position while the blank row stays blank.
- Clarified `resolvePlayers`'s comment to state that the returned slice matches `rows` by index and that blank rows of a shared name stay blank.
- Recorded parent-revision and phase-1 clone figures (coverage, leg calibration, Price tag, Parlay grades) in `task-1.md`.
- Restored the conditional clauses for the build preview and the `board-updated` event name in `docs/concepts/analyzer.md`.

## Deviations

None.

## Open issues

- Blank-team rows of a shared name still stay blank and join no pair; Phase 2 must skip props with an unknown team in pair estimates.

## Next-phase notes

- `canonicalRow` is now the single place that decides whether a row can become a canonical leg; any future filter belongs there.
- Pair estimates in Phase 2 must skip props whose resolved team is still blank.

## Commit

fix(eval): share row filter in player resolution

Resolving player identities from rows that grouping later ignores could mark a team as seen from a row that never becomes a leg. Sharing one eligibility predicate keeps identity resolution and grouping on the same rows and removes the dead team reset.
