# Phase 3: Phase 3: Add Starter Bases to the Build screen and update living docs

## Done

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

## Deviations

### Task 5

- Explicit `risk` or `legs` query parameters on an empty Build slip still render the legacy Auto-Finish controls (matching the hub's risk-query behavior), so the existing risk/leg-count regression test and links keep working; plain empty Build loads show Starter Bases.
- Because loading `/build` lazily binds an empty Draft slip, an empty draft target posts to `/slips/draft/legs/batch` with "Start draft with base"; empty open slips post to `/slips/{id}/legs/batch` with "Load base".
- Updated the shared shelf form to render `hx-target`/`hx-swap` only when set, allowing the Build shelf to use `hx-swap="none"` while its response updates `#build-workbench` out of band and triggers `build-updated`.

### Task 6

- Raised the concept/reference line budgets in `analyzer.md`, `slips.md`, and `routes.md` with updated reasons to fit the new Starter Bases documentation, since the files were at or near their previous caps.

## Open issues

### Task 5

- `TestBuildStarterBasesLatencyBudget` once measured 16.8 ms under a full parallel `go test -short ./...` run and passed in isolation; no board engine code changed in this task.

### Task 6

- None.

## Next-phase notes

### Task 5

- Task 6 docs should describe Starter Bases across the slip hub, pick board/game detail, and Build screen, plus `POST /slips/draft/legs/batch`, in `docs/concepts/analyzer.md`, `docs/concepts/slips.md`, `docs/reference/routes.md`, and add **Starter base** to `GLOSSARY.md`.
- Build shelf construction lives in `buildExploreStarterShelf` and scope filtering in `scopeStarterBoard` (`internal/web/build_fits.go`); the partial renders inside `#build-starter-bases` in `research-explore`.
- Build tests can reuse `seedStarterPickGames`, `starterBatchForms`, and `starterBatchLegCount` from `starter_bases_pick_test.go` / `starter_bases_hub_test.go`.

### Task 6

- Living docs now match the implemented Starter Bases shelves and draft batch route; the docs details include the explicit-query/Boost legacy fallbacks so future changes should keep those documented accurately.

### Phase review fix

- Reuse `starterOptionsForSlip(slip, remainingSlots, slipLegs, boost)` for any new Starter Bases surface before adding surface-specific `MaxBases`, `SameGameOnly`, or `LockedGameID` overrides.
- `TestBuildScreenHidesStarterBasesWhenSlipPastPick` covers the Build target path where `loadRequestedSlipView` accepts an editable slip whose `Next.Step` is past Pick.

## Files touched

- `GLOSSARY.md`
- `docs/concepts/analyzer.md`
- `docs/concepts/slips.md`
- `docs/llms.txt`
- `docs/reference/routes.md`
- `internal/web/build_fits.go`
- `internal/web/build_fits_test.go`
- `internal/web/pick.go`
- `internal/web/research.go`
- `internal/web/slips.go`
- `internal/web/starter_bases_build_test.go`
- `internal/web/task3_display_test.go`
- `web/templates/partials.html`

## Run log

- Mode: 
- Checkpoints: task-5, task-6, phase-3-review-2
- Verify: verify passed: gv-fix 200ms, generate 500ms, mod 0s, lint reused, test 7.4s, betterleaks 100ms; skipped: actionlint (no matching files), shellcheck (no matching files), hadolint (no matching files), weekly-stats-test (no matching files)
- Rounds used: 2 of 3; verify failures: 0
