## Done

- Enriched `HomeCard` with member count, `PlayerCountLabel`, `IsSolo`, `HasActiveSlip`, `Mode`, and solo season `RecordSummary`, and split `HomePage` into `SoloCards` and `GroupCards` while keeping `Cards` populated.
- Updated `home()` to load group members, pick the headline slip's display mode, and summarize solo records as `W-L (streak)` from the current season's graded slips.
- Redesigned `home.html` and the `group-list` partial into the arcade `SELECT MODE` view: a double-bordered steel-blue `1P SINGLE PLAYER` hero card and perforated `.ui-ticket-stub` multiplayer cards with mode rails, active emblems, neutral idle rails, and `4P` / `6P` right stubs.
- Added `TestHomeArcadeModeSelect` covering solo/Co-Op/Versus/idle groups, player counts, emblems, record summary, and the HTMX group-list refresh, plus a unit test for solo/group partitioning; regenerated `web/static/app.css`.

## Deviations

None.

## Open issues

- A group whose latest week only has graded slips is treated as idle (`HasActiveSlip` false) while still showing its existing result summary; `Mode` is still populated for that card but templates only render the emblem when `HasActiveSlip` is true.
- The solo hero's double steel-blue border uses inline `--mode-solo*` styles over `.ui-card` so it inherits each theme's mode tokens without adding a new component class.
- `groupWeekSummary` now returns `homeWeekState` instead of a bare label; any future caller should use that struct.

## Next-phase notes

- The `group-list` partial now owns both the solo hero section and `MULTIPLAYER · YOUR GROUPS` section, so HTMX refreshes replace the entire arcade selector.
- `.ui-ticket-stub` is still restricted to top-level cards directly on `--page`; the multiplayer stubs follow that constraint.
- The `mode-emblem` partial is reused for both solo hero and group stubs; pass `HomeCard.Mode` directly.

## Commit

feat(web): add arcade home mode select

The Home screen mixed solo and multiplayer groups in one flat list, hiding which groups play which mode. Splitting solo into a 1P hero and multiplayer into mode-tinted ticket stubs makes mode and player count readable at a glance.
