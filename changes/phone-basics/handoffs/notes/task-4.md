## Done

- Added `parseFiles` and `stripTemplateIndent` in `internal/web/render.go` and switched both `RenderPartial` and `Renderer.parse` to use them.
- `parseFiles` names each parsed template with `path.Base(file)` to match `template.ParseFS` error reporting.
- `stripTemplateIndent` replaces a newline followed by spaces or tabs with the newline alone, preserving line numbers, inline spacing, and interpolated data.
- Added `TestRendererStripsIndentationPreservingLinesAndData` and `TestRendererKeepsTemplateErrorLineNumbers` in `internal/web/render_test.go`.
- Updated the three existing tests that matched stripped leading spaces in `internal/web/versus_revealed_test.go`, `internal/web/slips_test.go`, and `internal/web/pick_test.go`.

## Deviations

None.

## Open issues

None.

## Next-phase notes

Task 5 can now cap Research to 20 cards at a time, list only players with lines this week (plus the selected player), add the 150 KB HTML cap test, and update the explorer parameters in `docs/reference/routes.md`.

## Commit

perf(web): strip leading indentation from templates

Templates sent extra leading spaces on every line over slow phone links. Stripping spaces and tabs after newlines when loading templates shrinks every rendered page while keeping line numbers, inline spacing, and user data unchanged.
