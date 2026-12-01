# Design: Remove priced-in player pills and consolidate leg research

## Context

Single-leg signals and research views currently span `internal/board`, `internal/web`, and `web/templates`:

- `internal/board/signals.go` runs `ApplySignals` over each game's `board.Row` slice to populate two unrelated fields:
  `Row.Badge` (`Smash matchup`, `Fits slip`, `Role bump`, `High volume`) and `Row.ComboWarning` (via
  `analyzer.CheckComboConflict`). `playerTags` aggregates up to two unique badges onto `PlayerGroup.Tags`.
- `internal/board/explorer.go` exposes `ExploreQuery.Signal`, `ExploreSignals`, `ExploreResult.SignalCounts`, and
  `SignalLabel` to filter the Research tab by those same four labels, and uses `signalWeight(row.Badge)` inside
  `ExploreSortMatchup` (and `SortMatchup` in `internal/board/board.go`).
- `internal/web/pick.go` and `web/templates/partials.html` render `OptionView.Badge` on pick-board buttons,
  `PlayerGroupView.Tags` on player headers, and a `?` help bubble linking to `/docs/grading#suggestions`.
- `internal/web/research.go` serves `GET /research`, `GET /research/explore`, `GET /research/bet`,
  `GET /research/games/{id}`, and `GET /research/players/{espnID}`. Every explorer card (`ResearchCardView`) repeats
  `Badge` and renders three separate navigation links (*Research bet*, *Player sheet*, *Game sheet*).
- `GET /research/bet` already reads strictly from cached SQLite tables (`OddsForGame`, `RosterForTeams`,
  `PlayerGameLog`, `NFLversePlayerWeeks`, `GameByID`, and `analyzer.LoadBoardSignals`) and calls `buildLineContext` to
  build four plain-fact rows (weather, injury report, L5 median, matchup rank).

```mermaid
flowchart TD
  SIG["internal/board/signals.go\nApplySignals + playerTags"]
  EXP["internal/board/explorer.go\nExploreQuery.Signal + SignalCounts"]
  PICK["internal/web/pick.go\nOptionView.Badge + PlayerGroup.Tags"]
  RES["internal/web/research.go\nResearchExploreView + researchBet"]
  DOCS["web/templates/analyzer_guide.html\n#suggestions Pick-Board Badges"]

  SIG -->|"Row.Badge + Tags"| PICK
  SIG -->|"Row.ComboWarning (keep)"| PICK
  SIG -->|"Row.Badge"| EXP
  EXP -->|"SignalChips + Card.Badge"| RES
  PICK -->|"help bubble"| DOCS
```

Invariants to preserve:

- Zero paid API calls on any research or pick-board render: all preview and detailed views read cached SQLite data only.
- `Row.ComboWarning`, *Best fits for this slip*, Hit chance pills, Price tag pills, split-line badges, and the
  Construction linter remain unchanged.
- `GET /research/games/{id}` and `GET /research/players/{espnID}` remain mounted for unmatched-player matching and
  fallback links on kicked-off or `OTHER` legs.

## Approach

### 1. Strip priced-in player pills while keeping combo warnings and matchup sort

- In `internal/board/signals.go`, remove the four suggestion badge constants (`BadgeSmashMatchup`, `BadgeRoleBump`,
  `BadgeHighVolume`, `BadgeFitsSlip`), `badgePriority`, `rowBadges`, `badgesFor`, and `playerTags`. Narrow
  `ApplySignals` so it populates only `Row.ComboWarning` from `signals.SlipLegs`. Keep the underlying nflverse and
  injury helpers (`opposingDefenseRank`, teammate-injury lookup) only where needed by sorting or research context.
- Remove `Row.Badge` and `PlayerGroup.Tags` from `internal/board/board.go` (keeping `Section.Badge` for Grade-group
  section headers like `Good Price` / `Fair Price` / `Rip Off`).
- Update `SortMatchup` (`internal/board/board.go`) and `ExploreSortMatchup` (`internal/board/explorer.go`) to order
  directly by opposing defense EPA rank (softer defense first, ties broken by Value score and display text) instead of
  weighting `Row.Badge`.
