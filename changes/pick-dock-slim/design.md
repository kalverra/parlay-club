# Design: A pick dock that earns its height

## Key decisions

**Approach.** The server renders both faces of the dock inside `#pick-dock` and stamps the root with a signature of the
viewer's own ticket (`data-dock-sig`). The browser owns the state: it compares the rendered signature with the signature
the viewer last saw for that slip (kept in `sessionStorage` under `pc_dock_seen_<slipID>`, following the
`boostGoalStoragePrefix` pattern) and sets `data-dock-state="full" | "slim"` on the root; CSS below `lg` shows the
matching face. The dock is full when the signature differs from the stored one — a pick added, removed, or swapped — and
slim when they match. Opening the tray, pulling the grabber, or eight quiet seconds after the last change records the
current signature as seen. A stream refresh that re-renders the same ticket leaves the signature unchanged, so a slim
dock never flickers open.

Ruled out: server-side state (the proposal forbids it, and a per-request default would flicker on every swap); a cookie
or per-user column (same reason, plus a second store to keep consistent); always rendering the slim face and re-fetching
tiles on demand (an extra round trip on every toggle, and the tiles are the fastest read of what the group picked); a
pull gesture on the grabber (a drag on a fixed bar fights the page's own scroll).

**Touches.** The `pick-dock` partial in `web/templates/partials.html`, `web/tailwind/components/chrome.css` and
`web/tailwind/overrides/chrome.css` (never the generated `web/static/app.css`), the dock code in `web/static/app.js`
(state and `measureDockReserve`), `internal/web/pick.go` (the signature field on `PickDockView`), and the tests that pin
those (`internal/web/pick_test.go`, `static_test.go`, `layout_test.go`, `engagement_test.go`). It must not touch: the
tray sheet's contents, finalize, or boost controls; pick interactions, analyzer math, Hit chance, or Price tags; Versus
privacy rules about what the dock may show; the desktop dock at `lg`; any server-side state.

**Done when.** A pick screen that has not changed since the viewer last opened the tray shows a one-line dock with the
live chance, the payout, and the way into the tray, and the page's bottom reserve shrinks to match it; adding, removing,
or swapping a pick opens the full dock; opening the tray slims it again; a stream refresh leaves a slim dock slim;
tapping the dock opens the tray exactly as today; and at `lg` the dock looks as it does now.

## Context

`web/templates/partials.html` defines `pick-dock` as one root `div#pick-dock` (fixed, `z-20`, `hx-get` to
`/slips/{id}/pick/dock`, `hx-trigger="tray-updated from:body, slip-updated from:body"`, `hx-swap="outerHTML"`,
`hx-include="#pick-state"`) holding a single `<button class="ui-dock-bar">` that opens the tray
(`hx-get="/slips/{id}/tray"` into `#pick-tray-body`). Inside the bar sit the decorative
`<span class="ui-dock-grabber">`, the `ui-dock-tiles` grid, the `ui-dock-stub` (combined price, Hit chance via
`price-chance`, profit preview with the `data-payout` / `data-decimal-odds` / `data-payout-label` / `data-payout-profit`
hooks), and `ui-dock-cues` (boost rules, Versus target). The same partial renders on the pick board, the Signals screen,
Build, and the research page.

`PickDockView` in `internal/web/pick.go` supplies every field: `Picked`, `Ticket` (leg tiles, price, chance, decimal
odds, stake, profit, effect line), `Breakdown` (heads-up dots), `BoostStatus`, `VersusTicket`, and `Legs []TrayLegView`
— the viewer's own legs.

`web/tailwind/components/chrome.css` lays the bar out as a grid (`grabber`, `tiles`, `stub`, `cues`, with an `effect`
row when `Ticket.ShowEffect`); `web/tailwind/overrides/chrome.css` keeps four unlayered rules that must keep winning:
the dock's offset above the tab bar (`body:has(.ui-tab-bar) .ui-pick-dock`), its `margin-bottom: 0`, the page's bottom
clearance (`#content:has(.ui-pick-dock) { padding-bottom: calc(var(--dock-reserve) + env(safe-area-inset-bottom)) }`
below `lg`), and the `lg` block that makes the dock static and hides the grabber. `--dock-reserve` defaults to `15rem`
in `web/tailwind/tokens.css`.

`web/static/app.js` measures the rendered bar in `measureDockReserve` (`dock.querySelector(".ui-dock-bar")`, plus the
tab bar height, plus one root font size) and writes `--dock-reserve`; `observeDockReserve` re-observes on `resize`,
`htmx:afterSwap`, and `htmx:oobAfterSwap`. `syncPickDockPulse` already reads `data-dock-picked` after every swap and
pulses the dock when the count changes, which is the re-apply point for the new state. `restoreTrayPayoutStake` and
`applyPreviewStake` keep the dock's stub and the tray's hero printing the same stake. `openDockSheet` fires from
`htmx:afterSwap` when the swap target is `#pick-tray-body`, which is the moment the tray opens.

Two guards matter: `TestPickDockHasOneActingControl` in `internal/web/pick_test.go` requires exactly one acting tag
inside `#pick-dock` and that it is `class="ui-dock-bar"`, and `internal/web/engagement.go` holds the fixed `data-track`
allowlist every button must use.

### Before

```mermaid
flowchart LR
  DOCK["#pick-dock<br/>outerHTML swap on two signals"] --> BAR["one .ui-dock-bar button<br/>grabber span, tiles, stub"]
  BAR -->|tap anywhere| TRAY["htmx afterSwap on #pick-tray-body<br/>opens the tray sheet"]
  APP["measureDockReserve<br/>measures .ui-dock-bar"] --> RES["--dock-reserve<br/>page bottom clearance"]
```

## Approach

### After

```mermaid
flowchart LR
  SRV["server renders both faces<br/>+ data-dock-sig"] --> ROOT["#pick-dock<br/>data-dock-state full or slim"]
  STORE["sessionStorage pc_dock_seen_&lt;slipID&gt;"] --> APP["applyDockState<br/>after swap, OOB swap, and load"]
  APP --> ROOT
  ROOT --> FULL["full face<br/>tiles, stub, cues"]
  ROOT --> SLIM["slim face<br/>chance, payout, Open picks"]
  TOGGLE["grabber button .ui-dock-grabber<br/>sibling of the bar"] --> APP
  TRAY["tray opens<br/>records seen"] --> STORE
  QUIET["8s with no signature change"] --> STORE
  APP --> RES["--dock-reserve follows the measured dock"]
```

### The rule

One comparison decides the state:

```js
// full when the ticket changed since the viewer last saw it
const seen = readDockSeen(slipID);        // sessionStorage, "" when absent
dock.setAttribute("data-dock-state", dock.getAttribute("data-dock-sig") === seen ? "slim" : "full");
```

- **Changed → full.** The signature changes when the viewer's own legs change: an add, a remove, a swap, or a line sync
  on one of their legs. A teammate's leg does not change it (the rule is about the viewer's own picks), and a boost
  rule, a Versus target, or an odds refresh on the board does not either.
