# Design: Unify Build and Pick Board on the game-first view

## Key decisions

- **Approach:** Make the game-first Pick Board (`web/templates/pick.html` and `#pick-body`) the one universal screen for
  both **Build** (`GET /build`) and **Pick my legs** (`GET /slips/{id}/pick`). `GET /build` resolves the viewer's target
  slip (requested `?slip_id=`, active open slip, or lazily created Draft slip via `slips.LoadView` / `slips.LoadViews`)
  and renders the same game-first shell with a compact target-slip switcher in the header. Signal filters (`+EV`,
  `Good Price`, `Stats Edge`) layer into `pickState` and `board.Query` on top of the games list. **Quick Picks**
  (retiring **Starter Bases** everywhere) and **Best fits for this slip** render through one compact, horizontally
  scrollable featured carousel (`featured-shelf`) at the week level and at the top of each focused game. The three-tab
  Slip Builder (`For your slip` | `By game` | `Search all`) and separate `#build-workbench` are retired, while Tier 2
  detail sheets remain mounted.
- **Touches:** `internal/board` (`Query` signal filtering, slate signal badges, Quick Picks naming), `internal/research`
  (signal tagging and featured card builders), `internal/web` (`pickState`, `pick.go`, `research.go`,
  `build_workbench.go`, `build_fits.go`, `build_scripts.go`), `web/templates` (`pick.html`, `partials.html`, removing
  unused `research.html`), `GLOSSARY.md` (replacing `Starter base` with `Quick Pick`), and `docs/concepts/slips.md`,
  `docs/concepts/analyzer.md`, `docs/reference/routes.md`. Must not change: analyzer scoring/`+EV`/lint/grade math,
  Versus privacy (`slips.LoadView`/`LegVisible` guards), Boost goal evaluation, zero-credit cached reads on `/build`, or
  engagement tracking (`screenNames` and `data-track` allowlist).
- **Done when:**
  1. `GET /build` and `GET /slips/{id}/pick` render the same game-first layout (target-slip switcher + `Build` tab
     active on `/build`; back-to-slip chrome on `/slips/{id}/pick`).
  2. No "Starter Bases" or "Load base" copy remains in templates, handlers, or `GLOSSARY.md`; empty slips show swipeable
     **Quick Picks** cards with `+ Add` buttons.
  3. Slips with legs show a compact, collapsible horizontal **Best fits for this slip** carousel (including an inline
     **Finish my slip** card when 2+ slots are open) at the week level and **Best fits in this game** at the top of each
     focused game.
  4. Signal filters (`+EV`, `Good Price`, `Stats Edge`) filter the games list and highlight/filter matching rows inside
     the open game, surviving HTMX swaps and URL reloads.
  5. Every price shows its Hit chance as a `%`, Versus privacy and route-walk tests pass, and `go test -short ./...`
     plus `golangci-lint` are green.

## Context

Today two independent server-rendered workspaces handle leg picking and slip building:

- **Pick Board (`internal/web/pick.go`, `internal/web/pick_state.go`, `web/templates/pick.html`, `#pick-body`):** Owns a
  single URL/form state struct (`pickState`), a `22rem + 1fr` desktop split (`#pick-slate` + `#pick-detail`), sticky
  `#pick-dock` + `#pick-tray-sheet`, live `board-updated` SSE refreshes, Boost goal bar, and dual-book `board` rows.
  When no game is open on desktop, the right pane renders an empty dashed placeholder
  (`"Pick a game to see its lines and props."`).
- **Build / Slip Builder (`internal/web/research.go`, `build_workbench.go`, `build_fits.go`, `build_scripts.go`,
  `web/templates/research.html`):** Owns a separate `#build-workbench` dock/rail and a 3-tab HTMX switcher
  (`BuildViewFits`, `BuildViewScripts`, `BuildViewExplore`) over `research.BuildBestFits` and
  `research.ClassifyGameScripts`. It also mounts Tier 2 detail routes (`/build/bet`, `/build/bet/preview`,
  `/build/legs/{id}/preview`, `/build/games/{id}`, `/build/players/{espnID}`, `/bets/add-sheet`).

