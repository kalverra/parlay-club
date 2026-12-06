# Design: Compact divided ticket-card layout for leg displays

## Context

All leg-display surfaces live in `web/templates/partials.html` and share semantic CSS tokens defined in
`web/tailwind/input.css`, compiled into `web/static/app.css` via `go generate ./...` (standalone Tailwind v4 CLI). Three
selectable themes (`paper-turf`, `redzone`, and `almanac`) style `.ui-card` and semantic surface/grade/chance variables
(`--surface`, `--surface-2`, `--line`, `--line-strong`, `--positive-soft`, `--grade-clean-soft`, `--grade-solid-soft`,
`--danger-soft`, and `--chance-1..4`).

Every leg surface currently builds its own padded, nested card or button markup:

```mermaid
flowchart LR
  PARTIALS["web/templates/partials.html"]
  PARTIALS --> PICK["pick-detail<br/>pick-line-group · pick-ou-option · pick-option"]
  PARTIALS --> HI["Board highlights<br/>data-highlight-leg · data-highlight-parlay"]
  PARTIALS --> RES["Research explorer<br/>bet feed article cards"]
  PARTIALS --> TRAY["pick-tray<br/>Your picks list"]
  PARTIALS --> SLIP["Slip hub & Share card<br/>#slip-panel · data-share-leg"]
```

Key technical invariants that must hold across all surfaces:

- **HTMX partial swaps:** Pick-board forms target `closest .pick-line-group` (board mode) or `#pick-detail` (detail
  mode), and slip voting/grading targets `#slip-panel`. Any wrapper refactor must keep `.pick-line-group` as the outer
  element of each market row.
- **SSE live updates:** `web/static/app.js` updates text nodes keyed by `data-live-key="<pickRowKey>:line"`,
  `data-live-key="<pickRowKey>:price"`, and `data-live-key="pick-line:<groupID>"`.
- **Review DOM hooks:** `internal/web/analyzer_test.go`, `slips_test.go`, `pick_test.go`, and `share_test.go` assert
  `data-leg-review`, `data-chance-pill="<band>"`, and `data-value-pill="<slug>"`.
- **HTML validity:** Selectable pick cells are `<button>` elements. Interactive `<details>` elements (used by
  `leg-review-pills` today) cannot be nested inside `<button>`.
- **Research disclosure:** `bet-research-control` uses `<details>` +
  `<summary hx-get="..." hx-trigger="click once" hx-target="next [data-bet-preview-body]">` to lazy-load
  `research-bet-preview`.
- **Share screenshot capture:** The public share card (`data-share-leg`) is captured client-side by
  `html2canvas-pro.min.js`, so borders and backgrounds must use plain CSS properties already supported by all three
  themes.

## Approach

Introduce a small set of semantic divided ticket-card primitives in `web/tailwind/input.css` and shared template helpers
in `web/templates/partials.html`, then migrate every leg-display surface onto them in vertical slices.

### 1. Divided ticket-card CSS primitives and cell tints

Add component classes under `@layer components` in `web/tailwind/input.css` that work identically across `paper-turf`,
`redzone`, and `almanac`:

- `.ui-ticket-card`: Extends `.ui-card` with `overflow: hidden` and zero inner body padding so internal hairline
  dividers (`border-top` / `border-left` using `var(--line)`) run flush edge to edge inside the outer card border.
- `.ui-ticket-header`: Compact card header (`px-3 py-2`) for player identity (portrait, name, team logo, position) or
  section/slip header.
- `.ui-ticket-row`: A single market or leg row separated from its predecessor by `border-top: 1px solid var(--line)`.
- `.ui-ticket-ou-grid`: 3-column grid for paired Over/Under markets:
  - Mobile (`< 640px`): `grid-template-columns: minmax(5.75rem, 0.9fr) 1fr 1fr` so the left market/line cell and both
    Over/Under cells fit cleanly at 375px width with at least 44px row height for thumb taps.
  - Wider viewports (`>= 640px`): `grid-template-columns: minmax(8.5rem, 1.1fr) 1fr 1fr`.
