# Design: Make the whole app phone-first and sportsbook-dense

## Key decisions

**Approach:** Establish one shared phone-first density system in `web/tailwind/input.css` and
`web/templates/layout.html` (compact `<640px` shell gutters and top rhythm, shared compact card and hairline-row tokens,
sleek visual chips and segmented controls with `44px` expanded hit areas, and wrap-not-truncate primary identities),
apply it first to the pick board (`pick-detail` two-line `96×48px` pick cells, full-name wrapping identity column with
labeled split-book text, single-row header, and tighter `pick-slate` cards), sweep every remaining screen onto the same
primitives, and enshrine the contract in `ARCHITECTURE.md`, a new `docs/concepts/phone-ui.md` living doc, updated
sandbox presets, Go template guards, and a headless-Chrome `mise run phone-audit` check across `360`, `412`, and
`448px`. Ruled out: patching only the pick-board row, shrinking tap targets below `44px`, adding a compact-mode
preference, hiding Hit chance or split lines behind a tap, and rebuilding game lines into a 3-market team grid (deferred
to a follow-up change).

**Touches:** `web/tailwind/input.css` (and generated `web/static/app.css`), `web/templates/layout.html`,
`web/templates/sandbox_phone.html`, `web/templates/media.html`, `web/templates/partials.html`,
`web/templates/pick.html`, `web/templates/week.html`, `web/templates/slip.html`, `web/templates/slip_manage.html`,
`web/templates/live.html`, `web/templates/pickem.html`, `web/templates/share.html`, `web/templates/research_bet.html`,
`web/templates/research_game.html`, `web/templates/research_player.html`, `web/templates/record.html`,
`web/templates/record_group.html`, `web/templates/record_member.html`, `web/templates/record_parts.html`,
`web/templates/record_profile.html`, `web/templates/bankroll.html`, `web/templates/recap.html`,
`web/templates/groups.html`, `web/templates/profile.html`, `web/templates/player.html`, `internal/web/*_test.go`,
`scripts/phone-audit.mjs`, `mise.toml`, `docs/concepts/phone-ui.md`, and `ARCHITECTURE.md`. Must not change: analyzer
math, Hit chance or Price tag scoring, split-line pricing logic, `data-live-key` / HTMX swap targets, `data-track`
allowlist names, `data-chance-pill` / `data-value-pill` hooks, Versus privacy rules, paid odds API calls, or the five
site themes' color palettes.

**Done when:**

- At `412 × 915` (Pixel 8 reference) and `448 × 997`, every pick-board row measures `<= 64px` tall (`<= 80px` when a
  long name wraps at `360 × 800`), pick cells stay `>= 44px` tall with Hit chance beside price visible without a tap, no
  player name or line value clips with an ellipsis, and split-book lines read as labeled text (`DK 232.5`) without
  hover.
- At `412 × 915`, the first market card on the game pick view and the first primary item on core screens start within
  about `120px` of the top of the viewport.
- Across all five themes and all core routes (`Week`, `Pick slate`, `Pick detail`, `Slip`, `Live`, `Pick-Em`,
  `Research`, `Record Book`, `Bankroll`, `Recap`, `Groups`, `Profile`, `Share`), `scrollWidth <= clientWidth` holds at
  `360 × 800`, `412 × 915`, and `448 × 997`, and every interactive control keeps a `>= 44px` touch target.
- The sandbox phone view defaults to `412 × 915` and includes `360 × 800`.
- `go test ./...`, `good-vibes check phone-board-density`, and `mise run phone-audit` pass, and the pick board and
  Research stay under their `150 KB` HTML budgets.

## Context

All UI renders server-side from Go templates embedded via `web/embed.go` (`web/templates/*.html`) and styled by a single
compiled Tailwind v4 stylesheet (`web/tailwind/input.css` -> `web/static/app.css` via `go generate ./...`). Five themes
(`paper-turf`, `redzone`, `almanac`, `thanksgiving`, `christmas`) bind semantic CSS custom properties on
`html[data-theme]`.

Several load-bearing contracts already exist in the codebase and must remain intact:

- **CSS layer ordering (`adr-ui-consistency-and-feedback`):** `.ui-badge` must stay ahead of semantic `.chance-*`,
  `.badge-*`, `.grade-*`, and `.price-*` rules in `@layer components`. Unlayered rules
  (`body:has(.ui-tab-bar) .ui-pick-dock`, `#content:has(.ui-pick-dock)`, `prefers-reduced-motion`) must remain unlayered
  so they beat utility classes.
- **Touch floor and inline hit areas:** `internal/web/template_components_test.go` and `internal/web/layout_test.go`
  assert `44px` (`2.75rem` / `min-h-11` / `h-11`) touch targets. `.ui-help-bubble::after` and `.ui-switch::after`
  already establish the expanded invisible hit-area pattern for compact controls.
- **Typography floor and page-size budgets:** `TestMinimumTextSizeFloor` in `internal/web/static_test.go` forbids text
  below `11px` (`text-2xs`) and requires `>= 12px` for lines, prices, and Hit chance. Pick-board game detail and
  Research enforce a `150 KB` rendered HTML ceiling.
- **HTMX and SSE hooks:** Pick rows rely on `.pick-line-group` (`closest .pick-line-group`), `data-live-key`,
  `data-keep-open`, `data-ticket-research-toggle`, `data-bet-preview-drawer`, and `data-chance-pill` /
  `data-value-pill`. `SplitLineParts` in `internal/web/pick.go` already populates `Items[].Code` (`DK`, `FD`) and
  `Items[].Line`, so labeled split-line text needs no backend schema changes.
- **Current phone geometry bottlenecks:**
  - `layout.html` sets `<header>` to `h-14` (`56px`) and `<main id="content">` to `px-4 pt-4` (`16px` gutters), spending
    `72px` vertically before page content and `64px` horizontally when combined with `p-4` cards (`18%` of a `360px`
    viewport).
  - `.ui-ticket-ou-grid` / `.ui-market-ou-grid` pin two `5.5rem` (`88px`) pick cells beside a portrait + truncated name
    - `80px` logo split-line badge, producing `89–91px` rows and `0–61px` for player names.
  - `sandbox_phone.html` defaults to `393 × 852` and omits `360 × 800`.

## Approach

### Before

```mermaid
flowchart TD
  subgraph Before["Before"]
    L1["layout.html<br/>h-14 (56px) header + px-4 pt-4 main"]
    C1["input.css<br/>p-4 cards, 44px-tall visual chips,<br/>88px 3-line pick cells, truncate everywhere"]
    P1["pick-detail<br/>176px sticky header + 46px filter row<br/>90px rows, 0-61px name width"]
    S1["Other screens (Week, Live, Slips, Pick-Em,<br/>Research, Record, Bankroll, Recap)<br/>ad-hoc p-4 / space-y-4 / truncate"]
    SB1["sandbox_phone.html<br/>default 393x852, no 360px floor"]
    L1 --> C1 --> P1
    C1 --> S1
  end
```

### After

```mermaid
flowchart TD
  subgraph After["After"]
    L2["layout.html<br/>h-12 sm:h-14 header + px-2.5 pt-2.5 sm:px-4 sm:pt-4 main"]
    C2["input.css density primitives<br/>--card-pad / .ui-card-pad / .ui-row-list<br/>.ui-chip--compact (44px hit) / .ui-identity-wrap"]
    P2["pick-detail & pick-slate<br/>1-row header + inline filters (<=120px)<br/><=64px rows, wrapped names, DK/FD text"]
    S2["All other screens conformed<br/>compact headers, hairline lists,<br/>compact chips, wrapped names"]
    SB2["sandbox_phone.html<br/>default 412x915 + 360x800 floor preset"]
    G2["Enshrined guardrails<br/>phone-ui.md + ARCHITECTURE.md<br/>Go guards + mise run phone-audit"]
    L2 --> C2 --> P2
    C2 --> S2
    G2 -.->|"verifies 360/412/448 across 5 themes"| C2
  end
```

### 1. Shared phone shell, density tokens, and expanded-hit-area primitives

In `web/tailwind/input.css`, define phone-first density tokens on `:root` (widening at `@media (min-width: 640px)`):