### Current invariants that must hold

- **Versus privacy:** Every slip read goes through `slips.LoadView` / `slips.LoadViews`; `versus_route_walk_test.go`
  proves no route leaks opponent legs before kickoff.
- **Zero-credit Build reads:** `GET /build` reads cached SQLite odds/stats only; paid odds syncs stay gated to
  pick-board open-slip freshness (`SyncPickLines` / `SyncPickGame`) and explicit "Load props" / "Refresh odds".
- **Single-source pick state:** `pickState` (`internal/web/pick_state.go`) is the sole owner that parses query/form
  params, builds HTMX URLs, and emits `#pick-state` hidden inputs.
- **Engagement & HTML budgets:** Every signed-in full-page GET stays in `screenNames`, every button/saving control
  carries a `data-track` allowlist name, and phone HTML payloads stay under 150 KB.
- **Hit chance everywhere:** Every price renders via `price-chance` (whole percent beside price).

## Approach

### Before

```mermaid
flowchart LR
  PICK["GET /slips/{id}/pick"] --> P_SHELL["pick.html + #pick-body<br/>(slate + detail + #pick-dock)"]
  P_SHELL --> P_BASE["#pick-slate-bases<br/>(Starter Bases grid)"]
  P_SHELL --> P_EMPTY["Desktop right pane:<br/>empty placeholder"]
  BUILD["GET /build"] --> R_SHELL["research.html + #build-workbench"]
  R_SHELL --> R_TABS["3-tab switcher<br/>(fits / scripts / explore)"]
  R_TABS --> R_FITS["Finish box + vertical card wall"]
  R_TABS --> R_SCRIPTS["Game scripts list"]
  R_TABS --> R_EXPLORE["Flat explorer list"]
  R_SHELL --> TIER2["Tier 2 sheets<br/>(/build/bet, /build/games, /build/players)"]
```

### After

```mermaid
flowchart LR
  PICK["GET /slips/{id}/pick"] --> SHELL["Unified pick.html + #pick-body<br/>(#pick-slate + #pick-detail + #pick-dock)"]
  BUILD["GET /build"] -->|"resolveBuildTarget + switcher"| SHELL
  SHELL --> WEEK_SH["Week Featured Shelf<br/>(Quick Picks or Finish + Best Fits carousel)"]
  SHELL --> FILTERS["pickState: q + win + sig<br/>(+EV, Good Price, Stats Edge)"]
  FILTERS --> SLATE["#pick-slate<br/>(Games list + signal counts)"]
  SLATE -->|"select game"| DETAIL["#pick-detail<br/>(Focused Game)"]
  DETAIL --> GAME_SH["Game Featured Shelf<br/>(Best fits in this game + optional SGP stack)"]
  DETAIL --> ROWS["Lines & Props<br/>(filtered by sig, cat, group, sort)"]
  WEEK_SH -->|"+ Add / Why?"| SHELL
  GAME_SH -->|"+ Add / Why?"| SHELL
  ROWS -->|"+ Add / Research"| TIER2["Tier 2 sheets<br/>(/build/bet, /build/games, /build/players)"]
```

### 1. Unified entry point and target-slip resolution

- `GET /build` resolves the viewer's target slip using the existing privacy-safe logic from `build_workbench.go`
  (`requestedSlipID` from `?slip_id=`, active open slip in the group/week, or lazy Draft slip via
  `FindOrCreateDraftSlip` when needed or `?draft=1`).
