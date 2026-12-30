# Design: Streamline research pages and visual previews

## Key decisions

- **Approach:** Consolidate each research page (`web/templates/research_bet.html` and `research-player` in
  `web/templates/partials.html`) into one unified top card, an above-the-fold hero chart, compact secondary visuals, and
  collapsed detail disclosures. Unify `research-bet-preview` and `research-leg-preview` onto shared visual preview
  partials. Render all new visuals (usage sparklines, correlated-stat polyline overlays, diverging EPA matchup bars,
  recent team margin/total bars) with server-rendered inline SVG + HTML and lightweight progressive-enhancement vanilla
  JS in `web/static/app.js`. Rule out a client-side charting library (unnecessary bundle weight) and the interactive
  alt-line scrubber (niche relative to maintenance cost).
- **Touches:** `internal/research` (`bet.go`, `player.go`, `charts.go`, `correlated.go`, new `team_charts.go`),
  `internal/web` (`research.go`, `engagement.go`, `research_test.go`), `web/templates/research_bet.html`,
  `web/templates/partials.html`, `web/static/app.js`, and `web/tailwind/input.css`. Must not change: SQLite schema, paid
  odds sync cadence or credit floors, `internal/analyzer` grading math, `price-chance` Hit chance display invariants, or
  `slips.LegVisible` Versus privacy boundaries.
- **Done when:** On a phone-width viewport (375px), opening any player prop or team line research page shows the
  selection, Hit chance (`%`), FanDuel vs. DraftKings comparison, Fair reference, `+ Add`, and the primary chart (Game
  Log for players; Head-to-Head EPA + L5 Margins/Totals for teams) without scrolling past duplicate headers or redundant
  summary tiles; tapping a chart bar reveals its details cleanly; toggling a correlated stat draws its SVG overlay; and
  both board and slip-leg dropdowns render the same compact visual-first preview without repeating the tapped row's own
  price.

## Context

Research data is loaded read-only from SQLite by `internal/research.Service` (`LoadBet`, `LoadPlayer`, `LoadGame`,
`LoadTeamContext`) and mapped to presentation view models in `internal/web/research.go`.

### Current seams and constraints

- **Four rendering surfaces share two data pipelines:**
  1. `GET /build/bet` (`web/templates/research_bet.html`) renders a full bet research page. For player props it embeds
     `{{template "research-player" .View.Player}}`; for team lines it renders `.View.TeamContext`.
  2. `GET /build/players/{espnID}` (`web/templates/research_player.html`) renders `{{template "research-player" .View}}`
     standalone (and via HTMX swaps when changing market or L5/L10/Season window).
  3. `GET /build/bet/preview` (`research-bet-preview` in `partials.html`) renders the pick-board inline dropdown.
  4. `GET /build/legs/{id}/preview` (`research-leg-preview` in `partials.html`) renders the live slip leg inline
     dropdown after enforcing group membership and `slips.LegVisible`.
- **Invariants enforced by tests:**
  - `internal/web/template_price_guard_test.go` verifies every displayed price uses `price-chance` (always showing Hit
    chance as `%`).
  - `internal/web/engagement.go` allowlists every `data-track` attribute on interactive buttons/toggles.
  - Versus privacy guard tests verify `internal/web` and `internal/research` never read hidden opponent legs directly.
  - `go generate ./...` rebuilds `web/static/app.css` from `web/tailwind/input.css` and templates.
- **Cached data already available in SQLite (no new API calls):**
  - `db.Store.SettledGamesBeforeWeek(ctx, weekID)` returns completed games with final scores (`HomeScore`, `AwayScore`).
  - `db.Store.HistoricalLinesForGamesMarket(ctx, gameIDs, market)` returns archived closing spreads and totals when
    present.
  - `nflverse_player_weeks` already supplies game-by-game volume and opportunity rows used by `buildCorrelatedStats` in
    `internal/research/correlated.go`.
  - `term-tip` (`web/templates/partials.html`) already provides one-tap plain-English explainers linked to
    `/docs/glossary`.

## Approach

### Data flow and new read-only models

```mermaid
flowchart LR
  SQLITE[("SQLite (cached only)")] --> SVC["internal/research.Service"]
  SVC -->|"LoadPlayer"| PR["PlayerReport<br/>+ UsageTile.Sparkline<br/>+ CorrelatedStat points"]
  SVC -->|"LoadBet / LoadTeamContext"| TC["TeamBetContext<br/>+ EPAMatchups<br/>+ RecentMargins & Totals"]
  PR --> MAP["internal/web/research.go<br/>mapPlayerResearchView<br/>mapTeamContextView"]
  TC --> MAP
  MAP -->|"Embedded: true/false"| PAGE["research_bet.html<br/>research-player"]
  MAP -->|"Unified partials"| DROP["research-bet-preview<br/>research-leg-preview"]
  PAGE --> JS["web/static/app.js<br/>bar tap popover<br/>overlay & view toggles"]
```

