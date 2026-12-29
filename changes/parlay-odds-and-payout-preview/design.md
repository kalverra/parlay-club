# Design: Show live implied odds and dollar payout while building parlays

## Key decisions

**Approach:** Add pure payout-preview math and currency formatting to `internal/parlay`, resolve a viewer preview stake
(most recent saved wager stake when positive, otherwise `$10`), and render inline implied percentage plus
`$10 profits $X` consistently across `pick-dock`, `pick-tray`, open/pre-kickoff-locked `slip-panel` headers, and
`highlights-strip` combo cards. Add instant client-side stake preset chips (`$5`, `$10`, `$25`, `$50`) inside
`pick-tray` using `data-decimal-odds` and a small pure helper in `web/static/app.js` with zero extra network calls.
Ruled out: embedding a server-backed wager calculator in the tray (adds latency and mixes previewing with wager logging)
and adding a user preference column for preview stake (last wager stake already captures personal unit size).

**Touches:** `internal/parlay`, `internal/web` (`pick.go`, `slips.go`, `engagement.go`), `web/templates/partials.html`,
`web/static/app.js`, and docs (`docs/concepts/slips.md`, `docs/reference/odds-math.md`). No database migrations, no new
routes, and no changes to **My wager** persistence or grading.

**Done when:** Tapping legs on the pick board updates the dock and tray with combined American odds, visible inline
implied chance, and `$10 profits $X` (and tapping `$5`/`$10`/`$25`/`$50` in the tray recalculates profit and total
return immediately); open and pre-kickoff locked slip headers show inline implied chance and `$10 profits $X` without
relying on hover tooltips; and combo highlight cards show `$10 profits $X` beside their combined odds.

## Context

- `internal/parlay/parlay.go` already computes `CombinedOdds`, `DecimalToAmerican`, `DecimalImpliedProb`,
  `FormatChance`, and `Payout(stake, decimal, boostPct)`. It has no profit-preview helper or currency formatter.
- `internal/web/pick.go` builds `PickDockView` inside `dockFrom` (`Combined`, `CombinedAmerican`, `CombinedImplied`,
  `CombinedImpliedHuman`, `Breakdown`).
  - `pick-dock` (`web/templates/partials.html`) renders `Picked of Limit · Vegas Implied X% · 1.91x (-110)` on one
    monospaced line.
  - `pick-tray` renders `Your picks` + `Picked of Limit`, then the `slip-compounding-card`, then legs—without showing
    combined odds or payout.
- `internal/web/slips.go` builds `SlipView` via `slipCombinedOdds(visibleLegs)` (`CombinedOdds`, `CombinedDecimal`,
  `CombinedImplied`, `HasCombinedOdds`).
  - Open and pre-kickoff locked slip headers render `{{.Slip.CombinedOdds}} combined` with `{{.Slip.CombinedImplied}}`
    only in a `title` attribute.
  - `highlightsView` builds `HighlightParlayView` (`CombinedOdds`, `CombinedImplied`, `CombinedImpliedHuman`) for
    Cleanest Builds / Best Fits combo cards.
- `db.Store.LatestWagerForUser` already exists (used by `wagerView` to prefill the **My wager** modal).
- Every interactive button in templates must carry a `data-track` name present in `internal/web/engagement.go`'s
  allowlist (enforced by `engagement_templates_test.go`).

## Approach

### Data flow

```mermaid
flowchart LR
  Legs["Counting legs"] --> Math["parlay.CombinedOdds + PayoutPreview(stake, dec)"]
  Math --> Dock["PickDockView<br/>+264 · 27% implied · $10 profits $26.40"]
  Math --> Tray["pick-tray<br/>odds, implied vs fair, $5/$10/$25/$50 chips"]
  Math --> Hub["SlipView header<br/>+264 · 27% implied · $10 profits $26.40"]
  Math --> Hi["HighlightParlayView<br/>+264 · 27% implied · $10 profits $26.40"]
```

### 1. Pure payout preview helpers (`internal/parlay/parlay.go`)

Add pure, allocation-light preview math and formatting:

```go
// DefaultPreviewStake is the reference stake used for parlay payout previews
// when a viewer has no prior wager stake on file.
const DefaultPreviewStake = 10.0

// PayoutPreview returns net profit and total return (stake included) for stake
// at straight decimal odds (> 1). Returns ok=false for non-positive or
// non-finite stake, or decimal <= 1.
func PayoutPreview(stake, decimal float64) (profit, totalReturn float64, ok bool)

// FormatDollars formats a non-negative dollar amount compactly: whole dollars
// when cents are .00 ("$10", "$26"), otherwise two decimals ("$26.40").
func FormatDollars(amount float64) string

// FormatProfitPreview formats a concise payout preview such as
// "$10 profits $26.40" (or "" when invalid).
func FormatProfitPreview(stake, decimal float64) string
```