- Once the target `slips.View` is resolved, `GET /build` renders `pick.html` with:
  - `Page.Tab = TabResearch` (keeping the **Build** bottom-nav tab active) and `Page.Back = ""` (no back arrow when
    entered from the bottom tab).
  - `PickPage.SlipOptions []BuildSlipOption` populated so the header renders a compact target-slip switcher (`<select>`
    or dropdown pill) linking to `/build?slip_id={id}` (plus `+ New draft` via `/build?draft=1`).
  - `PickPage.BasePath` (or `FromBuild bool`) telling `pickState` URL helpers whether full-page pushes target `/build`
    (with `slip_id`) or `/slips/{id}/pick`, while HTMX partials (`/slips/{id}/pick/results`, `/detail`, `/slate`,
    `/dock`, `/tray`) continue to work identically against the bound `SlipID`.
- `GET /slips/{id}/pick` keeps its focused back-to-slip header (`Page.Back = "/slips/{id}"`, no bottom bar, no slip
  switcher) and renders the exact same `#pick-body`, `#pick-dock`, and `#pick-tray-sheet`.
- When a signed-in user visits `/build` with no week games loaded yet, the unified empty state renders cleanly without
  spending paid odds credits.

### 2. Signal filtering layered onto `board.Query` and `pickState`

- Add `SignalFilter` to `internal/board` (`SignalNone`, `SignalEV`, `SignalGoodPrice`, `SignalStats`) and field
  `Signal SignalFilter` to `board.Query`.
- Add `fieldSignal` (`param: "sig"`) to `pickFields` in `internal/web/pick_state.go` so every HTMX swap, search submit,
  window chip, game link, and `#pick-state` hidden block preserves the active signal filter automatically.
- Tag each primary `board.Row` during scoring with lightweight booleans (`HasEV`, `HasStatsEdge`) computed from cached
  SQLite data (`analyzer.ComputeEV` on `FairRef` for strict `+EV >= 0.5%`; cached L5/EPA/vacated-usage signal check for
  `Stats Edge`, reusing `internal/research`'s existing deterministic signal helpers with zero extra DB queries when
  absent). `Good Price` uses the existing `row.Report.Value.Tag == analyzer.ValueGood`.
- In `board.BuildSlate`:
  - Compute per-game signal counts (`EVCount`, `GoodPriceCount`, `StatsCount`) and slate-wide chip counts before
    filtering by `q.Signal`.
  - When `q.Signal != SignalNone`, keep only games that have at least one matching unpicked row, and pass the active
    signal filter into `PickDetail` so opening a game filters its visible rows to matching legs (with a one-tap
    `"Show all lines"` chip to clear `sig` inside the game).

### 3. Shared FanDuel-style Featured Shelf (`featured-shelf`)

Replace the separate `starter-bases-shelf`, `research-best-fits`, and legacy game highlight grids with one compact
horizontal carousel component (`FeaturedShelfView` + `{{define "featured-shelf"}}`):

```mermaid
flowchart TD
  INPUT["Target Slip + Cached Rows + Signals"] --> CHECK{"Viewer legs == 0<br/>and open slots >= 2?"}
  CHECK -->|"Yes (Week)"| QP["Quick Picks<br/>(board.BuildStarterBases -> up to 4 cards)"]
  CHECK -->|"No (Week)"| BF["Best Fits for This Slip<br/>(optional Finish card + top cross-game fits)"]
  INPUT --> GAME_CHK{"Focused Game?"}
  GAME_CHK -->|"Yes"| GF["Best Fits in This Game<br/>(top 2-4 conflict-free legs + <=1 SGP stack w/ tax note)"]
  QP --> CAROUSEL["featured-shelf partial<br/>(horizontal snap-x cards, Hide toggle, + Add, Why?)"]
  BF --> CAROUSEL
  GF --> CAROUSEL
```

