---
slug: slim-bottom-nav
run: 20261230-184606-slim-bottom-nav
outcome: done
generated: 2026-12-30T19:01:07Z
---

# Run summary: slim-bottom-nav

## Outcome

- Status: done
- Branch: slim-bottom-nav
- Close-out: written
- Close: pending
- Final verdict: no final review

## Totals

- Tasks: 4 of 4
- Phases: 2
- Checkpoints: 5
- Duration: 13m52s
- Cost: $0.59
- Fresh input tokens: 997798
- Cache read tokens: 15894202
- Cache write tokens: 0
- Output tokens: 115792

| Model | Tokens | Cost |
| --- | ---: | ---: |
| fireworks-ai/accounts/fireworks/models/minimax-m4 | 3334332 | $0.37 |
| fireworks-ai/accounts/fireworks/models/deepseek-v4p1-flash-1214 | 13673460 | $0.22 |

## Where the time went

| Bucket | Time | Share |
| --- | ---: | ---: |
| Worker model | 6m27s | 47% |
| Worker commands | 1m12s | 9% |
| Worker other | 46s | 6% |
| Gate checks | 1m24s | 10% |
| Review | 4m2s | 29% |
| Other | 1s | 0% |

Slowest commands:

| Command | Kind | Count | Time |
| --- | --- | ---: | ---: |
| `go test -short ./...` | test | 3 | 29s |
| `go test -short ./internal/web/... ./web/... ./cmd/server/...` | test | 1 | 7s |
| `go test -short ./internal/web/... ./internal/groups/...` | test | 1 | 6s |
| `go test -short ./internal/web ./web -count=1` | test | 1 | 4s |
| `go test -short ./internal/web/...` | test | 1 | 4s |

Duplicate work:

- `go test -short ./...`: 3 runs, 29s; the gate ran `test` 5 times, 39s.
## Phases

### Phase 1: Slim 3-tab icon bar and universal top-bar group switcher

Tasks:

- [x] Narrow `navTabs` in `internal/web/page.go` to **Week**, **Live**, and **Build** with a `maxNavTabs = 5` guard, add clean SVG icons and active indicator to `<nav aria-label="Main">` in `web/templates/layout.html`, update `--tab-bar-h` in `web/tailwind/input.css` (and regenerate `web/static/app.css`), and update `page_test.go`, `layout_test.go`, `routes_test.go`, `home_test.go`, and `live-panel` empty-state copy in `web/templates/partials.html`.
- [x] Render `data-group-switcher` in `web/templates/layout.html` for `1+` groups (giving single-group users one-tap access to `Manage groups`), replace `<span class="flex-1"></span>` with `ml-auto` and tighter phone header gaps while preserving bankroll-before-avatar ordering, and update `layout_test.go`.

Phase totals: 3 checkpoints, 7m18s, $0.31, 8087615 input / 64265 output / 7579038 cache read / 0 cache write tokens

Checkpoints: task-1, task-2, phase-1-review-2 Review fixes: 1 Integration checks: 0

#### Done

### Task 1: Narrow `navTabs` in `internal/web/page.go` to **Week**, **Live**, and **Build** with a…

- Narrowed `navTabs` in `internal/web/page.go` to **Week**, **Live**, and **Build**, added `const maxNavTabs = 5`, and kept the retired tab constants so screens without a bar tab still render the bar with no false active state.
- Added 18px inline SVG icons for Week, Live, and Build in `web/templates/layout.html` and an accent top-rail indicator for `aria-current="page"` tabs in `web/tailwind/input.css`.
- Raised `--tab-bar-h` to `3.25rem` and regenerated `web/static/app.css`; updated the compiled CSS assertions in `web/embed_test.go`.
- Changed the `live-panel` empty-state action copy in `web/templates/partials.html` from `This week` to `Week`.
- Updated navigation, layout, route, and home tests to assert the three labels, icons, active-tab marking, the max-5 cap, and the absence of false active tabs for `/`, `/record`, `/pickem`, and `/docs`.

### Task 2: Render `data-group-switcher` in `web/templates/layout.html` for `1+` groups (giving…

