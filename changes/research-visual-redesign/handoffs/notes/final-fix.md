# Final fix note

## Done

- Team-total recent-form bars now plot and label the focus team's own score, scale bar heights on those points, use a `Team totals` panel heading, and drop the cached combined closing-total pill. O/U outcomes, counts, bar values, and the summary now describe the same number.
- Added a web regression test asserting the team-total panel heading, bar values, summary, and absence of combined game points/closing pills, plus updated research assertions for bar values, heights, and headings.
- Updated `docs/reference/routes.md` to describe the visual-first `GET /build/bet/preview` layout, removed own-price badge, and filtered driver rows, and corrected the team-total form-chart description.
- Ran `good-vibes verify --exec -- go test -race ./...` successfully.

## Deviations

- None.

## Open issues

- None.

## Commit

fix(research): align team-total bars and docs

Team-total total bars now plot the focus team's own score under a Team totals heading, scale heights on those points, and drop the combined closing-total pill so bars, summary, and heading agree. The preview route docs now describe the visual-first inline preview and its filtered driver rows.
