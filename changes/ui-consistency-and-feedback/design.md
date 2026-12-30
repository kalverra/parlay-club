# Design: Unify UI components and interaction feedback

## Key decisions

- **Approach:** Define one shared semantic CSS component layer in `web/tailwind/input.css`, unify recurring markup in
  `web/templates/partials.html` and screen templates around those primitives, and add a single global HTMX/DOM
  interaction-feedback layer in `web/static/app.js` covering confirmation pulses, pending states, smooth disclosures,
  overscroll containment, and dialog focus. We ruled out screen-by-screen CSS patches (which caused the current drift)
  and ruled out adding a client-side JS framework (which conflicts with the single-binary server-rendered stack).
- **Touches:** `web/tailwind/input.css` (and generated `web/static/app.css`), `web/static/app.js`, `web/templates/`
  (especially `partials.html`, `layout.html`, `pick.html`, `week.html`, `slip.html`, `slip_manage.html`, `pickem.html`,
  `recap.html`, `research_bet.html`, `bankroll.html`, `profile.html`, `groups.html`), and corresponding tests in
  `web/embed_test.go` and `internal/web/*_test.go`. Analyzer math, `internal/parlay`, `internal/analyzer`, SQLite
  schema, routes, and paid odds API calls do not change.
- **Done when:** Every price + Hit chance display, selectable pick cell, card, badge, button, filter bar, and disclosure
  follows one consistent grammar across all five themes with zero page-canvas contrast leaks; every tap and HTMX
  mutation provides immediate (< 400ms) pending feedback and clear confirmation (distinct success/error toasts and
  pulses); every primary phone touch target meets the 44px floor; pick-detail controls are compacted via progressive
  disclosure; and all automated checks plus a 360px phone walkthrough across themes pass.

## Context

The UI is server-rendered Go `html/template` (32 templates in `web/templates/`, with `partials.html` holding shared
fragments) styled by Tailwind v4 + CSS custom properties in `web/tailwind/input.css` (compiled via `go generate ./...`
into `web/static/app.css`), enhanced by HTMX 2.0.11 and a single progressive-enhancement script (`web/static/app.js`).

Five themes (`paper-turf`, `redzone`, `almanac`, `thanksgiving`, `christmas`) bind semantic CSS tokens (`--page`,
`--page-ink`, `--page-muted`, `--surface`, `--surface-2`, `--ink`, `--ink-muted`, `--accent`, `--positive`, `--warning`,
`--danger`, `--grade-clean`, `--chance-1..4`).

### Current UI and test invariants

- **Price and Hit chance guard (`internal/web/template_price_guard_test.go`):** Every rendered price must pair with its
  Hit chance via `price-chance`, `leg-review-inline`, or `leg-review-pills` (except allowlisted export/boost strings).
- **Text size floor (`internal/web/static_test.go`):** `TestMinimumTextSizeFloor` forbids sub-11px text (`text-2xs` is
  the floor) across templates, Go view code, and `app.js`; lines, prices, and Hit chance stay >= 12px (`text-xs`).
- **Engagement tracking (`internal/web/engagement_templates_test.go`):** Every `<button>` and saving control must carry
  a `data-track` name in the Go allowlist. Native `<details><summary>` disclosures do not require `data-track`.
- **HTMX and live-update hooks:** Pick cells target `#pick-detail` or `closest .pick-line-group`, preserve open
  `<details data-keep-open>` and scroll positions across swaps, and flash changed `[data-live-key]` text via
  `.live-flash`.
- **Dock and tab-bar stacking (`internal/web/layout_test.go`):** `.ui-pick-dock` sits directly above `.ui-tab-bar` using
  `--tab-bar-h`; changing tab-bar height requires updating `--tab-bar-h` in lockstep.
- **Failed-tap toast contract (`internal/web/static_test.go`):** `TestAppJSHandlesFailedTapsAndToastsInSheets` asserts
  that `showToast` mounts inside the topmost open `<dialog>` when one is open, uses `role="alert"`, and uses theme
  danger classes for errors.

### Current drift hotspots

