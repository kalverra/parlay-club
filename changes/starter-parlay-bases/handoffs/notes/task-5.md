### Done

- Rendered the shared `starter-bases-shelf` at the top of the Build screen (`research-explore` / `#build-starter-bases`) when the target slip is empty or a solo viewer has no slip yet, replacing the empty-slip Auto-Finish strip while keeping Best Fits cards and the existing completion Auto-Finish once legs exist.
- Added `POST /slips/draft/legs/batch` to lazily create or reuse the solo `(group_id, week_id, user_id)` Draft slip, batch-add submitted legs within the 20-leg draft cap, update the workbench out-of-band for HTMX Build posts, or redirect to the loaded draft/pick board.
- Wired Build shelves through the target slip's game scope, Co-Op remaining slots, Versus per-leg/ticket bounds, and viewer-visible legs, so teammate picks stay intact and opponent picks stay hidden; draft targets use the draft batch endpoint with "Start draft with base" and open slips use `/slips/{id}/legs/batch`.
- Added Build and Draft batch integration tests covering empty-slip load and switch to Auto-Finish, no-slip draft creation and reuse, non-HTMX redirect, and multiplayer rejection; updated existing Auto-Finish tests to seed an existing slip leg.

### Deviations

- Explicit `risk` or `legs` query parameters on an empty Build slip still render the legacy Auto-Finish controls (matching the hub's risk-query behavior), so the existing risk/leg-count regression test and links keep working; plain empty Build loads show Starter Bases.
- Because loading `/build` lazily binds an empty Draft slip, an empty draft target posts to `/slips/draft/legs/batch` with "Start draft with base"; empty open slips post to `/slips/{id}/legs/batch` with "Load base".
- Updated the shared shelf form to render `hx-target`/`hx-swap` only when set, allowing the Build shelf to use `hx-swap="none"` while its response updates `#build-workbench` out of band and triggers `build-updated`.

### Open issues

- `TestBuildStarterBasesLatencyBudget` once measured 16.8 ms under a full parallel `go test -short ./...` run and passed in isolation; no board engine code changed in this task.

### Next-phase notes

- Task 6 docs should describe Starter Bases across the slip hub, pick board/game detail, and Build screen, plus `POST /slips/draft/legs/batch`, in `docs/concepts/analyzer.md`, `docs/concepts/slips.md`, `docs/reference/routes.md`, and add **Starter base** to `GLOSSARY.md`.
- Build shelf construction lives in `buildExploreStarterShelf` and scope filtering in `scopeStarterBoard` (`internal/web/build_fits.go`); the partial renders inside `#build-starter-bases` in `research-explore`.
- Build tests can reuse `seedStarterPickGames`, `starterBatchForms`, and `starterBatchLegCount` from `starter_bases_pick_test.go` / `starter_bases_hub_test.go`.

### Commit

feat(web): add starter bases to build screen

Empty Build targets now start from named Starter Bases with one-tap draft or slip loading, and the new solo draft batch endpoint lets players load a base and immediately tweak the draft.
