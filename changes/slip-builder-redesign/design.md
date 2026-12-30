# Design: Redesign the slip builder's bar and sheet as one ticket

## Key decisions

**Approach:** one ticket in two faces on the existing dock and tray view model. The bar's root stays a `div` that
refreshes itself, and one inner button becomes the whole bar and carries the tray request. Per-leg tiles come from a new
short label on the tray leg view. The stub's chance and profit come from one ticket scope: the viewer's own legs on
Single-Player and Versus, every visible leg on Co-Op. The sheet repeats those two numbers from the same data and makes
each leg row a disclosure whose content holds the receipts the row used to carry. The draft footer keeps one save action
that locks. Ruled out: making `#pick-dock` itself the control (it already owns the refresh request), rendering tiles in
the browser, a new popup component for the row detail, and a new tap tracking name for the rows.

**Touches:** the `pick-dock` and `pick-tray` templates and the partials they include, in `web/templates/partials.html`;
the `pick.html` and `player.html` shells; `dockFrom`, `buildTrayLegs`, and `commitDraft` in `internal/web`; the stake
and dock-height code in `web/static/app.js`; dock and ticket styles in `web/tailwind/input.css`; the bottom reservation
on `#content` in `web/templates/layout.html`; and the dock and tray tests in `internal/web`. Must not change: analyzer
math, `slips.LoadView` and its visibility rules, the `tray-updated` / `slip-updated` / `board-updated` signals, the
`open-tray`, `preview-stake`, `remove-pick`, `sync-line`, `reasoning-open`, `commit-draft-lock`, `discard-draft`, and
`close-dock` tracking names, and the draft commit's redirect and 422 paths.

**Done when:**

- At phone width the bar shows a tile per visible leg and a chance and a profit, and a tap anywhere on it opens the
  sheet.
- The bar and the sheet show the same chance and profit for the same ticket and stake, and the bar follows a stake chip
  tapped in the sheet without a server round trip.
- On a Co-Op slip with teammates' legs the two numbers are the whole ticket's and the without-yours line shows. On an
  unrevealed Versus slip only the viewer's legs appear anywhere on the bar or in the sheet.
- Tapping a leg row opens its detail with the Hit chance receipt, the Price tag receipt, the take, remove, and Sync line
  actions, and the split-line badge, and nothing inside the row takes the tap.
- A draft has one save action that locks, no open-save, and "Clear all selections".
- The board's last row is reachable on a 360px phone with 6 legs and with 20 legs, with and without the tab bar.

## Context

One Go handler builds one view for both surfaces. `pickDockDataWithBoost` loads the viewer's deep read
(`slips.LoadView`, which carries `Visible` and `Mine`), the week's board rows when the slip is editable and the viewer
has legs, then `dockFrom` shapes everything into `PickDockView`. That view holds the count, the combined price and
chance for `Mine`, the payout preview, the analyzer `Review`, the chance `Breakdown`, and `Legs []TrayLegView`. Two
routes render it: `GET /slips/{id}/pick/dock` renders `pick-dock`, and `GET /slips/{id}/tray` renders `pick-tray`. Both
partials re-fetch themselves on `tray-updated` and `slip-updated` from the body, and leg mutations answer with those
signals plus `board-updated`. `pickResults` also swaps the dock out of band when a boost goal syncs.

The sheet opens through HTMX. The dock's button requests `/slips/{id}/tray` into `#pick-tray-body`, and `app.js` opens
`#pick-tray-sheet` on `htmx:afterSwap`, remembering the request's element so focus returns there on close. The preview
stake is client-side: `applyPreviewStake` rewrites the `[data-payout-preview]` text, the chip states, and the bankroll
note inside the one `[data-tray-payout]` container it was tapped in. The dock's payout is server-rendered and no script
reads or writes `data-dock-payout`. `restoreTrayPayoutStake` re-applies the saved stake after every swap.

The dock is `position: fixed` at the bottom at phone and tablet width, floats above the tab bar when the page has one,
and becomes a static in-flow block at `lg`. `#content` reserves a fixed `8.5rem` of bottom padding for it, which does
not know how tall the dock is.

