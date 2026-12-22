# Design: Record Book season charts and visual breakdowns

## Key decisions

- **Approach:** Build pure-Go server-rendered inline SVG chart geometry in `internal/record/charts.go` directly from the
  existing Record Book service outputs (`SeasonReport`, `VersusSeasonReport`, `PickEmSeasonReport`), paired with a small
  delegated vanilla-JS touch-and-hover popover inspector in `web/static/app.js`. We ruled out any third-party JS
  charting library (bundle weight, theme drift, HTMX swap flicker) and separate SQLite chart-rollup tables (risk of
  numbers drifting from the tables below).
- **Touches:** `internal/record` (expose per-slip `UnitsPL` and `ParlayScore` on `SlipEntry` and add pure SVG chart
  builders), `internal/web/record.go` (map chart structs into Record Book and member detail view models),
  `web/templates/record.html` and `web/templates/record_member.html` (inline SVG blocks), `web/static/app.js` and
  `web/static/app.css` (touch/hover point inspection popover and semantic SVG styling), and
  `docs/concepts/record-book.md`. Zero schema migrations, zero grading/math changes, and zero extra API calls.
- **Done when:** Co-Op Record Book renders the Season Units P/L rollercoaster, Process vs. Outcome 2×2 scatter, and
  Skill vs. Chalk member scatter when `>= 2` qualifying points exist; Versus, Pick-Em, and member detail pages render
  matching compact trend curves; tapping or hovering any point shows its formatted details and drill-down link; and
  seasons with fewer than 2 points hide charts cleanly with no broken empty boxes.

## Context

`record.Service` (`internal/record/service.go`) loads one group's season data across three isolated modes—Co-Op
(`LoadSeason`), Versus (`LoadVersusSeason` from `slip-modes-versus`), and Pick-Em (`LoadPickEmSeason`)—and pairs Co-Op
slips with cached pre-kickoff `replay.RecordGrades` (which already retain `SlipReviewSummary.ParlayScore` and
`ParlayLetter`). `internal/web/record.go` formats those reports for `web/templates/record.html` and
`web/templates/record_member.html`, which currently render zero SVGs.

### Before

```mermaid
flowchart LR
  Svc["record.Service<br/>LoadSeason · LoadVersusSeason · LoadPickEmSeason"]
  Web["internal/web/record.go"]
  Tpl["record.html & record_member.html<br/>stat strips · tables · slip cards only"]
  Svc --> Web
  Web --> Tpl
```

Key invariants to preserve:

- **Single source of truth:** Every plotted coordinate must come from the exact same `Book`, `SlipEntry`,
  `VersusSeasonReport`, and `pickem.Record` values rendered in the tables below—never recomputed with separate formulas
  in templates or JS.
- **Strict mode isolation:** Co-Op, Versus, and Pick-Em charts never cross-pollinate data.
- **Zero JS charting libraries & theme compliance:** Every SVG uses semantic CSS custom properties (`--color-positive`,
  `--color-danger`, `--color-warning`, `--color-accent`, `--color-line`, `--color-muted`) so all site themes work out of
  the box.
- **Phone-first legibility (375 px):** Fixed-aspect `viewBox` (`320` wide) SVGs with `w-full h-auto` and clean text
  placement so nothing clips or collides on narrow screens.

## Approach

### After

```mermaid
flowchart TD
  Svc["record.Service<br/>(exposes ParlayScore & UnitsPL on SlipEntry)"]
  Charts["internal/record/charts.go (NEW)<br/>pure-Go SVG geometry & point metadata"]
  Web["internal/web/record.go<br/>maps charts into page & member view models"]
  Tpl["record.html & record_member.html<br/>inline SVG + data-chart-point attributes"]
  JS["web/static/app.js<br/>delegated touch/hover point popover"]
  Svc --> Charts
  Svc --> Web
  Charts --> Web
  Web --> Tpl
  Tpl --> JS
```

### 1. Pure-Go SVG chart builders (`internal/record/charts.go`)

