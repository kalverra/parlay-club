## Done

- `startSandbox` and `launchChrome` now register their cleanup resource as soon as the temp directory exists and before the build, health wait, or Chrome startup begins, adopting the same entry on success and stopping it on error, so `SIGINT`/`SIGTERM` can kill the child and remove both temp dirs at any point.
- Replaced `declaredBlocks` with one exported `blocksFor(route)` used by both `measure` and `validate`; the unused legacy flag fallback and the premature `research` arm are gone, and the audit calls `measure(cdp, { route })`.
- Documented the `signals`/`pickBoard` missing-block exemption in `validate` so the generic failure is not duplicated and audit output stays identical.

## Deviations

None.

## Open issues

None.

## Next-phase notes

- Routes declare measurement blocks through `route.blocks`; `measure(cdp, { route })` and `validate` resolve them via exported `blocksFor(route)`.
- `measure` also still accepts an explicit `blocks` override for callers that need it.
- Adding the `research` block in a later phase requires adding it to `MEASUREMENT_BLOCKS` and `measureExpression` as well as route blocks.

## Commit

fix(phone): clean up harness resources during startup

An interrupt during the slow build, health wait, or Chrome launch previously left a server, browser, and temp dirs behind. Resource registration now happens before those waits, and route measurement blocks resolve through one shared helper so measurement and validation cannot drift.
