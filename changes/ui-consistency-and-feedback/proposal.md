---
slug: ui-consistency-and-feedback
status: implementing
created: "2026-12-30"
accepted_by:
    - Adam Hamrick
accepted_at: "2026-12-30T12:33:05Z"
area: ui-and-notifications
complexity: medium
risk: high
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
