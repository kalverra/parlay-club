# Design: Pre-game hit chance visuals on the pick board

## Key decisions

- **Approach:** Build pure-Go pre-game probability visualization view models directly from `analyzer.SlipReview` and
  `analyzer.LegReport`—adding a server-rendered inline-SVG **Hit chance** waterfall in `pick-tray` (with a dashed
  preview step in `pick-swap`), side-by-side **Hit chance** vs. payout-share mini-bars per leg, a compact probability
  gauge with factor dots in `pick-dock`, a concise driver summary bridge below the waterfall, and a 2px bottom-edge
  hit-chance bar on priced pick-board cells. Ruled out client-side JS charting libraries and new grading rules so every
  surface stays fast, phone-first, deterministic, and consistent with the live chart's inline-SVG style.
- **Touches:** `internal/analyzer` (pure waterfall/driver summary helper so copy stays out of templates),
  `internal/web/review.go`, `internal/web/pick.go`, `internal/web/slips.go` (shared dock builder),
  `web/templates/partials.html`, and `web/tailwind/input.css` (rebuilding `web/static/app.css`). Database schema,
  analyzer scoring/linting rules, and odds refresh flows do not change.
- **Done when:** Building a slip on the pick board at 375px phone width shows a color-coded chance bar and factor dots
  in the sticky dock, opening the tray reveals the step-down chance waterfall, fair-vs-implied driver summary, and
  per-leg chance-vs-payout bars, swapping a leg previews the dashed next-step hit chance, and board pick cells show
  subtle bottom hit-chance meters.

## Context

`internal/analyzer.ReviewSlip` already computes every pre-game input needed:

- `LegReport.Hit`: de-vigged `Prob` (from **Fair reference** when available, else implied), `NoVig`, `Percent`, `Band`
  (`1`–`4` mapping to `--chance-1`..`--chance-4` theme tokens), `PayoutMult`, and `PayoutShare`
  (`ln(leg decimal) / ln(ticket decimal)`).
- `SlipReview.Parlay` and `SlipReview.Lints`: ticket hold (`vig_stack`), bloat, and Red/Yellow/Green
  **Construction linter** findings referencing exact leg IDs.

`internal/web/review.go` maps `analyzer.SlipReview` into `SlipReviewView` and `LegReviewView`, while
`internal/web/pick.go` builds `PickDockView` (used by both `pick-dock` and `pick-tray` in `web/templates/partials.html`)
and `PickRowView` (used by `pick-ticket-cell` and `pick-option`). A repo invariant keeps literal grading copy inside
`internal/analyzer` rather than templates.

## Approach

### Data flow and module seams

```mermaid
flowchart LR
  Review["analyzer.SlipReview"] --> Summary["BuildChanceBreakdown (NEW)<br/>steps · fair vs implied · drop"]
  Summary --> SVG["web waterfall SVG builder (NEW)<br/>320x96 step-down curve"]
  Review --> ReviewView["web.HitChanceView<br/>+ ProbPct · PayoutSharePct (NEW)"]
  SVG --> Dock["PickDockView<br/>dock gauge + tray waterfall + drivers"]
  ReviewView --> Cells["PickRowView<br/>2px bottom chance bar"]
  ReviewView --> TrayLegs["TrayLegView<br/>chance vs payout bars + lint badges"]
  Dock --> Tpl["web/templates/partials.html"]
  Cells --> Tpl
  TrayLegs --> Tpl
```

### 1. Analyzer breakdown helper (`internal/analyzer`)

Add a pure function `BuildChanceBreakdown(legs []Leg, review SlipReview) ChanceBreakdown` in `internal/analyzer` (no
I/O, no mutation of existing grading):

- Computes cumulative **Hit chance** steps in pick order starting from `1.0`, multiplying each priced leg's `Hit.Prob`:
  `Steps []ChanceStep` (`LegID`, `Label`, `LegProb`, `CumulativeProb`, `DropRatio`, `Band`, `IsSteepest`).
- Computes `FairCombinedProb` (product of `Hit.Prob`), `ImpliedCombinedProb` (product of
  `parlay.ImpliedProb(leg.Odds)`), `CombinedBand` (1..4 using the existing hit-chance band thresholds), `HasVigDrag`
  (true when implied trails fair by ≥ 1.5 percentage points or `vig_stack` fired), `RedCount`, and `GreenCount`.
- Formats one short neutral `SteepestNote` (e.g., `"Kelce TD (+240) drops the ticket from 22% to 6%."`) and `VigNote`
  (e.g., `"Fair 16% · Book implied 14%"`) in Go so templates never hardcode analyzer prose.
- Exposes `PreviewChanceStep(currentProb, candidateProb float64) ChancePreview` for the swap sheet's dashed preview.

### 2. Tray chance waterfall & driver bridge (`internal/web/pick.go`, `web/templates/partials.html`)

- **Inline SVG waterfall (`320×96` viewBox):** Plots `100%` at `x = 8` stepping smoothly right to each leg's cumulative
  hit chance, shaded with a subtle `--chance-<band>` area fill and dots at each leg node. The steepest drop-off node
  gets a slightly larger ring; compact X-axis labels show leg index or short chip labels (`L1`..`Ln` when > 4 legs to
  stay crisp at 375px).
- **Driver summary bridge:** Directly under the SVG, render a compact 2–3 line strip:
  - Fair vs. book-implied chip (`Fair 16% · Book 14%`) when they diverge.
  - Steepest-drop callout (`SteepestNote`) when the ticket has ≥ 2 legs.
  - Inline Red/Green link badges on individual `TrayLegView` rows naming whether that leg conflicts or stacks with
    another leg on the slip.