- **Layout & ergonomics:**
  - Compact header (`QUICK PICKS THIS WEEK`, `BEST FITS FOR THIS SLIP`, or `BEST FITS IN THIS GAME`) with a lightweight
    `Hide` / `Show` `<details open>` (or persisted `sessionStorage` toggle via `app.js`) so users can collapse it out of
    the way in one tap.
  - Horizontal `flex gap-2.5 overflow-x-auto snap-x` strip of fixed-width compact cards (`w-64 sm:w-72 shrink-0`),
    keeping vertical height minimal on phones.
  - **Phone (`< lg`):** Week shelf renders at the top of `#pick-slate` above search; Game shelf renders at the top of
    `#pick-detail` above category chips.
  - **Desktop (`lg:`):** Week shelf renders inside the right-hand pane of `#pick-body` when `.Detail == nil` (replacing
    the dashed `"Pick a game..."` placeholder, with a compact prompt below it); once a game is clicked on the left rail,
    the right pane swaps to `#pick-detail` with the Game shelf at the top.
- **Card types:**
  - **Quick Pick card (empty slip, 2+ open slots):** Style badge (`Clean Lines`, `Price Shopper`, `All-Day Sweat`,
    `Honest Longshot`, or `Game-Script Stack`), 1-line tagline, `Parlay grade` + combined `price-chance` (`24% +290`),
    compact leg list with per-leg `%`, optional SGP-tax note, and one **+ Add** button posting to
    `POST /slips/{id}/legs/batch` with `from=board` (swapping `#pick-body` and firing `tray-updated` / `slip-updated`).
  - **Finish my slip card (first card in Week Best Fits when slip has legs and 2+ open slots):** Compact inline
    `Safe | Bal | Long` toggle (HTMX-swapping just the shelf), suggested missing legs with `price-chance`, combined
    `Parlay grade` + odds + `%`, and one **+ Add** button.
  - **Single-leg Best Fit card:** Top signal tag (`+EV`, `Low vig`, `Good Price`, or `Stats edge`), selection + matchup
    - kickoff window, `price-chance` (`52% -120`), 1-line plain-English fit reason (`Different game · Early Sun`), one
      **+ Add** button (posting `POST /slips/{id}/legs` with `from=board`), and a `Why?` link opening
      `/build/bet/preview` or `/build/bet`.
  - **Same-game stack card (at most 1 in Game shelf when a Green-lint stack exists):** Clearly tagged `Same-game stack`
    with the honest SGP-tax note (`Books trim correlated same-game payouts`), combined odds + `%`, and **+ Add**.
- **Glossary & naming:** Replace `Starter base` with `Quick Pick` in `GLOSSARY.md` (with
  `_Avoid:_ starter base, auto parlay, preset ticket, template slip`) and update all UI copy (`"Quick Picks"`,
  `"+ Add"`). Existing Go symbols like `board.BuildStarterBases` can keep their internal names or alias cleanly to avoid
  unnecessary churn across tests, while all user-facing copy and docs use **Quick Picks**.

### 4. Retiring redundant Build views

- Remove the 3-tab switcher (`For your slip` | `By game` | `Search all`), `GET /build/view`, `GET /build/workbench`,
  `web/templates/research.html`, and the `research-explore`, `research-best-fits`, `research-game-scripts`, and
  `build-workbench` template blocks once `GET /build` serves the unified `pick` shell.
- Keep all Tier 2 routes (`/build/bet`, `/build/bet/preview`, `/build/legs/{id}/preview`, `/build/games/{id}`,
  `POST /build/games/{id}/props`, `/build/players/{espnID}`, `POST /build/matches`, `/bets/add-sheet`) and keep `/build`
  registered in `screenNames` (`"Build"`) and `client_timing.go`.

## Verification

- Run `go generate ./... && go test -short ./... && golangci-lint run ./...` plus `good-vibes docs lint`.
- **Unified entry & slip switching:** Verify `GET /build` resolves an open club slip or lazy Draft slip, renders the
  game-first `#pick-body` with the target-slip switcher and `TabResearch` active, switches slips via `?slip_id=`, starts
  a draft via `?draft=1`, and matches `GET /slips/{id}/pick` markup for `#pick-slate`, `#pick-detail`, and `#pick-dock`.
