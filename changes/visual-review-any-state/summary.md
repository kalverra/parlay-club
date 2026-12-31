---
slug: visual-review-any-state
run: 20261231-185159-visual-review-any-state
outcome: done
generated: 2026-12-31T20:24:34Z
---

# Run summary: visual-review-any-state

## Outcome

- Status: done
- Branch: visual-review-any-state
- Close-out: written
- Close: pending
- Final verdict: opencode@fireworks-ai/accounts/fireworks/models/minimax-m4 approved (issues: 0)
- Final verdict: docs:opencode@fireworks-ai/accounts/fireworks/models/minimax-m4 approved (issues: 0)

## Totals

- Tasks: 15 of 15
- Phases: 6
- Checkpoints: 18
- Duration: 1h8m
- Cost: $2.61
- Fresh input tokens: 4620632
- Cache read tokens: 67938744
- Cache write tokens: 0
- Output tokens: 606557

| Model | Tokens | Cost |
| --- | ---: | ---: |
| fireworks-ai/accounts/fireworks/models/minimax-m4 | 13918535 | $1.56 |
| fireworks-ai/accounts/fireworks/models/deepseek-v4p1-flash-1214 | 59247398 | $1.05 |

## Where the time went

| Bucket | Time | Share |
| --- | ---: | ---: |
| Worker model | 43m8s | 63% |
| Worker commands | 7m59s | 12% |
| Worker other | 38s | 1% |
| Gate checks | 1m3s | 2% |
| Review | 14m21s | 21% |
| Other | 1m38s | 2% |

Slowest commands:

| Command | Kind | Count | Time |
| --- | --- | ---: | ---: |
| `good-vibes verify --exec -- go test -race ./...` | other | 1 | 1m16s |
| `mise run phone-audit` | other | 3 | 58s |
| `mise run phone-audit -- --all-themes` | other | 1 | 28s |
| `TMP=/private/var/folders/2l/06jbymcj3mn7yp510wxm_jq40000gn/T/opencode` | other | 2 | 26s |
| `set -e TMPD=$(mktemp -d) cp web/templates/partials.html web/templates/week.html web/static/app.css "$TMPD"/ restore() { cp "$TMPD/partials.html" web/templates/partials.html` | other | 4 | 22s |

Duplicate work:

- `go test -short ./...`: 1 run, 12s; the gate ran `test` 4 times, 43s.
## Phases

### Phase 1: Move the tooling to TypeScript

Tasks:

- [x] Stand up the toolchain: root `package.json`, lockfile, `tsconfig.json` with `tsconfig.scripts.json`, `eslint.config.js`, Prettier config, Node 24 in `mise.toml`, the `tooling-*` tasks, `npm ci` in `mise run setup`, the pre-commit and pre-push jobs, the CI `tooling` job, the fast checks in `good-vibes.toml`, and `node_modules` in `.gitignore` and `.dockerignore`.
- [x] Convert `phone-harness`, `phone-audit`, and `phone-review` to `.ts` with explicit `.ts` imports, a typed DevTools method map, and guards for the info route and the page measurements, keeping zero runtime dependencies.
- [x] Add `scripts/phone-harness.test.ts` and `scripts/phone-review.test.ts` for option parsing, freshness, the cookie jar, clip math, the guards, and DevTools dispatch, prove the converted audit prints the same report as before on the same commit, and update `docs/guides/local-dev.md` and `CONTRIBUTING.md` for the Node pin and the new commands.

Phase totals: 4 checkpoints, 15m50s, $0.39, 11116885 input / 128634 output / 10229522 cache read / 0 cache write tokens

Checkpoints: task-1, task-2, task-3, phase-1-review-2 Review fixes: 1 Integration checks: 0

#### Done

### Task 1: Stand up the toolchain: root `package.json`, lockfile, `tsconfig.json` with…

