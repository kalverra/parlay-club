# Design: Arcade mode stylization and perforated ticket stubs

## Key decisions

- **Approach:** Build an Arcade Mode Select visual system (`1P` steel-blue, `CO-OP`/`CO` turf-emerald, `VS`
  crimson-ember) paired with a reusable perforated ticket-stub card component (`.ui-ticket-stub`) across all three site
  themes (`paper-turf`, `redzone`, `almanac`). Keep `Single-Player` derived dynamically from group and slip membership
  via `slips.EffectiveDisplayMode`.
- **Touches:** `web/tailwind/input.css` (plus generated `web/static/app.css`), `internal/web/modes.go`,
  `internal/web/home.go`, `internal/web/live.go`, `internal/web/record.go`, `web/static/app.js`, and templates
  `web/templates/home.html`, `web/templates/slip.html`, `web/templates/week.html`, `web/templates/partials.html`,
  `web/templates/slip_manage.html`, and `web/templates/record.html`. SQLite schema, `internal/slips` rules, analyzer
  grading, and SSE/HTMX refresh mechanics do not change.
- **Done when:**
  1. Home splits solo groups into a highlighted `1P SINGLE PLAYER` hero card and multi-person groups into a
     `MULTIPLAYER · YOUR GROUPS` list of perforated ticket-stub cards showing active mode, summary, and player count
     (`4P`, `6P`).
  2. Slip creation presents side-by-side arcade Mode Select tiles (`CO-OP` vs `VERSUS`) with icons, flavor text, and
     mini player-flow diagrams while keeping `data-slip-play-mode-btn` and Versus rules panel toggling working.
  3. Active slips and Live cards use colored left rails or full-width arcade match banners instead of muted inline tags.
  4. Recent Slips and Record Book history render a fixed-width `[VS]` / `[CO]` / `[1P]` emblem column with crisp outcome
     stamps (`1ST / 6`, `WON`, `LOST`, `HOUSE`).
  5. All three site themes (`paper-turf`, `redzone`, `almanac`) render cleanly at phone width (~375px) and desktop, and
     `go generate ./...`, `golangci-lint`, and `go test -race ./...` pass.

## Context

Today `internal/slips/mode.go` exposes `DisplayMode` (`single_player`, `coop`, `versus`) and `EffectiveDisplayMode`,
while `internal/web/modes.go` maps it to a single Tailwind string in `modeBadgeClass`:

- `DisplayModeVersus` -> `"border-accent bg-accent-soft text-ink font-semibold"`
- `DisplayModeSinglePlayer` and `DisplayModeCoOp` -> `"border-line bg-surface-2 text-ink-muted"`

Templates render this string inside generic `rounded-md border px-1.5 py-0.5 text-[11px]` pills (`data-mode-badge`)
beside slate and week metadata across `week.html`, `partials.html`, `slip_manage.html`, and `live-panel`.

Key codebase constraints:

- **Theme tokens:** `web/tailwind/input.css` defines CSS custom properties for `[data-theme="paper-turf"]` (default),
  `[data-theme="redzone"]`, and `[data-theme="almanac"]`, then compiles `web/static/app.css` via `go generate ./...`.
  `paper-turf` already defines `.ui-slip-divider` with circular edge notches (`background-color: var(--page)`).
- **Home handler:** `internal/web/home.go` (`home`) currently loads only group IDs, names, and a single `Summary` string
  per group; it does not yet load member counts, active `DisplayMode`, or solo season record. Single-group users still
  auto-redirect to `/groups/{id}/week` on full-page loads.
- **Create Slip JS:** `web/static/app.js` binds `[data-slip-play-mode-btn]` and currently toggles `bg-accent`,
  `text-accent-ink`, and `text-ink-muted` alongside `aria-pressed` and `[data-slip-versus-panel].hidden`.
- **Test contracts:** Existing tests in `internal/web/slip_modes_test.go` and `internal/web/live_test.go` assert
  `data-slip-play-mode-btn="coop"`, `data-slip-play-mode-btn="versus"`, `data-mode-badge`, and readable mode strings
  such as `"Single-Player"`.

### Before

```mermaid
flowchart LR
  SLIP["slips.EffectiveDisplayMode"] --> BADGE["modeBadgeClass<br/>(accent or gray pill)"]
  BADGE --> WEEK["week.html / partials.html / live-panel"]
  HOME_H["home() handler<br/>(name + summary only)"] --> GLIST["group-list<br/>(flat list)"]
  JS["app.js<br/>(toggles bg-accent)"] --> CREATE["slip.html<br/>(2-btn toggle)"]
```

