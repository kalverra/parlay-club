---
slug: slip-builder-redesign
run: 20261230-201508-slip-builder-redesign
outcome: done
generated: 2026-12-30T21:42:05Z
---

# Run summary: slip-builder-redesign

## Outcome

- Status: done
- Branch: slip-builder-redesign
- Close-out: written
- Close: pending
- Final verdict: no final review

## Totals

- Tasks: 15 of 15
- Phases: 5
- Checkpoints: 21
- Duration: 1h24m
- Cost: $3.09
- Fresh input tokens: 5110822
- Cache read tokens: 90909172
- Cache write tokens: 0
- Output tokens: 608205

| Model | Tokens | Cost |
| --- | ---: | ---: |
| fireworks-ai/accounts/fireworks/models/minimax-m4 | 19543212 | $1.93 |
| fireworks-ai/accounts/fireworks/models/deepseek-v4p1-flash-1214 | 77084987 | $1.16 |

## Where the time went

| Bucket | Time | Share |
| --- | ---: | ---: |
| Worker model | 43m35s | 51% |
| Worker commands | 6m8s | 7% |
| Worker other | 8m23s | 10% |
| Gate checks | 3m47s | 4% |
| Review | 20m26s | 24% |
| Other | 2m25s | 3% |

Slowest commands:

| Command | Kind | Count | Time |
| --- | --- | ---: | ---: |
| `good-vibes verify --exec -- go test -race ./...` | other | 1 | 56s |
| `go test -short ./...` | test | 4 | 37s |
| `good-vibes verify test` | other | 4 | 36s |
| `good-vibes verify lint` | other | 3 | 33s |
| `good-vibes verify generate lint test` | other | 1 | 17s |

Duplicate work:

- `go test -short ./...`: 4 runs, 37s; the gate ran `test` 14 times, 1m53s.
## Phases

### Phase 1: Bar tiles as one control

Tasks:

- [x] Add the tile label helper and the `TileTop`, `TileLine`, `OwnerName`, and `Mine` fields to the tray leg view, with unit tests for team, player, spread, moneyline, alt-line, and no-player legs.
- [x] Rebuild `pick-dock` as one button holding the grabber, the tiles grid with its six-cell cap and overflow tile, and a stub with the viewer's own chance, profit, stake label, and price; move the heads-up dots beside the chance, keep the boost chips and Versus line as spans, drop the gauge, and add the dock guard test.
- [x] Reserve the bar's height on `#content` through `--dock-reserve` with its worst-case fallback, add the bar's component styles, and update the dock tests in `pick_test.go`, `draft_slips_test.go`, `featured_shelf_mount_test.go`, `starter_bases_pick_test.go`, and `pick_boost_test.go` to the tile and stub markup; update the dock paragraph in `docs/concepts/slips.md`.

Phase totals: 4 checkpoints, 16m35s, $0.80, 22566956 input / 158930 output / 21584076 cache read / 0 cache write tokens

Checkpoints: task-1, task-2, task-3, phase-1-review-2 Review fixes: 1 Integration checks: 0

#### Done

### Task 1: Add the tile label helper and the `TileTop`, `TileLine`, `OwnerName`, and `Mine` fields…

- Added `tileLabels` in `internal/web/pick_tiles.go` to derive a tile's short top and line from a leg's own columns and the market catalog.
- Added `TileTop`, `TileLine`, `OwnerName`, and `Mine` to `TrayLegView`, and populated `TileTop`, `TileLine`, and `Mine` in `buildTrayLegs`.
- Added table-driven unit tests in `internal/web/pick_tiles_test.go` for team, player, spread, moneyline, alt-line, multi-touchdown alt, no-player, short-label fallback, and suffix cases.

### Task 2: Rebuild `pick-dock` as one button holding the grabber, the tiles grid with its six-cell…

- Rebuilt `pick-dock` as one `ui-dock-bar` button holding the grabber, a capped tile grid with an overflow tile, the stub's chance, price, stake label, and profit, and the cues.
- Moved the heads-up dots beside the stub's chance, kept boost rule chips and the Versus target line as spans inside the button, and removed the chance gauge, bar, and factor-dot container.
- Added `PickDockView.TileLegs` and `TileOverflow` in `internal/web/pick_tiles.go` to cap the grid at six cells, with unit tests at 3, 6, 7, and 20 legs.
- Added `TestPickDockHasOneActingControl` in `internal/web/pick_test.go` to walk the rendered dock and allow only the bar button as an acting element.
- Updated existing dock assertions in `pick_test.go`, `draft_slips_test.go`, `featured_shelf_mount_test.go`, and `starter_bases_pick_test.go` to the tile and stub markup.

