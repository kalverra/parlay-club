---
slug: build-tab-revamp
run: 20261229-170803-build-tab-revamp
outcome: done
generated: 2026-12-29T18:02:48Z
---

# Run summary: build-tab-revamp

## Outcome

- Status: done
- Branch: build-tab-revamp
- Close-out: written
- Close: pending
- Final verdict: agy@gemini-4-neon-medium approved (issues: 0)
- Final verdict: docs:agy@gemini-4-neon-medium approved (issues: 0)

## Totals

- Tasks: 11 of 11
- Phases: 4
- Checkpoints: 14
- Duration: 52m27s
- Cost: $—
- Fresh input tokens: 2944582
- Cache read tokens: 45089882
- Cache write tokens: 0
- Output tokens: 382724

| Model | Tokens | Cost |
| --- | ---: | ---: |
| gemini-helium-medium | 37848870 | $— |
| gemini-4-neon-medium | 10568318 | $— |

## Where the time went

| Bucket | Time | Share |
| --- | ---: | ---: |
| Worker (split unknown) | 35m43s | 68% |
| Gate checks | 4m2s | 8% |
| Review | 10m23s | 20% |
| Other | 2m19s | 4% |

## Phases

### Phase 1: Strict +EV math, glossary amendment, and inline term explainers

Tasks:

- [x] Add `ExpectedValue` and `ComputeEV` to `internal/analyzer` (strictly positive only for `sharp`, `consensus`, and `two_way` `FairRef` at `EVPct >= 0.5`, leaving `PriceTag` and `ParlayGrade` unchanged) and wire it onto `LegReport` with unit tests.
- [x] Amend `GLOSSARY.md` (lift `_Avoid:_ +EV, edge` under **Price tag** and add **Positive expected value (+EV)**, **Vig (hold)**, **Fair odds**, and **SGP tax**), update the tone note in `AGENTS.md` and `docs/concepts/analyzer.md`, and add matching layman's entries to `glossaryEntries` in `internal/web/docs.go`.
- [x] Add the reusable `term-tip` template helper and partial (reading directly from `glossaryEntries` with a link to `/docs/glossary#term-<slug>`) and verify rendering and anchor integrity in `internal/web` tests.

Phase totals: 3 checkpoints, 7m37s, $—, 5507866 input / 40051 output / 5096979 cache read / 0 cache write tokens

Checkpoints: task-1, task-2, task-3 Review fixes: 0 Integration checks: 0

#### Done

### Task 1: Add `ExpectedValue` and `ComputeEV` to `internal/analyzer` (strictly positive only for…

- Added `ExpectedValue` and `ComputeEV(leg Leg, fair FairRef)` in `internal/analyzer/ev.go`, marking `Valid` only for `FairSourceSharp`, `FairSourceConsensus`, and `FairSourceTwoWay` with valid odds and probability (`0 < prob < 1`), and `Positive` strictly at `EVPct >= 0.5` (with `1e-9` float boundary slack).
- Wired `EV ExpectedValue` onto `analyzer.LegReport` and populated it in `GradeLeg` using the `FairRef` already resolved there, leaving `PriceTag`, `ValueGrade`, and `ParlayGrade` scoring untouched.
- Factored `hitChanceFromRef` out of `hitChanceFor` in `internal/analyzer/value.go` so `GradeLeg` calls `ResolveFairRef` once while `FairProbResolver.ForLegs` keeps the same behavior.
- Added table-driven unit tests for `ComputeEV` and `GradeLeg` EV wiring in `internal/analyzer/ev_test.go`.

### Task 2: Amend `GLOSSARY.md` (lift `_Avoid:_ +EV, edge` under **Price tag** and add **Positive…

- Amended `GLOSSARY.md` to lift `edge` and `+EV` from **Price tag**'s `_Avoid:_` line and added **Positive expected value (+EV)**, **Vig (hold)**, **Fair odds**, and **SGP tax**.
- Updated the tone rule in `AGENTS.md` and `## Tone` in `docs/concepts/analyzer.md` to allow clear `+EV` badges backed by a real market fair reference (>= 0.5%) paired with plain-language explainers.
- Added six layman's entries (`ev`, `vig`, `fair-odds`, `xyds`, `cpoe`, `sgp-tax`) to `glossaryEntries` in `internal/web/docs.go` (20 entries total).
- Updated `internal/web/docs_test.go` and `internal/web/docs_handlers_test.go` for the new slugs, filter matches (including `de-vig` matching `fair-odds` and `usage & efficiency`), and 20-term counts.

### Task 3: Add the reusable `term-tip` template helper and partial (reading directly from…