First, expose two already-computed fields on `record.SlipEntry` inside `internal/record/service.go`: `ParlayScore int`
(from `grades.SlipSummaries[id].ParlayScore`) and `UnitsPL float64` (active-leg `parlay.Units` for that slip). That
gives the chart builders exact numbers without re-querying SQLite or replay cache.

All chart builders live in `internal/record/charts.go` as pure, deterministic functions returning template-ready SVG
geometry (matching the `internal/progress/chart.go` pattern, reusing smooth clamped monotone cubic paths for line
charts):

```go
type ChartPoint struct {
    X         float64
    Y         float64
    Tone      string // semantic class suffix: positive, danger, warning, accent, neutral
    Label     string // short label or initials
    Title     string // popover heading, e.g. "Week 7 · Sunday Main"
    Subtitle  string // popover detail, e.g. "+3.4u (cum +6.1u) · Parlay A · Clean Hit"
    Href      string // optional drill-down link, e.g. "/slips/42" or "/record/members/7?season=2025"
    LabelDX   float64
    LabelDY   float64
}

type CurveChart struct {
    Show        bool
    ViewBox     string // "0 0 320 124"
    PathD       string // smooth clamped monotone cubic path
    AreaPathD   string // area closed to baseline
    ZeroY       float64
    HasZeroLine bool
    YMaxLabel   string
    YMinLabel   string
    StartLabel  string
    EndLabel    string
    Points      []ChartPoint
}

type MatrixChart struct {
    Show            bool
    ViewBox         string // "0 0 320 160"
    DividerX        float64 // B/C Parlay score cutpoint (73)
    DividerY        float64 // Won / Lost midline
    CleanHits       int
    ToughBeats      int
    TotalBailouts   int
    BookDonations   int
    Points          []ChartPoint
}

type ScatterChart struct {
    Show        bool
    ViewBox     string // "0 0 320 168"
    BreakEvenX1 float64
    BreakEvenY1 float64
    BreakEvenX2 float64
    BreakEvenY2 float64
    XMinLabel   string
    XMaxLabel   string
    YMinLabel   string
    YMaxLabel   string
    Points      []ChartPoint
}
```

Chart specifications:

1. **Co-Op Season Units P/L rollercoaster (`BuildUnitsCurve`):**
   - Shown when `>= 2` settled Co-Op slips (`WON`, `LOST`, `PUSH`) exist.
   - Walks slips chronologically (oldest to newest, matching `Book` streak order), accumulating `UnitsPL`.
   - Scales Y symmetrically or with 12% padding around `[min(0, minCum), max(0, maxCum)]`, drawing a dashed `0u`
     baseline (`HasZeroLine: true`).
   - Colors each point by its Process vs. Outcome stamp: `Clean Hit` -> `positive`, `Tough Beat` -> `accent`,
     `Total Bailout` -> `warning`, `Book Donation` -> `danger`, unclassified/push -> `neutral`.
2. **Process vs. Outcome 2×2 scatter (`BuildProcessMatrix`):**
   - Shown inside **How the grades held up** when `>= 2` replay-graded decided (`WON` or `LOST`) Co-Op slips exist.
   - X maps `ParlayScore` across `[35, 100]` (clamped) with vertical divider at `73` (exact `B`/`C` Parlay grade
     cutpoint); falls back to letter midpoint (`A=92`, `B=79`, `C=66`, `D=54`, `F=40`) if only `ParlayGrade` is present.
   - Y places `WON` slips in the upper band and `LOST` slips in the lower band, applying small deterministic spiral/lane
     offsets when two slips share nearly identical coordinates so every dot stays tappable.
   - Renders four subtle quadrant corner labels with counts (`Clean Hit`, `Tough Beat`, `Total Bailout`,
     `Book Donation`).
