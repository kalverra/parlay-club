---
slug: ui-consistency-and-feedback
run: 20261230-123541-ui-consistency-and-feedback
outcome: done
generated: 2026-12-30T13:29:12Z
---

# Run summary: ui-consistency-and-feedback

## Outcome

- Status: done
- Branch: ui-consistency-and-feedback
- Close-out: written
- Close: pending
- Final verdict: no final review

## Totals

- Tasks: 8 of 8
- Phases: 4
- Checkpoints: 14
- Duration: 52m27s
- Cost: $2.96
- Fresh input tokens: 2468984
- Cache read tokens: 84292480
- Cache write tokens: 0
- Output tokens: 556038

| Model | Tokens | Cost |
| --- | ---: | ---: |
| fireworks-ai/accounts/fireworks/models/minimax-m4 | 25246245 | $2.27 |
| fireworks-ai/accounts/fireworks/models/deepseek-v4p1-flash-1214 | 62071257 | $0.68 |

## Where the time went

| Bucket | Time | Share |
| --- | ---: | ---: |
| Worker model | 22m47s | 43% |
| Worker commands | 4m37s | 9% |
| Worker other | 1m36s | 3% |
| Gate checks | 2m15s | 4% |
| Review | 21m9s | 40% |
| Other | 4s | 0% |

Slowest commands:

| Command | Kind | Count | Time |
| --- | --- | ---: | ---: |
| `good-vibes verify generate && good-vibes verify lint && good-vibes verify test` | other | 2 | 28s |
| `good-vibes verify test` | other | 4 | 21s |
| `go test -short ./internal/web ./web` | test | 4 | 18s |
| `go test -short ./...` | test | 2 | 18s |
| `go test -short ./web ./internal/web` | test | 3 | 16s |

Duplicate work:

- `go test -short ./...`: 2 runs, 18s; the gate ran `test` 10 times, 1m9s.
- `go generate ./...`: 5 runs, 3s; the gate ran `generate` 9 times, 5s.
## Phases

### Phase 1: Fix contrast leaks and add shared visual primitives

Tasks:

- [x] Fix dark-on-dark page-canvas contrast bugs (`text-ink`/`text-ink-muted` on `bg-page`) in `live-panel`, `pickem.html`, `recap.html`, and `research_bet.html`, replace ad-hoc card wrappers (`pickem.html`, `pick-boost-bar`, `pick-detail-empty`) with `.ui-card`, and add HTML tests asserting page-ink classes on those views.
- [x] Add shared semantic component classes (`.ui-btn` variants, `.ui-badge` / `.ui-badge--pill`, `.ui-chip`, `.ui-segmented`, `.ui-disclosure-chevron`, `.ui-strip`, and `:focus-visible` rings) to `web/tailwind/input.css`, regenerate `web/static/app.css`, and add compiled-CSS assertions in `web/embed_test.go`.

Phase totals: 4 checkpoints, 8m29s, $0.45, 9624673 input / 81020 output / 9162958 cache read / 0 cache write tokens

Checkpoints: task-1, task-2, phase-1-review-2, phase-1-review-3 Review fixes: 2 Integration checks: 0

#### Done

### Task 1: Fix dark-on-dark page-canvas contrast bugs (`text-ink`/`text-ink-muted` on `bg-page`)…

- Switched page-canvas text in `pickem.html`, `recap.html` (including `#recap-share-card`), `research_bet.html` section headings, and `live-panel` in `partials.html` from `text-ink`/`text-ink-muted`/`text-ink-subtle` to `text-page-ink`/`text-page-muted`.
- Replaced ad-hoc card wrappers in `pickem.html` (`pickem-to-slip` banner), `pick-boost-bar`, and `pick-detail-empty` with `.ui-card`.
- Added `internal/web/contrast_test.go` with rendered HTML tests asserting page ink classes on the four views and `.ui-card` usage on the three wrappers.
- Regenerated CSS with `go generate ./...`; `go test -short ./...` passes.

### Task 2: Add shared semantic component classes (`.ui-btn` variants, `.ui-badge` /…

