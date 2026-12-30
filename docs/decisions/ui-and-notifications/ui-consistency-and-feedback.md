---
id: adr-ui-consistency-and-feedback
title: Unify UI components and interaction feedback
type: decision
summary: Standardize the app around one shared component grammar and one global interaction-feedback layer, applied across every screen in phases.
area: ui-and-notifications
touched:
    - internal/web
    - web
    - web/static
    - web/tailwind
    - web/templates
closed: "2026-12-30"
---

# Unify UI components and interaction feedback

## Context

The app's interface grew screen by screen without one shared visual and interaction contract. On a phone on Sunday, two
problems hit every user on every visit.

**The same information looks different across screens—and even on the same screen.** An audit across all 32 templates
shows:

- **Prices and Hit chance** appear in five competing styles. On the game pick screen alone, four appear together: plain
  text on Best Fits cards, full-bleed tinted cells with separate odds and Hit-chance pills on Game Lines, rounded
  buttons with plain muted percentages on player props, and tiny plain text for secondary books below them.
- **Cards, badges, buttons, filters, and disclosures** have drifted into parallel families: two pick-button systems on
  the same screen, three card layouts inside the same featured strip, four badge shapes (even the Draft badge changes
  shape between screens), five filter/tab bar styles, and four accordion toggle patterns.
- **Theme contrast leaks** put dark card ink directly on the dark page background on Live, Pick-Em, Weekly Club Recap,
  and Research, making headings and subtitles hard to read in Paper & Turf and holiday themes.

**Taps and loads give uneven or misleading feedback.**

- **Broken confirmation:** Success toasts reuse the red error banner style, and saving settings, logging bankroll
  entries, toggling Pick-Em choices, or adding picks gives no clear visual confirmation.
- **Slow or silent loads:** Instant press and shimmer feedback cover only the pick board and leg deletes. Tapping prop
  buttons in market tables misses optimistic pick state, HTMX-loaded sheets give no loading cue before snapping open,
  and settings, bankroll, group, and batch-add forms show no pending state while waiting on the server.
- **Tiny targets and crowded controls:** Primary phone controls sit below a 44px touch target—the bottom tab bar is
  38px, header back and home buttons are 30px, filter chips are 32px, toggle switches are 24px, and inline help triggers
  are 16px. On the game pick screen, up to seven stacked control layers sit above the first prop on a phone.
- **Abrupt motion and loose boundaries:** Disclosures snap open with no transition, bottom sheets have no overscroll
  containment or staged focus movement, and horizontal strips give no visual cue that more items sit off-screen.

## Goals and non-goals

**Why now:** Every recent feature added its own local markup and feedback hooks, compounding drift. Unifying the visual
grammar and interaction layer now makes the app faster to read in five seconds on a phone and gives future work one
system to build on.

**Goals:**

- **One visual grammar for recurring elements:** Standardize price + Hit chance display, selectable pick cells, cards,
  badges, buttons (primary, secondary, ghost, destructive), filter/tab bars, and disclosures across every screen and all
  five themes, and fix every page-canvas contrast bug. Every price continues to show its Hit chance as a percent.
- **Consistent tactile and loading feedback** built around seven interaction rules across the app:
  - *Pulse to confirm:* Distinct success and error toasts, a subtle confirmation pulse on the pick dock and mutated rows
    when actions succeed, and clear saved feedback on forms and toggles.
  - *Expand the same element:* Smooth in-place expand/collapse transitions for disclosures and drawers, viewport-safe
    inline explainers, and smooth sheet entrances.
  - *Rubberband past the edge:* Overscroll containment on sheets and drawers, plus snap points and edge-fade scroll
    affordances on horizontal strips.
  - *Stage the focus:* Staged backdrop and sheet reveal, explicit focus placement when opening dialogs, reliable focus
    restore on close, and consistent visible focus rings on interactive controls.
  - *Fitts's Law:* A 44px minimum touch target on phone for primary navigation, header actions, pick cells, filter
    chips, toggles, and inline help triggers, with clear spacing between safe and destructive actions.
  - *Hick's Law:* Trim the game pick screen's stacked control layers via progressive disclosure for secondary filters
    and calmer grouping on dense forms like slip creation.
  - *Doherty Threshold:* Perceived response under 400ms on every tap—universal pending/disabled states on HTMX forms and
    modal triggers, optimistic pick feedback on every pick button variant, and immediate loading states before
    network-backed sheets arrive.
- **Respect reduced motion:** Every animation and transition degrades cleanly when reduced motion is enabled.
- **Ship in independent phases:** Group the work into clean phases (contrast and shared primitives, pick-board
  unification, global feedback and motion layer, Fitts/Hick layout cleanup) so each phase verifies cleanly on phones.

**Non-goals:**