3. **Skill vs. Chalk member scatter (`BuildSkillChalkScatter`):**
   - Shown beside/above the Co-Op leaderboard when `>= 2` qualified members (`HitPct != nil && ImpliedLift != nil`)
     exist.
   - For each qualified member, `meanImplied = *HitPct - *ImpliedLift` (X-axis, *"Longshots ← → Chalk"*) and
     `actualHit = *HitPct` (Y-axis).
   - Shared square-ish domain padded cleanly within `[15%, 90%]` so the dashed `y = x` break-even diagonal crosses the
     plot cleanly with subtle `"Beating Vegas"` (top-left) and `"Donating"` (bottom-right) labels.
   - Places each member's avatar color dot and 2-letter initials with deterministic label offset (`LabelDX`/`LabelDY`)
     when two dots sit within 24 px so names never stack unreadably on phones.
4. **Versus, Pick-Em, and Member Detail trend curves:**
   - **Versus (`BuildVersusTrend`):** Shown on `GET /record?mode=versus` when `>= 2` graded Versus matches exist. Plots
     cumulative Club-vs-House score (`+1` for each match with >=1 casher, `-1` when The House took 1st) with zero
     baseline and per-match winner + casher count in each point's tooltip.
   - **Pick-Em (`BuildPickEmTrend`):** Shown on `GET /record?mode=pickem` when `>= 2` graded weeks exist. Plots weekly
     group Win % (0–100%) with a dashed `50%` reference line and top picker(s) in each point's tooltip.
   - **Member Detail (`BuildMemberTrend`):** Shown on `GET /record/members/{id}` when `>= 2` settled entries exist:
     - Co-Op mode: cumulative flat-unit P/L across chronological decided legs (`+dec-1` on `WON`, `-1` on `LOST`).
     - Versus mode: cumulative flat-unit Versus P/L across entered Versus matches (`+netProfit` on cash, `-1` on bust).
     - Pick-Em mode: member's weekly Win % across graded weeks with a dashed `50%` baseline.

### 2. Templates & touch-friendly point inspection (`web/templates/`, `web/static/`)

- **Templates (`record.html`, `record_member.html`):** Render each chart in a compact bordered card
  (`data-record-chart`) with a short header, legend chips, inline `<svg viewBox="...">` with
  `<g>`/`<circle tabindex="0" role="button" data-chart-point data-title="..." data-subtitle="..." data-href="...">`
  targets (minimum 12 px hit radius via an invisible outer touch ring so fat-finger taps on 375 px phones never miss),
  and an accessible `<div data-chart-popover hidden>` slot inside the card.
- **Delegated JS (`web/static/app.js`):** Add one small event-delegated handler for `[data-record-chart]`:
  - `click` / `focusin` on `[data-chart-point]` activates that point, adds `.is-active` halo, positions the popover
    clamped inside the chart card, and renders Title, Subtitle, and an optional `"View →"` link when `data-href` is set.
  - `pointerenter` (fine pointer / mouse only) previews without stealing scroll on touch devices.
  - Outside click or `Escape` dismisses cleanly. Works automatically after HTMX swaps or page reloads with no per-chart
    init hooks.

## Verification

- Standard suite: `go generate ./... && golangci-lint run ./... && go test -short -race ./...`
- **Pure chart geometry tests (`internal/record/charts_test.go`):**
  - Verifies `< 2` points suppresses each chart cleanly (`Show == false`).
  - Verifies `BuildUnitsCurve` chronological accumulation, zero-line Y clamping for all-positive, all-negative, and
    mixed seasons, and Process vs. Outcome color mapping.
  - Verifies `BuildProcessMatrix` places `A`/`B` right of `DividerX`, `C`/`F` left, `WON` above `DividerY`, `LOST`
    below, and spreads overlapping points deterministically without NaN/out-of-bounds coordinates.
  - Verifies `BuildSkillChalkScatter` computes `meanImplied = HitPct - ImpliedLift`, clamps break-even line endpoints
    inside the plot box, skips unqualified members, and offsets colliding labels.
  - Verifies `BuildVersusTrend`, `BuildPickEmTrend`, and all three `BuildMemberTrend` modes match table totals and keep
    modes isolated.
