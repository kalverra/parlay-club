# Phase 4: Phase 4: Research, Record Book, Bankroll, Recap, and Club screens density sweep

## Done

### Task 7: Conform Research templates (`web/templates/research_bet.html`, `research_game.html`…

- Conformed Research templates (`research_bet.html`, `research_game.html`, `research_player.html`, `player.html`, and the research/game/player partials) to `.ui-card-pad`, compact headers and spacing, wrapped primary names, compact market-selector chips, hairlines for player match and research line lists, and `44px` controls for details summaries, selects, and dialog close/actions.
- Conformed Record Book templates (`record.html`, `record_group.html`, `record_member.html`, `record_parts.html`, `record_profile.html`) to compact headers with season selects on the same row, `.ui-segmented` mode controls, `.ui-card-pad` totals/charts/stat cards, `.ui-row-list` / `.ui-row-item` standings and history rows, compact week-member chips, and wrapped member/slip/selection names.
- Preserved all existing template hooks (`data-record-*`, `data-match-log*`, `data-transparency-*`, `data-chart-*`, `data-player-*`, `data-bet-preview*`, and HTMX targets) and kept Research/DOM output leaner by removing repeated card padding classes.
- Updated the exact class assertions in `layout_test.go` (Record Book heading) and `record_group_layout_test.go` (phone standings list), and verified `go test -short ./internal/web/...` passes.

### Task 8: Conform `web/templates/bankroll.html`, `web/templates/recap.html`…

- Conformed `bankroll.html`, `recap.html`, `groups.html`, and `profile.html` to `.ui-card-pad`, compact header/spacing rhythm, `.ui-identity-wrap` for primary names and titles, hairline `.ui-row-list` / `.ui-row-item` lists for ledger entries, Kelly samples, and club members, and `>= 44px` controls including radio tiles, inputs, selects, and inline profile links.
- Switched Bankroll's base-unit presets to `.ui-chip--compact` with `gap-y-2` separation, tightened the settings panels and Recap's share card, and moved Recap's Share Recap and Open Record Book controls onto shared `.ui-btn` classes.
- Updated affected class assertions in `bankroll_test.go`, `slips_test.go`, `contrast_test.go`, `static_test.go`, and `template_components_test.go`.
- Verified `#recap-share-card` html2canvas capture in headless Chrome at `412 × 915` against the synthetic sandbox Week 8 recap: captures rendered non-empty 784px-wide canvases in `paper-turf`, `almanac`, and `redzone` with no horizontal overflow (`scrollWidth = 412`).
- Verified `go test -short ./...` passes across the repository.

### Phase review fix

- Wrapped the mobile Price Tags rows in `record_parts.html` in a `.ui-card.ui-row-list.overflow-hidden` container so rows sit on the card surface with hairline dividers instead of on the page canvas.
- Added `ui-row-item` (and the shared compact `gap-2.5 sm:gap-3` spacing) to `record-versus-slip-rows` so Versus history rows get the dividers drawn by their `.ui-row-list` parent.
- Ran the Record and template tests in `internal/web`; they pass.

## Deviations

### Task 7

- `research_game.html` and `research_player.html` are thin wrappers around the shared `research-game` and `research-player` partials, so their density changes landed in `partials.html` rather than those wrapper files.

### Task 8

- None.

## Open issues

### Task 7

- Record tag chips (`record-tag-chip`) remain visual `.ui-stamp` buttons without expanded hit areas; later touch audits should either evaluate their row context or add a shared expanded hit-area treatment.
- Some Research inline text links (injury player links, "Full breakdown" links, control check retry) remain text links, and chart SVG point targets stay compact by design.
- Record chart and report tables remain horizontally scrollable inside `overflow-x-auto` wrappers on phones; the wrapper prevents page overflow but internal horizontal scrolling is still expected for wide tables.

### Task 8

- Inline links in the Recap awards (`Slip →`) remain compact text links; Profile's bankroll and market-eval links now carry `min-h-11`, and the Profile member switch relies on `.ui-switch::after` for its expanded 44px hit area.
- Bankroll's peer-checked radio tiles use `min-h-11` 44px boxes rather than `.ui-segmented` markup so the existing form and peer-selected styling stay unchanged.

## Next-phase notes

### Task 7

- `bankroll.html`, `recap.html`, `groups.html`, and `profile.html` can reuse the same `ui-card-pad` + `space-y-2.5 sm:space-y-4` + wrapped-identity pattern; Recap also needs its html2canvas capture verified after padding changes.
- Research preview partials already used compact padded tiles, so they only received wrapped primary identity fixes; keep future preview markup below the 150 KB page budget.
- Audit checks should count `.ui-chip--compact::after` and `.ui-segmented > *::after` hit extensions, and decide explicitly whether inline text links and SVG chart points are excluded from the raw `44px` box check.

### Task 8

- The phone audit's touch check should count `.ui-switch::after` and radio tile spans as 44px targets, and should decide whether compact inline text links such as Recap's `Slip →` are excluded.
- Keep `#recap-share-card` free of forms/admin controls and preserve its `data-share-card` / `data-weekly-recap` hooks; the updated responsive padding/spacing class is pinned in `internal/web/contrast_test.go`.
- Updated template anchors in `static_test.go` now expect Profile's `space-y-2.5 sm:space-y-4` section and Groups' `ui-card ui-card-pad space-y-3 sm:space-y-4` card class; reuse those exact patterns for future guard additions.

### Phase review fix

- Any future `ui-row-list` container needs every direct row sibling to carry `ui-row-item`, or dividers disappear.
- Keep row lists that hold variable-height content inside `.ui-card` so dark-canvas themes keep readable text contrast.

## Files touched

- `internal/web/bankroll_test.go`
- `internal/web/contrast_test.go`
- `internal/web/layout_test.go`
- `internal/web/record_group_layout_test.go`
- `internal/web/slips_test.go`
- `internal/web/static_test.go`
- `internal/web/template_components_test.go`
- `web/static/app.css`
- `web/templates/bankroll.html`
- `web/templates/groups.html`
- `web/templates/partials.html`
- `web/templates/player.html`
- `web/templates/profile.html`
- `web/templates/recap.html`
- `web/templates/record.html`
- `web/templates/record_group.html`
- `web/templates/record_member.html`
- `web/templates/record_parts.html`
- `web/templates/record_profile.html`
- `web/templates/research_bet.html`

## Run log

- Mode: 
- Checkpoints: task-7, task-8, phase-4-review-2
- Verify: verify passed: gv-fix 200ms, generate 500ms, mod 0s, lint reused, changed: internal/web/contrast_test.go, test 6.2s, betterleaks 0s; skipped: actionlint (no matching files), shellcheck (no matching files), hadolint (no matching files), weekly-stats-test (no matching files)
- Rounds used: 2 of 3; verify failures: 0