- `.ui-ticket-cell`: Flush clickable `<button>` cell (`w-full h-full px-2.5 py-2 text-left transition-colors`) separated
  from adjacent cells by `border-left: 1px solid var(--line)`. No nested rounded borders or outer margins.
- Semantic cell-tint modifiers driven by existing theme variables:
  - `.ui-ticket-cell--good`: `background-color: var(--grade-clean-soft)` (soft teal tint for `Good Price`).
  - `.ui-ticket-cell--fair`: `background-color: var(--surface)` (neutral paper/surface tint for `Fair Price` or
    unpriced).
  - `.ui-ticket-cell--ripoff`: `background-color: var(--danger-soft)` (soft rose tint for `Rip Off`).
  - `.ui-ticket-cell--picked`: `background-color: var(--positive-soft); color: var(--positive-ink);` with an inset
    accent bar (`box-shadow: inset 3px 0 0 var(--positive)`) so picked cells stand out unmistakably over any Price tag
    tint.

### 2. Anatomy of a divided ticket row

```mermaid
flowchart TD
  ROW[".pick-line-group.ui-ticket-row"]
  GRID[".ui-ticket-ou-grid (3 cols)"]
  META["Col 1: Market cell<br/>Label + Line (data-live-key)<br/>Research ▾ toggle"]
  OVER["Col 2: Over button (.ui-ticket-cell)<br/>Line 1: ▲ -122 (✓ if picked)<br/>Line 2: 50% · Rip Off (data-leg-review)"]
  UNDER["Col 3: Under button (.ui-ticket-cell)<br/>Line 1: ▼ -108 (✓ if picked)<br/>Line 2: 50% · Good (data-leg-review)"]
  SUB["Optional full-width strip (border-t)<br/>Split-book badge · Drift/Sync · Combo warning"]
  DRAWER["Lazy Research drawer (full-width)<br/>data-bet-preview-body + Implied %"]

  ROW --> GRID
  GRID --> META
  GRID --> OVER
  GRID --> UNDER
  ROW -.->|"only when present"| SUB
  ROW -.->|"when Research opened"| DRAWER
```

To keep HTML valid and avoid nesting `<details>` inside `<button>`:

- Add a non-interactive `leg-review-inline` partial in `web/templates/partials.html` for use inside `<button>` cells. It
  renders `data-leg-review` with compact inline spans carrying `data-chance-pill="{{.Hit.Band}}"` (e.g., `50%`) and
  `data-value-pill="{{.Value.Slug}}"` (short label: `Good`, `Fair`, `Rip Off` on narrow phones, full label where room
  permits).
- On non-button leg rows (slip legs, pick tray, shared slip, highlights, Research explorer), keep `leg-review-pills`
  (interactive `<details>` receipts) styled more compactly so tapping Hit chance or Price tag on a slip still opens the
  receipt inline without adding extra vertical margin when closed.
- For the `Research ▾` disclosure on 3-column O/U rows: place the `<details>` at the `.pick-line-group` level (or use
  CSS grid spanning via a sibling preview container / `bet-research-control` placed cleanly below the grid when
  triggered from the market cell). Because HTML `<details>` requires `<summary>` to be its direct first child, the
  simplest zero-JS, HTMX-native layout is:
  - Keep `<details>` directly inside `.pick-line-group` when Research is available, or render the market label +
    `Research ▾` as a compact full-width top strip only when needed—Wait: to preserve the true 3-column ticket geometry
    without JS hacks, CSS `display: contents` on `<details>` lets `<summary>` sit in Col 1 of `.ui-ticket-ou-grid` while
    `[data-bet-preview-body]` spans `grid-column: 1 / -1` right underneath the three cells!
  - Let's verify browser support: `display: contents` on `<details>` works in modern Chrome/Safari/Firefox, OR even
    safer for Safari/WebKit `<details>` quirks: put the `<summary>` in Col 1 with a tiny ~8-line delegated click toggle
    in `web/static/app.js` that toggles `hidden` on the sibling `[data-bet-preview-drawer]` and lets HTMX
    `hx-trigger="click once"` populate it on first open. A tiny toggle on `data-ticket-research-toggle` avoids all
    Safari `<details>` `display: contents` bugs while preserving `hx-get` + `data-bet-preview-body`.

