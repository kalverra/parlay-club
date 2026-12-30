# Close-out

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
