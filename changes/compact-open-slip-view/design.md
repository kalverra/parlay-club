# Design: Compact picks-first open slip screen

## Key decisions

- **Approach:** Consolidate the `OPEN` slip screen into one picks-first `.ui-slip-card` ticket (header + slim inline
  next-step strip + member pick rows + compact horizontal hit-chance staircase footer). Remove the unused per-slip
  risk-vibe vote and replace the 320×148 inline-SVG quadrant and per-leg Hit/Payout mini-bars with pure-HTML/CSS
  horizontal stacked bars ("Tight Staircase") shared across open slips, pre-kickoff locked slips, and the pick tray.
  Ruled out keeping the quadrant in an expandable drawer (maintains dead SVG collision code for data already on leg
  pills), a sticky bottom action bar (mobile Safari safe-area/keyboard friction), and vertical compounding bars (cramped
  labels on narrow phones).
- **Touches:** `web/templates/partials.html`, `internal/web/review.go`, `internal/web/slips.go`, `internal/web/pick.go`,
  `internal/slips/` (`manage.go`, `rules.go`), `internal/db/risk_votes.go`, and living docs (`docs/concepts/slips.md`,
  `docs/concepts/analyzer.md`, `docs/reference/routes.md`). **Must not change:** `internal/analyzer/breakdown.go` math
  (`BuildChanceBreakdown`, `CompoundingStep`, `Takeaway`), grading/linter rules, `pick-dock` gauge and swap preview
  behavior, `LiveMode` and `GRADED` slip layouts, or SQLite schema migrations (the existing `slip_risk_votes` table
  stays inert).
- **Done when:** On a 390px phone viewport, an open slip displays the slip header, slim next-step action strip, and the
  first member's picks above the fold; no risk-vibe bar, quadrant SVG, numbered `①` badges, `PENDING` pills on open
  legs, `Log wager` button on open slips, or duplicate Hit/Payout progress bars appear; and the horizontal Tight
  Staircase renders proportionally for 1+ priced legs on open slips, pre-kickoff locked slips, and the pick tray.

## Context

`web/templates/partials.html` renders `#slip-panel` in four branches: `LiveMode`, `LOCKED`, `GRADED`, and `OPEN`.

- The `LOCKED` branch already uses a single `.ui-slip-card` with a `⋯` overflow menu (`Reopen to edit`, `+ New slip`,
  `Manage slip`) and hides `PENDING` leg pills (`{{if ne .Result "PENDING"}}`).
- The `OPEN` branch still stacks separate top-level cards: `.ui-next-card` (built from `slips.NextStep`), optional slump
  nudge, `.ui-card` risk-vibe bar (`POST /slips/{id}/risk-vote`), async `#slip-highlights`, header `.ui-slip-card`,
  quadrant `.ui-slip-card`, one `.ui-slip-card` per member, and a bottom `Manage slip` link.
- `internal/analyzer/breakdown.go` already computes `ChanceBreakdown` (`Steps`, `Compounding []CompoundingStep`,
  `FairCombinedProb`, `ImpliedCombinedProb`, `CombinedBand`, `HasVigDrag`, `VigNote`, `RedCount`, `GreenCount`,
  `Takeaway`).
- `internal/web/review.go` wraps `ChanceBreakdown` in `SlipQuadrantView`, adding 320×148 SVG dot coordinates and 12-pass
  collision nudging (`nudgeQuadrantDots`). Both `slip-panel` (`OPEN` and `LOCKED`) and `pick-tray` render
  `slip-quadrant-card`, and `pick-dock` reads the summary fields (`Show`, `FairPct`, `Band`, `CombinedPercent`,
  `HasVigDrag`, `RedCount`, `GreenCount`, `FairCombinedProb`).
- `internal/web/slips.go` and `internal/web/pick.go` query `Store.RiskVotesForSlip` and call `slips.ResolveRiskPosture`
  to pick the default `analyzer.RiskMode` for highlights and pick-board game details when `?risk=` is omitted.

