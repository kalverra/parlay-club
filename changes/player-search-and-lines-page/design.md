# Design: Offensive player autofill search and player lines page

## Context

Search today lives in two independent web surfaces that both read cached SQLite week data through `internal/board`:

```mermaid
flowchart TD
  SQLITE[("SQLite<br/>games, odds, roster_players,<br/>nflverse_player_aliases, injuries")]
  BOARD["internal/board<br/>BuildDualBook, Slates, Detail, Explore"]
  PICK["internal/web/pick.go<br/>GET /slips/{id}/pick + /results"]
  RES["internal/web/research.go<br/>GET /research + /explore"]
  SLIP["internal/web/slips.go<br/>POST/PUT/DELETE legs (from=board)"]

  SQLITE --> PICK
  SQLITE --> RES
  PICK --> BOARD
  RES --> BOARD
  PICK --> SLIP
```

Key seams and invariants this change must preserve:

- **`internal/board` is pure and read-only.** `BuildDualBook` filters to upcoming (non-kicked-off) games and dual-book
  selections (quoted by both DraftKings and FanDuel, using the viewer's home book without median averaging) and drops
  `OTHER` markets. Scoring attaches `Hit chance` and `Price tag` via `board.ScoreRows` / `analyzer.GradeLeg`.
- **Canonical player identity and aliases.** `roster_players` holds ESPN `athlete_id`, `full_name`, `team`, `position`,
  and `headshot_url`. `Store.NFLversePlayerAliasesForESPNIDs` (in `internal/db/nflverse.go`) returns normalized
  alternate names (`nflverse_player_aliases`) keyed by ESPN ID.
- **Pick-board mutation reuse.** `pick-line-group` in `web/templates/partials.html` submits `from=board` to
  `POST /slips/{id}/legs`, `PUT /legs/{id}`, and `DELETE /legs/{id}`, swapping `closest .pick-line-group` and firing
  `Hx-Trigger: tray-updated` (plus `board-updated` on cross-line swaps). In non-slip contexts, `GET /bets/add-sheet`
  opens `#bet-add-dialog-body` to add a selection to any eligible `OPEN` slip.
- **Zero paid API calls on browsing or typing.** Free-tier credit floors forbid calling Odds API or Parlay API on
  keystrokes. Only an explicit user tap on a game's **Load props** action calls `Refresher.SyncGameProps`, guarded by
  HTMX CSRF and `sync_state` staleness windows.
- **Single-instance SQLite + HTMX shell.** No frontend build step for JS; `web/static/app.js` holds small vanilla JS
  helpers and `web/templates/partials.html` holds HTMX fragments registered in `internal/web/render.go`.

## Approach

### 1. Pure search ranking and player-lines assembly (`internal/board`)

Add two pure modules in `internal/board` so ranking and player-page grouping stay deterministic and unit-testable:

- **`internal/board/search.go`** — `Suggest(input SuggestInput) SuggestResult`
  - Inputs: `Query`, scoped `Games`, dual-book `Rows`, `Roster`, `Aliases map[string][]string` (ESPN ID to normalized
    alias names), `Now`, `MaxPlayers` (default `8`), and `MaxGames` (default `3`).
  - Scope filter: only consider upcoming games (`!game.Kickoff.Before(now)` and `Status != "FINAL"`). A roster player is
    eligible only if their team plays in one of those upcoming games.
  - Matching: normalize `Query` via existing `board.normalize`. Match players only against their canonical name and
    `Aliases` (never team name, so searching a team surfaces the game rather than the whole roster). Match games against
    team abbreviations, team names, matchup text, and venue.
  - Offensive-player-first ranking tiers:
    1. Offensive skill player (`QB`, `RB`, `WR`, `TE`, `K`) with `LineCount > 0` (distinct paired line groups on the
       board).
    2. Offensive skill player whose upcoming game has no props loaded yet (`!GameHasProps`).
    3. Offensive skill player whose game has props loaded but `LineCount == 0`.
    4. Non-offensive roster player (only when `LineCount > 0`, or after offensive players).
  - Tie-breakers within each tier: match quality (`full-prefix` > `word-prefix` > `alias-prefix` > `substring`), then
    higher `LineCount`, then position priority (`QB`, `RB`, `WR`, `TE`, `K`), then alphabetical `Name`.
  - Returns `PlayerSuggestion` (ESPN `PlayerID`, `Name`, `Position`, `Team`, `TeamLogo`, `HeadshotURL`, `Initials`,
    `GameID`, `Matchup`, `Kickoff`, `LineCount`, `GameHasProps`) and `GameSuggestion` (`GameID`, `Matchup`, logos,
    `Kickoff`, `PropCount`).

- **`internal/board/player.go`** — `BuildPlayerLines(input PlayerLinesInput) PlayerLinesView`
  - Given one canonical `PlayerID`, the scoped `Games`, dual-book `Rows`, `Roster`, and `Now`, locates the player's
    roster record and upcoming game.
  - Groups that player's rows into paired `LineGroup` slices per non-empty offensive market category (`Passing`,
    `Rushing`, `Receiving`, `TDs`, `Kicking`), preserving existing pair-hoisting and `ScoreRows` attachment.
  - Flags explicit state booleans (`NotFound`, `GameStarted`, `GameUnloaded`, `NoProps`) so handlers render clear empty
    or load-props states without ad-hoc template checks.

