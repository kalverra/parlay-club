# Design: Slim bottom navigation bar

## Key decisions

- **Approach:** Narrow `navTabs` in `internal/web/page.go` from six text-only items to three one-word icon-plus-label
  tabs (**Week**, **Live**, **Build**) with a hard `maxNavTabs = 5` guard tested in CI. Render the top-bar
  `data-group-switcher` menu for `1+` groups (removing the single-group dead end), keep **Pick-Em** nested under
  **Week** (with back arrow to Week and `TabWeek` active), surface **Record Book** on both `/groups/{id}/week` and every
  group card on `/groups` (via a new membership-checked `GET /groups/{id}/record` switch-and-redirect route), and give
  `/record` a header back arrow to the active group's Week. Ruled out keeping Pick-Em as a fourth bottom tab (already
  featured on Week and used once weekly) and hiding the group switcher for single-group users (strands them from
  `/groups` once the Groups tab leaves the bar).
- **Touches:** `internal/web/page.go`, `web/templates/layout.html`, `web/tailwind/input.css` (compiled `app.css`),
  `web/templates/groups.html`, `web/templates/week.html`, `web/templates/partials.html` (`live-panel` empty state),
  `internal/groups/handlers.go`, `internal/web/pickem.go`, `internal/web/record.go`, `internal/web/engagement_test.go`,
  navigation/layout tests, and living docs (`docs/reference/routes.md`, `docs/concepts/groups.md`,
  `docs/concepts/pick-em.md`, `docs/concepts/record-book.md`, `docs/concepts/slips.md`). Must not break `/`, `/groups`,
  `/pickem`, `/record`, `/record/members/{id}`, `/recap`, `pc_trail` back navigation, or `--tab-bar-h` dock stacking.
- **Done when:** Every tabbed screen shows exactly three icon-plus-label tabs (**Week**, **Live**, **Build**) with a
  hard max-5 test guard; single-group and multi-group users can both reach **Manage groups** from the top bar;
  **Pick-Em** is reachable in one tap from **Week** and backs out cleanly to **Week**; **Record Book** is reachable in
  one tap from both **Week** and any group card on `/groups` (switching active group automatically); and the top header
  stays readable at 375px with room left for header controls.

## Context

`web/templates/layout.html` renders one shared sticky `<header data-app-header>` and one fixed bottom
`<nav aria-label="Main">` across mobile and desktop (`.Wide` widens only header/main, leaving the bottom bar at
`max-w-3xl`). `navTabs` in `internal/web/page.go` currently lists six text-only entries: `Groups` (`/`), `This week`
(`/groups/{active}/week`), `Live` (`/live`), `Pick-Em` (`/pickem`), `Build` (`/build`), and `Record` (`/record`).

Several existing seams shape how navigation works:

- **Single-group header gap:** `layout.html` renders `<details data-group-switcher>` only when `gt (len .Groups) 1`;
  with 1 group it renders a plain `<a href="/groups/{id}/week">` with no link to `/groups`, and `GET /` auto-redirects
  1-group users to `/groups/{id}/week`.
- **Existing Week entries:** `web/templates/week.html` already includes a Pick-Em summary card (`data-pickem-summary` →
  `/pickem?week={id}`) and a Group Record card (`Full record book →` `/record?season={season}`), whereas
  `web/templates/groups.html` (`/groups`) only shows invite/leave/create controls with no links to Week or Record Book.
- **Header back-arrow & `pc_trail`:** `web/static/app.js` resets `pc_trail` on screens without `[data-back]` and tracks
  inner screens that set `Page.Back`. Today `/pickem` and `/record` set `Back: nil` because they were top-level bottom
  tabs.
- **Shared height token:** `--tab-bar-h` in `web/tailwind/input.css` coordinates `.ui-tab-bar` height and
  `body:has(.ui-tab-bar) .ui-pick-dock` clearance on `/build` (tested by `TestLayoutTabBarAndDockShareOneHeightToken`
  and `web/embed_test.go`).
- **375px header spacing:** `<span class="flex-1"></span>` inside a `gap-2` flex row currently consumes an extra 8px gap
  even when empty.
