## Done

- Instrumented `gameHandlers.props` (`internal/web/games.go`) with `AddDBTiming` around `GameByID`, `OddsForGame`, `SlipsForWeek`, and `RosterForTeams`, `AddBoardTiming` around `board.BuildDualBook` and `groupProps`, and `renderPartialCtx` for `AddRenderTiming` (removing the now-unused `gameHandlers.renderPartial`).
- Fixed an in-flight deduplication race in `Service.KickGameProps` (`internal/refresh/refresh.go`) using `inFlightProps` (`sync.Map`) and a `bool` return from `kickAsync` so rapid concurrent calls coalesce into one goroutine and one `publishWeek`.
- Instrumented `pickDock`, `pickDockData`, and `dockFrom` (`internal/web/pick.go`) with `AddDBTiming` (around `LegsForSlip`, `GamesForWeek`, `SlipMembers`, `WeekPast`, and `analyzer.LoadSlipSignals`), `AddBoardTiming` (around analyzer review and chance breakdown), and `renderPartialCtx`, and removed the duplicate outer `dockStart` timing wrapper in `pickPageData`.
- Instrumented `slipHandlers.highlights`, `slipBoardRows`, and `slipHighlights` (`internal/web/slips.go`) with `AddDBTiming`, `AddBoardTiming`, and `renderPartialCtx`.
- Extended `TestSlipRoutesRecordDBTiming` (`internal/web/slips_unit_test.go`) to cover `GET /slips/{id}/highlights` and `GET /slips/{id}/pick/dock`, and added `TestGamePropsRecordsPhaseTimings` (`internal/web/games_test.go`) to cover standalone `GET /games/{id}/props`.

## Deviations

None.

## Open issues

None.

## Next-phase notes

- Phase 4 can add `.htmx-request` loading-state styles in `web/tailwind/input.css`, regenerate `web/static/app.css` via `go generate ./...`, wire `hx-indicator="#pick-body"` on `/pick/results` controls and `hx-indicator="#pick-detail"` on `/pick/detail` tabs/search in `web/templates/partials.html`, and add template assertions in `internal/web/pick_test.go`.
- `go test -short ./internal/web/...` passed including `TestSlipRoutesRecordDBTiming` and `TestGamePropsRecordsPhaseTimings`.
