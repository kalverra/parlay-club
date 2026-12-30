## Done

- Added `buildLegMovementViews` in `internal/web/movement.go` to compare saved/original legs or viewer placement snapshots against current stored odds, preferring the placement book then the viewer's home book and falling back to the stored leg quote; split-book line moves keep `FD`/`DK` attribution and open slips include the first-seen opening quote.
- Wired `{{template "line-movement" ...}}` through `LegView.Movement` into open Co-Op and Versus leg rows, locked/placed Co-Op leg rows, revealed Versus locked tickets, and public share member rows, removing the rendered numeric `LegDriftView` pill while preserving the export card's quiet moved-leg count.
- Kept placement snapshots viewer-only (nil for viewer `0`) and hid them on the authenticated share-card preview too, so share surfaces always render the unplaced comparison.
- Updated `docs/concepts/slips.md` with the line-movement model and added open-slip, placed-perspective, and public-share redaction rendering tests in `internal/web/line_movement_test.go`.

## Deviations

- There is no separate "final pre-kickoff quote" store: once a game starts, the last stored `odds` rows are the final pre-kickoff market, so movement compares against those rows (and falls back to the stored leg quote when no rows remain).
- Split-book attribution compares each of FanDuel and DraftKings against the movement's baseline quote directly, so a book that still quotes a moved line keeps its label even when export has no link for that leg.
- `slips.View` is the placement snapshot carrier (`View`, not `ViewerView`), and `shareCardData` drops snapshots before building movement to match public `/s/{token}` redaction.

## Open issues

- None.

## Next-phase notes

- `LineMovementView` now carries `BookNote`, `HasOpening`, `OpeningLabel`, `OpeningText`, and `OpeningPriceChance`; the shared partial renders the book note in the summary and the optional opening row in the disclosure with every price through `price-chance`.
- Live and graded templates still do not render movement badges; locked/live slips compute movement only for `OPEN`/`LOCKED` statuses and the live branch omits the badge.
- `ExportView.LegDrifts` and `mergeExportDrifts` remain only for `MovedLegCount`'s quiet "N lines moved since lock" footer note.

## Commit

feat(slips): show line movement on slip legs

Placed tickets and open picks now share one perspective-aware movement badge, so friends can tell whether today's market is better than their saved leg or has moved in favor of what they placed. Every detail keeps both prices paired with Hit chances, split-book moves keep their book labels, and share pages never expose per-member placement snapshots.