- **Route & engagement guards:** `TestScreenTableCoversEverySignedInGETRoute` requires every registered GET route in
  `screenNames` or `nonScreenRoutes`, and `TestLayoutHeaderBankrollAndShareCapture` asserts `#header-bankroll-link` sits
  immediately before the avatar link.

## Approach

### Before

```mermaid
flowchart LR
  HDR["Top header"] -->|"len > 1 only"| SW["Group switcher -> Manage groups"]
  HDR -->|"len == 1"| PLAIN["Plain week link (no /groups link)"]
  BAR["Bottom bar (6 text tabs)"] --> T1["Groups /"]
  BAR --> T2["This week /groups/{id}/week"]
  BAR --> T3["Live /live"]
  BAR --> T4["Pick-Em /pickem (Back: nil)"]
  BAR --> T5["Build /build"]
  BAR --> T6["Record /record (Back: nil)"]
  GROUPS["/groups cards"] -.->|"no Week or Record links"| NONE["Manage only"]
```

### After

```mermaid
flowchart LR
  HDR["Top header (tighter phone spacing, ml-auto)"] -->|"len >= 1"| SW["Group switcher -> Switch + Manage groups"]
  BAR["Bottom bar (3 icon+label tabs, cap 5)"] --> W["Week /groups/{id}/week"]
  BAR --> L["Live /live"]
  BAR --> B["Build /build"]
  W --> P["Pick-Em /pickem (TabWeek, Back -> Week)"]
  W --> R["Record Book /record (TabRecord, Back -> Week)"]
  SW --> GROUPS["/groups cards"]
  GROUPS -->|"Week link"| W
  GROUPS -->|"GET /groups/{id}/record"| R
```

### 1. Slim 3-tab bottom bar & hard max-5 cap (`internal/web/page.go`, `web/templates/layout.html`, `web/tailwind/input.css`)

- Define `const maxNavTabs = 5` in `internal/web/page.go` and reduce `navTabs` to three items:
  1. `{Tab: TabWeek, Label: "Week", Href: "/"}` (resolved via `p.weekHref()` to `/groups/{current}/week`).
  2. `{Tab: TabLive, Label: "Live", Href: "/live"}`.
  3. `{Tab: TabResearch, Label: "Build", Href: "/build"}`.
- Keep the existing `TabGroups`, `TabPickEm`, `TabRecord`, and `TabDocs` constants so screens like `/`, `/record`,
  `/recap`, and `/docs` keep rendering the bottom bar (with no tab falsely marked `aria-current="page"` when their tab
  is not in `navTabs`).
- Render a clean 18px inline SVG icon above each 1-word label in `layout.html` (calendar/slate icon for **Week**,
  live-pulse/signal icon for **Live**, plus-layers/builder icon for **Build**) plus a subtle top active accent bar on
  `aria-[current=page]` links so the active tab reads instantly on a phone.
- Update `--tab-bar-h` in `web/tailwind/input.css` to `3.25rem` (52px, comfortable ≥44px touch target for icon + label
  without changing the single-token contract used by `.ui-tab-bar` and `.ui-pick-dock`) and regenerate
  `web/static/app.css`.
- Add explicit `require.LessOrEqual(t, len(tabs), maxNavTabs)` and exact 3-tab assertions in `internal/web/page_test.go`
  and `internal/web/layout_test.go`.

### 2. Universal top-bar group switcher & phone header spacing (`web/templates/layout.html`)

- Render `<details class="relative min-w-0" data-group-switcher>` whenever `gt (len .Groups) 0` (both 1-group and
  multi-group users).
  - For 1-group users, the popover shows their group (with `Active` badge + direct link to `/groups/{id}/week`), plus
    `Manage groups` (`/groups`) so solo/new users can create or join a club in two taps from any screen.
  - For multi-group users, keep the existing `POST /groups/switch` list + `Manage groups` (`/groups`).
- Replace `<span class="flex-1"></span>` with `ml-auto` on the right-side controls wrapper (eliminates an unused flex
  gap) and tighten mobile padding/gap (`gap-1.5 px-2.5 sm:gap-2 sm:px-3`) while keeping `#header-bankroll-link`
  immediately before the avatar link (`TestLayoutHeaderBankrollAndShareCapture`).
