## Done

- Added `?mode=pickem` support to `GET /record` and `GET /record/members/{id}` in `internal/web/record.go`, backed by `pickem.BuildRecord`, `Store.PickEmSeasonsForGroup`, `Store.PickEmPicksForGroupSeason`, `Store.GamesByIDs`, `Store.Members`, and fallback `Store.UserByID` for former members.
- Added the **Parlays | Pick-Em** segmented mode toggle (`data-record-mode-toggle`) and mode-preserving season selector to `web/templates/record.html` and `web/templates/record_member.html`, with phone-first cards, desktop tables, weekly breakdown rows, and member Pick-Em pick history with logos, scores, and result pills.
- Added a **Standings** link from `/pickem` to `/record?mode=pickem` in `web/templates/pickem.html`.
- Added handler tests in `internal/web/record_test.go` covering empty state, invalid season 400, Pick-Em standings/weekly breakdown, parlay Record Book isolation, zero metered odds calls, member pick history, and non-member 404, plus a link check in `internal/web/pickem_test.go`.
- Updated `docs/concepts/record-book.md` to document Pick-Em mode and its isolation from parlay stats.

## Deviations

None.

## Open issues

None.

## Next-phase notes

- Phase 4 can add the opt-in **"Build parlay slip"** dialog on `/pickem` and `POST /pickem/to-slip` in `internal/web/pickem.go`, updating `docs/concepts/pick-em.md` and `docs/reference/routes.md`.
