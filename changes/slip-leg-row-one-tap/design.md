# Design: One tap per slip leg row

## Key decisions

<!-- Filled in by the planner: no person answered these questions. Confirm them before implementing. -->

**Approach.** Each leg row on the slip page becomes one `<button>` that swaps a new leg-detail partial into the existing
`#leg-sheet-body` sheet. The row keeps display-only spans; every nested control moves into the sheet and keeps the
behavior it has today. A new `GET /legs/{id}/sheet` renders the sheet from the same `LegView` the panel renders, so the
sheet can never disagree with the row. The pick tray's `<details data-leg-row>` rows, the `/live` rows, and the public
share rows are untouched.

**Touches.** `web/templates/partials.html` (the five slip-page leg row variants, plus new `slip-leg-row` and
`leg-sheet-detail` partials); `web/tailwind/components/slip-legs.css` and `web/tailwind/overrides/leg-actions.css`
(regenerated into `web/static/app.css` by `go generate ./...`); `web/static/app.js`; `internal/web/slips.go` (one new
route and handler); `internal/web/engagement.go`; `docs/reference/routes.md`; `docs/concepts/slips.md`;
`scripts/phone-allow.json`.

**Must not change.** Analyzer findings, Hit chance, Price tags, line movement, and the construction review; the pick
board and the pick tray rows; `/live` and the share page rows; Versus privacy and what a viewer may see of another
member's legs; the `id="slip-leg-{id}"` anchors the construction-review chips link to; the `#slip-panel` swap contract;
and every `data-track` name that already exists.

**Done when.** On an open, locked, graded, and settled slip each leg row is a single tap target that opens the leg
sheet; the row shows the pick, the price, its Hit chance as a percent, and the outcome (plus the live Before → Now pair
when live); Edit, Delete, Research, the take control, grade, votes, line movement, the cross-slip `+ Add` chooser, and
the per-leg chart toggle all work from the sheet; rows fit `64px` at 412 and 448 and `80px` wrapped at 360; a keyboard
or screen-reader person reaches the sheet from the row and gets focus back; the tray, `/live`, and share rows are
unchanged; and the phone audit stays green with updated allowance selectors.

## Context

The slip page renders its legs through `slip-panel` in `web/templates/partials.html`, which branches on slip state and
draws five different row shapes:

| Branch                      | Line           | Row carries                                                                                  |
| --------------------------- | -------------- | -------------------------------------------------------------------------------------------- |
| Versus revealed             | `versus-board` | leg chips, no per-leg controls                                                               |
| Live mode (`data-live-leg`) | ~1375          | grade `<details>`, live progress block, live research disclosure                             |
| `LOCKED`                    | ~1621          | votes, grade `<details>`, `Research`, `Add take`, line movement, take summary                |
| `GRADED`                    | ~1832          | grade `<details>`, `Research`, live block, Edit, Delete                                      |
| Versus lobby (own ticket)   | ~2109          | `Research`, line movement, take summary, Edit, Delete                                        |
| Open (default)              | ~2424          | votes, `+ Add`, grade `<details>`, `Research`, line movement, take, live block, Edit, Delete |

The sheet already exists and is shared: `slip.html` renders `<dialog id="leg-sheet">` with an empty `#leg-sheet-body`,
and every sheet trigger today is a control with `hx-target="#leg-sheet-body" hx-swap="innerHTML"`. `app.js` opens the
sheet after such a swap (`openLegSheet(modalRequestTrigger(event))`), remembers the opener, and returns focus on close
through `restoreModalFocus`, falling back to a selector derived from `data-modal-return`, `id`, an `hx-*` attribute, or
`data-track`. It clears the body after the close transition. Saving a take closes the sheet on a successful
`[data-leg-reasoning-form]` request; a `leg-saved` response header closes it after a leg form saves. Nothing closes it
after a leg delete, because today a delete only ever runs from the row.

Five invariants constrain the markup:

- `internal/web/chance_badge_guard_test.go` rejects any `data-chance-explain` anchor inside `button`, `summary`,
  `a[href]`, `label`, or a form control, and its `slip hub` case wants at least one trigger plus a Hit chance receipt
  with payout share on `GET /slips/{id}`.
- `internal/web/slip_price_chance_test.go` slices a row from `id="slip-leg-{id}"` and asserts the price-only pair's
  `aria-label`, the plain chance pill text (`52% implied`) with `title="Chance to hit 52% implied"`, and the live
  `Before` / `Now` / `pre-game` strings.