- Rendered the top-bar `data-group-switcher` for `1+` groups in `web/templates/layout.html`; single-group users now get a popover with their active group linking straight to `/groups/{id}/week`, an `Active` badge, and a `Manage groups` link to `/groups`.
- Kept the multi-group switcher's `POST /groups/switch` form list unchanged.
- Replaced `TestLayoutHidesGroupSwitcherForOneGroup` with `TestLayoutShowsGroupSwitcherForOneGroup`, locking in the switcher markup, `/groups` link, and absence of a switch form for a lone group.

### Phase review fix

- Added an `Icon` field to `NavTab` and assigned icon names on `navTabs` (`calendar`, `signal`, `build`), so the bottom bar no longer keys icon rendering off raw `Tab` string literals.
- Replaced the one-line SVG conditionals in `web/templates/layout.html` with one multi-line `{{define}}` block per tab icon (`tab-icon-calendar`, `tab-icon-signal`, `tab-icon-build`).
- Removed the redundant `require.LessOrEqual(t, len(tabs), 5)` assertion from `internal/web/page_test.go`; the package-internal cap test remains the max-5 guard.
- Restored Record Book reachability coverage in `internal/web/home_test.go` by asserting the Week page's Group Record card links to `href="/record?season=`.

### Phase 2: Relocate Pick-Em under Week and Record Book on group pages

Tasks:

- [x] Add `GET /groups/{id}/record` in `internal/groups/handlers.go` (membership-checked, sets `pc_group`, 303 to `/record`), register it in `nonScreenRoutes` (`internal/web/engagement_test.go`), add direct **Week** and **Record Book** links to every group card in `web/templates/groups.html`, ensure `web/templates/week.html` always links to Record Book even before a group has settled slips, and add handler tests.
- [x] Update `/pickem` (`internal/web/pickem.go`) to set `TabWeek` and `Back` to the active group's Week, update `/record` (`internal/web/record.go`) to keep `TabRecord` and set `Back` to the active group's Week, update `navigation_test.go`, `pickem_test.go`, and living docs (`docs/reference/routes.md`, `docs/concepts/groups.md`, `docs/concepts/pick-em.md`, `docs/concepts/record-book.md`, `docs/concepts/slips.md`).

Phase totals: 2 checkpoints, 5m56s, $0.28, 8624556 input / 48800 output / 8153138 cache read / 0 cache write tokens

Checkpoints: task-3, task-4 Review fixes: 0 Integration checks: 0

#### Done

### Task 3: Add `GET /groups/{id}/record` in `internal/groups/handlers.go` (membership-checked…

- Added membership-checked `GET /groups/{id}/record` in `internal/groups/handlers.go`, which sets `pc_group` and 303-redirects to `/record`.
- Registered the route in `nonScreenRoutes` (`internal/web/engagement_test.go`) and `nonPageGETRoutes` (`cmd/server/navigation_test.go`).
- Added compact **Week** and **Record Book** links to every group card in `web/templates/groups.html`.
- Added handler tests for the new route's cookie switch, redirect, and 404 for non-members, plus assertions for card links and Week's no-slips Record Book link.

### Task 4: Update `/pickem` (`internal/web/pickem.go`) to set `TabWeek` and `Back` to the active…

- Updated `internal/web/pickem.go` so `GET /pickem` sets `TabWeek` and points the header back arrow at the active group's week page.
- Updated `internal/web/record.go` so `GET /record` keeps `TabRecord` and points the header back arrow at the active group's week page.
- Updated `cmd/server/navigation_test.go` to expect `/pickem` and `/record` to render back arrows to the active group's week, and added assertions in `internal/web/pickem_test.go` and `internal/web/record_test.go` for the active Week tab and back links.
- Updated living docs (`docs/reference/routes.md`, `docs/concepts/groups.md`, `docs/concepts/pick-em.md`, `docs/concepts/record-book.md`, `docs/concepts/slips.md`) for the three-tab bottom bar, universal group switcher, per-group Record Book redirect, and back-arrow behavior.

## Final gate

- Rounds used: 0; verify failures: 0
- Final verify: passed
- Open issues: none

## Ship

- Sync: none
- Recipe: ask
