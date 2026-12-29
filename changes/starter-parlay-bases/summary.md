---
slug: starter-parlay-bases
run: 20261229-214654-starter-parlay-bases
outcome: done
generated: 2026-12-29T22:43:44Z
---

# Run summary: starter-parlay-bases

## Outcome

- Status: done
- Branch: starter-parlay-bases
- Close-out: written
- Close: pending
- Final verdict: opencode@fireworks-ai/accounts/fireworks/models/minimax-m4 approved (issues: 0)
- Final verdict: docs:opencode@fireworks-ai/accounts/fireworks/models/minimax-m4 approved (issues: 0)

## Totals

- Tasks: 6 of 6
- Phases: 3
- Checkpoints: 10
- Duration: 53m13s
- Cost: $2.92
- Fresh input tokens: 2663883
- Cache read tokens: 94670178
- Cache write tokens: 0
- Output tokens: 625004

| Model | Tokens | Cost |
| --- | ---: | ---: |
| fireworks-ai/accounts/fireworks/models/minimax-m4 | 22950281 | $2.12 |
| fireworks-ai/accounts/fireworks/models/deepseek-v4p1-flash-1214 | 75008784 | $0.80 |

## Where the time went

| Bucket | Time | Share |
| --- | ---: | ---: |
| Worker model | 27m34s | 52% |
| Worker commands | 9m39s | 18% |
| Gate checks | 1m0s | 2% |
| Review | 13m10s | 25% |
| Other | 1m51s | 3% |

Slowest commands:

| Command | Kind | Count | Time |
| --- | --- | ---: | ---: |
| `good-vibes verify --exec -- go test -race ./...` | other | 4 | 3m26s |
| `good-vibes verify lint` | other | 5 | 1m2s |
| `go test -race ./internal/board ./internal/web -count=1` | test | 2 | 46s |
| `good-vibes verify test` | other | 4 | 28s |
| `good-vibes verify lint && good-vibes verify test` | other | 1 | 19s |

Duplicate work:

- `go test -short ./...`: 2 runs, 18s; the gate ran `test` 4 times, 31s.
## Phases

### Phase 1: Build the style-based starter parlay engine and cache

Tasks:

- [x] Add `StarterStyle`, `StarterBaseOptions`, `StarterBase`, and `BuildStarterBases` in `internal/board/starter_bases.go` implementing the five styles (`Clean Lines`, `Price Shopper`, `Game-Script Stack`, `All-Day Sweat`, `Honest Longshot`), natural 2–3 leg sizing, Co-Op/Versus/Boost constraints, TD hold filtering, SGP-tax notes, and 50% overlap deduplication, with unit tests and a full-slate latency budget test.
- [x] Add `Loader.LoadStarterBases` and an `OddsVersion`- and kickoff-invalidated `starterBaseCache` to `internal/board/loader.go` for unconstrained shelves (bypassing cache when `SlipLegs`, Versus bounds, or `Boost` are active), with cache hit, invalidation, and bypass tests.

Phase totals: 2 checkpoints, 9m6s, $0.16, 11312378 input / 130864 output / 10963208 cache read / 0 cache write tokens

Checkpoints: task-1, task-2 Review fixes: 0 Integration checks: 0

#### Done

### Task 1: Add `StarterStyle`, `StarterBaseOptions`, `StarterBase`, and `BuildStarterBases` in…

- Added `StarterStyle`, `StarterBaseOptions`, `StarterBase`, and `BuildStarterBases` in `internal/board/starter_bases.go` with all five styles (`Clean Lines`, `Price Shopper`, `Game-Script Stack`, `All-Day Sweat`, `Honest Longshot`).
- Implemented one-pass `analyzer.GradeLeg` scoring, Good Price pools with Fair Price fallback and no Rip Off legs, ANYTIME_TD hold filtering for Price Shopper, natural 2–3 leg sizing, Co-Op `MaxLegs` caps, Versus `ExactLegs`/per-leg/whole-ticket bounds, Boost goal validation, SGP-tax notes, and 50% overlap deduplication.
- Added unit coverage in `internal/board/starter_bases_test.go` for each style, overlap dedupe/cap, Co-Op and slip-leg Red filtering, Versus bounds, Boost goals including SGP+, fail-soft cases, and a full 14-game slate latency budget test.
- Verified with `good-vibes verify lint` and `good-vibes verify test`.

### Task 2: Add `Loader.LoadStarterBases` and an `OddsVersion`- and kickoff-invalidated…