- `internal/web/engagement_test.go` fails on any new signed-in GET route that is neither a named screen nor in
  `nonScreenRoutes`; `internal/web/engagement_endpoint_test.go` mirrors the `data-track` allowlist.
- `data-leg-row` means the pick tray's disclosure rows, and several tray tests count it, so slip rows must not reuse it.
- Audit allowances key on row internals, for example
  `#slip-leg-1 > div > div > div:nth-of-type(3) > div:nth-of-type(2) > div > span:nth-of-type(2)` in `slip-final`,
  `slip-settled-win`, and `slip-history-*`, so rewriting a row invalidates them.

### Before

```mermaid
flowchart TD
  ROW["li#slip-leg-N"] --> SUM["pick, price, chance pill, outcome, owner"]
  ROW --> EDIT["Edit (hx-get /legs/N/edit → #leg-sheet-body)"]
  ROW --> DEL["Delete form (hx-delete /legs/N → #slip-panel)"]
  ROW --> RES["Research details (hx-get preview → next body)"]
  ROW --> TAKE["Add take / Edit take (hx-get /legs/N/reasoning → #leg-sheet-body)"]
  ROW --> GRADE["grade details (PUT /legs/N/result)"]
  ROW --> VOTE["vote forms (POST /legs/N/vote)"]
  ROW --> ADD["+ Add chooser (hx-get /bets/add-sheet → #bet-add-dialog-body)"]
  ROW --> MOVE["line-movement details"]
  ROW --> LIVE["live block with sparkline chart toggle + live research details"]
  EDIT -.-> SHEET["#leg-sheet-body (dialog)"]
  TAKE -.-> SHEET
```

## Approach

### After

```mermaid
flowchart TD
  ROW["li#slip-leg-N"] --> BTN["button: the whole row<br/>hx-get /legs/N/sheet → #leg-sheet-body"]
  BTN --> SUM["display-only spans: pick, price,<br/>plain chance pill, outcome, owner, live Before → Now"]
  BTN --> SHEET["#leg-sheet-body<br/>leg-sheet-detail"]
  SHEET --> D1["price + chance receipt + Price tag receipt"]
  SHEET --> D2["line movement receipt"]
  SHEET --> D3["outcome + grade control, votes"]
  SHEET --> D4["live block + chart toggle + live research"]
  SHEET --> D5["take summary with Add take / Edit take"]
  SHEET --> D6["Research preview, + Add chooser"]
  SHEET --> D7["Edit (same target), Delete (panel swap)"]
```

**Row markup.** The row is a `<li id="slip-leg-{{.ID}}" class="ui-ticket-row" data-slip-leg-row>` holding one button:

```html
<button
  type="button"
  class="ui-leg-row"
  data-track="open-leg"
  data-modal-return="#slip-leg-{{.ID}}"
  aria-haspopup="dialog"
  aria-controls="leg-sheet"
  hx-get="/legs/{{.ID}}/sheet"
  hx-target="#leg-sheet-body"
  hx-swap="innerHTML"
>
  <span class="ui-leg-main">…visual, side badge, selection, lint symbol…</span>
  <span class="ui-leg-meta">…price, chance pill, outcome…</span>
  <span class="sr-only">Open leg details</span>
</button>
```

A button holds phrasing content only, so the row's block wrappers become spans and reuse the tray's `.ui-leg-row`,
`.ui-leg-main`, `.ui-leg-meta`, `.ui-leg-name`, `.ui-leg-odds` layout classes. `web/tailwind/components/slip-legs.css`
gains a `button.ui-leg-row` rule (`width: 100%`, `text-align: left`, transparent background, no border, and
`min-height: 2.75rem` for the touch floor). The tray's `<details data-leg-row>` keeps that attribute; slip rows use
`data-slip-leg-row` so tray counts stay exact. `id="slip-leg-N"` stays on the `<li>`, so the construction-review chips
and `slipRowSlice` keep working.

**Accessible name.** The button takes its name from its content plus one trailing
`<span class="sr-only">Open leg details</span>`, so a screen reader hears the pick, price, chance, outcome, and the
action. There is no `aria-label`, because it would hide the row's own numbers.