### Before

```mermaid
flowchart TD
  BD["analyzer.BuildChanceBreakdown"] --> QV["SlipQuadrantView<br/>SVG dots + nudgeQuadrantDots + Compounding"]
  QV --> Open["OPEN slip-panel<br/>5 stacked cards + Quadrant + Hit/Payout bars"]
  QV --> Locked["LOCKED slip-panel<br/>Quadrant + Hit/Payout bars"]
  QV --> Tray["pick-tray<br/>Quadrant + Hit/Payout bars"]
  QV --> Dock["pick-dock<br/>Summary gauge + swap preview"]
  RV["slip_risk_votes (SQLite)"] --> Vote["POST /slips/{id}/risk-vote"]
  RV --> Posture["ResolveRiskPosture"]
  Posture --> Highlights["Highlights & board default risk"]
```

## Approach

### After

```mermaid
flowchart TD
  BD["analyzer.BuildChanceBreakdown"] --> CV["SlipCompoundingView<br/>Bars + VigNote + Takeaway + dock fields"]
  CV --> Open["OPEN slip-panel<br/>Single .ui-slip-card: header + inline Next strip + clean legs + Staircase footer"]
  CV --> Locked["LOCKED slip-panel<br/>Staircase card (no QuadrantIndex, no Hit/Payout bars)"]
  CV --> Tray["pick-tray<br/>Staircase card (no QuadrantIndex, no Hit/Payout bars)"]
  CV --> Dock["pick-dock<br/>Summary gauge + swap preview (unchanged UX)"]
  Default["analyzer.RiskModeBalanced"] --> Highlights["Highlights & board default risk (?risk= override preserved)"]
```

### 1. Remove per-slip risk-vibe voting

- Delete the `POST /slips/{id}/risk-vote` route and `voteSlipRisk` handler in `internal/web/slips.go`, along with
  `RiskVoteView`, `RiskVoteOption`, `loadRiskVoteView`, `buildRiskVoteView`, and `slipPanelView.RiskVotes`.
- In `internal/web/slips.go` (slip highlights) and `internal/web/pick.go` (game detail), default `riskMode` directly to
  `analyzer.RiskModeBalanced` whenever the `?risk=` query parameter is absent. The viewer's local
  **Safe / Balanced / Longshot** toggle continues to work unchanged.
- Delete `SetRiskVote` in `internal/slips/manage.go`, `ResolveRiskPosture` / `RiskPosture` in `internal/slips/rules.go`,
  `internal/slips/risk_votes_test.go`, and `internal/db/risk_votes.go` (+ `internal/db/risk_votes_test.go`). Do **not**
  add a migration to drop `slip_risk_votes`; leaving the table inert avoids destructive migrations and preserves
  `latestSchemaVersion`.
- Remove the `data-risk-vote` blocks from both `OPEN` and `LOCKED` branches in `web/templates/partials.html`.

### 2. Replace `SlipQuadrantView` with `SlipCompoundingView` ("Tight Staircase")

In `internal/web/review.go`, replace `SlipQuadrantView`, `SlipQuadrantDot`, `nudgeQuadrantDots`, `quadrantX`,
`quadrantY`, and the SVG constants with:

```go
type CompoundingBarView struct {
	Count    int
	Label    string  // "1 leg", "2 legs", ...
	Percent  string  // whole percent from analyzer.CompoundingStep.Percent
	WidthPct float64 // clamped [4, 100] so tiny tail odds remain visible
	Band     int     // chance-1..4 color token
	Current  bool
}

type SlipCompoundingView struct {
	Show                bool
	Band                int
	CombinedPercent     string
	ImpliedPercent      string
	HasVigDrag          bool
	VigNote             string
	RedCount            int
	GreenCount          int
	FairPct             float64
	FairCombinedProb    float64
	ImpliedCombinedProb float64
	Bars                []CompoundingBarView
	Takeaway            string
}
```