- Added root `package.json` with exact dev dependencies (`typescript`, `eslint`, `typescript-eslint`, `@eslint/js`,
  `prettier`, `@types/node`), npm scripts, and `package-lock.json`; pinned Node `24.22.2` in `mise.toml`.
- Added `tsconfig.json` solution references, strict `tsconfig.scripts.json` with `erasableSyntaxOnly` and
  `allowImportingTsExtensions`, ESLint flat config with type-aware `recommendedTypeChecked`, and Prettier config at 120
  columns.
- Added `tooling-install`, `tooling-typecheck`, `tooling-lint`, `tooling-format`, and `tooling-test` mise tasks,
  `npm ci` after `lefthook install` in `mise run setup`, and pre-commit Prettier/ESLint plus pre-push typecheck/test
  jobs.
- Added the CI `tooling` job with pinned Node, npm cache keyed on `package-lock.json`, `mise run tooling-install`,
  typecheck, lint, format check, and tests; added `tooling-deps`, `tooling-typecheck`, and `tooling-test` fast checks
  in `good-vibes.toml`.
- Ignored `node_modules/` in `.gitignore` and `.dockerignore`.

### Task 2: Convert `phone-harness`, `phone-audit`, and `phone-review` to `.ts` with explicit `.ts`…

- Converted `scripts/phone-harness.ts`, `scripts/phone-audit.ts`, and `scripts/phone-review.ts` from `.mjs` with explicit
  `.ts` imports, keeping zero runtime dependencies and running directly under Node's type stripping.
- Added a typed DevTools method and event map covering every harness call, plus typed sandbox handles, cookie client,
  viewport, route, action, and clip shapes.
- Added loud runtime guards `parseSandboxInfo` for `GET /dev/sandbox/info` and `parsePageMeasurement` for every
  `measure` result, including all block shapes.
- Pointed the `phone-audit` and `phone-review` mise tasks at the `.ts` files, removed the temporary
  `scripts/tooling.d.ts` placeholder, and exported review helpers with a direct-invocation guard for the next task's
  tests.
- Verified parity against the pre-conversion scripts: both audits print the same 96-check pass line, and both review
  commands produce identical JSON for `/build` at compact width.

### Task 3: Add `scripts/phone-harness.test.ts` and `scripts/phone-review.test.ts` for option…

- Added `scripts/phone-harness.test.ts` covering DevTools message dispatch, the cookie jar (including a live request),
  clip rounding and errors, and the sandbox-info and page-measurement guards.
- Added `scripts/phone-review.test.ts` covering review and audit flag parsing, base URL normalization, route-screen
  naming, freshness resolution, and the sandbox info response guard.
- Added optional socket injection to `CDP` so dispatch tests use a fake socket without opening a browser connection.
- Proved the converted audit matches the pre-conversion `.mjs` script on the same commit: both exit `0` and print the
  identical `phone-audit: 96 checks passed across 16 routes, 3 viewports, and themes paper-turf, almanac` line with no
  stderr diff.
- Updated `docs/guides/local-dev.md`, `CONTRIBUTING.md`, and the stale `.mjs` path references in
  `docs/concepts/phone-ui.md` for the Node 24 pin, `npm ci` in setup, and the tooling commands.

### Phase review fix

- Raised the harness's runtime Node guard to match the Node 24 pin and the converted `.ts` entry points, and updated its
  error message.
- Changed the lefthook Prettier and ESLint jobs to run the installed `node_modules/.bin` binaries through `mise exec`,
  so a missing install fails loudly instead of letting `npx` fetch another version.
- Made `Action` a discriminated union of `wait`, `click`, and `scroll`, added `parseAction` with unit tests, and
  switched `act` on `action.kind` with an exhaustive `never` default.
- Added a `MeasurementBlock` union for `Route.blocks`, `MeasureOptions.blocks`, `blocksFor`, and `measureExpression`,
  and dropped the untyped cast in `validate`.
- Removed the stray shebangs from both test files.

### Phase 2: Publish the scenario catalog

Tasks:

- [x] Add `internal/sandbox/review.go` with the `ReviewScenario` type, the first catalog, and target resolvers that read the seed and store; return a named error when a target cannot be resolved.
- [x] Publish `scenarios` and `active` from `GET /dev/sandbox/info` with paths and groups resolved for the current stage, answer 500 with the reason when a declaration cannot resolve, keep `fixtures` unchanged, and extend `cmd/server/sandbox_test.go` to resolve every catalog target in each stage that declares it.

Phase totals: 2 checkpoints, 7m33s, $0.19, 16095884 input / 72846 output / 15447572 cache read / 0 cache write tokens

Checkpoints: task-4, task-5 Review fixes: 0 Integration checks: 0

#### Done

### Task 4: Add `internal/sandbox/review.go` with the `ReviewScenario` type, the first catalog, and…

- Added `internal/sandbox/review.go` with `ReviewScenario`, `ErrReviewTarget`, `ReviewScenarios`, and
  `ResolveScenarios(ctx, store, seed, stage)`.
- Declared the first 25-scenario catalog across `morning`, `early-loss`, `all-clear`, and `sunday-complete`,
  covering the shared, solo, outsider, history, research, signed-out, live, and settled states in the design table.
- Resolved scenario groups and paths from the live store and seed for `week`, current/history/draft slips, pick
  views, fixed routes, research fixtures, share tokens, and signed-out pages without hand-written row IDs.
- Added `internal/sandbox/review_test.go` for the catalog shape, named resolution failures, and full resolution of
  every target against the seeded morning sandbox including history and share tokens.

### Task 5: Publish `scenarios` and `active` from `GET /dev/sandbox/info` with paths and groups…

- `GET /dev/sandbox/info` now publishes `scenarios` resolved through `sandbox.ResolveScenarios` for the active stage, plus `active` with the signed-in sandbox persona and the request's active group id and name; an unresolvable scenario answers 500 with the named error, and `fixtures` is unchanged.
- Extended `SandboxInfo` and `parseSandboxInfo` in `scripts/phone-harness.ts` with `scenarios` and `active`, including measurement-block validation, and updated the info fixtures and guard tests in `scripts/phone-harness.test.ts` and `scripts/phone-review.test.ts`.
- Extended `cmd/server/sandbox_test.go` to cover the new fields, active persona and group changes, resolution of every scenario declared in each of the four stages, and the 500 answer when the catalog cannot resolve.

### Phase 3: Select state in a review

Tasks:

- [x] Add `selectState` to `scripts/phone-harness.ts` with the stage post, the persona post, the group switch, the `Hx-Request` header, cookie reissue, and validation of `active` against the scenario's persona and group id.
- [x] Add `--scenario`, `--stage`, `--persona`, and `--group` to `scripts/phone-review.ts`, print scenario, stage, persona, group, and group id in the JSON and the summary, refuse an override with `--scenario`, and let `--reuse` accept any stage while still refusing a non-sandbox server and a stale build.
- [x] Document the scenario catalog and the new flags in `docs/guides/local-dev.md` and `docs/reference/sandbox-replay.md`.

Phase totals: 4 checkpoints, 10m39s, $0.37, 9117096 input / 78266 output / 8307698 cache read / 0 cache write tokens

Checkpoints: task-6, task-7, task-8, phase-3-review-2 Review fixes: 1 Integration checks: 0

#### Done

### Task 6: Add `selectState` to `scripts/phone-harness.ts` with the stage post, the persona post…