- **Quick Picks & Best Fits carousels:** Verify empty slips (2+ open slots) render **Quick Picks** with `+ Add` (zero
  occurrences of `"Starter Base"` or `"Load base"`), slips with legs render **Best fits for this slip** + compact
  **Finish my slip** card (with `Safe`/`Balanced`/`Longshot` swap), focused games render **Best fits in this game** with
  SGP-tax disclosure when a stack qualifies, and `+ Add` updates `#pick-body` and `#pick-dock` via HTMX.
- **Signal filtering:** Verify `?sig=ev`, `?sig=good_price`, and `?sig=stats` filter `#pick-slate` games and
  `#pick-detail` rows, preserve state across search/window/game HTMX swaps, and gracefully show empty states when no
  lines match.
- **Invariants:** Verify `versus_route_walk_test.go`, `TestTemplatesMarkEveryButtonAndSavingControl`,
  `TestScreenNamesCoverEverySignedInPage`, `price-chance` enforcement tests, and the 150 KB HTML payload budget on
  `/build` and `/slips/{id}/pick`.
- **Visual check (phone 375 px & desktop 1280 px):** Manually verify horizontal carousel scroll/snap, `Hide` toggle,
  desktop split-pane empty-detail Week shelf -> focused Game shelf transition, and sticky bottom dock clearance in the
  local Sunday sandbox.

## Risks

- **HTML payload bloat on `/build` and `/slips/{id}/pick`:** Rendering full featured cards alongside a 16-game slate
  could push HTML near the 150 KB budget. *Mitigation:* Cap Week carousel at 4 Quick Picks or 1 Finish card + 6 Best
  Fits (and Game carousel at 4 cards), keep proof sheets lazy-loaded via `/build/bet/preview`, and assert payload size
  in tests.
- **URL push / back-button drift between `/build` and `/slips/{id}/pick`:** If HTMX `Hx-Push-Url` pushes
  `/slips/{id}/pick` while the user is on `/build`, the bottom nav and slip switcher disappear on reload. *Mitigation:*
  Thread a `buildMode` / base-URL flag through `pickState` URL helpers and test `Hx-Push-Url` on both entry paths.
- **Accidentally spending paid odds credits on `/build`:** Reusing `pickBoard` handlers must not trigger `KickPickLines`
  or `KickPickGame` on passive `/build` visits unless the viewer explicitly opens a game or taps Refresh/Load props,
  preserving free-tier credit guardrails. *Mitigation:* Gate automatic pick-time syncs explicitly and assert zero
  provider calls on `GET /build` in tests.
- **Unused `data-track` or orphaned route tests:** Retiring `research-explore` / `build-workbench` templates will break
  allowlist or legacy `research_test.go` assertions if left half-cleaned. *Mitigation:* Update `data-track` allowlist
  and replace obsolete 3-tab tests with unified Build/Pick tests in the same phase.

## TODO

### Phase 1: Rename Starter Bases to Quick Picks and unify `+ Add` copy

Complexity: low (local copy and glossary rename across existing templates, handlers, and docs with clear patterns and no
new state transitions)

Risk: low (small blast radius with strong automated test and docs-lint coverage)

- [x] Replace "Starter Bases" / "Load base" / "Start draft with base" copy with **Quick Picks** and **+ Add** across
      `web/templates/partials.html`, `internal/web` handlers, and tests (`starter_bases_*_test.go`), keeping all batch
      add endpoints and behavior green.
- [x] Update `GLOSSARY.md` (amending `glossary` to replace `Starter base` with `Quick Pick` and adding `starter base` to
      `_Avoid:_`), and update `docs/concepts/slips.md` and `docs/concepts/analyzer.md` to use **Quick Picks**.

### Phase 2: Add signal filters (`+EV`, `Good Price`, `Stats Edge`) to `board.Query` and `pickState`

Complexity: medium (coordinates cached signal tagging across `internal/board`, `internal/research`, `pickState`, slate
filtering, and game detail filtering)

Risk: medium (extends `pickState` URL/hidden-field serialization and pick-board filtering; covered by Go unit and
handler tests, with edge cases across combined filters)