- **Seen → slim.** The signature is recorded as seen when the tray opens (the existing `htmx:afterSwap` branch for
  `#pick-tray-body`), when the viewer taps the grabber to slim the dock, and when eight seconds pass with no further
  change.
- **No stored signature → full.** First load on a slip shows today's dock, so nothing is hidden from someone who has not
  looked at the tray yet. The eight quiet seconds then slim it.
- **Swaps never reset it.** The state lives in the browser and is re-applied in the same handlers that already run
  `syncPickDockPulse` (`htmx:afterSwap` and `htmx:oobAfterSwap`) plus the ready-state bootstrap, so an outer-HTML dock
  swap, an out-of-band dock swap from `boost_sync=1`, and a `slip-updated` or `tray-updated` refresh all land in the
  same state. The server always renders `data-dock-state="full"` as the safe default before the client applies its own.

### The signature

`PickDockView` gains one derived field, `Signature string`, built from the viewer's own legs in `TrayLegView` order:
each leg's id, line, and odds, joined. It is render data, not state, and it is scoped to the viewer's legs only, so it
never reveals anything the dock does not already show and never changes Versus behavior.

### The two faces

`#pick-dock` becomes a flex column with two children: the grabber button and the existing `.ui-dock-bar` button, which
keeps its class, its `hx-get` to the tray, its `aria-label`, and its `data-track="open-tray"`, so tapping it opens the
tray exactly as today and the `pick-tray` review scenario's `click:.ui-dock-bar` still works.

- **Full.** The bar keeps today's grid: tiles, stub, cues, and the effect row when `Ticket.ShowEffect`. Only the grabber
  row moves out of the grid into its own button.
