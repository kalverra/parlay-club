## Done

- Added `internal/slips/mode.go` with `DisplayMode` (`single_player`, `coop`, `versus`), `Label()`, and `EffectiveDisplayMode(slip, groupMemberCount, slipMemberCount)`.
- Added `internal/slips/versus.go` with `VersusPresets`, `VersusRuleSummary`, `PctInBounds`, `ResolvePickHitPct`, `TicketHitPct`, `ValidateVersusLegs`, `IsVersusEntryValid`, `RevealTime`, `IsVersusRevealed`, `VisibleLegsForViewer`, and `RankVersus` (with permanent **The House** row, standard competition ranking `1, 2, 2, 4`, and longer combined odds on hit legs for busted tiebreakers).
- Added unit tests in `internal/slips/mode_test.go` and `internal/slips/versus_test.go` covering display modes, presets, `per_leg`/`ticket`/`open` rules, drift protection via stored `pick_hit_pct`, reveal/privacy filtering, live alive ordering, push ranking, DNS separation, and House-anchored podium tiebreaks.
- Added `Slip mode` and `Versus slip` entries to `GLOSSARY.md`.

## Deviations

- `RankVersus` takes `slip db.Slip` as its first parameter (`RankVersus(slip, members, legs, liveEvalByUser)`) so it can validate completeness and Versus rules via `IsVersusEntryValid` and identify DNS members cleanly.

## Open issues

- `GLOSSARY.md` reports `entries-unused` warnings for `Slip mode` and `Versus slip` until living docs reference them in Phase 4/5.

## Next-phase notes

- Reuse `IsVersusRevealed`, `RevealTime`, `IsVersusEntryValid`, `ValidateVersusLegs`, and `RankVersus` directly in `internal/slips/next.go`, `internal/slips/rules.go`, `internal/web`, and `internal/record`.
- `VisibleLegsForViewer` returns `nil` for unauthenticated callers (`viewerID <= 0`) on unrevealed Versus slips, making it safe for public `/s/{token}`.
