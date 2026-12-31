# Design: Dedicated Signals screen

## Key decisions

**Approach:** a slip-scoped screen at `GET /slips/{id}/pick/signals`, with one HTMX partial for tabs, filters, sorts,
and "Show more". `internal/board` turns the scored week rows into a typed signal list with a typed reason per leg;
`internal/web` only words and draws it. Reasons are worked out for the legs being shown, from the `Games` and `Stats`
that `Loader.LoadWeek` already returns, so `Row` gains no fields and the pick board does no extra work. The old `sig`
filter on the pick board is removed once the chips point at the new screen.

Ruled out: storing reason text on `Row` (every pick page would build it for every row), a second loader or cache (counts
could drift from the chips), offset paging (adding a leg shifts the offsets and skips a row), and a live stream on this
screen (an open stream keeps the instance billed, and a list that reorders under a thumb invites a wrong tap).

**Touches:** `internal/analyzer` (one exported read of numbers it already computes), `internal/board`, `internal/web`,
`web/templates`, `web/static/app.js` (route label only), `scripts/phone-audit.mjs`, and docs. Must not change: scores,
tags, cutoffs, cue rules, which rows match a signal, `slips.Service.AddLeg`, the pick dock, or what triggers a refresh.

**Done when:**

- A chip that says `Good Price 248` opens a screen that says 248, and every one of those legs can be reached there.
- Every row's reason is true for that leg, including a `Good Price` that only matches the median or has no market read.
- A friend on a phone can filter, add two legs in a row, open a leg's research, and come back to the same filtered list.
- The pick board shows chips with counts and every game, and has no signal filter or 8-leg preview left.

## Context

**Where signals come from.** `Loader.LoadWeek` with `WithSignals: true` returns a `WeekBoard` holding `Rows`, `Games`
(`map[string]analyzer.Game`), and `Stats` (`map[string]analyzer.PlayerStats`). `ScoreRowsWithStats` sets `Row.Report`,
`Row.HasEV`, and `Row.HasStatsEdge`. `Row.MatchesSignal(SignalFilter)` is the only match test, and `countSignals` skips
rows with `Picked != 0`. The filter values are `ev`, `good_price`, and `promising`. Kicked-off games are already gone
from the rows, and `LoadWeek` leaves alternate lines out unless asked.

**What each signal knows.**

| Signal | Source | Fact that shapes the reason |
| --- | --- | --- |
| `+EV` | `Report.EV` (`EVPct`, `FairLabel`) | `EVPct` is exactly how much more the price pays than the fair price. |
| `Good Price` | `gradeValue`: base 90, tag at 88+ | A leg with no plus at all scores 90. One 1 to 2 points *worse* than the median still scores 88. Under 3 books there is no market read. |
| `Promising Picks` | `RowHasStatsEdge` | Counts four cues (`signals.L5`, `Opportunity`, `DefenseMatchup`, `VacatedUsage`), needs two, then drops the detail. |

So today's `Good Price` explainer ("Better price than the market median, with lower book hold") is false for many rows.

**Chip counts respect the kickoff window.** `BuildSlate` sums counts over the cards left after `Query.Window`. The new
screen has to carry `win` or its totals will not match the chip.

**Page state.** `pickState` and its `pickFields` table own every pick-board URL parameter, including `sig`, the Boost
goal (`bb`, `bp`, `bt`, `bl`, `bo`, `blo`, `bg`), and `build`. The dock and tray send `#pick-state` with their requests,
so any page that shows the dock must render that block or the Boost goal is lost.

**Adding.** `POST /slips/{id}/legs` picks its response from the `from` form value. Rule refusals (leg limit, kickoff
lock, Versus range) answer 422, and `app.js` already shows that message. The tray's remove button fires `tray-updated`
and `board-updated` on the page.

**Privacy.** `internal/web` reads legs only through `slips.LoadPicks` or `LoadView`. A guard test fails on raw reads,
and the Versus route walk requests every registered GET route as an opponent.

### Before