- Added `selectState(client, { stage, persona, group })` to `scripts/phone-harness.ts`: it reads `GET /dev/sandbox/info`, posts `/dev/sandbox/stage`, `/dev/sandbox/persona`, and `/groups/switch` only when the state differs, sends `Hx-Request: true` with form bodies, and re-reads info after each change so reissued cookies land in the `CookieClient` jar.
- Resolved the declared group scope to the active stage's group id from `info.scenarios`, validated `info.active.persona` and `info.active.groupId` against the target, and returned a `SelectedState` with the client, a cookie snapshot, info, stage, persona, group scope, group id, and group name.
- Signed-out targets return an empty cookie map for `openPage` while keeping the signed-in jar for the catalog read and any stage switch.
- Added `scripts/phone-harness.test.ts` coverage with a fake sandbox server for all three posts, header and form fields, cookie reissue, unchanged-state skips, drifted active-group correction, persona/group validation failures, signed-out behavior, and invalid targets; also verified the path against a live sandbox.

### Task 7: Add `--scenario`, `--stage`, `--persona`, and `--group` to `scripts/phone-review.ts`…

- Added `--scenario`, `--stage`, `--persona`, and `--group` to `scripts/phone-review.ts`, with `--scenario` selecting the catalog declaration's stage, persona, and group, and route/fixture reviews overriding the sandbox's current state through `selectState`.
- Printed the resolved scenario, stage, persona, group, and group id in both the JSON payload and stderr summary, and passed the selected cookie snapshot to `openPage` so signed-out scenarios open with no cookies.
- Refused `--stage`, `--persona`, and `--group` when combined with `--scenario`, validated stage and group names, and let `--reuse` accept any sandbox stage while keeping the sandbox-server and stale-build checks.
- Applied a scenario's declared measurement blocks, actions, provenance, and note, and used the post-switch catalog's resolved path for the page open.
- Updated `docs/guides/local-dev.md` and `docs/reference/sandbox-replay.md` for the scenario catalog, state overrides, JSON fields, and `--reuse` behavior; added unit tests for flag parsing, refusal rules, scenario lookup, and route-state resolution, and verified `week-solo`, `week-shared`, `share-signed-out`, and a route override against a live sandbox.

### Task 8: Document the scenario catalog and the new flags in `docs/guides/local-dev.md` and…

- Documented the `GET /dev/sandbox/info` review scenario catalog in `docs/reference/sandbox-replay.md`: response fields, `scenarios` and `active` shapes, target resolvers, all 25 declared scenarios, signed-out behavior, and resolution failures.
- Documented `phone-review` state selection in both docs: `--scenario`, `--stage`, `--persona`, and `--group`, how scenario blocks and actions apply, how stage/persona/group switches and `active` validation work, and `--reuse` accepting any stage while refusing non-sandbox or stale servers.
- Linked `docs/guides/local-dev.md` to the catalog reference, recorded that signed-out scenarios open with no cookies, and added the scenario catalog and info-route test coverage to the sandbox reference.
- `good-vibes docs lint` reports 0 errors and `rumdl check` passes on both docs.

### Phase review fix

- `routeStateTarget` now derives the group scope for an explicit `--persona` from that persona's catalog scenarios, accepting a single declared group and failing with `pass --group sunday-sandbox or --group me` when the persona declares none or more than one.
- The active group id is used only as the default when `--persona` is absent, so a route review can no longer pair one persona with another persona's group scope.
- Documented the persona-to-group default rule in `docs/guides/local-dev.md`.
- Added `routeStateTarget` tests for `--persona` with a single declared group, an ambiguous persona, and a persona with no declared scenario.

### Phase 4: Capture the whole page

Tasks:

- [x] Add `--full-page` to `scripts/phone-review.ts` and a full-document capture to `scripts/phone-harness.ts` that reports `pageHeight` and neutralizes fixed and sticky chrome for that capture only.

Phase totals: 1 checkpoints, 1m22s, $0.09, 4758219 input / 33091 output / 4346974 cache read / 0 cache write tokens

Checkpoints: task-9 Review fixes: 0 Integration checks: 0

#### Done

### Task 9: Add `--full-page` to `scripts/phone-review.ts` and a full-document capture to…