- Remove `ExploreQuery.Signal`, `ExploreResult.SignalCounts`, `ExploreSignals`, `SignalSmash`, `SignalVolume`,
  `SignalRoleBump`, `SignalFitsSlip`, and `SignalLabel` from `internal/board/explorer.go`. Ignore any legacy `?signal=`
  query param in `internal/web/research.go` without error.
- Remove pill markup from pick-board options, player headers, research explorer cards, and `research_bet.html`, remove
  the `Signals` chip bar from `#research-explore`, and remove the `#suggestions` section and `?` bubble from Docs and
  the pick-board header.

### 2. Shared line-driver builder and inline preview (`GET /research/bet/preview`)

Introduce one shared, deterministic context seam in `internal/web/research.go` so the inline preview and detailed view
always tell the exact same story from cached SQLite data:

```go
type BetLineStory struct {
	Thesis  string            // One plain sentence answering "Why is this line where it is?"
	Drivers []LineContextView // Ordered neutral facts (recent form, role/usage, injury, matchup, weather)
}
```

- Extract `resolveBetContext(ctx, selection, homeBook)` from `buildBetResearch` to load the cached game, dual-book row,
  `analyzer.LoadBoardSignals`, `LegReport`, `BetPricingView`, and cached player/team context without triggering syncs.
- Extend `buildLineContext` into `buildBetLineStory(game, bet, player, team, analyzedGame, signals)` producing:
  - **Recent form vs. line:** L5 median and hit rate against the current line for player props, or team recent scoring
    and spread/total context for game lines.
  - **Role, usage, and teammate injuries (player props):** Neutral summary of recent snap share, target share, or
    carries plus any same-position starter listed `Out` on the merged injury report (replacing the old *Role bump* and
    *High volume* pills with plain facts).
  - **Player injury status (player props):** Player's current designation when present, or a brief clear-report note.
  - **Matchup / opponent defense:** Position-specific or overall defense rank for props; offense vs. defense EPA split
    for game lines.
  - **Environment / weather:** Indoor status or kickoff wind/rain/temperature forecast.
  - **Thesis:** One short, deterministic sentence combining the top two drivers, such as "Line sits near a 68.0 L5
    median against a #29 pass defense with Tee Higgins out."
- Mount `GET /research/bet/preview` on `researchHandlers.Routes`, keyed by the same `db.SelectionKey` query parameters
  as `GET /research/bet` (`game_id`, `market`, `team`, `side`, `player_id`, `player_name`, plus optional `from`,
  `slip_id`). It renders a compact `research-bet-preview` partial containing:
  1. The one-sentence *"Why this line is here"* thesis.
  2. The 3–5 compact driver rows.
  3. A compact home-book-first FD vs. DK price strip (plus fair no-vig note when available).
  4. Footer actions: **"Full breakdown & charts ->"** linking to `/research/bet?...` and **"+ Add"**.
- On `#research-explore` cards (`web/templates/partials.html`), replace the three competing links (*Research bet*,
  *Player sheet*, *Game sheet*) with a native `<details>` disclosure under the leg summary:
  - `<summary>` uses `hx-get="{{.PreviewHref}}"`, `hx-trigger="click once"`, `hx-target="next [data-bet-preview-body]"`,
    and `hx-swap="innerHTML"` so the first tap lazy-loads the preview once from SQLite and later taps toggle locally.

```mermaid
sequenceDiagram
  actor User
  participant Card as Research Explorer Card
  participant Preview as GET /research/bet/preview
  participant Detail as GET /research/bet
  participant DB as SQLite Cache

  User->>Card: 1st tap ("Why this line?")
  Card->>Preview: HTMX GET (click once, SelectionKey)
  Preview->>DB: Read cached game, odds, logs, nflverse, injuries
  DB-->>Preview: Cached rows (zero paid API calls)
  Preview-->>Card: Compact thesis + drivers + FD/DK strip + Detail link
  User->>Card: 2nd tap ("Full breakdown & charts ->")
  Card->>Detail: Navigate with SelectionKey + return URL
  Detail->>DB: Same resolveBetContext + full charts & book table
  Detail-->>User: Detailed explanations & visualizations
```

