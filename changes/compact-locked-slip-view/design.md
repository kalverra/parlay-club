# Design: Compact locked slip and wager modal

## Key decisions

- **Approach:** Consolidate the pre-kickoff locked slip (`Status == LOCKED && !LiveMode`) into a single hairline-divided
  ticket card inside `#slip-panel` with `#slip-export` as its shaded bottom footer, retire the slip Payout calculator
  while surfacing combined odds inline beside the Parlay grade and Sweat pacing, and move `slip-wager` into an optional
  `<dialog id="wager-dialog">` triggered via `Hx-Trigger` when a member marks the slip placed. Ruled out keeping a
  two-card stack or a collapsed wager drawer on the page because both preserve visual clutter on 375px phone screens.
- **Touches:** `internal/web` (slip page/panel/export/wager handlers and view models), `web/templates/slip.html`,
  `web/templates/partials.html`, `web/static/app.js`, `internal/web/*_test.go`, `docs/concepts/slips.md`, and
  `docs/reference/routes.md`. Must not change `internal/parlay` math, `internal/analyzer` grading/linter rules,
  `internal/slips` service/DB wager persistence, `web/templates/share.html`, open-slip picking flows, or SSE live-mode
  transitions.
- **Done when:** On a 375px phone viewport, a pre-kickoff locked slip renders as one unified card with sibling tabs
  above it, no Payout card, no permanent My wager card, no green "Next: Ready to place" banner, `Reopen to edit` and
  `Manage slip` tucked under `⋯`, clean leg rows without pre-kickoff `PENDING` or `+ Add` pills, and side-by-side
  sportsbook/Copy buttons; tapping `I placed it` marks the member placed and opens the pre-filled wager dialog, where
  saving or skipping closes the dialog and updates the inline placed/wager summary without breaking SSE refreshes.

## Context

Today, `web/templates/slip.html` renders the non-live slip hub as a vertical stack of independent partials:

```mermaid
flowchart TD
  SHELL["#slip-shell"] --> EXP["#slip-export (Export card)"]
  SHELL --> PANEL["#slip-panel"]
  SHELL --> PAY["#slip-payout (Payout calculator)"]
  SHELL --> WAG["#slip-wager (Permanent My wager form)"]
  SHELL --> ACT["#slip-activity (Collapsible)"]
  SHELL --> MNG["Manage slip link"]

  subgraph PANEL["#slip-panel (non-live locked)"]
    NEXT["NEXT: Ready to place banner"]
    HDR["Header card + Sibling switcher"]
    MEM["Per-member .ui-slip-card + 6-pill leg rows"]
    REO["Full-width Reopen to edit button"]
    REV["Parlay grade + Pacing + Linter card"]
  end
```

Key codebase invariants to preserve:

- **SSE & HTMX refresh seam:** `#slip-panel` listens to `slip-updated from:body, board-updated from:body` and swaps
  `outerHTML`. `web/static/app.js` watches `data-live-mode` on `#slip-panel` vs `section[data-live-mode]` to swap
  `#slip-shell` in place when a locked slip enters Live mode without dropping the SSE stream.
- **Dialog isolation:** `<dialog id="leg-sheet">` and `<dialog id="slip-share-dialog">` live in
  `web/templates/slip.html` outside `#slip-shell`, so background `slip-updated` swaps never wipe in-progress dialog
  inputs.
- **Wager persistence & prefill:** `internal/slips.Service.SetWager` / `DeleteWager` and `slipHandlers.wagerView`
  already persist wagers for the Record Book, auto-mark the user placed on save, and pre-fill stake, odds, and book from
  the user's home book, latest wager, and slip legs.
- **Zero extra API calls:** Export links, combined odds, and wager prefill read only cached SQLite odds and legs.

## Approach

### 1. Retire the Payout calculator and surface combined odds inline

Remove `GET /slips/{id}/payout`, `PayoutView`, `payoutView`, `slip-payout`, and its `render.go` registration. Keep
`internal/parlay` intact (still used by `share.html`, `wagerView`, and the Record Book).

Add lightweight combined-odds fields on `SlipView`:

```go
type SlipView struct {
    // ...
    HasCombinedOdds bool
    CombinedOdds    string // e.g. "+118"
    CombinedDecimal string // e.g. "2.18x"
    CombinedImplied string // e.g. "46%"
}
```

Compute them in `slipHandlers.slipView` using `parlay.Combine`, `parlay.DecimalToAmerican`, and `parlay.ImpliedProb`
over priced non-void legs. On the unified locked ticket, display `+118 combined` (with `46%` implied subtly or via title
attribute) in the summary strip beside the compact Parlay grade (`A · 90`) and Sweat pacing (`2 Early`).

### 2. Optional Wager Modal (`#wager-dialog`) triggered from "I placed it"

