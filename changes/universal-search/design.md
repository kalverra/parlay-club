# Design: Universal header search

## Key decisions

- **Approach:** Replace the inline pick-board search combobox (`#pick-q`), mobile in-game filter (`#pick-detail-q`), and
  slip-only `GET /slips/{id}/pick/suggest` route with one persistent signed-in header trigger opening a top-anchored
  `<dialog id="universal-search-dialog">` (via `openModalSheet` / `closeModalSheet`) backed by one cached HTMX endpoint
  `GET /search/results`. The endpoint returns an empty-query quick-browse list of upcoming games on open, and grouped
  **Games**, **Players** (offensive-first with nflverse aliases), and **Lines** (each pairing its price with Hit chance
  `%` via `{{template "price-chance" ...}}`) on query, adapting tap and **+ Add** actions to whether `Page.Search`
  carries an active editable slip. Ruled out keeping a smaller inline search bar on the pick board (still steals mobile
  space and leaves other tabs unsearchable), using a bottom-anchored sheet (covered by the mobile soft keyboard while
  typing), and building a client-side index (duplicates cached SQLite state and drifts from server-rendered Hit chances
  and Versus rules).
- **Touches:** `internal/board/search.go` (extend cached search to return ranked `Lines` alongside `Players` and
  `Games`), `internal/web/search.go` (new unified `GET /search/results` handler, replacing `internal/web/suggest.go`),
  `internal/web/page.go` (`Page.Search` context), `internal/web/pick.go` / `pick_state.go` / `build_board.go` /
  `slips.go` / `player.go` (populate `Page.Search`, retire `#pick-q` & `#pick-detail-q` wiring),
  `web/templates/layout.html` (375px-safe header trigger + top-anchored `<dialog>`), `web/templates/partials.html`
  (remove inline search bars, add `universal-search-results` partial), `web/tailwind/input.css`, `web/static/app.js`
  (shortcut `Cmd/Ctrl+K` & `/`, keyboard navigation inside overlay, clean add-and-close flow), engagement allowlists
  (`internal/web/engagement.go`, `engagement_test.go`), and living docs (`docs/reference/routes.md`,
  `docs/concepts/slips.md`). Must not touch `/docs/glossary` (`#docs-glossary-q`), trigger paid odds calls, expose
  search on `/s/{token}` or signed-out pages, bypass `openModalSheet` (single `.showModal()` guard), or leak hidden
  Versus legs.
- **Done when:** Inline search inputs are gone from Build and the Pick Board; signed-in users see a 44px search button
  on 375px phones (with comfortable room for the group switcher, bankroll pill, and avatar) and a compact search bar
  with shortcut hint on desktop; opening search (tap, `Cmd/Ctrl+K`, or `/`) opens a top-anchored overlay above the phone
  keyboard with instant upcoming games before typing and grouped Games, Players, and Lines (`price-chance` `%`) while
  typing; **+ Add** adds/swaps directly on an active editable slip and opens `#bet-add-dialog` elsewhere; and all
  privacy, price-chance, modal, and engagement guards pass.

## Context

After `unified-pick-and-build`, Build (`/build`) and the Pick Board (`/slips/{id}/pick`) share one template shell
(`web/templates/pick.html` + `pick-slate` / `pick-detail` in `web/templates/partials.html`). Live betting search lives
in two inline inputs inside that shell:

1. `#pick-q` in `pick-slate`: debounced form swapping `#pick-body` via `GET /slips/{id}/pick/results`, plus an autofill
   combobox hitting `GET /slips/{id}/pick/suggest` (`internal/web/suggest.go` → `board.Suggest`). Twelve+ pick-board
   controls currently use `hx-include="#pick-state, #pick-q"`.
2. `#pick-detail-q` in `pick-detail` (`lg:hidden`): mobile-only filter swapping `#pick-detail` via
   `GET /slips/{id}/pick/detail`.

`#docs-glossary-q` on `/docs/glossary` is separate and stays untouched.

Key codebase invariants this design must obey:

- **375px top-header budget:** `layout.html` currently holds Back/Home (44px) + group switcher (up to 144px) +
  `.WeekLabel` (~54px) + `<span class="flex-1"></span>` + [Sandbox ~36px] + Bankroll pill (~48–66px) + avatar (44px).
  Adding a 44px search button without reclaiming space squeezes the group switcher to ~50px.
