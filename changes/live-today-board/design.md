# Design: Live as a today board

## Key decisions

**Approach.** Keep `buildLivePage` as the only builder and give it one more output: a board assembled from the game
groups the live slip cards already carry. Each card (`LiveSlipCard`) already holds `LiveGames` (Co-Op and Single-Player)
or `ViewerLiveGames` (the viewer's own Versus entry), and every one of those groups already carries the score, the
clock, the situation, the quarter fills, the notable plays, and the leg rows with their live chances. The board merges
those groups by game id, so a game two slips in two groups touch renders one card holding both slips' legs. The per-slip
game cards leave the panel; the slips stay as a compact strip of links above the board.

Ruled out: rebuilding the board from raw legs through `progress.GroupLiveGames` (it would re-derive per-leg progress
that `buildLiveSlipCard` already computed from the same fair reference, and it would have to re-apply the Versus
viewer-scoping the card builder already enforces); a per-group board (the same game would render twice for anyone in two
groups on it, and `/live` has no group switcher); a league scoreboard (no ingested live state for games the viewer's
slips do not touch).

**Touches.** `internal/web/live.go` (view models and the merge), `web/templates/partials.html` (the `live-panel` partial
plus a new `live-board` partial), `web/static/app.js` (the `/live` panel-state restore), and their tests. It must not
touch: `LivePage.AnyLive`, `HasStream`, `LiveURL`, and `NextKickoffISO` and what `GET /live/events` serves; the stream
deadlines, the pause policy, and the tick cadence; the slip page's live hero, chart, and Sweat Autopsy; the analyzer and
its fair reference; any new data source or scheduled job; Versus reveal rules.

**Done when.** On Live, one card per game shows the score, the clock, the viewer's legs with their live chance, and the
last play that moved one; a game shared by slips in two groups shows one card with both slips' legs; a signed-in viewer
with nothing live sees the next kickoff and what is pending instead of an empty panel; Versus picks stay hidden until
reveal; and the panel keeps refreshing on the same signals with the same stream lifetime as today.

## Context

`internal/web/live.go` builds `LivePage` from `Store.ActiveSlipsForUser`, then `slips.LoadViews` with one `now`. A slip
that is `LiveMode` and `Revealed` becomes a `LiveSlipCard`; a locked or pre-reveal slip becomes an `UpcomingSlipCard`.
`buildLiveSlipCard` evaluates the slip against `progress.Week` for its week, builds `LegView`s through `legViews`, and
fills `LiveGames []LiveGameGroup` (or, for Versus, the viewer's own row's `LiveGames` copied to `ViewerLiveGames`).

`internal/web/slips.go` holds the view models: `LiveGameGroup` (game id, matchup, logos, `ScoreLabel`, `ClockLabel`,
`Situation`, kickoff, `GameProgressPct`, `Quarters`, `NotablePlays`, `Legs []LegView`), `LegView` (selection, side,
`PriceChance`, `Result`, `GradedBy`, owner, `Live *LegLiveView`), and `LegLiveView` (`State`, `LiveChance`,
`PreGameChance`, `ProbDelta`, stat and clock labels, sparkline). `NotablePlayView` is most-recent-first and carries
`GamePct`, the sentiment, and one `NotablePlayImpactView` per leg it moved.

`web/templates/partials.html` already has the pieces a game card needs: `live-game-header` (score, clock, situation),
`live-game-progress-bar` (quarter fills plus play markers with popovers), `live-game-play-row`, `live-game-plays`,
`leg-live-progress-block` (before → now chance), and `live-leg-research-disclosure`. The header takes an optional
`SlipID`, and prefixes its `data-live-key` values with it, which is how two slips sharing one game avoid key collisions
on `/live`.

`#live-panel` is the whole screen: it swaps `outerHTML` on `slip-updated from:body, board-updated from:body`.
`web/static/app.js` re-applies panel state after every swap (`snapshotLivePanelState`, `restoreLivePanelState`,
`applyLiveFilterAlive`), and flashes `data-live-key` values whose text changed. `EventSource` handling, deadlines, and
the pause policy live in `internal/live` and `docs/concepts/live-updates.md`; nothing in this change may alter them.

### Before

```mermaid
flowchart LR
  ROWS["ActiveSlipsForUser<br/>one now"] --> VIEWS["slips.LoadViews<br/>reveal rules"]
  VIEWS --> CARD["LiveSlipCard per live slip<br/>Live / Versus board / LiveGames"]
  CARD --> PANEL["#live-panel<br/>one collapsible details card per slip"]
  PANEL --> BODY["per-slip game cards<br/>score, legs, plays<br/>keys prefixed with slip id"]
  STREAM["/live/events (ServeMany)"] -->|slip-updated, board-updated| PANEL
```

## Approach

### After

```mermaid
flowchart LR
  ROWS["ActiveSlipsForUser<br/>one now"] --> VIEWS["slips.LoadViews<br/>reveal rules"]
  VIEWS --> CARD["LiveSlipCard per live slip<br/>unchanged builder"]
  CARD --> STRIP["compact slip strip<br/>one link per slip"]
  CARD --> MERGE["merge game groups by GameID"]
  MERGE --> BOARD["#live-panel board<br/>one card per game<br/>keys per game, not per slip"]
  STRIP -->|tap| SLIP["/slips/{id}, unchanged"]
  BOARD -->|tap a leg| SLIP
  STREAM["/live/events (ServeMany), unchanged"] -->|slip-updated, board-updated| BOARD
```

### Board view model

Two new types in `internal/web/live.go`, filled by one merge over the already-built cards:

```go
// LiveBoardCard is one game on the board: the game state any slip's group
// carries, the viewer's legs on it across slips, and the last play that moved one.
type LiveBoardCard struct {
    Game     LiveGameGroup // header, quarters, and merged notable plays
    Legs     []LiveBoardLeg
    LastPlay NotablePlayView
    HasPlay  bool
}

// LiveBoardLeg is one leg on a board card, tagged with the slip it belongs to.
type LiveBoardLeg struct {
    Leg       LegView
    SlipID    int64
    SlipName  string
    GroupName string
    IsVersus  bool
    IsActive  bool // the slip is still alive or upcoming
}

// LiveBoardQuiet is what the board shows when no game is live.
type LiveBoardQuiet struct {
    NextKickoffISO   string
    NextKickoffLabel string
    PendingLegs      int
    SlipCount        int
}
```

`LivePage` gains `Board []LiveBoardCard` and `BoardQuiet LiveBoardQuiet`. It keeps `LiveSlips` (the strip reads it),
`Upcoming`, `AnyLive`, `HasStream`, `LiveURL`, and `NextKickoffISO` with today's meaning, so the stream wiring and the
client's `data-live-mode` handling do not move.

```mermaid
flowchart TD
  C1["Co-Op card: LiveGames"] --> M["merge by GameID"]
  C2["Versus card: ViewerLiveGames<br/>viewer's own entry only"] --> M
  M --> H["header fields from the first group<br/>same db.Game, so identical"]
  M --> L["legs appended in slip order,<br/>each tagged with its slip"]
  M --> P["plays unioned by play id,<br/>sorted by GamePct descending"]
  P --> LP["LastPlay: first play with an impact"]
  M --> SKIP["skip Status UNLINKED<br/>no game, no card"]
```

Rules the merge follows:

- **Per viewer, across groups.** The board is the viewer's, not a group's: `/live` is already cross-group and one game
  that two groups share should be one card holding both slips' legs, each leg tagged with its slip name and group.
- **Which legs.** Co-Op and Single-Player cards contribute `card.LiveGames` (every leg the viewer may see, as today's
  cards do, with the owner badge); a Versus card contributes `card.ViewerLiveGames` only, which is the viewer's own
  entry and is empty when the viewer sat the round out. Nothing reads raw legs in `internal/web`, so the Versus privacy
  guard (`TestWebDoesNotReadRawSlipLegs`) and the reveal rules in `internal/slips` stay intact.
- **Unlinked legs.** A group with `Status == "UNLINKED"` (a leg with no game) produces no board card. Those legs stay
  one tap away on their slip page.
- **Ordering.** Cards sort LIVE first, then SCHEDULED by kickoff, then FINAL, tie-broken by game id — the same order
  `progress.GroupLiveGames` uses, so a board card never jumps past another as games start and end. Legs inside a card
  keep slip order (`out.LiveSlips` is already sorted by state and live chance), and each slip keeps its own leg order.
- **Plays.** Each contributing group's `NotablePlays` is already scoped to that slip's legs on that game. The merge
  unions them by play id, drops duplicates, and sorts by `GamePct` descending. `LastPlay` is the first play with at
  least one impact, so the line names a play that actually moved one of the legs on the card.
- **Settled and busted slips.** A slip that is busted, cashed, or settled still contributes its legs, with the same
  `opacity-70` dimming today's cards apply to a `WON` leg inside an active slip.

### The board card

A new `live-board` partial renders each card from the existing pieces, so the board looks like the game cards people
already know:

- `live-game-header` with no `SlipID`, which makes its keys `score:{gameID}`, `clock:{gameID}`, and `situation:{gameID}`
  — one card per game means one key per game, and the board no longer needs the slip prefix.
- `live-game-progress-bar` for the quarter fills and play markers, with the merged `NotablePlays`.
- A short leg row per leg: side badge, selection, the slip name and group as a small chip, the owner badge for a
  teammate's leg, `price-chance`, the result pill (`resultLabel` / `resultClass`, so a pushed or voided leg reads as
  pushed), and the live chance as `Now 62%` beside `Before 55%` with `data-live-key="leg-prob:{legID}"` and
  `data-live-key="leg-stat:{legID}"`. The row keeps `data-live-leg="{legID}"` and the lazy
  `live-leg-research-disclosure`, so nothing the Live tab offers today disappears.