Place `<dialog id="wager-dialog">` in `web/templates/slip.html` outside `#slip-shell`, following the `#leg-sheet`
bottom-sheet pattern on mobile and centered modal on desktop.

```mermaid
sequenceDiagram
  actor Member
  participant Export as #slip-export
  participant Server as slipHandlers
  participant JS as app.js
  participant Dialog as #wager-dialog

  Member->>Export: Tap "I placed it" (POST /slips/{id}/placed, placed=1)
  Server->>Server: Persist placed=true; check WagerForUser
  alt No saved wager yet
    Server-->>Export: Updated #slip-export + Hx-Trigger: {"slip-updated": true, "wager-prompt": {"slipId": id}}
    JS->>Server: GET /slips/{id}/wagers/me?prompt=1
    Server-->>Dialog: Render slip-wager form inside #wager-dialog-body
    JS->>Dialog: dialog.showModal()
  else Already has saved wager (or un-placing)
    Server-->>Export: Updated #slip-export + Hx-Trigger: "slip-updated"
  end

  alt Member taps "Save wager"
    Member->>Server: PUT /slips/{id}/wagers/me
    Server-->>Dialog: 200 + Hx-Trigger: {"slip-updated": true, "wager-saved": true}
    JS->>Dialog: dialog.close()
  else Validation error (422)
    Server-->>Dialog: 422 text error -> [data-form-error] (dialog stays open)
  else Member taps "Skip" / backdrop / Escape
    JS->>Dialog: dialog.close()
  end
```

Handler and template details:

- Add `GET /slips/{id}/wagers/me` (`h.getWager`) returning the `slip-wager` partial. Optional `?prompt=1` sets
  `WagerView.FromPlacedPrompt = true` so the header reads `"✓ Marked as placed"` with subtitle
  `"Log your wager for the Record Book?"` instead of `"My wager"`.
- Update `PUT /slips/{id}/wagers/me` and `DELETE /slips/{id}/wagers/me` to emit
  `Hx-Trigger: {"slip-updated": true, "wager-saved": true}` on success so `app.js` closes `#wager-dialog` and
  `#slip-panel` / `#slip-export` refreshes the inline wager summary.
- Add book quick-select chips (`FanDuel`, `DraftKings`) alongside the existing Boost preset chips (`0%`, `25%`, `30%`,
  `50%`) in `slip-wager`, wired via delegated click handlers in `app.js` (updating `#slip-wager` lookups to work inside
  `#wager-dialog`).
- Add `ViewerHasWager bool` and `ViewerWagerSummary string` (e.g. `"$10 @ +118"`) to `ExportView` and `SlipView`.
  - In the placed bar (locked): when placed and no wager, render a quiet `Log wager` button
    (`hx-get="/slips/{id}/wagers/me"` targeting `#wager-dialog-body`); when a wager exists, render `$10 @ +118 ✎`
    opening the same dialog.
  - In Live mode (inside `<details data-live-secondary>`) and Graded mode (header/footer action), render the same
    compact `Log wager` / `$10 @ +118 ✎` button so members can still log, edit, or clear wagers after kickoff without a
    permanent form on the page.

### 3. Single Unified Ticket Card for Pre-Kickoff Locked Mode

In `web/templates/slip.html` and `web/templates/partials.html`, branch cleanly on the three display modes:

```mermaid
stateDiagram-v2
  [*] --> OpenOrGraded: OPEN or GRADED
  [*] --> LockedUnified: LOCKED and !LiveMode
  [*] --> LiveDedicated: LOCKED and LiveMode
  LockedUnified --> LiveDedicated: First leg kicks off (data-live-mode flips; #slip-shell swaps in place)
  LockedUnified --> OpenOrGraded: Reopen to edit (POST /reopen)
```

For `LockedUnified` (`Status == LOCKED && !LiveMode`):

