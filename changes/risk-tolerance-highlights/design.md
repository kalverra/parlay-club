# Design: Risk-tolerance mode for Cleanest builds highlights

## Key decisions

- **Approach:** Add a stateless `board.RiskMode` (`RiskSafe`, `RiskBalanced`, `RiskLongshot`) to
  `board.HighlightOptions` and `SelectHighlights`, wired through a `?risk=` query parameter on
  `GET /slips/{id}/highlights` (with optional `&game=` for pick-board game detail) and a compact 3-way segmented toggle
  in `highlights-strip`. We ruled out changing `Price tag` scoring (so heavy chalk still gets `Rip Off` and never leaks
  into Safe mode) and ruled out persisting a per-user database column (risk appetite changes from slip to slip).
- **Touches:** `internal/board/highlights.go` (mode filtering, ranking, and Safe 2-leg combo cap),
  `internal/web/slips.go` + `internal/web/pick.go` (`HighlightsView.RiskMode` and `?risk=` handling),
  `web/templates/partials.html` (phone-first segmented toggle in `highlights-strip`), and `docs/concepts/analyzer.md`.
  Must not change: `internal/analyzer` grading rules, SQLite schema, or external API calls.
- **Done when:** Toggling **Safe**, **Balanced**, and **Longshot** on the slip page or pick-board game detail swaps the
  highlights strip in place via HTMX; Safe surfaces higher-Hit-chance `Good Price` (or `Fair Price` fallback, never
  `Rip Off`) legs and 2-leg combos only; Longshot surfaces longer-payout `Good Price` legs; Balanced matches existing
  behavior; and full-slate fit latency stays under 100 ms.

## Context

Today `board.SelectHighlights` (`internal/board/highlights.go`) drives all highlights strips:

- On open slips, `internal/web/slips.go` serves `GET /slips/{id}/highlights` (`slipHighlights`) and renders
  `highlights-strip` inside `#slip-highlights` (`web/templates/partials.html`).
- On the pick board's game detail (`#pick-detail`), `internal/web/pick.go` calls `board.SelectHighlights` with
  `SameGameOnly: true`, `MaxLegs: 3`, `MaxParlays: 1`, and renders the same `highlights-strip` template with
  `FromBoard: true`.
- `SelectHighlights` scores each row with `analyzer.GradeLeg`, keeps `PriceTagGood` legs on the standalone path (or top
  24 scored candidates on the `SlipLegs` fit path), sorts by `Value.Score` desc then decimal payout desc, drops
  Red-adding candidates on the fit path while lifting Green-adding candidates, and builds 2- and 3-leg combos
  (`selectTopParlays`) from the top 12 `Good Price` legs.

```mermaid
flowchart LR
  WebSlip["GET /slips/{id}/highlights"] --> Select["board.SelectHighlights"]
  WebPick["Pick Game Detail"] --> Select
  Select --> Grade["analyzer.GradeLeg + analyzer.Lint"]
  Grade --> Strip["partials.html: highlights-strip"]
```

Constraints:

- `Price tag` and `Parlay grade` rules in `internal/analyzer` stay untouched.
- `TestSelectHighlightsFitLatencyBudget` must stay under 100 ms across a full slate.
- Phone-first at 375 px; works cleanly with HTMX swaps and `<details>` receipts.

## Approach

### 1. Risk mode selection in `internal/board`

Add `RiskMode` and `ParseRiskMode` in `internal/board/highlights.go`:

```go
type RiskMode string

const (
    RiskBalanced RiskMode = "balanced"
    RiskSafe     RiskMode = "safe"
    RiskLongshot RiskMode = "longshot"
)

func ParseRiskMode(raw string) RiskMode
```

Add `RiskMode RiskMode` to `HighlightOptions` (zero value resolves to `RiskBalanced`).