- `LastPlay` under the legs through `live-game-play-row`, its impact summaries named.

Rows stay two lines plus the optional research chip, so a board card of two or three legs still fits a phone screen.

### The slip strip

The collapsible per-slip `<details>` cards become a compact list of links above the board: one `<a href="/slips/{id}">`
per slip carrying the mode emblem, the group chip, the week label, the name, `StatusPillLabel` with its class, and
`SummaryLine`. Each item keeps `data-live-slip-card="{id}"` and `data-live-slip-state="{state}"` so the `Alive only`
filter keeps working, and the container keeps `data-live-slips`. The slip page keeps the live hero, the hit-chance
chart, the Versus standings, and the Sweat Autopsy; the strip is the way there in one tap.

`web/static/app.js` follows the markup: `applyLiveFilterAlive` matches `[data-live-slip-card]` instead of
`details[data-live-slip-card]` and hides non-alive items with `hidden`, and the manual expand/collapse override map and
its click handler go, because a link has nothing to expand. The `Alive only` sessionStorage key, the leg-research
`details` restore, and the flash logic stay as they are.

### Nothing live

`BoardQuiet` fills whenever no board card has `Status == "LIVE"`. It reports the earliest upcoming kickoff among the
viewer's upcoming games (reusing `earliestLegKickoff` and `nextKickoffTime` over the live and upcoming preps' visible
legs and week games), the count of pending legs, and how many slips are waiting. The panel renders it as one line above
the scheduled cards, so a Sunday morning shows what is coming instead of nothing. A viewer with no live and no upcoming
slip still gets today's `[data-live-empty]` card with its links; `NextKickoffISO` and `LiveURL` behave exactly as they
do now.