```mermaid
flowchart LR
  LOAD["slips.LoadView<br/>Visible, Mine"] --> DOCK["dockFrom<br/>PickDockView"]
  BOARD["board rows<br/>(editable + own legs)"] --> DOCK
  STORE[("SQLite")] --> LOAD
  DOCK --> TRAYPV["pick-tray partial"]
  DOCK --> DOCKPV["pick-dock partial"]
  TRAYPV --> SHEET["#pick-tray-body<br/>in #pick-tray-sheet"]
  DOCKPV -->|hx-get on its button| SHEET
  SIGNALS["tray-updated<br/>slip-updated"] -->|hx-trigger| TRAYPV
  SIGNALS -->|hx-trigger| DOCKPV
```

Tests that pin the current surfaces sit in `internal/web`: `pick_test.go` (dock price, chips, gauge and factor dots,
payout preview, tray review markup, implied chances, remove and sync-line refreshes), `draft_slips_test.go` (draft tray,
`Make slip`, `6 picks`, both commit buttons, discard), `featured_shelf_mount_test.go` and `starter_bases_pick_test.go`
(`2 of 2` on the dock), `pick_boost_test.go` (boost chips on dock and tray), `pick_versus_test.go` (an opponent's leg
never reaches tray or dock), `layout_test.go` and `web/embed_test.go` (dock above the tab bar, one height token), and
`static_test.go` (the sheet's open and close contract). Two template-wide tests constrain markup: every button and
saving control carries an allowlisted `data-track` name, and every allowlisted name is used somewhere.

## Approach

### Before

```mermaid
flowchart LR
  subgraph Before["Before"]
    DOCKV["#pick-dock div<br/>hx-get pick/dock (refresh)"] --> BTN["Button: Make slip / Slip / Review<br/>hx-get tray"]
    BTN --> SHEETV["#pick-tray-body<br/>header, payout, ladder,<br/>pills and text actions,<br/>two saves, Clear draft"]
    BTNV["data-dock-payout<br/>server-only"] -.->|"never updated by script"| BTN
  end
```

### After

```mermaid
flowchart LR
  subgraph After["After"]
    ROOT["#pick-dock div<br/>hx-get pick/dock"] --> BARBTN["Whole bar is one button<br/>hx-get tray, open-tray (new)"]
    BARBTN --> TILES["Leg tiles<br/>name, line, tinted percent (new)"]
    BARBTN --> STUB["Stub<br/>chance, profit, stake, price (new)"]
    BARBTN --> EFFECT["Theirs → with yours<br/>shared slips only (new)"]
    BARBTN --> SHEETW["#pick-tray-body<br/>same two numbers, heads-ups,<br/>leg disclosures, one save (new)"]
    CHIPS["Stake chips in the sheet"] -->|"applyPreviewStake, both surfaces (new)"| STUB
  end
```

### The bar

`#pick-dock` keeps its tag, id, class list, refresh attributes, and the `data-slip-id`, `data-dock-picked`, and boost
data attributes other code reads. Inside it one button wraps everything the bar shows. The button has no element
children that act:

```html
<div id="pick-dock" class="ui-pick-dock fixed inset-x-0 z-20 ..." hx-get="/slips/{{.SlipID}}/pick/dock"
     hx-trigger="tray-updated from:body, slip-updated from:body" hx-include="#pick-state" hx-swap="outerHTML">
  <button type="button" class="ui-dock-bar" data-track="open-tray"
          hx-get="/slips/{{.SlipID}}/tray" hx-include="#pick-state"
          hx-target="#pick-tray-body" hx-swap="innerHTML" aria-label="...">
    <span class="ui-dock-grabber" aria-hidden="true"></span>
    <span class="ui-dock-effect">Theirs 31% · +215 → with yours 3% · +2590</span>
    <span class="ui-dock-tiles">…tiles…</span>
    <span class="ui-dock-stub">…chance, profit, stake, price…</span>
    <span class="ui-dock-cues">…heads-up dots, boost rule chips, Versus line…</span>
  </button>
</div>
```

The sheet's open path needs no change: `htmx:afterSwap` still opens `#pick-tray-sheet` and records the request's
element, which is now the bar. The 3px gauge and `data-dock-chance-gauge` / `data-dock-factor-dots` markup go away; the
heads-up cues stay as the same small dots keyed by `data-dock-dot`, moved beside the stub's chance, and the Versus
target line and boost rule chips stay as non-interactive spans inside the button. A template guard test walks the
rendered dock and fails if any `button`, `a`, `label`, `input`, or `summary` other than the bar sits inside it.

### Tile labels

`TrayLegView` gains `TileTop`, `TileLine`, `OwnerName`, and `Mine bool`. A pure helper in `internal/web` derives the two
strings from the leg's own columns plus the market catalog, with no new read: the top is the team abbreviation when the
leg has a team, otherwise the player's last name; the line is the side and number (`O 2.5`, `U 262.5`), the spread
(`-2.5`), or the market's short label when there is no number (`ML`). Tiles render the per-leg Hit chance with the
existing band class (`chance-1`..`chance-4`) and the leg's `Implied` flag, as a plain span with no own tap.

The tiles grid shows at most six cells in three columns: six legs fill it, and beyond six the last cell becomes an
overflow tile reading `+N`, so a 20-leg draft never grows the bar past two rows. Order follows the ticket's own leg
order, as the hub does.

### Ticket scope and the two numbers

One selector decides which legs the bar and the sheet describe:

```go
// ticketLegs is the set both surfaces total. Co-Op is a shared ticket, so it
// counts every leg the viewer can see. Versus is a private race, so it stays
// on the viewer's own legs even after the reveal.
func ticketLegs(slip db.Slip, view slips.View) []db.Leg {
	if slip.Mode.IsVersus() {
		return view.Mine
	}
	return view.Visible
}
```

`PickDockView` gains a `Ticket` block that both partials read, so the bar and the sheet cannot drift:

```go
type TicketView struct {
	Legs          []TicketLegView // TileTop, TileLine, Percent, Band, Implied, OwnerName, Mine
	Hidden        int             // legs past the tile cap
	Chance        string          // "<1%" never "0%"
	ImpliedChance string
	Price         string          // American, "" when no priced leg
	Decimal       float64
	StakeLabel    string
	Profit        string          // "" when unpriced
	Shared        bool            // teammates' legs are on the ticket
	TheirsChance  string          // ticket without the viewer's legs
	TheirsPrice   string
	ShowEffect    bool
}
```

Chance and prices come from what already exists. The analyzer review covers `view.Visible`, so the ticket breakdown is
`reviewed.ChanceBreakdown()` on Co-Op and `reviewed.ForViewer(view.Mine).ChanceBreakdown()` on Versus. The without-yours
figures are the same review scoped to the ticket's legs that are not the viewer's, and stay empty when the viewer has no
legs. The combined price is `parlay.CombinedOdds` over the ticket's counting legs, the same `parlay.Leg` list
`buildTrayLegs` already builds for the viewer's legs, extended to the ticket's. The existing `Mine` figures stay for the
staircase and the review, which still describe the viewer's own legs.

Both surfaces print the chance through one formatter that never rounds a real chance to `0%`: below one half of a
percent it reads `<1%`.

### Stake sync

Both surfaces carry the same hooks. The bar's stub and the sheet's hero each render inside a container with
`data-payout` and `data-decimal-odds`, and the profit and stake label inside carry `data-payout-profit` and
`data-payout-label`. `applyPreviewStake` updates every such container in the document, not only the one tapped, and
`restoreTrayPayoutStake` already runs after each swap. The dollar formatting stays the one helper
(`formatPreviewDollars`), so the bar and the sheet print the same cents.

### The sheet

The sheet drops the reply header, the multiplier, the total return, and the boxed review strip. It opens with the two
numbers from `Ticket`, the price small, and the existing stake chips beside it. Then one heads-up line for the slip and
one line under each leg that carries a finding.

Each leg is a disclosure. The row is the `summary` and holds only spans: name, line, odds, the chance pill, and the
Price tag label with its class. The content holds what used to sit on the row, unchanged in behavior:

```html
<li id="slip-leg-{{.ID}}">
  <details class="ui-ticket-row" data-leg-row>
    <summary class="ui-leg-row">
      <span class="ui-leg-name">Omarion Hampton</span>
      <span class="ui-leg-line">Over 87.5 Rush + Rec Yds · -113</span>
      <span class="ui-badge ui-badge--pill chance-2">50%</span>
      <span class="price-fair">Fair Price</span>
    </summary>
    <div class="ui-leg-detail">
      {{template "leg-review-pills" .Review}}   <!-- unchanged receipts -->
      {{template "split-line-badge" .SplitLine}} <!-- when present -->
      {{template "line-movement" .Movement}}    <!-- with the Sync line form -->
      {{template "leg-reasoning-summary" .Reasoning}}
      <!-- Remove form, or Locked -->
    </div>
  </details>
</li>
```

`leg-review-pills` already renders each pill as its own disclosure with a receipt, so the Hit chance and Price tag pills
return to being tappable inside the detail, where nothing else acts. The row needs no script: `details` opens and closes
natively, and keyboard and focus come with it. The heads-up lines use analyzer copy that already exists: a leg's
construction findings (`LintBadges`) render as sentences under its row, a leg the analyzer tagged `Rip Off` shows its
existing `Value.Verdict`, and the slip-wide line carries each slip-level finding's title and detail plus the existing
same-game straight-math note. The analyzer's single `Takeaway` sentence moves into the ladder disclosure, where the
staircase already lives. The tag row keeps `slip-review-tags` without the card wrapper and without findings already
shown as notes. The ladder becomes a `details` whose summary reads `How chance adds up` followed by the ladder percents;
on a shared slip the summary says the ladder is the viewer's own legs.

Non-draft slips keep their existing footer action in place of the save area.

### One save

The draft form posts the same way with one button, `Save slip`, carrying `name="lock" value="1"` and
`data-track="commit-draft-lock"`, then one plain line that saving locks the picks and that they can be reopened to edit.
"Clear all selections" keeps the existing discard form and its `discard-draft` tracking name. `commit-draft` is removed
from the engagement allowlist, since the test requires every allowlisted name to be used and this is its only use. The
handler stops reading the `lock` field and always commits locked, so no request from any cached page can save an open
slip; the service keeps its parameter for its own tests.

### Bar height and the board

The bar's height now follows the leg count, so `#content` cannot reserve a fixed `8.5rem`. A `ResizeObserver` in
`app.js` writes `--dock-reserve` on the document element: the bar's measured height, plus the tab bar's height when the
page has one, plus one rem. `#content` uses `calc(var(--dock-reserve) + env(safe-area-inset-bottom))` when it holds a
pick page. The fallback when no script runs, and while the observer has not fired, is the worst-case height of a two-row
bar, so a row is never hidden, only a little empty space shows. At `lg` the dock is already in flow and the existing
wide padding stays.

## Verification

Unit tests cover the pure pieces: tile labels for a team leg, a player prop, a spread, a moneyline, an alt line, and a
leg with no player; `ticketLegs` for a draft, an open solo slip, a Co-Op slip, an unrevealed Versus slip, and a revealed
Versus slip; the chance formatter at `0.004`, `0.005`, `0.5`, and `0.52`; the tile cap and overflow count at 6, 7, and
20 legs; and the without-yours figures with zero, one, and all of the ticket's legs the viewer's.

Handler tests cover the surfaces:

- The dock renders one button with the tray request and `data-track="open-tray"`, one tile per visible leg, an overflow
  tile past six, the stub's chance and profit, an accessible name that carries leg count, chance, and profit, no gauge
  markup, and none of "Make slip", "Slip", "Review", or the old count text.
- The dock guard finds no acting element besides the bar inside `#pick-dock`.
- The sheet's hero and the dock's stub print the same chance, profit, stake label, and price for the same fixture.
- The without-yours line shows on a Co-Op slip with a teammate's leg and the viewer's own leg, and is absent on a solo
  slip and when the viewer has no legs.
- `pick_versus_test.go` still passes unchanged: an opponent's leg text appears on neither surface before the reveal.
- Each leg renders as a `details` whose summary holds no `button`, `a`, or `summary`, and whose content holds the chance
  receipt, the value receipt, take, remove, and Sync line where the fixture has them.
- A draft tray has `Save slip` with `lock=1`, the lock line, `Clear all selections`, and no second save button. Posting
  the commit stores `LOCKED`. `commit-draft` is gone from the allowlist and from templates, and the markers test passes.
- The 422 paths for an empty draft, a kicked-off leg, and a duplicate name still re-render the tray with the error and
  the typed name.

Static tests assert that `app.js` updates every payout container, restores the stake for both surfaces after a swap, and
writes `--dock-reserve`; that `input.css` holds the reserve rule with its fallback; and that the compiled CSS carries
the dock component classes. Existing dock and tray tests listed in Context are updated in the phase that changes what
they assert.

One line for the standard checks: `go generate ./... && golangci-lint run ./... && go test -short ./...`.

Manual pass at 360px on `/slips/{id}/pick` and `/build`, in two themes: 1, 3, 6, and 20 legs; the last board row
reachable with and without the tab bar; the sheet open and closed by keyboard only; a stake chip tapped in the sheet
moving the bar; a boost goal active; a Co-Op slip with a teammate's leg; reduced motion.

## Risks

- **An acting element inside the bar button.** Invalid HTML and a swallowed tap. The guard test plus a review of the
  boost chip and Versus markup in the dock template catch it; a future chip with a button would fail the guard.
- **Two readings of one ticket.** The bar's stub and the sheet's hero are built from one `TicketView`, so they cannot
  disagree in the server render; the client script is the other place they can, and its selectors are asserted.
- **Ticket scope leaks an opponent's pick.** `ticketLegs` returns `view.Mine` for every Versus slip, and
  `pick_versus_test.go` renders both surfaces for an opponent. A new Co-Op-only path would need its own fixture.
- **A row that acts strands a receipt.** The detail renders the same receipt templates the row used to, and a handler
  test asserts each one is inside the detail for a fixture that has it.
- **ResizeObserver and layout.** A bar taller than the page's reservation hides the last board row. The fallback is the
  worst-case height, and the manual pass covers the tab-bar and no-tab-bar pages at 20 legs.
- **Removing the open-save surprises someone who kept a slip open.** The save line says it locks, and locked non-Versus
  slips already offer "Reopen to edit" (`CanReopen`).
- **Out-of-band dock swaps while the sheet is open.** The boost sync replaces the bar under an open sheet. The sheet's
  focus fallback already tolerates a missing trigger; a manual pass covers it.

## TODO

### Phase 1: Bar tiles as one control

Complexity: medium (a new per-leg label, a new template and component styles, a height reservation that spans template,
style, and script, and a wide set of test expectations to move)

Risk: medium (the bar is on every pick and Build screen and every leg change; markup is asserted, but phone layout and
tap behavior are only checked by the manual pass)

- [x] Add the tile label helper and the `TileTop`, `TileLine`, `OwnerName`, and `Mine` fields to the tray leg view, with
  unit tests for team, player, spread, moneyline, alt-line, and no-player legs.
- [x] Rebuild `pick-dock` as one button holding the grabber, the tiles grid with its six-cell cap and overflow tile, and
      a stub with the viewer's own chance, profit, stake label, and price; move the heads-up dots beside the chance,
      keep the boost chips and Versus line as spans, drop the gauge, and add the dock guard test.
- [x] Reserve the bar's height on `#content` through `--dock-reserve` with its worst-case fallback, add the bar's
      component styles, and update the dock tests in `pick_test.go`, `draft_slips_test.go`,
      `featured_shelf_mount_test.go`, `starter_bases_pick_test.go`, and `pick_boost_test.go` to the tile and stub
      markup; update the dock paragraph in `docs/concepts/slips.md`.

### Phase 2: The sheet's two numbers and the stake

Complexity: medium (one view block feeds two surfaces, and the stake has to move both from one script path)

Risk: medium (a profit or stake label that disagrees between surfaces misleads about a bet, and the script contract is
covered by static tests rather than a browser)

- [x] Add `TicketView` and the chance formatter that never prints `0%`, and render the sheet's hero from them: chance,
  profit with the stake label, price small, stake chips beside; cover the formatter's boundaries in a unit test.
- [x] Teach `applyPreviewStake` and `restoreTrayPayoutStake` to update the bar's stub and the sheet's hero together,
      through the shared `data-payout` hooks and one dollar formatter, and assert the script contract in
      `static_test.go`.
- [x] Fold the staircase into a `How chance adds up` disclosure that keeps the existing card inside it, drop the sheet's
  reply header, multiplier, and total return, and update the tray's payout and review tests in `pick_test.go` and
  `docs/reference/routes.md`.

### Phase 3: Leg rows open their own detail

Complexity: medium (the row becomes a disclosure with display-only pills, and every receipt, form, and badge that sat on
the row moves into its content without changing behavior)

Risk: medium (remove, Sync line, and take are the only ways to change a leg from the sheet, and a receipt that loses its
place becomes unreachable)

- [x] Render each leg as a `details` whose summary holds the name, line, odds, chance pill, and Price tag label as spans
      only, and whose content holds `leg-review-pills`, the split-line badge, line movement with the Sync line form, the
      take summary and action, and the Remove form or Locked label; add the handler test that the summary holds no
      acting element and the content holds every receipt the fixture has.
- [x] Add the heads-up lines from existing analyzer copy: slip-level findings with the same-game note, a leg's
      construction findings under its row, and a Rip Off leg's verdict; render `slip-review-tags` without the card
      wrapper and without findings already shown as notes.
- [x] Update the tray markup tests in `pick_test.go`, `draft_slips_test.go`, and `pick_boost_test.go`, and the tray
  paragraph in `docs/concepts/slips.md`.

### Phase 4: The shared ticket

Complexity: medium (one scope selector plus two more analyzer breakdowns and a price list feed both surfaces, and the
ladder and review must keep meaning the viewer's own legs)

Risk: medium (a wrong scope shows a teammate's or an opponent's numbers, or a total that leaves out a leg; the existing
Versus fixture and a new Co-Op fixture cover the boundary)

- [x] Add `ticketLegs` and fill `TicketView` from it: the ticket's legs with owner names, the whole-ticket chance and
  price, and the without-yours chance and price; render the without-yours line on the bar and in the sheet, and unit
  test the selector for a draft, a solo slip, a Co-Op slip, and a Versus slip before and after the reveal.
- [x] Mark a teammate's tile with their name and a distinct border, and make the ladder disclosure say it covers the
  viewer's own legs on a shared slip; add a Co-Op handler fixture for the bar and the sheet, and keep
  `pick_versus_test.go` green.
- [x] Update the Co-Op paragraphs in `docs/concepts/slips.md`.

### Phase 5: One save

Complexity: low (a template form, one handler line, one allowlist entry, and the tests and docs that name them)

Risk: medium (it changes how a draft is stored, from open or locked to locked only, and the handler probes and markers
tests guard that)

- [x] Replace the two commit buttons with `Save slip` (`lock=1`, `data-track="commit-draft-lock"`) and the lock line,
      rename `Clear draft` to `Clear all selections`, and update `draft_slips_test.go` for the single save and the
      stored `LOCKED` status.
- [x] Make `commitDraft` always commit locked, remove `commit-draft` from the engagement allowlist, and update the
  commit row in `docs/reference/routes.md`.
- [x] Correct the Draft slip entry in `GLOSSARY.md`, whose sentence about committing as open or locked no longer holds,
  and the draft paragraph in `docs/concepts/slips.md`.

## Reviews

- [x] Phase 1 review: opencode@fireworks-ai/accounts/fireworks/models/minimax-m4
- [x] Phase 2 review: opencode@fireworks-ai/accounts/fireworks/models/minimax-m4
- [x] Phase 3 review: opencode@fireworks-ai/accounts/fireworks/models/minimax-m4
- [x] Phase 4 review: opencode@fireworks-ai/accounts/fireworks/models/minimax-m4
- [x] Phase 5 review: opencode@fireworks-ai/accounts/fireworks/models/minimax-m4