### Template structure: Before vs. After

#### Before

```mermaid
flowchart TD
  RB["research_bet.html"] --> H1["Bet Summary (name, odds, matchup)"]
  RB --> FD["FD vs DK Snapshot Card"]
  RB --> WHY["Why This Line Is Here (open card)"]
  RB --> EVA["Expected vs Actual (orphan card)"]
  RB --> RP["research-player<br/>(duplicate header, 4 L5 cards, buried chart)"]
  RB --> TC["Team Context<br/>(duplicate matchup, 1-tile Market, 2 EPA cards)"]
  RB --> AB["All Books (repeats Consensus/Best/Home cards)"]
```

#### After

```mermaid
flowchart TD
  RB2["research_bet.html"] --> UH["Unified Top Card<br/>(Hit chance %, FD vs DK, Fair ref, + Add)"]
  UH --> HERO["Above-the-Fold Hero Visual"]
  HERO -->|"Player"| PCHART["Game Log Bars + Tap Popover<br/>+ Correlated SVG Overlay + 1-Line Read"]
  HERO -->|"Team"| TCHART["Head-to-Head EPA Matchup Bars<br/>+ L5 Margin/Total Bars + 1-Line Read"]
  PCHART --> SHAPE["Shape & Usage Card<br/>(L5 Range, Act vs Exp, Sparklines)"]
  SHAPE --> OPP["Opponent Defense L5 Chart"]
  TCHART --> COND["Conditions & Key Injuries Card"]
  OPP --> FOOT["Collapsed Disclosures: Drivers, All Books List, More in Game"]
  COND --> FOOT
```

### Module details

1. **Team head-to-head EPA and L5 margin/total charts (`internal/research/team_charts.go`,
   `internal/research/bet.go`):**
   - Add `EPAMatchupRow` to `TeamBetContext` pairing each offense against the opposing defense:
     - `Away Off Pass` vs. `Home Def Pass`
     - `Away Off Rush` vs. `Home Def Rush`
     - `Home Off Pass` vs. `Away Def Pass`
     - `Home Off Rush` vs. `Away Def Rush` Each side carries its rank (`1..32`), normalized bar width (`0..100`, where
       `#1` is longest), and semantic tier (`tough` / `neutral` / `soft`). Keep `Teams []TeamEPAContext` so the
       `Overall` toggle and existing callers still work.
   - Add `TeamFormChart` (`DefaultMode` `"margin"` or `"total"`, `MarginBars []TeamFormBar`, `TotalBars []TeamFormBar`,
     `MarginSummary`, `TotalSummary`, `TargetLine`, `OpponentATSSummary`) built from `SettledGamesBeforeWeek` for the
     bet's focus team (or home/away pair for totals). For each of the last 5 settled games, compute signed scoring
     margin (`teamScore - oppScore`) and combined total (`homeScore + awayScore`), compare against the current bet's
     spread/total line (plus historical closing line when cached in `historical_lines` to show ATS/O-U pills), and
     gracefully omit the chart when fewer than 2 settled games exist (e.g., Week 1).
2. **Player usage sparklines and SVG overlay series (`internal/research/player.go`, `internal/research/correlated.go`,
   `internal/web/research.go`):**
   - Extend `UsageTile` with `Sparkline []float64` (up to the last 5 values from `nflverse_player_weeks` for Target %,
     Snap %, Air Yards %, Carry %, etc.). In `internal/web/research.go`, normalize each non-flat series with at least 2
     points into compact SVG polyline points (`viewBox="0 0 48 16"`).
   - In `internal/web/research.go`, map each `CorrelatedStat` to a `CorrelatedOverlayView` containing aligned SVG
     polyline coordinates (`0..100` X/Y space matching the bar centers) so toggling a stat chip draws an inline SVG line
     and dots right over the Game Log bars while keeping the raw numbers readable inside the bar tap popover.
3. **Unified in-page dropdowns (`web/templates/partials.html`, `internal/web/research.go`):**
   - Extract three shared preview partials:
     - `research-preview-player-chart`: compact L5 bar chart (`h-16`) with dashed O/U line, values, and opponent labels.
     - `research-preview-epa-matchup`: compact 4-row diverging head-to-head EPA matchup bars (replaces the 6-column EPA
       table in `research-leg-preview` and text tiles in `research-bet-preview`).
     - `research-preview-pricing`: single compact line showing FD vs. DK (`price-chance`) and Fair reference estimate
       without repeating the tapped row's own price badge.
   - Update `BetPreviewView` to carry compact `PlayerChart` (when a player prop) and `EPAMatchups` / `InjuryPills` (when
     a team line) so `research-bet-preview` and `research-leg-preview` render the same visual hierarchy: 1-line read ->
     mini chart -> compact context strip -> pricing (when pre-kickoff) -> `Full breakdown & charts ->` + `+ Add`.
   - Keep `PropBar` removed from the preview template once `research-preview-player-chart` replaces it (or fall back to
     a 1-line L5 median stat chip when no bar chart exists).