- **Swap/add preview (`pick-swap`):** When swapping a leg, compute the hypothetical ticket chance without the replaced
  leg plus the candidate leg and show a compact `Before 14% → After 8%` mini-bar with a dashed delta segment so members
  feel the impact before tapping swap.

### 3. Per-leg chance vs. payout bars, dock gauge, and board cell meters

- **Per-leg bars (`pick-tray`):** Extend `HitChanceView` in `internal/web/review.go` with `ProbPct float64` and
  `PayoutSharePct float64`. On each `TrayLegView` row (when the slip has ≥ 2 priced legs), render two slim horizontal
  bars (`h-1.5`): **Hit** (`ProbPct`, tinted `--chance-<band>`) and **Payout** (`PayoutSharePct`, tinted `bg-accent`),
  visually surfacing heavy chalk vs. long-shot leverage.
- **Sticky pick dock (`pick-dock`):** Add a thin 3px probability bar under the dock summary line (`width = FairPct` or
  `ImpliedPct`, colored `--chance-<band>`) plus up to three tiny status dots when `HasVigDrag`, `RedCount > 0`, or
  `GreenCount > 0` are active.
- **Pick board cells (`pick-ticket-cell` / `pick-option`):** Add an `overflow-hidden` 2px bottom-edge accent bar inside
  each priced option button using `.Review.Hit.ProbPct` and `--chance-{{.Review.Hit.Band}}` (omitted when unpriced).

## Verification

- Standard suite: `go test ./internal/analyzer/... ./internal/web/...` and `npm run build:css` (if Tailwind inputs
  change) plus `golangci-lint run`.
- **Waterfall & driver math:** Unit tests in `internal/analyzer` verify 0-, 1-, 2-, and 6-leg slips produce exact
  cumulative products, flag the steepest relative drop accurately, separate fair vs. book-implied chance, and keep
  existing `ReviewSlip` scores and lints byte-for-byte unchanged.
- **Template & HTMX rendering:** Handler tests in `internal/web/pick_test.go` verify `pick-dock` renders the gauge bar
  and factor dots, `pick-tray` renders the inline SVG waterfall, driver bridge, and chance-vs-payout bars (omitting the
  waterfall on 0-leg slips), `pick-swap` renders the before→after preview, and priced pick cells render the bottom meter
  while unpriced cells omit it.
- **Phone-first visual check:** Run the local sandbox at 375px width across a 1-leg, 4-leg, and 6-leg slip (including
  one heavy chalk leg and one Red conflict) to verify zero horizontal overflow, clean theme-token contrast, and smooth
  HTMX dock/tray updates.

## Risks

- **Phone-width crowding on the pick board:** Adding bars to every pick cell and tray row can feel noisy if heights or
  opacities are too heavy. Mitigate by keeping board cell meters to a subtle 2px bottom-edge bar at reduced opacity and
  only showing the dual chance-vs-payout bars inside the tray sheet when ≥ 2 legs are picked.
- **Template copy drift:** Putting prose strings directly in `partials.html` would violate the analyzer literal-copy
  test. Mitigate by generating `SteepestNote` and `VigNote` in `internal/analyzer`.
- **Shared dock/tray rendering latency:** Recomputing review data twice would slow pick-board interactions. Mitigate by
  deriving `ChanceBreakdown` directly from the `analyzer.SlipReview` that `pick.go` and `slips.go` already compute.

## TODO

### Phase 1: Analyzer chance breakdown and pure-Go waterfall geometry

Complexity: low (pure-Go cumulative product, steepest-drop detection, and SVG step coordinate builder over existing
`analyzer.SlipReview` with no I/O or grading changes)

Risk: low (pure functions with deterministic unit tests in `internal/analyzer` and `internal/web` and zero impact on
existing grading outputs)

- [x] Add `BuildChanceBreakdown` and `PreviewChanceStep` in `internal/analyzer` (computing cumulative steps, fair vs.
      book-implied combined chance, steepest drop note, and vig/lint driver counts) and add the pure-Go inline-SVG
      waterfall builder plus `ProbPct`/`PayoutSharePct` fields in `internal/web/review.go`, with unit tests covering 0-
      to 6-leg slips and edge cases.

### Phase 2: Pick tray waterfall, chance-vs-payout bars, and swap preview

Complexity: medium (wires `ChanceBreakdown` and waterfall SVG into `PickDockView`, `pick-tray`, and `pick-swap` across
`internal/web/pick.go`, `internal/web/slips.go`, and `web/templates/partials.html` without duplicating review work)

Risk: low (additive template markup backed by handler tests in `internal/web/pick_test.go`, isolated to open-slip pick
surfaces)

- [x] Render the inline-SVG **Hit chance** waterfall, driver summary bridge, per-leg **Hit chance** vs. payout-share
  mini-bars, and same-game conflict/stack row badges inside `pick-tray`, plus the dashed before→after hit-chance
  preview inside `pick-swap`; wire view models in `internal/web/pick.go` and `internal/web/slips.go` and add handler
  tests in `internal/web/pick_test.go`.

### Phase 3: Sticky pick dock gauge and subtle board cell meters

Complexity: low (localized CSS/template additions to `pick-dock`, `pick-ticket-cell`, and `pick-option` using existing
`--chance-1..4` design tokens)

Risk: low (purely visual enhancement verified by `internal/web/pick_test.go` and trivial to tune or revert)

- [x] Add the thin hit-chance gauge bar and vig/conflict/stack factor dots to `pick-dock` and the subtle 2px bottom-edge
      hit-chance meter to priced pick-board option cells in `web/templates/partials.html` (updating
      `web/tailwind/input.css` and rebuilding `web/static/app.css` if needed), with assertions in
      `internal/web/pick_test.go`.

## Reviews

- [x] Final review: agy@gemini-4-neon-medium
