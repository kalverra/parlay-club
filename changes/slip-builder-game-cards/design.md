# Design: Lead slip builder game cards with lines and signals

## Key decisions

**Approach:** the card keeps one link to the game and loses every price call. The view passes the board's per-game
signal counts to the card and builds one Signals link per signal with that game already selected. The counts render in a
row that sits beside the card link, not inside it, so each count is its own tap. Ruled out: a second link wrapped around
the chips inside the card anchor, sorting the slate by count, and putting the players behind the signals on the card.

**Touches:** the pick slate card view and its template, the per-game signal helpers in `internal/web`, the price-tag
explainer's design doc, the pick board tests, and the two docs that describe the card. Must not change: any signal's
rules or counts, the Signals screen, the open game's detail, the board's top signal chips, the card's link behavior, the
"props not loaded" row, and how venue and weather read.

**Done when:**

- A slate card shows matchup, kickoff, venue and weather, the spread and total as numbers with no price, the prop count,
  and a row of `+EV` and `Promising Picks` counts for that game.
- No card shows a moneyline, a price in parentheses, a price-chance pair, a Price tag count, or a top-props line.
- Each count opens the Signals screen on that signal with that game selected, carrying the window, risk, build, and
  boost state the board already keeps, and a zero count renders nothing.
- A card is at most four text rows at 412px wide, nothing scrolls sideways at 360px, and the first card starts no lower
  than it does today.
- Tapping anywhere else on the card still opens the game.

## Context

`board.BuildSlate` turns the week's rows into one `board.GameCard` per upcoming game. `cardFor` already calls
`countSignals` on that game's rows and stores `EVCount`, `GoodPriceCount`, and `StatsCount` on the card, skipping picked
rows. `BuildSlate` sums the same three numbers into `Slate.SignalCounts` for the board's top chips, and
`board.BuildSignalList` uses the same `countSignals` for the Signals screen. So the per-game numbers exist, and they
already agree with the chips and the Signals list.

```mermaid
flowchart LR
  ROWS["Scored rows<br/>unpicked signal flags"] --> CARD["board.GameCard<br/>EVCount, GoodPriceCount, StatsCount"]
  ROWS --> LIST["board.BuildSignalList<br/>per signal and game"]
  CARD --> CHIPS["Slate.SignalCounts<br/>top signal chips"]
  CARD -.->|"not passed today"| VIEW["PickGameCardView"]
  LIST --> SIGNALS["Signals screen<br/>sig, gm, mk, by, n"]
  CHIPS -->|"plain link"| SIGNALS
```

`internal/web` builds the card view in `pickGameCardView` from a `board.GameCard` and the current `pickState`.
Everything price-shaped on the card comes from three helpers: `spreadSummary` appends a price in parentheses when it is
not -110, `moneylineSummary` prints the away and home prices, and `gameCardSplitLines` builds a DK/FD `SplitLineParts`
badge whose `Raw` title and `price-chance` pair carry each book's price and implied chance.

The card's price-tag pills and top-props line come from `gameCardInsightsByGame`, which the pick page and the slate
partial both call before `buildPickSlate`. Its only consumers are the card view fields `GradeBadges` and
`TopPlayersSummary`. `gameGradeBadgeClass` also serves the detail's Grade view and stays. Nothing in `web/static` reads
`data-game-grade-distribution`, `data-game-good-price-count`, or `data-game-top-players`; only tests do.

The template `pick-slate` wraps the whole card body in one `<a>`, with an `hx-get` that swaps `#pick-body` and pushes
the page URL. The card container already holds one row outside that anchor: the "props not loaded" row with its button.
That is the pattern a footer of links follows.

`signalsState` in `internal/web/signals.go` owns the Signals screen URL. Its `values` keep only the window, risk, build,
and boost fields from the board, then set `sig`, `mk`, `gm`, `by`, and `n`. `WithGame` sets `gm` and resets the page
size. `BuildSignalList` ignores a `gm` whose game has no match in the current window and shows every game instead, so a
stale link cannot produce an empty screen for a game that just lost its legs. `signalChips` builds the board's top chips
the same way, without a game.

The phone audit visits the Pick slate route at 360, 412, and 448 and fails on horizontal overflow. It does not measure
slate card height, so the row count is checked by hand. `internal/web/record_test.go` already guards against a control
nested in a member link, which is the precedent for the nested-anchor check here.

## Approach

### Before