### Task 3: Reserve the bar's height on `#content` through `--dock-reserve` with its worst-case…

- Added the `--dock-reserve` fallback and the phone `#content:has(.ui-pick-page)` padding rule in `input.css`; wide pick/build pages dropped the fixed `8.5rem` base padding while keeping the `lg` wide padding.
- Added a `ResizeObserver` in `app.js` that writes `--dock-reserve` from the dock bar height, tab bar height when present, and one rem, wired on first load, HTMX swaps/OOB swaps, and window resize.
- Added the dock component styles: bar grid with grabber, capped three-column tiles, ticket stub, cues, empty state, and a desktop in-flow layout without the grabber.
- Updated the dock tests in `pick_test.go`, `draft_slips_test.go`, `pick_boost_test.go`, and the static/layout/embed tests to assert tile/stub markup, the overflow tile, the reserve script contract, the CSS fallback/rule, and compiled dock classes.
- Updated the dock and pick-board reserve paragraphs in `docs/concepts/slips.md`.

### Phase review fix

- Keyed the `--dock-reserve` rule to `#content:has(.ui-pick-dock)` instead of `.ui-pick-page`, so pages with a dock (`player.html`) reserve its height and pages without one keep the normal padding; updated the two `web/embed_test.go` assertions.
- Added `min-height: 2.75rem` to `.ui-dock-bar` and asserted the compiled rule in `web/embed_test.go` alongside the other tap-floor checks.
- Asserted the dock's full accessible name (leg count, implied chance, profit) in `TestPickDockShowsTheCombinedPriceOfYourLegs`.
- Corrected the dock paragraph in `docs/concepts/slips.md` to say tiles cover each of the viewer's legs.
- Updated the `GET /slips/{id}/pick/dock` description in `docs/reference/routes.md` to the tile grid, stub, and boost/Versus cues.

### Phase 2: The sheet's two numbers and the stake

Tasks:

- [x] Add `TicketView` and the chance formatter that never prints `0%`, and render the sheet's hero from them: chance, profit with the stake label, price small, stake chips beside; cover the formatter's boundaries in a unit test.
- [x] Teach `applyPreviewStake` and `restoreTrayPayoutStake` to update the bar's stub and the sheet's hero together, through the shared `data-payout` hooks and one dollar formatter, and assert the script contract in `static_test.go`.
- [x] Fold the staircase into a `How chance adds up` disclosure that keeps the existing card inside it, drop the sheet's reply header, multiplier, and total return, and update the tray's payout and review tests in `pick_test.go` and `docs/reference/routes.md`.

Phase totals: 4 checkpoints, 17m15s, $0.79, 26329728 input / 139678 output / 25210182 cache read / 0 cache write tokens

Checkpoints: task-4, task-5, task-6, phase-2-review-2 Review fixes: 1 Integration checks: 0

#### Done

### Task 4: Add `TicketView` and the chance formatter that never prints `0%`, and render the…

- Added `TicketView` and `TicketLegView` in `internal/web/pick_ticket.go`, filled `PickDockView.Ticket` in `dockFrom` from the viewer's legs, the chance breakdown, combined odds, and preview stake, and exposed `PriceChance()` / `HeroPriceChance()` helpers so both templates render through the shared `price-chance` partial.
- Added `formatTicketChance`, which never prints `0%` and reads `<1%` below half a percent, with boundary tests at `0.004`, `0.005`, `0.5`, and `0.52` plus zero, certain, and over-99 cases.
- Rebuilt the tray sheet hero from `Ticket`: the chance is the large number, the price sits small beside it, the profit line splits the stake label and profit behind `data-payout-label` and `data-payout-profit`, and the stake chips sit beside the hero.
- Rebuilt the dock stub's chance and profit from `Ticket` too, with shared `data-payout` / `data-decimal-odds` hooks so the bar and sheet cannot drift.
- Updated dock and tray tests to the new markup, asserting the hero and stub agree and that the old multiplier and total-return line are gone.

### Task 5: Teach `applyPreviewStake` and `restoreTrayPayoutStake` to update the bar's stub and the…

