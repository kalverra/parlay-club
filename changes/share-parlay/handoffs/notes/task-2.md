# Task 2

## Done

- Added `web.NewShareHandler(deps)` in `internal/web/share.go` to serve `GET /s/{token}` with `Cache-Control: no-store`, 404 on missing/unknown tokens, and no user, group, refresher, push, or live-stream dependencies.
- Added `web/templates/share.html`, the `slip-share-view` partial in `web/templates/partials.html`, and registered `"share"` in `internal/web/render.go` (and `internal/web/render_test.go`) to render Live, Settled (`WON`/`LOST`/`PUSH`/`VOID` + Process vs. Outcome), and Open/pre-live read-only slip cards without forms, HTMX actions, wager inputs, exports, or navigation chrome.
- Updated `slipPageData` in `internal/web/slips.go` so unauthenticated locked slips with started leg games enter `liveMode`.
- Mounted `GET /s/{token}` directly on `newMux` in `cmd/server/main.go` outside `RequireUser`, `Scope`, and `kickOnPage`, and updated all `newMux` callers in `cmd/server/*_test.go`.
- Added `internal/web/share_test.go` and `TestMuxServesShareWithoutAuthOrKick` in `cmd/server/main_test.go`.

## Deviations

- `slips.NextStep` returns `StepJoin` when `viewerID == 0`, which prevented `slipPageData` from entering `liveMode` for unauthenticated public viewers; `slipPageData` now checks `slips.NextStep` against the first slip member when `!hasUser && slip.Status == db.SlipLocked && len(members) > 0`.

## Open issues

None.

## Next-phase notes

- `slip-share-view` in `web/templates/partials.html` is already factored as a standalone read-only partial and can be reused inside `#slip-share-card` for the client-side screenshot capture in Phase 2.

## Commit

Add public read-only slip share route at /s/{token}

Outsiders need to view a shared parlay link without signing in, triggering
metered API refreshes, or seeing private group controls or wager forms.
Mounting a dedicated read-only handler outside auth, group scoping, and
page-load kicks keeps public traffic isolated and safe.
