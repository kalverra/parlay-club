## Done

- Added `TestSandboxResearchShowcaseSurvivesResetAndEveryStage` in `cmd/server/sandbox_test.go`, requesting both showcase fixture paths after boot, after an HTTP reset, and after each of the four stages.
- Asserted five bars, five own-line ticks, weather on all five bars including `Indoor`, overall and position defense badges on every bar plus both opponent-defense badges, correlated rows, five opponent-defense bars, and the market strip with an active chip.
- Asserted the wide fixture carries all 23 market chips in its `overflow-x-auto` strip, while the crowded fixture carries a populated active strip.
- Asserted row counts stay fixed (`api_responses` 55, `api_bodies` 15, `weeks` 5, `games` 31, `groups` 5, `slips` 5, `legs` 30) and `sync_state` keeps exactly its expected source keys at every step.
- Added `syncSourceKeys` helper to read the ordered `sync_state` source list for exact comparison.

## Deviations

- Normal auto-grading records the `grade` sync source during `all-clear` and `sunday-complete`, so those two stages expect the morning sync key list plus `grade`; any other key still fails the exact comparison.

## Open issues

- None.

## Next-phase notes

- The showcase hooks asserted through server-rendered HTML are all populated on both fixtures after every reset and stage; the test runs without a `-short` skip and takes about 1.4 seconds.

## Commit

test(sandbox): guard showcase across stages

The research showcase must remain complete through boot, reset, and every scripted stage, so the sandbox tests now verify the rendered player-page hooks and stable row counts at each step.
