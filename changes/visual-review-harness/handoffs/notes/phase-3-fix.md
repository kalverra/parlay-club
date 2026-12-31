# Phase 3 fix

## Done

- Fixed the derived game log so each showcase bar names the team that is not Cincinnati as its opponent, and added bar-title assertions covering `@ATL`, `vs CHI`, `@LV`, `vs BAL`, and `@CLE` with no `@CIN` or `vs CIN` opponent.
- Set the featured kickoff to 2026-11-08T14:30Z to match the replayed scoreboard fixture, so the week 9 line captures at 12:30Z, before `MorningTime()` at 13:00Z.
- Built the showcase game references and game log from the single `showcaseGames()` list, keyed weekly lines by week number, and named the `weekLine` fields.
- Removed the duplicate `recYds` field and scoped the opponent-defense bar count to the `data-opp-defense-chart` slice.

## Deviations

None.

## Open issues

- `GET /dev/sandbox/info` is still mounted only by `sandboxRuntime`, not `cloneRuntime`, so `--reuse` still rejects a prod-clone server as "not a sandbox server" even though the design named clone servers. That remains outside this phase's touches.

## Next-phase notes

- The showcase week 9 historical line now captures at 12:30 UTC, two hours before the real 14:30 UTC featured kickoff and before `MorningTime()` at 13:00 UTC.
- The existing phase-3 next-phase note still applies: `GET /dev/sandbox/info` sits behind sign-in, and fixture resolution reads `sandbox.ShowcaseFixtures()`.

## Commit

fix(sandbox): correct showcase opponents and kickoff

The derived game log named Cincinnati as its own opponent for away games, which fed Cincinnati's defense ranks into the wrong bars, and the featured line captured after the real kickoff. Away games now take the home team as opponent, the test asserts the rendered bar opponents, and the featured kickoff matches the replayed scoreboard.
