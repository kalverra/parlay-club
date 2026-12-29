# Phase 4: Phase 4: Record Book and recap

## Done

### Task 7: Carry the replayed chance onto member bets, highlight legs, worst beats, and Versus…

- `record.MemberBet`, highlight `ProfileLeg`s, `WorstBeat`s, and Versus match history carry replayed `analyzer.HitChance` values from cached `LegSummaries`, falling back to `analyzer.HitChanceFromPrice` when a summary is missing.
- Record Book member bet rows, highlight cards, worst-beat cards, Versus match history (legs, combined odds, and `Hit` price), leaderboard/member average odds, the report's price-tag average odds, Market-Wide Eval average odds, and weekly recap combined/winning prices now render the shared `price-chance` partial.
- Settled Record Book leg and ticket chances carry the `pre-game` qualifier, while average odds and the weekly recap label stored-price chances `implied`.
- Emptied `TestTemplatesPairEveryPriceWithAChance`'s unconverted list and updated `docs/concepts/record-book.md`.
- Added handler and unit tests for a pruned settled week, a cold replay cache that never replays on main pages, Versus history pairing and fallback, profile chance propagation, recap prices, and Market-Wide Eval average odds.

## Deviations

### Task 7

- Replay deliberately excludes Versus slips (`TestLoadDatasetExcludesVersusSlips`), so real Versus history has no `LegSummaries` entries. The record service still loads cached grades and attaches `LegHits` when summaries exist, but Versus history falls back to stored-price `implied` chances in practice; tests cover both the carry path and the fallback.
- Applied the finished-leg `pre-game` qualifier to Record Book leg, highlight, worst-beat, and Versus-history pairs so their chances cannot read as results, matching settled slip rows.

## Open issues

### Task 7

- None.

## Next-phase notes

### Task 7

- All template guard unconverted entries are gone; `TestTemplatesPairEveryPriceWithAChance` now enforces every template.
- `loadVersusSeason` reads cached replay grades only and never triggers replay; `record.VersusMemberMatch.LegHits` is the per-leg chance map for Versus display.
- Weekly recap and average-leg-odds prices intentionally use stored-price implied chances (`priceChanceFromPrice`), not replayed fair chances.

## Files touched

- `docs/concepts/record-book.md`
- `internal/record/chances.go`
- `internal/record/chances_internal_test.go`
- `internal/record/profile.go`
- `internal/record/service.go`
- `internal/record/service_profile.go`
- `internal/record/versus.go`
- `internal/web/leg_chances.go`
- `internal/web/market_eval.go`
- `internal/web/market_eval_test.go`
- `internal/web/recap.go`
- `internal/web/recap_test.go`
- `internal/web/record.go`
- `internal/web/record_price_chance_test.go`
- `internal/web/record_unit_test.go`
- `internal/web/template_price_guard_test.go`
- `web/templates/market_eval.html`
- `web/templates/recap.html`
- `web/templates/record_group.html`
- `web/templates/record_member.html`
- `web/templates/record_parts.html`
- `web/templates/record_profile.html`

## Run log

- Mode: 
- Checkpoints: task-7
- Verify: verify passed: gv-fix changed: docs/concepts/record-book.md, generate 5.8s, mod 200ms, lint 13.3s, test 10.4s, betterleaks 200ms; skipped: actionlint (no matching files), shellcheck (no matching files), hadolint (no matching files), weekly-stats-test (no matching files)
- Rounds used: 1 of 3; verify failures: 0