- **Pick Detail price/cell split:** `pick-ou-cell-body` / `pick-cell-body` render `ui-ticket-cell` with
  `leg-review-inline` (colored `chance-1..4` pill), while `pick-market-btn-body` renders `ui-market-btn` with plain
  muted `Hit.Percent` text, and `BestFits` renders plain `51% -112` inside `.ui-card` instead of `.ui-ticket-card`.
- **Broken optimistic prop toggle:** `app.js` queries `form.querySelector("button.ui-ticket-cell")`, missing
  `button.ui-market-btn`.
- **Error-styled success toasts:** `showToast()` hardcodes `border-danger bg-danger-soft text-danger-ink`, painting
  notification success messages red.
- **Unused pending class & silent forms:** `.ui-tap-pending` is defined in `input.css` but unused; forms outside the
  pick board and HTMX dialog triggers show no pending state before responses arrive.
- **Page-canvas contrast leaks:** `live-panel`, `pickem.html`, `recap.html`, and `research_bet.html` use `text-ink` or
  `text-ink-muted` directly on `bg-page`.

## Approach

### Before

```mermaid
flowchart TD
  subgraph Before["Before: Fragmented primitives & local feedback"]
    TPL["32 templates"]
    P1["price-chance / leg-review-inline /<br/>pick-market-btn-body / ui-odds"]
    C1["ui-ticket-cell vs ui-market-btn<br/>ad-hoc cards · 4 badge shapes<br/>5 filter bars · 4 chevrons"]
    JS1["app.js<br/>optimistic: ui-ticket-cell only<br/>showToast: danger-only<br/>no global pending or dialog focus"]
    TPL --> P1
    TPL --> C1
    TPL --> JS1
  end
```

### After

```mermaid
flowchart TD
  subgraph After["After: Shared grammar & global feedback layer"]
    CSS["input.css primitives<br/>ui-btn · ui-badge · ui-chip · ui-segmented<br/>ui-disclosure · ui-strip · 44px floor"]
    PART["partials.html canonical views<br/>unified pick cell + Hit chance pill<br/>unified Featured Shelf & badges"]
    JS2["app.js global layer<br/>toast tones · confirm pulse<br/>htmx pending · optimistic pick · focus"]
    TPL2["All 32 templates & 5 themes"]
    CSS --> TPL2
    PART --> TPL2
    JS2 --> TPL2
  end
```

### 1. Semantic component primitives (`web/tailwind/input.css`)

Add a small, theme-aware `@layer components` vocabulary that inherits all five theme tokens (`--surface`, `--accent`,
`--line`, `--danger`, `--positive`, and Almanac border/shadow overrides):

- **Buttons:** `.ui-btn` (base: `inline-flex items-center justify-center gap-1.5 rounded-lg font-semibold`, `min-h-11`
  on touch/mobile primary actions, consistent `:focus-visible` ring, active scale `0.98`), with variants
  `.ui-btn--primary`, `.ui-btn--secondary`, `.ui-btn--ghost`, `.ui-btn--danger`, and `.ui-btn--sm` (compact visual
  padding with `min-h-11` or expanded hit area where needed).
- **Badges:** `.ui-badge` (`rounded-md border px-1.5 py-0.5 text-2xs font-semibold` for metadata like `Draft`, scopes,
  and rules) and `.ui-badge--pill` (`rounded-full` reserved for semantic status/grade/chance pills).
- **Filter & segmented controls:** `.ui-chip` (44px touch-safe pill chip for filter strips) and `.ui-segmented`
  (`rounded-lg bg-surface-2 p-0.5` with one active style using `bg-accent text-accent-ink`).
- **Disclosures:** `.ui-disclosure-chevron` (single SVG or crisp rotated glyph transitioning `transform 160ms ease` on
  `details[open] > summary`) and smooth reveal styling for disclosure bodies (removing the hard snap where safe while
  keeping closed `<details>` bodies hidden from `html2canvas`).
- **Horizontal strips:** `.ui-strip` (`overflow-x-auto snap-x snap-proximity overscroll-x-contain` with subtle edge-fade
  mask cues on scrollable strips).