- Added `TermTipView`, `glossaryBySlug`, and `termTip(slug, label, from)` in `internal/web/docs.go`, reading directly from `glossaryEntries` and sanitizing `from` via `safeReturnPath`.
- Registered `termTip` in `templateFuncs()` and `term-tip` in `partialFiles` in `internal/web/render.go`.
- Added the reusable `term-tip` `<details>`/`<summary>` partial in `web/templates/partials.html` with a dotted-underline trigger, layman's blurb, example, and `/docs/glossary#term-<slug>` link (degrading to plain `<span>` text for unknown slugs).
- Added `TestTermTipHelper` and `TestTermTipPartialRendersAndEscapes` in `internal/web/docs_test.go`, and expanded `TestDocsGlossaryRendersEveryAnchorAndFilters` in `internal/web/docs_handlers_test.go` to verify all 20 `#term-<slug>` anchors render on `/docs/glossary`.
- Fixed a flaky `FetchedAt` clock-skew bug in `TestResearchBetAndPreviewExactLineAltsAndMultiTDs` (`internal/web/research_test.go`) where calling `time.Now().UTC()` a second time after `seedBetResearchPlayer` could cause `db.CurrentOdds` to drop the seeded DK/FD primary `PASS_YDS` rows and return 404.

### Phase 2: Build tab shell, Draft-first slip workbench, and Explore view

Tasks:

- [x] Rename the Research bottom-nav tab to **Build** (page title **Slip Builder**, keeping `/research` working and adding `/build` route support), register routes and new `data-track` names in `internal/web/engagement.go`, and enable `Page.Wide = true` for the two-column desktop layout.
- [x] Implement target-slip resolution in `internal/web/research.go` (selected `?slip_id=` via `slips.LoadView`, active open slip, or seamless `FindOrCreateDraftSlip` fallback) and render the persistent `#build-workbench` (sticky bottom dock + slide-up sheet on phones, right-hand column on desktop) with live Parlay grade, Hit-chance staircase, pacing, linter, and one-tap leg add/remove via HTMX OOB swaps.
- [x] Mount the dynamic view switcher (`Best Fits | Game Scripts | Explore`) inside the Build shell and upgrade the existing **Explore** view cards with live Slip Impact lines and direct one-tap add to the active target slip, with full handler, Draft, and Versus privacy tests.

Phase totals: 4 checkpoints, 17m3s, $—, 17502888 input / 122938 output / 16642988 cache read / 0 cache write tokens

Checkpoints: task-4, task-5, task-6, phase-2-review-2 Review fixes: 1 Integration checks: 0

#### Done

### Task 4: Rename the Research bottom-nav tab to **Build** (page title **Slip Builder**, keeping…

- Renamed the `TabResearch` bottom-nav tab label to **Build** and pointed its `Href` to `/build` in `internal/web/page.go`.
- Added `GET /build` mapped to `h.research` alongside `GET /research` in `internal/web/research.go`, updated the page title to **Slip Builder**, and set `page.Wide = true`.
- Updated `web/templates/research.html` heading to **Slip Builder** and added `lg:h-full lg:overflow-y-auto lg:pb-20` on the root `<section>` so desktop content scrolls inside `layout.html`'s fixed-height wide `<main>`.
- Registered `/build` and unified both `/build` and `/research` under screen name `"Build"` in `internal/web/engagement.go`.
- Updated `internal/web/page_test.go`, `internal/web/layout_test.go`, `internal/web/engagement_test.go`, `internal/web/routes_test.go`, `internal/web/research_test.go`, and `cmd/server/navigation_test.go` to assert the **Build** tab, **Slip Builder** title, `/build` route, and `max-w-6xl` wide layout.

### Task 5: Implement target-slip resolution in `internal/web/research.go` (selected `?slip_id=`…