- Added `StarterRequest` and `Loader.LoadStarterBases` in `internal/board/loader.go`, building shelves from already-loaded `Rows` and analyzer `Games`.
- Added the in-memory `starterBaseCache`, keyed by week ID, scoped game IDs, home book, same-game flag, max legs, and max bases, with a 64-entry clear-on-overflow cap and `StarterCacheStats` accessor.
- Cache entries store `Store.OddsVersion()` and the earliest future scoped kickoff, missing on version changes or once that kickoff arrives.
- Cache is bypassed for existing `SlipLegs`, `ExactLegs`, Versus per-leg or whole-ticket Hit chance bounds, an active `Boost`, and viewer-picked rows.
- Added `TestLoaderStarterBaseCache` covering cache hit, `OddsVersion` invalidation, kickoff invalidation, and cache bypass for constrained requests.

### Phase 2: Upgrade empty-slip highlights on the slip hub and pick board

Tasks:

- [x] Add the `starter-bases-shelf` partial in `web/templates/partials.html` (with `data-track` allowlist entry) and upgrade empty-slip `#slip-highlights` (`internal/web/slips.go`) to serve `Loader.LoadStarterBases`—dropping the manual 2–6 leg bar on unconstrained empty slips, enforcing Co-Op open-slot caps and Versus per-leg/ticket Hit chance rules, and keeping Best Fits once legs exist—with slip hub integration tests.
- [x] Surface `starter-bases-shelf` at the top of the empty pick-board slate (`GET /slips/{id}/pick`) and upgrade empty-slip `#game-highlights` (`internal/web/pick.go`) to single-game starter styles, wiring one-tap batch-add to refresh the dock and tray for immediate swapping, with pick-board integration tests.

Phase totals: 4 checkpoints, 19m32s, $1.05, 43156436 input / 227736 output / 42180350 cache read / 0 cache write tokens

Checkpoints: task-3, task-4, phase-2-review-2, phase-2-review-3 Review fixes: 2 Integration checks: 0

#### Done

### Task 3: Add the `starter-bases-shelf` partial in `web/templates/partials.html` (with…

- Added the shared `starter-bases-shelf` partial in `web/templates/partials.html` with card badges, parlay grade, combined chance and odds, profit/boost previews, compact leg rows, SGP note, and `data-track="starter-base-add"` allowlisted in `internal/web/engagement.go`.
- Empty-slip hub highlights now serve `Loader.LoadStarterBases` through `slipStarterShelfView` when the viewer has no legs and at least two slots remain, removing the manual 2–6 leg bar and risk controls from unconstrained empty slips.
- Co-Op open-slot caps (`MaxLegs`), teammate visible legs (`SlipLegs`), Versus `ExactLegs` plus per-leg/ticket hit-chance bounds, and active Boost goals all flow into `StarterBaseOptions`; Best Fits stays in place once the viewer has legs, and one-slot empty slips fall back to clean single legs.
- Expanded `versusRuleBounds` to return both per-leg and ticket bounds and updated both current callers.
- Added hub integration tests for empty-slip load-to-Best-Fits, Co-Op teammate preservation/open-slot caps, Versus per-leg privacy, and Versus ticket bounds.

### Task 4: Surface `starter-bases-shelf` at the top of the empty pick-board slate…

- Added `pickStarterShelfView` in `internal/web/pick.go` and a `Starter` field on `PickSlateView`, rendering the shared `starter-bases-shelf` partial inside `#pick-slate-bases` at the top of the empty pick-board slate (with the same data in the `/pick/slate` refresh partial).
- Wired empty pick-board cards to `POST /slips/{id}/legs/batch` with `from=board`, `hx-include="#pick-state, #pick-q"`, `hx-target="#pick-body"`, and `hx-swap="outerHTML"`, so loading a base refreshes the board and triggers `tray-updated`/`slip-updated` for immediate dock/tray swaps.
- Upgraded empty-slip game detail (`#game-highlights`) in `buildPickDetail` and `GET /slips/{id}/highlights?game=...` to single-game `LoadStarterBases` with `SameGameOnly: true` and `MaxBases: 2`, scoping rows/games/legs to the open game and enforcing Co-Op, Versus, and Boost options.
- Added pick-board integration tests for empty-slate shelf load + dock/tray refresh, same-game detail shelf and batch-add, and Co-Op teammate preservation/open-slot caps.

### Phase review fix