- **Web handler tests (`internal/web/record_test.go`):** Confirms inline `<svg>` charts render on `/record` (Co-Op,
  Versus, Pick-Em) and `/record/members/{id}` when `>= 2` points exist, omit cleanly on 0–1 point seasons, carry valid
  `data-href` drill-down paths, and trigger zero external API calls.
- **Manual phone check (375 px):** Verify in offline sandbox mode across light and dark themes that SVGs scale cleanly,
  text labels never clip, and tapping dots opens a clamped popover with working drill-down links.

## Risks

- **Label overlap in crowded clubs (10+ qualified members or 20+ slips):** Tight clusters on `Skill vs. Chalk` or
  `Process vs. Outcome` could overlap text labels. *Mitigation:* Use initials-only dots with deterministic collision
  offsets on `Skill vs. Chalk`, hide per-dot text labels on dense slip scatters (relying on color + tap popover), and
  enforce generous invisible touch hit circles.
- **Extreme unit swings compressing earlier weeks:** One huge `+25u` longshot hit can flatten small `-1u` losses on the
  Units P/L curve. *Mitigation:* Always draw the dashed `0u` baseline and explicit min/max axis labels so scale is
  immediately readable, and inspect exact values on tap.
- **Replay cache missing or partial:** If replay grades are unavailable for a season, `ProcessMatrixChart` would have
  zero graded slips. *Mitigation:* `BuildProcessMatrix` checks `>= 2` replay-graded slips independently of
  `BuildUnitsCurve`, so the Units curve still renders cleanly with neutral dots while the 2×2 matrix hides gracefully.

## TODO

### Phase 1: Pure-Go Record Book SVG builders and Co-Op charts

Complexity: medium (exposes slip-level replay score and units on `SeasonReport` and implements three distinct SVG
geometry builders with deterministic collision handling)

Risk: low (pure-Go read-only geometry over existing Record Book data with direct unit and HTTP handler test coverage)

- [x] Expose `ParlayScore` and `UnitsPL` on `record.SlipEntry` in `internal/record/service.go` and implement
      `BuildUnitsCurve`, `BuildProcessMatrix`, and `BuildSkillChalkScatter` in `internal/record/charts.go` with unit
      tests covering scaling, zero/break-even baselines, overlap offsets, and `< 2` point suppression.
- [x] Map the three Co-Op charts into `RecordPage` in `internal/web/record.go` and render them as responsive inline SVGs
      in `web/templates/record.html` using semantic theme tokens, with handler tests verifying populated and low-sample
      seasons.

### Phase 2: Versus, Pick-Em, and Member Detail SVG trend charts

Complexity: medium (extends the chart builders across Versus, Pick-Em, and three member-detail modes while preserving
strict mode isolation)

Risk: low (reuses Phase 1 SVG curve primitives with read-only mode data and full unit/handler verification)

- [x] Add `BuildVersusTrend`, `BuildPickEmTrend`, and `BuildMemberTrend` (Co-Op, Versus, and Pick-Em) in
      `internal/record/charts.go` with unit tests verifying totals parity, 50%/zero reference lines, and `< 2` point
      suppression.
- [x] Wire the Versus, Pick-Em, and Member trend charts into `internal/web/record.go`, `web/templates/record.html`, and
      `web/templates/record_member.html`, verifying mode isolation and drill-down links in
      `internal/web/record_test.go`.

### Phase 3: Touch-and-hover SVG inspection and documentation

Complexity: low (delegated vanilla-JS popover handler and semantic SVG CSS rules following the existing live-timeline
popover pattern)

Risk: low (progressive enhancement over static server-rendered SVGs with zero data-mutation blast radius)

- [x] Add delegated `[data-record-chart]` tap/focus/hover popover handling in `web/static/app.js` and responsive SVG
      focus/halo styles in `web/static/app.css` (running `go generate ./...` as needed) so every chart point inspects
      cleanly at 375 px and desktop widths.
- [x] Update `docs/concepts/record-book.md` to document the Co-Op, Versus, Pick-Em, and member detail SVG charts, their
      minimum-point thresholds, and point inspection behavior.

## Reviews

- [x] Final review: agy@gemini-4-neon-medium