- Update `TestLayoutHidesGroupSwitcherForOneGroup` → `TestLayoutShowsGroupSwitcherForOneGroup` to lock in the new
  invariant.

### 3. Relocated destinations, back arrows, and per-group Record Book link

- **Pick-Em (`internal/web/pickem.go`, `web/templates/week.html`):**
  - Keep `GET /pickem` (and all Pick-Em mutations) mounted at their existing URLs.
  - In `pickEmHandlers.index`, set `page.Tab = TabWeek` (highlighting **Week** in the bottom bar) and
    `page.Back = backLink(groupWeekHref(group.ID))` so the header back arrow returns cleanly to Week (or previous screen
    via `pc_trail`).
  - Keep the prominent Pick-Em summary card (`data-pickem-summary`) on `web/templates/week.html` and verify its link
    works cleanly whether or not games have started.
- **Record Book (`internal/web/record.go`, `internal/groups/handlers.go`, `web/templates/groups.html`,
  `web/templates/week.html`):**
  - Keep `GET /record`, `GET /record/members/{id}`, and `GET /recap` mounted at their existing URLs.
  - In `slipHandlers.recordBook`, keep `page.Tab = TabRecord` (bottom bar visible, no false tab highlight) and set
    `page.Back = backLink(groupWeekHref(group.ID))` so `pc_trail` returns to `/groups` if opened from Group Management,
    or falls back to the group's Week page on direct visits/bookmarks.
  - Add `GET /groups/{id}/record` in `internal/groups/handlers.go`: checks `IsMember(ctx, groupID, user.ID)` (404 for
    non-members, matching `/groups/{id}/week`), calls `h.cookies.SetGroup(w, groupID)`, and sends `303 See Other` to
    `/record`. Register `"GET /groups/{id}/record"` in `nonScreenRoutes` (`internal/web/engagement_test.go`, redirect
    only) and add a `groups` handler test verifying membership enforcement, cookie switch, and redirect.
  - On `web/templates/groups.html`, add clean compact **`Week`** (`/groups/{{.ID}}/week`) and **`Record Book`**
    (`/groups/{{.ID}}/record`) links on each group card beside invite/leave actions.
  - On `web/templates/week.html`, keep the Group Record card linking to `/record?season={{.Record.Season}}` (and add a
    compact `"Record Book"` link even when no settled slips exist yet, so every group can open its Record Book from
    Week).
- **Copy & empty-state alignment:**
  - Update `web/templates/partials.html` (`live-panel` empty state) to use `"Week"` instead of `"This week"` and link to
    the active group's Week page plus `/groups` when appropriate.
  - Keep `screenNames["/groups/{id}/week"]` unchanged in `internal/web/engagement.go` so existing engagement metrics do
    not split across labels.

## Verification

- **Standard checks:** `go generate ./... && golangci-lint run ./... && go test -race ./...` (verifies
  `TestScreenTableCoversEverySignedInGETRoute`, `TestTemplatesMarkEveryButtonAndSavingControl`,
  `TestLayoutTabBarAndDockShareOneHeightToken`, `TestLayoutHeaderBankrollAndShareCapture`, and
  `TestVersusHiddenLegLeaksOnNoSlipOrLegRoute`).
- **Bottom-bar cap & labels:** Unit/layout tests asserting `len(page.Tabs()) == 3`, `len(page.Tabs()) <= 5`, exact
  labels (`Week`, `Live`, `Build`), icons present, and `aria-current="page"` on Week (`/groups/{id}/week` & `/pickem`),
  Live (`/live`), and Build (`/build`), with no false active tab on `/record` or `/`.
- **Single-group & multi-group switcher:** Layout tests verifying `data-group-switcher` and `href="/groups"` render for
  both 1-group and multi-group users.
- **Per-group Record Book switch & back navigation:** Handler tests verifying `GET /groups/{id}/record` switches
  `pc_group` and 303-redirects to `/record` for members, returns 404 for outsiders, and sets `data-back` on `/pickem`
  and `/record`.
