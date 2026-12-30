## Done

- Replaced the Starter Bases shelf heading and tab with **Quick Picks** and changed the card action copy to **+ Add** in `web/templates/partials.html`.
- Updated `internal/web` shelf builders (`pick.go`, `slips.go`, `build_fits.go`) to use **Add** action labels that render as **+ Add**, keeping batch-add POST routes and HTMX swaps unchanged.
- Updated handler tests (`starter_bases_*_test.go`, `slips_test.go`, `pick_test.go`) and comments to assert **Quick Picks** and **+ Add**.
- Kept `data-starter-base*` attributes, `data-track="starter-base-add"`, and all batch-add endpoints intact; `go test -short ./...` passes.

## Deviations

None.

## Open issues

- Task 2 (`GLOSSARY.md` and `docs/`) still uses the old term and is intentionally untouched.

## Next-phase notes

- The shelf template now defaults its `$action` to `"Add"` and renders `+ {{$action}}` so the literal `+ Add` appears in HTML instead of Go's escaped `&#43; Add`.
- `StarterShelfView.ActionLabel` is `"Add"` at all current call sites; Phase 3 should keep the visible label **+ Add** when replacing the shelf with `featured-shelf`.
- Internal symbols (`StarterBase`, `starter-bases-shelf`), data attributes, and the `starter-base-add` allowlist entry remain for compatibility and should be handled during the Phase 3/4 shelf and route cleanup.

## Commit

feat(web): Rename Starter Bases to Quick Picks

Use plain, friendly copy that matches the app's voice and makes quick picks share the same + Add action as individual legs, so people do not have to learn a separate "load base" step.