- **Contrast audit fix:** Replace every `text-ink` / `text-ink-muted` rendered directly on `bg-page` with
  `text-page-ink` / `text-page-muted`, and replace ad-hoc card divs (`pickem.html`, `pick-boost-bar`,
  `pick-detail-empty`) with `.ui-card`.

### 2. Unified price + Hit chance and pick surfaces (`web/templates/partials.html`)

- **One Hit chance + price grammar on pick surfaces:** Update `pick-market-btn-body` so Market Table prop buttons render
  Hit chance with the same `chance-{{.Review.Hit.Band}}` pill treatment (`leg-review-inline`) and `.ui-odds` badge used
  in `pick-ou-cell-body` and `pick-cell-body`. Keep `data-chance-pill` and `data-live-key` intact.
- **Unify pick cell surfaces:** Align `.ui-ticket-cell` and `.ui-market-btn` visual language (consistent radius/border
  or divided-cell treatment, consistent `good`/`fair`/`ripoff`/`picked` fill + accent rail, 44px minimum height, and
  bottom 2px chance meter) so Game Lines and Player Props on the same screen read as one system.
- **Unify Featured Shelf cards:** Migrate `BestFits` and `highlights-strip` cards onto the same `.ui-ticket-card`
  header/row structure and `.ui-btn--primary` `+ Add` button used by `QuickPicks`, `Finish`, and `Stack`, showing Hit
  chance in the same band-tinted pill beside the price.
- **Secondary book rows:** Format secondary-book lines under props using the same `price-chance` order and mono
  alignment so they read as a compact echo of the primary button rather than an unrelated style.

### 3. Global interaction feedback lifecycle (`web/static/app.js` + `web/tailwind/input.css`)

```mermaid
sequenceDiagram
  participant U as User tap
  participant EL as Trigger / Form
  participant JS as app.js global layer
  participant S as Go server

  U->>EL: Tap button / link / form
  EL->>JS: htmx:beforeRequest (< 16ms)
  JS->>EL: Apply .ui-tap-pending + aria-busy
  alt Pick button (ui-ticket-cell or ui-market-btn)
    JS->>EL: Optimistic picked state + checkmark
  end
  EL->>S: HTTP request
  S-->>JS: HTML swap (htmx:afterSwap)
  JS->>EL: Clear pending + trigger .ui-confirm-pulse
  alt Mutation with toast / dialog
    JS->>U: Success toast (role="status") or focus dialog
  else Network / server error
    JS->>EL: Revert optimistic state
    JS->>U: Error toast (role="alert")
  end
```

- **Pulse to confirm:**
  - Extend `showToast(message, tone = "error")` so `"error"` keeps `role="alert"` and
    `border-danger bg-danger-soft text-danger-ink` (preserving `TestAppJSHandlesFailedTapsAndToastsInSheets`), while
    `"success"` uses `role="status"` and `border-positive bg-positive-soft text-positive-ink`. Switch push/save
    confirmations in `app.js` to `"success"`.
  - Add `@keyframes ui-confirm-pulse` (short 420ms scale/ring confirmation, disabled under `prefers-reduced-motion`).
    Trigger it on `#pick-dock` when leg count changes and on swapped targets marked with `data-confirm-pulse` (profile
    book save, bankroll save, Pick-Em toggle, notification switch, group actions).
- **Doherty Threshold (< 400ms):**
  - Fix `app.js` optimistic pick lookup from `button.ui-ticket-cell` to `button.ui-ticket-cell, button.ui-market-btn`
    (and update `setOptimisticCellState` / `revertOptimisticCellState` to toggle the matching `--picked` class).
  - Add a global `htmx:beforeRequest` / `htmx:afterRequest` handler that applies `.ui-tap-pending` and
    `aria-busy="true"` to user-initiated HTMX forms, submit buttons, and dialog trigger buttons (excluding background
    refreshes via the existing `isUserTapOrWrite` helper), preventing double-submits and giving instant visual feedback
    before any network-backed sheet opens.