```mermaid
flowchart LR
  LW["Loader.LoadWeek"] --> ROWS["scored rows<br/>HasEV, HasStatsEdge, Report"]
  ROWS --> SLATE["BuildSlate<br/>counts + Query.Signal filter"]
  ROWS --> FR["filterRowsBySignal"]
  FR --> PREV["buildPickSignalLegs<br/>first 8, no reason"]
  FR --> SHELF["featured shelf"]
  STATE["pickState.sig"] --> SLATE
  STATE --> FR
  STATE --> DET["board.Detail row filter"]
  SLATE --> CHIPS["chips swap #pick-body"]
```

## Approach

### After

```mermaid
flowchart LR
  LW["Loader.LoadWeek<br/>(unchanged)"] --> ROWS["scored rows + Games + Stats"]
  ROWS --> SLATE["BuildSlate<br/>counts only"]
  SLATE --> CHIPS["chips: plain links"]
  CHIPS -->|"GET"| PAGE["signalsPage (new)"]
  ROWS --> LIST["board.BuildSignalList (new)<br/>filter, sort, limit, reasons"]
  MR["analyzer.ReadMarket (new)"] --> LIST
  CUES["board.RowStatsCues (new)"] --> LIST
  CUES --> EDGE["RowHasStatsEdge<br/>(now counts the cues)"]
  LIST --> PAGE
  LIST --> PART["signalsList partial (new)"]
```

### Reasons: `internal/analyzer` and `internal/board`

The analyzer exports the comparison `priceVsMarketRows` already makes. Both must use one shared helper, so the row can
never disagree with the tag's own receipt.

```go
// MarketRead is how a leg's price compares with the books that priced it.
type MarketRead struct {
	Books        int     // books that priced this exact side and line
	Compared     bool    // false under valueMinBooks: no market read
	PointsBetter float64 // implied-chance points under the median; negative is worse
	HoldPct      float64 // percentage points; 0 when unknown, never the baseline estimate
}

func ReadMarket(leg Leg, game Game) MarketRead
```

`RowStatsCues` returns the favorable cues in a fixed order (last five, usage, defense, teammate out). `RowHasStatsEdge`
keeps its `OTHER` and `Rip Off` checks and becomes `len(RowStatsCues(...)) >= 2`.

```go
type StatsCue struct {
	Kind        StatsCueKind // last_five, usage, defense, vacated
	L5          signals.L5Signal
	Opportunity signals.OpportunitySignal
	Defense     signals.DefenseSignal
	Out         []string
}

type SignalReason struct {
	EV     analyzer.ExpectedValue // +EV
	Market analyzer.MarketRead    // Good Price
	KeyNumber bool                // Good Price: on the good side of a key number
	Cues   []StatsCue             // Promising Picks
}

type SignalQuery struct {
	Signal   SignalFilter
	Window   Window
	Category Category
	GameID   string
	Sort     SignalSort // strength (default), chance, kickoff
	Limit    int
}

type SignalList struct {
	Legs       []SignalLeg          // Row + SignalReason, at most Limit
	Total      int                  // matches after every filter
	Counts     map[SignalFilter]int // window only: equals the board's chips
	Categories map[Category]int     // this signal and window, before market and game filters
	Games      map[string]int       // same scope as Categories
}

func BuildSignalList(rows []Row, games map[string]analyzer.Game,
	stats map[string]analyzer.PlayerStats, q SignalQuery) SignalList
```

Rules for `BuildSignalList`:

- `Counts` comes from `countSignals` over rows in the window, the same function the chips use.
- Picked rows never appear and never count.
- **Strength** is `EVPct` for `+EV`; `Report.Value.Score`, then `PointsBetter`, for `Good Price`; and cue count for
  `Promising Picks`. **Chance** is `Report.Hit.Prob`, highest first. **Kickoff** is soonest first.
- Ties fall through to Hit chance, kickoff, game ID, then the selection's identity (market, team, player, side, line),
  so the same data always gives the same order.
- `CategoryTeamTotals` folds into `CategoryLines`, as it does on the pick board.
- Reasons are built after the limit is applied. Only the sort key is worked out for every match.

### Words: `internal/web`

One function per signal turns a `SignalReason` into a line. It never prints a second price: the row already shows the
offered price beside its Hit chance, and a fair price alone would break the price-and-chance rule.