### 2. Dedicated player lines page (`internal/web/player.go` + `web/templates/player.html`)

Mount two entry routes that share one assembler and one page template (`web/templates/player.html` +
`#player-lines-body` partial in `web/templates/partials.html`):

```mermaid
flowchart LR
  PICK_SUG["Pick board autofill<br/>GET /slips/{id}/pick/suggest"] -->|"tap player"| SLIP_PLAYER["GET /slips/{id}/pick/players/{playerID}"]
  RES_SUG["Research autofill<br/>GET /research/suggest"] -->|"tap player"| RES_PLAYER["GET /players/{playerID}"]

  SLIP_PLAYER --> BUILD["Shared player lines assembler<br/>(SQLite read-only + board.BuildPlayerLines)"]
  RES_PLAYER --> BUILD

  BUILD --> BODY["#player-lines-body<br/>hero + market groups + previews"]
  BODY -->|"slip context"| DOCK["pick-line-group (from=board)<br/>+ pick-dock, tray, swap dialogs"]
  BODY -->|"research context"| ADD["paired line cards<br/>+ GET /bets/add-sheet dialog"]
  BODY -->|"GameUnloaded"| LOAD["POST /players/{playerID}/props<br/>SyncGameProps -> swap #player-lines-body"]
```

Route contract:

- `GET /slips/{id}/pick/players/{playerID}` — Slip-scoped full page (no bottom bar, `Page.Wide`). Verifies group
  membership and slip existence (404 otherwise), scopes games via `slips.FilterGamesForSlip`, reads SQLite only (zero
  paid API calls), and renders `player.html` with `pick-dock`, `#pick-swap`, `#pick-tray-sheet`, and `LiveURL` SSE
  stream (for `OPEN`/`LOCKED` slips). Each line group reuses `pick-line-group` (`from=board`), so one-tap pick, remove,
  swap, `Price tag` popovers, `Hit chance` pills, and lazy `Research ▾` disclosures (`GET /research/bet/preview`) work
  without new leg-mutation branches.
- `GET /slips/{id}/pick/players/{playerID}/body` — Returns `#player-lines-body` partial; triggered by
  `board-updated from:body` so SSE refreshes or cross-line swaps update the player's lines in place.
- `GET /players/{playerID}` — Standalone/Research full page (standard nav shell with Research active). Scopes to the
  current week's games, reads SQLite only, and renders each paired line group with `Price tag` popovers, `Hit chance`
  pills, lazy `Research ▾` disclosures, and Over/Under `+ Add` triggers targeting `GET /bets/add-sheet`. Accepts a
  validated `return` query parameter (via `safeReturnPath`) for the back link, defaulting to `/research`.
- `POST /players/{playerID}/props` — HTMX-only (CSRF-guarded) on-demand prop load. Accepts optional `slip_id`; verifies
  group/slip scope when `slip_id` is set, looks up the player's upcoming game, calls `Refresher.SyncGameProps`, and
  returns the refreshed `#player-lines-body` partial. When `Refresh` is nil or the game has kicked off, returns the
  current partial without erroring.

### 3. Live autofill dropdown (`internal/web/suggest.go` + `web/static/app.js`)

