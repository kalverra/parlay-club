# Phase 4 fix

## Done

- Guarded the `My export & wager` block in `web/templates/partials.html` with `not .Slip.LiveMode` so live revealed Versus slips render `#slip-export` and `#slip-export-text` only once (inside `data-live-secondary`).
- Updated `renderPanel` in `internal/web/slips.go` to load `exportView` whenever `(slip.Status == db.SlipLocked || slip.Mode.IsVersus()) && !page.LiveMode`, keeping `My export & wager` visible on settled Versus panel refreshes.
- Updated `scopeExportLegs` in `internal/web/export.go` to require `slips.IsVersusEntryValid(slip, viewerLegs)` post-reveal so DNS and non-member viewers do not receive an unlocked export card.
- Removed the N+1 `liveUpdatedStamp` query inside `buildVersusBoard`'s per-player loop (`internal/web/modes.go`) by calling pure `buildLiveGames` per player and `h.liveUpdatedStamp(ctx, legs)` once after the loop.
- Added regression checks in `internal/web/versus_revealed_test.go` for single live `#slip-export`, settled `/panel` export retention, and DNS export lock post-reveal.

## Deviations

- The review referenced `web/templates/partials.html:1344`; the `My export & wager` block is at line 817 in that file, so the guard was applied there.

## Open issues

None.

## Next-phase notes

None.

## Commit

fix(web): fix Versus export scoping and live board queries

Avoids duplicate `#slip-export` IDs on live Versus slips while keeping personal export available on settled panel refreshes. Locks export post-reveal for DNS/incomplete members and replaces per-player `liveUpdatedStamp` calls with a single query.