```mermaid
flowchart LR
  subgraph Before["Before"]
    A["Card anchor"] --> R1["Matchup + props pill"]
    A --> R2["Kickoff, venue, weather"]
    A --> R3["Spread and total, price in parens"]
    A --> R4["Moneyline prices"]
    A --> R5["Good / Fair / Rip Off counts"]
    A --> R6["Top props by price score"]
    CARD["Card container"] --> A
    CARD --> LOAD["Props not loaded row"]
  end
```

### After

```mermaid
flowchart LR
  subgraph After["After"]
    A2["Card anchor"] --> R1B["Matchup + kickoff (changed)"]
    A2 --> R2B["Venue, weather (unchanged)"]
    A2 --> R3B["Spread and total as numbers,<br/>prop count as text (changed)"]
    CARD2["Card container"] --> A2
    CARD2 --> FOOT["Signal row: +EV n, Promising Picks n (new)"]
    CARD2 --> LOAD2["Props not loaded row (unchanged)"]
    FOOT -->|"plain link, gm set"| SIGNALS2["Signals screen"]
  end
```

### View

`PickGameCardView` drops `Moneyline`, `GradeBadges`, and `TopPlayersSummary`. It gains `Signals []PickChip`, built per
card:

```go
// gameSignalChips links one card's non-zero signal counts to the Signals
// screen with that game already selected. A zero count shows nothing.
func gameSignalChips(slipID int64, card board.GameCard, state pickState) []PickChip {
	chips := make([]PickChip, 0, len(board.SignalFilters))
	for _, signal := range board.SignalFilters {
		count := card.EVCount // SignalEV
		if signal == board.SignalStats {
			count = card.StatsCount
		}
		if count == 0 {
			continue
		}
		target := signalsState{pick: state, Signal: signal}.WithGame(card.ID).PageURL(slipID)
		chips = append(chips, PickChip{Value: string(signal), Label: signal.Label(), Count: count, Href: target, PushURL: target})
	}
	return chips
}
```

`Good Price` is a price call, so it never appears on a card even when its count is non-zero. The chips are plain links
with no `hx-get`: the Signals screen is its own page, not part of `#pick-body`, and a plain link keeps Back working.
`signalsState` already drops the board's search and open game, so a search-scoped slate still links to that game's whole
signal list.

The spread reads as a line only. `spreadSummary`'s price parenthesis goes, `totalSummary` already prints no price, and
the helpers left with no caller (`moneylineSummary`, `withNonStandardPrice`) are deleted. `gameCardSplitLines` keeps the
books-disagree badge but builds it lines only: each book's logo and line, with a `Raw` title that names the books and
lines and no price-chance pair. A card-only partial beside `split-line-badge` in `media.html` renders it, so the shared
badge and every other surface that uses it keep their prices and chances.

`gameCardInsights`, `gameCardInsightsByGame`, `GameGradeBadge`, and `internal/web`'s `abbreviatePlayerName` are deleted
along with the two call sites and `buildPickSlate`'s insights parameter. `go vet` and the linter fail on anything left
dangling.

### Template

`pick-slate`'s card becomes four rows inside the anchor plus a sibling footer:

```html
<div class="ui-card ...">
  <a href="{{.PushURL}}" hx-get="{{.Href}}" ... class="ui-card-pad block">
    <div class="flex items-center justify-between gap-2">
      <!-- logos + matchup -->
      <time class="shrink-0 text-2xs text-ink-muted" datetime="{{.KickoffISO}}">{{.KickoffFallback}}</time>
    </div>
    <p class="mt-0.5 text-2xs text-ink-muted"><!-- venue · weather --></p>
    <p class="mt-1.5 border-t border-line/70 pt-1.5 font-mono text-xs text-ink">
      NO -7.5 · O/U 44.5 <span class="font-sans text-ink-muted">· 103 props</span>
    </p>
  </a>
  {{if .Signals}}
    <div class="flex flex-wrap gap-1 border-t border-line/70 px-2.5 pb-2 pt-1.5" data-game-signals>
      {{range .Signals}}
        <a href="{{.Href}}" data-game-signal-chip="{{.Value}}" class="ui-chip ui-chip--compact ..."
           aria-label="{{.Count}} {{.Label}} in {{$.Matchup}}, see why">{{.Label}} {{.Count}}</a>
      {{end}}
    </div>
  {{end}}
  <!-- props not loaded row, unchanged -->
</div>
```

The kickoff `<time>` moves beside the matchup and the prop count becomes text on the lines row, so the card loses two
rows and the pill that competed with the counts. Venue, weather, the open-game ring, and the unloaded row are untouched.
Nothing here needs client script.