### 3. Consolidated detailed view (`GET /research/bet`)

- Reorganize `web/templates/research_bet.html` as the clear second tier behind the preview:
  1. **Bet summary:** Selection, Over/Under badge, Hit chance and Price tag pills, split-line badge, and Add-to-slip
     controls (no promotional `Badge` pill).
  2. **Why this line is here:** The shared `BetLineStory.Thesis` and expanded driver rows (including usage and
     teammate-injury details for player props, or team EPA and key-injury context for game lines).
  3. **Visualizations:** Player L5 bar chart vs. the line, L5/season hit-rate gauges, and opposing defense rank
     breakdown for props; team offense vs. defense EPA visuals and injury list for game lines.
  4. **FD vs. DK snapshot & all-book comparison:** Compact FD/DK cards up top with the full multi-book table collapsed
     below the fold, followed by Related bets.
- Remove the *Full player sheet ->* and *Full game sheet ->* exit links from `research_bet.html` so leg research feels
  unified instead of pushing users out to older sheets.

### Trade-offs and rejected options

- **Lazy-loaded HTMX preview vs. pre-rendering previews on every card:** Pre-rendering 50 leg previews on
  `GET /research` would load up to 50 player game logs and injury reports per filter click and bloat phone HTML.
  Lazy-loading on first tap via `click once` keeps `#research-explore` fast while making re-toggles instant.
- **Native `<details>` disclosure vs. custom JS accordion:** `<details>` works with HTMX out of the box, preserves
  native keyboard and screen-reader semantics, and avoids new state management in `app.js`.
- **Removing `BadgeFitsSlip` from row pills vs. keeping it on rows:** *Best fits for this slip* and the Construction
  linter already surface slip correlation with full context. Removing all four row badges eliminates the mixed badge
  pipeline in `internal/board/signals.go` and keeps pick buttons uncluttered.

## Verification

- Standard checks: `go generate ./...`, `golangci-lint run ./...`, `go test ./...`, and `go test -short -race ./...`.
- **No priced-in pills:** Render pick board (`GET /slips/{id}/pick`, detail partial, row refresh), research explorer
  (`GET /research`, `GET /research/explore`), and bet research (`GET /research/bet`) with fixture data that previously
  triggered *Smash matchup*, *Role bump*, *High volume*, and *Fits slip*; assert none of those pill labels or the
  `Signals` chip bar appear, while `ComboWarning`, Hit chance, Price tag, split-line badges, and Grade-section headers
  still render.
- **Legacy query resilience:** Request `GET /research/explore?signal=role_bump` and verify HTTP 200 with normal results.
- **Inline preview (`GET /research/bet/preview`):** Test both a player prop (with L5 game log, teammate `Out` injury,
  opponent defense rank, and outdoor weather) and a game line (`SPREAD`/`TOTAL`); assert the response renders the
  thesis, neutral driver rows, FD vs. DK snapshot, and `"Full breakdown & charts ->"` link without invoking any external
  HTTP client. Verify missing or kicked-off selections return a clean inline empty message instead of a 500.
- **Detailed view (`GET /research/bet`):** Verify the shared thesis and expanded drivers render above the player/team
  visualizations, no promotional `Badge` or redundant *Full player sheet* / *Full game sheet* links appear, and
  standalone `GET /research/games/{id}` and `GET /research/players/{espnID}` routes still return HTTP 200.
- **Docs and help links:** Verify `help_bubble_test.go` and `docs_handlers_test.go` pass with `#suggestions` removed.

## Risks

- **Broken combo warnings if `ApplySignals` is over-trimmed:** Removing badge logic in `internal/board/signals.go` could
  accidentally drop `Row.ComboWarning`. Mitigated by keeping dedicated combo-warning unit tests in `signals_test.go` and
  pick-board integration tests.
- **Broken Grade-section headers if `Section.Badge` is confused with `Row.Badge`:** Grade grouping uses `Section.Badge`
  for `Good Price` / `Fair Price` / `Rip Off` headers. Keeping `Section.Badge` untouched and verifying Grade-mode
  rendering catches any regression.