- Changing analyzer rules, Hit chance math, Price tag thresholds, Parlay grades, or paid odds API calls.
- Removing or redesigning the existing site themes, or introducing a client-side JavaScript framework.
- Adding new betting features, nudges to bet more, or blocking warnings.
- Pixel-perfect visual regression snapshots across every browser; phone-width verification across themes is sufficient.

## Decision

Standardize the app around one shared component grammar and one global interaction-feedback layer, applied across every
screen in phases.

### Before

```mermaid
flowchart TD
  SCREENS["Screens<br/>Pick · Slip · Live · Research · Record · Pick-Em · Bankroll"]
  V1["5 price + Hit chance styles<br/>2 pick cell systems · 4 badge shapes<br/>5 filter bars · 4 disclosure styles"]
  F1["Local feedback only<br/>Pick-board shimmer · error-styled toasts<br/>silent forms & modals · sub-44px targets"]
  SCREENS --> V1
  SCREENS --> F1
```

### After

```mermaid
flowchart TD
  SCREENS["All screens & themes"]
  COMP["NEW: Unified component grammar<br/>1 price + Hit chance · 1 pick cell<br/>shared cards, badges, buttons, filters"]
  UX["NEW: Global interaction layer<br/>pulse · in-place expand · overscroll<br/>staged focus · 44px · calmer · <400ms"]
  SCREENS --> COMP
  SCREENS --> UX
```

A single shared visual grammar plus a global HTMX/CSS interaction layer beats patching individual screens one by one,
because per-screen fixes are what created five price displays and silent forms in the first place. Keeping plain
server-rendered HTML, CSS primitives, and lightweight progressive enhancement beats adopting a frontend framework, which
would add build complexity and break the app's single-binary simplicity.

Complexity is medium because unifying shared visual primitives and global interaction hooks spans every screen, all five
themes, and existing HTMX swap and live-update contracts without changing backend behavior. Risk is high because changes
affect every user-facing screen and DOM interaction on phones, where layout, contrast, focus, and timing bugs are only
partially caught by automated server tests.

## Overview

### Before

```mermaid
flowchart TD
  subgraph Before["Before"]
    TPL["32 templates styled screen by screen"]
    V1["5 price + Hit chance styles<br/>2 pick-cell systems · 4 badge shapes<br/>ad-hoc cards, filters, chevrons"]
    LEAK["Card ink on the dark page canvas<br/>Live · Pick-Em · Recap · Research"]
    JS1["Feedback local to a few screens<br/>optimistic state on one pick-cell type<br/>danger-styled success toasts<br/>no pending state · no dialog focus"]
    TOUCH["Sub-44px primary targets<br/>38px tab bar · 30px header links · 24px switches"]
    TPL --> V1
    TPL --> LEAK
    TPL --> JS1
    TPL --> TOUCH
  end
```

### After

```mermaid
flowchart TD
  subgraph After["After"]
    CSS["Shared component layer in input.css<br/>ui-btn · ui-badge · ui-chip · ui-segmented<br/>ui-disclosure · ui-strip · ui-card · 44px floor"]
    PART["Canonical partials<br/>one Hit chance pill + one ui-odds badge<br/>one pick surface for cells and market buttons<br/>ticket-card shelf and highlights cards"]
    JS2["Global interaction layer in app.js<br/>toast tones · confirm pulse · pending state<br/>optimistic picks on both surfaces<br/>staged sheets · one modal focus lifecycle"]
    CALM["Calmer dense screens<br/>collapsed pick-detail filters · three slip sections"]
    ALL["Every screen and all five themes<br/>reduced motion respected"]
    CSS --> ALL
    PART --> ALL
    JS2 --> ALL
    CALM --> ALL
  end
```

## Consequences

- **Easier:** One place to change how a control looks or behaves. A new screen gets consistent buttons, badges, chips, and
  disclosures by using the shared primitives, and it gets pending state, confirmation pulses, and staged dialog focus
  by routing through the one interaction layer.
- **Easier:** Price and Hit chance read the same everywhere, so a user learns the pair once. The price guard still
  requires a chance beside every price, and hidden-chance rows keep their reasoned allowlist entries.
- **Easier:** Page-canvas contrast is now a tested contract. Rendered-HTML tests fail if card ink returns to the page
  background on Live, Pick-Em, Recap, or Research.
- **Harder:** CSS ordering carries meaning. `.ui-badge` must stay ahead of the semantic `.chance-*`, `.badge-*`, and
  `.grade-*` rules so semantic colors win; the pick dock's tab-bar offset and the `prefers-reduced-motion` block must
  stay unlayered (or after the unlayered HTMX tap rules) or utility classes silently beat them.
- **Harder:** The interaction layer is global, so it is gated. Pending state runs only for user-initiated requests and
  skips type-ahead triggers; background refreshes and live swaps must stay out of it or pages flicker.