## Approach

### After

```mermaid
flowchart LR
  SLIP["slips.EffectiveDisplayMode"] --> PRES["web.ModePresentation<br/>(key, code, shortCode, label)"]
  PRES --> PARTIAL["partials.html<br/>mode-emblem & banners"]
  CSS["input.css<br/>--mode-* tokens<br/>.ui-ticket-stub<br/>.ui-mode-rail / banner / tile"] --> PARTIAL
  HOME_H["home() handler<br/>(+members, mode, solo W-L)"] --> HOME_T["home.html / group-list<br/>(1P hero + group stubs)"]
  JS["app.js<br/>(aria-pressed only)"] --> TILES["slip.html<br/>(.ui-mode-tile CO-OP / VS)"]
  PRES --> LIVE["live-panel<br/>(.ui-mode-banner cards)"]
  PRES --> HIST["week.html & record.html<br/>(fixed emblem Match Log)"]
```

### 1. Semantic mode tokens and CSS components (`web/tailwind/input.css`)

Add nine CSS custom properties in each theme block (`paper-turf`, `redzone`, `almanac`):

- `--mode-solo`, `--mode-solo-soft`, `--mode-solo-ink` (steel blue: `#2b547e` / `#e2ebf5` / `#1e3a5f` in `paper-turf`;
  bright sky-slate `#60a5fa` / `rgb(96 165 250 / 0.16)` / `#bfdbfe` in `redzone`; `#1d4ed8` / `#dbeafe` / `#1e3a8a` in
  `almanac`)
- `--mode-coop`, `--mode-coop-soft`, `--mode-coop-ink` (turf emerald: `#15803d` / `#dcfce7` / `#14532d` in `paper-turf`;
  `#22c55e` / `rgb(34 197 94 / 0.16)` / `#86efac` in `redzone`; `#15803d` / `#bbf7d0` / `#14532d` in `almanac`)
- `--mode-versus`, `--mode-versus-soft`, `--mode-versus-ink` (crimson ember: `#be123c` / `#ffe4e6` / `#881337` in
  `paper-turf`; `#f43f5e` / `rgb(244 63 94 / 0.18)` / `#fda4af` in `redzone`; `#dc2626` / `#fecaca` / `#7f1d1d` in
  `almanac`)

Expose shared component classes keyed by `data-mode="single_player" | "coop" | "versus"`:

- `.ui-mode-emblem`: compact bold monospace badge (`1P`, `CO-OP`, `VS`, or fixed-width square `1P` / `CO` / `VS` via
  `.ui-mode-emblem--log`) with solid mode background and crisp contrast ink.
- `.ui-mode-rail`: 4px–5px left border stripe tinted to the card's `data-mode` color (neutral `--line-strong` when a
  group has no active slip).
- `.ui-mode-banner`: full-width top header bar on Live and slip cards carrying the mode emblem, group/slip title, and
  subtle border separator.
- `.ui-ticket-stub`: horizontal ticket-stub container with a flex main body and a right-hand stub panel separated by a
  `1px dashed var(--line-strong)` perforation and circular top/bottom edge notches (`background-color: var(--page)` so
  notches cut cleanly into the page canvas across all themes; `almanac` uses sharp `2px solid var(--line)` border
  treatment to match its brutalist card shadow).
- `.ui-mode-tile`: selectable arcade mode card for Create Slip, styled purely through `[aria-pressed="true"]` and
  `data-mode-tile="coop" | "versus"` (showing a `▸` cursor, 2px mode border, and `--mode-*-soft` fill when active).

### 2. Mode presentation helper (`internal/web/modes.go`)

Add a small value struct alongside existing `modeBadgeClass`:

```go
type ModePresentation struct {
    Key       string // "single_player", "coop", "versus"
    Code      string // "1P", "CO-OP", "VS"
    LogCode   string // "1P", "CO", "VS"
    Label     string // "Single-Player", "Co-Op", "Versus"
    AriaLabel string // "Single-Player mode", "Co-Op mode", "Versus mode"
}
```

Templates render `Code` (or `LogCode` in compact history logs) visibly while keeping `data-mode-badge`,
`data-mode="{{.Key}}"`, and `aria-label="{{.Label}}"` (or `<span class="sr-only">{{.Label}}</span>` where tests check
readable text like `"Single-Player"`). This gives the crisp arcade `1P` / `CO-OP` / `VS` look while keeping screen
readers and existing accessibility/HTML expectations intact.

### 3. Home screen arcade select (`internal/web/home.go`, `web/templates/home.html`, `web/templates/partials.html`)