- **Expand the same element & Rubberband past the edge:**
  - Clamp `[data-term-tip-body]` horizontally inside the viewport on toggle so right-edge explainers never clip on 360px
    phones.
  - Add `overscroll-behavior: contain` to `dialog.leg-sheet` and scrollable drawers so inner scrolls never drag the
    background page.
  - Add smooth backdrop fade + sheet slide-up transition (`@starting-style` with graceful fallback, zero motion under
    `prefers-reduced-motion`) on `dialog.leg-sheet[open]`.
- **Stage the focus:**
  - Create one shared `openModalSheet(dialog, trigger)` / `closeModalSheet(dialog)` helper used by `openLegSheet`,
    `openSwapSheet`, `openDockSheet`, `openBetAddDialog`, `openWagerDialog`, and `openSandboxDrawer`: remembers the
    trigger (or a fallback selector if HTMX swapped it), moves focus to `[autofocus]`, first form input, or dialog
    heading (`tabindex="-1"`) on open, and restores focus cleanly on close.

### 4. Fitts's Law touch floor and Hick's Law control simplification

- **Fitts's Law (44px phone floor):**
  - Raise `--tab-bar-h` from `2.4375rem` (39px) to `2.75rem` (44px) so `.ui-tab-bar` meets 44px while `.ui-pick-dock`
    stays flush above it.
  - Expand header Back/Home links (`layout.html`), `.ui-ticket-cell` / `.ui-market-btn`, filter chips, toggle switches
    (via invisible hit-area padding on the `<label>`/`<button>`), and `help-bubble` (keep 16px visual circle inside a
    44px hit-area pseudo-element or padded inline-flex box where layout permits, minimum 36–44px without breaking inline
    line height) to eliminate mis-taps.
  - Separate destructive buttons (`Leave` vs `Reset link` in `groups.html`, `Discard` in `week.html`) visually with
    `.ui-btn--danger` and clear spacing (`gap-3` / push to opposite ends).
- **Hick's Law (pick-detail and slip-creation decluttering):**
  - On `pick-detail` (`partials.html`), keep the search bar and primary Market tabs visible, and fold the secondary
    `Team` + `Group` + `Sort` controls and `Good / Rip Off` key into a single compact `<details>` filter bar showing a
    one-line active summary (e.g. `Filters · Market · Popular ▾`, auto-highlighted when a non-default team/group/sort is
    active). Because it uses `<details><summary>`, it needs no new `data-track` name and preserves all existing
    `hx-get`, `hx-push-url`, and query-parameter tests.
  - On `slip.html`, group the 9+ form fields into 3 clearly headed sections inside the card (Basics, Mode & rules, Slate
    & members) so each decision chunk fits on a phone screen without visual overload.

## Verification

- **Automated suite:** `go generate ./... && golangci-lint run ./... && go test -short ./... && go test -race ./...`
  (covering `web/embed_test.go`, `internal/web/static_test.go`, `internal/web/template_price_guard_test.go`,
  `internal/web/engagement_templates_test.go`, `internal/web/layout_test.go`, and all pick/slip/pickem/bankroll tests).
- **New/updated behavioral tests:**
  - `web/embed_test.go`: verify compiled CSS includes `.ui-btn`, `.ui-badge`, `.ui-chip`, `.ui-segmented`,
    `.ui-confirm-pulse`, `.ui-tap-pending`, `overscroll-behavior: contain`, `--tab-bar-h: 2.75rem`, and
    `prefers-reduced-motion` rules across all five themes.
  - `internal/web/static_test.go`: verify `showToast` supports both `"error"` (`role="alert"`, danger tokens) and
    `"success"` (`role="status"`, positive tokens), verify optimistic pick toggle handles both `ui-ticket-cell` and
    `ui-market-btn`, verify global `.ui-tap-pending` wiring, and verify modal focus-management helper.
  - `internal/web/` template tests: verify `live-panel`, `pickem.html`, `recap.html`, and `research_bet.html` use
    `text-page-ink`/`text-page-muted` on `bg-page`; verify `pick-market-btn-body` renders `chance-*` pills consistently
    with `pick-ou-cell-body`; verify `pick-detail` progressive-disclosure filter strip preserves Team/Group/Sort links
    and URLs.
