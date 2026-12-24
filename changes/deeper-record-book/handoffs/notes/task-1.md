## Done

- Added `Period` (zero value = all time, positive season = one season) through `internal/db` queries, `record.Service`, reports, HTTP handlers, and page view models for Co-Op, Versus, and Pick-Em, with period-aware query variants plus season wrappers for non-Record-Book callers.
- Missing `season` now renders all time, year selects that season, and invalid values still return 400. The picker lists All time first, every member/mode/back/chart link and form carries the period and mode, and the group week snapshot links to its named season.
- All-time labels include the year (`2025 · Week 9`), all-time replay grades merge across every season present, and all-time totals, streaks, units, and dollars combine both seasons in all three modes.
- Charts receive the period for year-aware labels, links, and titles. Above 40 points a curve still draws its full line but marks only the high, low, and latest point.
- Added two-season query, service, and web tests across all three modes, a link test for both group and member pages, and chart marking/label tests.

## Deviations

- The design described the `...ForGroupSeason` Record Book queries as taking a period. I added `...ForGroupPeriod` variants and kept `...ForGroupSeason` as one-season wrappers so the home page, recap, and slump nudge keep passing one season unchanged.
- `record.Period` is an alias of `db.Period` so queries and the record/service/web layers share one type.
- Dropped the unused clock argument from `record.New`: the old year fallback only existed for default season resolution, which is now all time.

## Open issues

- The all-time main page still calls replay for every season present until Task 2 adds the cached-only grade read and follow-up parts.
- `docs/concepts/record-book.md` and `docs/reference/routes.md` still describe the old default season and need the Task 2 docs update.
- Client timing route lists are unchanged because the part routes land in Task 2.

## Next-phase notes

- Use `record.Period{}` for all time and `record.Period{Season: year}` for one season; query with the `...ForGroupPeriod` methods.
- `service.loadGradesForPeriod` currently replays each distinct season in an all-time slip set; replace that path with the cached-only read in Task 2.
- `RecordBookHref`, `recordMemberHref`, and `recordPageHrefs` build canonical period/mode URLs. Curve points expose `Marked` so the shared curve template renders only the marked points.

## Commit

feat(record): add all-time period to Record Book

Let people view all three Record Book modes across every season with one filter for the whole page. Single-season views stay available and now keep their season and mode across links, labels, and charts.