- Added `.ui-btn` with `--primary`, `--secondary`, `--ghost`, `--danger`, and `--sm` variants to `web/tailwind/input.css`, all driven by existing theme tokens with Almanac ink-border/shadow and RedZone tight-radius overrides and a 44px minimum height.
- Added `.ui-badge` / `.ui-badge--pill`, `.ui-chip` (active/pressed states, 44px floor), `.ui-segmented` (active accent state, 44px child targets), `.ui-disclosure-chevron` + `.ui-disclosure-body` with reduced-motion overrides, and `.ui-strip` with scroll snap, overscroll containment, hidden scrollbars, and edge-fade masking.
- Added shared `:focus-visible` outlines for buttons, chips, and segmented controls, plus active scale feedback.
- Regenerated `web/static/app.css` via `go generate ./...`.
- Added `TestSharedComponentClassesCompiled` in `web/embed_test.go` asserting source and compiled CSS classes, focus rings, disclosure/strip behavior, theme-token bindings, theme overrides, reduced motion, and theme token availability across all five themes.

### Phase review fix

- Moved the `prefers-reduced-motion` block after the HTMX tap rules and added `a[hx-get]` / `button[hx-*]` selectors so reduced motion disables their transition and active transform.
- Wired `syncStripOverflow` into `htmx:oobAfterSwap`, `htmx:afterSettle`, and a capture-phase `toggle` listener for `<details>`, and skipped zero-width strips so hidden strips are not marked early.
- Added `TestAppJSSyncsOverflowingStrips` to pin the load, swap, out-of-band swap, and disclosure paths plus setting and clearing `data-strip-scrollable`.

### Phase 2: Unify price + Hit chance and pick surfaces

Tasks:

- [x] Unify price + Hit chance rendering across `pick-ou-cell-body`, `pick-cell-body`, `pick-market-btn-body`, `BestFits` cards, and secondary-book rows in `web/templates/partials.html` so Hit chance uses one band-tinted pill grammar and odds use one mono badge treatment, updating pick and price-chance tests to cover the unified markup.
- [x] Align `.ui-ticket-cell` and `.ui-market-btn` surface grammar and migrate `BestFits` and `highlights-strip` cards onto `.ui-ticket-card` + `.ui-btn--primary`, then standardize `Draft`/status badges and primary/secondary/destructive buttons across `pick.html`, `week.html`, `groups.html`, `bankroll.html`, `profile.html`, `pickem.html`, and `layout.html` with updated template tests.

Phase totals: 4 checkpoints, 15m29s, $0.74, 31043264 input / 173502 output / 30379316 cache read / 0 cache write tokens

Checkpoints: task-3, task-4, phase-2-review-2, phase-2-review-3 Review fixes: 2 Integration checks: 0

#### Done

### Task 3: Unify price + Hit chance rendering across `pick-ou-cell-body`, `pick-cell-body`…

- Added a shared `hit-chance-pill` partial (`ui-badge ui-badge--pill chance-*`) and routed `leg-review-inline`, `leg-review-pills`, pick cells, Market Table prop buttons, BestFits cards, and secondary-book prop rows through it.
- Updated `pick-market-btn-body` to render the band-tinted chance pill beside the shared `.ui-odds` badge, while `BestFitCardView`/`FeaturedFitCardView` now carry `Review` and render the same pill + `.ui-odds` pair.
- Updated split-line secondary-book rows (`split-line-subtle`) to echo the primary button with chance pill then mono `.ui-odds` price, while keeping the compact `split-line-badge` markup intact for the page-size budget.
- Kept the 12px mono chance floor by moving `font-mono`/`tabular-nums` typography onto the shared `.chance-*` rules.
- Updated pick, featured-shelf, and price-guard tests to assert the unified pill and odds markup and to allowlist the new hidden-chance view builders.

### Task 4: Align `.ui-ticket-cell` and `.ui-market-btn` surface grammar and migrate `BestFits` and…

- Aligned `.ui-ticket-cell` and `.ui-market-btn` on one surface grammar: shared 44px minimum height, fill/rail states (`fair`, `good`, `ripoff`, `picked`), and the existing bottom 2px chance meter; extended `web/embed_test.go` coverage for the compiled classes and shared selectors.
- Migrated BestFits cards and the highlights strip onto `.ui-ticket-card` header/row structure with `.ui-btn--primary` / `.ui-btn--secondary` actions, and switched shelf risk and highlight risk/target controls to `.ui-segmented`.
- Standardized Draft/status badges and primary, secondary, and destructive buttons across `pick.html`, `week.html`, `groups.html`, `bankroll.html`, `profile.html`, `pickem.html`, and `layout.html`.
- Added `internal/web/template_components_test.go` and updated the shelf, highlights, and CSS tests to lock in the shared components; regenerated `web/static/app.css`.

### Phase review fix

- Renamed the CSS test helper `sharedCSSTRule` to `sharedCSSRule` at its definition and call site in `web/embed_test.go`.

### Phase 3: Global interaction feedback, pulses, and focus staging

Tasks:

- [x] Implement **Pulse to confirm** and **Doherty Threshold**: add `"success"` / `"error"` tone support to `showToast()` in `web/static/app.js`, add `.ui-confirm-pulse` on `#pick-dock` and `data-confirm-pulse` targets after mutations, extend optimistic pick toggle to match both `button.ui-ticket-cell` and `button.ui-market-btn`, and wire global `.ui-tap-pending` + `aria-busy` for user-initiated HTMX forms and modal triggers (gated by `isUserTapOrWrite`), with tests in `internal/web/static_test.go`.
- [x] Implement **Expand the same element**, **Rubberband past the edge**, and **Stage the focus**: add reduced-motion-safe disclosure/chevron transitions, viewport clamping for `[data-term-tip-body]` popovers, `overscroll-behavior: contain` and staged backdrop/sheet transitions on `dialog.leg-sheet`, `.ui-strip` snap + edge-fade cues on horizontal strips, and a shared modal focus open/restore helper in `web/static/app.js`, with tests in `internal/web/static_test.go` and `web/embed_test.go`.

Phase totals: 3 checkpoints, 18m1s, $1.26, 29306869 input / 198261 output / 28534978 cache read / 0 cache write tokens

Checkpoints: task-5, task-6, phase-3-review-2 Review fixes: 1 Integration checks: 0

#### Done

### Task 5: Implement **Pulse to confirm** and **Doherty Threshold**: add `"success"` / `"error"`…

- Extended `showToast(message, tone = "error")` with `"success"` (`role="status"`, positive tokens) and `"error"` (`role="alert"`, danger tokens) support, switched push confirmations to `"success"`, and covered both tones in `internal/web/static_test.go`.
- Added `@keyframes ui-confirm-pulse` / `.ui-confirm-pulse` (420ms scale/ring, disabled under `prefers-reduced-motion`) and wired `app.js` to pulse `#pick-dock` when `data-dock-picked` changes and `[data-confirm-pulse]` targets after successful user mutations, including an afterRequest fallback for `hx-swap="none"` actions.
- Marked profile content, bankroll content, Pick-Em cards, notification switches, and group/header group actions with `data-confirm-pulse`, and added `data-dock-picked` to the pick dock.
- Extended optimistic pick selection to both `button.ui-ticket-cell` and `button.ui-market-btn`, with matching `--picked` / `--good` / `--fair` / `--ripoff` class handling and sibling lookup.
- Added global `htmx:beforeRequest` / `htmx:afterRequest` pending feedback that applies `.ui-tap-pending` and `aria-busy="true"` to user-initiated forms, submit buttons, and dialog trigger buttons gated by `isUserTapOrWrite`, blocks repeat submits while pending, and clears state on response; regenerated `web/static/app.css` and extended `web/embed_test.go`.

### Task 6: Implement **Expand the same element**, **Rubberband past the edge**, and **Stage the…

- Added reduced-motion-safe disclosure chevrons via the shared `.ui-disclosure-chevron`/`.ui-disclosure-body` classes, including an `[aria-expanded="true"]` rotation rule and migrated all ad-hoc `group-open:rotate-180` chevrons onto the shared transition.
- Clamped `[data-term-tip-body]` popovers inside the viewport on open, close, and resize so right-edge explainers stay readable at 360px.
- Added `overscroll-behavior: contain` to `dialog.leg-sheet` (and its descendants) plus a staged backdrop fade and sheet slide-up using `@starting-style`, with a trailing `prefers-reduced-motion` override that disables both transitions.
- Adopted `.ui-strip` snap and edge-fade cues on horizontal strips (featured shelf, Markets tabs, signal/window filters, chart leg compare strip, sibling switchers, and Pick-Em week nav) while keeping the existing `overflow-x-auto` hooks.
- Added shared `openModalSheet(dialog, trigger)` / `closeModalSheet(dialog)` focus lifecycle helpers and routed all modal dialogs through them: opens focus `[autofocus]`, the first visible form field, or a `tabindex="-1"` heading, and closes restore the opener or a stable fallback selector; extended `internal/web/static_test.go` and `web/embed_test.go` with coverage.

### Phase review fix

- Moved the interaction-feedback state declarations above the ready-state bootstrap so initial `syncPickDockPulse(document)` no longer hits the temporal dead zone.
- Skipped pending-state marking for type-ahead `input`, `keyup`, `keydown`, and `search` triggers so search and filter controls stay tappable while requests run.
- Removed axis-wide `overscroll-behavior: contain` from `.ui-strip`, keeping only horizontal containment, and pinned the compiled CSS expectation to x-only.
- Added `shrink-0` to the inner `w-max` rows inside the signal filters, window filters, and Markets strips so chips scroll instead of shrinking on phones.
- Deferred sheet body cleanup until the close transition ends (with a 220ms fallback) and rewrote `TestTemplatesMarkConfirmPulseTargets` to match opening tags independent of whitespace and attribute order.