Extend `HomeCard` with:

- `MemberCount int`, `PlayerCountLabel string` (`"4P"`, `"6P"`), `IsSolo bool`
- `HasActiveSlip bool`, `Mode ModePresentation`
- `RecordSummary string` (populated for solo groups from the current season's graded slips, e.g. `"4-2 (W2)"`)

Partition `HomePage` into `SoloCards []HomeCard` and `GroupCards []HomeCard` (keeping `Cards` populated for any existing
callers/tests). On `home.html` / `group-list`:

- When `SoloCards` is non-empty, render a `SELECT MODE` heading and a double-bordered steel-blue hero card
  (`▶ [1P] SINGLE PLAYER`) showing solo record/streak and active slip status.
- Render `MULTIPLAYER · YOUR GROUPS` below with perforated `.ui-ticket-stub` cards: colored `.ui-mode-rail`, mode emblem
  (omitted when idle, never showing a fake `"FREE"` tag), group name, active slip status, and the perforated right stub
  displaying `4P` / `6P`.
- Keep the single-group auto-redirect in `home()` unchanged.

### 4. Create Slip arcade mode tiles (`web/templates/slip.html`, `web/static/app.js`)

Replace the 2-button segmented control with a 2-column grid of `.ui-mode-tile` buttons (`data-slip-play-mode-btn="coop"`
and `"versus"`):

- **CO-OP tile:** cursor `▸` (visible when `aria-pressed="true"`), star icon, `CO-OP`,
  `"Shared parlay. Win or bust together."`, and mini CSS dot flow `●+●+● → 1`.
- **VERSUS tile:** cursor `▸`, crossed-swords SVG icon, `VERSUS`, `"Every player vs each other & The House."`, and mini
  CSS dot flow `● vs ●`.

In `web/static/app.js`, keep setting `input.value`, `aria-pressed`, and `versusPanel.hidden`, and remove the `bg-accent`
/ `text-accent-ink` / `text-ink-muted` class toggles on `[data-slip-play-mode-btn]` so CSS `[aria-pressed]` controls all
tile visuals cleanly.

### 5. Active slips, Live banners, and Match-Log history

- **Active / Spotlight slips (`week.html`, `partials.html`, `slip_manage.html`):** Apply `.ui-mode-rail` on spotlight
  cards (replacing generic `border-l-accent`), replace inline gray mode pills with `.ui-mode-emblem`, and apply
  `.ui-ticket-stub` perforation on active ticket cards where a right-hand CTA or status stub fits cleanly at phone
  width.
- **Live (`partials.html` `live-panel`, `internal/web/live.go`):** Wrap each live slip card header in a full-width
  `.ui-mode-banner` (`[VS] Office Degens · Sunday Showdown`, `[CO-OP] Sunday Parlay Club`, `[1P] Solo Card`) so each
  card in a multi-slip Live feed is color-coded from the top edge. Upcoming pre-reveal Versus cards keep their privacy
  boundary (no opponent legs) while wearing the crimson `VS` banner.
- **History / Past slips (`week.html` Recent Slips, `record.html` Graded slips & Graded Versus slips):** Render a
  grouped Match Log card with crisp horizontal dividers, a fixed-width left `.ui-mode-emblem--log` square (`VS`, `CO`,
  `1P`) so modes align vertically, slip title + subtitle (`Beat The House · +640`, `4/4 legs · +380`), and right-aligned
  outcome stamps (`1ST / 6`, `WON`, `LOST`, `HOUSE`, `PUSH`).

## Verification

- Standard suite: `go generate ./... && golangci-lint run ./... && go test -race ./...`
- Home screen: test a user with both a 1-person solo group and 2+ multi-person groups (one with active Co-Op, one with
  active Versus, one idle) and verify `SoloCards` vs `GroupCards`, `1P` hero card, `4P`/`6P` stubs, and that a
  single-group user still redirects to `/groups/{id}/week`.
- Create Slip: verify `/slips/new` renders both `.ui-mode-tile` buttons with `data-slip-play-mode-btn`, `aria-pressed`
  default state, and hides Versus for solo groups.
- Live & Active slips: verify `/live`, `/groups/{id}/week`, and `/slips/{id}` render `.ui-mode-banner` / `.ui-mode-rail`
  with `data-mode="single_player|coop|versus"` and preserve Versus pre-reveal hiding and SSE `data-live-*` hooks.
- History: verify Recent Slips on `/groups/{id}/week` and graded lists on `/record` render the fixed-width `VS` / `CO` /
  `1P` log emblems and outcome stamps without breaking existing Record Book filters.
- Visual check in local dev / sandbox at 375px phone width and 1280px desktop across all three themes (`paper-turf`,
  `redzone`, `almanac`) to confirm ticket-stub notches align with `--page` background and contrast meets readability.

## Risks

- **Perforated notch contrast across themes:** Circular notches use `background-color: var(--page)`, so if a
  `.ui-ticket-stub` is nested inside another `--surface` container instead of directly on `--page`, the notches will
  show the wrong color. Mitigation: document and restrict `.ui-ticket-stub` to top-level cards sitting on `--page`, and
  verify across all three themes.
- **Existing test assertions on mode strings:** Several tests assert `"Single-Player"`, `"Co-Op"`, `"Versus"`, or
  `data-mode-badge`. Mitigation: keep `data-mode-badge` and include accessible full mode labels (`sr-only` or
  `aria-label` where short codes `1P`/`CO`/`VS` are displayed), and update tests intentionally where markup changes.
- **Extra queries on Home:** Loading member counts and solo season record per group adds queries on `/`. Mitigation:
  Home is only visited by multi-group users (single-group users redirect) and a person belongs to a handful of groups,
  so per-group SQLite reads stay sub-millisecond with `AddDBTiming` tracking.

## TODO

### Phase 1: Mode tokens, arcade emblems, and ticket-stub CSS

Complexity: low (additive CSS custom properties, utility components, and a small Go presentation helper following
existing theme-token patterns)

Risk: low (no existing template layouts change yet; verified directly by `go generate`, linter, and unit tests)

- [x] Add `--mode-solo-*`, `--mode-coop-*`, and `--mode-versus-*` semantic tokens across `paper-turf`, `redzone`, and
  `almanac` in `web/tailwind/input.css`, plus `.ui-mode-emblem`, `.ui-mode-emblem--log`, `.ui-mode-rail`,
  `.ui-mode-banner`, `.ui-mode-tile`, and `.ui-ticket-stub` component classes, then regenerate `web/static/app.css`.
- [x] Add `ModePresentation` and `modePresentation(slips.DisplayMode)` in `internal/web/modes.go` plus a shared
  `mode-emblem` partial in `web/templates/partials.html`, with unit tests in `internal/web/slip_modes_test.go`.

### Phase 2: Arcade Home group picker and Create Slip mode tiles

Complexity: medium (enriches Home handler with membership counts, active mode, and solo record while coordinating
template markup and `app.js` tile selection state)

Risk: medium (modifies landing and slip creation flows where HTMX visibility refresh, single-group redirect, and Versus
panel toggling must stay intact at phone width)

- [x] Enrich `HomeCard` and `HomePage` (`SoloCards` vs `GroupCards`) in `internal/web/home.go` and redesign
      `web/templates/home.html` and `group-list` in `web/templates/partials.html` into the arcade `SELECT MODE` view
      (`1P` hero card + perforated `MULTIPLAYER · YOUR GROUPS` ticket-stub cards), with handler tests.
- [x] Replace the slip-creation mode toggle in `web/templates/slip.html` with side-by-side `.ui-mode-tile` arcade cards
      (`CO-OP` vs `VERSUS`) and update `web/static/app.js` to drive active styling via `aria-pressed`, with tests in
      `internal/web/slip_modes_test.go`.

### Phase 3: Active slips, Live match banners, and Match-Log history

Complexity: medium (updates spotlight slips, slip headers, Live panel, Recent Slips, and Record Book history while
preserving SSE/HTMX targets and Versus pre-reveal privacy)

Risk: medium (broad template surface across three themes where layout polish and notch alignment require both HTML tests
and visual verification at phone width)

- [x] Upgrade active/spotlight slip cards in `web/templates/week.html`, slip headers in `web/templates/partials.html`
      and `web/templates/slip_manage.html`, and Live cards in `web/templates/partials.html` / `internal/web/live.go` to
      use `.ui-mode-rail`, `.ui-mode-banner`, `.ui-mode-emblem`, and `.ui-ticket-stub` framing, with tests in
      `internal/web/live_test.go` and `internal/web/slip_modes_test.go`.
- [x] Upgrade Recent Slips in `web/templates/week.html` and graded slip histories in `web/templates/record.html` /
  `internal/web/record.go` into the fixed-width `[VS]` / `[CO]` / `[1P]` arcade Match Log with mode-aware outcome
  stamps, update `docs/concepts/slips.md` for the mode visual presentation, and add tests in
  `internal/web/record_test.go`.

## Reviews

- [x] Final review: claude@claude-sonnet-5-6
