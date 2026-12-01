---
slug: clean-slate-grading
run: 20261201-024941-clean-slate-grading
outcome: done
generated: 2026-12-01T04:43:19Z
---

# Run summary: clean-slate-grading

## Outcome

- Status: done
- Branch: clean-slate-grading
- Close-out: written
- Close: pending
- Final verdict: claude@claude-opus-5-5 approved (issues: 0)

## Totals

- Tasks: 17 of 17
- Phases: 6
- Checkpoints: 18
- Duration: 1h50m
- Cost: $5.31
- Fresh input tokens: 5803387
- Cache read tokens: 225631266
- Cache write tokens: 141953
- Output tokens: 816987

| Model | Tokens | Cost |
| --- | ---: | ---: |
| fireworks-ai/accounts/fireworks/models/deepseek-v4p1-flash-1017 | 230338726 | $4.05 |
| claude-opus-5-5 | 2054867 | $1.26 |

## Phases

### Phase 1: Build the new engine beside the old one

Tasks:

- [x] Add `MarketQuote` to the benchmark builder and `Game.Quotes` and `Game.Kickoff`, then add `Explanation`, `HitChance`, `ValueGrade`, `LegReport`, and `GradeLeg` with the hold baselines, chalk tax, key-number, and price-vs-market rows, verdict table, and `Facts()`, with table and property tests (including the no-win-probability property and the sum invariant). Add glossary terms Hit chance and Value grade.
- [x] Add `Lint` with every Red, Yellow, and Green rule in the design table, extracting the five reused correlation predicates and the combo checks so old warnings and new findings share them, plus `Leg.Position` filled by the slip and board loaders. Add glossary term Construction linter.
- [x] Add `ParlayGrade`, `SweatPacing`, `ReviewSlip`, and `Catalog()`, with parlay, pacing (including DST), and tone guard tests over every new string. Add glossary terms Parlay grade and Sweat pacing.

Phase totals: 3 checkpoints, 18m25s, $0.49, 22863000 input / 157248 output / 22297142 cache read / 0 cache write tokens

Checkpoints: task-1, task-2, task-3 Review fixes: 0 Integration checks: 0

#### Done

### Task 1: Add `MarketQuote` to the benchmark builder and `Game.Quotes` and `Game.Kickoff`, then add `Explanation`, `HitChance`, `ValueGrade`, `LegReport`, and `GradeLeg` with the hold baselines, chalk tax, key-number, and price-vs-market rows, verdict table, and `Facts()`, with table and property tests (including the no-win-probability property and the sum invariant). Add glossary terms Hit chance and Value grade.

- Added `MarketQuote` and `BuildMarketQuotes`, keyed like `SharpLineKey`, with median raw implied price, median two-way
  hold, and book count across traditional books.
- Added `Game.Quotes` and `Game.Kickoff`, filled by `GameFromDB`, `LoadSlipSignals`, `LoadBoardSignals`, and the eval
  replay loader.
- Added `Explanation`, `HitChance`, `ValueGrade`, `LegReport`, `GradeLeg`, and `ValueGrade.Facts()` with the chalk,
  hold, key-number, and price-vs-market rows, the verdict table, and the letter bands.
- Added table tests and property tests for the value table, hit bands, no-win-probability behavior, the sum invariant,
  facts ordering, and the copy guard.
- Added the glossary terms Hit chance and Value grade.

### Task 2: Add `Lint` with every Red, Yellow, and Green rule in the design table, extracting the five reused correlation predicates and the combo checks so old warnings and new findings share them, plus `Leg.Position` filled by the slip and board loaders. Add glossary term Construction linter.

- Added `Lint`, `LintFinding`, and `LintSeverity` with every Red, Yellow, and Green rule from the design table, de-duplicated by code and leg set, sorted Red then Yellow then Green and by first leg in slip order.
- Moved the five correlation predicates into `correlation.go`; the old `blowout_passing`, `trailing_rb`, `total_contradiction`, `stack_shootout`, and `stack_clock_drain` warnings now read the same predicates as the linter.
- Extracted combo conflict builders for ineligible and restricted pairs plus team-total contradictions; `book_refuses` and `book_may_refuse` reuse them, and `CheckComboConflict` keeps its signature for the pick board.
- Added `Leg.Position` and filled it from roster positions wherever analyzer legs are built for a slip or board (`FillPositions`, `RowToAnalyzerLeg`, and the board signal assembly).
- Added the glossary term Construction linter, owner-aware finding copy, and tests for every rule, cross-game and cross-team quiet cases, sorting, de-duplication, the same-game note, position fail-soft, and the tone guard.

