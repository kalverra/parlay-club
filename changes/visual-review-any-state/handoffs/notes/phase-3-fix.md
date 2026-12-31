## Done

- `routeStateTarget` now derives the group scope for an explicit `--persona` from that persona's catalog scenarios, accepting a single declared group and failing with `pass --group sunday-sandbox or --group me` when the persona declares none or more than one.
- The active group id is used only as the default when `--persona` is absent, so a route review can no longer pair one persona with another persona's group scope.
- Documented the persona-to-group default rule in `docs/guides/local-dev.md`.
- Added `routeStateTarget` tests for `--persona` with a single declared group, an ambiguous persona, and a persona with no declared scenario.

## Deviations

None.

## Open issues

None.

## Next-phase notes

- `routeStateTarget` now uses catalog declarations for persona defaults; any later phase that changes the catalog's persona/group coverage should keep those unit tests in step.

## Commit

fix(scripts): derive review group from persona catalog

A route review with `--persona` but no `--group` could inherit the active group scope of a different persona, causing a failed group switch after mutating the sandbox. Deriving the scope from the catalog's scenarios for that persona keeps the reviewed state explicit and fails with a clear flag hint when the choice is ambiguous.