- **Slim.** Below `lg`, `data-dock-state="slim"` hides the tiles, the stub, the cues, and the effect row with
  `display: none` and shows a `ui-dock-slim` line inside the bar: the picked count, the ticket's Hit chance beside its
  price through the same `price-chance` template (text stays at or above `12px`), the profit line carrying the same
  `data-payout`, `data-decimal-odds`, `data-payout-label`, and `data-payout-profit` hooks so a stake chip tapped in the
  tray still updates the dock, and an "Open picks" cue. A long line truncates with `min-w-0` truncation rather than
  wrapping, so 360px stays inside the viewport.
- **Above `lg`.** The grabber stays hidden and the slim rules live inside the existing `max-width: 63.999rem` scope, so
  the desktop dock renders the full bar exactly as now.

### The grabber

`<button type="button" class="ui-dock-grabber" data-dock-toggle aria-expanded="true|false" data-track="dock-toggle" hx-disinherit="*">`
sits before the bar inside `#pick-dock`, carrying the pill the span draws today.

- **It must not inherit the dock's HTMX attributes.** Without `hx-disinherit` a click would inherit the root's `hx-get`
  and refetch the dock. With it, the button only toggles state.
- **Hit area.** In the full state it is a full-width band at the top of the dock with a `44px` tall tap area; in the
  slim state it is a `44px` square column at the left of the one line, keeping the tap area at or above the floor
  without pushing the line taller. Its expanded box never overlaps the bar's box, so the two taps stay unambiguous.
- **Tapping anywhere else on the dock still opens the tray**, in both states.
- **Track name.** `dock-toggle` joins the `engagementTapNames` allowlist in `internal/web/engagement.go`.

### Reserve and stacking

`measureDockReserve` must measure the whole `.ui-pick-dock` (grabber plus bar) instead of `.ui-dock-bar` alone, or the
reserve would under-count once the grabber is a sibling. The existing `ResizeObserver` on the dock then re-measures
whenever the state changes the height — including a toggle or a quiet window, which involve no swap — and
`applyDockState` calls `observeDockReserve()` after it sets the attribute so the reserve and the visible dock never
disagree. The reserve still adds the tab bar height and one root font size, so the last row keeps its clearance when the
dock is slim and the board gets the freed space back. The tab-bar offset, `margin-bottom: 0`, and the `lg` static rules
stay untouched.

## Verification

`internal/web/pick_test.go`, `internal/web/static_test.go`, `internal/web/layout_test.go`, and
`internal/web/engagement_test.go`:

- **First load.** A fresh slip renders `data-dock-state="full"`, the tiles are present, and no stored key exists.
- **Pick added, removed, swapped.** Each changes `data-dock-sig` (assert the rendered signature differs between the
  three states), and `data-dock-picked` still shifts for the add and remove so the confirm pulse keeps working.
- **Opening the tray.** `app.js` records the rendered signature when the `#pick-tray-body` swap opens the sheet, which
  the pinned strings in `static_test.go` check along with the storage key and the apply calls in both swap handlers.
- **A stream update while slim.** A dock re-render whose signature is unchanged keeps `data-dock-state="slim"`; a
  changed signature reopens it.
- **Two acting controls.** `TestPickDockHasOneActingControl` becomes the guard for exactly two: the tray bar and the
  grabber toggle, both named.
- **Markup and CSS pins.** `layout_test.go` dock regexes, `template_components_test.go`, and the engagement allowlist
  test still pass.

Standard checks: `go build ./...`, `go test ./...`, `golangci-lint run`, and `go generate ./...` with no source drift in
`web/static/app.css`.

Phone checks: `mise run phone-review -- --scenario pick-detail --viewport reference` and `--viewport compact` for a slim
dock on a long last row at 360px (no horizontal overflow, the last market row still clear of the dock), plus
`--scenario pick-tray` to confirm the tap path; then `mise run phone-audit` across all 27 scenarios so the first market
card offset, pick row, and pick cell measurements stay green, updating `scripts/phone-allow.json` selectors the new dock
markup shifts (a stale allowance fails the audit).

## Risks

- **The dock hides the ticket after a pick.** The signature must cover a swap and a line sync, not only the count. The
  three-state signature test pins it.
- **A tap that no longer opens the tray.** Keeping `.ui-dock-bar` as the tray control and the grabber as a sibling
  covers the markup; a miss is only visible in a browser, so the phone review of the tap path is part of the phase.