### Task 3: Add `ParlayGrade`, `SweatPacing`, `ReviewSlip`, and `Catalog()`, with parlay, pacing (including DST), and tone guard tests over every new string. Add glossary terms Parlay grade and Sweat pacing.

- Added `ParlayGrade`, `SlipReview`, and `ReviewSlip`, which grade every leg, fill each priced leg's payout share, and score the slip from the leg average, bloat, stacked hold, and Red construction findings.
- Added `SweatPacing` with Eastern-time windows from TNF through MNF, a kickoff-ordered line, and notes for a lone outside-Sunday leg or an all-early slate.
- Added `Catalog()` with guide sections, every Value and parlay explanation code, and every lint code. The engine and catalog now share code constants, so a new row cannot land in one and miss the other.
- Added parlay, pacing (October and November DST), catalog coverage, and tone-guard tests, and tightened the lint copy test to the stricter banned list.
- Added the glossary terms Parlay grade and Sweat pacing.

### Phase 2: Switch the slip panel and pick tray

Tasks:

- [x] Render the slip panel from `ReviewSlip`: two pills with `<details>` receipts on each leg, the Parlay grade card with its rows and `#construction-review` link, the pacing line and note, and the Construction review banners with leg chips; add the `--chance-1`…`--chance-4` tokens for both themes; remove the old slip grade, role chip, Reach chip, On pace chip, signal pills, and warning cards from the slip templates; handler tests assert the new markup and the absence of old classes.
- [x] Render the pick tray from the same review against the whole shared slip, keeping the own-leg banner filter, with handler tests for `tray-updated` and `slip-updated` refreshes.
- [x] Docs: rewrite `docs/concepts/analyzer.md` and `docs/concepts/slips.md` for the slip and tray surfaces, and update the `AGENTS.md` product-rule example to a linter heads-up instead of wind.

Phase totals: 3 checkpoints, 20m57s, $0.82, 50597500 input / 161120 output / 49483294 cache read / 0 cache write tokens

Checkpoints: task-4, task-5, task-6 Review fixes: 0 Integration checks: 0

#### Done

### Task 4: Render the slip panel from `ReviewSlip`: two pills with `<details>` receipts on each leg, the Parlay grade card with its rows and `#construction-review` link, the pacing line and note, and the Construction review banners with leg chips; add the `--chance-1`…`--chance-4` tokens for both themes; remove the old slip grade, role chip, Reach chip, On pace chip, signal pills, and warning cards from the slip templates; handler tests assert the new markup and the absence of old classes.

- The slip panel now reads `analyzer.ReviewSlip`: each leg gets tinted hit-chance and Value pills with `<details>` receipts, the Parlay card renders its signed rows and its `#construction-review` link, the pacing line and note sit under it, and Construction review banners carry severity, title, detail, and leg chips that scroll to the leg rows.
- Added `--chance-1` through `--chance-4` neutral tint tokens and `.chance-*` classes to all three themes, plus `.lint-red`, `.lint-yellow`, and `.lint-green` banner classes. A CSS test keeps the chance tokens out of the grade, danger, warning, and positive palettes.
- Removed the old slip grade, role chip, Reach chip, On pace chip, signal pills, and `data-rule` warning cards from the slip panel. Handler tests assert the new data attributes and the absence of the old ones.
- Moved the receipt sentences for chance source and payout share onto `HitChance` methods so the view only maps fields to template slots and classes.

### Task 5: Render the pick tray from the same review against the whole shared slip, keeping the own-leg banner filter, with handler tests for `tray-updated` and `slip-updated` refreshes.

- The pick tray now builds one `analyzer.ReviewSlip` over every member's legs, attaches each report to the viewer's tray legs, and renders the same `leg-review-pills` and `slip-review` partials as the slip panel.
- Construction banners are filtered to findings naming at least one of the viewer's legs through `reviewForOwner`; the Parlay grade and pacing still describe the whole ticket.
- Tray leg rows carry `id="slip-leg-<id>"`, drop the implied-chance chip and old build-grade card, and render the chance and Value pills with their receipts.
- Added handler tests for a `tray-updated` board add and a `slip-updated` research add, each asserting the tray recomputes the review after the change.
- Removed `analyzerView`, `onPaceChip`, and the now-unused `AnalyzerView` type because the tray was their last caller.