```mermaid
sequenceDiagram
  actor User
  participant Input as Search input (#pick-q / #research-q)
  participant List as Dropdown (#pick-suggestions / #research-suggestions)
  participant Server as GET .../suggest
  participant Store as SQLite (read-only)

  User->>Input: Type "mah"
  Input->>Server: HTMX GET (150ms debounce)
  Server->>Store: GamesForWeek + OddsForWeek + RosterForTeams + Aliases
  Store-->>Server: Cached rows
  Server-->>List: HTML partial (offensive players first, then games)
  User->>List: Tap "Patrick Mahomes (QB · KC)"
  List-->>User: Navigate to /slips/{id}/pick/players/{id} or /players/{id}
```

- **Endpoints:**
  - `GET /slips/{id}/pick/suggest?q=...` — Enforces group/slip scope, filters games via `slips.FilterGamesForSlip`, runs
    `board.Suggest`, and renders `search-suggestions` partial with player links to `/slips/{id}/pick/players/{playerID}`
    and game links to `/slips/{id}/pick?game={gameID}`.
  - `GET /research/suggest?q=...` — Reads the current week's cached games/odds/rosters/aliases, runs `board.Suggest`,
    and renders `search-suggestions` partial with player links to `/players/{playerID}` and game links to
    `/research?game_id={gameID}`.
  - Empty `q` returns an empty 200 fragment so clearing the input collapses the dropdown immediately.
- **HTMX preservation:** Give `#pick-suggestions` and `#research-suggestions` `hx-preserve` inside the search wrapper so
  the existing debounced `#pick-body` / `#research-explore` swaps do not wipe out the open autofill menu while someone
  is typing.
- **Minimal JS enhancement (`web/static/app.js`):** Add a single `[data-search-combobox]` controller that:
  - Manages `aria-expanded` and `aria-activedescendant` as suggestions swap in.
  - Supports `ArrowDown`, `ArrowUp`, `Enter` (follows the highlighted `<a>`), and `Escape` (closes dropdown).
  - Closes on outside pointer click or form submit (plain Enter without a highlighted suggestion still filters the game
    slate or Research explorer as before).
  - Uses plain `<a href="...">` rows with `min-h-12` tap targets so iOS/Android taps never race with `blur`.

### Trade-offs considered

- **Server-rendered HTMX partial vs. client-side JSON index:** Sending a full week's roster + aliases + prop counts to
  every browser page load bloats mobile HTML and duplicates normalization/alias logic in JS. A read-only SQLite query in
  Go takes a few milliseconds over WAL readers and reuses `board.normalize` directly.
- **Dedicated `/players/{playerID}` + `/slips/{id}/pick/players/{playerID}` vs. `?player=` query on pick detail:** Two
  explicit routes avoid overloading `pick-detail` with a second layout mode, keep slip-scoped auth checks clean, and
  give Research and bookmarks a stable URL.

## Verification

- Standard verification: `go generate ./...`, `golangci-lint run ./...`, `go test ./...`, and
  `go test -short -race ./...`.
- **Ranking & alias behavior:** Unit tests in `internal/board` verify offensive players with lines rank above offensive
  players on unloaded games, which rank above zero-line players and defensive players; `nflverse_player_aliases` (e.g.,
  `"Chigoziem"` matching `"Chig Okonkwo"`) resolves to the canonical player; team queries surface games rather than
  flooding with roster players; kicked-off games and out-of-scope games are excluded.
- **Player lines page (both contexts):** HTTP handler tests verify `GET /slips/{id}/pick/players/{playerID}` renders
  grouped paired lines, `pick-dock`, and `from=board` pick actions, enforces group/slip scope (404 for another group's
  slip or out-of-scope game), and makes zero `Refresher` calls on `GET`. Verify `GET /players/{playerID}` renders
  grouped lines with `/bets/add-sheet` triggers and safe `return` links. Verify `POST /players/{playerID}/props` calls
  `SyncGameProps` once and returns updated `#player-lines-body`, and rejects non-HTMX posts via CSRF.
- **Autofill endpoints & phone layout:** Handler tests verify `GET /slips/{id}/pick/suggest` and `GET /research/suggest`
  return ranked player links pointing to the right destination per context, return empty markup on blank `q`, and make
  zero paid API calls. Layout/template tests verify `min-h-12` tap targets, `role="combobox"`/`role="listbox"` markup,
  and `hx-preserve` attributes on both search wrappers.