```mermaid
sequenceDiagram
  participant U as User (phone)
  participant BTN as Col 1 Research button
  participant JS as app.js toggle
  participant HTMX as HTMX (click once)
  participant SRV as GET /research/bet/preview

  U->>BTN: Tap "REC 6.5 ▾"
  BTN->>JS: Toggle aria-expanded & drawer [hidden]
  BTN->>HTMX: First click fires hx-get
  HTMX->>SRV: Fetch research-bet-preview
  SRV-->>HTMX: HTML fragment (thesis, L5 bar, implied %, books)
  HTMX-->>U: Swap into full-width [data-bet-preview-body]
```

### 3. Per-leg implied chance moves into Research preview

- Add `ImpliedChance string` to `BetPreviewView` in `internal/web/research.go` (populated from the existing `parlay`
  implied-probability formatter already used on the board/slip) and render it in `research-bet-preview` alongside the
  book snapshot / fair reference line.
- Remove per-leg `NN% implied` text from the compact primary rows across pick board (`pick-ou-option`, `pick-option`),
  Research explorer cards, slip legs (`#slip-panel`), and shared slip legs (`data-share-leg`).
- Keep combined parlay implied chance (`CombinedImpliedHuman` / `ReferenceImpliedHuman`) untouched on slip totals, pick
  dock, and suggested parlay headers.

### 4. Consistent ticket rows across every other leg surface

- **Game Lines (Spread, Moneyline, Team Total):** Use `.ui-ticket-card` with one `.ui-ticket-row` per market: Col 1
  shows the market name (`SPREAD`, `ML`, `TOTAL`) + `Research ▾`, Cols 2–3 show the two team/side cells with line, odds,
  Hit chance, and Price tag tint.
- **Single-option markets (Anytime TD):** Group all players in that section inside one `.ui-ticket-card` with
  hairline-divided `.ui-ticket-row` entries (player portrait + name + team on the left, tinted selectable odds/Hit
  chance/Price tag cell on the right, inline Research drawer below).
- **Board highlights & suggested parlays:** Wrap `data-highlight-leg` items inside `.ui-ticket-card > .ui-ticket-rows`
  (selection + compact review pills + odds on the left, `+ Add` cell/button on the right, optional Research drawer
  below). Render legs inside `data-highlight-parlay` as hairline-divided rows inside the parlay card.
- **Research explorer:** Render each explorer bet inside a compact divided ticket row (avatar/logo + selection +
  matchup/kickoff + market on the left; tinted odds + Hit chance + Price tag + `+ Add` on the right; `Why this line? ▾`
  full-width drawer below).
- **Slip legs, Pick tray, and Shared slip:** Wrap `#slip-panel` legs, `#pick-tray` legs, and `data-share-leg` legs
  inside `.ui-ticket-rows` (flush hairline dividers inside the existing `.ui-slip-card` / `.ui-card` instead of nested
  rounded `<li>` boxes). Keep votes, manual grading, edit/delete, split-book badge, and live progress blocks cleanly
  aligned inside each row.

### Trade-offs considered

- **Rejected: CSS `display: contents` on `<details>` for 3-column O/U Research drawers.** WebKit/Safari has
  long-standing layout bugs with `display: contents` on `<details>`/`<summary>`. A small delegated button toggle in
  `web/static/app.js` with `aria-expanded` and HTMX `hx-get` gives identical progressive structure with zero
  cross-browser layout surprises.
