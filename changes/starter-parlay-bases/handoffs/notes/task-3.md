### Done

- Added the shared `starter-bases-shelf` partial in `web/templates/partials.html` with card badges, parlay grade, combined chance and odds, profit/boost previews, compact leg rows, SGP note, and `data-track="starter-base-add"` allowlisted in `internal/web/engagement.go`.
- Empty-slip hub highlights now serve `Loader.LoadStarterBases` through `slipStarterShelfView` when the viewer has no legs and at least two slots remain, removing the manual 2–6 leg bar and risk controls from unconstrained empty slips.
- Co-Op open-slot caps (`MaxLegs`), teammate visible legs (`SlipLegs`), Versus `ExactLegs` plus per-leg/ticket hit-chance bounds, and active Boost goals all flow into `StarterBaseOptions`; Best Fits stays in place once the viewer has legs, and one-slot empty slips fall back to clean single legs.
- Expanded `versusRuleBounds` to return both per-leg and ticket bounds and updated both current callers.
- Added hub integration tests for empty-slip load-to-Best-Fits, Co-Op teammate preservation/open-slot caps, Versus per-leg privacy, and Versus ticket bounds.

### Deviations

- Explicit `risk` or `legs` query parameters on an empty slip still route through the legacy highlights path (unless a Boost goal is active) so the slump-nudge `Try Safe highlights` link and existing risk-query behavior keep working; plain empty-slip loads use the Starter Bases shelf.
- The single-slot empty-slip fallback forces single-leg highlights and disables parlay cards so it shows clean single legs rather than disabled parlay cards.
- Added `Matchup` to `LegHighlightView` and `RefreshURL` to `HighlightsView` to support the shelf cards and board-updated polling without new template-only helpers.

### Open issues

- None.

### Next-phase notes

- `StarterShelfView` is reusable for the pick slate, game detail, and Build screen; set `PostURL`, `ActionLabel` (for draft creation), `From`, `Include`, and `HxTarget` as needed. The shelf partial renders section heading/cards and the batch-add form with hidden `legs[i][...]` fields.
- `HighlightsView.Starter` takes precedence in `highlights-strip`; when its `Bases` are empty the template keeps a hidden `#slip-highlights` polling wrapper rather than rendering a visible shelf.
- `starterBatchForms`/`starterBatchLegCount`/`starterBatchLegOdds` test helpers and seeded hub line odds live in `internal/web/starter_bases_hub_test.go` for reuse by pick-board tests.

### Commit

feat(web): render starter bases on slip hub

Empty slips now start from named, priced-first parlay styles instead of generic risk toggles and a manual leg-count bar, while constrained Co-Op, Versus, and Boost flows keep their rules enforced.