### Phase 4: Fitts's Law touch floor and Hick's Law decluttering

Tasks:

- [x] Enforce the 44px phone touch-target floor: raise `.ui-tab-bar` and `--tab-bar-h` to `2.75rem`, expand header Back/Home links, pick cells, filter chips, toggle switches, and inline `help-bubble` hit areas, separate destructive actions cleanly in `groups.html` and `week.html`, and update `TestLayoutStacksThePickDockAboveTheTabBar` and layout tests.
- [x] Apply Hick's Law on dense screens: collapse `pick-detail`'s secondary `Team`, `Group`, `Sort`, and price-key controls into a single `<details>` progressive-disclosure bar with an active-filter summary (preserving all HTMX links, `hx-push-url`, and query state), and group `slip.html` creation fields into three clear card sections without breaking `TestTemplatesMarkEveryButtonAndSavingControl` or pick-detail tests.

Phase totals: 3 checkpoints, 9m8s, $0.41, 16062338 input / 95155 output / 15533756 cache read / 0 cache write tokens

Checkpoints: task-7, task-8, phase-4-review-2 Review fixes: 1 Integration checks: 0

#### Done

### Task 7: Enforce the 44px phone touch-target floor: raise `.ui-tab-bar` and `--tab-bar-h` to…

- Added `--tab-bar-h: 2.75rem`, `.ui-tab-bar`, and `.ui-pick-dock` stacking so the bottom tab bar meets the 44px floor and the pick dock sits above it when both are present; expanded header Back/Home, group switcher, avatar, and bankroll header targets to 44px.
- Raised pick-board and pick-detail filter chips, tab chips, sort links, back/refresh links, disclosure headers, boost chips, and add/remove controls to `min-h-11`, and moved research toggles onto `.ui-segmented`.
- Added invisible 44px hit areas for inline `help-bubble` anchors (`.ui-help-bubble::after`) and notification/member toggles (`.ui-switch::after`), plus slip preset chips and research details summaries.
- Separated destructive actions with spacing and opposite alignment: `Reset link` vs `Leave` in `groups.html`, and `Resume draft` vs `Discard` in `week.html`.
- Updated pick/layout/template tests and added compiled CSS assertions for the tab-bar token, dock offset, touch-floor hit areas, and 44px pick cells.

### Task 8: Apply Hick's Law on dense screens: collapse `pick-detail`'s secondary `Team`, `Group`…

- Collapsed `pick-detail`'s `Team`, `Group`, `Sort`, and price-key controls into one `<details data-detail-filters data-keep-open="detail-filters">` bar whose summary shows the active filters (`Filters · Market · Popular`) and highlights when a non-default team, grouping, or sort is selected.
- Added `FiltersSummary` and `FiltersActive` to `PickDetailView`, computed in `detailFilterSummary`, without changing any link hrefs, `hx-get`, `hx-push-url`, or `hx-indicator` attributes.
- Split the `slip.html` creation form into three headed fieldsets (`data-slip-section="basics"`, `"mode"`, `"slate"`): Basics, Mode & rules, and Slate & members, and moved the Create slip button onto `.ui-btn ui-btn--primary`.
- Added tests asserting the collapsed filter bar, active summary/highlight, preserved links, and the three slip-creation sections (including the solo-group layout).

### Phase review fix

- Removed `bottom-0` from the pick dock markup, added a `.ui-pick-dock { bottom: 0 }` component rule, and moved the `body:has(.ui-tab-bar) .ui-pick-dock` offset rule outside `@layer components` so it beats utility classes; it also resets the dock's own `padding-bottom` so the safe-area inset is not counted twice.
- Derived `detailFilterSummary` parts and the active highlight from the applied `model.Team`, `model.GroupBy`, and `model.Sort` state, looking up labels from the chip lists with a fallback, so the summary always names applied filters even when a chip is hidden.
- Tightened `TestLayoutStacksThePickDockAboveTheTabBar` to require every rendered tab link, assert the dock opening tag no longer carries `bottom-0`, and added CSS assertions plus a locked-slip regression test for the filter summary.

## Final gate

- Rounds used: 0; verify failures: 0
- Final verify: passed
- Open issues: none

## Ship

- Sync: none
- Recipe: ask