- Taught `applyPreviewStake` to update every `[data-payout]` container in the document, reading each container's `data-decimal-odds` and writing `[data-payout-label]` and `[data-payout-profit]` through `formatPreviewDollars`.
- Updated `restoreTrayPayoutStake` to find `[data-payout]` containers in the swapped root and matching root, so the bar stub and sheet hero both pick up the saved stake after a swap or first load.
- Removed `data-tray-payout` and `data-payout-preview` from the sheet hero along with the duplicate `data-decimal-odds` on its profit line; the click handler now resolves the tapped chip's `[data-payout]` container.
- Dropped the unused `formatPayoutPreviewLine` helper so one dollar formatter handles both surfaces.
- Added `TestAppJSPreviewStakeSyncsTheDockAndSheet` in `internal/web/static_test.go` and updated tray payout assertions in `pick_test.go`.

### Task 6: Fold the staircase into a `How chance adds up` disclosure that keeps the existing card…

- Wrapped the tray's existing `slip-compounding-card` staircase in a `details` disclosure whose summary reads `How chance adds up` followed by the ladder percents (`data-tray-ladder`, `data-tray-ladder-summary`).
- Dropped the sheet's `Your picks` header and kept the pick count as a progress line below the legs (`data-tray-progress`).
- Updated the tray payout and review assertions in `pick_test.go` to pin the disclosure and the removed header.
- Rewrote the tray and dock paragraph in `docs/reference/routes.md` to describe the shared chance and profit, stake chips, and the `How chance adds up` disclosure.

### Phase review fix

- Removed `formatTicketChance` and formatted the ticket chance through the analyzer's exported `FormatBreakdownPct`; moved the boundary test into `internal/analyzer/breakdown_test.go`.
- Changed the analyzer's `formatHitPercent` lower boundary to round-based half a percent so both the ticket hero and every leg pill print the same value, and updated the analyzer docs.
- Deleted the dead `PickDockView` fields (`Combined`, `CombinedDecimal`, `CombinedAmerican`, `CombinedPriceChance`, `ProfitPreview`, `ReturnPreview`) and their writes, keeping one `combinedHit` for the ticket's implied flag and refreshing the price-guard reason.
- Added `dockOverflowCount`, shared by `PickDockView.TileOverflow` and `TicketView.Hidden`, and asserted the shared count in `pick_tiles_test.go`.
- Updated `docs/concepts/slips.md` and `docs/concepts/analyzer.md` to describe the header-less sheet hero and the `How chance adds up` disclosure around the staircase card.

### Phase 3: Leg rows open their own detail

Tasks:

- [x] Render each leg as a `details` whose summary holds the name, line, odds, chance pill, and Price tag label as spans only, and whose content holds `leg-review-pills`, the split-line badge, line movement with the Sync line form, the take summary and action, and the Remove form or Locked label; add the handler test that the summary holds no acting element and the content holds every receipt the fixture has.
- [x] Add the heads-up lines from existing analyzer copy: slip-level findings with the same-game note, a leg's construction findings under its row, and a Rip Off leg's verdict; render `slip-review-tags` without the card wrapper and without findings already shown as notes.
- [x] Update the tray markup tests in `pick_test.go`, `draft_slips_test.go`, and `pick_boost_test.go`, and the tray paragraph in `docs/concepts/slips.md`.

Phase totals: 4 checkpoints, 19m13s, $0.69, 25152894 input / 156130 output / 23718730 cache read / 0 cache write tokens

Checkpoints: task-7, task-8, task-9, phase-3-review-2 Review fixes: 1 Integration checks: 0

#### Done

### Task 7: Render each leg as a `details` whose summary holds the name, line, odds, chance pill…

- Rendered each tray leg as a `<details data-leg-row>` whose `<summary class="ui-leg-row">` holds only spans: side badge, name, line, odds, chance pill, and Price tag label with its class.
- Moved `leg-review-pills`, the split-line badge, lint badges, line movement with the Sync line form, the take summary and action, and the Remove form or Locked label into `.ui-leg-detail`.
- Added `RowName`/`RowLine` to `TrayLegView` via a pure `legRowLabels` helper with table tests, and added the `.ui-leg-row`/`.ui-leg-detail` component styles.
- Added `TestPickTrayLegRowsAreDisclosuresWithReceiptsInTheDetail`, which asserts every summary tag is a span and the detail holds each receipt, take action, Sync line form, split-line badge, and Remove form the fixture produces.
- Updated three existing tray assertions that matched a combined selection string to use `visibleText` now that name and line are separate spans.

### Task 8: Add the heads-up lines from existing analyzer copy: slip-level findings with the…