- **Phone-width manual walkthrough (360px across `paper-turf`, `redzone`, `almanac`, and a holiday theme):**
  - Pick Detail: confirm Game Lines, Passing/Rushing/Receiving Props, and Best Fits cards share one price + Hit chance
    grammar, secondary filters toggle cleanly without horizontal overflow, and tapping any prop button flips
    optimistically within one frame and pulses the dock.
  - Sheets & forms: open Pick Tray, Swap, Add Take, and Log Wager; confirm trigger shows immediate pending state,
    backdrop/sheet enter smoothly, focus lands inside the dialog and restores on close, inner scroll does not scroll the
    page behind it, and saving Profile/Bankroll/Pick-Em triggers a positive confirmation pulse/toast.
  - Contrast & targets: check Live, Pick-Em, Weekly Club Recap, and Research headers in Paper & Turf and Thanksgiving;
    confirm bottom tab bar and pick dock do not overlap.

## Risks

- **HTML/CSS test coupling:** Existing Go tests assert specific class names (e.g., `pick-line-group`,
  `data-chance-pill`, `data-value-pill`, `ui-ticket-cell`, `ui-market-btn`, and `showToast` danger classes).
  *Mitigation:* Keep existing structural hooks and data attributes intact, and update tests in the same vertical task
  whenever a class contract evolves.
- **360px wrapping regressions from 44px targets:** Raising padding on pick cells, chips, or the tab bar can cause
  horizontal overflow or push the pick dock out of alignment on small phones. *Mitigation:* Keep visual pill/chip widths
  compact while raising vertical height (`min-h-11`), update `--tab-bar-h` in lockstep with
  `TestLayoutStacksThePickDockAboveTheTabBar`, and verify at 360px across all themes.
- **Global `.ui-tap-pending` interfering with background refreshes or live SSE swaps:** Applying pending opacity to
  background `refresh-on-visible` or `board-updated` requests would flicker the page. *Mitigation:* Gate global pending
  states through the existing `isUserTapOrWrite(detail)` guard so background polls and SSE-driven refreshes stay
  invisible.
- **`html2canvas` screenshot overlap on `<details>`:** Changing disclosure hide rules could cause closed `<details>`
  content to paint during Recap/Share image capture. *Mitigation:* Keep
  `details:not([open]) > :not(summary) { display: none; }` and animate open transitions with `@starting-style` /
  keyframe reveal on `[open]` instead of `max-height` on closed nodes.

## TODO

### Phase 1: Fix contrast leaks and add shared visual primitives

Complexity: low (Local CSS token additions and targeted template class fixes following existing theme patterns.)

Risk: medium (Touches shared CSS tokens and four templates across five themes; compile tests catch token drift while
visual spacing needs phone-width verification.)

- [x] Fix dark-on-dark page-canvas contrast bugs (`text-ink`/`text-ink-muted` on `bg-page`) in `live-panel`,
      `pickem.html`, `recap.html`, and `research_bet.html`, replace ad-hoc card wrappers (`pickem.html`,
      `pick-boost-bar`, `pick-detail-empty`) with `.ui-card`, and add HTML tests asserting page-ink classes on those
      views.
- [x] Add shared semantic component classes (`.ui-btn` variants, `.ui-badge` / `.ui-badge--pill`, `.ui-chip`,
  `.ui-segmented`, `.ui-disclosure-chevron`, `.ui-strip`, and `:focus-visible` rings) to `web/tailwind/input.css`,
  regenerate `web/static/app.css`, and add compiled-CSS assertions in `web/embed_test.go`.

### Phase 2: Unify price + Hit chance and pick surfaces

Complexity: medium (Coordinates shared partials across Pick Detail, Featured Shelf, slips, Research, and secondary
screens while preserving HTMX targets, `data-live-key`, and `price-chance` guard tests.)

Risk: high (Modifies the primary pick-building surfaces where narrow-viewport wrapping and five-theme styling are only
partially covered by automated HTML tests.)

