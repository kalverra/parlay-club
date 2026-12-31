# Phase 6: Phase 6: Walk the catalog in the audit

## Done

### Task 13: Replace route discovery in `scripts/phone-audit.ts` with the catalog, grouped by…

- Replaced regex route discovery in `scripts/phone-audit.ts` with `GET /dev/sandbox/info`'s scenario catalog: scenarios are grouped by stage in catalog order and then by persona and group, each state calls `selectState` once, declared actions run after navigation, and every viewport/theme check opens the resolved path.
- Added `--stage <id>` and repeatable or comma-separated `--scenarios <glob>` with exported `parseArgs`, `scenarioMatchesGlob`, `selectScenarios`, `groupScenarios`, `scenarioLabel`, and `resolveScenario`; unknown stages, unmatched filters, empty catalogs, duplicate ids, and missing or unresolved scenario paths fail loudly with the scenario named.
- Every validation failure and per-scenario thrown error names the scenario id, stage, persona (`signed-out` when empty), group (`none` when empty), viewport, and theme.
- Exported `readSandboxInfo` and moved `STAGES`/`GROUPS` into `scripts/phone-harness.ts`; `openPage` now clears browser cookies with `Network.clearBrowserCookies` before setting the selected state, so signed-out scenarios open cleanly in the shared audit browser.
- Added `scripts/phone-audit.test.ts` for glob filtering, selection, grouping, labels, and resolved-scenario guards, updated the audit argument and `openPage` tests, and verified `npm run format`, `npm run typecheck`, `npm run lint`, and `npm test` (63 tests) pass.

### Task 14: Enforce the new rules in the audit after a first run that reports counts per rule…

- Every scenario in the catalog now declares `layout`, and `scripts/phone-audit.ts` measures it, runs `judgeLayout`, prints per-rule counts, prints every allowance it uses, and fails on new findings, stale allowances, and reasonless allowances through the tested `evaluationFailures` helper.
- The first run reported `squeezed=120 clipped=116 low-contrast=360` across 150 checks. After tuning the squeeze rule for compact numeric tokens, adding titles to existing intentional truncation, and making the signals note a single line, the run reports `squeezed=0 clipped=12 low-contrast=360`.
- Recorded all 90 remaining known-open findings in `scripts/phone-allow.json` with reasons: 88 low-contrast theme-debt entries and 2 readonly invite-input scroll entries.
- Fixed the shared `signals` page's first-row start failure without changing the 128px threshold: the note is now one line with a titled truncation caveat, putting the first signal row at `118.75px` instead of `132.5px` (`133.5px` in Almanac).
- Final audit: `150 checks passed across 25 scenarios in 4 stages, 3 viewports, and themes paper-turf, almanac` in `19.86s` real time with `90` allowances used. `npm run format:check`, `npm run typecheck`, `npm run lint`, `npm test` (64 tests), and `go test -short ./...` pass.

### Task 15: Update the enforcement section of `docs/concepts/phone-ui.md` to describe the catalog…

- Updated the Enforcement section of `docs/concepts/phone-ui.md` to describe the 25-scenario catalog from `GET /dev/sandbox/info`, stage/persona/group grouping, state switching, validation, and `--stage`/`--scenarios`/`--all-themes`.
- Documented the `layout` block and the pure `squeezed`, `clipped`, and `low-contrast` rules with their thresholds, exclusions, unmeasured-image handling, and deduped contrast pairs.
- Explained finding context, per-rule counts, `scripts/phone-allow.json` entries with reasons, printed used allowances, stale allowance failures, the 90-entry baseline, and the `phone-review` sibling command including `--full-page`.

### Phase review fix

- Clarified the enforcement section of `docs/concepts/phone-ui.md`: a stale allowance fails only when its scenario ran, while `--stage` and `--scenarios` report out-of-selection allowances as not checked.
- The doc now matches the audit's existing scoped-staleness and `notChecked` reporting behavior.

## Deviations

### Task 13

- None.

### Task 14

- The design's squeeze clause `clientWidth <= 1.2 × fontSize with more than one character` fired on all 120 first-run squeezed findings, and every one was a compact numeric token (`6%`, `$0`, `-6`, `#1`, `11`, `0%`, `-3`, `10`). The clause now requires a letter in the text; the `AB` threshold and the one-word-column heuristic are unchanged, and `scripts/phone-rules.test.ts` pins the numeric-token cases.
- The existing clipped findings for the group switcher, live play rows, and signals reason were intentional ellipsis truncations without a `title`; added `title` attributes to those spans (and the new signals note caveat span) so the existing intentional-truncation exclusion applies instead of recording allowances for them.
- The readonly invite URL inputs (`#invite-1`, `#invite-2` on `groups`) still report as clipped boxes because browser single-line input scrolling is not an ellipsis; recorded them as two named allowances with a reason instead of adding a special rule case.
- Fixed the shared `signals` top spacing by changing the note from a wrapping flex row to a one-line row with a non-shrinking term-tip and a truncating caveat, matching the existing docs' one-line-note budget. The existing validation threshold and report lines were not changed.