- `PayoutPreview` uses `totalReturn = Payout(stake, decimal, 0)` and `profit = totalReturn - stake`.
- `FormatDollars` rounds to cents (`math.Round(amount*100)/100`) first so `26.004` formats cleanly as `"$26"` and `26.4`
  formats as `"$26.40"`.

### 2. Preview stake resolution (`internal/web`)

- Add a helper `viewerPreviewStake(ctx, store, userID)` returning `wager.Stake` from `store.LatestWagerForUser` when
  present and positive (capped/formatted cleanly, e.g. if saved wager is `$25`, show `$25 profits $66`), falling back to
  `parlay.DefaultPreviewStake` (`$10`).
- On public share pages (`GET /s/{token}`, viewer 0) and combo highlight cards, always use `parlay.DefaultPreviewStake`
  (`$10`) so shared/cached cards never expose personal wager habits.

### 3. Pick dock and pick tray (`internal/web/pick.go`, `web/templates/partials.html`, `web/static/app.js`)

- Extend `PickDockView` with:
  - `CombinedDecimal float64` (raw numeric decimal for client-side preset math)
  - `PreviewStake float64`
  - `PreviewStakeLabel string` (e.g. `"$10"`)
  - `ProfitPreview string` (e.g. `"$10 profits $26.40"`)
  - `ReturnPreview string` (e.g. `"$36.40 back"`)
  - `HasSameGameLegs bool` (true when 2+ counting legs share a game, so the tray can add a quiet one-line note that
    books price same-game parlays lower than straight math)
- **Pick dock (`pick-dock`):** Keep it two crisp lines on phone width (375 px):
  - Line 1: `Your picks` + `Picked of Limit` (right-aligned or inline muted badge)
  - Line 2 (when `len(.Legs) > 0`): `{{.CombinedAmerican}}` · `{{.CombinedImplied}} implied` · `{{.ProfitPreview}}`
    (with `tabular-nums`, truncating cleanly without pushing the `Slip` button off-screen). Keep the compact chance
    gauge bar directly below.
- **Pick tray (`pick-tray`):** Add a compact **Parlay payout** summary block right below the `Your picks` header when
  `len(.Legs) > 0`:
  - Shows combined American odds (`+264`), decimal (`3.64x`), Vegas implied chance (`27% implied`), and—when
    `Breakdown.CombinedPercent` is present—the fair **Hit chance** beside it so the vig gap is clear at a glance.
  - Shows the live payout line (`data-payout-preview`, `data-decimal-odds="{{printf "%.6f" .CombinedDecimal}}"`) reading
    `"$10 profits $26.40 ($36.40 back)"`.
  - Below it, four compact stake chips (`$5`, `$10`, `$25`, `$50`, each with `data-payout-stake="..."` and
    `data-track="preview-stake"`). Tapping a chip updates the `data-payout-preview` text and active chip state in
    `web/static/app.js` with pure JS arithmetic matching `parlay.PayoutPreview` and `parlay.FormatDollars`, and stores
    the selected preset in `sessionStorage` (`pc_preview_stake`) so subsequent HTMX tray refreshes keep the chosen chip.
    Works without JS via the server-rendered default.
  - When `HasSameGameLegs` is true, display one muted caption: `"Straight math — books price same-game parlays lower."`

### 4. Slip headers and Highlights combo cards (`internal/web/slips.go`, `web/templates/partials.html`)

- Extend `SlipView` with `CombinedProfitPreview string` (formatted with `viewerPreviewStake`, or `$10` on share cards)
  and `HasCombinedOdds` already set when priced counting legs exist.
- On **open slips** and **pre-kickoff locked slips** (when the viewer has not logged a personal wager yet, or always in
  the summary strip beside combined odds):
  - Render inline `{{.Slip.CombinedOdds}}` · `{{.Slip.CombinedImplied}} implied` · `{{.Slip.CombinedProfitPreview}}`
    instead of hiding implied % in a `title` attribute.
  - Omit the dollar preview on **settled (`GRADED`)** and **live** slip headers where live hit chance and actual logged
    wagers take focus (keeping `CombinedOdds` and `CombinedImplied`).
- Extend `HighlightParlayView` with `ProfitPreview string` (`parlay.FormatProfitPreview(10, combinedDecimal)`) and
  render it inline next to `{{.CombinedImplied}} implied` and `{{.CombinedOdds}}` on `highlights-strip` combo cards.