- [x] Unify price + Hit chance rendering across `pick-ou-cell-body`, `pick-cell-body`, `pick-market-btn-body`,
  `BestFits` cards, and secondary-book rows in `web/templates/partials.html` so Hit chance uses one band-tinted pill
  grammar and odds use one mono badge treatment, updating pick and price-chance tests to cover the unified markup.
- [x] Align `.ui-ticket-cell` and `.ui-market-btn` surface grammar and migrate `BestFits` and `highlights-strip` cards
      onto `.ui-ticket-card` + `.ui-btn--primary`, then standardize `Draft`/status badges and
      primary/secondary/destructive buttons across `pick.html`, `week.html`, `groups.html`, `bankroll.html`,
      `profile.html`, `pickem.html`, and `layout.html` with updated template tests.

### Phase 3: Global interaction feedback, pulses, and focus staging

Complexity: medium (Spans `web/static/app.js`, `web/tailwind/input.css`, and HTMX lifecycle hooks across forms, modals,
disclosures, and optimistic pick toggles without breaking failed-tap or live-flash contracts.)

Risk: high (Alters global HTMX pending states, optimistic pick behavior, and dialog focus flow across every screen,
where browser timing and focus behavior are only partially covered by static tests.)

- [x] Implement **Pulse to confirm** and **Doherty Threshold**: add `"success"` / `"error"` tone support to
      `showToast()` in `web/static/app.js`, add `.ui-confirm-pulse` on `#pick-dock` and `data-confirm-pulse` targets
      after mutations, extend optimistic pick toggle to match both `button.ui-ticket-cell` and `button.ui-market-btn`,
      and wire global `.ui-tap-pending` + `aria-busy` for user-initiated HTMX forms and modal triggers (gated by
      `isUserTapOrWrite`), with tests in `internal/web/static_test.go`.
- [x] Implement **Expand the same element**, **Rubberband past the edge**, and **Stage the focus**: add
      reduced-motion-safe disclosure/chevron transitions, viewport clamping for `[data-term-tip-body]` popovers,
      `overscroll-behavior: contain` and staged backdrop/sheet transitions on `dialog.leg-sheet`, `.ui-strip` snap +
      edge-fade cues on horizontal strips, and a shared modal focus open/restore helper in `web/static/app.js`, with
      tests in `internal/web/static_test.go` and `web/embed_test.go`.

### Phase 4: Fitts's Law touch floor and Hick's Law decluttering

Complexity: medium (Adjusts phone-width touch targets, bottom chrome stacking, and pick-detail/slip-creation structure
while preserving query-state persistence and `data-track` allowlist invariants.)

Risk: high (Changes primary navigation height `--tab-bar-h`, touch-target geometry, and pick-board filter layout on
360px phones where overlap or wrapping requires visual verification alongside layout tests.)

- [x] Enforce the 44px phone touch-target floor: raise `.ui-tab-bar` and `--tab-bar-h` to `2.75rem`, expand header
      Back/Home links, pick cells, filter chips, toggle switches, and inline `help-bubble` hit areas, separate
      destructive actions cleanly in `groups.html` and `week.html`, and update
      `TestLayoutStacksThePickDockAboveTheTabBar` and layout tests.
- [x] Apply Hick's Law on dense screens: collapse `pick-detail`'s secondary `Team`, `Group`, `Sort`, and price-key
      controls into a single `<details>` progressive-disclosure bar with an active-filter summary (preserving all HTMX
      links, `hx-push-url`, and query state), and group `slip.html` creation fields into three clear card sections
      without breaking `TestTemplatesMarkEveryButtonAndSavingControl` or pick-detail tests.

## Reviews

- [x] Phase 1 review: opencode@fireworks-ai/accounts/fireworks/models/minimax-m4
- [x] Phase 2 review: opencode@fireworks-ai/accounts/fireworks/models/minimax-m4
- [x] Phase 3 review: opencode@fireworks-ai/accounts/fireworks/models/minimax-m4
- [x] Phase 4 review: opencode@fireworks-ai/accounts/fireworks/models/minimax-m4
