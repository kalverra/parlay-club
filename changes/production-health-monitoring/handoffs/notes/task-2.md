## Done

- Record Book, member, Recap, Live, Pick'em, and Research handlers now record database time with `web.AddDBTiming`.
- Record Book and member pages render through `renderPageCtx`, and the Research render/partial helpers now record render time with `web.AddRenderTiming`.
- `TestMainPagesRecordPhaseTimings` covers `/record`, `/record/members/{id}`, `/recap`, `/live`, `/pickem`, and `/research` with nonzero and bounded database and render timings.

## Deviations

None.

## Open issues

None.

## Next-phase notes

Service-backed reads such as `record.LoadSeason` and `research.LoadBet` are timed as database spans, matching the existing pattern for `analyzer.ReviewSlipFromStore` and `slips.EnsureWeekSlips`. Research's board load records board time separately via `AddBoardTiming`.

## Commit

feat(web): time main page DB and render phases

The Record Book, Recap, Live, Pick'em, and Research pages had zero or missing `db_ms` and `render_ms`, leaving the dashboard blind to where their latency went. These handlers now record both phases so slow pages can be diagnosed from production request logs.