- Added `--full-page` to `phone-review`, with JSON and stderr summary fields `fullPage` and `pageHeight`, and documented it in `docs/guides/local-dev.md`.
- Added full-document capture to `screenshot` in `phone-harness.ts`: it marks fixed and sticky elements, injects a `position: static !important` style for that capture only, waits for layout, clips to the full document with `captureBeyondViewport`, and restores the page in a `finally` block.
- Kept ordinary viewport captures and `--clip` captures unchanged, and added harness unit tests covering full-page capture, style neutralization/restoration, and untouched viewport/clip behavior.
- Added review CLI tests for `--full-page` parsing and the `--clip` conflict.
- `npm run format`, `npm run typecheck`, `npm run lint`, `npm test`, and `mise run phone-review -- --scenario slip-history-lost --full-page --viewport compact` all pass; the review reported `pageHeight` 2039 with `fullPage: true`.

### Phase 5: Measure layout and judge it with tested rules

Tasks:

- [x] Add the `layout` measurement block to `scripts/phone-harness.ts` that returns text geometry, clipping facts, and deduped color pairs with composited backgrounds, marking image and gradient backgrounds unmeasured.
- [x] Add `scripts/phone-rules.ts` with the squeeze, clip, and contrast rules, the `sr-only` and intentional-truncation exclusions, finding objects, and allowance matching against `scripts/phone-allow.json`.
- [x] Add `scripts/phone-rules.test.ts` under `node:test` covering each rule's edges, the exclusions, WCAG math, and the recorded broken-screen numbers.

Phase totals: 5 checkpoints, 17m36s, $0.50, 15083671 input / 176296 output / 14034692 cache read / 0 cache write tokens

Checkpoints: task-10, task-11, task-12, phase-5-review-2, phase-5-review-3 Review fixes: 2 Integration checks: 0

#### Done

### Task 10: Add the `layout` measurement block to `scripts/phone-harness.ts` that returns text…

- Added the `layout` measurement block to `scripts/phone-harness.ts` alongside `pickBoard`, `signals`, and `research`, with typed `LayoutMeasurement`, `LayoutText`, `LayoutBox`, and `LayoutContrast` interfaces and a strict parser in `parsePageMeasurement`.
- The page collector records document height, visible direct-text elements with stable CSS paths, text and computed font values, line count and max line width from text ranges, clipping fields (`clientWidth`, `scrollWidth`, `overflowX`, `textOverflow`, `whiteSpace`, `lineClamp`), title/aria-label and `sr-only` flags, and deduped color pairs.
- Backgrounds are composited through transparent ancestor layers over the white canvas, and elements behind an image or gradient are marked `backgroundUnmeasured: true` with `background: null`. Computed colors in `oklch` and other browser-serialized spaces are normalized to `rgb()`/`rgba()` via a 1×1 canvas fallback.
- Visible elements whose `scrollWidth` exceeds `clientWidth + 1` are reported in `boxes` with `childCount` and `overflowX`.
- Updated `parseSandboxInfo` block validation to accept `layout`, extended `phone-harness.test.ts` with layout parse and guard coverage, and verified a real sandbox page in headless Chrome: 118 text entries, 11 overflow boxes, 43 deduped contrast pairs, a gradient block flagged unmeasured, and a narrow column producing 18 lines with `maxLineWidth` under 10px.

### Task 11: Add `scripts/phone-rules.ts` with the squeeze, clip, and contrast rules, the `sr-only`…

- Added `scripts/phone-rules.ts` with pure `judgeSqueezed`, `judgeClipped`, `judgeContrast`, and combined `judgeLayout` functions that turn a `layout` measurement plus scenario context into typed `Finding` objects.
- Implemented the squeezed rule for long text wrapped into at least three very narrow lines and for multi-character text in a near-zero client width, with `sr-only` and intentional-truncation exclusions.
- Implemented the clipped rule for `scrollWidth > clientWidth + 1` under `overflow-x: hidden` or `clip`, skipping `sr-only`, ellipsis-with-title/aria or line-clamped text, and elements inside their own `overflow-x: auto` or `scroll` container; text and box records are cross-referenced so one element yields one finding.
- Implemented WCAG luminance and contrast math, including alpha compositing, 4.5:1 normal and 3:1 large-text thresholds at 24px or 18.66px bold, and `unmeasuredContrast` reporting for null backgrounds, unmeasured backgrounds, and unparseable colors instead of failing.
- Added typed allowance parsing and loading from `scripts/phone-allow.json` (created as an empty array), exact scenario/rule/selector matching, used/stale/invalid separation, and deterministic `formatFinding` / `formatAllowance` output naming scenario, stage, persona, group, viewport, theme, and measured numbers.