- **Harder:** Shared grammar is pinned by compiled-CSS and template tests. Migrating another template onto
  `.ui-badge` / `.ui-btn` / `.ui-chip` / `.ui-segmented` means extending the shared assertions rather than adding
  one-off checks.
- **Harder:** The pick-board game shelf sits close to its 150 KB page-size ceiling, so per-row markup cannot grow for
  free.
- **Revisit:** Confirmation pulses on screens that answer with `HX-Redirect` (profile save, member active toggle) can be
  cut short by the navigation.
- **Revisit:** Inline `Why?` and term-tip disclosures stay below 44px because their inline line height cannot grow
  without breaking text flow.
- **Revisit:** The pick board renders no tab bar, so its dock sits flush to the bottom while pages with both stack the
  dock above the bar.

## Alternatives considered

- **Per-screen CSS patches.** Rejected because per-screen fixes are what produced five price displays and silent forms.
  A shared component layer plus one interaction layer fixes the cause.
- **A client-side JavaScript framework.** Rejected: it adds build complexity and breaks the single-binary,
  server-rendered stack. CSS primitives plus progressive enhancement in one script cover the same feedback needs.
- **Animating closed `<details>` with `max-height`.** Rejected to keep closed disclosure bodies `display: none` for
  html2canvas recap and share capture. The reveal fade applies to open bodies only.
- **A CSS-only edge fade on every horizontal strip.** Rejected because a strip whose items fit still faded its first
  and last half rem. The fade now keys off a `data-strip-scrollable` attribute that the script sets and clears after
  measuring, and re-measures on swaps, out-of-band swaps, settles, and disclosure toggles.
- **Axis-wide overscroll containment on strips.** Rejected after it blocked vertical page scroll over chip strips on
  phones; strips keep horizontal containment only.
- **Pixel-perfect visual regression snapshots across browsers.** Out of scope. Phone-width walkthroughs across themes
  plus HTML and CSS contract tests were the bar.
- **Restarting the site themes or adding new tokens.** Out of scope. The primitives bind the existing five themes'
  tokens, including Almanac ink borders and RedZone tight radii.

## Implementation notes

- The design assumed a `.ui-tab-bar`, a `--tab-bar-h` token, and a dock-stacking test already existed. None did. They
  were created, and the dock offset lives in an unlayered `body:has(.ui-tab-bar)` rule that also resets the dock's own
  safe-area padding so the inset is not counted twice.
- The design assumed the QuickPicks, Finish, and Stack shelf actions already used the primary button. They still had
  ad-hoc accent buttons and were migrated in the same pass.
- Confirmation pulses need a swapped target or an `afterRequest` fallback. Profile saves and member active toggles
  navigate with `HX-Redirect`, and group actions use `hx-swap="none"`, so both lean on the fallback path.
- Focus restore after an HTMX swap depends on a derived fallback selector (`data-modal-return`, element id, hx verb, or
  `data-track`). A swapped trigger carrying none of those loses focus restore.
- `openModalSheet` is the only `showModal()` call site; a new dialog must route through it and pass its trigger. Sheet
  bodies clear on `transitionend` with a 220ms fallback so exit animations show real content.
- `.ui-ticket-card` clips overflow, so popovers or disclosures added inside BestFits or highlights cards must render
  outside the card or relax that overflow.
- The pending handler is registered after the optimistic pick handlers so the optimistic class snapshot never captures
  `ui-tap-pending`; type-ahead triggers (`input`, `keyup`, `keydown`, `search`) are skipped so search stays tappable.
- Term-tip clamping assumes the base `[data-term-tip-body] { left: 0 }` anchor, and `.ui-strip` fades 0.5rem from the
  first pixel, so edge items need horizontal padding to render at full opacity.
- Split-line rows carry both a price-only and a full price-plus-chance field; the compact badge variant stays for the
  page-size budget alongside the fuller secondary row.
- The pick-detail filter disclosure reopens across swaps through `data-keep-open="detail-filters"`, and its summary and
  highlight are derived from applied query state with a label fallback. Its defaults (`tf=""`, `group=category`,
  `sort=popular`) must change with the board defaults.
- Backend behavior is untouched: routes, analyzer rules, Hit chance math, and paid odds calls did not change.

## Follow-ups

- Make profile book save and member active toggle swap content instead of answering with `HX-Redirect`, so the
  confirmation pulse lands after the write.
- Give every dialog trigger an explicit focus-return hook (`data-modal-return`) so focus restore survives the HTMX swaps
  that replace the opener.
- Write a living doc for the shared UI contract: the component primitives, the interaction-layer hooks, and the CSS
  ordering invariants, and add the new component classes to the semantic theme token list in `docs/reference/routes.md`.
- Trim pick-board game-shelf per-row markup to restore headroom under the 150 KB page-size ceiling.
- Give inline term-tip and help disclosures a 44px hit area on touch without breaking inline text flow.