### Signed-out and no-slip viewers

`/live` answers as it does today: a request without a user returns `401` from `loadOrError`, and a signed-in viewer with
no active slips gets the empty state. Neither path changes, and neither gains a card.

### Versus

Versus behavior is unchanged and narrower on the board: the pre-reveal card is still an `UpcomingSlipCard` and never
reaches the board, a revealed slip contributes only the viewer's own entry's games, and a viewer who sat out contributes
nothing. The strip's status pill and summary line keep using the viewer's own row.

### The stream path

```mermaid
sequenceDiagram
  participant Hub as live.Hub
  participant Stream as /live/events (ServeMany)
  participant Body as document.body
  participant Panel as #live-panel
  Hub->>Stream: slip:{id} or week:{weekID} signal
  Stream->>Body: event: slip-updated / board-updated, data {}
  Body->>Panel: hx-trigger fires, hx-sync="this:drop"
  Panel->>Panel: GET /live/panel, outerHTML swap
  Panel->>Panel: app.js restores filter and research state, flashes changed keys
```

`GET /live`, `GET /live/panel`, and `GET /live/events` keep their handlers, their triggers, and their stream options.
Neither the board nor the quiet state changes what the panel puts on `data-live-url`, `data-live-mode`, or
`data-next-kickoff`, so the continuous `ServeMany` window, the idle deadline, and the client's pause, resume, and
kickoff wake-up behave as `docs/concepts/live-updates.md` describes.

