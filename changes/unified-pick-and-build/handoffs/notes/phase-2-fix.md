## Done

- Signal counts now skip picked rows, so chip counts match what slate and detail filtering can show; `Slate` exposes only `SignalCounts` instead of duplicated scalar fields.
- Signal chips and detail signal state render only for editable scored boards (hidden on locked/graded and empty slates), with a locked-slip test, and stale `sig` params are dropped for non-editable slips.
- Shared deterministic stats-edge predicates (L5, opportunity, defense matchup, vacated usage, stats and out-status lookups) moved to a leaf `internal/signals` package used by both `internal/board` and `internal/research`.
- `Row.MatchesSignal` reads `Row.HasEV` as the single `+EV` authority, and the legacy game highlights strip now filters its source rows by the active signal instead of being hidden.
- Added branch tests for opportunity, defense rank boundaries, and vacated-usage guards; slate signal chips now use the same `min-h-12` tap target as window chips.

## Deviations

None.

## Open issues

None.

## Next-phase notes

- `internal/signals` is now the shared home for stats-edge predicates and proof inputs; Phase 3 featured-shelf and highlights work should build from that package rather than re-adding local copies.
- Signal filters are cleared for non-editable slips in handler load paths (`pickEditableState`), matching the hidden signal chips on locked and graded boards.
- The legacy game highlights strip stays visible under a signal filter but narrows to matching rows; Phase 3 should keep that behavior when replacing it with the Featured Shelf.

## Commit

fix(pick): align signal counts, chips, and shared stats rules

Signal chips should only promise games people can actually see and filter, locked slips should not offer filters that cannot match, and board and research must share one deterministic definition of a stats edge.