```mermaid
flowchart TD
  Rows["Scored Board Rows"] --> Mode{"HighlightOptions.RiskMode"}
  Mode -->|"balanced (default)"| Bal["Good Price; sort Value -> Payout; 2-3 leg combos"]
  Mode -->|"safe"| Safe["Good Price (Fair fallback, no Rip Off)<br/>HitChance >= 55% · 2-leg combos only"]
  Mode -->|"longshot"| Long["Good Price; HitChance <= 40% (50% fallback);<br/>sort Value -> Payout; 2-3 leg combos"]
  Bal --> Fit{"SlipLegs present?"}
  Safe --> Fit
  Long --> Fit
  Fit -->|"yes"| Linter["Drop Red conflicts; lift Green stacks; single legs only"]
  Fit -->|"no"| Out["Top Legs + Allowed Combos"]
```

Mode rules:

- **`RiskBalanced` (default):** Identical to today's logic—`Good Price` legs ranked by `Value.Score` desc then decimal
  payout desc, 2- and 3-leg combos, and fit-path ranking with Green stacks first.
- **`RiskSafe` ("Just want a win"):**
  - Quality gate: keep `PriceTagGood` legs first; if fewer than `maxLegs` qualify in the target Hit-chance window, allow
    `PriceTagFair` as a secondary tier. **Never** admit `PriceTagRipOff` (so heavy `-300`+ chalk tax stays excluded).
  - Hit-chance window: prefer `Report.Chance.Prob >= 0.55`; if fewer than `maxLegs` match, widen to `>= 0.45`.
  - Ordering: sort `Good Price` before `Fair Price` fallback, then `Report.Chance.Prob` desc, then `Report.Value.Score`
    desc, then deterministic tie-breakers.
  - Combos: cap `selectTopParlays` to **2-leg combos only** (skip 3-leg combos) so Safe mode limits failure points and
    vig stack.
- **`RiskLongshot` ("Swing for it"):**
  - Quality gate: `PriceTagGood` only.
  - Hit-chance window: prefer `Report.Chance.Prob <= 0.40` (roughly `+150` or longer); if fewer than `maxLegs` match,
    widen to `< 0.50`.
  - Ordering: sort `Report.Value.Score` desc, then decimal payout desc, then deterministic tie-breakers.
  - Combos: 2- and 3-leg combos from the longshot pool with no Red findings (preferring Green stacks on tie).
- **Fit path (`len(opts.SlipLegs) > 0`):** Apply the mode's Hit-chance preference and quality gate when building
  `fitCandidates` (still capped at `maxFitCandidatePool = 24`), then run `selectTopFitLegs` so Red-adding candidates
  always drop and Green-adding candidates still lead within the chosen risk mode.

### 2. Web handlers and HTMX toggle

- Extend `HighlightsView` (`internal/web/slips.go`) with `RiskMode string` (`"safe"`, `"balanced"`, `"longshot"`),
  `GameID string` (non-empty on pick-board game detail), and `HighlightsBaseURL string`.
- Update `GET /slips/{id}/highlights` to read `r.URL.Query().Get("risk")` via `board.ParseRiskMode`, and optional `game`
  query param:
  - When `game` is empty, render the slip highlights strip (`slipHighlights`) with `RiskMode`.
  - When `game` is present, render the same-game highlights strip (`pickGameHighlights`) with `RiskMode` and
    `FromBoard: true`, so pick-board game detail swaps reuse the exact same endpoint.
- In `web/templates/partials.html` (`highlights-strip`):
  - Wrap the strip in a stable swap target (`#slip-highlights` on slip pages, `#game-highlights` on pick detail) so
    clicking a mode pill swaps only the strip (`hx-get="/slips/{{$slipID}}/highlights?risk={{.Value}}..."`,
    `hx-target="closest [data-highlights-wrap]"`, `hx-swap="outerHTML"`).
  - Render a compact 3-button segmented control (`Safe` · `Balanced` · `Longshot`) with clear active styling and
    `aria-pressed`, sized cleanly for 375 px phone width.
  - Show a one-line subtitle matching the active mode (for example, "Higher-chance legs that still avoid heavy chalk" in
    Safe mode, "Longer payouts with a Good Price tag" in Longshot mode).

### Trade-offs and rejected options

- **Relaxing `chalk_tax` in `internal/analyzer` for Safe mode:** Rejected. Heavy chalk (`-300` and worse) is
  mathematically poor value in parlays; keeping `Rip Off` excluded ensures Safe mode finds legitimately well-priced
  favorites (~`-125` to `-230`) instead of chalk traps.
