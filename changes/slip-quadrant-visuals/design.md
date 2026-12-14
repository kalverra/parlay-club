# Design: Slip quadrant visuals and finalize screen breakdown

## Key decisions

- **Approach:** Replace the order-dependent pick-tray line waterfall with a server-rendered inline-SVG
  **Hit chance × Price tag quadrant** (dot size = payout share, Red lint ring, numbered dots `1, 2, 3...`) paired with a
  compact one-line **leg-count compounding strip** (percentage-only, no `1 in N` phrasing) and a single friendly
  takeaway line. Reuse the exact same quadrant card and per-leg **Hit chance** / **payout share** mini-bars on the
  finalize slip screen for `OPEN` and pre-kickoff `LOCKED` slips.
- **Touches:** `internal/analyzer/breakdown.go` (and tests), `internal/web/review.go`, `internal/web/pick.go`,
  `internal/web/slips.go` (and tests), `web/templates/partials.html`, and living docs describing pre-game slip visuals.
  Must not change grading math, **Hit chance** / **Price tag** / **Parlay grade** formulas, **Construction linter**
  rules, database schema, live-game charts, pick-dock gauge behavior, swap preview behavior, or board cell meters.
- **Done when:**
  - Opening the pick tray with 1+ priced legs renders the **Hit chance × Price tag quadrant**, numbered dots matching
    badges on the leg rows below, the percentage-only leg-count compounding strip, and a takeaway line (for 2+ legs),
    with no waterfall polyline.
  - Viewing an `OPEN` or pre-kickoff `LOCKED` slip on `/slips/{id}` renders the same quadrant card below the header plus
    numbered leg badges and per-leg **Hit chance** / **payout share** bars (for 2+ priced legs).
  - Live and settled/graded slips omit the pre-game quadrant card and bars and keep the existing live chart handoff.

## Context

Pre-game probability visuals currently live in three places:

- `internal/analyzer/breakdown.go`: `BuildChanceBreakdown(legs, review)` computes cumulative `ChanceStep`s in pick
  order, `FairCombinedProb`, `ImpliedCombinedProb`, `CombinedBand`, `HasVigDrag`, `RedCount`, `GreenCount`, `VigNote`,
  and `SteepestNote`. `PreviewChanceStep` computes before/after swap previews.
- `internal/web/review.go`: `newChanceWaterfallView(breakdown)` maps `ChanceBreakdown` into a `320x96` SVG polyline/area
  chart (`ChanceWaterfallView`), which `pick-tray` renders and `pick-dock` / swap preview read for `FairCombinedProb`,
  `CombinedPercent`, `Band`, `FairPct`, and factor dots.
- `internal/web/pick.go` and `internal/web/slips.go`: `buildDockView` computes `rawReview` and `breakdown` for the
  viewer's legs (`pick-tray` and `pick-dock`). `slipPageData` already computes `analyzerLegs` and `rawReview` for the
  full slip across all members, but does not build a breakdown or attach pre-game visuals to `SlipView`.

`web/templates/partials.html` renders `slip-panel` in three mutually exclusive modes:

```mermaid
flowchart TD
  Panel["slip-panel"] --> Live{"Slip.LiveMode?"}
  Live -->|yes| LiveBranch["Live header + live hero chart + LiveGames"]
  Live -->|no| Locked{"Slip.Status == LOCKED?"}
  Locked -->|yes| CompactLocked["Unified locked card:<br/>header + compact review + LockedGames + inline export"]
  Locked -->|no| OpenOrGraded["OPEN or GRADED:<br/>header + Members + slip-review"]
```

Any finalize-screen visual must appear in both the `OPEN` branch (`Members`) and the pre-kickoff `LOCKED` branch
(`LockedGames`), and stay off `LiveMode` and `GRADED` slips.

## Approach

### 1. Analyzer breakdown (`internal/analyzer/breakdown.go`)

Extend `ChanceStep` and `ChanceBreakdown` so the analyzer owns all probability, compounding, and takeaway math in plain
deterministic Go (zero template math or hardcoded grading prose):

