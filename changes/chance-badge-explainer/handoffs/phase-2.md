# Phase 2: Phase 2: Free badges explain themselves

## Done

### Task 4: Add the explain-trigger partial and the kind table, wrap the chance span at free…

- Added the `chance-explain` explain-trigger partial and the six-kind table (`leg`, `leg-implied`, `live`, `combined`, `combined-implied`, `historical`) with glossary entry, context note, and calibration or live-docs link lookup.
- `price-chance` now wraps only the chance span in the trigger when a free call site marks its kind, keeping the outer span, aria label, `ChanceClass`, and price `data-live-key`; free `hit-chance-pill` sites use `hit-chance-pill-explain`.
- Wrapped free Hit chance call sites across the slip, pick, tray, featured shelf, highlights, Record Book, recap, market eval, bankroll, week, research, live, and share templates, while leaving badges inside acting controls untouched and receipts unchanged.
- Added `From` return paths for movement and split-line triggers, including a `PlainChance` opt-out for split-line badges rendered inside game card links.
- Added unit tests for the kind table, trigger markup and fallbacks, wrapped `price-chance`, and the pill explain trigger.

### Task 5: Add the lead drill link and the calibration link inside `data-chance-receipt`, keeping…

- `leg-review-pills` receipts now render, inside `data-chance-receipt`, a lead drill link ("What hit chance means") to the matching glossary entry with the kind's context note and calibration link, plus a plain "See how accurate these chances are" link to the calibration page. The source label, summary, payout share, and payout multiple stay intact.
- Added `explainHitChanceReceipt` and `chanceExplainLinkHref` in `internal/web/chance_explain.go` to build both links from the shared kind table and to place `?from=` before any fragment.
- Added template tests for fair and implied receipts, receipts with no return path, and empty chances, plus a unit test for return-path placement on a fragment link.

### Task 6: Add the page-render guard over the fixture list with a per-surface presence assertion…

- Added `TestChanceExplainBadgesNeverNestInsideActingControls` in `internal/web/chance_badge_guard_test.go`, rendering fixtures for the pick board, build, slip hub, build bet, research, Record Book, recap, market eval, bankroll, week, Pick-Em, search, export, share, and live.
- The guard parses rendered HTML and fails when a `data-chance-explain` anchor sits inside a button, `a[href]`, summary, label, form control, or existing `details[data-term-tip]`, while asserting each free surface still renders at least one trigger and receipt fixtures keep their source label, payout share, payout multiple, lead drill link, and calibration link.
- Added `TestChanceExplainBadgeGuardFlagsActingAncestors` to prove the scanner catches every forbidden ancestor and allows free badges and disclosure bodies.
- Updated `docs/concepts/analyzer.md` and `docs/reference/routes.md` to describe free badge term cards, acting-control fallback, and the receipt lead and calibration links.

### Phase review fix

- `[data-chance-explain]` now inherits color and font weight, so free pill triggers keep their chance-band ink instead of taking the unlayered drill-link accent color.
- `SlipPage.From` carries the return path for a slip render: `/slips/{id}` on the authenticated page and `/s/{token}` on the public share page, used by share-view chance triggers, autopsy links, leg review links, split-line links, and line-movement links.
- `versus-board` now receives `From` in its dict and uses it for all five free chance triggers, so revealed versus shares return public viewers to `/s/{token}` instead of the private slip.
- `live-panel` chance triggers return to `/live`, and `GamePropsView.From` uses `pickFromURL` when the props view carries a slip and `/build/games/{id}` otherwise.
- `docs/concepts/analyzer.md` now says "Every free chance badge explains itself."

## Deviations

### Task 4

- The shared split-line badge is rendered both in free comparison rows and inside the pick board's game card link. `SplitLineParts.PlainChance` keeps that game-card instance plain while free split-line comparisons open the card.

### Task 6

