## Commit

fix(record): fix chart label offset and dedupe SVG helpers

Removing the extra vertical `dy="-7"` offset keeps Skill vs. Chalk member initials aligned with the bounds-checked baseline computed in Go. Extracting the shared `record-curve-svg` partial and reusing `formatWeekAndName` and `compareChartWeeksAsc` removes duplicated curve markup (and the hardcoded `0u` baseline label drift) and unifies slip title and week sorting across chart builders.

## Changes

- Removed `dy="-7"` from the Skill vs. Chalk initials `<text>` element in `web/templates/record.html`.
- Added `AriaLabel` to `RecordCurveChartView` and updated `buildCurveChartView` and its six call sites in `internal/web/record.go`.
- Extracted `{{define "record-curve-svg"}}` into `web/templates/partials.html` using `{{.ZeroLabel}}` and `{{.AriaLabel}}`, and replaced all six inline curve `<svg>` blocks in `web/templates/record.html` and `web/templates/record_member.html`.
- Replaced `slipChartTitle` with `formatWeekAndName` and used `compareChartWeeksAsc` in `filterAndSortSlipEntries` inside `internal/record/charts.go`.

## Verification

- `go test -race ./internal/record/...` — pass (`2.131s`)
- `go test -race ./internal/web -run 'TestRecord'` — pass (`2.954s`)