```go
type ChanceStep struct {
	LegID       int64
	Label       string
	Odds        int
	LegProb     float64
	Band        int     // per-leg hitBand(LegProb) for dot tinting
	PriceScore  int     // ValueGrade.Score; 0 when ungraded
	PriceTag    PriceTag
	PayoutShare float64 // HitChance.PayoutShare (0..1)
	HasRedLint  bool    // leg appears in any LintRed finding
}

type CompoundingStep struct {
	Count   int
	Prob    float64
	Percent string // whole percent via formatBreakdownPct
	Band    int
	Current bool
}

type ChanceBreakdown struct {
	Steps               []ChanceStep
	FairCombinedProb    float64
	ImpliedCombinedProb float64
	AvgLegProb          float64 // geometric mean: FairCombinedProb^(1/N)
	CombinedBand        int
	HasVigDrag          bool
	RedCount            int
	GreenCount          int
	VigNote             string
	Compounding         []CompoundingStep
	Takeaway            string
}
```

Key invariants:

- **Geometric mean for compounding:** `AvgLegProb = math.Pow(FairCombinedProb, 1.0/float64(n))`. Because
  `AvgLegProb^n == FairCombinedProb`, the highlighted `Current` step in `Compounding` always matches the slip's actual
  combined **Hit chance** exactly.
- **Compact compounding window (4–5 steps max for 360px phone width):**
  - When `n <= 3`: counts `1, 2, 3, 4`.
  - When `n == 4`: counts `1, 2, 3, 4, 5`.
  - When `n >= 5`: counts `n-3, n-2, n-1, n, n+1`.
- **Percentage-only takeaway rules (priority order, friendly non-blocking tone, no `1 in N` phrasing):**
  1. *Chalk tax* (`n >= 2` and a leg has `LegProb >= 0.72` with `PayoutShare > 0 && PayoutShare < 0.15`, or
     `PriceTag == PriceTagRipOff && LegProb >= 0.65`):
     `"<Label> adds <Payout%> of the payout while still carrying <Bust%> bust risk."`
  2. *Rip Off leg* (`PriceTag == PriceTagRipOff`): `"<Label> is priced as a Rip Off — swapping it trims book hold."`
  3. *Dominant long shot* (`n >= 2` and lowest-prob leg has `LegProb <= 0.35 && LegProb < AvgLegProb - 0.12`):
     `"<Label> carries <Payout%> of the payout — without it the ticket jumps from <Now%> to <Without%>."`
  4. *Leg-count bloat* (`n >= 4`):
     `"<N> legs averaging <Avg%> each lands at <Now%> — every extra leg compounds the risk."`
  5. *Balanced multi-leg* (`n >= 2`):
     `"Balanced <N>-leg slip (~<Avg%> each) — cutting 1 leg lifts hit chance to <Without%>."`
  6. Single leg (`n == 1`): empty takeaway (the compounding strip already previews 2–4 legs).

`PreviewChanceStep` stays untouched.

### 2. Shared SVG quadrant geometry (`internal/web/review.go`)

Replace `ChanceWaterfallView` with `SlipQuadrantView` (retaining the summary fields `pick-dock` and swap preview read:
`Show`, `Band`, `CombinedPercent`, `FairPct`, `FairCombinedProb`, `ImpliedCombinedProb`, `HasVigDrag`, `RedCount`,
`GreenCount`):

```mermaid
flowchart LR
  BD["analyzer.ChanceBreakdown"] --> QV["newSlipQuadrantView<br/>(pure-Go 320x148 SVG geometry)"]
  QV --> Dots["Collision-nudged numbered dots<br/>X = Hit chance, Y = Price tag score, R = Payout share"]
  QV --> Strip["CompoundingStrip pills + VigNote + Takeaway"]
  QV --> Dock["pick-dock gauge bar + factor dots (unchanged UI)"]
```

Coordinate mapping (`viewBox="0 0 320 148"`, plot area `left=34, right=308, top=14, bottom=124`):

- **X-axis (Hit chance):** Linear over `[0.05, 0.95]` clamped to `[left, right]`. Vertical dashed midline at `50%`.
- **Y-axis (Price tag score):** Linear over `[76, 94]` clamped to `[bottom, top]` (higher score near top). Horizontal
  dashed midline at score `86` (midpoint of `Fair Price`, cleanly separating `Good Price >= 88` above from
  `Rip Off <= 84` below). Legs without a **Price tag** (`PriceScore == 0`) plot on the `86` midline.