| Case | Line |
| --- | --- |
| `+EV` | `Pays 3.2% over fair · Pinnacle` |
| `Good Price`, 0.5+ points better | `3 points better than the median of 5 books · 4.5% hold` |
| `Good Price`, within 0.5 either way | `Matches the median of 5 books · 4.5% hold` |
| `Good Price`, 0.5+ points worse | `1.4 points worse than the median of 5 books, low hold` |
| `Good Price`, no market read | `Only 2 books priced it, so no market read` |
| Key number | adds `· good side of a key number` |
| Last five | `Over in 4 of last 5`, or `Median 62 over last 4` when hits are not a majority |
| Usage | `Averages 62, usage says 75` |
| Defense | `MIA #28 vs pass` |
| Teammate out | `Other Receiver out` |

Hold is left off when unknown, and the words `low hold` appear only when it is known and at or under 5%.
`Promising Picks` joins its first two cues with ` · ` and adds `+1 more` past that. Copy stays free of `lock`,
`free money`, and `guaranteed`.

### State and routes

| Route | Handler | Answer |
| --- | --- | --- |
| `GET /slips/{id}/pick/signals` | `signalsPage` | Full page. Screen name `Signals`. |
| `GET /slips/{id}/pick/signals/list` | `signalsList` | `#signals-body`, with `HX-Push-Url` set to the page URL. |

`signalsState` wraps a `pickState` for what the board must keep (`win`, `risk`, `build`, Boost goal) and clears its game
and detail fields. Its own parameters use names that `pickFields` does not:

| Param | Meaning |
| --- | --- |
| `sig` | `ev`, `good_price`, or `promising`. Missing or unknown opens `ev`. |
| `mk` | Market bucket, a `board.Category`. Unknown means all. |
| `gm` | Game ID. A game not in the list's scope means all. |
| `by` | `strength` (default, left out of URLs), `chance`, or `kickoff`. |
| `n` | Legs to show. Rounded up to a multiple of 25, from 25 to 1,000. |

Changing the tab, a filter, or the sort resets `n`. Changing the tab keeps the window and game and drops the market,
since the markets with matches differ by signal.

Both handlers load through `loadSlip`, `slips.LoadPicks` with `GamesAlways`, and `Board.LoadWeek`, the way
`pickSlateData` does. Neither calls `kickPickIfOpen` or any other sync. A slip that is not editable has no scored rows,
so both redirect to its pick board through `h.redirect`.

### The screen

```mermaid
flowchart TD
  subgraph SCREEN["signals.html"]
    subgraph BODY["#signals-body (swapped)"]
      TABS["Tabs with counts + Filters disclosure + sort"]
      NOTE["One line: term tip + caveat"]
      ROWS["[data-signal-row] × n"]
      MORE["Show 25 more"]
      SS["#signals-state (hidden fields)"]
    end
    PS["#pick-state (for the dock's Boost goal)"]
    DOCK["pick-dock + tray sheet (shared)"]
  end
```

- **Tabs and filters** share one strip of `.ui-chip--compact` controls. Market, game, window, and sort sit inside a
  `Filters` disclosure like the one on pick detail, with a dot when any is active. Markets and games with no matches are
  left out. The strip and the note have about 62px in all, so the first row starts near 120px.
- **The note** is one line: a `term-tip` for the signal's glossary entry, then a caveat. For example: "Worth a closer
  look. +EV still loses often." and "Small samples lie. These are hints."
- **A row** has the leg on line one, price-chance and matchup on line two, and the reason on line three, with `+ Add` on
  the right. The leg text is a link to `betResearchHrefWithLine`, with the page URL as `from` and the slip ID. The Hit
  chance badge and `+ Add` sit beside that link, never inside it. The leg name wraps (`.ui-identity-wrap`); the reason
  wraps only below 412px.
- **Outside Versus rules:** use `rowOutsideVersusRules`. The leg still lists, so the count holds, with the
  `Outside rules` badge in place of `+ Add`. With no open slots, `+ Add` is gone and the note says the slip is full.
- **Shared pieces:** move the tray sheet and its close button out of `pick.html` into a partial both pages use. On this
  screen the Boost bar stays hidden, because its form swaps `#pick-body`. The goal still rides along in `#pick-state`.
