# Phase 1: Phase 1: Strict +EV math, glossary amendment, and inline term explainers

## Done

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

## Deviations

### Task 1

Added a `1e-9` floating-point slack (`evBoundarySlack`) when comparing `evPct >= minPositiveEVPct` so exact mathematical boundaries like `0.50` at `+101` (`0.4999999999999982%` in IEEE 754) evaluate as `Positive: true`.

### Task 2

Kept the existing `key-numbers` slug in `glossaryEntries` instead of adding a duplicate `key-number` entry, so `/docs/glossary` does not show two cards for the same concept and existing deep links and tests stay valid.

## Open issues

### Task 2

`good-vibes docs lint` passes with 0 errors and reports expected `entries-unused` warnings for the four new `GLOSSARY.md` terms until Phase 4 updates the living docs that reference them.

## Next-phase notes

### Task 1

Consumers in `internal/research` and `internal/web` can read `report.EV` directly from `analyzer.GradeLeg` and should gate any `+EV` badge strictly on `report.EV.Positive`.

### Task 2

In Task 3's `term-tip` helper and templates, use `key-numbers` (plural) as the slug for key numbers. The other slugs from the design (`ev`, `vig`, `fair-odds`, `implied-prob`, `sgp-tax`, `xyds`, `epa`, `wopr`, `cpoe`) match verbatim.

### Task 3

Templates in Phases 2–4 can invoke `{{template "term-tip" (termTip "ev" "+EV" "/research")}}` (or pass `""` as the label to use the entry's full `Term`). Remember to use `key-numbers` (plural) for key numbers.

## Files touched

- `AGENTS.md`
- `GLOSSARY.md`
- `docs/concepts/analyzer.md`
- `internal/analyzer/ev.go`
- `internal/analyzer/ev_test.go`
- `internal/analyzer/value.go`
- `internal/web/docs.go`
- `internal/web/docs_handlers_test.go`
- `internal/web/docs_test.go`
- `internal/web/render.go`
- `internal/web/research_test.go`
- `internal/web/slips.go`
- `web/static/app.css`
- `web/templates/partials.html`

## Run log

- Mode: 
- Checkpoints: task-1, task-2, task-3
- Verify: verify passed: generate 500ms, mod 0s, lint 3.5s, test reused, betterleaks 0s; skipped: gv-fix (no matching files), actionlint (no matching files), shellcheck (no matching files), hadolint (no matching files), weekly-stats-test (no matching files)
- Rounds used: 1 of 3; verify failures: 2