**What stays on the row** (all non-interactive): identity picture (`leg-visual`), side badge, selection,
`leg-lint-symbol`, the price-only pair (`withoutChance`, keeping `data-price-chance` and its `aria-label`), the plain
Hit chance pill (`leg-review-inline`, which carries `title="Chance to hit 52% implied"` and no `<details>`), the outcome
as a plain `resultClass` span, the owner badge, and the live progress block in a row variant without the sparkline
button (bar, stat line, and `Before … → Now …` stay).

**What moves into the sheet:** Edit, Delete, `Research` preview, `Add take` / `Edit take` and the saved take text, the
grade `<details>`, the vote forms and tally, the line-movement receipt, the chance receipt, the Price tag pill, the
cross-slip `+ Add` chooser, the live research disclosure, and the per-leg chart toggle. Each keeps its own route,
`hx-target`, and `data-track` name. `Research` keeps `hx-target="next [data-bet-preview-body]"`, which resolves inside
the sheet. `Add take` keeps `hx-get="/legs/{{id}}/reasoning"` (no `from=tray` on the slip page) into `#leg-sheet-body`,
so the sheet turns into the take form and the form's Close button closes the sheet, as today. Edit swaps the leg form
into the same body and its save still answers with `Hx-Trigger: leg-saved`, which closes the sheet. Delete keeps
`hx-delete="/legs/{{id}}"` with `hx-target="#slip-panel" hx-swap="outerHTML"`, and today carries no confirm; the design
adds none, because the proposal requires today's behavior, and the extra tap into the sheet is the deliberate step.

**Route and handler.** `GET /legs/{id}/sheet` goes through `h.loadLeg`, so it inherits the group check and
`slips.LegVisible` and answers 404 for a hidden or foreign leg, which the route-walk test exercises for free. It then
loads the slip and calls `h.buildSlipPage(ctx, slip, slipPageOptions{includeExtras: true})` and picks the one `LegView`
out of `Slip.Members[].Legs`, `Slip.LockedGames[].Legs`, and `Slip.LiveGames[].Legs`; a missing leg is a 404. Reusing
the page builder costs one full page build per sheet open and buys a sheet that cannot drift from the row; narrowing it
to a single-leg `legViews` call is a later optimization, not part of this change. The handler renders the
`leg-sheet-detail` partial.

**Sheet partial** (top to bottom): heading with the selection and owner plus the existing `data-close-leg-sheet` Close
button; the price with the full `leg-review-pills` receipt and the Price tag pill; the line-movement receipt; the
outcome with the grade control when `CanGrade`; the vote tally and vote forms; the full live progress block with the
chart toggle and the live research disclosure; `leg-reasoning-summary` with its take control; `bet-research-control` and
the `+ Add` chooser when `AddURL` is set; then Edit and Delete. Delete sits in a `[data-leg-sheet-actions]` wrapper with
`hx-disabled-elt="find button"` and `hx-indicator="closest [data-leg-sheet-actions]"`, because the row's busy state
relied on `closest li`; `web/tailwind/overrides/leg-actions.css` gains the matching `.htmx-request` rules beside the
`li` ones.

**app.js.** Two small changes beside the existing modal code: close the leg sheet after a successful request from
`[data-leg-sheet-delete]` (mirroring the `[data-leg-reasoning-form]` listener), and let `restoreModalFocus` try each
comma-separated selector in `data-modal-return` in list order instead of one combined `querySelector`, so
`data-modal-return="#slip-leg-12, #slip-panel h1"` returns focus to the row after a re-render and to the slip heading
after a delete removed the row. Only the explicit `data-modal-return` value is split, so generated selectors keep
working.

**Shared partials.** `leg-live-progress-block` and `live-leg-research-disclosure` are also used by `/live` and the share
page, so the row version passes a new `Row` flag into the block that omits only the sparkline button. `/live`, the share
page, and the tray keep their current markup.

**Rejected alternatives.** Copying the tray's `<details>` disclosure onto the slip page would keep the row at one tap
but would open the controls in place instead of in the sheet the proposal names, and would leave the row taller than the
budget. Wrapping the row in an `<a>` breaks the chance guard and would navigate instead of opening a dialog. Keeping the
chance receipt on the row is impossible: a `<details>` inside a button is invalid and the guard rejects it.

## Verification

Run `go build ./... && go vet ./... && go test ./...` plus `mise run phone-audit` after each phase.