- `newSlipCompoundingView(breakdown analyzer.ChanceBreakdown) SlipCompoundingView` returns `Show: false` when
  `len(breakdown.Steps) == 0`. Otherwise it maps `breakdown.Compounding` into `Bars` with
  `WidthPct = clampFloat(roundClampedPct(step.Prob*100), 4, 100)` so even a `1%` tail bar renders a visible sliver.
- Remove `QuadrantIndex` from `slipLegView` (`internal/web/slips.go`) and `pickTrayLegView` (`internal/web/pick.go`),
  remove `ShowLegBars` from `slipView` and `pickTrayView`, and simplify `attachSlipQuadrant` into
  `buildSlipCompounding(slip, legs, reviewed)` returning `SlipCompoundingView` (only when
  `slip.Status != db.SlipGraded && !liveMode`).
- Rename `.Quadrant` to `.Breakdown` on `slipView`, `pickTrayView`, and `pickDockView`, and update `pick-dock` in
  `web/templates/partials.html` to read `.Breakdown`.
- Replace `{{define "slip-quadrant-card"}}` and `{{define "leg-chance-bars"}}` in `web/templates/partials.html` with
  `{{define "slip-compounding-card"}}`:
  - Outer wrapper: `data-slip-compounding` with subtle surface tint (`bg-surface-2/50 px-3.5 py-2.5 sm:px-4`).
  - Header row: `Hit chance by legs` on the left; `VigNote` (e.g. `Fair 26% · Book implied 28%`) or `CombinedPercent` on
    the right.
  - Tight horizontal bar list (`space-y-1`, `data-compounding-staircase`): each row is a flex line with a fixed-width
    leg label (`w-12 shrink-0 text-[11px] tabular-nums`), a proportional rounded bar (`h-2.5 rounded-full`, accented
    with `var(--chance-{{.Band}}-border)` when `.Current` and muted neutral fill otherwise), and the tip percentage
    right next to the bar (`text-[11px] font-mono tabular-nums`, bold with `← now` on `.Current`,
    `data-compounding-current`).
  - One-line `Takeaway` (`data-compounding-takeaway`) below the bars when non-empty.

### 3. Unified picks-first open slip ticket

In `web/templates/partials.html`, split the non-`LiveMode`, non-`LOCKED`, non-`GRADED` (`OPEN`) branch cleanly:

```mermaid
flowchart TD
  Siblings["Sibling switcher (only if >1 sibling)"] --> Card
  subgraph Card["Single .ui-slip-card (OPEN)"]
    H["Header: Name · Scope · Share · ⋯ menu<br/>Odds · Hit % · 2/2 picks · review tags"]
    H --> A["Inline Next Strip<br/>Deadline + primary CTA + Nudges"]
    A --> M["Member sections & clean leg rows<br/>No PENDING · No ① · No Hit/Payout bars"]
    M --> S["slip-compounding-card footer (border-t)<br/>Tight Staircase + Fair/Book + Takeaway"]
  end
  Card --> Slump["Slump nudge (when active, compact)"]
  Slump --> Highlights["#slip-highlights (when viewer still picking)"]
```

- **Header:** Mirrors the `LOCKED` header's `⋯` `<details data-slip-overflow>` menu (`+ New slip` when
  `le (len .Siblings) 1`, and `Manage slip`). Drops `Log wager` and the `OPEN` pill while `OPEN`. Combines combined
  odds, combined **Hit chance** (when `.Slip.Breakdown.Show`), and pick progress (`2/2 picks`) into one tight subtitle
  line, with `slip-review-tags` right underneath.
- **Inline Next Action Strip:** Replaces the standalone `.ui-next-card` section on `OPEN` slips. Uses a soft tinted
  strip (`bg-accent-soft/40 border-t border-line px-3.5 py-2.5 sm:px-4`, `data-next-strip`) with `Next.Title` +
  `Next.Deadline` on one compact line (plus `Next.Detail` only when needed for closed/join states), the full-width
  primary button (`Finalize slip`, `Pick N more`, `Join this slip`), and `Nudge <Name>` buttons when waiting.
