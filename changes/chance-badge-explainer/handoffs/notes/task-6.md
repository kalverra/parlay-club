# Task 6 note

### Done

- Added `TestChanceExplainBadgesNeverNestInsideActingControls` in `internal/web/chance_badge_guard_test.go`, rendering fixtures for the pick board, build, slip hub, build bet, research, Record Book, recap, market eval, bankroll, week, Pick-Em, search, export, share, and live.
- The guard parses rendered HTML and fails when a `data-chance-explain` anchor sits inside a button, `a[href]`, summary, label, form control, or existing `details[data-term-tip]`, while asserting each free surface still renders at least one trigger and receipt fixtures keep their source label, payout share, payout multiple, lead drill link, and calibration link.
- Added `TestChanceExplainBadgeGuardFlagsActingAncestors` to prove the scanner catches every forbidden ancestor and allows free badges and disclosure bodies.
- Updated `docs/concepts/analyzer.md` and `docs/reference/routes.md` to describe free badge term cards, acting-control fallback, and the receipt lead and calibration links.

### Deviations

- The fixture list also covers `/build` alongside `/build/bet` and the player research sheet, so the build shelf triggers are guarded too.
- The research fixture uses `/build/players/{id}`, which renders no chance badges; it is covered by the no-nesting guard only.
- The live fixture includes a scheduled leg beside the live leg because a live-progress leg hides its chance and falls back to a price-only pair, leaving the scheduled leg to prove live-page triggers still render.
- `docs/reference/routes.md` raised its `max_lines` budget from 920 to 930 and updated the reason to cover the new chance-badge prose.
- Fixed the gate lint by running the guard subtests in parallel and dropping the unused `time.Time` result from the existing `seedRecordChanceGame` test helper.

### Open issues

None.

### Next-phase notes

- The page-render guard lives in `internal/web/chance_badge_guard_test.go`; add new fixtures to its table when new surfaces render chance badges.
- Receipt checks locate `data-chance-receipt` blocks and assert the payout share only on slip-context fixtures, where the analyzer supplies it.

### Commit

test(web): add chance badge render guard

Free chance triggers must never swallow an acting control's tap, and receipts must keep their evidence while gaining the lead and calibration links. The render guard and updated docs lock those behaviors across the main surfaces.
