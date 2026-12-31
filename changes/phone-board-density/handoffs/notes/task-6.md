## Done

- Conformed `slip.html`, `slip_manage.html`, and `share.html` to phone-compact spacing (`.ui-card-pad`, `space-y-2.5 sm:space-y-3/4`), wrapped slip/selection/member identities with `.ui-identity-wrap`, and moved the slip-type toggle onto `.ui-segmented` and manage shortcuts onto `.ui-chip--compact`.
- Conformed `slip-panel` in `partials.html`: sibling switcher links now use compact chips inside the scroll strip (expanded `44px` hit areas), slip headers use `.ui-card-pad` with wrapped titles, header Share/overflow/Refresh/wager controls gained compact chip or expanded hit areas, and leg rows/names/selection text wrap instead of truncating.
- Tightened `versus-board` and `slip-share-view` cards, hairlines, headers, and leg rows while removing truncation from primary identities; added compact spacing to `slip-export`, `slip-activity`, and the share dialog controls.
- Conformed `pick-tray` padding, stake chips (`.ui-chip--compact`), wrapped `.ui-leg-name`, footer, and primary actions; tightened `.ui-dock-bar` phone padding in shared CSS while restoring `1rem` inline padding from `640px`.
- Updated `layout_test.go` (placeholder slip heading) and `export_test.go` (export card padding), regenerated `web/static/app.css`, and verified `go test -short ./...` passes.

## Deviations

- None. The shared `.ui-leg-name` rule now wraps instead of ellipsis so every tray leg uses the wrapped identity contract without needing template duplication.

## Open issues

- `.ui-chip--compact` stake chips in `pick-tray` use vertical `::after` hit extensions; if additional rows are added directly above/below the stake strip, keep at least `8px` separation so hit boxes do not overlap.
- `pick-dock` tiles keep their compact one-line ellipsis summaries; only the dock bar padding was tightened because the tiles are fixed-height summary chips rather than primary leg rows.
- `versus-board` leaderboard still uses `divide-y` list markup rather than `.ui-row-list` / `.ui-row-item` so its existing row hooks stay unchanged.

## Next-phase notes

- Research and Record Book sweeps can reuse the compact header/row patterns from slip-panel and share, plus `.ui-chip--compact` in wrapped groups with `gap-y-2` so expanded hit areas stay separate.
- The `phone-audit` touch check should count `.ui-chip--compact::after`, `.ui-segmented > *::after`, and `after:-inset-2` overflow-menu hit areas as well as raw element heights.
- `.ui-card-pad` is now used on slip, share, export, state, and dialog cards; later screens can adopt it without extra media queries.

## Commit

feat(ui): compact slip, share, and pick tray screens

Slip, share, and tray views still spent phone space on large card padding, oversized header actions, and clipped leg names. They now share the compact cards, compact-chip sibling/filter controls, and wrapped primary identities used across the phone sweeps.