- **Empty states:** no lines yet; no legs for this signal ("No +EV legs right now. That's normal."); and nothing under
  these filters, with a link that clears them.
- **Back** is `pickState.PageURL`, which already returns to `/build` for a Build visit. Then the page also marks the
  Build tab as active.

### Adding a leg

```mermaid
sequenceDiagram
  participant P as Phone
  participant H as addLeg
  participant S as slips.Service
  P->>H: POST /slips/{id}/legs, from=signals + #signals-state
  H->>S: AddLeg
  alt refused (limit, kickoff, Versus range)
    S-->>H: rule error
    H-->>P: 422, row unchanged, message shown
  else added, slots left
    H-->>P: this row, marked Added
    Note over P: tray-updated, slip-updated refresh the dock
  else added, slip now full
    H-->>P: HX-Retarget #signals-body, every + Add gone
  end
```

The new `from=signals` case reloads the week with the viewer's legs, finds the row whose `Picked` is the new leg's ID,
and returns it marked `Added`, still with its chance and reason. The row stays put so nothing moves under a second tap.
It drops off the list at the next swap. If no row matches, it answers with the whole body, as in the full-slip case.

`#signals-body` refetches itself on `board-updated from:body`. With no live stream on the page, only the tray fires
that, so a leg removed in the tray comes back to the list.

### Retiring the board's signal filter

The chips become plain links to the new screen, carrying the board's state without its open game. Then remove:
`fieldSignal`, `board.Query.Signal`, `GameDetail.Signal`, `filterCardsBySignal`, `gameHasUnpickedSignal`,
`filterRowsBySignal`, `applyDetailSignal`, `signalFilterExplainer`, `buildPickSignalLegs`, the `Signal*` fields on the
slate and detail views except the chips, and their template blocks. An old `/pick?sig=ev` link shows the full board, as
any unknown parameter does. `Slate.SignalCounts`, `SignalFilter`, and `MatchesSignal` stay.

## Verification

Behavior the tests must prove:

- **Counts match.** For the `seedSignalBoard` fixture, with and without `win`, each chip's count equals that tab's count
  and the number of rows reached with a large `n`. Repeat after picking a matching leg.
- **Reasons are true.** Table tests cover every line above. They include a `Good Price` leg 1.5 points worse than the
  median, one with 2 books, one with no known hold, and an Under for each cue that supports it.
- **Rules did not move.** The existing `RowHasStatsEdge` and `gradeValue` tests pass unedited, and a test checks that
  every row in `Promising Picks` has at least two cues.
- **Order is stable.** Shuffled input gives the same list for each sort.
- **Adding.** One leg swaps one row and fires both triggers. The last open slot retargets the body. A full slip, a
  kicked-off game, and an out-of-range Versus leg answer 422 and add nothing. Cover a Draft slip too.
- **Round trip.** The research link's `from` survives `safeReturnPath` with every filter set, and Back on the research
  page is that URL. A Build visit goes back to `/build`.
- **No paid calls.** With the counting refresher from `TestPickSignalFiltersMakeNoExtraSyncCalls`, the page, list, and
  add make none.
- **Privacy.** The route walk covers both routes. An opponent's hidden leg changes no count and marks no row.
- **Nothing left behind.** The pick board and Build render every game with `sig=ev` in the URL, and no
  `data-signal-legs` or `data-active-signal`.

Standard checks: `go generate ./... && golangci-lint run ./... && go test -short ./...`, plus `mise run phone-audit` for
the layout budgets.

Manual pass in the sandbox at 412 × 915 and 360px: open each tab from its chip, filter to one game, add two legs in a
row, remove one in the tray and see it return, open research and come back, fill the slip, then open a Versus slip with
per-leg rules. Repeat the first step from Build with a Boost goal set and check the dock keeps it.

## Risks

- **A reason that oversells.** `Good Price` is the likely one, since the tag allows a leg no better than the market. The
  typed `Compared` and signed `PointsBetter` force the wording to choose, and the table tests pin the unflattering
  cases.
- **Counts drift from the chips.** Two paths could filter differently. Both use `countSignals` and the same `LoadWeek`
  request, and the parity test covers the window.