- **Rejected: Dropping `data-chance-pill` / `data-value-pill` attributes inside `<button>` cells.** Preserving the
  existing `data-leg-review`, `data-chance-pill`, and `data-value-pill` attributes on compact inline spans keeps all
  analyzer/grading test contracts intact and avoids splitting semantic markup between pick cells and slip rows.

## Verification

- Standard verification: `go generate ./... && go test -short ./... && go vet ./...` and
  `git diff --exit-code web/static/app.css` after regeneration to confirm `app.css` is up to date.
- **Pick board HTMX & live-key checks:** Picking, switching sides, removing, syncing drifted lines, and swapping at slip
  limit still target `closest .pick-line-group` / `#pick-detail` and preserve `data-live-key` attributes.
- **Inline Research drawer:** Clicking the Research trigger on a pick-board O/U row, game line, Anytime TD row,
  highlight, or slip leg fetches `/research/bet/preview` once, renders `data-bet-preview-body`, and displays the leg's
  implied chance inside the preview.
- **Implied chance placement:** Per-leg `implied` text no longer clutters primary rows on pick board, Research explorer,
  slip legs, or shared slip, while combined parlay implied chance still renders on slip totals, pick dock, and suggested
  parlays.
- **Theme & mobile visual check:** Verify `paper-turf`, `redzone`, and `almanac` in sandbox mode at phone width
  (`375px`) and desktop width (`1280px`) so 2–3 player cards fit per phone viewport with no horizontal overflow,
  readable contrast on all cell tints, and clean share-card screenshots.

## Risks

- **Narrow-screen text overflow in 3-column O/U grids (375px):** Long market labels (`RUSH + REC YDS`) or long Price tag
  labels (`Fair Price`) could wrap awkwardly inside a 1/3-width cell. Mitigation: abbreviate display labels in Col 1 or
  allow clean 2-line wrapping (`RUSH+REC` / `74.5`), use compact tag text (`Good` / `Fair` / `Rip Off`) inside narrow
  button cells, and verify at 375px in sandbox mode.
- **Existing HTML test assertions breaking on class or implied-text changes:** Tests in `internal/web/slips_test.go`,
  `pick_test.go`, `research_test.go`, and `analyzer_test.go` assert specific `implied` strings or wrapper classes.
  Mitigation: update test assertions in the same task as each surface migration so the repo stays green after every
  phase.
- **Picked state competing with Price tag cell tint:** A picked `Rip Off` cell could look ambiguous if both tints
  blended. Mitigation: `.ui-ticket-cell--picked` always overrides Price tag tint with `--positive-soft`,
  `--positive-ink`, an inset `--positive` bar, and a `✓` indicator.
- **Safari/mobile tap-target comfort:** Compact rows must stay easy to tap without mis-tapping Over vs Under.
  Mitigation: enforce a minimum row height of 48px (`min-h-12`) on selectable `.ui-ticket-cell` buttons and separate
  Over/Under with a visible hairline border.

## TODO

### Phase 1: Shared ticket-card primitives and Research preview implied chance

Complexity: low (Local CSS component tokens, a small delegated drawer toggle, and one view-model field in `research.go`,
following established theme and partial patterns.)

Risk: low (Additive primitives and preview enrichment that do not alter existing leg layouts until later phases adopt
them, covered by `web/embed_test.go` and `internal/web/research_test.go`.)

- [ ] Add `.ui-ticket-card`, `.ui-ticket-header`, `.ui-ticket-rows`, `.ui-ticket-row`, `.ui-ticket-ou-grid`,
      `.ui-ticket-cell`, and semantic cell-tint modifiers (`--good`, `--fair`, `--ripoff`, `--picked`) across all three
      themes in `web/tailwind/input.css`, add the `leg-review-inline` helper in `web/templates/partials.html` and the
      `data-ticket-research-toggle` handler in `web/static/app.js`, regenerate `web/static/app.css` via
      `go generate ./...`, and verify compiled classes in `web/embed_test.go`.
