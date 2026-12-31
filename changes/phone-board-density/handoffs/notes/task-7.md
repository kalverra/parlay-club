## Done

- Conformed Research templates (`research_bet.html`, `research_game.html`, `research_player.html`, `player.html`, and the research/game/player partials) to `.ui-card-pad`, compact headers and spacing, wrapped primary names, compact market-selector chips, hairlines for player match and research line lists, and `44px` controls for details summaries, selects, and dialog close/actions.
- Conformed Record Book templates (`record.html`, `record_group.html`, `record_member.html`, `record_parts.html`, `record_profile.html`) to compact headers with season selects on the same row, `.ui-segmented` mode controls, `.ui-card-pad` totals/charts/stat cards, `.ui-row-list` / `.ui-row-item` standings and history rows, compact week-member chips, and wrapped member/slip/selection names.
- Preserved all existing template hooks (`data-record-*`, `data-match-log*`, `data-transparency-*`, `data-chart-*`, `data-player-*`, `data-bet-preview*`, and HTMX targets) and kept Research/DOM output leaner by removing repeated card padding classes.
- Updated the exact class assertions in `layout_test.go` (Record Book heading) and `record_group_layout_test.go` (phone standings list), and verified `go test -short ./internal/web/...` passes.

## Deviations

- `research_game.html` and `research_player.html` are thin wrappers around the shared `research-game` and `research-player` partials, so their density changes landed in `partials.html` rather than those wrapper files.

## Open issues

- Record tag chips (`record-tag-chip`) remain visual `.ui-stamp` buttons without expanded hit areas; later touch audits should either evaluate their row context or add a shared expanded hit-area treatment.
- Some Research inline text links (injury player links, "Full breakdown" links, control check retry) remain text links, and chart SVG point targets stay compact by design.
- Record chart and report tables remain horizontally scrollable inside `overflow-x-auto` wrappers on phones; the wrapper prevents page overflow but internal horizontal scrolling is still expected for wide tables.

## Next-phase notes

- `bankroll.html`, `recap.html`, `groups.html`, and `profile.html` can reuse the same `ui-card-pad` + `space-y-2.5 sm:space-y-4` + wrapped-identity pattern; Recap also needs its html2canvas capture verified after padding changes.
- Research preview partials already used compact padded tiles, so they only received wrapped primary identity fixes; keep future preview markup below the 150 KB page budget.
- Audit checks should count `.ui-chip--compact::after` and `.ui-segmented > *::after` hit extensions, and decide explicitly whether inline text links and SVG chart points are excluded from the raw `44px` box check.

## Commit

feat(ui): compact research and record book

Research and Record Book screens still used ad-hoc card padding, oversized controls, truncated names, and loose list spacing on phones. They now share the phone-first density primitives, compact headers, hairline rows, and wrapped identities used across the rest of the app.
