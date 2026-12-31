## Commit

Fix chance badge colors, guard, and return path

The unlayered trigger rule stripped the chance band ink and weight from pill badges, the acting-ancestor backstop let the trigger's own link navigate alongside a control, and the pick board's starter shelf reused its form marker as a return path. Scoped the drill accent away from chance triggers, prevented navigation before yielding to the control, and gave starter shelf triggers a real board URL.

## Final fixes

- Scoped `[data-term-drill]` accent styling to `:not([data-chance-explain])` and dropped `color`/`font-weight` from the unlayered chance trigger rule, then regenerated `web/static/app.css`.
- Called `event.preventDefault()` in the acting-ancestor backstop before returning, and updated `TestAppJSGuardsStandaloneTermTipsInsideActingControls` to assert the guard prevents navigation and sits ahead of card opening.
- Added `StarterShelfView.ReturnURL` for explain triggers, leaving `StarterShelfView.From` as the batch-add form marker; pick board shelves now return to `pickFromURL(slipID, lockedGameID)` and slip shelves to their pick board.
- Updated `docs/concepts/docs-hub.md` inline term explainer docs for standalone chance badge cards, context notes, extra links, acting-control guard, and `htmx:beforeSwap` close on floating cards only, and linked that section from `docs/concepts/analyzer.md`.
- Verified with `go test ./...`, targeted `go test -race ./internal/web ...`, `go generate ./...`, and `good-vibes docs lint`.