```css
:root {
  --page-gutter-x: 0.625rem; /* 10px on phones -> 1rem at 640px+ */
  --page-gutter-t: 0.625rem; /* 10px on phones -> 1rem at 640px+ */
  --card-pad-x: 0.625rem;    /* 10px on phones -> 1rem at 640px+ */
  --card-pad-y: 0.5rem;      /* 8px on phones  -> 0.875rem at 640px+ */
  --stack-gap: 0.625rem;     /* 10px section rhythm on phones */
}
```

Add four reusable component primitives in `@layer components` (above semantic `.chance-*` / `.badge-*` / `.grade-*`
rules so semantic colors still win):

- **`.ui-card-pad`**: applies `padding: var(--card-pad-y) var(--card-pad-x)` so standard cards tighten cleanly on phones
  without changing desktop breathing room.
- **`.ui-row-list` / `.ui-row-item`**: hairline-divided list container (`border-top: 1px solid var(--line)` between
  rows, `padding: 0.375rem 0.625rem`) for repeated items (slips, games, legs, standings, Pick-Em rows) instead of nested
  rounded cards.
- **`.ui-chip--compact` and compact `.ui-segmented`**: visual height `1.875rem`–`2rem` (`30–32px`) with
  `position: relative` and a `::after { content: ""; position: absolute; inset: -0.375rem 0; }` hit area so the tap
  target remains `>= 44px` vertically while horizontal chip strips and segmented bars reclaim `12–14px` of vertical
  chrome per strip. Inside `.ui-strip`, keep `padding-block: 0.375rem` (or negative margin compensation) so
  `overflow-x: auto` does not clip the expanded vertical hit box.
- **`.ui-identity-wrap`**: `min-width: 0; overflow-wrap: break-word; white-space: normal; line-height: 1.2;` for primary
  player, team, matchup, and leg names so narrow viewports wrap to two lines instead of showing an ellipsis.

In `web/templates/layout.html`:

- Trim the top bar on phones to `h-12 sm:h-14` (`48px` on phones, still holding `h-11` `44px` buttons with `2px`
  vertical breathing room) and `<main id="content">` to `px-2.5 pt-2.5 sm:px-4 sm:pt-4`, reclaiming `14px` of vertical
  chrome and `12px` of horizontal width on every screen before content starts.
- Update `web/templates/pick.html`'s sticky `top-14` offset in `pick-detail` to `top-12 sm:top-14` so the game header
  docks flush under the `48px` mobile top bar.

In `web/templates/sandbox_phone.html`:

- Add `<option value="floor" data-width="360" data-height="800">Compact floor · 360 × 800</option>` and make `pixel`
  (`Pixel 8/9 · 412 × 915`) the default `selected` option (bump the `localStorage` key to `pc_sandbox_phone_size_v3` so
  existing sessions pick up the reference default cleanly).

### 2. Pick board rows, split lines, header, and slate density

```mermaid
flowchart LR
  subgraph Row["Phone pick row (<=64px at 412/448px, <=80px wrapped at 360px)"]
    ID["Identity column (1fr, min-w-0)<br/>Full wrapped name (portrait hidden <640px)<br/>POS · TEAM · DK 232.5 · FD 234.5"]
    C1["Pick cell (6rem / 96px, 48px tall)<br/>Line 1: Side or O/U value<br/>Line 2: Hit % + Price"]
    C2["Pick cell (6rem / 96px, 48px tall)<br/>Line 1: Side or O/U value<br/>Line 2: Hit % + Price"]
    ID --- C1 --- C2
  end
```

- **Row grid (`web/tailwind/input.css`):** Update phone `.ui-market-ou-grid` / `.ui-ticket-ou-grid` to
  `grid-template-columns: minmax(0, 1fr) 6rem 6rem` (`96px` cells, `gap: 0.25rem`, `padding: 0.25rem 0.5rem`) and
  `.ui-market-single-grid` / `.ui-ticket-single-grid` to `minmax(0, 1fr) 6rem`. At `640px+`, restore `6.5rem` cells and
  wider spacing.
