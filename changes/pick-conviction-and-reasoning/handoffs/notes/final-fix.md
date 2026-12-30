# Final fix

## Done

- Scoped the Co-Op wager conviction input to legs owned by the viewer while still multiplying teammates' market chance, and added a two-member test proving a teammate's estimate or vibes tier leaves the viewer's suggestion byte-identical.
- Extracted one shared player-product helper (`playerEstimateProduct`) with an owner filter, used by both the compounding-card comparison line and `convictionInputFromLegs`.
- Fixed the accuracy-over-last-20 caption to use `ConvictionBrierTie`, rendering `Last 20 picks: Too close to call.` for a tie window, and updated the test and Record Book doc.
- Updated `odds-math.md` to name `kellyScale` and note whose estimates count; updated `slips.md` chip labels, viewer-only wording, and activity-feed exception for reasoning saves; updated `bankroll.md` sizing wording.

## Verification

- `good-vibes verify --exec -- go test -race ./...` passed.
- `golangci-lint run ./internal/web/... ./internal/record/...` passed with 0 issues.
- `good-vibes docs lint` passed with 0 errors.

## Commit

fix(conviction): scope sizing and tie captions

Co-Op wager sizing let a teammate's saved estimate or Pure vibes tier bend the viewer's stake, and an exact tie with Vegas was captioned as Vegas ahead. Scoping conviction to the viewer, sharing one player-product helper, and using the Brier tie threshold keeps the slip, bankroll, and Record Book telling the same story.
