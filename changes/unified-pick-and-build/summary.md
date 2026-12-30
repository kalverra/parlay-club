---
slug: unified-pick-and-build
run: 20261230-021203-unified-pick-and-build
outcome: done
generated: 2026-12-30T03:25:16Z
---

# Run summary: unified-pick-and-build

## Outcome

- Status: done
- Branch: unified-pick-and-build
- Close-out: written
- Close: pending
- Final verdict: opencode@fireworks-ai/accounts/fireworks/models/minimax-m4 approved (issues: 0)
- Final verdict: docs:opencode@fireworks-ai/accounts/fireworks/models/minimax-m4 approved (issues: 0)

## Totals

- Tasks: 8 of 8
- Phases: 4
- Checkpoints: 12
- Duration: 1h9m
- Cost: $4.61
- Fresh input tokens: 5485830
- Cache read tokens: 178063584
- Cache write tokens: 0
- Output tokens: 719485

| Model | Tokens | Cost |
| --- | ---: | ---: |
| fireworks-ai/accounts/fireworks/models/minimax-m4 | 35326139 | $3.21 |
| fireworks-ai/accounts/fireworks/models/deepseek-v4p1-flash-1214 | 148942760 | $1.40 |

## Where the time went

| Bucket | Time | Share |
| --- | ---: | ---: |
| Worker model | 36m18s | 52% |
| Worker commands | 10m15s | 15% |
| Worker other | 56s | 1% |
| Gate checks | 1m54s | 3% |
| Review | 15m59s | 23% |
| Other | 4m37s | 7% |

Slowest commands:

| Command | Kind | Count | Time |
| --- | --- | ---: | ---: |
| `good-vibes verify --exec -- go test -race ./...` | other | 2 | 1m49s |
| `good-vibes verify lint` | other | 6 | 1m3s |
| `good-vibes verify test` | other | 6 | 51s |
| `go test -short ./...` | test | 5 | 42s |
| `go test -short ./... > /private/var/folders/2l/06jbymcj3mn7yp510wxm_jq40000gn/T/opencode/all-test.out` | test | 2 | 15s |

Duplicate work:

- `go test -short ./...`: 5 runs, 42s; the gate ran `test` 10 times, 1m19s.
## Phases

### Phase 1: Rename Starter Bases to Quick Picks and unify `+ Add` copy

Tasks:

- [x] Replace "Starter Bases" / "Load base" / "Start draft with base" copy with **Quick Picks** and **+ Add** across `web/templates/partials.html`, `internal/web` handlers, and tests (`starter_bases_*_test.go`), keeping all batch add endpoints and behavior green.
- [x] Update `GLOSSARY.md` (amending `glossary` to replace `Starter base` with `Quick Pick` and adding `starter base` to `_Avoid:_`), and update `docs/concepts/slips.md` and `docs/concepts/analyzer.md` to use **Quick Picks**.

Phase totals: 2 checkpoints, 2m19s, $0.05, 2814003 input / 25947 output / 2653476 cache read / 0 cache write tokens

Checkpoints: task-1, task-2 Review fixes: 0 Integration checks: 0

#### Done

### Task 1: Replace "Starter Bases" / "Load base" / "Start draft with base" copy with **Quick…

- Replaced the Starter Bases shelf heading and tab with **Quick Picks** and changed the card action copy to **+ Add** in `web/templates/partials.html`.
- Updated `internal/web` shelf builders (`pick.go`, `slips.go`, `build_fits.go`) to use **Add** action labels that render as **+ Add**, keeping batch-add POST routes and HTMX swaps unchanged.
- Updated handler tests (`starter_bases_*_test.go`, `slips_test.go`, `pick_test.go`) and comments to assert **Quick Picks** and **+ Add**.
- Kept `data-starter-base*` attributes, `data-track="starter-base-add"`, and all batch-add endpoints intact; `go test -short ./...` passes.

### Task 2: Update `GLOSSARY.md` (amending `glossary` to replace `Starter base` with `Quick Pick`…

- Replaced the `Starter base` glossary entry with `Quick Pick` in `GLOSSARY.md`, added `starter base` to its `_Avoid:_` list, and changed the card action copy to **+ Add**.
- Updated `docs/concepts/slips.md` and `docs/concepts/analyzer.md` to say **Quick Picks** (including the `Quick Picks and highlights` heading and anchor link), **+ Add** instead of **Load base** / **Start draft with base**, and matching front matter tags and summaries.
- Refreshed `docs/llms.txt` with `good-vibes docs index` so the doc summaries match.