- **Identity column (`web/templates/partials.html`, `web/templates/media.html`):**
  - Hide the player portrait on phones (`hidden sm:block` on the portrait wrapper inside `pick-line-group`), freeing
    `36px` directly for the name while keeping portraits on `640px+` and on Research/Player detail views.
  - Replace `truncate` on the player/line label inside `pick-line-group` with `.ui-identity-wrap` (keeping the
    `data-ticket-research-toggle` button and chevron intact).
  - Add a compact text-labeled `split-line-inline` partial in `web/templates/media.html` that renders
    `DK 232.5 · FD 234.5` (home book first, `font-mono text-2xs tabular-nums`, preserving `data-split-line` and
    `data-split-line-book`) inline on the metadata subline beside `POS · TEAM`, replacing the `80px` right-hand logo box
    on phone rows. Single shared lines render concisely (`232.5`) on the same metadata line when `CompactOU` is active
    or inside the cell (`O 232.5` / `U 232.5`), keeping `data-live-key="pick-line:{{.ID}}"` intact.
- **Two-line pick cells (`pick-ou-cell-body`, `pick-market-btn-body`, `pick-cell-body`):**
  - Compact vertical padding (`padding: 0.25rem 0.25rem`, `min-height: 2.75rem`, typical height `48px`), line 1 showing
    the side/line (`O 232.5`, `Over`, `Chiefs -3.5`, `Yes`), line 2 showing the compact Hit chance pill beside the price
    (`flex-nowrap items-center justify-center gap-1`) with `>= 12px` typography (`text-xs`).
  - Keep `.pick-line-group`, `data-live-key`, `data-chance-pill`, `data-value-pill`, `pick-cell-meter`, optimistic pick
    classes, alt-line drawer, movement pills, and locked/graded read-only rows working identically.
- **Pick-detail chrome (`<= 120px` to first market card at `412px`):**
  - Collapse the sticky header to one compact row (`40–44px`): back arrow link (`←`), team logos + matchup title,
    compact kickoff time inline or tucked into a tight subline, and compact action triggers (`Filters`, `Refresh`,
    `Research`).
  - Move the collapsed `Filters` disclosure trigger into the header/tabs bar (keeping `data-keep-open="detail-filters"`
    and `data-detail-filters` so filter state and swap persistence work unchanged) instead of burning a separate `46px`
    row before the first market card.
  - Render the category tab strip with `.ui-chip--compact` (`30–32px` visual, `44px` hit area). Total height from top of
    viewport to the first market card: `48px` app header + `~70px` sticky game header + tabs = `~118px` at `412px`.
- **Pick slate (`pick-slate`):**
  - Tighten game cards to `.ui-card-pad` with a single-line matchup + kickoff/props header and a compact inline Spread /
    Total / Moneyline strip (instead of three separate stacked `<dl>` rows with borders), and switch signal and window
    chips to `.ui-chip--compact`.

### 3. App-wide screen density sweep

Apply the exact same phone rules across every remaining screen so no view feels like a different app:

- **Core Sunday screens (Phase 3):**
  - `week.html`: compact page title + action bar, tighter spotlight ticket-stub padding, compact Draft/Pick-Em/Record
    summary cards (`.ui-card-pad`), and hairline-divided recent slips rows (`<= 64px` per row).
  - `slip.html`, `slip_manage.html`, `share.html`, `slip-panel`, `pick-tray`, `pick-dock`: tighter header padding,
    `.ui-chip--compact` sibling switcher, wrapped leg/player names in `.ui-leg-row` and slip leg lists (removing
    `truncate` on primary leg titles), and tighter vertical spacing on open, locked, and Versus boards.
  - `live.html` & `live-panel`: compact single-row header (`Live` + status badge + `Alive only` compact chip), tighter
    `.ui-mode-banner` and slip card padding, wrapped slip names.
  - `pickem.html`: compact header + `.ui-chip--compact` week strip + tighter progress bar + compact hairline-friendly
    matchup rows so 4+ games fit on one screen.
- **Research, Record Book, Bankroll, Recap, and Club screens (Phase 4):**
  - `research_bet.html`, `research_game.html`, `research_player.html`, `player.html`, and research partials: tighter
    hero/summary cards (`.ui-card-pad`), compact `.ui-segmented` toggles, wrapped selection/player headings, preserving
    the `150 KB` Research HTML ceiling.
  - `record.html`, `record_group.html`, `record_member.html`, `record_parts.html`, `record_profile.html`: compact
    header + season select on one row, `.ui-segmented` mode bar with compact hit area, hairline-divided standings and
    closed-slip rows, wrapped member/slip names.
  - `bankroll.html`, `recap.html`, `groups.html`, `profile.html`: `.ui-card-pad`, `space-y-2.5 sm:space-y-4`, compact
    headers, wrapped group/user titles.