- Added a slip-wide heads-up line below the ticket hero that carries each yellow construction finding's title and detail plus the same-game straight-math note (moved out of the hero), using the existing analyzer copy.
- Replaced the per-leg lint badge links inside the detail with sentence notes under each leg row, and added the Rip Off leg's existing `Value.Verdict` under its row.
- Rendered `slip-review-tags` directly in both draft and non-draft tray footers, dropping the `slip-review` card wrapper and clearing construction findings already shown as notes so only the grade and pacing tags remain; kept a `#construction-review` anchor target on the leg list when findings exist.
- Added `.ui-slip-notes`, `.ui-slip-note`, `.ui-leg-notes`, and `.ui-leg-note` styles and regenerated `web/static/app.css`.
- Added `TestPickTrayHeadsUpLinesCarryAnalyzerCopy` and updated the tray findings tests in `pick_test.go` for the new note markup.

### Task 9: Update the tray markup tests in `pick_test.go`, `draft_slips_test.go`, and…

- Updated the tray markup tests in `pick_test.go`, `draft_slips_test.go`, and `pick_boost_test.go` to assert the redesigned sheet: disclosure leg rows (`data-leg-row`, `ui-leg-row`), slip-wide heads-up notes (`data-tray-slip-notes`, `data-slip-note`), per-leg heads-up notes (`data-leg-notes`, `data-leg-note`), the ladder disclosure, progress placement, and the absence of the old reply header and lint-badge links.
- Moved the drift and Sync line assertions into the leg detail and added summary/detail checks where the row now splits.
- Renamed the stale `TestPickTrayRendersQuadrantCompoundingChanceBarsAndLintBadges` to `TestPickTrayRendersLadderDisclosureAndHeadsUpLegNotes` and refreshed stale test comments.
- Rewrote the tray paragraph in `docs/concepts/slips.md` to describe the header-less hero, bankroll chip, slip-level heads-up lines, ladder disclosure, disclosure leg rows with receipts and actions inside, and the note-filtered tag strip.

### Phase review fix

- Colored per-leg lint notes by severity with `.ui-leg-note[data-lint-severity="red"]` and `[data-lint-severity="green"]` rules, regenerated `web/static/app.css`, and dropped the unused `TrayLintBadgeView.Class` field with its stale badge comment.
- Tightened the summary tag guard regex in `internal/web/pick_tray_row_test.go` so it requires a letter to start a tag name, keeping `<1%` chance text from reading as markup.

### Phase 4: The shared ticket

Tasks:

- [x] Add `ticketLegs` and fill `TicketView` from it: the ticket's legs with owner names, the whole-ticket chance and price, and the without-yours chance and price; render the without-yours line on the bar and in the sheet, and unit test the selector for a draft, a solo slip, a Co-Op slip, and a Versus slip before and after the reveal.
- [x] Mark a teammate's tile with their name and a distinct border, and make the ladder disclosure say it covers the viewer's own legs on a shared slip; add a Co-Op handler fixture for the bar and the sheet, and keep `pick_versus_test.go` green.
- [x] Update the Co-Op paragraphs in `docs/concepts/slips.md`.

Phase totals: 4 checkpoints, 22m4s, $0.59, 17045835 input / 115004 output / 15894422 cache read / 0 cache write tokens

Checkpoints: task-10, task-11, task-12, phase-4-review-2 Review fixes: 1 Integration checks: 0

#### Done

### Task 10: Add `ticketLegs` and fill `TicketView` from it: the ticket's legs with owner names…

- Added `ticketLegs`, returning every visible leg on Co-Op and the viewer's own legs on Versus regardless of reveal, with unit tests for a draft, solo, Co-Op, and unrevealed/revealed Versus slip.
- Filled `TicketView` from `ticketLegs`: tiles carry owner names and `Mine`, the whole-ticket chance/price/profit and implied flag come from the ticket scope, and `Shared`, `TheirsChance`, `TheirsPrice`, and `ShowEffect` come from the ticket's non-viewer legs.
- Rendered the bar tiles from `Ticket.TileLegs` / `Ticket.Hidden` and added the without-yours line (`Ticket.EffectLine`) to both the bar and the sheet hero.
- Updated the Co-Op dock fixture test to assert whole-ticket tiles, numbers, and the without-yours line on both surfaces, and adjusted the tile-cap test to `TicketView`.

### Task 11: Mark a teammate's tile with their name and a distinct border, and make the ladder…