1. **No top-level `#slip-export` outside `#slip-panel`** in `slip.html`; `#slip-export` is rendered as the shaded footer
   inside the unified `.ui-slip-card` in `slip-panel` (pass `.Export` into `slip-panel` via `SlipPage`).
   - `slip-export` accepts an `Inline bool` (or renders a `<div id="slip-export">` footer block when locked and not
     live, vs a compact `.ui-card` when inside Live's `<details data-live-secondary>`).
   - `GET /slips/{id}/export` and `POST /slips/{id}/placed` continue targeting `#slip-export` with `hx-swap="outerHTML"`
     so toggling `I placed it` swaps the footer cleanly in place without redrawing the whole page.
2. **Sibling slip switcher** (`[data-sibling-switcher]`) sits above the unified card when `len(.Siblings) > 1`, as a
   compact horizontal pill strip (`[Testing (Locked)] [Test it Out] [+ New slip]`).
3. **No green `NEXT: Ready to place` banner** when `Next.Step == "export"` (locked pre-kickoff).
4. **Unified `.ui-slip-card` sections separated by `border-t border-line`:**
   - **Header:** Slip name, `LOCKED` badge, metadata (`13 Games · 2 legs/member`, plus `+ New slip` when no sibling
     bar), `[Share]` button, and a native `<details>` overflow menu (`⋯`) holding `Reopen to edit` (preserving
     `hx-confirm` when `ReopenConfirm != ""`) and `Manage slip` (`/slips/{id}/manage`).
   - **Summary strip:** Combined odds (`+118 combined`) on the left, compact `Parlay grade` badge (`A · 90`, with
     expandable grade facts and help bubble) + `Sweat pacing` (`2 Early`) on the right. When `Review.Findings` is
     non-empty, render the Red/Yellow/Green Construction linter rows directly underneath inside the same hairline band.
   - **Member legs:** Compact member header (`Avatar + Name (you) · 2/2`, plus `Placed ✓` pill when multi-member and
     placed) followed by `.ui-ticket-rows`. On pre-kickoff locked legs:
     - Show logo/headshot, side badge, selection, odds, split-line badge, Hit chance pill, Price tag pill, and compact
       Research control.
     - Omit `PENDING` badge when `Result == "PENDING"` (still show `WON`/`LOST`/`PUSH`/`VOID` if manually graded).
     - Omit cross-slip `+ Add` button (keep `+ Add` on open slips).
   - **Place footer (`#slip-export`):** Shaded (`bg-surface-2/60 border-t-2 border-line`).
     - Optional injury protection advice banner (`Protection.Show`).
     - Sportsbook launch row: when all books have combined `OpenURL`, render side-by-side compact buttons
       (`[FD FanDuel ↗]` `[DK DraftKings ↗]` `[Copy]`) in a responsive flex/grid row that fits 375px cleanly; if a book
       lacks a combined `OpenURL`, render its existing per-leg links and manual notes, plus any line-drift warnings.
     - Placed row: `Placed N of M` + member chips on the left, `[I placed it]` (or `[Placed ✓]` + `Log wager` /
       `$10 @ +118 ✎`) on the right.
     - Footer note: `Prices may have moved since <time>`.
5. **Below the unified card:** Collapsible `#slip-activity`. (The standalone `Manage slip` footer link is omitted in
   `LockedUnified` because it lives in the `⋯` menu.)

## Verification

- Automated suite: `go generate ./...`, `golangci-lint run ./...`, `go test ./...`, and `go test -short -race ./...`.
- **Payout removal & inline combined odds:**
  - `GET /slips/{id}/payout` returns 404; slip HTML never contains `id="slip-payout"`.
  - Locked slip HTML displays combined American odds (e.g. `+118`) in the summary strip when priced legs exist, and
    omits the combined-odds item cleanly when legs are unpriced.
- **Wager modal flow:**
  - Slip HTML (open, locked, live, graded) never renders a permanent inline `id="slip-wager"` form on initial load; it
    renders `<dialog id="wager-dialog">`.
  - `POST /slips/{id}/placed` with `placed=1` and no saved wager returns `Hx-Trigger` containing both `slip-updated` and
    `wager-prompt`; with an existing wager or `placed=0`, `Hx-Trigger` omits `wager-prompt`.
  - `GET /slips/{id}/wagers/me?prompt=1` returns pre-filled stake, odds, book, boost presets, and book quick-select
    chips.
  - `PUT /slips/{id}/wagers/me` persists the wager, returns `wager-saved` + `slip-updated` triggers, and subsequent
    renders show the compact `$10 @ +118` edit trigger; invalid stake/odds returns 422 without closing the modal.
  - `DELETE /slips/{id}/wagers/me` clears the wager, emits `wager-saved` + `slip-updated`, and reverts the inline
    control to `Log wager`.
- **Unified locked layout & regressions:**
  - Pre-kickoff locked slip omits `Ready to place` banner, omits pre-kickoff `PENDING` and `+ Add` pills on legs, places
    `#slip-export` inside `#slip-panel`, and exposes `Reopen to edit` (with `hx-confirm` when placed) and `Manage slip`
    inside the `⋯` menu.
  - Open slips, Live slips (including `data-live-mode` transition), Graded slips, and public `/s/{token}` share views
    continue rendering without regressions.
  - Manual phone-width (375px) check of locked slip with 1 member and 4 members, with and without linter findings, and
    with combined vs per-leg fallback sportsbook links.

## Risks

- **Nested `#slip-export` swap inside `#slip-panel`:** If `#slip-export` is rendered inside `#slip-panel` and both
  listen to `slip-updated from:body`, a single `slip-updated` event could trigger two concurrent swaps where
  `#slip-panel` replaces `#slip-export` mid-flight. **Mitigation:** Remove `hx-trigger="slip-updated from:body"` from
  the inline `#slip-export` variant (since `#slip-panel` already refreshes the whole unified card on `slip-updated`)
  while keeping `POST /slips/{id}/placed` targeting `#slip-export` directly for instant toggle feedback; keep the
  `slip-updated` trigger only when `#slip-export` is rendered standalone in Live's secondary drawer.
- **Mobile overflow on side-by-side book buttons:** Long book labels plus `Copy` could overflow 375px phones.
  **Mitigation:** Use `flex-wrap` or a 2-column grid for FanDuel/DraftKings with a compact `Copy` button (or full-width
  subtle `Copy slip as text` strip on narrow widths) and verify at 375px.
- **Hidden `Reopen to edit` discoverability:** Moving `Reopen to edit` into `⋯` reduces accidental taps, but could feel
  hidden if the menu icon has no accessible label. **Mitigation:** Give `<summary>` `aria-label="More slip actions"` and
  clear focus/border styling matching the `Share` button beside it.

## TODO

### Phase 1: Retire the Payout calculator and add inline combined odds

Complexity: low (local handler, template, and test removal using existing `internal/parlay` helpers)

Risk: low (small blast radius; compiler and `internal/web` tests catch any stale route or template references)

- [x] Remove `GET /slips/{id}/payout`, `PayoutView`, `payoutView`, `slip-payout`, and its `render.go` and `slip.html`
      references; compute and populate `HasCombinedOdds`, `CombinedOdds`, `CombinedDecimal`, and `CombinedImplied` on
      `SlipView` via `internal/parlay`, render the combined odds inline on the slip header/summary, and update
      `internal/web/slips_test.go`, `internal/web/help_bubble_test.go`, and `docs/reference/routes.md`.

### Phase 2: Move "My wager" to an optional modal triggered by "I placed it"

Complexity: medium (coordinates new `GET /slips/{id}/wagers/me` partial, `POST /slips/{id}/placed` `Hx-Trigger` JSON,
`<dialog id="wager-dialog">` lifecycle in `app.js`, and compact inline wager triggers across locked, live, and graded
views)

Risk: medium (touches personal wager logging for the Record Book; server tests cover persistence and triggers while
dialog open/close and error-state retention need careful JS wiring)

- [x] Add `GET /slips/{id}/wagers/me` (`h.getWager`), add `<dialog id="wager-dialog">` outside `#slip-shell` in
      `web/templates/slip.html`, remove the permanent `slip-wager` card from the slip page and Live secondary drawer,
      add book quick-select chips and a `Skip`/`Close` button to `slip-wager`, and emit `wager-prompt` from
      `POST /slips/{id}/placed` (when marking placed without a saved wager) and `wager-saved` from
      `PUT`/`DELETE /slips/{id}/wagers/me`.
- [x] Add `ViewerHasWager` and `ViewerWagerSummary` to `ExportView` and `SlipView` to render compact `Log wager` /
      `$10 @ +118 ✎` modal triggers on locked, live, and graded slips; wire `#wager-dialog` open, close, backdrop, book
      preset, and boost preset handlers in `web/static/app.js`; update `internal/web/wagers_test.go`,
      `internal/web/export_test.go`, `docs/concepts/slips.md`, and `docs/reference/routes.md`.

### Phase 3: Consolidate the pre-kickoff locked slip into a single unified ticket card

Complexity: medium (restructures `slip-panel`, `slip-export`, and `slip-review` into one hairline-divided
`.ui-slip-card` for `Status == LOCKED && !LiveMode` while keeping open, live, graded, and SSE `data-live-mode`
transitions intact)

Risk: medium (changes DOM structure and HTMX swap boundaries on the primary Sunday slip hub; verified by `internal/web`
tests and 375px phone-width layout checks)

- [x] Restructure `web/templates/slip.html` and `web/templates/partials.html` for `Status == LOCKED && !LiveMode`: move
      the sibling switcher above the card, omit the `NEXT: Ready to place` banner, render one unified `.ui-slip-card`
      with hairline dividers for header (`Share` + `⋯` overflow menu containing `Reopen to edit` and `Manage slip`),
      summary strip (combined odds, compact `Parlay grade`, `Sweat pacing`, and Construction linter rows when present),
      decluttered member leg rows (hiding pre-kickoff `PENDING` and cross-slip `+ Add`), and the shaded `#slip-export`
      footer (side-by-side book buttons + `Copy`, placed bar, and timestamp, without duplicate `slip-updated`
      self-triggers). Update `internal/web/slips_test.go`, `internal/web/next_test.go`, `internal/web/export_test.go`,
      and `docs/concepts/slips.md`.

## Reviews

- [x] Final review: agy@gemini-4-neon-medium