- **Dot radius (Payout share):** `r = clamp(6.5 + PayoutShare*7.5, 6.5, 13.0)` for multi-leg slips (`9.0` for a single
  leg). Each dot renders its 1-based index (`1`, `2`, `3`...) centered inside the circle.
- **Deterministic collision nudging:** Balanced slips frequently place two or more legs at the same
  `(HitChance, PriceScore)` (for example two `-113` props). Run up to 12 deterministic relaxation passes separating any
  pair whose center distance is `< r1 + r2 + 2.0` along the vector between them (using a fixed horizontal seed when
  centers are identical), clamping every dot back inside `[left+r, right-r]` × `[top+r, bottom-r]`.
- **Red lint ring:** Dots with `HasRedLint` render an outer ring (`r + 2.5`) styled with the danger token.
- **Corner labels:** Subtle `8px` labels inside the four corners: `Live long shot` (top-left), `Solid anchor`
  (top-right), `Trap leg` (bottom-left), `Chalk tax` (bottom-right).

### 3. Display-order leg numbering & shared partials

Each surface orders legs slightly differently (`pick-tray` by viewer's legs, `OPEN` slip by `Members`, pre-kickoff
`LOCKED` slip by `LockedGames`). To keep numbered badges reading `1, 2, 3...` cleanly top-to-bottom on every screen:

```mermaid
flowchart TD
  Legs["Surface legs in display order"] --> BD["analyzer.BuildChanceBreakdown(orderedLegs, rawReview)"]
  BD --> QV["newSlipQuadrantView(breakdown, combinedOdds, combinedDecimal)"]
  QV --> IndexMap["LegID -> 1-based QuadrantIndex"]
  IndexMap --> Badges["Numbered badge on each priced leg row"]
  QV --> Card["{{template \"slip-quadrant-card\"}}"]
```

- Extract `{{define "slip-quadrant-card"}}` and `{{define "leg-chance-bars"}}` in `web/templates/partials.html`.
- In `pick-tray`: replace the waterfall block with `{{template "slip-quadrant-card" .Quadrant}}`, show the numbered
  badge beside each priced leg's title when `QuadrantIndex > 0`, and call `{{template "leg-chance-bars" .}}`.
- In `slip-panel`:
  - **Pre-kickoff `LOCKED` (`!LiveMode && Status == LOCKED`):** render `slip-quadrant-card` inside the unified locked
    card between the review strip and `LockedGames`, and render numbered badges + `leg-chance-bars` on each
    `LockedGames` leg row when `ShowLegBars` is true.
  - **`OPEN` (`!LiveMode && Status == OPEN`):** render `slip-quadrant-card` inside a `.ui-slip-card` directly below
    `<header>` (above `Members`), and render numbered badges + `leg-chance-bars` on each member's leg row when
    `ShowLegBars` is true.
  - **`LiveMode` and `GRADED`:** `Slip.Quadrant.Show` is `false` and `Slip.ShowLegBars` is `false`, leaving live and
    settled views untouched.

## Verification

- Standard checks: `go test ./...`, `go vet ./...`, and `good-vibes docs lint`.
- **Analyzer unit tests (`internal/analyzer/breakdown_test.go`):**
  - Geometric-mean compounding strip matches `FairCombinedProb` at the `Current` step for 1, 2, 3, 4, and 6 legs, and
    stays bounded to 4–5 steps.
  - All takeaway priority branches (chalk tax, rip-off leg, dominant long shot, leg-count bloat, balanced multi-leg,
    single-leg empty) emit percentage-only text and never contain `1 in`.
  - Red lint flags propagate to `ChanceStep.HasRedLint`; unpriced legs are skipped without panicking.
- **SVG geometry unit tests (`internal/web/review_test.go`):**
  - Dots map correctly into all four quadrants (`Live long shot`, `Solid anchor`, `Trap leg`, `Chalk tax`), scale radius
    by `PayoutShare`, and default ungraded legs onto the `86` midline.
  - Identical-coordinate legs (e.g. three `-110` legs with identical scores) separate deterministically without
    overlapping and stay inside the plot bounds.