### 4. Enshrinement: living docs, Architecture, Go guards, and headless-Chrome audit

- **Living contract (`docs/concepts/phone-ui.md`):** Documents the viewport ladder (`360 × 800` floor, `412 × 915`
  reference, `448 × 997` check, `640px+` widen), vertical budgets (`<= 120px` to first primary item, `<= 64px` repeated
  row / `<= 80px` wrapped), the `44px` touch floor + expanded `::after` hit-area pattern, wrap-not-truncate for primary
  identities, the shared CSS density primitives, and the CSS layer-ordering invariants (completing the follow-up from
  `adr-ui-consistency-and-feedback`).
- **Architecture amendment (`ARCHITECTURE.md`):** Adds `### Phone-first layout and density` under Cross-cutting concerns
  with a concise Mermaid diagram showing the viewport ladder, shared primitives, and the two enforcement gates (Go
  template/CSS guards + `mise run phone-audit`), linking to `docs/concepts/phone-ui.md`.
- **Automated Go contract tests (`internal/web/template_components_test.go` & `internal/web/layout_test.go`):**
  - Assert `layout.html` uses phone-compact gutters and `h-12 sm:h-14` header, `sandbox_phone.html` defaults to
    `412 × 915` and includes `360 × 800`, and compiled `app.css` emits the density tokens and compact-hit-area rules in
    the right layer order.
  - Assert `pick-line-group` does not apply `truncate` to player names and uses labeled `DK`/`FD` split-line text.
- **Repeatable headless-Chrome phone audit (`scripts/phone-audit.mjs` + `mise run phone-audit`):**
  - Zero-dependency Node script using local Chrome DevTools Protocol (or `--headless` Chrome found at
    `/Applications/Google Chrome.app/Contents/MacOS/Google Chrome` / `CHROME_BIN`) against an ephemeral
    `SUNDAY_SANDBOX=1` server.
  - Visits core routes (`/groups/1/week`, pick slate, pick detail, open/locked slip, `/live`, `/pickem`, `/record`,
    `/bankroll`, `/groups`, `/me`) at `360 × 800`, `412 × 915`, and `448 × 997` across themes (defaulting to
    `paper-turf` + `almanac`, `--all-themes` for all five).
  - Fails non-zero on:
    1. Horizontal overflow (`document.documentElement.scrollWidth > window.innerWidth + 1`).
    2. Pick-board row height `> 64px` at `412` / `448px` (or `> 80px` when wrapped at `360px`).
    3. Pick-board cell height `< 44px` or clipped player name (`scrollWidth > clientWidth` on primary name nodes).
    4. First market card on pick detail starting `> 128px` down at `412 × 915` (allowing minor subpixel/font variance
       around the `120px` target).

## Verification

- **Unit, contract, and lint gate:** Run `go generate ./... && go test -race ./... && golangci-lint run ./...` and
  `good-vibes fix && good-vibes check phone-board-density` after each phase; verify `TestMinimumTextSizeFloor`,
  `TestTemplatesMeetTouchFloorAndSeparateDestructiveActions`, `TestPickBoardCompactOUControlsAndHoistedSplitLine`, and
  the `150 KB` HTML size-budget tests on both pick detail and Research remain green.
- **Automated phone-viewport audit:** Run `mise run phone-audit -- --all-themes` against the offline sandbox and confirm
  zero horizontal overflow at `360 × 800`, `412 × 915`, and `448 × 997`, pick rows `<= 64px` (`<= 80px` wrapped at
  `360px`), first market card within `~120px` at `412px`, no truncated player names or bare-logo split lines, and
  `>= 44px` touch targets across all five themes (`paper-turf`, `redzone`, `almanac`, `thanksgiving`, `christmas`).
