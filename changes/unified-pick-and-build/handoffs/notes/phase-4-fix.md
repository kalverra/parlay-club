## Done

- Gave the `research-game` and `research-player` partials their own root IDs, pointed the manual match form and player market/window chips at them with `hx-swap="outerHTML"`, and removed the stale `#research-panel` targets.
- Made plain (non-HTMX) visits to `GET /build/games/{id}` and `GET /build/players/{espnID}` render full pages with a back link, while HTMX requests still get the bare fragment, and documented the behavior.
- Guarded the pick page dock, tray sheet, boost bar, dialogs, and `data-slip-id` on a resolved slip so a no-week `/build` visit renders a clean empty state with no `/slips/0` links.
- Deleted the dead Best Fit proof view models, branches, and `formatOdds` allowlist entries, trimmed `BestFitCardView` and `featuredFitCardViews`, and removed `ClassifyGameScripts` plus its tests.
- Added regression tests for full-page/fragment research sheets, research swap targets, and the no-week Build empty state; `good-vibes docs lint`, lint, and `go test -short ./...` pass.

## Deviations

None.

## Open issues

None.

## Next-phase notes

- `GET /build/games/{id}` and `GET /build/players/{espnID}` are now fragment-first routes that also answer full pages for plain visits; they stay in `nonScreenRoutes` to honor the no-`screenNames` change guard.
- The hub `#slip-highlights` route and legacy highlight templates remain for Phase 4/closure; `internal/research/scripts.go` is gone.

## Commit

fix(build): repair research links and empty state

Plain research links pointed at partial-only routes and the manual match fix swapped a retired panel, so those sheets now resolve cleanly for both full-page and HTMX visits. A no-week Build visit also no longer emits dead dock and tray endpoints, and retiring the old templates left behind proof view models and game-script code that nothing consumed.
