---
slug: slim-bottom-nav
status: proposed
created: 2026-12-30
summary: Cut the bottom navigation bar from six tabs to three core parlay destinations (Week, Live, Build), move Record and Pick-Em into group and week views, and cap bottom-bar items at five.
complexity: medium
risk: medium
area: ui-and-notifications
---

# Slim bottom navigation bar

## Context

The bottom navigation bar holds six text-only tabs: Groups, This week, Live, Pick-Em, Build, and Record. On a 375px
phone screen, each item gets roughly 62px of width, leaving little breathing room and forcing a two-word label ("This
week") beside five one-word labels. Groups is a switcher rather than a daily destination, and Record is already scoped
to one group at a time.

## Goals and non-goals

**Why now:** We are tightening the phone-first layout so primary Sunday actions are faster to scan and tap with one
thumb.

**Goals:**

- Cut the bottom bar from six items to three one-word tabs: **Week**, **Live**, and **Build**.
- Keep **Groups** reachable from the top header switcher and home link.
- Move **Record** inside each group's page so group history sits beside group management.
- Move **Pick-Em** inside **Week** (or note during acceptance if **Pick-Em** should stay as a fourth bottom-bar tab).
- Enforce a hard maximum of five bottom-bar items in automated tests so navigation cannot quietly bloat again.

**Non-goals:**

- Deleting or rewriting the Record Book or Pick-Em features themselves.
- Breaking existing deep links or bookmarks to `/record` or `/pickem`.
- Redesigning the top header chrome beyond keeping group switching easy to reach.

## Decision

Narrow the bottom bar to the three core Sunday parlay modes (**Week**, **Live**, **Build**), relocate **Groups** to the
header, place **Record** inside each group's page, and place **Pick-Em** inside **Week**. Keep existing URLs working so
bookmarks and shared links do not break.

### Before

```mermaid
flowchart TD
  BAR["Bottom bar (6 tabs)"] --> G["Groups"]
  BAR --> W["This week"]
  BAR --> L["Live"]
  BAR --> P["Pick-Em"]
  BAR --> B["Build"]
  BAR --> R["Record"]
```

### After

```mermaid
flowchart TD
  HEADER["Top header"] --> G["Groups switcher"]
  BAR["Bottom bar (3 tabs, max 5)"] --> W["Week"]
  BAR --> L["Live"]
  BAR --> B["Build"]
  W --> P["Pick-Em"]
  G --> R["Record Book (per group)"]
```

**Why this beats alternatives:** Keeping all six tabs violates mobile usability limits and keeps crowding narrow phones.
Simply trimming labels without moving destinations still leaves too many competing choices at the top level.

**Complexity (`medium`):** This coordinates global navigation layout, active-tab highlighting, moving entry links for
Record and Pick-Em into group and week views, and keeping existing route links and tests consistent.

**Risk (`medium`):** Changing the shared bottom bar touches every authenticated page and updates navigation links and
back-links across multiple screens, where server-rendered tests catch broken links but cannot verify thumb comfort on
every phone width.

**Philosophy check:** Fewer, clearer tabs make the app easier to use on a phone on Sunday without adding pressure to bet
more or changing how odds and hit chances appear. It introduces no new gambling terms or claims about beating Vegas.
