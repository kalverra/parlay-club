## Done

- Updated `SelectHighlights` in `internal/board/highlights.go` to skip ungraded rows using `report.Value.Tag == ""` and filter standalone legs and combo candidates using `report.Value.Tag == analyzer.PriceTagGood`.
- Updated `gradeSections` in `internal/board/board.go` to bucket rows by `analyzer.PriceTags()` into `price_good`, `price_fair`, and `price_rip_off` sections (with `Good Price`, `Fair Price`, and `Rip Off` labels/badges) plus `ungraded`.
- Updated `groupGradeScore` in `internal/board/board.go` to skip options where `option.Report.Value.Tag == ""`.
- Updated `internal/board/highlights_test.go`, `internal/board/highlights_fit_internal_test.go`, and `internal/board/board_test.go` to use `Value.Tag` and the new price-tag buckets, and verified `golangci-lint run ./internal/board/...` and `go test -short ./...` pass.

## Deviations

None.

## Open issues

None.

## Next-phase notes

`internal/board/explorer.go` still reads `Value.Letter` and will be updated in the next task. `DetailSection.Badge` for `gradeSections` now carries `string(tag)` (`Good Price`, `Fair Price`, `Rip Off`), which `internal/web/pick.go` (`gameGradeBadgeClass`) will style in Phase 3.

## Commit

Switch board highlights and sections to price tags

Migrate `SelectHighlights`, `gradeSections`, and `groupGradeScore` in `internal/board` off the temporary `Value.Letter` bridge onto `Value.Tag` and `analyzer.PriceTagGood` (`price_good`, `price_fair`, `price_rip_off`), and update the corresponding unit tests.