- **Storing risk mode in SQLite per user or per slip:** Rejected. Adds a migration and stale preference state for
  something a group changes week to week; a stateless query param on the HTMX endpoint keeps the UX instant and
  zero-schema.

## Verification

- Standard suite: `go test -short ./...`, `go test -short -race ./...`, and `golangci-lint run ./...`.
- **Selector unit tests (`internal/board/highlights_test.go`):**
  - `RiskBalanced` and zero-value `RiskMode` produce identical output to today.
  - `RiskSafe` ranks higher-Hit-chance `Good Price` legs ahead of lower-Hit-chance legs, falls back to `Fair Price` when
    `Good Price` is scarce, **never** returns `Rip Off` chalk legs, and emits 2-leg combos only (no 3-leg combos).
  - `RiskLongshot` prioritizes `<= 40%` Hit-chance `Good Price` legs and widens gracefully when the board has few
    longshots.
  - Fit path (`SlipLegs` set) respects `RiskMode` while still dropping Red conflicts and lifting Green stacks.
  - `TestSelectHighlightsFitLatencyBudget` passes under 100 ms for `RiskSafe`, `RiskBalanced`, and `RiskLongshot`.
- **Web handler & template tests (`internal/web/slips_test.go`, `internal/web/pick_test.go`):**
  - `GET /slips/{id}/highlights?risk=safe`, `?risk=longshot`, and invalid `?risk=bogus` (falls back to `balanced`)
    render the segmented control with the active state and mode-appropriate legs.
  - `GET /slips/{id}/highlights?risk=safe&game=<gameID>` returns the game-scoped strip with `FromBoard: true`.

## Risks

- **Empty strip on narrow game slates:** A single game on the pick board may have no `Good Price` legs above 55% (Safe)
  or below 40% (Longshot). Mitigation: progressive Hit-chance fallback (`>= 45%` and `Fair Price` for Safe; `< 50%` for
  Longshot) prevents empty strips while keeping `Rip Off` excluded.
- **HTMX board-updated refresh resetting the active mode:** When `board-updated` fires on `#slip-highlights`, an
  unparameterized `hx-get` would revert to `balanced`. Mitigation: update the wrapper's `hx-get` URL to include the
  current `risk` query param on each swap so live refreshes preserve the viewer's chosen mode.

## TODO

### Phase 1: Add risk-tolerance modes to `board.SelectHighlights`

Complexity: low (extends a single pure selector function in `internal/board/highlights.go` with clear Hit-chance filters
and existing linter guardrails)

Risk: low (pure in-memory selection over cached signals with deterministic unit and latency tests)

- [x] Add `board.RiskMode` (`RiskBalanced`, `RiskSafe`, `RiskLongshot`), `ParseRiskMode`, and
      `HighlightOptions.RiskMode` in `internal/board/highlights.go`, implementing Safe (higher Hit chance, `Fair Price`
      fallback, never `Rip Off`, 2-leg combo cap), Balanced (existing default), and Longshot (longer-payout `Good Price`
      pool) across both standalone and `SlipLegs` fit paths, with unit and latency tests in
      `internal/board/highlights_test.go`.

### Phase 2: Wire risk-tolerance toggle into slip and pick-board highlights

Complexity: low (threads a query parameter through existing highlights handlers and adds a compact HTMX segmented toggle
to `highlights-strip`)

Risk: low (read-only HTMX partial swap with fail-soft query parsing and handler tests)

- [x] Thread `?risk=` (and optional `&game=`) through `GET /slips/{id}/highlights` in `internal/web/slips.go` and
      `internal/web/pick.go`, render the phone-first **Safe / Balanced / Longshot** segmented toggle in
      `web/templates/partials.html` (`highlights-strip`) preserving the selected mode across `board-updated` refreshes,
      and add handler tests in `internal/web/slips_test.go` and `internal/web/pick_test.go`. Update
      `docs/concepts/analyzer.md` to document the risk-tolerance modes.

## Reviews

- [x] Final review: agy@gemini-4-neon-medium