- [ ] Populate per-leg `ImpliedChance` on `BetPreviewView` in `internal/web/research.go` and render it in
      `research-bet-preview` (`web/templates/partials.html`), with assertions in `internal/web/research_test.go`.

### Phase 2: Pick board ticket cards (player props, game lines, Anytime TD)

Complexity: medium (Coordinates `pick-detail`, `pick-line-group`, `pick-ou-option`, and `pick-option` across paired O/U
props, two-way game lines, and single-option markets while preserving HTMX swap targets, SSE `data-live-key` bindings,
drift/sync forms, combo warnings, and `data-leg-review` hooks.)

Risk: medium (Rewrites the primary game-browsing and pick-entry markup on phone and desktop where grid wrapping, tap
targets, and theme contrast are only partially covered by Go HTML tests.)

- [ ] Migrate `pick-detail` player cards and paired O/U `pick-line-group` / `pick-ou-option` rows in
      `web/templates/partials.html` to the 3-column divided ticket-card layout (market/line + Research toggle in Col 1,
      tinted Over/Under button cells with embedded Hit chance and Price tag in Cols 2–3, full-width sub-strips for
      split-book badges, drift notices, combo warnings, and lazy Research drawer), removing per-leg `implied` text from
      primary buttons; update `internal/web/pick_test.go` and `internal/web/research_test.go` and regenerate
      `web/static/app.css`.
- [ ] Migrate non-O/U game lines (Spread, Moneyline, Team Total) and single-option sections (Anytime TD, `pick-option`)
      in `web/templates/partials.html` onto divided ticket-card rows with tinted selectable cells and full-width inline
      Research/warning strips; update `internal/web/pick_test.go` and regenerate `web/static/app.css`.

### Phase 3: Board highlights, suggested parlays, and Research explorer

Complexity: low (Applies the established `.ui-ticket-card` / `.ui-ticket-rows` primitives to highlight lists, suggested
parlays, and Research explorer bet rows without altering handlers or routes.)

Risk: medium (Updates discovery and one-tap `+ Add` leg cards across mobile and desktop where truncation and preview
disclosure layout are only partially exercised by automated HTML tests.)

- [ ] Migrate board highlights (`data-highlight-leg`), suggested parlay leg lists (`data-highlight-parlay`), and
      Research explorer bet cards in `web/templates/partials.html` to divided ticket-card rows, moving per-leg implied
      chance off the primary row while keeping `+ Add`, split-book badges, combined parlay implied chance, and inline
      Research previews intact; update `internal/web/research_test.go` and `internal/web/pick_test.go` and regenerate
      `web/static/app.css`.

### Phase 4: Slip legs, pick tray, and shared slip

Complexity: medium (Coordinates compact divided ticket rows across `#slip-panel`, `#pick-tray`, and `data-share-leg`
while preserving voting forms, manual grading menus, edit/delete actions, live progress blocks, and `html2canvas`
share-card capture.)

Risk: medium (Touches active slip management and public share cards; removing per-leg implied chance from primary leg
rows requires updating slip tests while preserving combined parlay implied chance, live/settled review pills, and mobile
ergonomics.)

- [ ] Migrate slip leg lists (`#slip-panel`), pick tray (`#pick-tray`), and public shared slip legs (`data-share-leg`)
      in `web/templates/partials.html` to `.ui-ticket-rows` divided ticket rows, removing per-leg implied chance from
      primary rows while keeping combined parlay implied chance on slip totals and dock intact; update
      `internal/web/slips_test.go`, `internal/web/analyzer_test.go`, `internal/web/share_test.go`, and
      `internal/web/pick_test.go` and regenerate `web/static/app.css`.