- Register `"preview-stake"` in `internal/web/engagement.go`'s button allowlist so `engagement_templates_test.go`
  passes.

## Verification

- **Odds math tests (`internal/parlay/parlay_test.go`):** Cover `PayoutPreview`, `FormatDollars`, and
  `FormatProfitPreview` across favorites (`-200`), standard `-110`, multi-leg longshots (`+1250`), whole-dollar rounding
  (`$26.00` → `"$26"`), fractional cents (`$26.40`), zero/negative/NaN/Inf stakes, and `decimal <= 1`.
- **Dock & tray tests (`internal/web/pick_test.go`):** Verify `pick-dock` and `pick-tray` render combined American odds,
  visible inline implied %, and `$10 profits $X` (and use the viewer's last wager stake when one exists), include the
  SGP straight-math note when 2+ legs share a game, omit payout when empty or unpriced, and emit valid
  `data-decimal-odds` and `data-track="preview-stake"` attributes.
- **Slip hub & highlights tests (`internal/web/slips_test.go`, `internal/web/share_test.go`):** Verify open and
  pre-kickoff locked slip headers render inline implied % and `$10 profits $X` (not hover-only), settled/live headers
  omit the dollar preview, share pages always use `$10` (never leaking a viewer's personal stake), and combo highlight
  cards include `$10 profits $X`.
- **Engagement & layout tests:** `engagement_templates_test.go` and `engagement_static_test.go` pass with the new
  `preview-stake` action; check phone width (375 px) visually in local dev so the dock never overflows.
- Run `go test -race ./...` and `golangci-lint run ./...`.

## Risks

- **Phone dock crowding.** Adding `$10 profits $26.40` to the fixed bottom dock could wrap or clip at 375 px width. Keep
  the dock copy compact (`+264 · 27% · $10→+$26.40` or `+264 · 27% implied · $10 profits $26.40` with `truncate` and
  shortened prefix `Vegas Implied` moved to the tray) and verify at 375 px.
- **Misleading SGP payout expectation.** Books apply a correlation haircut to same-game parlays, so straight combined
  odds overstate SGP payouts. Showing the one-line straight-math disclaimer in the tray whenever legs share a game sets
  accurate expectations without trying to guess book-specific SGP pricing.
- **JS/Go formatting drift on stake chips.** Keep the JS formatter in `web/static/app.js` identical to
  `parlay.FormatDollars` (round to cents, drop `.00`) and cover the math in unit tests.

## TODO

### Phase 1: Pure payout preview helpers and pick dock/tray integration

Complexity: low (pure math helpers and standard view-model/template wiring following existing `pick-dock` and
`pick-tray` patterns)

Risk: low (read-only display with strong unit and template test coverage and zero DB mutations)

- [x] Add `DefaultPreviewStake`, `PayoutPreview`, `FormatDollars`, and `FormatProfitPreview` to
      `internal/parlay/parlay.go` with unit tests, and document them in `docs/reference/odds-math.md`.
- [x] Extend `PickDockView` in `internal/web/pick.go` with combined decimal odds, viewer preview stake (last wager or
      `$10`), `ProfitPreview`, `ReturnPreview`, and `HasSameGameLegs`; update `pick-dock` and `pick-tray` in
      `web/templates/partials.html`, add the stake-preset switcher in `web/static/app.js`, register `preview-stake` in
      `internal/web/engagement.go`, and add handler/template tests in `internal/web/pick_test.go`.

### Phase 2: Inline implied odds and payout previews on slip headers and highlights

Complexity: low (extends existing `SlipView` and `HighlightParlayView` fields and template blocks)

Risk: low (read-only presentation; existing slip, share, and highlight tests verify rendered output and privacy)

- [x] Surface inline implied chance and `$10 profits $X` (using viewer preview stake on authenticated slips and fixed
      `$10` on public share pages) on open and pre-kickoff locked slip headers in `internal/web/slips.go`,
      `internal/web/share.go`, and `web/templates/partials.html`, replacing hover-only implied tooltips, with tests in
      `internal/web/slips_test.go` and `internal/web/share_test.go`.
- [x] Add `$10 profits $X` to `HighlightParlayView` combo cards (`internal/web/slips.go`, `web/templates/partials.html`)
      with tests, and update `docs/concepts/slips.md` to reflect the live payout preview across the dock, tray, slip
      headers, and highlights.

## Reviews

- [x] Final review: agy@gemini-4-neon-medium