### Phase 2: Add signal filters (`+EV`, `Good Price`, `Stats Edge`) to `board.Query` and `pickState`

Tasks:

- [x] Add `SignalFilter` (`ev`, `good_price`, `stats`) to `internal/board` (`Query`, `Row` signal flags, `BuildSlate` per-game counts and filtering) and `fieldSignal` (`sig` param) to `internal/web/pick_state.go`, with unit tests for slate counts, detail filtering, and `pickState` round-trips.
- [x] Render compact signal filter chips (`+EV`, `Good Price`, `Stats Edge` with counts) in `pick-slate` and a clearable active-signal chip in `pick-detail`, ensuring zero extra API calls and preserving `sig` across HTMX swaps; add handler tests in `internal/web/pick_test.go`.

Phase totals: 3 checkpoints, 12m48s, $0.54, 23192245 input / 137378 output / 22365798 cache read / 0 cache write tokens

Checkpoints: task-3, task-4, phase-2-review-2 Review fixes: 1 Integration checks: 0

#### Done

### Task 3: Add `SignalFilter` (`ev`, `good_price`, `stats`) to `internal/board` (`Query`, `Row`…

- Added `board.SignalFilter` (`SignalNone`, `SignalEV`, `SignalGoodPrice`, `SignalStats`), parsing/labels, `Query.Signal`, and `Row.MatchesSignal` in `internal/board`.
- Added `Row.HasEV` / `Row.HasStatsEdge` tagging during scoring (`ScoreRowsWithStats`), with loader paths passing cached stats so `+EV`, `Good Price`, and `Stats Edge` signals work without extra DB reads.
- Added per-game `.EVCount`, `.GoodPriceCount`, and `.StatsCount` on `GameCard`, slate-wide counts/map on `Slate`, and signal filtering in `BuildSlate` (games need at least one matching unpicked row) and `Detail` (visible rows, tabs, and sections filtered).
- Added `fieldSignal` (`sig` query/form param) to `pickState` so signal filters round-trip through URLs, hidden fields, and HTMX state; threaded `state.Signal` into the pick detail query.
- Added unit tests for parsing/labels, slate counts and filtering, detail filtering, row flag tagging, and `pickState` signal round-trips.

### Task 4: Render compact signal filter chips (`+EV`, `Good Price`, `Stats Edge` with counts) in…

- Added compact `+EV`, `Good Price`, and `Stats Edge` signal chips with pre-filter counts to `#pick-slate`; the active chip clears the filter, and every chip carries `sig`, HTMX target/indicator, and full-page push URLs.
- Added a clearable active-signal chip (`Show all lines`) to `#pick-detail` that swaps the full `#pick-body` via `/pick/results`, keeping the open game and updating hidden `sig` state together.
- Added signal-aware empty copy in `#pick-slate` and `#pick-detail`, and hid the legacy game highlights strip while a signal filter is active so non-matching legs cannot leak back into the open game.
- Added handler tests covering chip labels/counts, slate and detail filtering, signal preservation across HTMX searches/tabs/slate swaps, empty states, and zero extra sync calls.

### Phase review fix

- Signal counts now skip picked rows, so chip counts match what slate and detail filtering can show; `Slate` exposes only `SignalCounts` instead of duplicated scalar fields.
- Signal chips and detail signal state render only for editable scored boards (hidden on locked/graded and empty slates), with a locked-slip test, and stale `sig` params are dropped for non-editable slips.
- Shared deterministic stats-edge predicates (L5, opportunity, defense matchup, vacated usage, stats and out-status lookups) moved to a leaf `internal/signals` package used by both `internal/board` and `internal/research`.
- `Row.MatchesSignal` reads `Row.HasEV` as the single `+EV` authority, and the legacy game highlights strip now filters its source rows by the active signal instead of being hidden.
- Added branch tests for opportunity, defense rank boundaries, and vacated-usage guards; slate signal chips now use the same `min-h-12` tap target as window chips.

### Phase 3: Build the FanDuel-style horizontal Featured Shelf for Week and Game views

Tasks:

- [x] Implement `FeaturedShelfView` and the compact horizontal `featured-shelf` partial (`overflow-x-auto snap-x`, collapsible toggle, Hit chance `%` beside every price, `Why?` link to `/build/bet/preview`, and `+ Add` forms): Week shelf renders **Quick Picks** on empty slips (2+ open slots) or an inline **Finish my slip** card (`Safe`/`Balanced`/`Longshot` swap) + top cross-game **Best fits** once legs exist; Game shelf renders **Best fits in this game** (top conflict-free legs + at most one SGP-tax-labeled stack). Add builder and handler tests.
- [x] Mount the Week shelf at the top of `#pick-slate` on phones and inside `#pick-body`'s desktop right pane when no game is selected, and mount the Game shelf at the top of `#pick-detail` (replacing the old grid/vertical highlight strips). Verify HTMX OOB dock/tray updates, `data-track` allowlist, and <150 KB HTML size.

Phase totals: 3 checkpoints, 17m22s, $0.76, 44759549 input / 199277 output / 43561344 cache read / 0 cache write tokens

Checkpoints: task-5, task-6, phase-3-review-2 Review fixes: 1 Integration checks: 0

#### Done

### Task 5: Implement `FeaturedShelfView` and the compact horizontal `featured-shelf` partial…

- Added `FeaturedShelfView`, card view types, and cached-data builders in `internal/web/featured_shelf.go` for week Quick Picks, week Finish/Best Fits, and game Best Fits with at most one Green-stack same-game card.
- Added the compact horizontal `featured-shelf` partial in `web/templates/partials.html` with `overflow-x-auto snap-x`, collapsible Show/Hide details, `price-chance` on every leg and combined price, `Why?` preview links, and `+ Add` forms for batch and single-leg adds.
- Added `GET /slips/{id}/pick/shelf` to render the partial and power the inline Safe/Balanced/Longshot style swap, with cached reads only and no paid sync calls.
- Extended single-leg shelf adds with a `shelf=1` flag on `from=board` so the response refreshes `#pick-body` and both `tray-updated` and `slip-updated` fire instead of replacing a line-group.
- Added internal builder tests and handler tests for Quick Picks, Finish/Best Fits, risk swaps, game stacks, single-leg adds, and zero extra sync calls.

### Task 6: Mount the Week shelf at the top of `#pick-slate` on phones and inside `#pick-body`'s…

- Mounted the Week shelf at the top of `#pick-slate` for phones (`lg:hidden`) and in `#pick-body`'s desktop right pane when no game is selected, replacing the old starter-bases mount and dashed-only placeholder.
- Mounted the Game shelf at the top of `#pick-detail` above the sticky header/category chips, removing the old pick-board `highlights-strip` mount and legacy starter strips.
- Kept the shelf source rows narrowed by the active `sig` filter, and let shelf risk chips preserve the active pick state (including `sig`) across HTMX swaps and reloads.
- Added mount, HTMX trigger/dock/tray, and <150 KB payload tests in `internal/web/featured_shelf_mount_test.go`; updated pick-board tests to the unified shelf markup.

### Phase review fix

- Added `risk` to `pickState` (omitted from URLs at Balanced), read it as a typed `board.RiskMode` in `pickPageData`, `pickSlateData`, `pickDetailFeaturedShelf`, and the shelf handler, and removed the hard-coded `RiskBalanced` mounts and `ParseRiskMode` string round-trips.
- Made shelf swaps return an out-of-band `#pick-state` so a chosen Finish style survives `+ Add` and keeps the shelf controls in sync.
- Collapsed the duplicate `from=board` + `shelf=1` branch in `addLeg`; shelf forms now post `from=pick`.
- Extracted `featured-leg-inputs` for the Quick Pick, Finish, and Stack batch forms, and restored the Finish style chips to tracked `<button>` controls using `data-track="highlight-risk"`, `data-risk-mode`, and `aria-pressed`.
- Removed unread shelf view fields and the duplicate `data-shelf-kind` attribute, updated the affected tests, and added a regression check for risk persistence.

### Phase 4: Unify `GET /build` onto the game-first Pick Board shell and retire the 3-tab Slip Builder

Tasks:

- [x] Route `GET /build` through the unified `pick.html` / `#pick-body` shell with `TabResearch` active, resolving the target slip via `slips.LoadView` / `slips.LoadViews` (requested `?slip_id=`, open club slip, or lazy Draft slip with `?draft=1`), adding a compact target-slip switcher in the header, preserving `/build` in `Hx-Push-Url` and zero-credit cached reads, and adding end-to-end handler tests (including Versus privacy and Boost goals).
- [x] Retire the 3-tab Slip Builder (`For your slip` | `By game` | `Search all`), `GET /build/view`, `GET /build/workbench`, `web/templates/research.html`, and dead template/handler code while keeping all Tier 2 research routes (`/build/bet`, `/build/bet/preview`, `/build/legs/{id}/preview`, `/build/games/{id}`, `/build/players/{espnID}`, `/bets/add-sheet`) working; prune obsolete `data-track` entries and update `docs/concepts/slips.md`, `docs/concepts/analyzer.md`, and `docs/reference/routes.md`.