### Task 12: Add `scripts/phone-rules.test.ts` under `node:test` covering each rule's edges, the…

- Added `scripts/phone-rules.test.ts` with 29 `node:test` cases covering every exported rule helper, the squeeze and clip edges, `sr-only` and intentional-truncation exclusions, scroll-container handling, text/box deduplication, WCAG luminance and contrast math including alpha compositing and large-text thresholds, unmeasured contrast reporting, finding and allowance formatting, allowance parsing/loading/matching/staleness, and `judgeLayout` counts.
- Recorded the broken-screen numbers by temporarily checking out the pre-fix templates and stylesheet, measuring the settled-slip header, solo-week schedule column, and dark-page link in the real sandbox, then restoring the working tree; the tests assert the header squeeze, clipped outcome stamp, dark-page link contrast (2.08:1), and the measured schedule-column boundary.
- `npm run typecheck`, `npm run lint`, `npm run format:check`, and `npm test` all pass; all 55 TypeScript tests pass.

### Phase review fix

- Layout text entries now record `wordCount` from the full normalized `rawText` before the 120-character sample cap, and `parseLayout` guards the new field.
- `isSqueezed` uses the measured `wordCount` for the one-word-per-line branch instead of recounting the truncated text sample, so long ordinary paragraphs no longer fire.
- Added a `phone-rules.test.ts` fixture for a paragraph longer than 120 characters rendering several lines at five words per line and asserting it is not squeezed.
- Retained the earlier layout fixes: rendered-rect width fallback for inline boxes, per-entry `inScrollContainer`, separate own and ancestor label facts, and the recorded one-word schedule column failure.

### Phase 6: Walk the catalog in the audit

Tasks:

- [x] Replace route discovery in `scripts/phone-audit.ts` with the catalog, grouped by stage, persona, and group, add `--stage` and `--scenarios`, report scenario, stage, persona, and group on every failure, and fail loudly when a scenario cannot resolve.
- [x] Enforce the new rules in the audit after a first run that reports counts per rule, record the known-open findings as named allowances with reasons, fail on a stale or reasonless allowance, and record the elapsed time and check count in the phase handoff.
- [x] Update the enforcement section of `docs/concepts/phone-ui.md` to describe the catalog, the new rules, and allowances.

Phase totals: 2 checkpoints, 15m10s, $1.06, 15890106 input / 113576 output / 15141464 cache read / 0 cache write tokens

Checkpoints: sync, final Review fixes: 0 Integration checks: 0

#### Done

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

## Final gate

- Rounds used: 1; verify failures: 0
- Final verify: passed
- Follow-ups:
  - [Tests] scripts/phone-rules.test.ts:227 — the long-paragraph fixture passes the full 250-character string as `text`, and `makeText` derives `wordCount` from that same full string, so it asserts nothing about the defect it exists to pin: reverting `isSqueezed` to count words from `text.text` still yields about 45 words over 9 lines and the test still passes. Fix: give the fixture the shape the collector really produces, `text: longParagraph.slice(0, 120)` with `wordCount` set to the full count (45), and keep asserting it is not squeezed, so the case fails if the rule counts the sample again.

## Ship

- Sync: main 35de1e6 → cd7670c; resolved scripts/phone-audit.mjs; folded 5 checkpoint(s)
- Recipe: ask