4. **Embedded vs. standalone `research-player` (`web/templates/research_bet.html`, `web/templates/partials.html`):**
   - Add `Embedded bool` to `PlayerResearchView` (and preserve `embedded=1` on market/window HTMX swap links when
     embedded inside `/build/bet`).
   - When `Embedded` is `true`, `research-player` omits the duplicate player header and matchup strip, and merges
     `ExpectedVsActual` into its `Shape & Usage` card right below the Game Log chart.
   - When `Embedded` is `false` (standalone `/build/players/{espnID}`), `research-player` keeps its top header and
     matchup strip so the standalone route remains self-contained.
5. **Progressive-enhancement client interactions (`web/static/app.js`, `web/tailwind/input.css`,
   `internal/web/engagement.go`):**
   - **Bar tap/hover inspection:** Each game-log bar is a `<button>` carrying `data-bar-detail` attributes (opponent,
     defense rank, weather, own line, correlated values). Clicking/tapping toggles an accessible inline detail strip
     above or below the chart (auto-closing when another bar is tapped), replacing the 5 stacked sub-labels under each
     bar on narrow phones.
   - **Overlay & view toggles:** Lightweight delegated click handlers toggle `hidden` on the selected correlated-stat
     SVG `<g data-overlay-series="...">`, toggle `Margin | Total` on the team form chart, and toggle `Matchup | Overall`
     on the team EPA card. Re-initialize via `swappedRoot` on `htmx:afterSwap` so market/window swaps stay interactive.
   - **Term explainers:** Attach `term-tip` (`?`) triggers to `Fair reference`, `EPA`, and `Actual vs Expected` headings
     using existing glossary slugs.
   - Register new `data-track` names (`research-bar-inspect`, `research-overlay-toggle`, `research-team-chart-toggle`,
     `research-epa-view-toggle`, `research-books-toggle`) in `internal/web/engagement.go`.

## Verification

- **Automated checks:** Run `go generate ./... && go mod tidy && golangci-lint run ./... && go test -short ./...`
  (including `internal/research/...`, `internal/web/research_test.go`, `internal/web/template_price_guard_test.go`,
  engagement allowlist tests, and Versus route-walk privacy tests), plus `go test -race ./...` at final gate.
- **Data & edge-case scenarios:**
  - Player with full L5/L10 game logs, historical own lines, and nflverse correlated stats renders sparklines, SVG
    overlay coordinates, and single header when embedded in `/build/bet`.
  - Standalone `/build/players/{espnID}` still renders its own header and supports HTMX market/window swaps without
    losing embedded state.
  - Player or team in Week 1 (no settled prior games) or missing nflverse stats degrades cleanly without empty boxes,
    divide-by-zero panics, or broken SVGs.
  - Team spread/ML bet defaults the recent-form chart to `Margin`; team total bet defaults to `Total`.
  - Live leg preview (`GET /build/legs/{id}/preview`) still returns 404 for hidden Versus opponent legs and renders the
    unified mini bar chart (player) or head-to-head EPA bars (team) for visible legs.
- **Phone-width visual check (375px):** Confirm in local dev/sandbox that the unified header + hero chart fit above the
  fold on both player and team research pages, bar tap popovers do not clip horizontally, and every price displays its
  Hit chance (`%`).

## Risks

- **Broken HTMX swaps on `research-player`:** Switching market or window (`L5 | L10 | Season`) swaps `#research-player`
  via `GET /build/players/{espnID}`. If `embedded=1` is not preserved in `MarketOptionView.Href` and
  `WindowOptionView.Href`, the duplicate header would reappear after a tab switch. Mitigate with an explicit test in
  `internal/web/research_test.go` asserting `embedded=1` round-trips cleanly.
- **Price-chance or engagement guard regressions:** Moving pricing markup or adding interactive toggle buttons can
  trigger `template_price_guard_test.go` or `engagement_test.go` failures if a price omits `price-chance` or a button
  omits an allowlisted `data-track`. Caught immediately by `go test -short ./...`.
- **Chart label crowding or SVG clipping on 375px screens:** Long opponent labels or 10-bar L10 views could overflow.
  Keep horizontal scroll on L10/Season charts (`ChartScrollable`), use fixed `viewBox` SVG coordinates with
  `preserveAspectRatio="none"` for overlays/sparklines, and verify at 375px width.