Phase totals: 4 checkpoints, 37m6s, $3.26, 112542684 input / 352802 output / 109268784 cache read / 0 cache write tokens

Checkpoints: task-7, task-8, phase-4-review-2, final Review fixes: 1 Integration checks: 0

#### Done

### Task 7: Route `GET /build` through the unified `pick.html` / `#pick-body` shell with…

- Routed `GET /build` through the unified `pick.html` / `#pick-body` shell with `TabResearch` active, no back arrow, the week label, and a compact target-slip switcher (`#build-slip-select` plus `+ New draft`) in the header.
- Resolved the Build target slip with the privacy-safe workbench logic: requested `?slip_id=`, first editable open club slip, or lazily created Draft slip (also with `?draft=1`), exposing `data-slip-id` and selected `SlipOptions` on `PickPage`.
- Added a `build` flag to `pickState` so HTMX partials, hidden fields, shelf swaps, boost controls, and `#pick-state` carry build mode while `PageURL` pushes clean `/build?slip_id=...` URLs and strips the flag; `pickBoard` keeps `/slips/{id}/pick` in non-build mode.
- Kept full-page `GET /build` reads fully cached with zero `KickPickLines` / `KickPickGame` / force-refresh calls, while Boost goal presets, `boost_open=1`, signal filters, game detail, and reloads all round-trip through `/build`.
- Added end-to-end tests in `internal/web/build_unified_test.go` covering target resolution/switching, draft fallback, `/build` pushes and reloads, zero-credit Boost goals, Versus privacy, and Quick Picks batch adds; updated legacy `/build` tests to use the old explorer query alias or `/build/view` partial.

### Task 8: Retire the 3-tab Slip Builder (`For your slip` | `By game` | `Search all`)…

- Retired the 3-tab Slip Builder: removed `GET /build/view`, `GET /build/workbench`, and `/build/suggest`, deleted `web/templates/research.html`, removed `research-explore`, `research-best-fits`, `research-game-scripts`, and `build-workbench` template blocks, and deleted the dead explorer/workbench handlers plus `build_scripts.go`.
- Kept every Tier 2 research route mounted and working (`/build/bet`, `/build/bet/preview`, `/build/legs/{id}/preview`, `/build/games/{id}`, `POST /build/games/{id}/props`, `/build/players/{espnID}`, `POST /build/matches`, `/bets/add-sheet`), with stale `/build?game_id=` / `/build?player_id=` research links migrated to the Tier 2 routes.
- Pruned obsolete engagement tap names (`build-close-tray`, `build-open-tray`, `build-remove-leg`), route-walk/screen-table entries, and dead workbench dock JS.
- Added coverage proving the retired routes answer 404 and the retired pages/partials stay unmounted, while old explorer query params fall through to the unified game-first shell.
- Updated `docs/concepts/slips.md`, `docs/concepts/analyzer.md`, and `docs/reference/routes.md` to describe the unified Build entry, featured shelf, and retired Slip Builder views.

### Phase review fix

- Gave the `research-game` and `research-player` partials their own root IDs, pointed the manual match form and player market/window chips at them with `hx-swap="outerHTML"`, and removed the stale `#research-panel` targets.
- Made plain (non-HTMX) visits to `GET /build/games/{id}` and `GET /build/players/{espnID}` render full pages with a back link, while HTMX requests still get the bare fragment, and documented the behavior.
- Guarded the pick page dock, tray sheet, boost bar, dialogs, and `data-slip-id` on a resolved slip so a no-week `/build` visit renders a clean empty state with no `/slips/0` links.
- Deleted the dead Best Fit proof view models, branches, and `formatOdds` allowlist entries, trimmed `BestFitCardView` and `featuredFitCardViews`, and removed `ClassifyGameScripts` plus its tests.
- Added regression tests for full-page/fragment research sheets, research swap targets, and the no-week Build empty state; `good-vibes docs lint`, lint, and `go test -short ./...` pass.

## Final gate

- Rounds used: 3; verify failures: 0
- Final verify: passed
- Open issues: none

## Ship

- Sync: none
- Recipe: ask