- **Edge cases verified:**
  - Long player names (e.g., `Marquise "Hollywood" Brown`) wrap cleanly to 2–3 lines without pushing pick cells off
    screen or breaking row alignment.
  - Split-line rows with differing DK and FD lines show both labeled values (`DK … · FD …`) without hover or tap.
  - Locked and graded pick boards render the same compact row shape with Hit chance beside every price.
  - HTMX swaps (`pick-detail`, `closest .pick-line-group`, filter disclosure `data-keep-open="detail-filters"`, research
    toggle, alt-line drawer) preserve layout, scroll position, and optimistic pick feedback.
  - Pages with both `.ui-tab-bar` and `.ui-pick-dock` keep clean stacking and bottom clearance with no overlap.
  - Desktop (`>= 640px` and `>= 1024px` two-pane pick board) retains its wider spacing, portraits, and two-pane layout.

## Risks

- **Touch-target overlap on compact strips:** Expanding `::after` hit areas vertically on `.ui-chip--compact` inside
  tight headers could cause neighboring rows' hit boxes to overlap if spacing is too tight. *Mitigation:* keep at least
  `4px` vertical separation between interactive strips, verify computed tap rects in `scripts/phone-audit.mjs`, and keep
  `pointer-events` scoped cleanly.
- **Almanac theme borders and shadows:** Almanac adds `2px` borders and `4px` hard shadows on cards and buttons, which
  adds `2–4px` per row and can push a `62px` row over `64px` or clip inside tight containers. *Mitigation:* measure in
  Almanac by default in `phone-audit.mjs` (the tallest theme).
- **150 KB HTML ceiling on pick detail and Research:** Adding wrapper elements or longer split-line markup per row could
  push dense slates over `150 KB`. *Mitigation:* removing phone-only redundant wrapper markup and keeping
  `split-line-inline` leaner than the `<img>` logo markup actually shrinks per-row bytes; existing Go page-size tests
  enforce the ceiling on every run.
- **Existing HTML test assertions:** `internal/web/pick_test.go`, `layout_test.go`, and `template_components_test.go`
  assert specific classes and partial structure. *Mitigation:* update contract tests in the same phase as each template
  change while preserving all semantic hooks (`pick-line-group`, `data-live-key`, `data-chance-pill`, `data-value-pill`,
  `data-split-line`, `data-detail-filters`).

## TODO

### Phase 1: Phone-first shell, shared density primitives, and sandbox presets

Complexity: medium (coordinates CSS layer ordering, semantic theme tokens across five themes, global shell geometry, and
dock/sticky offsets)

Risk: medium (changes the shared shell on every screen, though layout and component contract tests verify header, tab
bar, dock, and touch-floor invariants)

- [x] Add phone-first density tokens (`--page-gutter-x`, `--page-gutter-t`, `--card-pad-x`, `--card-pad-y`,
      `--stack-gap`) and shared primitives (`.ui-card-pad`, `.ui-row-list` / `.ui-row-item`, `.ui-chip--compact`,
      compact `.ui-segmented` with `44px` expanded hit areas, `.ui-identity-wrap`) in `web/tailwind/input.css`,
      preserving `@layer components` ordering and regenerating `web/static/app.css`, with CSS contract tests in
      `internal/web/template_components_test.go`.
- [x] Tighten `web/templates/layout.html` for phones (`h-12 sm:h-14` header, `px-2.5 pt-2.5 sm:px-4 sm:pt-4` main
      container, keeping `44px` header buttons and dock/tab-bar clearance intact) and update
      `web/templates/sandbox_phone.html` to default to `412 × 915` and include the `360 × 800` compact floor preset,
      updating `internal/web/layout_test.go` and sandbox phone tests.

### Phase 2: Pick board game view and slate density

Complexity: high (unifies game lines, player props, single-option markets, locked/graded boards, split lines, alt-line
drawers, movement pills, research toggles, and HTMX/SSE hooks inside the 64px row and 150 KB ceilings across all five
themes)

Risk: high (the pick cell is the primary tap target on the app and layout regressions on narrow viewports are only
partially caught by Go HTML tests)

- [x] Rebuild phone pick rows in `web/tailwind/input.css`, `web/templates/partials.html` (`pick-line-group`,
      `pick-ou-cell-body`, `pick-market-btn-body`, `pick-cell-body`), and `web/templates/media.html`
      (`split-line-inline`): full-name wrapping identity column (portrait hidden `< 640px`), labeled `DK`/`FD`
      split-line text inline with position/team, and two-line `96×48px` pick cells keeping `>= 44px` touch targets, Hit
      chance beside price, and locked/graded parity, updating pick-board tests in `internal/web/`.
