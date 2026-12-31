# Phase 3 fix

## Done

- Built the showcase game references and most-recent-first game log from the single `showcaseGames()` list, and keyed weekly lines by week number so reordering a week fails loudly instead of misaligning bars.
- Passed the featured game's kickoff explicitly to the historical-line capture time, removing the out-of-range `MorningTime()` fallback.
- Removed the duplicate `recYds` field from the athlete spec and named the fields in every `weekLine` literal.
- Scoped the opponent-defense bar count in `cmd/server/sandbox_test.go` to the `data-opp-defense-chart` slice.

## Deviations

None.

## Open issues

- `GET /dev/sandbox/info` is still mounted only by `sandboxRuntime`, not `cloneRuntime`, so `--reuse` still rejects a prod-clone server as "not a sandbox server" even though the design named clone servers. That remains outside this phase's touches.

## Next-phase notes

- The showcase week 9 historical line now captures at 16:00 UTC, two hours before the real 18:00 UTC featured kickoff, instead of at `MorningTime()` minus two hours.
- The existing phase-3 next-phase note still applies: `GET /dev/sandbox/info` sits behind sign-in, and fixture resolution reads `sandbox.ShowcaseFixtures()`.

## Commit

fix(sandbox): derive showcase order from one list

The showcase week and game order had drifted across several parallel lists, and the featured line's capture time fell through an out-of-range index fallback. One ordered list now drives the games, game log, and weekly lines, and the featured kickoff is explicit so future edits fail loudly instead of misaligning rows.