- **The grabber refetches the dock.** A missing `hx-disinherit` turns a toggle into a request. The template test for the
  grabber's attributes pins it.
- **The reserve under-counts or hides the last row.** Measuring only the bar after the grabber leaves it would let the
  dock cover the last row in the full state. The reserve test and the 360px review cover it.
- **Flicker on a stream update.** Any state that lives in the partial instead of the browser resets on the next swap;
  the signature comparison plus re-applying in both swap handlers is the guard.
- **State leaking across slips.** The storage key is per slip id, and a viewer moving between slips must not inherit
  another slip's state.
- **A surprise auto-slim.** The quiet window collapses the dock while someone is reading it; the grabber reopens it. The
  eight-second length is a tuning choice a person should confirm.

## TODO

### Phase 1: Two dock states and the browser rule

Complexity: high (the state rule has to survive outer-HTML and out-of-band swaps, stream refreshes, a per-slip store,
and a grabber that must not inherit the dock's HTMX attributes, across template, CSS, and client code)

Risk: high (the dock is on every pick screen and the state transition only runs in a browser, so unit and string tests
cover the pieces while the behavior itself needs a phone review to prove)

- [ ] Add `Signature` to `PickDockView` in `internal/web/pick.go` (the viewer's own legs' ids, lines, and odds, in tray
      order) and render `data-dock-sig` on `#pick-dock`; restructure the `pick-dock` partial so the grabber is a sibling
      `<button class="ui-dock-grabber" data-dock-toggle aria-expanded data-track="dock-toggle" hx-disinherit="*">` above
      the unchanged `.ui-dock-bar`, add the `ui-dock-slim` line (picked count, `price-chance`, payout hooks, "Open
      picks") inside the bar, keep `data-dock-state="full"` as the rendered default, and add `dock-toggle` to
      `engagementTapNames`; update `TestPickDockHasOneActingControl` to allow exactly the tray bar and the grabber
      toggle.
- [ ] Add the slim and full rules to `web/tailwind/components/chrome.css` and the below-`lg` scope in
      `web/tailwind/overrides/chrome.css` (grabber band and slim column with a `44px` tap area, `display: none` on
      tiles, stub, cues, and effect in slim, nothing above `lg`), and regenerate `web/static/app.css` with
      `go generate ./...`.
- [ ] Add the dock state module to `web/static/app.js` following the `boostGoalStoragePrefix` pattern
      (`pc_dock_seen_<slipID>` in `sessionStorage` with a guarded read and write): apply the state on load, in
      `htmx:afterSwap`, and in `htmx:oobAfterSwap` beside `syncPickDockPulse`, record the signature when the
      `#pick-tray-body` swap opens the tray, when the grabber toggles, and after eight quiet seconds, re-observe the
      dock reserve after each apply, and pin the new strings in `internal/web/static_test.go`.

### Phase 2: Reserve, guard rails, and docs

Complexity: medium (one measurement change that has to keep three unlayered overrides and the `lg` static dock correct,
plus doc edits that name the new phone-layout invariant)

Risk: medium (a wrong reserve hides the last market row or leaves dead space on every pick screen; the `layout_test.go`
pins and the phone audit catch it in part, the 360px review covers the rest)

- [ ] Change `measureDockReserve` in `web/static/app.js` to measure the `.ui-pick-dock` root rather than `.ui-dock-bar`,
      keep the tab bar height and root font size in the sum, and prove in a test that a slim dock shrinks
      `--dock-reserve` while the full dock still clears the last row; update the dock regexes in
      `internal/web/layout_test.go` for the new child order.
- [ ] Update the docs this behavior changes: `ARCHITECTURE.md` under **Phone-first layout and density** (the pick dock
      is a two-state bar whose reserve follows its measured height), `docs/concepts/slips.md` (the dock paragraph and
      the `--dock-reserve` sentence in the pick board section), and `docs/reference/routes.md` (the
      `/slips/{id}/pick/dock` rows and the dock paragraph); leave `docs/concepts/phone-ui.md` untouched unless a bullet
      can change net-neutral, then run `good-vibes docs lint` (0 errors), `mise run phone-review` for `pick-detail` at
      `compact` and `reference` plus `pick-tray`, and `mise run phone-audit`, updating `scripts/phone-allow.json`
      selectors the new markup shifts.