**Row shape, per slip state.** Open, locked, graded, settled, and Versus-lobby rows each render one button with
`data-track="open-leg"`, `aria-haspopup="dialog"`, `aria-controls="leg-sheet"`, and
`data-modal-return="#slip-leg-{id}"`; no `<details>`, `<form>`, `<a href>`, or nested control remains inside the row.
Each row still carries the price pair with its `aria-label`, the plain chance pill text and `title="Chance to hit …"`,
and the outcome; a live row still carries `Before …`, `Now …`, and `pre-game`; a scheduled row still carries
`implied at +145`. `id="slip-leg-{id}"` stays, so the construction-review chips and `slipRowSlice` keep resolving.

**Sheet behavior.** `GET /legs/{id}/sheet` answers 200 with the detail partial for a visible leg, 404 for a foreign or
hidden pre-reveal Versus leg, and 404 for a malformed id. From the sheet: Edit opens `/legs/{id}/edit` in the same body
and saving answers `leg-saved` and closes the sheet with the panel refreshed; Delete answers the panel partial and
closes the sheet; `Research` loads its preview into the adjacent `[data-bet-preview-body]`; `Add take` opens
`/legs/{id}/reasoning` in the same body and a saved take answers `Hx-Trigger: slip-updated, tray-updated` and closes the
sheet; the grade control still answers the panel; votes still answer the panel; the `+ Add` chooser still targets
`#bet-add-dialog-body` exactly once for an eligible teammate leg and not at all for an `OTHER` leg.

**Keyboard and assistive tech.** The row is a real button, so Tab reaches it and Enter or Space opens the sheet; focus
moves inside the dialog, and closing it returns focus to the row when the row still exists and to the slip heading after
a delete removed it. The sheet's Close button keeps `data-close-leg-sheet`.

**Guards and registries.** `internal/web/chance_badge_guard_test.go` keeps rejecting any explain anchor inside an acting
control, and adds cases that render the sheet partial for an open, a locked, and a graded slip, each expecting a
trigger, a Hit chance receipt, and the payout-share line; the `slip hub` case drops its page-level receipt expectation,
because per-leg receipts are now one fetch away. `/legs/{id}/sheet` appears in `nonScreenRoutes` with a reason, and
`open-leg` appears in `engagementTapNames` and in the endpoint test's mirror.

**Unchanged surfaces.** The tray still renders `<details data-leg-row>` rows with their own counts
(`internal/web/draft_slips_test.go`, `pick_test.go`, `pick_boost_test.go`, `pick_tray_row_test.go`), including
`hx-delete="/legs/{id}?from=tray"` and `Add take` with `?from=tray`. `/live` and the public share page keep their rows,
their `data-live-leg-research` markers, and their sparklines.

**Screens.** Review `slip-open`, `slip-midgame`, `slip-history-lost`, `slip-history-won`, `slip-settled-win`,
`slip-final`, and `pick-tray` at 360, 412, and 448: rows stay `<= 64px` at 412 and 448 and `<= 80px` wrapped at 360, the
row shows no text below 11px and keeps prices and chances at 12px or more, nothing overflows sideways at 360, and the
audit stays green after its allowance selectors are rewritten for the new row markup.

## Risks

- **Audit allowances go stale.** Several `slip-*` allowances point into row internals, so rewriting a row breaks them
  and a stale allowance fails the audit. Mitigation: each phase re-runs the audit and rewrites only the affected
  entries.
- **A control quietly stops working.** A moved control keeps its route but loses its surrounding markup (the delete busy
  state needed `closest li`; the `Research` preview needs its sibling body; the take form needs the sheet to stay open).
  Mitigation: the sheet puts every control in one partial, the delete wrapper and its CSS mirror the row's, and the
  verification names each control's expected response.
- **The chance guard changes what a page-level test asserts.** Moving receipts into a lazily fetched partial means
  `GET /slips/{id}` no longer carries a per-leg receipt. Mitigation: the sheet partial gets its own guard cases, and the
  invariant the guard protects (no explain anchor inside an acting control) is still checked on every rendered page.
- **Focus is lost after a delete.** The opener and its row are both gone. Mitigation: the ordered `data-modal-return`
  fallback lands on the slip heading.
- **Live and share rows regress.** They share `leg-live-progress-block` and `live-leg-research-disclosure`. Mitigation:
  the row variant is a new flag, and `internal/web/live_test.go`'s `/live` and share assertions stay unchanged.
- **A hidden Versus leg leaks.** The new route reads one leg by id. Mitigation: it uses `h.loadLeg`, so it inherits the
  404 path, and the route-walk test requests it as an opponent before reveal.
