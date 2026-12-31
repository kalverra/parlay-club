# Phase 3: Phase 3: Every visible leg has a way in

## Done

### Task 4: Give every slip-scoped state that renders no add the chooser trigger, keeping its badge…

- Converted `Outside rules` pick cells from disabled buttons into chooser triggers that keep their badge and `data-outside-rules` marker, while leaving full-slip `Swap` controls unchanged.
- Made Signals rows with no slots left or outside Versus rules open the add chooser with the leg's fields, keeping the outside-rules badge and the direct form whenever the slip has room.
- Made search rows outside Versus rules keep their badge and open the chooser instead of rendering a disabled button; all new triggers use existing allowlisted `data-track` names.
- Taught the add-target reader to skip per-leg Versus slips whose bounds reject the candidate leg when the caller supplies one, wired from bet research and the chooser query.
- Covered each row state, chooser leg fields, draft targets, Versus rejection, and badges in web and reader tests; updated the slips concept doc and Signals route entry.

### Phase review fix

- Guarded the outside-rules pick cell's chooser trigger on `AddSheetURL`; when it is empty, the cell renders as a plain non-interactive element that keeps `data-outside-rules` and the badge.
- Built the search row's chooser URL once above the branch switch and assigned that local wherever the chooser renders.
- Removed the unreachable `AddSheetURL` assignment from `pickRowFromLeg`.

## Deviations

### Task 4

`slips.AddTargetsRequest` gained an optional `Leg *AddTargetsLeg` field. The design sketch passed only the game, but without the candidate leg's Hit chance the chooser could still offer a per-leg Versus slip that the design says must never offer an out-of-rules leg. Callers that omit `Leg` keep the old behavior.

## Open issues

### Task 4

`docs/reference/routes.md` is still at 959 of its 960-line budget; any closeout doc edit to that reference may need to tighten prose or raise the budget.

## Next-phase notes

### Task 4

- `AddTargetsLeg{HitPct, HasHitPct}` is optional; research rows use `addTargetsLegForRow` and fresh chooser requests resolve cached odds through `addTargetsLegForQuery` in `internal/web/research.go`.
- Chooser triggers carry `pick-option`, `add-leg`, and `search-add-leg` in addition to the chooser's `add-to-slip` / `add-to-draft` targets; the phone row geometry was not changed.
- No routes or schema changed; the new coverage lives in `pick_versus_test.go`, `signals_test.go`, `search_test.go`, and `internal/slips/add_targets_test.go`.

## Files touched

- `docs/concepts/slips.md`
- `docs/reference/routes.md`
- `internal/slips/add_targets.go`
- `internal/slips/add_targets_test.go`
- `internal/web/pick.go`
- `internal/web/pick_versus_test.go`
- `internal/web/research.go`
- `internal/web/search.go`
- `internal/web/search_test.go`
- `internal/web/signals.go`
- `internal/web/signals_test.go`
- `web/templates/partials.html`
- `web/templates/signals.html`

## Run log

- Mode: 
- Checkpoints: task-4, phase-3-review-2
- Verify: verify passed: gv-fix 200ms, generate 500ms, mod 0s, lint 10.4s, test 8.3s, betterleaks 100ms; skipped: actionlint (no matching files), shellcheck (no matching files), hadolint (no matching files), weekly-stats-test (no matching files)
- Rounds used: 2 of 3; verify failures: 0