- **Open leg rows:** Hide the result pill when `eq .Result "PENDING"` (matching `LOCKED`), while still rendering
  non-pending results or grading controls if a leg was graded. Remove `QuadrantIndex` and `leg-chance-bars`. Keep
  logos/portraits, side badge, selection, odds, `SplitLine`, votes, `+ Add`, `leg-review-pills` (**Hit chance** +
  **Price tag**), `Research ▾`, and `Edit`/`Delete`.
- **Staircase footer:** Render `{{template "slip-compounding-card" .Slip.Breakdown}}` at the bottom of the ticket card
  (`border-t border-line`) when `.Slip.Breakdown.Show` is true, so picks always come first.
- **Slump nudge & Highlights:** Keep `#slip-highlights` and `.SlumpNudge` outside/below the ticket card (or slump nudge
  below the action strip) so the ticket and picks stay at the top of the viewport.
- **Pre-kickoff `LOCKED` slip:** Keep its existing single-card layout, swapping `slip-quadrant-card` for
  `slip-compounding-card` and dropping `QuadrantIndex` and `leg-chance-bars`. Keep `GRADED` and `LiveMode` unchanged.

## Verification

- Run `go generate ./... && go test -short ./... && golangci-lint run ./...` and `good-vibes docs lint`.
- **Risk-vote removal:** `POST /slips/{id}/risk-vote` returns 404/405; open and locked slip HTML contains no
  `data-risk-vote`; slip highlights and pick-board game detail default to `Balanced` when `?risk=` is omitted and still
  honor `?risk=safe` / `?risk=longshot`.
- **Compounding staircase:** `newSlipCompoundingView` unit tests verify empty input (`Show: false`), 1-leg through 6-leg
  bar widths (clamped to `[4, 100]`), `Current` flag on the active leg count, `VigNote`, `Takeaway`, and dock summary
  fields (`FairPct`, `HasVigDrag`, `RedCount`, `GreenCount`).
- **Open slip layout:** HTTP handler tests verify the open slip renders a single `.ui-slip-card` containing header, `⋯`
  overflow menu (`Manage slip`, `+ New slip`), inline `data-next-strip` (for `pick`, `waiting` with nudge, `finalize`,
  and `join` states), member legs without `PENDING` pills or `leg-chance-bars` or `data-quadrant-index`, no `Log wager`
  button while `OPEN`, and `data-slip-compounding` in the footer after the legs.
- **Locked, Live, Graded, and Pick-tray regression checks:** HTTP handler tests confirm pre-kickoff `LOCKED` slips and
  `/slips/{id}/tray` render `data-slip-compounding` without SVG quadrant or `leg-chance-bars`; `pick-dock` still renders
  the hit-chance gauge and swap preview; `LiveMode` and `GRADED` slips still show `Log wager`, `LIVE`/result badges, and
  live charts unchanged.
- **Phone-width check:** Visually inspect an open slip in sandbox mode at 390px width to confirm picks are visible above
  the fold and the horizontal staircase bars do not wrap or overflow.

## Risks

- **Broken HTMX target or `slip-updated` swap:** `#slip-panel` must keep its `id="slip-panel"`, `hx-get`, `hx-trigger`,
  and `hx-swap="outerHTML"` attributes intact on the outer wrapper so live SSE updates and finalize/delete/vote actions
  continue to refresh cleanly. Caught by handler tests and sandbox smoke check.
- **Pick-dock gauge regression:** `pick-dock` reads `.Breakdown` summary fields (`Show`, `FairPct`, `Band`,
  `CombinedPercent`, `HasVigDrag`, `RedCount`, `GreenCount`, `FairCombinedProb`). Preserving every summary field on
  `SlipCompoundingView` and updating `pick.go` + `partials.html` together prevents silent template errors. Caught by
  `internal/web/pick_test.go`.