- Added `internal/web/build_workbench.go` with `BuildWorkbenchView`, `resolveBuildWorkbench` (selecting `?slip_id=` via `slips.LoadView`, active editable open slip via `slips.LoadViews`, existing Draft slip, or seamless `FindOrCreateDraftSlip` fallback, plus `?draft=1`), factored helpers (`loadEditableOpenViews`, `loadDraftSlipView`, `pickBuildTarget`, `loadRequestedSlipView`), `buildWorkbenchForSlip`, and `GET /build/workbench`.
- Wired `page.Workbench` and `GET /build/workbench` into `internal/web/research.go`, registered `"build-workbench"` in `internal/web/render.go`, registered `GET /build/workbench` as a partial/non-screen route in `cmd/server/navigation_test.go` and `internal/web/engagement_test.go`, and handled `from=build` in `addLeg` and `deleteLeg` in `internal/web/slips.go` to emit `Hx-Trigger: build-updated, slip-updated` and return `#build-workbench` (OOB on add, inline swap on delete unless `oob=1`).
- Added `{{define "build-workbench"}}` (and restored `{{define "term-tip"}}`) in `web/templates/partials.html` (sticky bottom dock + slide-up sheet on phones, persistent right-hand column on desktop reusing `slip-review-tags` for Parlay grade/pacing/linter and `slip-compounding-card` for the Hit-chance staircase, slip switcher, and one-tap leg removal), converted `web/templates/research.html` to a two-column desktop grid, added delegated sheet toggle JS in `web/static/app.js`, and added `build-open-tray`, `build-close-tray`, `build-remove-leg`, and `build-switch-slip` to `engagementTapNames` in `internal/web/engagement.go`.
- Added `internal/web/build_workbench_test.go` covering Draft fallback/reuse, active open slip selection, cross-group `?slip_id=` protection, `?draft=1` creation, HTMX OOB add and inline remove with live grade/staircase/pacing, and Versus privacy; verified with `good-vibes verify generate`, `lint`, and `test`.

### Task 6: Mount the dynamic view switcher (`Best Fits | Game Scripts | Explore`) inside the Build…

- Added `BuildView` (`fits`, `scripts`, `explore`) and `slip_id` propagation to `researchQuery`, `researchURL`, `researchExplore`, and `research` in `internal/web/research.go`, along with `buildViewTabs` for the `Best Fits | Game Scripts | Explore` switcher.
- Added `resolveBuildWorkbenchWithView`, read-only `resolveBuildTargetView` for HTMX filter/search swaps, and `attachCardSlipImpact` in `internal/web/build_workbench.go` to enrich up to 30 Explore cards with live `analyzer.ReviewSlip` deltas (grade delta, cross-game fit, SGP tax, Red conflict, kickoff window pacing via `activeSlip.WeekGames` and `row.Kickoff`, and `On slip` detection) using only `activeSlip.Visible` / `activeSlip.Mine`.
- Mounted the `data-build-view-switcher` nav and `build-updated from:body` refresh hook inside `#research-explore` in `web/templates/partials.html`, with clean Phase 3/4 placeholder panels for `fits` and `scripts`, and upgraded Explore cards with `data-slip-impact` lines and direct one-tap `POST /slips/{id}/legs` forms (`from=build`, `hx-swap="none"`, keeping `/bets/add-sheet` as fallback).
- Updated existing Explore URL/add-button assertions in `internal/web/research_test.go` (preserving the 150 KB HTML cap check) and added `TestBuildViewSwitcherAndExploreSlipImpact` and `TestExploreSlipImpactRespectsVersusPrivacy` in `internal/web/build_workbench_test.go`; verified with `good-vibes verify lint` and `good-vibes verify test`.

### Phase review fix

- Rejected unjoined (`rv.Next.Step == slips.StepJoin`) and wrong-week (`reqSlip.WeekID != weekID`) slips in `loadRequestedSlipView`, passing `weekID` through `pickBuildTarget`, and gated `AddPostURL` in `attachCardSlipImpact` on `activeSlip.Next.Step == slips.StepPick` so full slips keep their impact preview without broken `+ Add` forms.
- Normalized `query.SlipID = targetView.Slip.ID` unconditionally in both `research` and `researchExplore` whenever `targetView != nil`, preventing stale requested IDs from leaking into `Explore.SlipID`, `ViewTabs`, `SelfExploreURL`, `#research-filters`, or `Hx-Push-Url`.
- Passed the active `slips.View` into `buildSlipOptions` so an open slip that reaches its leg limit (`StepWaiting` or `StepFinalize`) stays present and marked `Selected: true` in `#build-slip-select`.
- Extracted shared `loadEditableOpenViews` and `loadDraftSlipView` helpers (with `AddDBTiming` and optional `weekGames` reuse) and called them from both `researchHandlers` and `buildWorkbenchForSlip`.
- Added tests in `internal/web/build_workbench_test.go` covering `GET /build/workbench` (default, `?oob=1`, `?draft=1`, and Versus privacy), unjoined `?slip_id=` rejection, `Hx-Push-Url` and tab `slip_id` normalization on rejected/overridden `?slip_id=`, and disabled `+ Add` plus preserved `<select>` option on a full open slip.

### Phase 3: Best Fits view with visual proof cards and Auto-Finish strip

Tasks:

- [x] Build the `Best Fits` assembler in `internal/research` that ranks cached candidates against the active slip (cross-game first, strict `+EV` first when present, honest low-vig + statistical backing otherwise) and computes compact visual proof data (price spectrum, L5 bars vs. line, `FFOpportunity` expected-vs-actual, opponent EPA rank, vacated usage, and prefiltered `ReviewSlip` impact delta) with unit and latency tests.
- [x] Render the `Best Fits` view in `web/templates` with the **Auto-Finish Slip** strip (`Safe | Balanced | Longshot`, `2–6` legs via `board.OptimizeParlays`, one-tap batch add), `+EV Only` / `Stats` / market filter chips, compact CSS/SVG visual proof cards, and inline `term-tip` pop-ups, keeping `/research` under the 150 KB HTML cap.

Phase totals: 3 checkpoints, 12m35s, $—, 10540825 input / 106929 output / 9949708 cache read / 0 cache write tokens

Checkpoints: task-7, task-8, phase-3-review-2 Review fixes: 1 Integration checks: 0

#### Done

### Task 7: Build the `Best Fits` assembler in `internal/research` that ranks cached candidates…

- Added `analyzer.MarketQuoteForLeg` in `internal/analyzer/quote.go` as a thin exported wrapper over `marketQuoteForLeg` so `internal/research` reuses canonical quote-key lookup.
- Added `internal/research/builder.go` with `BuildBestFits`, `BestFitsFilter`, `BestFitsInput`, `BestFitsResult`, `BestFitCard`, and visual proof structs (`PriceSpectrum`, `L5Proof`, `OpportunityProof`, `DefenseProof`, `VacatedUsageProof`, `FitImpact`).
- Ranked candidates cross-game first on multi-game slates, strict `+EV` (`EV.Positive`) first when present, and honest low-vig plus statistical backing otherwise; dropped already-picked legs and Red construction conflicts.
- Prefiltered candidates to `maxBestFitReviewPool` (28) before running `analyzer.ReviewSlip` deltas, capping default output at `DefaultBestFitsLimit` (15) with filter counts (`all`, `ev`, `stats`, `lines`, `props`).
- Added `internal/research/builder_test.go` covering ranking order, strict `+EV` gating (excluding one-way ATD estimates), visual proof geometry, Red conflict filtering, empty-data degradation, and 512-row latency (<100 ms); verified with `go test -short ./internal/analyzer ./internal/research` and `golangci-lint run ./internal/analyzer/... ./internal/research/...`.

### Task 8: Render the `Best Fits` view in `web/templates` with the **Auto-Finish Slip** strip…

- Added `internal/web/build_fits.go` with `BestFitsView`, `BuildAutoFinishView`, and `BestFitCardView` mappers backed by `research.BuildBestFits` and `board.OptimizeParlays` (`Safe | Balanced | Longshot`, `2–6` target legs, cross-game default).
- Added `case "build":` to `addLegsBatch` in `internal/web/slips.go` so the Auto-Finish Slip strip batch-adds legs via `POST /slips/{id}/legs/batch` and returns an OOB `#build-workbench` refresh with `Hx-Trigger: build-updated, slip-updated`.
- Flipped `normalizeBuildView`'s default from `explore` to `fits` in `internal/web/research.go`, wired `fit`, `risk`, and `legs` query params (omitting defaults from URLs), and populated `ResearchExploreView.BestFits` on the `fits` view.
- Added the `research-best-fits` partial to `web/templates/partials.html` with the Auto-Finish Slip strip, `+EV Only` / `Stats Edge` / `Game Lines` / `Props` filter chips, glossary `term-tip` pop-ups (`ev`, `vig`, `fair-odds`, `sgp-tax`, `xyds`, `epa`, `wopr`, `cpoe`), compact CSS visual proof cards (price spectrum bar, L5 mini-bars, actual-vs-expected bars, opponent EPA rank bar, vacated usage note, Slip Impact line), and one-tap `+ Add` forms.
- Added `internal/web/build_fits_test.go` and updated default-view assertions in `internal/web/build_workbench_test.go` and `internal/web/research_test.go` (verifying both Best Fits and Explore stay under the 150 KB HTML cap).

### Phase review fix

The worker wrote no notes.

### Phase 4: Game Scripts view and living docs

Tasks:

- [x] Implement `ClassifyGameScripts` in `internal/research` (`Shootout`, `Wind Under`, `Clock Drain`, `Vacated Usage`, `Matchup Spot`) selecting one conflict-free top single leg per game and an optional Green-stack pair when present, with deterministic unit tests across weather, injury, and missing-data cases.
- [x] Render the **Game Scripts** view inside the Build switcher (game environment cards, prominent cross-game Top Single Leg with one-tap add, and collapsed `Same-game stack — SGP tax applies` disclosure with disclaimer and `term-tip` pop-up) with handler tests.
- [x] Update `docs/concepts/slips.md`, `docs/concepts/docs-hub.md`, and `docs/reference/routes.md` to document the Build tab, dynamic views, Draft-first workbench, and inline term explainers.