- **Three lines do not fit in 64px.** Long cue lines are the threat. The audit measures every row at 412 and 448 and
  fails the run. If it fails, shorten the words before shrinking the text, which has an 11px floor.
- **A slow Good Price tab.** Sorting 248 legs needs a market read for each. Those are map lookups on loaded data, and
  the board timing header would show a problem.
- **"Show more" can shift the list.** It redraws from the top, so rows marked `Added` drop out and the list moves up by
  that many rows. That is accepted for a list that never skips or repeats a leg.
- **Someone misses the game-list filter.** The Signals game filter covers the need. If friends ask for it back, it can
  return as a link from a game to its signals.
- **Merge overlap.** `price-tag-badge-explainer` and `record-real-wager-odds` also edit `partials.html`, in other
  blocks. Neither blocks this change.

## TODO

### Phase 1: Signal lists that know why

Complexity: medium (one refactor each in the analyzer and board must leave every score, tag, and match unchanged)

Risk: low (pure functions on loaded data, covered by existing grading tests plus table tests)

- [x] Add `analyzer.ReadMarket` in `internal/analyzer/value.go`, sharing one comparison helper with `priceVsMarketRows`.
      Table-test better, even, worse, too few books, and unknown hold, and check it agrees with the `Price vs. market`
      row.
- [x] Add `RowStatsCues` and rebuild `RowHasStatsEdge` on it in `internal/board/signal_filter.go`, then add
      `BuildSignalList` with its query, sort, and reason types in a new `internal/board/signal_list.go`. Test filters,
      each sort with shuffled input, the limit, picked rows, and count parity with `BuildSlate`.

### Phase 2: The Signals screen

Complexity: medium (new page state has to carry board state, and one add flow has three outcomes across HTMX swaps)

Risk: medium (route tests cover rules and privacy, but layout and tap behavior rest on the phone audit and a manual
pass)

- [x] Add `signalsState`, both routes, the reason wording, and `signals.html` with tabs, filters, sorts, rows, "Show
      more", and empty states, in a new `internal/web/signals.go`. Move the tray sheet into a shared partial. Register
      the page in `screenNames`, the list in `nonScreenRoutes`, and both in the timing route lists in
      `client_timing.go`, `app.js`, and `scripts/weekly-stats.py`. Test wording, state round trips, locked-slip
      redirects, Versus rows, privacy, and no sync calls. Add both routes and their parameters to
      `docs/reference/routes.md`.
- [x] Add the `from=signals` case to `addLeg` with the row, full-slip, and no-match responses, and the `board-updated`
      refetch on `#signals-body`. Test each response, the 422 refusals, and a Draft slip.
- [x] Add the screen to `scripts/phone-audit.mjs` on its `Good Price` tab. Measure `[data-signal-row]` height against
      the existing row limits and the first row's top against 128px from the top of the page, and fail when no row is
      found. Fix what it reports.

### Phase 3: Point the chips at it and retire the filter

Complexity: medium (removes one parameter from the slate, detail, shelf, and Build paths without disturbing the rest of
the shared state)

Risk: medium (this is the main path into picking legs, and existing tests that assert the filter must be rewritten, not
just deleted)

- [x] Turn the chips into links to the Signals screen and remove the `sig` filter, the 8-leg preview, and the code
      listed under "Retiring the board's signal filter". Replace the filter tests in `pick_test.go`,
      `build_unified_test.go`, `featured_shelf_test.go`, `pick_state_internal_test.go`, and `signal_filter_test.go` with
      chip-link, count, and ignored-`sig` tests. In the same task, update `docs/concepts/slips.md` and
      `docs/reference/routes.md` (both still say `Stats Edge`), add the screen to `docs/concepts/phone-ui.md`, and add a
      **Signal** term to `GLOSSARY.md` that covers `+EV`, `Good Price`, and `Promising Picks` and says a signal is a
      hint, not a prediction.

## Reviews

- [x] Phase 2 review: opencode@fireworks-ai/accounts/fireworks/models/minimax-m4
- [x] Phase 3 review: opencode@fireworks-ai/accounts/fireworks/models/minimax-m4
- [x] Final review: opencode@fireworks-ai/accounts/fireworks/models/minimax-m4
