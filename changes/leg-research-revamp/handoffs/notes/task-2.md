## Done

- Removed `PickPlayerView.Tags` and `PickRowView.Badge` from `internal/web/pick.go` and stripped all pick-board player tag pills, option badge pills, and the `?` badges help bubble from `web/templates/partials.html` (preserving Grade-section headers and `Row.ComboWarning`).
- Removed `Signal`, `SignalChips`, `ResearchCardView.Badge`, `BetResearchView.Badge`, `normalizeResearchSignal`, and `researchSignalChips` from `internal/web/research.go`, ignoring legacy `?signal=` query parameters without error or URL echo.
- Removed the `Signals` chip bar, hidden `signal` inputs, and card/bet badge pills from `web/templates/partials.html` and `web/templates/research_bet.html`.
- Removed the `badges` docs topic from `internal/web/docs.go` and the `#suggestions` section and nav link from `web/templates/analyzer_guide.html`.
- Updated `internal/web/docs_handlers_test.go`, `internal/web/docs_test.go`, `internal/web/help_bubble_test.go`, and `internal/web/research_test.go` (including a test for `GET /research/explore?signal=role_bump` returning HTTP 200 without a `Signals` bar or `signal=` push URL), with `go test -short ./...` and `golangci-lint run ./...` passing.

## Deviations

- Also removed the `"badges"` section assertion in `internal/web/docs_test.go` (`TestDocsHubSectionsAreUniqueAndComplete`) and `"sys-badges"` in `internal/web/docs_handlers_test.go` (`TestDocsHubRendersSectionsAndAnchors`) alongside `#suggestions`, since the `Pick-board badges` system section in `internal/web/docs.go` linked directly to `/docs/grading#suggestions`.

## Open issues

- None.

## Next-phase notes

- The inline preview (`GET /research/bet/preview`), shared `BetLineStory` builder, and consolidated `research_bet.html` layout can now build cleanly on the cleaned-up explorer cards and bet view.

## Commit

Remove pick-board pills, signal bar, and badge docs

Priced-in suggestion pills and signal filters cluttered the pick board and research explorer after board-layer signal badges were retired. Removing the remaining view fields, template markup, help bubble, and docs section keeps the UI focused on prices and plain-fact context while ignoring legacy `?signal=` links.