Phase totals: 4 checkpoints, 14m46s, $—, 14323048 input / 109017 output / 13280583 cache read / 0 cache write tokens

Checkpoints: task-9, task-10, task-11, final Review fixes: 0 Integration checks: 0

#### Done

### Task 9: Implement `ClassifyGameScripts` in `internal/research` (`Shootout`, `Wind Under`…

- Implemented `ClassifyGameScripts` in `internal/research/scripts.go` with deterministic script classification (`Wind Under`, `Shootout`, `Clock Drain`, `Vacated Usage`, `Matchup Spot`), conflict-free single `TopLeg` selection per game, and optional `SGPPair` lookup from `analyzer.Lint` Green findings with an explicit SGP-tax disclaimer.
- Reused existing helpers from `internal/research/builder.go` and `internal/research/story.go` (`buildSlipContext`, `isBestFitRowKickedOff`, `matchesAnySlipLeg`, `lookupPlayerStats`, `buildPriceSpectrum`, `buildL5Proof`, `buildOpportunityProof`, `buildDefenseProof`, `buildVacatedUsageProof`, `computeBestFitScore`, `buildFitImpact`, `countBestFitRedLints`, `compareBestFitRows`, `isOutInjuryStatus`).
- Added deterministic unit tests in `internal/research/scripts_test.go` covering outdoor severe weather vs. dome games, EPA pass-mismatch shootouts (and breezy suppression), clock-drain with missing-EPA fallback, vacated-usage share filtering (including missing stats), conflict/already-picked skipping, Green-stack discovery with SGP-tax disclaimer, started games, and empty inputs.

### Task 10: Render the **Game Scripts** view inside the Build switcher (game environment cards…

- Added `GameScriptsView`, `GameScriptCardView`, `GameScriptStackView`, and `buildGameScriptsView` in `internal/web/build_scripts.go` calling `research.ClassifyGameScripts` and reusing `mapBestFitCard` and `slipVisibleAnalyzerLegs` from `internal/web/build_fits.go`.
- Wired `GameScripts` onto `ResearchExploreView` in `internal/web/research.go` when `view=scripts`.
- Added `{{define "research-game-scripts"}}` in `web/templates/partials.html` and mounted it inside the `eq .View "scripts"` branch of `#research-explore`, showing game environment cards, script badges, prominent `Top single leg` cards with one-tap `+ Add` (`from=build`), and collapsed `<details>` `Same-game stack — SGP tax applies` disclosures with the SGP-tax disclaimer, `sgp-tax` `term-tip` pop-up, and optional batch `Add pair` form.
- Added handler tests in `internal/web/build_scripts_test.go` covering full-page `/build?view=scripts`, HTMX `/research/explore?view=scripts` with `Hx-Push-Url`, script badges (`shootout`, `wind_under`, `matchup_spot`), collapsed SGP stack disclosure, one-tap add forms, empty state, and the 150 KB payload cap.

### Task 11: Update `docs/concepts/slips.md`, `docs/concepts/docs-hub.md`, and…

- Updated `docs/concepts/slips.md` to rename the bottom-bar tab to **Build** and rewrite the section into **Build and Research**, covering the Draft-first `#build-workbench`, **Best Fits** (strict `+EV`, **Auto-Finish Slip**, visual proofs, shared `term-tip` legend strip), **Game Scripts** (single-leg focus and collapsed SGP-tax stack), **Explore**, and Tier 2 sheets.
- Updated `docs/concepts/docs-hub.md` Overview diagram and added **Inline term explainers** documenting `term-tip` pop-ups backed by `glossaryEntries` in `internal/web/docs.go` and naming the covered glossary terms (`+EV`, `Vig (hold)`, `Fair odds`, implied probability, key numbers, SGP tax, xYds, EPA, WOPR, CPOE).
- Updated `docs/reference/routes.md` to document `GET /build`, `GET /build/workbench`, `GET /research` alias, `from=build` OOB `#build-workbench` swaps on leg add/batch/delete, and the `view`, `slip_id`, `draft`, `fit`, `risk`, and `legs` query parameters.
- Updated the `slips.md#research` link in `docs/concepts/analyzer.md` to `slips.md#build-and-research` so `good-vibes docs lint` passes with 0 errors.

## Final gate

- Rounds used: 1; verify failures: 0
- Final verify: passed
- Open issues: none

## Ship

- Sync: none
- Recipe: ask