- **The row budget is not met by markup alone.** Live rows keep their progress block. Mitigation: the screenshot review
  measures each state, and a row that still runs long is trimmed in the review pass rather than by dropping the chance.

## TODO

### Phase 1: The leg detail sheet and one tap per row on an open slip

Complexity: high (a new route and partial, a view-model reuse that must not drift from the panel, an app.js focus path
changed under HTMX swaps, and two registry tests plus the chance guard that pin what may nest inside a button).

Risk: medium (the compiler, the guard tests, and the row-slice tests catch most mistakes, while focus return and sheet
closing are DOM behavior only screenshots and a manual pass prove; the blast radius is the slip page and one new
partial).

- [ ] Add `GET /legs/{id}/sheet` in `internal/web/slips.go` (mounted beside the other `/legs/{id}` routes), resolving
      the leg through `h.loadLeg`, building the page view with `buildSlipPage` and picking that leg's `LegView` out of
      the member, locked-game, and live-game collections (404 when absent), and rendering a new `leg-sheet-detail`
      partial in `web/templates/partials.html` that carries every moved control with today's routes, swap targets, and
      `data-track` names, plus a `[data-leg-sheet-actions]` delete wrapper and its busy rules in
      `web/tailwind/overrides/leg-actions.css` (then `go generate ./...`). Close the sheet after a successful
      `[data-leg-sheet-delete]` request and try each comma-separated `data-modal-return` selector in list order in
      `web/static/app.js`. Add `open-leg` to `engagementTapNames` and its endpoint-test mirror, add `/legs/{id}/sheet`
      to `nonScreenRoutes` with a reason, and add the route row to `docs/reference/routes.md`.
- [ ] Rewrite the open-slip per-member rows and the Versus-lobby own-ticket rows as one `button.ui-leg-row` inside
      `li#slip-leg-{{.ID}}` through a new `slip-leg-row` partial, keeping only display-only spans (identity picture,
      side badge, selection, lint symbol, price-only pair, `leg-review-inline` chance pill, plain outcome, owner badge,
      and the live block in its row variant) and adding the `button.ui-leg-row` rules in
      `web/tailwind/components/slip-legs.css`. Update `internal/web/reasoning_test.go`, `internal/web/slips_test.go`,
      `internal/web/slip_price_chance_test.go`, and `internal/web/chance_badge_guard_test.go` (sheet cases for open,
      locked, and graded; the slip hub case drops its page-level receipt expectation) so each moved control is asserted
      in the sheet and the row is asserted to carry none.
- [ ] Re-run `mise run phone-audit` for `slip-open` and `pick-tray`, rewrite the changed `scripts/phone-allow.json`
      selectors with their reasons, and review the three viewports' screenshots for the row height budget.

### Phase 2: One tap per row on locked, graded, and live slips

Complexity: medium (the same row partial applied to three more panel branches, with one new flag on a shared live block
so `/live` and the share page keep their markup).

Risk: medium (three more audited scenarios carry row-internal allowance selectors, and the live rows share partials with
screens this change must not touch).

- [ ] Convert the locked, graded, and live-mode rows in `web/templates/partials.html` to the same `slip-leg-row` button,
      moving grade, votes, line movement, the live research disclosure, the per-leg chart toggle, and the cross-slip
      `+ Add` chooser into `leg-sheet-detail`, and add the `Row` flag to `leg-live-progress-block` so the row keeps the
      bar and the `Before → Now` pair without the sparkline button while `/live` and the share page keep theirs. Update
      `internal/web/live_test.go`'s slip-body research markers to the sheet partial while its `/live` assertions stay,
      and keep `internal/web/analyzer_test.go`, `leg_link_test.go`, and `ticket_check_test.go` row-id and privacy
      assertions true.
- [ ] Update `docs/concepts/slips.md` (the leg-row paragraph and the pick-reasoning section) to say the row is one tap
      target and the controls live in the leg sheet, and make `internal/web/help_bubble_test.go` walk the sheet partial
      so its `?` bubbles are still checked against real docs anchors.
- [ ] Re-run `mise run phone-audit` for `slip-open`, `slip-midgame`, `slip-history-lost`, `slip-history-won`,
      `slip-settled-win`, `slip-final`, and `pick-tray`, rewrite the changed `scripts/phone-allow.json` entries with
      their reasons, and review the three viewports' screenshots.