- **Single `.showModal()` guard:** `internal/web/static_test.go` asserts `strings.Count(script, ".showModal()") == 1`.
  Every new `<dialog>` MUST open via `openModalSheet(dialog, trigger)` and close via `closeModalSheet(dialog)`.
- **Bankroll-before-avatar order:** `TestLayoutHeaderBankrollAndShareCapture` asserts `#header-bankroll-link` appears
  immediately before the profile avatar link, so the search trigger sits before `#header-bankroll-link`.
- **Price + Hit chance guard:** `TestTemplatesPairEveryPriceWithAChance` requires every template price to render via
  `{{template "price-chance" ...}}` backed by `internal/analyzer` (never raw `formatOdds` or `parlay.ImpliedProb`).
- **Engagement & Versus guards:** Every `<button>` needs an allowlisted `data-track` name (and removed buttons must have
  unused names cleaned up), every signed-in GET route must be in `screenNames` or `nonScreenRoutes`, and
  `TestVersusHiddenLegLeaksOnNoSlipOrLegRoute` requests every GET route as an opponent before reveal with `?slip_id=...`
  and `?leg_id=...`.

## Approach

### Before

```mermaid
flowchart TD
  SLATE["pick-slate (#pick-q)"] --> SUGGEST["GET /slips/{id}/pick/suggest<br/>(Players + Games only)"]
  SLATE --> RESULTS["GET /slips/{id}/pick/results?q="]
  DETAIL["pick-detail (#pick-detail-q, mobile)"] --> DETAILGET["GET /slips/{id}/pick/detail?q="]
  OTHER["Week, Live, Slip, Record, Bankroll"] -.->|"no search"| NONE["Navigate away first"]
```

### After

```mermaid
flowchart TD
  HDR["Top header (signed-in only)<br/>44px icon (phone) / bar ⌘K (md+)"]
  DLG["dialog#universal-search-dialog<br/>top-anchored above phone keyboard"]
  HDR -->|"tap, Cmd/Ctrl+K, /"| DLG
  DLG -->|"open + debounced 150ms"| EP["GET /search/results<br/>(cached SQLite + board.Loader only)"]
  EP --> EMPTY["q == '': Upcoming games + search hints"]
  EP --> GAMES["Games -> /slips/{id}/pick?game= or /build?game="]
  EP --> PLAYERS["Players -> /slips/{id}/pick/players/{id} or /players/{id}"]
  EP --> LINES["Lines (price-chance %)"]
  LINES -->|"tap row"| BET["/build/bet?..."]
  LINES -->|"editable slip + eligible"| DIRECT["POST /slips/{id}/legs or Swap<br/>(close dialog + refresh page)"]
  LINES -->|"other screens"| SHEET["GET /bets/add-sheet -> #bet-add-dialog"]
```

### 1. Unified cached search in `internal/board/search.go`

Extend `board.Suggest` (or add `board.Search` wrapping the existing offensive-first player + game ranking) to return
grouped results from cached week data (`Games`, `Rows`, `Roster`, `Aliases`) with zero extra DB or API calls:

- **Empty query (`q == ""`):** Return up to 5 upcoming games (ordered by kickoff, scoped to the active slip when in slip
  context, otherwise the latest week's upcoming games) so opening search immediately offers 1-tap game jumps.
- **Games (up to 4):** Existing `gameMatchesSuggestQuery` matching team abbr, team name, matchup, and venue across
  upcoming games.
- **Players (up to 6):** Existing offensive-first `Suggest` tiers (`QB`/`RB`/`WR`/`TE`/`K` with lines → unloaded props →
  no lines → non-offensive) with `nflverse_player_aliases` matching.
- **Lines (up to 8):** Match primary dual-book rows (`!row.IsAlt`) in `input.Rows` against multi-token queries (e.g.
  `"allen pass"`, `"kelce 65"`, `"buf spread"`, `"chiefs -3"`, `"over 45"`), matching across player name, team
  abbr/name, matchup, market label/short label, side (`over`/`under`), line text, and selection text.
  - Rank exact player+market / team+market matches first, then game lines (`SPREAD`, `TOTAL`, `ML`) and high-usage
    offensive props, breaking ties by kickoff and alphabetical selection.
  - Exclude kicked-off games and preserve `row.Picked` / `row.PickID` when overlaid with the viewer's own legs in slip
    context.
  - Ensure every returned line has its `HitChance` populated via `analyzer.NewFairProbResolver(weekOdds)` (or already
    scored `row.Report.Hit`), never raw implied math outside `internal/analyzer`.

### 2. Search context & unified endpoint (`internal/web/page.go`, `internal/web/search.go`)

Add optional context to `web.Page`:

```go
type SearchContext struct {
    SlipID     int64  // non-zero on /slips/{id}, /slips/{id}/pick, /slips/{id}/pick/players/{id}, /build
    BuildMode  bool   // true on /build so game jumps stay on /build?slip_id=...&game=...
    ReturnPath string // safe relative path for ?return= / ?from= links
    BoostQuery string // active boost query params when on pick/build
}
```

Populate `Page.Search` on slip, pick, build, and player-lines handlers (and leave `SlipID == 0` with
`ReturnPath = r.URL.Path` on all other signed-in pages via `buildPage`). When `#build-slip-select` switches slips on
`/build`, the page reloads with the new `slip_id`, keeping `Page.Search` automatically in sync.

Register **`GET /search/results`** in `internal/web/search.go` (replacing `GET /slips/{id}/pick/suggest` and removing
`internal/web/suggest.go`):

- Query params: `q`, optional `slip_id`, `build` (`1`), `from` (validated by `safeReturnPath`), and optional boost
  params.
- **Zero paid API calls:** reads only `Store.LatestWeek`, `Store.GamesForWeek`, `Store.RosterForTeams`,
  `Store.NFLversePlayerAliasesForESPNIDs`, `Board.LoadWeek`, and—only when `slip_id > 0`—`slips.LoadView` for the
  signed-in viewer (verifying group & slip membership; invalid/foreign `slip_id` falls back gracefully to browse mode
  without leaking slip existence or opponent legs!).
- **Context-aware actions on each result:**
  - **Game row:** link to `/build?slip_id={id}&game={gameID}` (when `build=1` & `slip_id > 0`),
    `/slips/{id}/pick?game={gameID}` (when `slip_id > 0` and game is in the slip's slate), or `/build?game={gameID}`
    otherwise.
  - **Player row:** link to `/slips/{id}/pick/players/{playerID}?return={from}` (when `slip_id > 0` and game is in
    slate), or `/players/{playerID}?return={from}` otherwise.
  - **Line row:**
    - Primary tap area (`<a>`): navigates to `/build/bet?...&from={from}` (full Tier 2 breakdown).
    - Price + chance pill: rendered via `{{template "price-chance" .PriceChance}}` (whole-percent Hit chance beside
      every price).
    - Trailing action button:
      - Already on active slip (`Picked`): quiet `Picked ✓` badge.
      - Editable active slip (`view.Next.Step == slips.StepPick`, game in slip slate, and passes Versus `per_leg` Hit
        chance bounds):
        - Open slots remain: **`+ Add`** button (`hx-post="/slips/{id}/legs"`, `from=search`, `hx-swap="none"`) whose
          handler inserts the leg and replies `200` with
          `Hx-Trigger: {"search-leg-added": true, "tray-updated": true, "slip-updated": true, "board-updated": true}` so
          `app.js` closes `#universal-search-dialog`, shows the standard feedback toast/pulse, and refreshes the
          underlying pick dock, tray, slate, detail, or slip panel cleanly!
        - At slot limit (`AtLimit`): **`Swap`** button (`hx-get="/slips/{id}/pick/swap?..."` targeting `#pick-swap-body`
          when on pick/build, or navigates to `/slips/{id}/pick?game={gameID}` when on the slip hub).
      - Outside an editable slip (or game outside the active slip's slate): **`+ Add`** button
        (`hx-get="/bets/add-sheet?..."`, `hx-target="#bet-add-dialog-body"`, `data-close-search-on-add`) that closes
        `#universal-search-dialog` and opens the global `#bet-add-dialog` slip chooser!
- Add `"GET /search/results"` to `nonScreenRoutes` in `internal/web/engagement_test.go` (HTMX partial) and remove
  `"GET /slips/{id}/pick/suggest"` from `nonScreenRoutes`.

### 3. Top-header trigger (375px-safe) and top-anchored overlay

Files: `web/templates/layout.html`, `web/tailwind/input.css`, and `web/static/app.js`.

```mermaid
flowchart LR
  subgraph Phone["Phone 375px header (355px usable)"]
    P1["Back/Home<br/>44px"] --> P2["Group switcher<br/>flex-1 max-w-36 truncate"]
    P2 --> P3["Search icon<br/>44px (ml-auto)"]
    P3 --> P4["Bankroll<br/>~52px"]
    P4 --> P5["Avatar<br/>44px"]
  end
  subgraph Desktop["Desktop md+ header"]
    D1["Back/Home"] --> D2["Group switcher"] --> D3["WeekLabel"]
    D3 --> D4["Compact search bar<br/>'Search games, players, lines… ⌘K'"]
    D4 --> D5["Bankroll"] --> D6["Avatar"]
  end
```

- **375px header budget:**
  - Hide `.WeekLabel` below `sm` (`hidden sm:inline-block`) since Week, Pick/Build, Pick-Em, and Recap already show the
    week in their page heading—reclaiming ~58px on narrow phones.
  - Replace `<span class="flex-1"></span>` with `ml-auto` on the right cluster and use
    `gap-1.5 px-2.5 sm:gap-2 sm:px-3`.
  - Render `#universal-search-trigger` only inside `{{if .User}}` (omitted on `/s/{token}` and `/login`), placed
    **before** `#header-bankroll-link` so `bankrollIdx < avatarIdx` holds (`TestLayoutHeaderBankrollAndShareCapture`).
  - Mobile: `h-11 w-11` (44×44px) icon button (`aria-label="Search games, players, and lines"`,
    `data-track="open-search"`).
  - Desktop (`md:`): same `<button>` expands cleanly to `md:w-56 md:justify-between md:px-3` showing magnifying glass +
    `"Search…"` + `<kbd>⌘K</kbd>` (swapped to `Ctrl K` on non-Mac via `app.js` if desired, or `/` universally).
- **Top-anchored overlay (`<dialog id="universal-search-dialog" class="leg-sheet leg-sheet--top">`):**
  - Styled in `web/tailwind/input.css`: anchored to the top of the viewport (`margin: 0.5rem auto auto;` on mobile,
    `margin: 4rem auto auto;` on `sm:`, `width: min(36rem, calc(100vw - 1rem))`, `max-height: calc(100dvh - 1rem)`),
    with a sticky search header (`<input id="universal-search-q" type="search" autofocus ...>` + clear/close button) and
    a scrollable `#universal-search-results` region below—so on iOS/Android phones the soft keyboard rises beneath the
    input and results stay visible above it!
  - Opened strictly via `openModalSheet(dialog, trigger)` and closed via `closeModalSheet(dialog)` in
    `web/static/app.js` (preserving `strings.Count(script, ".showModal()") == 1`).
  - On open: immediately triggers one `GET /search/results` fetch (showing upcoming games + hints) if empty; typing
    debounces at `150ms` with `hx-sync="this:replace"`.
  - **Keyboard handling (`web/static/app.js`):**
    - `Cmd+K` / `Ctrl+K` opens `#universal-search-dialog` from anywhere when signed in and no other `<dialog open>` is
      active.
    - `/` opens `#universal-search-dialog` when focus is not inside `input`, `textarea`, `select`, or
      `[contenteditable]` and no `<dialog open>` is active.
    - Inside `#universal-search-dialog`: `ArrowDown` / `ArrowUp` cycle active highlight across `[data-search-option]`
      items; `Enter` activates the highlighted link/button; `Escape` closes via `closeModalSheet` and restores focus to
      the opener.
    - On `search-leg-added` HTMX event: close `#universal-search-dialog` cleanly via `closeModalSheet`.

### 4. Retiring inline pick-board search inputs (`web/templates/partials.html`, `internal/web/pick.go`, `pick_state.go`)

- Remove `<form ...><div data-search-combobox>...#pick-q...#pick-suggestions...</div></form>` from `pick-slate`, keeping
  `#pick-state` (`{{template "pick-state" .State}}`) as a standalone hidden container inside `#pick-body`.
- Remove the mobile `#pick-detail-q` form from `pick-detail`.
- Replace every `hx-include="#pick-state, #pick-q"` across `web/templates/partials.html`,
  `internal/web/featured_shelf.go`, and `internal/web/pick.go` with `hx-include="#pick-state"`.
- Retire `fieldQ` / `q` board filtering in `pickState` (ignoring any legacy `?q=` query parameter on `/slips/{id}/pick`
  or `/build` without error so old bookmarks never trap users in an un-clearable filtered state).
- Remove dead `pick-suggest` / old combobox JS code in `web/static/app.js` and update `engagementTapNames` in
  `internal/web/engagement.go` (`open-search`, `close-search`, `search-add-leg`, removing any retired unused tap names).

## Verification

- **Standard checks:** `go generate ./... && golangci-lint run ./... && go test -race ./...` (verifies
  `TestTemplatesPairEveryPriceWithAChance`, `TestFormatOddsCallSitesAreListed`,
  `TestOnlyTheAnalyzerTurnsPricesIntoChances`, `TestTemplatesMarkEveryButtonAndSavingControl`,
  `TestScreenTableCoversEverySignedInGETRoute`, `TestVersusHiddenLegLeaksOnNoSlipOrLegRoute`,
  `TestWebDoesNotReadRawSlipLegs`, `TestLayoutHeaderBankrollAndShareCapture`, and the single `.showModal()` guard in
  `internal/web/static_test.go`).
- **Search ranking & line matching:** Unit tests in `internal/board/search_test.go` covering empty-query upcoming games,
  offensive-first player ranking with nflverse aliases, multi-token line queries (`"allen pass"`, `"buf spread"`,
  `"over 45"`), kicked-off game exclusion, and Hit chance population.
- **Context-aware handler & Versus privacy:** HTTP tests in `internal/web/search_test.go` verifying:
  - Zero paid API calls on every search request.
  - Empty query returns upcoming games; typed query returns Games, Players, and Lines with `price-chance` `%`.
  - Slip context (`slip_id` editable) renders direct `POST /slips/{id}/legs` (`from=search`) and emits
    `search-leg-added`, `tray-updated`, `slip-updated`, `board-updated`; at-limit renders Swap; already-picked renders
    `Picked ✓`; ineligible Versus Hit chance rows stay disabled/muted.
  - Browse context (no editable slip) renders `GET /bets/add-sheet` triggers and `/build?game=` / `/players/{id}` links.
  - Foreign `slip_id` or unrevealed Versus opponent slip never leaks hidden picks or slip existence.
  - Public `/s/{token}` and `/login` omit `#universal-search-trigger` and `#universal-search-dialog`.
  - `/docs/glossary` (`#docs-glossary-q`) continues working unchanged.
- **Visual & keyboard check (375px phone & desktop):** Verify 375px header fit across themes (including sandbox mode),
  phone soft-keyboard clearance with top-anchored overlay, `Cmd/Ctrl+K` & `/` open, arrow + Enter navigation, Escape
  focus restore, and direct **+ Add** updating the pick dock and slip panel in `SUNDAY_SANDBOX=1`.

## Risks

- **Broken `#pick-q` `hx-include` references on the pick board:** Missing one `hx-include="#pick-state, #pick-q"` site
  leaves stale selectors (HTMX ignores missing IDs, but tests assert exact strings). Mitigated by a full `rg "#pick-q"`
  sweep and updating `pick_test.go`, `pick_state_test.go`, `starter_bases_pick_test.go`, and
  `featured_shelf_mount_test.go`.
- **375px header crowding when combined with `slim-bottom-nav`:** Group switcher + search + bankroll + avatar must fit
  comfortably on 375px. Mitigated by hiding `.WeekLabel` below `sm`, using `ml-auto` instead of
  `<span class="flex-1"></span>`, and bounding group switcher `max-w-36` with `truncate`.
- **Modal `.showModal()` guard violation or focus trap:** Calling `.showModal()` directly fails `static_test.go`, and
  failing to close `#universal-search-dialog` before opening `#bet-add-dialog` would stack two native modals awkwardly.
  Mitigated by using `openModalSheet` / `closeModalSheet` exclusively and closing search before triggering
  `#bet-add-dialog`.

## TODO

### Phase 1: Unified cached search engine and `GET /search/results` endpoint

Complexity: medium (extends `board.Suggest` with multi-token line matching + analyzer Hit chance resolution and
introduces context-aware `GET /search/results` with Versus privacy and zero-API guarantees)

Risk: medium (touches slip membership checks, Versus privacy boundaries, and `price-chance` template guards where AST
and route-walk tests verify invariants)

- [x] Extend `internal/board/search.go` to return empty-query upcoming games plus ranked `Games`, `Players`
      (offensive-first with aliases), and primary `Lines` matching multi-token queries, paired with `analyzer` Hit
      chances, with unit tests in `internal/board/search_test.go`.
- [x] Add `internal/web/search.go` serving `GET /search/results` (cached SQLite + `board.Loader` only, context-aware
      slip vs. browse links, direct `POST /slips/{id}/legs` with `from=search` emitting `search-leg-added` /
      `tray-updated` / `slip-updated` / `board-updated`, or `#bet-add-dialog` fallback) and the
      `universal-search-results` partial in `web/templates/partials.html` (registered in `internal/web/render.go` and
      `nonScreenRoutes`), with handler and Versus privacy tests in `internal/web/search_test.go`.

### Phase 2: Global header search trigger, top-anchored overlay, and keyboard UX

Complexity: medium (coordinates 375px/desktop header layout, `Page.Search` context across full-page handlers,
top-anchored `<dialog>` CSS, and `app.js` shortcut/arrow/focus/close wiring under the single `.showModal()` guard)

Risk: medium (modifies global `layout.html` and `app.js` on every signed-in screen, where server tests verify markup,
bankroll ordering, and modal guards while phone keyboard clearance needs visual verification)

- [x] Add `Search *SearchContext` to `web.Page` (populated by `buildPage` and slip/pick/build/player handlers), add the
      375px-safe `#universal-search-trigger` (hiding `.WeekLabel` below `sm`, `ml-auto` right cluster, icon on phone /
      compact bar with shortcut hint on `md+`) and top-anchored `<dialog id="universal-search-dialog">` in
      `web/templates/layout.html` and `web/tailwind/input.css` (regenerating `web/static/app.css`), register new
      `data-track` names in `internal/web/engagement.go`, and add layout/share-absence tests.
- [x] Wire `web/static/app.js` to open/close `#universal-search-dialog` via `openModalSheet` / `closeModalSheet`,
      support `Cmd/Ctrl+K` and `/` shortcuts, arrow-key + Enter result navigation, `search-leg-added` auto-close, and
      handoff to `#bet-add-dialog` when adding outside a slip, with JS static tests in `internal/web/static_test.go`.

### Phase 3: Remove inline pick-board search bars and retire slip-only suggest route

Complexity: medium (removes `#pick-q`, `#pick-detail-q`, and `GET /slips/{id}/pick/suggest`, updates `hx-include` wiring
across pick templates/handlers, and cleans up retired JS and tests)

Risk: medium (pick-board form state and HTMX swaps rely on `#pick-state` inclusion across many controls and test suites)

- [x] Remove `#pick-q`, `#pick-suggestions`, and `#pick-detail-q` from `web/templates/partials.html` (keeping
      `#pick-state` standalone in `#pick-body`), switch all `hx-include="#pick-state, #pick-q"` sites to
      `hx-include="#pick-state"`, retire `fieldQ` board filtering in `internal/web/pick_state.go` / `pick.go` and delete
      `internal/web/suggest.go` (`GET /slips/{id}/pick/suggest`, removing it from `nonScreenRoutes` and `render.go`),
      clean up dead combobox JS and engagement allowlist entries, update `docs/reference/routes.md` and
      `docs/concepts/slips.md`, and update affected pick/board tests.

## Reviews

- [x] Phase 1 review: opencode@fireworks-ai/accounts/fireworks/models/minimax-m4
- [x] Phase 2 review: opencode@fireworks-ai/accounts/fireworks/models/minimax-m4
- [x] Phase 3 review: opencode@fireworks-ai/accounts/fireworks/models/minimax-m4
