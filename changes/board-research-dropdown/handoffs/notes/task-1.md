## Done

- Added `ResearchPreviewURL` to `PickRowView` in `internal/web/pick.go` (`pickRowView` and `pickRowFromLeg`) and `LegHighlightView` in `internal/web/slips.go` (`legHighlightView`) using `betPreviewHref`.
- Extracted the shared `bet-research-control` partial in `web/templates/partials.html` with `<details class="group min-w-0 open:basis-full">`, `hx-trigger="click once"`, `hx-target="next [data-bet-preview-body]"`, and fallback to direct `ResearchURL` links.
- Wired `slip-panel` (`Pill: true`), `pick-option`, `pick-ou-option`, and `highlights-strip` single and parlay legs (`Pill: false`) to use `bet-research-control`.
- Updated `TestBetResearchHrefSharedAcrossSurfaces` and added `TestPickBoardResearchControlFallbackAndHighlights` in `internal/web/research_test.go`; verified `good-vibes verify generate`, `good-vibes verify lint`, and `good-vibes verify test` all pass.

## Deviations

The design referenced `PickOptionView` and `pick-row` / `pick-paired-row` / `pick-highlights`, whereas the codebase uses `PickRowView` (`internal/web/pick.go`), `LegHighlightView` (`internal/web/slips.go`), and `pick-option` / `pick-ou-option` / `highlights-strip` (`web/templates/partials.html`). Updated `Context` and `Approach` in `design.md` to match the actual symbols and templates.

## Open issues

None.

## Next-phase notes

The docs task should check `docs/` for any references to pick-board row research links navigating directly to `/research/bet`.