- **Handler & markup tests (`internal/web/pick_test.go`, `internal/web/slips_test.go`):**
  - `GET /slips/{id}/tray` renders `data-slip-quadrant`, numbered dots, compounding strip, takeaway, and matching
    numbered leg badges (`data-quadrant-index`), and no longer renders `data-chance-waterfall`.
  - `GET /slips/{id}/pick/dock` and swap preview still render the dock chance gauge, factor dots, and dashed swap delta.
  - `GET /slips/{id}` renders `data-slip-quadrant`, numbered leg badges (in display order), and `data-leg-chance-bars`
    on both `OPEN` and pre-kickoff `LOCKED` slips, and omits them on `LiveMode` and `GRADED` slips.

## Risks

- **Overlapping dots on large slips (5+ legs):** If many legs cluster at `-110` / `Fair Price`, fixed relaxation passes
  might leave slight overlap. Mitigated by bounding dot radius (`6.5..13.0`), using 12 relaxation passes with clamping,
  and testing a 6-leg identical-odds cluster in `review_test.go`.
- **Display-order numbering mismatch on locked slips:** `LockedGames` reorders legs by kickoff/game rather than member.
  Mitigated by building the locked slip's `ChanceBreakdown` from `LockedGames`' flattened leg order so badge numbers
  always read `1..N` down the page.
- **Unintentional rendering on live or settled slips:** Showing pre-game quadrant visuals alongside live charts would
  clutter the live screen. Mitigated by gating `SlipView.Quadrant` strictly on
  `!liveMode && (slip.Status == db.SlipOpen || slip.Status == db.SlipLocked)` and asserting absence in `slips_test.go`.

## TODO

### Phase 1: Quadrant breakdown math and pick-tray replacement

Complexity: medium (coordinates analyzer breakdown/compounding/takeaway logic, pure-Go collision-safe SVG quadrant
geometry, and pick-tray template replacement while keeping dock gauge and swap preview contracts intact)

Risk: low (purely presentational over existing analyzer outputs with deterministic unit and HTTP handler test coverage
and no schema or grading changes)

- [x] Extend `internal/analyzer/breakdown.go` with per-leg `PriceScore`, `PriceTag`, `PayoutShare`, `HasRedLint`,
      geometric-mean `AvgLegProb`, compact `Compounding` steps, and percentage-only `Takeaway` copy, with unit tests in
      `internal/analyzer/breakdown_test.go`.
- [x] Replace `ChanceWaterfallView` with `SlipQuadrantView` (320×148 inline-SVG quadrant geometry, payout-scaled dot
      radii, Red lint rings, deterministic collision nudging) in `internal/web/review.go`, add reusable
      `slip-quadrant-card` and `leg-chance-bars` partials in `web/templates/partials.html`, wire `pick-tray` numbered
      badges and `pick-dock` in `internal/web/pick.go`, and update tests in `internal/web/review_test.go` and
      `internal/web/pick_test.go`.

### Phase 2: Finalize slip screen visuals and living docs

Complexity: medium (wires display-ordered leg numbering and shared quadrant + per-leg bars across both member-grouped
open slips and game-grouped pre-kickoff locked slips without leaking into live or settled views)

Risk: low (additive template and view-model wiring over already-computed slip reviews, verified by handler tests across
open, locked, live, and graded slip states)

- [x] Populate `Quadrant`, `ShowLegBars`, and display-ordered `QuadrantIndex` on `SlipView` and `LegView` in
      `internal/web/slips.go` for `OPEN` and pre-kickoff `LOCKED` slips (omitted on live and graded slips), render
      `slip-quadrant-card`, numbered badges, and `leg-chance-bars` in both branches of `slip-panel` in
      `web/templates/partials.html`, and add coverage in `internal/web/slips_test.go`.
- [x] Update pre-game visual descriptions in `docs/concepts/slips.md`, `docs/concepts/analyzer.md`, and
      `web/templates/analyzer_guide.html` (where applicable) so living docs reflect the quadrant card, leg-count
      compounding strip, and finalize slip screen breakdown.

## Reviews

- [x] Final review: agy@gemini-4-neon-medium