## TODO

### Phase 1: Research data for team trends, matchup pairs, and usage sparklines

Complexity: medium (coordinates read-only chart builders across `internal/research` and SVG normalization in
`internal/web` using cached SQLite games, historical lines, and nflverse weeks)

Risk: low (pure deterministic read-only shaping with strong unit test coverage and no schema, sync, or template changes)

- [x] Add head-to-head `EPAMatchupRow` pairings and L5 `TeamFormChart` (margins and game totals from cached
      `SettledGamesBeforeWeek` and optional `historical_lines`) to `TeamBetContext` in
      `internal/research/team_charts.go` and `internal/research/bet.go`, map them in `internal/web/research.go`, and add
      unit tests covering normal weeks, spread vs. total defaults, and Week 1 empty-history fallback.
- [x] Populate L5 `Sparkline` values on `UsageTile` in `internal/research/player.go` and normalized SVG polyline points
      for both usage sparklines and `CorrelatedStat` chart overlays in `internal/web/research.go`, with unit tests
      covering short/flat series and missing nflverse weeks.

### Phase 2: Unified visual in-page dropdowns for players and team lines

Complexity: medium (unifies `research-bet-preview` and `research-leg-preview` onto shared visual partials while
preserving live Versus privacy, Hit chance formatting, and HTMX behavior)

Risk: medium (changes high-traffic pick board and live slip leg disclosures where visual alignment is only partially
covered by HTML assertion tests)

- [x] Add shared compact preview partials (`research-preview-player-chart`, `research-preview-epa-matchup`,
      `research-preview-pricing`) in `web/templates/partials.html`, wire `BetPreviewView` and `LegResearchPreviewView`
      in `internal/web/research.go` to supply mini bar charts and head-to-head EPA rows without repeating the tapped
      row's own price, and update `internal/web/research_test.go` to cover both board and live-leg previews (including
      Versus privacy).

### Phase 3: Streamlined player and team research pages

Complexity: medium (rebuilds `web/templates/research_bet.html` and `research-player` in `web/templates/partials.html`
with an `Embedded` mode that preserves standalone `/build/players/{espnID}` swaps and all price-chance invariants)

Risk: medium (restructures primary research page markup and existing template assertions across player and team views)

- [x] Consolidate the top summary card in `web/templates/research_bet.html` to combine selection, Hit chance (`%`),
      FanDuel vs. DraftKings comparison, Fair reference with `term-tip`, `+ Add`, and an inline all-books disclosure
      toggle (removing the redundant Consensus/Best/Your Book cards inside `data-all-books`), and update
      `internal/web/research_test.go`.
- [x] Update `research-player` in `web/templates/partials.html` and `internal/web/research.go` with `Embedded` support
      (preserving `embedded=1` on market and window HTMX links), promote the Game Log bar chart directly under the
      header, group `L5 Range`, `Actual vs Expected`, and sparkline `UsageTiles` into one `Shape & Usage` card, collapse
      `Why this line is here` drivers, and update tests for both embedded and standalone routes.
- [x] Update the team section in `web/templates/research_bet.html` to drop the duplicate matchup and 1-tile Market box,
      place the head-to-head EPA matchup chart and Recent Margins / Game Totals L5 bar chart above the fold, keep
      conditions and key injuries compact below, and update `internal/web/research_test.go`.

### Phase 4: Dynamic SVG overlays, bar tap-to-inspect, and term explainers

Complexity: low (self-contained progressive-enhancement vanilla JS in `web/static/app.js`, CSS tokens in
`web/tailwind/input.css`, and `data-track` allowlist entries following existing HTMX patterns)

Risk: medium (client-side DOM toggles and mobile popover positioning rely on manual/browser verification in addition to
Go template and engagement tests)

- [x] Implement bar tap/hover inspection popovers, correlated-stat SVG polyline overlay toggles on the player Game Log
      chart, and `Margin | Total` plus `Matchup | Overall` switches on the team page in `web/templates/partials.html`,
      `web/templates/research_bet.html`, `web/static/app.js`, and `web/tailwind/input.css`; register all new
      `data-track` names in `internal/web/engagement.go`, re-run `go generate ./...`, and verify engagement,
      price-guard, and research handler tests.

## Reviews

- [x] Phase 2 review: opencode@fireworks-ai/accounts/fireworks/models/minimax-m4
- [x] Phase 3 review: opencode@fireworks-ai/accounts/fireworks/models/minimax-m4
- [x] Phase 4 review: opencode@fireworks-ai/accounts/fireworks/models/minimax-m4
- [x] Final review: opencode@fireworks-ai/accounts/fireworks/models/minimax-m4
