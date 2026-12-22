# Task 8

## Done

- Added `POST /slips/{id}/ready` (`setReady`), registered `slips.ErrVersusNotReady` in `ruleErrors`, and ran `AutoLockVersusIfDue` on slip load in `loadSlip` (`internal/web/slips.go`).
- Scoped `buildSlipPage`, `activity`, `wagerView`, and `exportView` strictly to `slips.VisibleLegsForViewer` / the viewer's own legs on unrevealed Versus slips, disabled voting on Versus slips, and allowlisted opponent activity messages (`is ready`, `is still picking`, `joined`, member add/remove) via `filterVersusActivity` (`internal/web/modes.go`).
- Enabled personal pre-kickoff export and wager logging on Versus slips in `internal/web/export.go` and `renderPanel` once the viewer's own entry is complete and rule-valid, keeping opponent legs completely excluded.
- Added the pre-reveal Versus lobby template branch (`data-versus-lobby`, match rules header, kickoff reveal timestamp, viewer's editable ticket card with Ready toggle and inline export drawer, and opponent mystery cards) in `web/templates/partials.html`.
- Added `internal/web/versus_lobby_test.go` covering pre-reveal privacy across `/slips/{id}`, `/panel`, `/activity`, `/export`, and `/wagers/me`, Ready toggling, personal pre-kickoff export/placed/wager logging, and `AutoLockVersusIfDue` on slip load.

## Deviations

- Placed the Versus lobby markup in the `slip-panel` partial inside `web/templates/partials.html` (which `web/templates/slip.html` already renders) so HTMX swaps from leg edits and `POST /slips/{id}/ready` update the lobby in place.

## Open issues

None.

## Next-phase notes

- Task 9 can build the post-reveal Versus live/settled leaderboard and expandable per-player tickets on top of `SlipView.IsVersus`, `SlipView.Revealed`, and `SlipView.RulesSummary`, and reuse `slips.IsVersusRevealed` for redacting pre-reveal `GET /s/{token}` shares.

## Commit

feat(web): add Versus pre-reveal lobby and ready toggle

Players on an unrevealed Versus slip need a private workspace to build, export, wager on, and mark ready their own ticket without leaking opponent selections or activity before the slate's first kickoff.