## Risks

- **HTMX swap clobbering the open dropdown:** If `#pick-body` or `#research-explore` swaps while suggestions are visible
  and `hx-preserve` is misconfigured, the dropdown could flicker or vanish mid-type. Mitigation: keep `id` +
  `hx-preserve` on the suggestion container and assert both in template tests, plus test typing in local dev/sandbox.
- **Mobile tap vs. focus/blur race:** Closing the dropdown on input `blur` before a link tap registers would break
  navigation on iOS Safari. Mitigation: never close on `blur`; close only on outside `pointerdown`/`click`, `Escape`, or
  form submit.
- **Unloaded props confusion:** Early in the week before pre-fill runs, a player's game may have zero props stored.
  Mitigation: rank offensive players on unloaded games in Tier 2 with a `"Load props"` hint in the suggestion row, and
  surface the one-tap **Load props** button on the player lines page.

## TODO

### Phase 1: Offensive-player search ranking and player-lines builder

Complexity: medium (coordinates roster, alias, dual-book row grouping, and multi-tier ranking invariants in
`internal/board`)

Risk: low (pure domain code with no I/O; compiler and deterministic unit tests catch ranking or grouping mistakes)

- [ ] Add `internal/board/search.go` with `Suggest`, `SuggestInput`, `SuggestResult`, `PlayerSuggestion`, and
      `GameSuggestion` implementing offensive-player-first ranking (`QB`, `RB`, `WR`, `TE`, `K` with active lines first,
      then unloaded-game offensive players, then remaining matches, plus secondary game suggestions), canonical +
      nflverse alias matching, and upcoming-game scoping, with unit tests in `internal/board/search_test.go`.
- [ ] Add `internal/board/player.go` with `BuildPlayerLines`, `PlayerLinesInput`, and `PlayerLinesView` grouping a
      canonical player's upcoming dual-book prop rows into paired `LineGroup` sections by market category and surfacing
      `NotFound`, `GameStarted`, `GameUnloaded`, and `NoProps` states, with unit tests in
      `internal/board/player_test.go`.

### Phase 2: Dedicated player lines page

Complexity: medium (shares one player-lines assembler and template across slip-scoped pick context with dock/swap/SSE
and standalone Research context with add-sheet and on-demand prop loading)

Risk: medium (touches slip scoping, leg-pick reuse via `pick-line-group`, and CSRF-guarded `SyncGameProps`; handler
tests verify contracts while visual layout needs phone-width check)

- [ ] Add `internal/web/player.go`, `web/templates/player.html`, and `#player-lines-body` / standalone paired-line
      partials in `web/templates/partials.html` (registered in `internal/web/render.go`), mounting
      `GET /players/{playerID}`, `GET /slips/{id}/pick/players/{playerID}`,
      `GET /slips/{id}/pick/players/{playerID}/body`, and `POST /players/{playerID}/props`, with full handler and
      template tests in `internal/web/player_test.go`.
- [ ] Update `docs/reference/routes.md` to document the new player lines routes and on-demand prop-load endpoint.

### Phase 3: Live autofill dropdown on Pick board and Research

Complexity: medium (integrates read-only SQLite suggestion endpoints with existing HTMX search forms, `hx-preserve`, and
keyboard/touch combobox state across two screens)

Risk: medium (modifies the primary Pick board and Research search inputs and adds client-side combobox JS where mobile
tap/focus edge cases are only partially covered by Go tests)

- [ ] Add `internal/web/suggest.go` mounting `GET /slips/{id}/pick/suggest` and `GET /research/suggest` (reading cached
      games, odds, rosters, and `NFLversePlayerAliasesForESPNIDs` with zero paid API calls) plus the
      `search-suggestions` partial in `web/templates/partials.html`, with handler tests in
      `internal/web/suggest_test.go`.
- [ ] Wire live debounced autofill into `pick-slate` and `research-explore` in `web/templates/partials.html`, add the
      `[data-search-combobox]` keyboard and dismiss controller in `web/static/app.js`, and update
      `docs/reference/routes.md` and `docs/concepts/slips.md` to document the autofill endpoints and player-first search
      flow, with rendering and combobox markup tests in `internal/web/pick_test.go` and `internal/web/research_test.go`.