- The fixture list also covers `/build` alongside `/build/bet` and the player research sheet, so the build shelf triggers are guarded too.
- The research fixture uses `/build/players/{id}`, which renders no chance badges; it is covered by the no-nesting guard only.
- The live fixture includes a scheduled leg beside the live leg because a live-progress leg hides its chance and falls back to a price-only pair, leaving the scheduled leg to prove live-page triggers still render.
- `docs/reference/routes.md` raised its `max_lines` budget from 920 to 930 and updated the reason to cover the new chance-badge prose.
- Fixed the gate lint by running the guard subtests in parallel and dropping the unused `time.Time` result from the existing `seedRecordChanceGame` test helper.

## Open issues

### Task 4

- The `leg-review-pills` receipts still show only their source label, payout share, and payout multiple; the lead drill link and calibration link inside `data-chance-receipt` belong to the next task.
- Price pairs rendered with `withoutChance` (and the best-fit card's hidden price pair) stay plain because they have no visible chance span to explain.

## Next-phase notes

### Task 4

- For the receipt links, use the existing `LegReviewView.From` as the return path and build the glossary or calibration hrefs from the registry/kind table.
- The page-render guard can now look for `data-chance-explain`; free split-line comparisons carry it, while game-card split lines and the tray summary chance stay plain.
- Live rows with a live pair still show price-only `price-chance`, so their trigger falls back to a plain span; live `data-chance-explain` anchors use `/docs#sys-live` rather than the calibration page.

### Task 5

- Receipt lead links are bare `data-term-drill` anchors like the price tag receipt pattern and deliberately carry no `data-chance-explain`; only free badge triggers carry that marker. The page-render guard can assert receipts keep `data-chance-receipt`, `data-term-drill="hit-chance"`, the matching context, the calibration link, and the three existing receipt fields.
- The receipt lead label is `What hit chance means`, the calibration label reuses `chanceExplainLinkLabel` ("See how accurate these chances are"), and both links forward `LegReviewView.From` as `?from=` when it is a safe path.
- `docs/concepts/analyzer.md` and `docs/reference/routes.md` still need the Task 6 prose update describing what a chance badge does.

### Task 6

- The page-render guard lives in `internal/web/chance_badge_guard_test.go`; add new fixtures to its table when new surfaces render chance badges.
- Receipt checks locate `data-chance-receipt` blocks and assert the payout share only on slip-context fixtures, where the analyzer supplies it.

### Phase review fix

- Shared slip renders read `.From` on `SlipPage` for return paths; share-only surfaces, including `versus-board`, should pass the public `/s/{token}` path through their dict or `slipPageOptions.from` rather than building `/slips/{id}`.
- The share, versus-share, live, and locked game-props fixtures assert their return paths.

## Files touched

- `docs/concepts/analyzer.md`
- `docs/reference/routes.md`
- `internal/web/chance_badge_guard_test.go`
- `internal/web/chance_explain.go`
- `internal/web/chance_explain_test.go`
- `internal/web/games.go`
- `internal/web/games_test.go`
- `internal/web/movement.go`
- `internal/web/pick.go`
- `internal/web/player.go`
- `internal/web/price_chance.go`
- `internal/web/record_price_chance_test.go`
- `internal/web/render.go`
- `internal/web/research.go`
- `internal/web/share.go`
- `internal/web/slips.go`
- `web/static/app.css`
- `web/tailwind/input.css`
- `web/templates/bankroll.html`
- `web/templates/market_eval.html`
- `web/templates/media.html`
- `web/templates/partials.html`
- `web/templates/recap.html`
- `web/templates/record_group.html`
- `web/templates/record_member.html`
- `web/templates/record_parts.html`
- `web/templates/research_bet.html`
- `web/templates/week.html`

## Run log

- Mode: 
- Checkpoints: task-4, task-5, task-6, phase-2-review-2, phase-2-review-3
- Verify: verify passed: gv-fix reused, changed: docs/concepts/analyzer.md, generate 500ms, mod 0s, lint reused, changed: internal/web/chance_badge_guard_test.go, test 8.1s, betterleaks 100ms; skipped: actionlint (no matching files), shellcheck (no matching files), hadolint (no matching files), weekly-stats-test (no matching files)
- Rounds used: 3 of 3; verify failures: 1