### Task 15

- None.

### Phase review fix

- None.

## Open issues

### Task 13

- The full catalog audit runs 150 checks in about 19 seconds but reports 4 existing-check failures on the new shared `signals` state: first signal row starts `132.5px` (`paper-turf`) or `133.5px` (`almanac`) from the top at `360×800` and `412×915`, over the unchanged `128px` limit. The old regex audit passed because it discovered a different slip under the solo group. Existing thresholds are pinned and the new rule allowances cannot cover this validate message, so Phase 6 must fix the signals top spacing or choose an explicit handling before the audit can go green.
- The scenario catalog still does not declare `layout`; Task 14 still owns adding it and wiring `judgeLayout`/allowances/counts into the audit.

### Task 14

- The allowance baseline is large at 90 entries, mostly existing theme contrast debt. It is fully matched today, so any new contrast failure on an allowed selector is masked until a theme palette pass retires those allowances.
- Filtered runs (`--stage`, `--scenarios`) fail on allowances outside the selection as stale, because the design defines stale as matching nothing this run. Run the full audit for a green gate.
- The default audit covers `paper-turf` and `almanac`; `--all-themes` has not been run against the allowance list, so other themes may surface additional contrast selectors that need allowances or fixes.

### Task 15

- None.

### Phase review fix

- None.

## Next-phase notes

### Task 13

- `groupScenarios` preserves catalog stage order and first-appearance persona/group order, so the audit rebuilds each stage once; keep that ordering when adding or editing catalog entries.
- The audit calls `selectState` once per state and validates paths from that returned `selected.info`, so staged path resolution stays current after each rebuild.
- `openPage` now always clears browser cookies when `cookies` is provided (including an empty `Map` for signed-out states); `phone-review` is unaffected because it uses a fresh browser.
- Failure lines from `validate` already use `scenarioLabel(scenario)` as the route name; Task 14 rule findings should keep the same scenario/stage/persona/group context.

### Task 14

- The enforcement docs can now describe the catalog walk, the `layout` block on every scenario, `judgeLayout` counts and findings, `scripts/phone-allow.json` entries `{scenario, rule, selector, reason}`, the rule-counts and allowance-used output lines, and stale/reasonless failures.
- `scripts/phone-audit.ts` exports `evaluationFailures(failures, judged)` for the combined validate/rule/stale/invalid failure list; `judgeLayout` context uses scenario, stage, persona, group, viewport id, and theme.
- `scripts/phone-rules.ts` now skips the narrow-column squeeze check for text with no letters; when adding measurement fixtures, compact numeric tokens like `6%` with small client widths must stay non-squeezed.
- `scripts/phone-allow.json` is generated from real audit findings; update it by rerunning `mise run phone-audit` after the full `npm run format`/typecheck/lint/test checks.

### Task 15

- `docs/concepts/phone-ui.md` now matches the shipped audit, rules module, allowance file, and review command. `good-vibes docs lint` reports no new warnings for the file.

### Phase review fix

- None.

## Files touched

- `docs/concepts/phone-ui.md`
- `internal/sandbox/review.go`
- `internal/sandbox/review_test.go`
- `scripts/phone-allow.json`
- `scripts/phone-audit.test.ts`
- `scripts/phone-audit.ts`
- `scripts/phone-harness.test.ts`
- `scripts/phone-harness.ts`
- `scripts/phone-review.test.ts`
- `scripts/phone-review.ts`
- `scripts/phone-rules.test.ts`
- `scripts/phone-rules.ts`
- `web/templates/layout.html`
- `web/templates/partials.html`
- `web/templates/signals.html`

## Run log

- Mode: 
- Checkpoints: task-13, task-14, task-15, phase-6-review-2, phase-6-review-3
- Verify: verify passed: gv-fix changed: docs/concepts/phone-ui.md, generate reused, mod reused, lint reused, test reused, betterleaks 0s; skipped: actionlint (no matching files), shellcheck (no matching files), hadolint (no matching files), weekly-stats-test (no matching files)
- Rounds used: 3 of 3; verify failures: 0