- Marked teammate tiles on the dock with the owner's name (`data-dock-tile-owner`) and a distinct dashed `ui-dock-tile--theirs` border styled for every theme.
- Scoped the tray ladder disclosure on shared slips with a `your own legs` note (`data-tray-ladder-scope`) while keeping solo ladders unchanged.
- Added `TestPickCoOpDockMarksTeammateTilesAndSheetScopesLadder`, a Co-Op handler fixture covering the bar's teammate tile and whole-ticket effect line plus the sheet's viewer-scoped ladder and leg rows; kept `pick_versus_test.go` green.
- Updated the Co-Op dock, tray, and ladder paragraphs in `docs/concepts/slips.md`, and asserted the new dock modifier styles compile in `web/embed_test.go`.

### Task 12: Update the Co-Op paragraphs in `docs/concepts/slips.md`.

- Clarified the Co-Op dock and tray paragraph in `docs/concepts/slips.md`: the tiles and hero cover the whole shared ticket while the sheet's leg rows stay the viewer's own, and an empty ticket shows the empty-state copy.
- Updated the construction linter paragraph to match the tray: only findings naming a viewer leg appear, with yellow findings as slip-wide heads-up lines and red/green findings under their leg rows.

### Phase review fix

- Worded the dock button's accessible name as `legs on the ticket` on shared slips and appended the without-yours effect line when it shows, updating the Co-Op assertion.
- Removed the redundant `stakeLabel` parameter from `buildTicketView`; it now formats `StakeLabel` from `previewStake` beside the profit.
- Dropped the duplicate overflow assertion in `TestDockTileCapAndOverflow` and pinned `TicketView.Hidden` directly.
- Added a Co-Op handler test with only a teammate's legs asserting no dock or tray effect line, plus a `buildTicketView` table test for zero, one, and all viewer legs.

### Phase 5: One save

Tasks:

- [x] Replace the two commit buttons with `Save slip` (`lock=1`, `data-track="commit-draft-lock"`) and the lock line, rename `Clear draft` to `Clear all selections`, and update `draft_slips_test.go` for the single save and the stored `LOCKED` status.
- [x] Make `commitDraft` always commit locked, remove `commit-draft` from the engagement allowlist, and update the commit row in `docs/reference/routes.md`.
- [x] Correct the Draft slip entry in `GLOSSARY.md`, whose sentence about committing as open or locked no longer holds, and the draft paragraph in `docs/concepts/slips.md`.

Phase totals: 5 checkpoints, 8m48s, $0.21, 4602377 input / 33257 output / 4227980 cache read / 0 cache write tokens

Checkpoints: task-13, task-14, task-15, phase-5-review-2, final Review fixes: 1 Integration checks: 0

#### Done

### Task 13: Replace the two commit buttons with `Save slip` (`lock=1`…

- Replaced the draft tray's `Save & lock` and `Save open` buttons with one `Save slip` button carrying `name="lock" value="1"` and `data-track="commit-draft-lock"`, and added the lock note under it.
- Renamed `Clear draft` to `Clear all selections` while keeping the existing discard form and `discard-draft` tracking name.
- Updated `draft_slips_test.go` to assert the single save control, the lock note, the renamed clear action, and a stored `LOCKED` status on the post-removal commit path.

### Task 14: Make `commitDraft` always commit locked, remove `commit-draft` from the engagement…

- Made `commitDraft` always pass `lockNow=true` to `Slips.CommitDraft`, ignoring any `lock` form field, and always kick export enrichment on success.
- Confirmed `commit-draft` is gone from the engagement allowlist and no template uses it; the template markers test passes with only `commit-draft-lock` remaining.
- Updated the `POST /slips/{id}/commit` row in `docs/reference/routes.md` to say it always locks a Draft slip.
- Updated the draft flow tests to post without a `lock` field and still assert the slip is stored `LOCKED`.

### Task 15: Correct the Draft slip entry in `GLOSSARY.md`, whose sentence about committing as open…

- Corrected the Draft slip entry in `GLOSSARY.md` so it says drafts commit as a `LOCKED` slip, not `OPEN` or `LOCKED`.
- Rewrote the draft paragraph in `docs/concepts/slips.md` for the single **Save slip** action, its lock note, and **Clear all selections**.

### Phase review fix

- Dropped the unused `data-draft-lock-note` hook from the draft tray lock line.
- Removed the duplicate `commitForm2` from `draft_slips_test.go`; the second commit request reuses `commitForm`.
- Added the `# Task 15 handoff` title to `task-15.md`.

## Final gate

- Rounds used: 1; verify failures: 0
- Final verify: passed
- Open issues: none

## Ship

- Sync: none
- Recipe: ask
