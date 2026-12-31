# Task 7

## Done

- Added `--scenario`, `--stage`, `--persona`, and `--group` to `scripts/phone-review.ts`, with `--scenario` selecting the catalog declaration's stage, persona, and group, and route/fixture reviews overriding the sandbox's current state through `selectState`.
- Printed the resolved scenario, stage, persona, group, and group id in both the JSON payload and stderr summary, and passed the selected cookie snapshot to `openPage` so signed-out scenarios open with no cookies.
- Refused `--stage`, `--persona`, and `--group` when combined with `--scenario`, validated stage and group names, and let `--reuse` accept any sandbox stage while keeping the sandbox-server and stale-build checks.
- Applied a scenario's declared measurement blocks, actions, provenance, and note, and used the post-switch catalog's resolved path for the page open.
- Updated `docs/guides/local-dev.md` and `docs/reference/sandbox-replay.md` for the scenario catalog, state overrides, JSON fields, and `--reuse` behavior; added unit tests for flag parsing, refusal rules, scenario lookup, and route-state resolution, and verified `week-solo`, `week-shared`, `share-signed-out`, and a route override against a live sandbox.

## Deviations

None.

## Open issues

- Route and fixture reviews without `--group` derive the group scope from the active group's matching catalog scenario rather than hard-coding `sunday-sandbox`; after a fresh sign-in as Ada that is currently `me`.

## Next-phase notes

- Phase 4 can add `--full-page` and `pageHeight`/`fullPage` to the payload and summary built here.
- Phase 6 can reuse the same `findScenario`, target resolution, and `selectState` flow for the audit, grouping scenarios by stage, persona, and group.

## Commit

feat(scripts): add scenario and state flags to review

Phone reviews previously opened a raw path with whatever group scope the browser happened to carry and could not address named sandbox states. The review command now selects catalog scenarios or explicit stage, persona, and group overrides, reports the resolved state, and reuses a sandbox in any stage.