- [x] Compress `pick-detail` sticky chrome (`top-12 sm:top-14`, single-row header, `.ui-chip--compact` market tabs, and
      header-integrated `Filters` disclosure keeping `data-keep-open="detail-filters"`) so the first market card starts
      within `~120px` at `412px`, and tighten `pick-slate` game cards and signal/window chip strips while staying under
      the `150 KB` HTML ceiling.

### Phase 3: Core Sunday screens density sweep

Complexity: medium (conforms Week, Slips, Live, Pick-Em, and Share templates and partials onto the shared density
primitives without breaking live SSE updates, dock/tab stacking, or Versus privacy markup)

Risk: medium (touches high-traffic Sunday screens across five themes; Go template and route tests catch hook regressions
while visual density needs viewport checks)

- [x] Conform `web/templates/week.html`, `web/templates/pickem.html`, and `web/templates/live.html` + `live-panel` in
  `web/templates/partials.html` to `.ui-card-pad`, compact single-row headers, `.ui-chip--compact` strips, hairline
  list rows, and `.ui-identity-wrap` for primary names and matchups, updating affected tests in `internal/web/`.
- [x] Conform `web/templates/slip.html`, `web/templates/slip_manage.html`, `web/templates/share.html`, and `slip-panel`,
      `pick-tray`, and `pick-dock` in `web/templates/partials.html` to the same compact phone padding, wrapped primary
      leg identities, and sleek `44px`-hit sibling/filter controls, keeping all tests green.

### Phase 4: Research, Record Book, Bankroll, Recap, and Club screens density sweep

Complexity: medium (sweeps the remaining secondary screens onto shared density primitives while preserving Research's
150 KB budget, Record Book SVG chart popovers, and html2canvas Recap capture)

Risk: medium (broad template surface area with chart/capture interactions that require careful spacing verification)

- [x] Conform Research templates (`web/templates/research_bet.html`, `research_game.html`, `research_player.html`,
      `player.html`, and research partials in `web/templates/partials.html`) and Record Book templates (`record.html`,
      `record_group.html`, `record_member.html`, `record_parts.html`, `record_profile.html`) to `.ui-card-pad`, compact
      headers, compact `.ui-segmented` controls, hairline rows, and wrapped names while staying under Research's
      `150 KB` budget.
- [x] Conform `web/templates/bankroll.html`, `web/templates/recap.html`, `web/templates/groups.html`, and
      `web/templates/profile.html` to the shared phone density primitives and verify html2canvas Recap capture and
      existing tests pass.

### Phase 5: Enshrine phone-first contract in docs and automated phone audit

Complexity: medium (captures cross-cutting UI invariants in docs and builds a reliable headless-Chrome CDP audit across
viewports and themes against the offline sandbox)

Risk: low (adds documentation and verification tooling without altering runtime app behavior; failures surface loudly in
CI/local runs)

- [x] Write `docs/concepts/phone-ui.md` documenting the viewport ladder (`360 / 412 / 448 / 640+`), vertical budgets
      (`<= 120px` first item, `<= 64px` repeated rows), `44px` touch floor and expanded hit-area pattern,
      wrap-not-truncate rule, shared density primitives, and CSS layer-ordering invariants; amend `ARCHITECTURE.md` to
      add a `### Phone-first layout and density` cross-cutting section linking to it; run `good-vibes docs index` and
      `good-vibes docs lint`.
- [x] Add Go contract guards in `internal/web/template_components_test.go` (shared phone gutters, compact-hit-area
      primitives, no `truncate` on primary pick-board identities) and add `scripts/phone-audit.mjs` +
      `mise run phone-audit` in `mise.toml` to assert zero horizontal overflow, pick-row height `<= 64px` (`<= 80px`
      wrapped), first-card top offset `<= 128px`, `>= 44px` pick cells, and zero clipped player names at `360 × 800`,
      `412 × 915`, and `448 × 997` across all five themes.

## Reviews

- [x] Phase 1 review: agy@gemini-4-neon-medium
- [x] Phase 2 review: agy@gemini-4-neon-medium
- [x] Phase 3 review: agy@gemini-4-neon-medium
- [x] Phase 4 review: agy@gemini-4-neon-medium
- [x] Phase 5 review: agy@gemini-4-neon-medium
