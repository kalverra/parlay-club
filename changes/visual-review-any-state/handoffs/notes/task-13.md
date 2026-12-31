# Task 13: Replace route discovery in `scripts/phone-audit.ts` with the catalog, grouped by stage, persona, and group, add `--stage` and `--scenarios`, report scenario, stage, persona, and group on every failure, and fail loudly when a scenario cannot resolve.

## Done

- Replaced regex route discovery in `scripts/phone-audit.ts` with `GET /dev/sandbox/info`'s scenario catalog: scenarios are grouped by stage in catalog order and then by persona and group, each state calls `selectState` once, declared actions run after navigation, and every viewport/theme check opens the resolved path.
- Added `--stage <id>` and repeatable or comma-separated `--scenarios <glob>` with exported `parseArgs`, `scenarioMatchesGlob`, `selectScenarios`, `groupScenarios`, `scenarioLabel`, and `resolveScenario`; unknown stages, unmatched filters, empty catalogs, duplicate ids, and missing or unresolved scenario paths fail loudly with the scenario named.
- Every validation failure and per-scenario thrown error names the scenario id, stage, persona (`signed-out` when empty), group (`none` when empty), viewport, and theme.
- Exported `readSandboxInfo` and moved `STAGES`/`GROUPS` into `scripts/phone-harness.ts`; `openPage` now clears browser cookies with `Network.clearBrowserCookies` before setting the selected state, so signed-out scenarios open cleanly in the shared audit browser.
- Added `scripts/phone-audit.test.ts` for glob filtering, selection, grouping, labels, and resolved-scenario guards, updated the audit argument and `openPage` tests, and verified `npm run format`, `npm run typecheck`, `npm run lint`, and `npm test` (63 tests) pass.

## Deviations

- None.

## Open issues

- The full catalog audit runs 150 checks in about 19 seconds but reports 4 existing-check failures on the new shared `signals` state: first signal row starts `132.5px` (`paper-turf`) or `133.5px` (`almanac`) from the top at `360×800` and `412×915`, over the unchanged `128px` limit. The old regex audit passed because it discovered a different slip under the solo group. Existing thresholds are pinned and the new rule allowances cannot cover this validate message, so Phase 6 must fix the signals top spacing or choose an explicit handling before the audit can go green.
- The scenario catalog still does not declare `layout`; Task 14 still owns adding it and wiring `judgeLayout`/allowances/counts into the audit.

## Next-phase notes

- `groupScenarios` preserves catalog stage order and first-appearance persona/group order, so the audit rebuilds each stage once; keep that ordering when adding or editing catalog entries.
- The audit calls `selectState` once per state and validates paths from that returned `selected.info`, so staged path resolution stays current after each rebuild.
- `openPage` now always clears browser cookies when `cookies` is provided (including an empty `Map` for signed-out states); `phone-review` is unaffected because it uses a fresh browser.
- Failure lines from `validate` already use `scenarioLabel(scenario)` as the route name; Task 14 rule findings should keep the same scenario/stage/persona/group context.

## Commit

feat(phone): walk audit scenarios by state

The phone audit now opens the sandbox scenario catalog by stage, persona, and group instead of discovering URLs with regexes, so solo, shared, history, settled, and signed-out states cannot silently swap places. Failures name the state they came from, and `--stage` and `--scenarios` narrow a run while each stage still rebuilds once.