- **Preview layout crowding on narrow phones:** Putting too many facts in the inline preview would bloat the explorer
  list. Mitigated by capping preview drivers to 3–5 concise rows and keeping charts and multi-book tables on
  `/research/bet`.
- **Stale tests asserting old badge text:** Existing tests in `internal/board/signals_test.go`, `explorer_test.go`,
  `internal/web/pick_test.go`, `research_test.go`, and `docs_handlers_test.go` assert the old pills and `#suggestions`
  section; updating them in the same phase keeps CI honest.

## TODO

### Phase 1: Remove priced-in player pills and signal filters

Complexity: medium (Spans board signal evaluation, explorer filtering, matchup sorting, pick/research templates, and
Docs while preserving combo warnings and Grade-section headers)

Risk: medium (Touches primary picking, explorer, and Docs templates where layout and link regressions are only partially
covered by HTML tests)

- [x] Strip `Smash matchup`, `Role bump`, `High volume`, and `Fits slip` badges from `internal/board/signals.go`,
      `internal/board/board.go`, and `internal/board/explorer.go` (keeping `Row.ComboWarning` and `Section.Badge`). Rank
      `SortMatchup` and `ExploreSortMatchup` by defense EPA without badge weights, drop `ExploreQuery` signal filtering,
      and update board tests.
- [x] Remove player pill markup, the explorer `Signals` chip bar, the pick-board `?` badges help bubble, and the Docs
  `#suggestions` section across `internal/web/pick.go`, `internal/web/research.go`, `internal/web/docs.go`, and
  `web/templates/`, ignoring legacy `?signal=` query params, and update handler and help-bubble tests.
- [x] Docs: update `docs/concepts/slips.md`, `docs/concepts/docs-hub.md`, and `docs/reference/routes.md` to remove
  pick-board suggestion badges and the explorer signal filter.

### Phase 2: Add inline leg research preview on the Research page

Complexity: medium (Introduces a shared deterministic line-story builder and lazy-loaded HTMX preview route across
player props and game lines while preserving selection identity and zero-credit caching)

Risk: medium (Adds a new HTMX partial endpoint and `<details>` expand/collapse interaction on phone-width explorer cards
where visual hierarchy is only partially exercised by server HTML tests)

- [x] Extract `resolveBetContext` and `buildBetLineStory` in `internal/web/research.go` for a deterministic "Why this
      line is here" thesis and neutral drivers (recent form vs. line, usage and teammate-injury role context, injury
      status, opponent defense rank, weather) from SQLite. Mount `GET /research/bet/preview` rendering
      `research-bet-preview` with an FD vs. DK snapshot and detail link, with unit and handler tests.
- [x] Replace the three competing card links (*Research bet*, *Player sheet*, *Game sheet*) on `#research-explore` cards
  in `web/templates/partials.html` and `internal/web/research.go` with a one-tap `<details>` preview toggle that
  lazy-loads `GET /research/bet/preview` inline under the leg and links into `/research/bet` on second tap alongside
  `+ Add`, and update research explorer tests.

### Phase 3: Consolidate and enrich the detailed leg research view

Complexity: medium (Unifies player-prop and game-line detailed research views onto the shared line-story builder and
surfaces richer usage, injury, and matchup explanations without duplicating logic)

Risk: medium (Restructures `/research/bet` hierarchy and removes cross-sheet exit links, with layout behavior only
partially covered by server-rendered HTML tests)

- [x] Wire `GET /research/bet` (`internal/web/research.go` and `web/templates/research_bet.html`) to render the shared
  *"Why this line is here"* thesis and expanded driver details (usage and teammate-injury context for props; EPA and
  injury context for game lines) above the player/team visualizations, remove redundant *Full player sheet* and
  *Full game sheet* links while keeping standalone sheet routes working, and update bet research tests.
- [x] Docs: update `docs/concepts/slips.md` and `docs/reference/routes.md` to document `GET /research/bet/preview` and
  the consolidated two-tier Research flow.

## Reviews

- [x] Final review: agy@gemini-4-neon-medium