## Verification

Go tests in `internal/web/live_test.go` and `internal/web/live_chance_parity_test.go`:

- **Two slips in two groups on one game.** The shared game renders exactly one board card holding both slips' legs with
  their slip names, and the card's score, clock, and situation keys are per game (`score:{gameID}`), not per slip.
  Update `TestLivePageMultiGroupModesChartsAndPrivacy`, which today asserts slip-prefixed keys.
- **A game that is final.** A final game sorts after the live and scheduled ones, shows the final score and label, and
  its legs keep their graded result pills.
- **A pushed or voided leg.** The leg's result pill reads as pushed; a card with only pushed legs still renders and no
  leg is dropped.
- **Versus.** A revealed Versus slip contributes only the viewer's own legs on the board; an opponent's pick never
  appears in `#live-panel` and the pre-reveal slip stays in Upcoming with no legs. `TestLivePageVersusDNSFallback` keeps
  passing.
- **Nothing live.** With only scheduled games the quiet line names the next kickoff and the pending leg count; with no
  slips the `[data-live-empty]` card and its links render and `data-live-url` stays absent.
- **Stream updates.** `TestLiveEventsSubscribesOnlyToJoinedSlips` still holds, and a panel request after a signal
  returns the same `id="live-panel"` root with the board inside it and the filter attributes intact.
- **Chance parity.** A board leg's live chance matches the slip page's for the same leg.
- **Privacy guard.** `TestWebDoesNotReadRawSlipLegs` and `internal/web/versus_*_test.go` stay green.

Standard checks: `go build ./...`, `go test ./...`, `golangci-lint run`, `go generate ./...` with no source drift in
`web/static/app.css`.

Phone checks: `mise run phone-review -- --scenario live --viewport reference` and the same at `compact` and `large` for
the board's first card, row heights, and a 360px screen with a long selection; then `mise run phone-audit` across all 27
scenarios to keep the baseline green, updating `scripts/phone-allow.json` selectors if the new markup shifts any allowed
path (a stale allowance fails the audit).

## Risks

- **The board silently drops a leg.** A merge bug shows as a card missing a slip's leg rather than an error. The
  two-groups-one-game test pins it.
- **Versus leak.** Adding a second source of legs is the easy place to leak an opponent's pick. Only `ViewerLiveGames`
  feeds the merge for Versus, and the existing privacy tests plus the call guard must stay green.
- **Stream behavior drifting with a refactor.** Redefining `AnyLive` or `HasStream` to mean "games" instead of "slips"
  would change when the panel opens a stream and when it winds down. The fields keep their meaning and the existing
  stream tests cover it.
- **Key collisions on the board.** Per-game keys are unique only while one card per game renders; if a card is ever
  rendered per slip again, the slip prefix must come back.
- **Live values that never flash.** A key that is missing after the swap never flashes, so a board that forgets a
  `data-live-key` reads as stale. The board-leg test asserts the leg-probability key exists.
