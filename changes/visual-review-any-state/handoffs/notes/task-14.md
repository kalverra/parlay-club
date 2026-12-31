# Task 14: Enforce the new rules in the audit after a first run that reports counts per rule, record the known-open findings as named allowances with reasons, fail on a stale or reasonless allowance, and record the elapsed time and check count in the phase handoff.

## Done

- Every scenario in the catalog now declares `layout`, and `scripts/phone-audit.ts` measures it, runs `judgeLayout`, prints per-rule counts, prints every allowance it uses, and fails on new findings, stale allowances, and reasonless allowances through the tested `evaluationFailures` helper.
- The first run reported `squeezed=120 clipped=116 low-contrast=360` across 150 checks. After tuning the squeeze rule for compact numeric tokens, adding titles to existing intentional truncation, and making the signals note a single line, the run reports `squeezed=0 clipped=12 low-contrast=360`.
- Recorded all 90 remaining known-open findings in `scripts/phone-allow.json` with reasons: 88 low-contrast theme-debt entries and 2 readonly invite-input scroll entries.
- Fixed the shared `signals` page's first-row start failure without changing the 128px threshold: the note is now one line with a titled truncation caveat, putting the first signal row at `118.75px` instead of `132.5px` (`133.5px` in Almanac).
- Final audit: `150 checks passed across 25 scenarios in 4 stages, 3 viewports, and themes paper-turf, almanac` in `19.86s` real time with `90` allowances used. `npm run format:check`, `npm run typecheck`, `npm run lint`, `npm test` (64 tests), and `go test -short ./...` pass.

## Deviations

- The design's squeeze clause `clientWidth <= 1.2 × fontSize with more than one character` fired on all 120 first-run squeezed findings, and every one was a compact numeric token (`6%`, `$0`, `-6`, `#1`, `11`, `0%`, `-3`, `10`). The clause now requires a letter in the text; the `AB` threshold and the one-word-column heuristic are unchanged, and `scripts/phone-rules.test.ts` pins the numeric-token cases.
- The existing clipped findings for the group switcher, live play rows, and signals reason were intentional ellipsis truncations without a `title`; added `title` attributes to those spans (and the new signals note caveat span) so the existing intentional-truncation exclusion applies instead of recording allowances for them.
- The readonly invite URL inputs (`#invite-1`, `#invite-2` on `groups`) still report as clipped boxes because browser single-line input scrolling is not an ellipsis; recorded them as two named allowances with a reason instead of adding a special rule case.
- Fixed the shared `signals` top spacing by changing the note from a wrapping flex row to a one-line row with a non-shrinking term-tip and a truncating caveat, matching the existing docs' one-line-note budget. The existing validation threshold and report lines were not changed.

## Open issues

- The allowance baseline is large at 90 entries, mostly existing theme contrast debt. It is fully matched today, so any new contrast failure on an allowed selector is masked until a theme palette pass retires those allowances.
- Filtered runs (`--stage`, `--scenarios`) fail on allowances outside the selection as stale, because the design defines stale as matching nothing this run. Run the full audit for a green gate.
- The default audit covers `paper-turf` and `almanac`; `--all-themes` has not been run against the allowance list, so other themes may surface additional contrast selectors that need allowances or fixes.

## Next-phase notes

- The enforcement docs can now describe the catalog walk, the `layout` block on every scenario, `judgeLayout` counts and findings, `scripts/phone-allow.json` entries `{scenario, rule, selector, reason}`, the rule-counts and allowance-used output lines, and stale/reasonless failures.
- `scripts/phone-audit.ts` exports `evaluationFailures(failures, judged)` for the combined validate/rule/stale/invalid failure list; `judgeLayout` context uses scenario, stage, persona, group, viewport id, and theme.
- `scripts/phone-rules.ts` now skips the narrow-column squeeze check for text with no letters; when adding measurement fixtures, compact numeric tokens like `6%` with small client widths must stay non-squeezed.
- `scripts/phone-allow.json` is generated from real audit findings; update it by rerunning `mise run phone-audit` after the full `npm run format`/typecheck/lint/test checks.

## Commit

feat(phone): enforce layout rules in audit

The audit now gates squeeze, clip, and contrast rules against every catalog state with named allowances for the 90 known-open findings. This turns the first-run measurements into a loud regression check and fails when an allowance is stale or lacks a reason.
