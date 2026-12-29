# Design: Keep pick board filters in one place

## Key decisions

**Approach:** Add one pick board state type that reads itself from a request, builds every pick link, and renders one
hidden block that forms include. Resets become named methods. Ruled out: patching the missing fields, and keeping state
in the browser, because links must work on their own.

**Touches:** The pick board handlers and view builders in `internal/web`, and the pick templates. The `board.Query`
type, the parameter names, and the board's own filtering stay the same.

**Done when:** Someone filters a Versus game to eligible picks on one team, then adds, swaps, and removes a leg, and
nothing resets. Reloading the page keeps the same view.

## Context

- State is `q`, `group`, `cat`, `tf` (team), `win`, `sort`, `game`, and `eligible`. All but `eligible` are in
  `board.Query`.
- `pickHref`, `detailHref`, `pickBackHref`, and `swapURL` each encode the list by hand. Push links are made by replacing
  text in those URLs. `setEligibleParam` edits finished URLs.
- Templates carry six hidden inputs inside the slate's search form, four out-of-band copies in the detail, six more in
  the swap sheet, and eleven `hx-include` lists.
- No template has an `eligible` input. That is why forms lose it.
- HTMX 2.0.11 includes every input inside an element named in `hx-include`, so one container can replace the lists.
- The slate refresh leaves out `tf` on purpose. `BuildSlate` passes the whole query to its search, so a team filter
  would hide other games.
- `#pick-q` and `#pick-detail-q` both send `q`, and both use `hx-preserve`. They must stay outside the shared block.
- `app.js` reads `#pick-q` but none of the hidden input IDs.

## Approach

### Before

```mermaid
flowchart LR
  REQ["request"] --> Q["board.Query"]
  REQ --> E["eligible bool"]
  Q --> B["4 URL builders"]
  E -.->|"edits finished URLs"| B
  Q --> T["16 hidden inputs, 11 include lists"]
```

### After

```mermaid
flowchart LR
  REQ["request"] --> S["pickState"]
  S --> U["Results, Detail, Page, Swap URLs"]
  S --> F["#pick-state block"]
  F --> I["hx-include: #pick-state, #pick-q"]
  S --> N["named changes"]
```

```go
type pickState struct {
    board.Query
    Eligible bool
}

func parsePickState(r *http.Request, slip db.Slip, now time.Time) pickState
func (s pickState) With(f pickField, value string) pickState
func (s pickState) OpenGame(id string) pickState
func (s pickState) Back() pickState
func (s pickState) ForSlate() pickState
func (s pickState) ResultsURL(slipID int64) string // also DetailURL, PageURL, SwapURL
```

One table lists each field's parameter name, getter, setter, and allowed values. Parsing, URLs, and hidden fields all
loop over it, so a new filter is one row.

### Named changes

| Change | Clears | Why |
| ------ | ------ | --- |
| `With` | nothing | Tabs, sorts, chips, and filters keep the rest |
| `OpenGame` | `tf` when the game changes | A team filter belongs to one game |
| `Back` | `game`, `group`, `cat`, `tf`, `sort` | Same as today, except `eligible` now stays |
| `ForSlate` | `tf`, `eligible` | The slate lists every game |

`parsePickState` drops `eligible` unless the slip is Versus with a per-leg rule, since no other slip can use it.

**Behavior changes:** "Eligible only" now sticks when someone goes back or opens another game. Highlight adds keep the
team and grouping. The address after a search keeps the team.

### Markup

- `#pick-state` is a hidden `div` with one input per field except `q`. It sits inside the slate's search form, so that
  form still submits it.
- A detail response swaps `#pick-state` out of band as one element, replacing the four separate inputs.
- All eleven lists become `hx-include="#pick-state, #pick-q"`. The in-game search uses only `#pick-state`, because it
  sends its own `q`.
- The swap sheet renders the same fields partial inside its form. `PickSwapView` drops its copied filter fields.

## Verification

- A round trip per field: state to URL to state, and state to hidden fields to a posted form to state.
- A table over add, swap, remove, sync line, highlight add, batch add, and refresh. Each starts with every filter set
  and expects the same state back.
- A template test finds every form and button that targets `#pick-body` or `#pick-detail` with a write, and fails if it
  lacks the shared include.
- Old links with any mix of parameters still open the same view.
- In the sandbox at 375px, do the Done when by hand, including the mobile view where the slate is hidden. Add it as a
  browser test if `browser-tests` has landed.

## Risks

- **Two searches at once.** Sending both `q` inputs would let the wrong one win. The in-game search form test covers it.
- **Stale hidden block.** A slate refresh and a detail swap can cross. Both send the full state, so the later one
  carries the newest values it knew; the existing `hx-sync` rules stay.
- **Lost scroll or focus** if the block moves in the page. It stays inside the slate form, and the search input is not
  replaced.

## TODO

### Phase 1: One state type

Complexity: medium (deliberate resets must be told apart from accidental ones)

Risk: medium (every pick link changes, though URL tests cover them)

- [x] Write failing tests for the four resets named in the proposal. If one does not fail, say so in the handoff.
- [x] Add `pickState` with its field table and named changes, and move request parsing, chips, tabs, sorts, Back, push
      URLs, and swap links to it. Delete the four builders and the eligible URL patching.

### Phase 2: One form block

Complexity: medium (HTMX include, inheritance, and out-of-band rules interact)

Risk: medium (server tests see the markup but not every swap in a browser)

- [x] Render `#pick-state`, swap it as one element, point every pick form and the swap sheet at it, and add the action
      table and template tests. Update the pick board sections in `docs/reference/routes.md` and
      `docs/concepts/slips.md`.

## Reviews

- [x] Final review: agy@gemini-4-neon-medium