- **Audit drift.** Moving per-slip cards into a board changes DOM positions on the `live` scenario; an allowance that no
  longer matches fails the audit, which is the intended signal.

## TODO

### Phase 1: Game cards on the board

Complexity: medium (a new merge over the existing per-slip game groups, plus a card template that reuses the live
partials while keeping live keys unique per game)

Risk: medium (a mistake drops or duplicates a leg on a screen whose content comes from live state that tests only partly
exercise; the shared-game, final-game, pushed-leg, and Versus tests cover the merge)

- [x] Add `LiveBoardCard`, `LiveBoardLeg`, and `LiveBoardQuiet` to `internal/web/live.go`, merge each live slip card's
      `LiveGames` (or `ViewerLiveGames` for Versus) by game id into `LivePage.Board`, skip `UNLINKED` groups, union and
      re-sort the notable plays for `LastPlay`, and sort cards live, scheduled, final; render a new `live-board` partial
      in `web/templates/partials.html` that reuses `live-game-header` (no slip id, so keys are per game),
      `live-game-progress-bar`, `live-game-play-row`, the leg row with `price-chance`, result pill, owner badge, and
      `Before → Now` live chance, and `live-leg-research-disclosure`; render it inside `#live-panel` in place of the
      per-slip game cards; cover two slips in two groups on one game, a final game, a pushed leg, and Versus with tests
      in `internal/web/live_test.go`, and update the slip-prefixed `data-live-key` assertions there.

### Phase 2: The compact slip strip

Complexity: low (markup replacement inside one partial plus the matching `app.js` panel-state selectors, with an
existing storage key and restore path to follow)

Risk: medium (the strip is the only way into a slip's live view and the filter's selectors move with the markup, so a
mistake breaks navigation or the `Alive only` filter; the panel-state test in `static_test.go` and the sort/filter test
in `live_test.go` cover both)

- [x] Replace the per-slip `<details>` cards in `live-panel` with a compact list of `<a href="/slips/{id}">` items
  carrying the mode emblem, group chip, week label, name, status pill, and summary line, keeping `data-live-slips`,
  `data-live-slip-card`, and `data-live-slip-state` on each item; update `applyLiveFilterAlive` in
  `web/static/app.js` to match `[data-live-slip-card]`, drop the expand/collapse override map and its click handler,
  and update `TestAppJSPreservesLivePanelStateAcrossSwaps` and the sort/filter assertions in
  `TestLivePageCollapsibleSlipsSortFilterAndDimWonLegs` to the new shape while keeping the stream attributes
  (`data-live-url`, `data-live-mode`, `data-live-status`, `data-live-resume`, `data-next-kickoff`) unchanged.

### Phase 3: Quiet state, docs, and the phone pass

Complexity: low (reuses the existing kickoff helpers for one quiet line, then doc edits that name today's behavior)

Risk: medium (the quiet line and the doc updates touch the routes reference and the live-updates concept doc, and the
phone audit judges page geometry that unit tests do not; a stale allowance fails the audit)

- [x] Fill `LiveBoardQuiet` from the viewer's upcoming games and pending legs when no board card is live, render it
      above the scheduled cards, keep the existing `[data-live-empty]` card for a viewer with no live and no upcoming
      slip, and cover both with tests in `TestLivePageEmptyAndUpcomingStates`.
- [ ] Update the docs this behavior changes: `ARCHITECTURE.md` under **Cross-cutting concerns** (add that `/live`
      answers how the viewer's games are going across active slips) and its **Code map** (`web` renders the board from
      the per-slip game groups), `docs/concepts/slips.md` (the cross-group Live page bullet), `docs/concepts/groups.md`
      (the `/live` paragraph), `docs/reference/routes.md` (the `/live` and `/live/panel` rows), and
      `docs/concepts/live-updates.md` (per-game live keys on the board and the panel-state hooks, keeping the edit
      code-span-neutral); then run `good-vibes docs lint` (0 errors) and `mise run phone-audit`, updating
      `scripts/phone-allow.json` selectors the new markup shifts.
