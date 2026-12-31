## Done

- Converted `Outside rules` pick cells from disabled buttons into chooser triggers that keep their badge and `data-outside-rules` marker, while leaving full-slip `Swap` controls unchanged.
- Made Signals rows with no slots left or outside Versus rules open the add chooser with the leg's fields, keeping the outside-rules badge and the direct form whenever the slip has room.
- Made search rows outside Versus rules keep their badge and open the chooser instead of rendering a disabled button; all new triggers use existing allowlisted `data-track` names.
- Taught the add-target reader to skip per-leg Versus slips whose bounds reject the candidate leg when the caller supplies one, wired from bet research and the chooser query.
- Covered each row state, chooser leg fields, draft targets, Versus rejection, and badges in web and reader tests; updated the slips concept doc and Signals route entry.

## Deviations

`slips.AddTargetsRequest` gained an optional `Leg *AddTargetsLeg` field. The design sketch passed only the game, but without the candidate leg's Hit chance the chooser could still offer a per-leg Versus slip that the design says must never offer an out-of-rules leg. Callers that omit `Leg` keep the old behavior.

## Open issues

`docs/reference/routes.md` is still at 959 of its 960-line budget; any closeout doc edit to that reference may need to tighten prose or raise the budget.

## Next-phase notes

- `AddTargetsLeg{HitPct, HasHitPct}` is optional; research rows use `addTargetsLegForRow` and fresh chooser requests resolve cached odds through `addTargetsLegForQuery` in `internal/web/research.go`.
- Chooser triggers carry `pick-option`, `add-leg`, and `search-add-leg` in addition to the chooser's `add-to-slip` / `add-to-draft` targets; the phone row geometry was not changed.
- No routes or schema changed; the new coverage lives in `pick_versus_test.go`, `signals_test.go`, `search_test.go`, and `internal/slips/add_targets_test.go`.

## Commit

feat(web): add chooser triggers to leg rows

Dead-end pick cells, Signals rows, and search rows used to hide or disable the add action even though a draft or another slip could take the leg. Replacing those states with the existing chooser gives every visible leg a way in while keeping badges, swaps, and row density intact.