- Keyed `board.Loader` starter cache entries by normalized `LockedGameID` so two locked single-game shelves in the same week never share an entry.
- Covered two different locked-game loads and a repeated locked-game cache hit in `TestLoaderStarterBaseCache`.
- Carried the engine's ticket-wide `CombinedChance` on `board.StarterBase` and used it for shelf cards so Hit chance matches combined odds, grade, and SGP notes when visible teammate legs exist.
- Added explicit `StarterBaseOptions.LockedGameID`; game-detail shelves now receive the viewer's full visible legs and full games map while locking suggestions to the open game.
- Restored legacy game-detail highlights for full-slate Boost goals and moved `starter-base-add` into alphabetical order.

### Phase 3: Add Starter Bases to the Build screen and update living docs

Tasks:

- [x] Render `starter-bases-shelf` at the top of the Build screen (`GET /research`, `internal/web/build_fits.go`, `web/templates/research.html` / `partials.html`) when the target slip is empty or no slip exists yet, and add `POST /slips/draft/legs/batch` (`internal/web/slips.go`) to lazily create or reuse a solo Draft slip and fill its legs for tweaking, with Build screen and Draft batch-add integration tests.
- [x] Update `docs/concepts/analyzer.md`, `docs/concepts/slips.md`, and `docs/reference/routes.md` to document Starter Bases and `POST /slips/draft/legs/batch`, add **Starter base** to `GLOSSARY.md`, and verify with `good-vibes docs lint`.

Phase totals: 4 checkpoints, 24m18s, $1.70, 42670369 input / 263452 output / 41349326 cache read / 0 cache write tokens

Checkpoints: task-5, task-6, phase-3-review-2, final Review fixes: 1 Integration checks: 0

#### Done

### Task 5: Render `starter-bases-shelf` at the top of the Build screen (`GET /research`…

- Rendered the shared `starter-bases-shelf` at the top of the Build screen (`research-explore` / `#build-starter-bases`) when the target slip is empty or a solo viewer has no slip yet, replacing the empty-slip Auto-Finish strip while keeping Best Fits cards and the existing completion Auto-Finish once legs exist.
- Added `POST /slips/draft/legs/batch` to lazily create or reuse the solo `(group_id, week_id, user_id)` Draft slip, batch-add submitted legs within the 20-leg draft cap, update the workbench out-of-band for HTMX Build posts, or redirect to the loaded draft/pick board.
- Wired Build shelves through the target slip's game scope, Co-Op remaining slots, Versus per-leg/ticket bounds, and viewer-visible legs, so teammate picks stay intact and opponent picks stay hidden; draft targets use the draft batch endpoint with "Start draft with base" and open slips use `/slips/{id}/legs/batch`.
- Added Build and Draft batch integration tests covering empty-slip load and switch to Auto-Finish, no-slip draft creation and reuse, non-HTMX redirect, and multiplayer rejection; updated existing Auto-Finish tests to seed an existing slip leg.

### Task 6: Update `docs/concepts/analyzer.md`, `docs/concepts/slips.md`, and…

- Updated `docs/concepts/analyzer.md` to document the deterministic Starter Bases engine, five styles, pools, constraints, deduplication, `OddsVersion`/kickoff cache invalidation, and the legacy Cleanest builds / Best Fits fallbacks.
- Updated `docs/concepts/slips.md` to describe Starter Bases across the slip hub, empty pick slate, empty single-game detail, and Build screen, including one-tap batch add, draft-backed starts, and the preserved legacy highlights paths.
- Updated `docs/reference/routes.md` to document `POST /slips/draft/legs/batch`, the expanded `GET /slips/{id}/highlights` Starter Bases behavior, and the empty-slate/game-detail/Build shelf behavior.
- Added the **Starter base** term to `GLOSSARY.md`.
- Verified with `good-vibes docs lint` (0 errors; same 23 pre-existing warnings).

### Phase review fix

- Gated the Build screen Starter Bases shelf on `activeSlip.Next.Step == slips.StepPick` so editable slips past pick (such as a revealed Versus slip) never render failing "Load base" buttons.
- Extracted shared `starterOptionsForSlip` in `internal/web/slips.go` and routed the slip hub, pick board, and Build screen through it, each setting only its surface-specific options.
- Added Build-screen tests for a scoped Co-Op shelf with a teammate leg and viewer-only slot fill, Versus per-leg and ticket rule compliance with pre-reveal privacy, the single-open-slot guard, and the past-pick gate.

## Final gate

- Rounds used: 2; verify failures: 1
- Final verify: passed
- Open issues: none

## Ship

- Sync: none
- Recipe: ask