- [x] Add `SignalFilter` (`ev`, `good_price`, `stats`) to `internal/board` (`Query`, `Row` signal flags, `BuildSlate`
      per-game counts and filtering) and `fieldSignal` (`sig` param) to `internal/web/pick_state.go`, with unit tests
      for slate counts, detail filtering, and `pickState` round-trips.
- [x] Render compact signal filter chips (`+EV`, `Good Price`, `Stats Edge` with counts) in `pick-slate` and a clearable
      active-signal chip in `pick-detail`, ensuring zero extra API calls and preserving `sig` across HTMX swaps; add
      handler tests in `internal/web/pick_test.go`.

### Phase 3: Build the FanDuel-style horizontal Featured Shelf for Week and Game views

Complexity: medium (unifies Quick Picks, inline Finish-my-slip card, week Best Fits, and per-game Best Fits + SGP-tax
stack into one shared carousel component with responsive phone/desktop placement)

Risk: medium (reshapes the top of slate and game detail views with horizontal carousel and collapse ergonomics that
require phone/desktop visual checks alongside Go handler tests)

- [x] Implement `FeaturedShelfView` and the compact horizontal `featured-shelf` partial (`overflow-x-auto snap-x`,
      collapsible toggle, Hit chance `%` beside every price, `Why?` link to `/build/bet/preview`, and `+ Add` forms):
      Week shelf renders **Quick Picks** on empty slips (2+ open slots) or an inline **Finish my slip** card
      (`Safe`/`Balanced`/`Longshot` swap) + top cross-game **Best fits** once legs exist; Game shelf renders
      **Best fits in this game** (top conflict-free legs + at most one SGP-tax-labeled stack). Add builder and handler
      tests.
- [x] Mount the Week shelf at the top of `#pick-slate` on phones and inside `#pick-body`'s desktop right pane when no
      game is selected, and mount the Game shelf at the top of `#pick-detail` (replacing the old grid/vertical highlight
      strips). Verify HTMX OOB dock/tray updates, `data-track` allowlist, and <150 KB HTML size.

### Phase 4: Unify `GET /build` onto the game-first Pick Board shell and retire the 3-tab Slip Builder

Complexity: medium (routes `/build` through the unified `pick` shell with target-slip resolution, header switcher,
`Hx-Push-Url` base-path handling, and safe cleanup of retired 3-tab views while preserving Tier 2 sheets and Versus
privacy)

Risk: medium (changes the primary Build tab entry point and route surface; handler, Versus route-walk, and engagement
tests verify contracts, while end-to-end navigation needs sandbox verification)

- [x] Route `GET /build` through the unified `pick.html` / `#pick-body` shell with `TabResearch` active, resolving the
      target slip via `slips.LoadView` / `slips.LoadViews` (requested `?slip_id=`, open club slip, or lazy Draft slip
      with `?draft=1`), adding a compact target-slip switcher in the header, preserving `/build` in `Hx-Push-Url` and
      zero-credit cached reads, and adding end-to-end handler tests (including Versus privacy and Boost goals).
- [x] Retire the 3-tab Slip Builder (`For your slip` | `By game` | `Search all`), `GET /build/view`,
      `GET /build/workbench`, `web/templates/research.html`, and dead template/handler code while keeping all Tier 2
      research routes (`/build/bet`, `/build/bet/preview`, `/build/legs/{id}/preview`, `/build/games/{id}`,
      `/build/players/{espnID}`, `/bets/add-sheet`) working; prune obsolete `data-track` entries and update
      `docs/concepts/slips.md`, `docs/concepts/analyzer.md`, and `docs/reference/routes.md`.

## Reviews

- [x] Phase 2 review: opencode@fireworks-ai/accounts/fireworks/models/minimax-m4
- [x] Phase 3 review: opencode@fireworks-ai/accounts/fireworks/models/minimax-m4
- [x] Phase 4 review: opencode@fireworks-ai/accounts/fireworks/models/minimax-m4
- [x] Final review: opencode@fireworks-ai/accounts/fireworks/models/minimax-m4