## Verification

Handler and template tests in `internal/web/pick_test.go`, against the existing fixtures:

- A card with lines renders the spread line and `O/U` total, the prop count, kickoff, venue, and weather, and contains
  no moneyline prices, no parenthesized price, and no `price-chance` markup.
- No slate response contains `data-game-grade-distribution`, `data-game-good-price-count`, or `data-game-top-players`.
- A game with signal rows renders `data-game-signal-chip="ev"` and `data-game-signal-chip="promising"` with its counts,
  each `href` carrying `sig=<signal>` and `gm=<game id>` and keeping an active window and boost field.
- A game with no signal rows renders no signal row, and no card renders a `good_price` chip.
- The card's count equals the Signals list's total for that game and signal, read from the same fixture through
  `/slips/{id}/pick/signals/list`.
- No `<a` appears inside the card anchor, the way `record_test.go` guards member links.
- The three existing assertions on the price-tag pill and top-props markup are replaced by the above.

Standard checks: `go generate ./... && go mod tidy && golangci-lint run ./... && go test -short ./...`.

Phone audit: `mise run phone-audit` must stay clean on the Pick slate route at 360, 412, and 448 in the default themes.

Manual pass at 360px in two themes, with before and after screenshots of the sandbox phone view:

- The card is four text rows, or three when a game has no signal counts, and the first card starts no lower than before.
- Tapping a count opens Signals on that signal with that game selected, Back returns to the board, and the other taps
  still open the game.
- The books-disagree badge reads as two lines with no prices.

## Risks

- **A chip stealing or losing a tap.** The whole card is a link today. Chips live outside that anchor and a test fails
  on a nested anchor, so a chip cannot open the game and the card cannot swallow a chip.
- **A link that lands on the wrong list.** The URL comes from `signalsState`, which owns the Signals parameters, and a
  test asserts `sig`, `gm`, and the kept window and boost fields. A `gm` whose game has no match falls back to every
  game, which is the screen's existing behavior.
- **Counts that disagree with the list.** Card, chips, and Signals screen all read `countSignals`, and a test compares a
  card's count with the Signals list total for that game. A search-scoped slate still shows a game's whole count, which
  matches what the link opens.
- **Card height with no automated budget.** The audit checks overflow only, so a card that grows back would pass
  everything. The four-row check is a manual pass, and the row count is visible in one screenshot.
- **Losing the books-disagree signal.** The card keeps the DK/FD badge as lines, so a split line still shows without its
  prices and chances.
- **A price call left behind.** The tests assert on the absence of moneyline text, parenthesized prices, price-chance
  markup, and the three removed data hooks, so a regression fails loudly.

## TODO

### Phase 1: The card leads with lines and signal counts

Complexity: low (one package and one template, following patterns the board's chips and the unloaded row already set,
with no new rule and no state of its own)

Risk: medium (the card is the only way into a game on the busiest screen, and its layout and tap targets are checked by
handler tests, the overflow audit, and a manual pass rather than by types)

- [x] Strip the price calls from the slate card: lines-only spread and books-disagree badge, no moneyline, no Price tag
      counts, no top-props row, kickoff beside the matchup, and the prop count as text; delete the card's price fields
      and the insight code with no caller left; update the pick board tests to assert the lines render and that no
      moneyline, parenthesized price, price-chance markup, or removed data hook remains.
- [x] Add the signal row: build each card's non-zero `+EV` and `Promising Picks` links through `signalsState` with that
      game selected, render them beside the card anchor instead of inside it, and cover the hrefs, counts, zero-count
      omission, no `good_price` chip, the count matching the Signals list, and the no-nested-anchor guard in tests.
- [x] Update the slate card paragraphs in `docs/concepts/slips.md` and `docs/reference/routes.md`.

### Phase 2: Trim the price-tag explainer's game-card coverage

Complexity: low (a prose edit to one design doc in another change, with no code path to hold wrong)

Risk: low (the other change is designed but unbuilt, so nothing depends on the removed lines)

- [x] Remove the game-card count-badge references from `changes/price-tag-badge-explainer/design.md`, in its Context,
      Approach, Verification, and the Phase 2 absence assertion, so its implementer does not build for badges this
      change removed.

## Reviews

- [x] Phase 1 review: opencode@fireworks-ai/accounts/fireworks/models/minimax-m4
- [x] Final review: opencode@fireworks-ai/accounts/fireworks/models/minimax-m4