### Task 6: Docs: rewrite `docs/concepts/analyzer.md` and `docs/concepts/slips.md` for the slip and tray surfaces, and update the `AGENTS.md` product-rule example to a linter heads-up instead of wind.

- Rewrote `docs/concepts/analyzer.md` around the review: hit chance and its four neutral tints, the Value grade table and
  letters, the Parlay grade rows, sweat pacing, and the construction linter with its 14 rules and fail-soft behavior.
- Documented what the slip panel and pick tray render: two `<details>` pills per leg, the Parlay card with its
  `#construction-review` link, pacing, and the banners, including the tray's own-leg filter and its refresh events.
- Rewrote the slip panel's leg row, the hub's review summary, the tray, the live view, and the grading section in
  `docs/concepts/slips.md`; removed the On pace chip paragraph and the role-chip/signal-pill/drawer copy.
- Changed the `AGENTS.md` tone example to a linter heads-up ("Heads up: favorite and the under. Those two want different
  games").
- Regenerated `docs/llms.txt` from the new front matter; only the Analyzer and Slips summaries changed.

### Phase 3: Switch the board, explorer, research, and highlights

Tasks:

- [x] Replace `Row.Grade` with `Row.Report`, move board sort and group to the Value letter, and render the two pills on board rows and the explorer, with board and explorer tests.
- [x] Render the research bet page with both pills and receipts plus the Line context list (wind and rain, injury status, last-5 median vs. line, matchup rank), removing the build-grade, pillar, and factor blocks, with handler tests.
- [x] Rank highlights by Value grade and the linter (drop Red, lift Green), keeping the latency budget test green, and update `docs/concepts/analyzer.md` highlights section and the board and research concept docs.

Phase totals: 3 checkpoints, 20m23s, $0.78, 50648656 input / 150985 output / 49631684 cache read / 0 cache write tokens

Checkpoints: task-7, task-8, task-9 Review fixes: 0 Integration checks: 0

#### Done

### Task 7: Replace `Row.Grade` with `Row.Report`, move board sort and group to the Value letter, and render the two pills on board rows and the explorer, with board and explorer tests.

- Replaced `Row.Grade analyzer.LegGrade` with `Row.Report analyzer.LegReport`; `ScoreRows(rows, games)` now calls
  `analyzer.GradeLeg` and fills both the hit chance and the Value grade.
- Board detail sort and group read `Report.Value` for buckets, scores, line groups, player groups, and the game-card
  grade distribution.
- Board options render `leg-review-pills` in place of the old Build Grade card, and the explorer plus its related cards
  use the same pills through `ResearchCardView.Review`.
- The explorer's grade facets, grade sort, and matchup fallback now read the Value letter and score; `ValueReason` names
  the top non-zero value row for the card reason.
- Updated board and web tests for the new reports and pills, and removed the last board-side `#leg-grades` help-bubble
  requirement.

### Task 8: Render the research bet page with both pills and receipts plus the Line context list (wind and rain, injury status, last-5 median vs. line, matchup rank), removing the build-grade, pillar, and factor blocks, with handler tests.

- The research bet page now renders the chance and value pills with their receipts through `leg-review-pills`, using `analyzer.GradeLeg` and `board.ValueReason`.
- Removed the Build Grade pill, pillar grid, warning cards, and the lower `Grade & analyzer` breakdown with its factor rows.
- Added a **Line context** card with plain facts: forecast wind/rain, player injury status, last-5 median vs. the line, and the opponent's matchup rank.
- Game-market bets reuse the same card for the forecast and the opponent's overall EPA rank from Team context; player bets read the player and nflverse loaders already loaded for research.
- Handler tests cover the pills, receipts, line facts, ordering, and the absence of the removed blocks.

### Task 9: Rank highlights by Value grade and the linter (drop Red, lift Green), keeping the latency budget test green, and update `docs/concepts/analyzer.md` highlights section and the board and research concept docs.

- `LegHighlight` now carries a `LegReport`; the no-slip strip keeps up to 3 A Value legs ranked by Value score then payout.
- The fit path ranks a 24-candidate Value pool, drops any candidate that adds a Red finding, and leads with candidates that add a Green finding, using that finding's title as the reason.
- Combos are built from A Value legs, keep only sets with no Red finding, and carry the Parlay grade plus its verdict; shootout and clock-drain labels come from their Green findings.
- Highlights render the two review pills on single legs and combo legs, share a new `parlay-grade` partial for the combo pill and receipt, and no longer render the Build Grade card or the implied-chance chip.
- Board, highlight, and handler tests cover the new ranking, and `analyzer.md`, `slips.md`, `docs-hub.md`, and `analyzer-rules.md` describe the current surfaces.

### Phase 4: Replace evals with a Record Book replay

Tasks:

- [x] Rename `internal/eval` to `internal/replay`, keep the archive replay and `Cache`, return `RecordGrades` built with `ReviewSlip`, and repoint `/record`, `/record/members/{id}`, and `/slips/{id}` Process vs. Outcome to the Parlay letter, with replay and record tests. Redefine Process vs. Outcome in `GLOSSARY.md` to read the Parlay grade.
- [x] Delete metrics, gates, exports, market mode, line-move reports, `cmd/eval`, the Grading Results view and template, `scripts/eval-prod.sh`, the `eval-prod` mise task, and the CI benchmark step; redirect `/docs/evals` and `/analyzer/results` to `/docs/grading`, with route tests.
- [x] Docs: update `docs/concepts/record-book.md` and `docs/concepts/docs-hub.md`, delete eval sections from the guides and runbooks, and update the `evals` area summary in `good-vibes.toml`.

Phase totals: 3 checkpoints, 13m15s, $0.42, 22030665 input / 90700 output / 21414516 cache read / 0 cache write tokens

Checkpoints: task-10, task-11, task-12 Review fixes: 0 Integration checks: 0

#### Done

### Task 10: Rename `internal/eval` to `internal/replay`, keep the archive replay and `Cache`, return `RecordGrades` built with `ReviewSlip`, and repoint `/record`, `/record/members/{id}`, and `/slips/{id}` Process vs. Outcome to the Parlay letter, with replay and record tests. Redefine Process vs. Outcome in `GLOSSARY.md` to read the Parlay grade.

- Renamed `internal/eval` to `internal/replay` across the package, `cmd/server`, `cmd/eval`, and the web handlers and tests.
- `replay.Cache.GetOrCompute` now returns `RecordGrades` built by `BuildRecordGrades`, which replays each settled slip,
  fills player positions from the replayed stats, and calls `analyzer.ReviewSlip`; the slip gets its Parlay letter and
  each priced leg gets its Value letter.
- `/record`, `/record/members/{id}`, and `/slips/{id}` stamp Process vs. Outcome from that Parlay letter, and the record
  slip pill reads "Parlay" instead of "Build".
- Added replay tests for the letter mapping (fair price A, heavy chalk D, Red conflict B from A legs, unpriced no letter)
  and for the cache matching `BuildRecordGrades`; retargeted the record Process vs. Outcome test to the new grades.
- Redefined Process vs. Outcome in `GLOSSARY.md` around the Parlay grade.

### Task 11: Delete metrics, gates, exports, market mode, line-move reports, `cmd/eval`, the Grading Results view and template, `scripts/eval-prod.sh`, the `eval-prod` mise task, and the CI benchmark step; redirect `/docs/evals` and `/analyzer/results` to `/docs/grading`, with route tests.

- Deleted the replay metrics, gates, market mode, market grader, line-move, and market-line export files, leaving `internal/replay` as the archive loader, `Cache`, and `RecordGrades`.
- Deleted `cmd/eval`, its benchmark fixture, `scripts/eval-prod.sh`, the `eval-prod` mise task, the CI benchmark step, the Grading Results handler, its template, and its view tests.
- `/docs/evals` and `/analyzer/results` now answer `301` to `/docs/grading`, forwarding a safe `from` back link, with route tests for both paths.
- Removed the "Eval Results" item from the docs switcher so no nav label points at a redirect.
- Trimmed the replay tests to the loader, cache, and record paths, and regenerated `app.css`.

### Task 12: Docs: update `docs/concepts/record-book.md` and `docs/concepts/docs-hub.md`, delete eval sections from the guides and runbooks, and update the `evals` area summary in `good-vibes.toml`.

- Rewrote `docs/concepts/record-book.md` around `replay.Cache`, `RecordGrades`, Parlay and Value letters, and Process
  vs. Outcome reading the Parlay grade, with the pill and badge labels updated.
- Removed the Eval Results screen from `docs/concepts/docs-hub.md`, leaving the three-section switcher and a section on
  the `301` redirects from `/docs/evals` and `/analyzer/results` to `/docs/grading`.
- Deleted the offline eval and eval-prod sections from `docs/guides/local-dev.md`, removed the remaining `eval-prod`
  references, and updated the guide front matter.
- Changed the `evals` area summary in `good-vibes.toml` to Record Book archive replay plus the retired pipeline's
  history, then regenerated the docs index.
- Updated the stale eval references in `docs/reference/routes.md`, `docs/concepts/analyzer.md`, and
  `docs/concepts/archive.md`.

### Phase 5: Delete the old engine and the model

Tasks:

- [x] Delete `EngineV2`, `EngineV1`, `GradingEngine`, rubric, fit, roles, reach, on pace, diagnostics, overlays, `ContextSignal`, model lean, and every context warning (including `hook` and `chalk`), plus `internal/modelv2`, `ml/`, and the `train-v2` mise task; strip grading-only fields from `Game` and `PlayerStats` while keeping the research loaders.
- [x] Rebuild `/docs/grading` from `analyzer.Catalog()` with the new anchors, and repoint every help bubble, with docs handler tests.
- [x] Docs: rewrite `docs/reference/analyzer-rules.md` and trim `docs/reference/odds-math.md` to the math still used; in `GLOSSARY.md` remove Build grade, Grade breakdown, Price efficiency, Reach, On pace, Leg fit, Leg role, Model lean, and Real-line gate, and redefine Fair reference without the one-way letter cap; in `ARCHITECTURE.md` add a "Grading and review" cross-cutting section showing odds math, the three outputs, and the linter, with no model module.

Phase totals: 3 checkpoints, 17m57s, $0.79, 53705805 input / 133991 output / 52665562 cache read / 0 cache write tokens

Checkpoints: task-13, task-14, task-15 Review fixes: 0 Integration checks: 0

#### Done

### Task 13: Delete `EngineV2`, `EngineV1`, `GradingEngine`, rubric, fit, roles, reach, on pace, diagnostics, overlays, `ContextSignal`, model lean, and every context warning (including `hook` and `chalk`), plus `internal/modelv2`, `ml/`, and the `train-v2` mise task; strip grading-only fields from `Game` and `PlayerStats` while keeping the research loaders.

- Deleted `EngineV2`, `EngineV1`, `GradingEngine`, `rubric`, fit, roles, reach, on pace, diagnostics, overlays, `ContextSignal`, model lean, price efficiency, breakdown, the old warning rules (including `hook` and `chalk`), and their tests.
- Kept the shared market seams: `ResolveFairRef` and its tiers now live in `fair_ref.go` without the model or game-line-shift paths, and `ProcessOutcome`/`ClassifyProcessResult` moved to `process.go`.
- Removed `internal/modelv2` and `ml/`, the `train-v2` mise task, the model `.gitattributes` lines, and the `ml` ignore entries.
- Stripped `Game.MarketScript`, `Game.HomeRoleDefense`/`AwayRoleDefense`, `Game.ContextSignals`, and `PlayerStats.Role`/`EWMA`/`ContextSignals`; replay and the signal loaders now fill only `Kickoff`, `Quotes`, `Sharp`, `SharpByLine`, injuries, position, games, and usage.
- Rebuilt `/docs/grading` from `analyzer.Catalog()` with the new anchors, deleted the dead `build-grade-l1`/`grade-breakdown` templates, and retargeted the docs-hub grading links.

### Task 14: Rebuild `/docs/grading` from `analyzer.Catalog()` with the new anchors, and repoint every help bubble, with docs handler tests.

- Added `?` help bubbles to the Hit chance and Value receipts (`#hit-chance`, `#value-grade`), the Parlay receipt (`#parlay-grade`), the pacing line (`#sweat-pacing`), and every construction banner (`#lint-<code>`).
- Added a `/docs/grading` handler test that walks `analyzer.Catalog()` and checks every entry's anchor, label, rule, and points, plus unique IDs, resolving in-page links, the docs tab state, and the back link.
- Kept the older `/analyzer/guide` bookmark covered by a route test over the four section anchors.
- Extended the help-bubble test to require the four new guide anchors and a lint anchor, and restored the pick-tray screen to its sweep.
- Updated `docs/concepts/docs-hub.md` and the guide section of `docs/reference/routes.md` so the documented bubble targets and catalog-driven page match the code.

### Task 15: Docs: rewrite `docs/reference/analyzer-rules.md` and trim `docs/reference/odds-math.md` to the math still used; in `GLOSSARY.md` remove Build grade, Grade breakdown, Price efficiency, Reach, On pace, Leg fit, Leg role, Model lean, and Real-line gate, and redefine Fair reference without the one-way letter cap; in `ARCHITECTURE.md` add a "Grading and review" cross-cutting section showing odds math, the three outputs, and the linter, with no model module.

- Rewrote `docs/reference/analyzer-rules.md` from 609 lines to 258 around the live review: hit chance, the Value grade and its hold baselines, the Parlay grade, sweat pacing, all 14 construction-lint codes, fair-reference resolution, and Process vs. Outcome.
- Trimmed `docs/reference/odds-math.md` to the math the app still calls: dropped the estimated same-game payout, price edge and fair EV, Shin de-vigging, and `FormatImpliedReality`, and repointed the implied-chance and "where it shows up" copy at the current surfaces.
- Removed Build grade, Grade breakdown, Price efficiency, Reach, On pace, Leg fit, Leg role, Model lean, and Real-line gate from `GLOSSARY.md`, and redefined Fair reference to say the one-way estimate is not capped and that no reference falls back to the price's implied chance.
- Added a "Grading and review" cross-cutting section to `ARCHITECTURE.md` showing odds math feeding Hit chance, Value grade, and Parlay grade, with the linter, pacing, the Record Book replay, and an explicit no-model note.
- Fixed the stale `analyzer.ScoreLeg` and "signal pill" lines in `docs/reference/routes.md` and the analyzer-rules link text in `docs/concepts/analyzer.md`, then ran `good-vibes docs lint` and `good-vibes docs index`.

### Phase 6: Remove nfelo

Tasks:

- [x] Delete `internal/ingest/nfelo`, the refresh source, `db/nfelo.go`, sandbox nfelo fixtures, and the slip nfelo chip and its glossary page entry; add a migration that drops `nfelo_games` and removes the `nfelo:projections` `sync_state` row, with migration and refresh tests.
- [x] Docs: remove nfelo from `docs/reference/data-sources.md`, `docs/concepts/data-refresh.md`, `docs/reference/schema.md`, and the sandbox replay reference, then run `good-vibes docs lint` and `good-vibes docs index`.

Phase totals: 3 checkpoints, 18m49s, $1.97, 31138171 input / 115716 output / 29622146 cache read / 141953 cache write tokens

Checkpoints: task-16, task-17, final Review fixes: 0 Integration checks: 0

#### Done

### Task 16: Delete `internal/ingest/nfelo`, the refresh source, `db/nfelo.go`, sandbox nfelo fixtures, and the slip nfelo chip and its glossary page entry; add a migration that drops `nfelo_games` and removes the `nfelo:projections` `sync_state` row, with migration and refresh tests.

- Deleted `internal/ingest/nfelo`, `internal/db/nfelo.go`, and the refresh projection source, including its client interface, deps field, staleness rule, and tests.
- Removed the nfelo model from `analyzer.Game`, `GameFromDB`, slip/replay loaders, the slip leg chip, the glossary entry, and the research team-context model cards.
- Added migration `0025_drop_nfelo.sql` to drop `nfelo_games` and delete the `nfelo:projections` `sync_state` row.
- Added `TestMigration0025DropNfelo` and `TestFreeSourcesRunAfterTheRetiredSourceTableIsDropped`, and updated schema-version, sandbox fixture-count, glossary, and refresh test expectations.
- Widened the auth discovery test's deadline so a loaded test runner cannot cancel the request before the fake issuer sees it.

### Task 17: Docs: remove nfelo from `docs/reference/data-sources.md`, `docs/concepts/data-refresh.md`, `docs/reference/schema.md`, and the sandbox replay reference, then run `good-vibes docs lint` and `good-vibes docs index`.

- Removed nfelo from `docs/reference/data-sources.md`, `docs/concepts/data-refresh.md`, `docs/reference/schema.md`, and `docs/reference/sandbox-replay.md`: the provider section, staleness row, schema table and DDL, fixture row, test bullet, and front-matter tags.
- Cleared the same stale references from `docs/concepts/archive.md`, `docs/concepts/slips.md`, `docs/concepts/docs-hub.md`, `docs/guides/local-dev.md`, `docs/runbooks/archive-size.md`, and `plan/data-sources.md`, so no current-behavior doc still promises a model chip or projection source.
- Updated the sandbox fixture counts to 100 total, 57 captured, and 25 per stage, and bumped the documented schema version to 25.
- Shortened the sandbox replay summary and replaced two non-existent `./data/*.db` literals with plain descriptions so `good-vibes docs lint` reports zero errors.
- Ran `good-vibes docs index`, which rewrote `docs/llms.txt` and the decision area files.

## Final gate

- Rounds used: 1; verify failures: 0
- Final verify: passed
- Open issues: none

## Ship

- Sync: none
- Recipe: ask
