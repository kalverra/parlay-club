# Phase 2 review fix

## Done

- Rewrite the header search request path in an `htmx:configRequest` listener on `#universal-search-q` instead of mutating `hx-get` after htmx has initialised the node, so live `#pick-state` boost changes reach both the open fetch and typed queries.
- Kept `data-search-results-url` and the composed `from` return path in sync with the live boost fields, and pinned the `htmx:configRequest` wiring in `internal/web/static_test.go`.
- Dropped the unused rendered-body return from the search URL test helper and updated its callers, clearing the `unparam` lint failure.
- Keep `slip_id` on the Build return path by building `from` through `searchDefaultReturnPath` whenever `BuildMode` and `SlipID > 0`, and always include `from` with the active boost query folded in so pick-board swap-sheet context and return links stay intact.

## Deviations

None.

## Open issues

None.

## Next-phase notes

- Phase 3 should remove the retired `#pick-q` inline search, `fieldQ` filtering, and `/slips/{id}/pick/suggest` route as planned; the current fix leaves them untouched.

## Commit

fix(search): apply live boost at search request time

htmx 2 captures `hx-get` when it initialises the search input, so rewriting the attribute after boost swaps never changed the request path. A `htmx:configRequest` handler now overlays the live pick-state boost fields on every request, keeping open and typed searches on the current goal.
