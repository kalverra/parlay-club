# Phase 3: Phase 3: Core Sunday screens density sweep

## Done

### Task 5: Conform `web/templates/week.html`, `web/templates/pickem.html`, and…

- Conformed `week.html` to a compact wrapping title/action bar, `.ui-card-pad` summary cards, tighter spotlight ticket-stub layout, hairline `.ui-row-list` / `.ui-row-item` recent slips rows, wrapped primary names, and a `44px`-tall schedule select.
- Conformed `pickem.html` to a compact header, `.ui-chip--compact` week strip, tighter progress card and bar, hairline `.ui-row-list` game list with `min-h-11` choice buttons, and wrapped team/dialog names.
- Conformed `live.html` and `live-panel` to a compact single-row header (`Live`, status badge, compact `Alive only` chip), hairline versus standings and Upcoming lists, wrapped slip/matchup/selection names, and compact `Open slip`, research, and play-marker hit areas.
- Tightened `.ui-mode-banner` and `.ui-ticket-stub` phone padding in shared CSS while reopening the original spacing at `640px`; updated affected tests and regenerated `web/static/app.css`.
- Verified `go test -short ./internal/web` passes after the sweep.

### Task 6: Conform `web/templates/slip.html`, `web/templates/slip_manage.html`…

- Conformed `slip.html`, `slip_manage.html`, and `share.html` to phone-compact spacing (`.ui-card-pad`, `space-y-2.5 sm:space-y-3/4`), wrapped slip/selection/member identities with `.ui-identity-wrap`, and moved the slip-type toggle onto `.ui-segmented` and manage shortcuts onto `.ui-chip--compact`.
- Conformed `slip-panel` in `partials.html`: sibling switcher links now use compact chips inside the scroll strip (expanded `44px` hit areas), slip headers use `.ui-card-pad` with wrapped titles, header Share/overflow/Refresh/wager controls gained compact chip or expanded hit areas, and leg rows/names/selection text wrap instead of truncating.
- Tightened `versus-board` and `slip-share-view` cards, hairlines, headers, and leg rows while removing truncation from primary identities; added compact spacing to `slip-export`, `slip-activity`, and the share dialog controls.
- Conformed `pick-tray` padding, stake chips (`.ui-chip--compact`), wrapped `.ui-leg-name`, footer, and primary actions; tightened `.ui-dock-bar` phone padding in shared CSS while restoring `1rem` inline padding from `640px`.
- Updated `layout_test.go` (placeholder slip heading) and `export_test.go` (export card padding), regenerated `web/static/app.css`, and verified `go test -short ./...` passes.

### Phase review fix

- Changed the Live summary strip counts on the page canvas from `text-ink-muted` to `text-page-muted` in `web/templates/partials.html`, and asserted the token in `TestPageCanvasViewsUsePageInkTokens`.
- Changed the wrapped Preview stake chip group from `gap-1.5` to `gap-x-1.5 gap-y-2` so compact-chip `::after` hit areas no longer overlap between wrapped rows.
- Regenerated `web/static/app.css` and verified `go test -short ./...` and `golangci-lint run ./...` stay green.

## Deviations

### Task 5

- None. The live summary counts stay on their own compact line beneath the header so `data-live-summary-strip` / `data-live-summary-counts` remain intact and the header can hold `Live`, status, and `Alive only` on one row.

### Task 6

- None. The shared `.ui-leg-name` rule now wraps instead of ellipsis so every tray leg uses the wrapped identity contract without needing template duplication.

## Open issues

### Task 5

- `data-live-summary-strip` is now a plain counts line rather than a bordered strip; keep the hook when later live-header work lands.
- Week's secondary text links (`Custom / recurring`, `Invite friends`, `Full record book`) remain inline text links rather than buttons; the primary actions and controls are on the `44px` floor.
- Live play-marker buttons use an invisible `after:-inset-2.5` hit area; very close plays on one progress bar could have overlapping hit boxes.

### Task 6

- `.ui-chip--compact` stake chips in `pick-tray` use vertical `::after` hit extensions; if additional rows are added directly above/below the stake strip, keep at least `8px` separation so hit boxes do not overlap.
- `pick-dock` tiles keep their compact one-line ellipsis summaries; only the dock bar padding was tightened because the tiles are fixed-height summary chips rather than primary leg rows.
- `versus-board` leaderboard still uses `divide-y` list markup rather than `.ui-row-list` / `.ui-row-item` so its existing row hooks stay unchanged.

## Next-phase notes

### Task 5

- Reuse `.ui-row-list` / `.ui-row-item`, `.ui-card-pad`, and the compact single-row header pattern from these three screens for the remaining slip and share sweeps.
- `.ui-mode-banner` and `.ui-ticket-stub` padding are now phone-compact globally, so slip and share screens inherit the tighter banners/stubs without template changes.
- When auditing touch targets, account for `.ui-chip--compact::after`, `.ui-segmented > *::after`, and the live play-marker `::after` hit extension rather than raw box height.

### Task 6

- Research and Record Book sweeps can reuse the compact header/row patterns from slip-panel and share, plus `.ui-chip--compact` in wrapped groups with `gap-y-2` so expanded hit areas stay separate.
- The `phone-audit` touch check should count `.ui-chip--compact::after`, `.ui-segmented > *::after`, and `after:-inset-2` overflow-menu hit areas as well as raw element heights.
- `.ui-card-pad` is now used on slip, share, export, state, and dialog cards; later screens can adopt it without extra media queries.

### Phase review fix

- Keep the `gap-y-2` floor on wrapped `.ui-chip--compact` groups so the `8px` expanded hit areas do not overlap.
- Use page tokens (`text-page-*`) for text placed directly on the page canvas after removing a card or surface background.

## Files touched

- `internal/web/contrast_test.go`
- `internal/web/export_test.go`
- `internal/web/home_test.go`
- `internal/web/layout_test.go`
- `internal/web/template_components_test.go`
- `web/static/app.css`
- `web/tailwind/input.css`
- `web/templates/live.html`
- `web/templates/partials.html`
- `web/templates/pickem.html`
- `web/templates/share.html`
- `web/templates/slip.html`
- `web/templates/slip_manage.html`
- `web/templates/week.html`

## Run log

- Mode: 
- Checkpoints: task-5, task-6, phase-3-review-2
- Verify: verify passed: gv-fix 200ms, generate 500ms, mod 0s, lint 1.4s, test 9.1s, betterleaks 100ms; skipped: actionlint (no matching files), shellcheck (no matching files), hadolint (no matching files), weekly-stats-test (no matching files)
- Rounds used: 2 of 3; verify failures: 0