- **Tiny tail bar invisibility on 5–6 leg slips:** Clamping `WidthPct` to a 4% minimum ensures 1%–3% bars remain visible
  next to their percentage labels. Caught by unit tests in `internal/web/review_test.go`.
- **Legacy tests asserting old `data-slip-quadrant` or `data-risk-vote` attributes:** Existing tests in
  `internal/web/slips_test.go`, `internal/web/pick_test.go`, and `internal/web/review_test.go` must be updated in the
  same phase as each change so the suite stays green at every phase boundary.

## TODO

### Phase 1: Remove per-slip risk-vibe voting

Complexity: low (mechanical removal of a self-contained route, service/store methods, and template blocks; highlights
fall back to `RiskModeBalanced`)

Risk: low (unused UI control with no schema migration; covered by slip and pick handler tests)

- [x] Remove `POST /slips/{id}/risk-vote`, `voteSlipRisk`, `RiskVoteView`, and `data-risk-vote` template blocks from
      `internal/web/slips.go`, `internal/web/pick.go`, and `web/templates/partials.html`, defaulting highlights and
      board detail to `analyzer.RiskModeBalanced` when `?risk=` is omitted; remove unused risk-vote methods in
      `internal/slips/` and `internal/db/risk_votes.go` (leaving the SQLite migration table inert); update tests and
      `docs/concepts/slips.md` and `docs/reference/routes.md`.

### Phase 2: Replace quadrant SVG with compact horizontal hit-chance staircase

Complexity: medium (replaces `SlipQuadrantView` and SVG dot geometry with `SlipCompoundingView` across
`internal/web/review.go`, `internal/web/slips.go`, `internal/web/pick.go`, and `web/templates/partials.html` while
preserving `pick-dock` gauge and swap preview)

Risk: low (purely presentational over unchanged `analyzer.BuildChanceBreakdown` math, directly covered by unit and HTTP
handler tests)

- [x] Replace `SlipQuadrantView`, `SlipQuadrantDot`, and SVG geometry in `internal/web/review.go` with
      `SlipCompoundingView` and `CompoundingBarView` (proportional bar widths clamped to `[4, 100]`, labels, current-leg
      marker, vig note, takeaway, and dock summary fields), remove `QuadrantIndex` and `ShowLegBars` from
      `internal/web/slips.go` and `internal/web/pick.go`, and update `internal/web/review_test.go`.
- [x] Replace `slip-quadrant-card` and `leg-chance-bars` in `web/templates/partials.html` with `slip-compounding-card`
      (Tight Staircase horizontal stacked bars + vig note + takeaway) across open slips, pre-kickoff locked slips, and
      `pick-tray`; update `pick-dock` to read `.Breakdown`; update `internal/web/pick_test.go`,
      `internal/web/slips_test.go`, `docs/concepts/analyzer.md`, and `docs/concepts/slips.md`.

### Phase 3: Unify open slip screen into picks-first ticket card

Complexity: medium (restructures the `OPEN` branch of `slip-panel` in `web/templates/partials.html` into a single ticket
card while preserving sibling switcher, inline next-step states, HTMX swaps, highlights, and
`LOCKED`/`GRADED`/`LiveMode` branches)

Risk: low (template layout restructuring with no backend state or schema changes, verified by slip handler tests and
Tailwind CSS generation)

- [x] Restructure the `OPEN` branch of `slip-panel` in `web/templates/partials.html` into a unified `.ui-slip-card`:
      compact header (`Name`, `ScopeBadge`, `Share`, `⋯` menu with `+ New slip` and `Manage slip`, combined odds + hit
      % + pick count, `slip-review-tags`; no `OPEN` pill or `Log wager`), slim inline `data-next-strip` (title,
      deadline, primary CTA, nudge buttons), member pick sections with `PENDING` hidden on ungraded open legs, and
      `slip-compounding-card` in the ticket footer; place slump nudge and `#slip-highlights` below the ticket card;
      update `internal/web/slips_test.go` and `docs/concepts/slips.md`.

## Reviews

- [x] Final review: agy@gemini-4-neon-medium
