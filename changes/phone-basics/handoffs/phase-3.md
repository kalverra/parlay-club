# Phase 3: Phase 3: Lighten Research

## Done

### Task 4: Strip indentation when templates load, and fix tests that matched it.

- Added `parseFiles` and `stripTemplateIndent` in `internal/web/render.go` and switched both `RenderPartial` and `Renderer.parse` to use them.
- `parseFiles` names each parsed template with `path.Base(file)` to match `template.ParseFS` error reporting.
- `stripTemplateIndent` replaces a newline followed by spaces or tabs with the newline alone, preserving line numbers, inline spacing, and interpolated data.
- Added `TestRendererStripsIndentationPreservingLinesAndData` and `TestRendererKeepsTemplateErrorLineNumbers` in `internal/web/render_test.go`.
- Updated the three existing tests that matched stripped leading spaces in `internal/web/versus_revealed_test.go`, `internal/web/slips_test.go`, and `internal/web/pick_test.go`.

### Task 5: Show 20 cards at a time and list only players with lines, with the 150 KB test. Update…

- Lowered `board.DefaultExploreLimit` from `50` to `20` in `internal/board/explorer.go` so Research loads 20 cards at a time and "Show more" advances by 20 while keeping the default limit out of pushed URLs.
- Updated `buildExplore` and `researchPlayerOptions` in `internal/web/research.go` to resolve legacy `?player=` names against the full roster, build the board with the full roster, and then filter the player `<select>` to players with a line this week plus the selected player.
- Added `TestResearchExploreLimitPlayersAndSizeCap` in `internal/web/research_test.go` covering the 20-card default, `Show more` pagination, explicit `?limit=`, omitted default `limit` in `HX-Push-Url`, roster-only player filtering with selected/`?player=` preservation, and the 150 KB HTML cap across 800 rostered players and 60 dual-book props.
- Updated `TestResearchPage` in `internal/web/research_test.go` to expect a roster-only player without lines to be omitted from the initial `/research` page.
- Updated the `limit` parameter row in `docs/reference/routes.md` from 50 to 20.

## Deviations

None.

## Open issues

None.

## Next-phase notes

### Task 4

Task 5 can now cap Research to 20 cards at a time, list only players with lines this week (plus the selected player), add the 150 KB HTML cap test, and update the explorer parameters in `docs/reference/routes.md`.

### Task 5

Phase 4 can now add the `text-2xs` (11px) token, convert all 8–11px text classes, fix chart label spacing and bottom tabs, add the minimum text-size floor test, and document the floor in `docs/reference/routes.md`.

## Files touched

- `docs/reference/routes.md`
- `internal/board/explorer.go`
- `internal/web/pick_test.go`
- `internal/web/render.go`
- `internal/web/render_test.go`
- `internal/web/research.go`
- `internal/web/research_test.go`
- `internal/web/slips_test.go`
- `internal/web/versus_revealed_test.go`

## Run log

- Mode: 
- Checkpoints: task-4, task-5
- Verify: verify passed: gv-fix 200ms, generate 400ms, mod 0s, lint 8.4s, test 5.8s, betterleaks 0s; skipped: actionlint (no matching files), shellcheck (no matching files), hadolint (no matching files), weekly-stats-test (no matching files)
- Rounds used: 1 of 3; verify failures: 0
