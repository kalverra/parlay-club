# Task 9

## Done

- Added `VersusBoardView`, `VersusStandingView`, `buildVersusBoardView`, `buildVersusBoard`, and `loadSlipBoardGroups` in `internal/web/modes.go` and wired `ReadyCount` and `Versus` onto `SlipView` in `internal/web/slips.go`, evaluating each entered player's live hit probability with `progress.EvaluateSlip` and ranking with `slips.RankVersus`.
- Extracted the reusable `versus-board` partial in `web/templates/partials.html` (pinned House-anchored leaderboard with rank/odds/hit-odds/status, expandable per-player tickets with live game cards, locked game cards, or flat leg rows, and unranked DNS section) and rendered it as the post-reveal Versus branch of `slip-panel` alongside personal export/wager.
- Updated `internal/web/share.go` to clear member, review, breakdown, odds, and Versus board fields on unrevealed Versus public shares (`IsVersusLobby`), and updated `slip-share-view` in `web/templates/partials.html` to render a redacted lobby card pre-reveal (rules, kickoff reveal time, readiness/player counts only) and the full `versus-board` post-reveal.
- Added `internal/web/versus_revealed_test.go` covering live and settled Versus hubs (including viewer ticket default-open, House ordering, hit-odds tiebreaker display, House wins, and DNS) plus pre-reveal redaction and post-reveal rendering on `GET /s/{token}`.

## Deviations

None.

## Open issues

None.

## Next-phase notes

- Task 10 can document the pre-reveal Versus lobby, kickoff reveal/auto-lock, post-reveal House-anchored leaderboard, `POST /slips/{id}/ready`, and public share redaction in `docs/concepts/slips.md`, `docs/concepts/groups.md`, and `docs/reference/routes.md`.

## Commit

feat(web): render revealed Versus board and share privacy

Post-reveal Versus slips now show a House-anchored live and settled leaderboard with per-player live probabilities, expandable ticket cards, and a DNS section on both the hub and public share pages. Pre-reveal public shares redact all picks and member details down to rules, kickoff time, and readiness counts.
