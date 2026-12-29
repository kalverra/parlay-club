## Commit

fix(web): preserve pick slate state and remove duplicate fields

A `board-updated` slate refresh previously called `ForSlate()` before building the view, which stripped `tf` and `eligible` from `#pick-state` and slate links. Keeping the full `pickState` for rendering and scoping `ForSlate()` strictly to `board.BuildSlate` prevents silent filter drops. Storing the resolved `pickState` on `PickBodyView` also lets `pickResults` emit `Hx-Push-Url` directly via `PageURL` and removes unused copied filter fields from `PickBodyView` and `PickSlateView`.
