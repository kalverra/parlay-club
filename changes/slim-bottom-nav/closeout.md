# Close-out

## Overview

The bottom bar now carries three icon-and-label tabs (**Week**, **Live**, **Build**), while the top header group switcher renders for every signed-in user. Pick-Em and Record Book moved into the Week hierarchy with back arrows, and every group card on `/groups` links straight to that group's Week and Record Book.

### Before

```mermaid
flowchart TD
  HDR["Top header<br/>(group menu only for 2+ groups)"]
  BAR["Bottom bar (6 text-only tabs)"] --> G["Groups"]
  BAR --> W["This week"]
  BAR --> L["Live"]
  BAR --> P["Pick-Em (no back arrow)"]
  BAR --> B["Build"]
  BAR --> R["Record (no back arrow)"]
  GROUPS["/groups cards"] -->|"manage only"| NONE["No Week or Record Book links"]
```

### After

```mermaid
flowchart TD
  HDR["Top header<br/>(group switcher for 1+ groups)"] --> G["Switch / Active group<br/>Manage groups"]
  BAR["Bottom bar (3 icon+label tabs, max 5)"] --> W["Week"]
  BAR --> L["Live"]
  BAR --> B["Build"]
  W --> P["Pick-Em (Week tab active, back to Week)"]
  W --> R["Record Book (back to Week)"]
  G --> GROUPS["/groups cards"]
  GROUPS -->|"Week link"| W
  GROUPS -->|"GET /groups/{id}/record"| R
```

## Consequences

- **Easier:** One-thumb scanning on a 375px phone is clearer with three one-word tabs and an icon plus active accent rail; single-group users reach group management from any screen instead of a dead end; Pick-Em and Record Book each have one obvious parent in Week, with back arrows and trail behavior that return cleanly; opening a group's Record Book from `/groups` switches the active group in one tap.
- **Harder:** Adding a bottom tab now touches both the `navTabs` icon name and a matching `tab-icon-*` template block in `layout.html`; screens whose retired tab is no longer in the bar deliberately render with no active tab, which future route work must account for.
- **Revisit:** Whether `/record` should eventually get its own highlightable tab or stay an unhighlighted inner screen; and whether the single-group switcher popover, which shows a direct Week link instead of a switch form, needs more than the Active badge and Manage groups link once group creation gets more traffic.

## Alternatives considered

- **Keep all six tabs** — rejected because each tab gets roughly 62px on a 375px phone, crowding labels and splitting attention across infrequent destinations.
- **Make Pick-Em a fourth bottom tab** — rejected because it duplicates the prominent summary card already on Week and is a once-a-week ritual, diluting the three core Sunday parlay modes.
- **Hide the group switcher for single-group users** — rejected because removing the Groups tab would strand solo users from creating or joining groups.
- **Replace the single-group Week link with the full `POST /groups/switch` form** — rejected during implementation; with one group there is nothing to switch to, so the popover links directly to the active Week page and keeps Manage groups one tap away.

## Implementation notes

- The planned phone header spacing changes (`ml-auto` wrapper, tighter gap and padding) were already on the base branch and already guarded by tests, so that part of the design shipped as-is with no code change.
- `week.html` already rendered its Group Record card link unconditionally, even before any slips settle; the phase added a regression assertion instead of a template change.
- Tab icons are owned by a new `NavTab.Icon` field (`calendar`, `signal`, `build`) matched to `{{define}}` blocks in `layout.html`; keying icons off raw tab literals would silently drop a glyph when a tab is renamed.
- The max-5 bar cap is enforced by a package-internal test in `internal/web/page_internal_test.go` because `maxNavTabs` stays unexported.
- `GET /groups/{id}/record` returns 404 for non-members and invalid IDs without setting the group cookie, and answers HTMX requests with `HX-Redirect` through the shared group redirect helper.
- `docs/reference/routes.md`'s line budget rose from 910 to 920 to carry the new navigation and redirect rules.
- `screenNames["/groups/{id}/week"]` remains "This week" in engagement code so existing metrics do not split.

## Follow-ups

- Do the visual pass the design called for at 375px and desktop across `paper-turf` and `redzone` themes: confirm Week, Live, Build (pick dock clearance above the 52px bar), Pick-Em, Record Book, and `/groups` look right with real data.