- **Visual check (375px phone & desktop):** Inspect Week, Live, Build (confirming sticky pick dock clears the new 52px
  icon-and-label bottom bar), Pick-Em, Record Book, and `/groups` in `SUNDAY_SANDBOX=1` across `paper-turf` and
  `redzone` themes.

## Risks

- **Pick dock overlap on `/build`:** Increasing `--tab-bar-h` for icon-plus-label tabs could overlap `.ui-pick-dock` if
  hardcoded heights drift. Mitigated by updating only `--tab-bar-h` and relying on the existing
  `TestLayoutTabBarAndDockShareOneHeightToken` and `web/embed_test.go` checks.
- **Broken `pc_trail` back behavior on `/pickem` or `/record`:** Adding `Page.Back` makes `/pickem` and `/record` inner
  screens in `app.js`'s trail. Mitigated by verifying `Week -> Pick-Em -> Back`,
  `Week -> Record -> Member -> Back -> Back`, and `Groups -> Record -> Back` in navigation tests.
- **Existing tests asserting 6 tabs or hidden 1-group switcher:** Tests across `page_test.go`, `layout_test.go`,
  `routes_test.go`, `home_test.go`, and `pickem_test.go` assert the old 6-tab bar. Mitigated by updating those
  assertions in the same vertical phase that changes the behavior.

## TODO

### Phase 1: Slim 3-tab icon bar and universal top-bar group switcher

Complexity: medium (updates global layout shell, CSS height token, single-group header menu, and cross-suite
layout/route test contracts)

Risk: medium (changes shared chrome on every authenticated page, where automated tests verify markup and token coupling
while 375px spacing needs visual inspection)

- [x] Narrow `navTabs` in `internal/web/page.go` to **Week**, **Live**, and **Build** with a `maxNavTabs = 5` guard, add
      clean SVG icons and active indicator to `<nav aria-label="Main">` in `web/templates/layout.html`, update
      `--tab-bar-h` in `web/tailwind/input.css` (and regenerate `web/static/app.css`), and update `page_test.go`,
      `layout_test.go`, `routes_test.go`, `home_test.go`, and `live-panel` empty-state copy in
      `web/templates/partials.html`.
- [x] Render `data-group-switcher` in `web/templates/layout.html` for `1+` groups (giving single-group users one-tap
      access to `Manage groups`), replace `<span class="flex-1"></span>` with `ml-auto` and tighter phone header gaps
      while preserving bankroll-before-avatar ordering, and update `layout_test.go`.

### Phase 2: Relocate Pick-Em under Week and Record Book on group pages

Complexity: medium (adds per-group Record Book redirect route, updates back-arrow parents and active-tab wiring on
`/pickem` and `/record`, and updates `/groups` and `/week` cards plus route/navigation tests)

Risk: medium (touches group-scope cookie switching, navigation trail parent table, and engagement route allowlists
across `internal/groups` and `internal/web`)

- [x] Add `GET /groups/{id}/record` in `internal/groups/handlers.go` (membership-checked, sets `pc_group`, 303 to
      `/record`), register it in `nonScreenRoutes` (`internal/web/engagement_test.go`), add direct **Week** and
      **Record Book** links to every group card in `web/templates/groups.html`, ensure `web/templates/week.html` always
      links to Record Book even before a group has settled slips, and add handler tests.
- [x] Update `/pickem` (`internal/web/pickem.go`) to set `TabWeek` and `Back` to the active group's Week, update
      `/record` (`internal/web/record.go`) to keep `TabRecord` and set `Back` to the active group's Week, update
      `navigation_test.go`, `pickem_test.go`, and living docs (`docs/reference/routes.md`, `docs/concepts/groups.md`,
      `docs/concepts/pick-em.md`, `docs/concepts/record-book.md`, `docs/concepts/slips.md`).

## Reviews

- [x] Phase 1 review: opencode@fireworks-ai/accounts/fireworks/models/minimax-m4
- [x] Phase 2 review: opencode@fireworks-ai/accounts/fireworks/models/minimax-m4
